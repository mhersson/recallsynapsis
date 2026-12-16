package feed_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/api"
	"github.com/mhersson/recallsynapsis/internal/auth"
	"github.com/mhersson/recallsynapsis/internal/backup"
	"github.com/mhersson/recallsynapsis/internal/config"
	"github.com/mhersson/recallsynapsis/internal/core"
	"github.com/mhersson/recallsynapsis/internal/feed"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/notes"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// life is one data directory served over HTTP as the binary serves it, which
// a test stops and starts again: ada with her project Garden and her tokens
// claude, the feed's writer, and phone, which reads; grace with her token
// tablet; notes beside the feed; a clock the feed reads; and an outbox module
// that keeps each notification a module sends.
type life struct {
	dir     string
	srv     *httptest.Server
	handler atomic.Pointer[http.Handler] // the running server's
	now     atomic.Int64                 // the feed's clock, in Unix milliseconds

	st   *store.Store
	auth *auth.Service
	ms   *core.Modules
	stop chan struct{} // ends the running server's streams

	tokens map[string]string // each token's Authorization header, by its name
	ids    map[string]int64
	users  map[string]int64

	mu      sync.Mutex
	sent    []module.Message // what reached the outbox
	refused []string         // the body of every answer of 400 or more
}

func newLife(t *testing.T) *life {
	t.Helper()

	l := &life{dir: t.TempDir(), tokens: map[string]string{}, ids: map[string]int64{}, users: map[string]int64{}}
	l.now.Store(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC).UnixMilli())
	l.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*l.handler.Load()).ServeHTTP(w, r) }))
	t.Cleanup(l.srv.Close)
	t.Cleanup(func() { l.halt(t) })

	return l
}

func (l *life) clock() time.Time { return time.UnixMilli(l.now.Load()).UTC() }

func (l *life) pass(d time.Duration) { l.now.Add(d.Milliseconds()) }

// start opens the data directory and serves it, with the feed on or off and
// delivering to portal, "" for none.
func (l *life) start(t *testing.T, on bool, portal string) {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(l.dir, "recallsynapsis.db"), slices.Concat(auth.Migrations, core.Migrations))
	require.NoError(t, err)

	l.st, l.auth, l.stop = st, auth.New(st, time.Now), make(chan struct{})
	areas := core.New(st)

	if len(l.users) == 0 {
		l.people(t, areas)
	}

	outbox := func(module.Deps) module.Module {
		return module.Module{Name: "outbox", Deliver: func(_ context.Context, _ int64, m module.Message) {
			l.mu.Lock()
			defer l.mu.Unlock()

			l.sent = append(l.sent, m)
		}}
	}
	cfg := &config.Config{Modules: map[string]map[string]any{
		"notes": {"enabled": true}, "outbox": {"enabled": true}, "feed": {"enabled": on, "writer_token": l.ids["claude"], "portal_url": portal},
	}}
	hub := api.NewHub(l.stop)

	l.ms, err = areas.LoadModules(t.Context(), []func(module.Deps) module.Module{notes.New, feed.New, outbox}, cfg,
		module.Deps{Now: l.clock, Zone: time.UTC, Dir: l.dir, Changed: hub.Changed})
	require.NoError(t, err)

	h := api.New(api.Deps{Auth: l.auth, Core: areas, Modules: l.ms, PublicURL: "https://recall.example.org", Hub: hub})
	l.handler.Store(&h)
}

// halt stops the running server: its streams end and its database closes.
func (l *life) halt(t *testing.T) {
	t.Helper()

	if l.st == nil {
		return
	}

	close(l.stop)
	require.NoError(t, l.st.Close())

	l.st = nil
}

func (l *life) people(t *testing.T, areas *core.Service) {
	t.Helper()

	for _, name := range []string{"ada", "grace"} {
		var id int64
		require.NoError(t, l.st.QueryRowContext(t.Context(), `INSERT INTO users (name, created_at) VALUES (?, 0) RETURNING id`, name).Scan(&id))
		require.NoError(t, areas.EnsurePersonal(t.Context(), id))
		require.NoError(t, l.auth.SetPasswordHash(t.Context(), id, passwordHash()))

		l.users[name] = id
	}

	for _, tk := range []struct{ user, name, access string }{{"ada", "claude", "write"}, {"ada", "phone", "read"}, {"grace", "tablet", "write"}} {
		made, text, err := l.auth.CreateToken(t.Context(), l.users[tk.user], tk.name, tk.access)
		require.NoError(t, err)

		l.tokens[tk.name], l.ids[tk.name] = "Bearer "+text, made.ID
	}

	_, err := areas.CreateProject(t.Context(), module.Caller{UserID: l.users["ada"]}, "Garden", "")
	require.NoError(t, err)
}

// run runs the jobs of the modules switched on once, as serve does as it
// starts, on a wake and on each tick.
func (l *life) run(t *testing.T) {
	t.Helper()

	for _, m := range l.ms.On() {
		for _, j := range m.Jobs {
			require.NoError(t, j.Run(t.Context()))
		}
	}
}

// raw serves one request with auth, a token's Authorization header or a
// session's Cookie header, and gives its status and body.
func (l *life) raw(t *testing.T, method, target, body, auth string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, l.srv.URL+target, strings.NewReader(body))
	require.NoError(t, err)

	if cookie, ok := strings.CutPrefix(auth, "Cookie "); ok {
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-Recallsynapsis-CSRF", "1")
	} else if auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	if resp.StatusCode >= 400 {
		l.mu.Lock()
		l.refused = append(l.refused, string(b))
		l.mu.Unlock()
	}

	return resp.StatusCode, string(b)
}

// do is raw with the answer decoded.
func (l *life) do(t *testing.T, method, target, body, auth string) (int, object) {
	t.Helper()

	code, text := l.raw(t, method, target, body, auth)

	var got object
	require.NoError(t, json.Unmarshal([]byte(text), &got), text)

	return code, got
}

func (l *life) signIn(t *testing.T, name string) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, l.srv.URL+"/api/auth/login",
		strings.NewReader(`{"name":"`+name+`","password":"`+password+`"}`))
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	require.Len(t, resp.Cookies(), 1)

	return "Cookie " + resp.Cookies()[0].Name + "=" + resp.Cookies()[0].Value
}

// connect connects the SDK's client to /mcp with auth.
func (l *life) connect(t *testing.T, auth string) (*mcp.ClientSession, error) {
	t.Helper()

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "gateway", Version: "1"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: l.srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(auth)}, MaxRetries: -1,
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}

	return cs, err
}

// stream is a page's open event stream.
type stream struct {
	lines chan string
	close context.CancelFunc
}

func (l *life) listen(t *testing.T, auth string) *stream {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.srv.URL+"/api/events", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", auth)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	s := &stream{lines: make(chan string), close: cancel}

	go func() {
		defer close(s.lines)
		defer resp.Body.Close()

		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				select {
				case s.lines <- data:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return s
}

// hint is the next change s hears, which holds ids alone.
func (s *stream) hint(t *testing.T) object {
	t.Helper()

	select {
	case line, ok := <-s.lines:
		require.True(t, ok, "the stream ended")

		var c object
		require.NoError(t, json.Unmarshal([]byte(line), &c))

		for k := range c {
			assert.Contains(t, []string{"module", "kind", "id", "area", "story_id", "comment_id"}, k, "a change holds ids alone: %s", line)
		}

		return c
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the stream told nothing")
	}

	return nil
}

// ends drains s until the server ends it.
func (s *stream) ends(t *testing.T) {
	t.Helper()

	for {
		select {
		case _, ok := <-s.lines:
			if !ok {
				return
			}
		case <-time.After(10 * time.Second):
			require.FailNow(t, "the stream did not end")
		}
	}
}

// gateway is a synthetic Portal: it binds one route with the writer's token
// over the server's REST, checks each delivery as Standard Webhooks signs it
// with the key it bound and against the feed's clock, keeps each event once
// by its id, and answers first the statuses it is told to.
type gateway struct {
	srv   *httptest.Server
	clock func() time.Time
	route string
	key   []byte

	mu      sync.Mutex
	kept    map[string][]byte // each body taken, by its event's id
	got     [][]byte          // every body, in order
	answers []int
}

func newGateway(t *testing.T, clock func() time.Time) *gateway {
	t.Helper()

	route := make([]byte, 16)
	_, _ = rand.Read(route)

	g := &gateway{clock: clock, route: hex.EncodeToString(route), key: make([]byte, 32), kept: map[string][]byte{}}
	_, _ = rand.Read(g.key)
	g.srv = httptest.NewServer(g)
	t.Cleanup(g.srv.Close)

	return g
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))

	g.mu.Lock()
	defer g.mu.Unlock()

	g.got = append(g.got, body)

	if len(g.answers) > 0 {
		w.WriteHeader(g.answers[0])
		g.answers = g.answers[1:]

		return
	}

	w.WriteHeader(g.accept(r, body))
}

func (g *gateway) accept(r *http.Request, body []byte) int {
	id, stamp := r.Header.Get("webhook-id"), r.Header.Get("webhook-timestamp")
	at, err := strconv.ParseInt(stamp, 10, 64)

	mac := hmac.New(sha256.New, g.key)
	_, _ = mac.Write([]byte(id + "." + stamp + "."))
	_, _ = mac.Write(body)
	signed := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))

	switch {
	case r.URL.Path != "/internal/events/v1/"+g.route || r.Header.Get("X-MCP-Subscription-Id") != g.route:
		return http.StatusNotFound
	case err != nil || max(at-g.clock().Unix(), g.clock().Unix()-at) > 300 || !hmac.Equal([]byte(r.Header.Get("webhook-signature")), []byte(signed)):
		return http.StatusUnauthorized
	}

	if was, ok := g.kept[id]; ok {
		if bytes.Equal(was, body) {
			return http.StatusNoContent
		}

		return http.StatusConflict
	}

	g.kept[id] = body

	return http.StatusNoContent
}

func (g *gateway) secret() string { return "whsec_" + base64.StdEncoding.EncodeToString(g.key) }

// bind discovers the feed's event and binds the route with the writer's token.
func (g *gateway) bind(t *testing.T, l *life) {
	t.Helper()

	code, cat := l.do(t, http.MethodGet, "/api/feed/event-routes", "", l.tokens["claude"])
	require.Equal(t, http.StatusOK, code, cat)
	require.Len(t, cat["events"], 1)

	code, text := l.raw(t, http.MethodPut, "/api/feed/event-routes/"+g.route, fmt.Sprintf(
		`{"name":"feed.comment.created","arguments":{},"expires_at":%q,"secret":%q}`, l.clock().Add(24*time.Hour).Format(time.RFC3339), g.secret()),
		l.tokens["claude"])
	require.Equal(t, http.StatusNoContent, code, text)
}

// bodies gives every body the gateway got, in order.
func (g *gateway) bodies() [][]byte {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.got)
}

// taken gives the data of each event the gateway kept, by its id.
func (g *gateway) taken(t *testing.T) map[string]object {
	t.Helper()

	g.mu.Lock()
	defer g.mu.Unlock()

	out := map[string]object{}

	for id, body := range g.kept {
		var e struct {
			Data object `json:"data"`
		}
		require.NoError(t, json.Unmarshal(body, &e))

		out[id] = e.Data
	}

	return out
}

func (g *gateway) answer(statuses ...int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.answers = append(g.answers, statuses...)
}

// The whole life of the feed through a synthetic gateway, as Portal drives it:
// it replaces the default logger, so it runs alone, before the parallel tests.
func TestTheFeedsWholeLifeThroughASyntheticGateway(t *testing.T) {
	var logged bytes.Buffer

	def := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(def) })

	l := newLife(t)
	l.start(t, true, "")

	ada, phone, claude := l.signIn(t, "ada"), l.tokens["phone"], l.tokens["claude"]
	s := l.listen(t, phone)

	told := func(kind, story, comment string) {
		t.Helper()

		c := s.hint(t)
		storyID, _ := c["story_id"].(string)
		commentID, _ := c["comment_id"].(string)
		assert.Equal(t, []any{kind, story, comment}, []any{c["kind"], storyID, commentID})
	}
	discussion := func(story string) object {
		t.Helper()

		code, full := l.do(t, http.MethodGet, "/api/feed/"+story, "", phone)
		require.Equal(t, http.StatusOK, code, full)

		return full["discussion"].(object)
	}
	// texts are what the owner and the assistant said, which no log or refusal quotes.
	texts := []string{}
	turn := func(story, text, key, parent string, want int) (string, object) {
		t.Helper()

		texts = append(texts, text)
		code, got := l.do(t, http.MethodPost, "/api/feed/"+story+"/comments", fmt.Sprintf(`{"text":%q,"retry_key":%q,"parent":%q}`, text, key, parent), ada)
		require.Equal(t, want, code, got)

		return got["comment"].(object)["comment_id"].(string), got["discussion"].(object)
	}
	order := func(query string) []any {
		t.Helper()

		code, page := l.do(t, http.MethodGet, "/api/feed"+query, "", phone)
		require.Equal(t, http.StatusOK, code, page)

		ids := []any{}
		for _, x := range stories(t, page) {
			ids = append(ids, x["story_id"])
		}

		return ids
	}

	// Published with events disabled: by the writer over REST and over MCP.
	code, made := l.do(t, http.MethodPost, "/api/feed", experiment, claude)
	require.Equal(t, http.StatusCreated, code, made)

	wal := made["story_id"].(string)
	writer, err := l.connect(t, claude)
	require.NoError(t, err)

	soilMade, line := call(t, writer, "create_feed_post", idea)
	require.Empty(t, line)

	soil := soilMade["story_id"].(string)

	told("story", wal, "")
	told("story", soil, "")

	// Ranking: Latest by day, For you by age and project, a muted publisher out of For you alone, and Saved.
	assert.Equal(t, []any{soil, wal}, order(""))
	assert.Equal(t, []any{soil, wal}, order("?order=for_you"), "a day old outweighs five days old with a project")

	code, got := l.do(t, http.MethodPatch, "/api/feed/"+wal+"/feedback", `{"bookmarked":true,"vote":1}`, ada)
	require.Equal(t, http.StatusOK, code, got)
	told("feedback", wal, "")

	code, got = l.do(t, http.MethodPatch, "/api/feed/preferences", `{"sources":[{"publisher":"hacker news","preference":"mute"}]}`, ada)
	require.Equal(t, http.StatusOK, code, got)
	told("preferences", "", "")
	assert.Equal(t, []any{wal}, order("?order=for_you"))
	assert.Equal(t, []any{soil, wal}, order(""))
	assert.Equal(t, []any{wal}, order("?order=saved"))

	code, got = l.do(t, http.MethodPatch, "/api/feed/preferences", `{"discussion":true,"sources":[{"publisher":"Hacker News","preference":""}]}`, ada)
	require.Equal(t, http.StatusOK, code, got)
	told("preferences", "", "")

	code, found := l.do(t, http.MethodGet, "/api/search?q=watering", "", phone)
	require.Equal(t, http.StatusOK, code, found)
	assert.Equal(t, made["ref"], found["groups"].([]any)[0].(object)["hits"].([]any)[0].(object)["ref"])

	// The owner's turn waits unanswered, but with no Portal to hand it to no reply shows as awaited.
	c1, d := turn(wal, "Would wal2 help the watering log?", "web-1", "", http.StatusCreated)
	assert.Equal(t, object{"comments": 1.0, "unanswered": []any{c1}, "closed": false, "waiting": false, "handoff": ""}, d)
	told("comment", wal, c1)

	code, _ = l.do(t, http.MethodGet, "/api/feed/event-routes", "", claude)
	assert.Equal(t, http.StatusNotFound, code, "no portal_url, no events")

	// Restarted with Portal: the stream ends with the server, and only the writer binds.
	l.halt(t)
	s.ends(t)

	gw := newGateway(t, l.clock)
	l.start(t, true, gw.srv.URL)
	s = l.listen(t, phone)

	for _, who := range []string{ada, phone, l.tokens["tablet"]} {
		code, _ = l.do(t, http.MethodGet, "/api/feed/event-routes", "", who)
		assert.Equal(t, http.StatusForbidden, code)
	}

	gw.bind(t, l)
	l.run(t)
	assert.Empty(t, gw.bodies(), "a turn made before the route is not handed off")

	// A follow-up is queued with its turn and handed off once committed; sent again, it is the turn it made.
	c2, d := turn(wal, "And would it need a rebuild?", "web-2", c1, http.StatusCreated)
	assert.Equal(t, object{"comments": 2.0, "unanswered": []any{c1, c2}, "closed": false, "waiting": true, "handoff": "pending"}, d)
	told("comment", wal, c2)

	again, d := turn(wal, "And would it need a rebuild?", "web-2", c1, http.StatusOK)
	assert.Equal(t, c2, again)
	assert.Equal(t, "pending", d["handoff"])

	l.run(t)
	told("handoff", wal, c2)
	assert.Equal(t, "accepted", discussion(wal)["handoff"], "accepted, and still awaiting an answer")
	assert.True(t, discussion(wal)["waiting"].(bool))

	events := gw.taken(t)
	require.Len(t, events, 1, "one event, the replay queued none")

	for _, data := range events {
		assert.Equal(t, object{"story_id": wal, "comment_id": c2}, data, "the event holds ids alone")
	}

	// The assistant reads the story and replies once; the page that dropped its stream reads on from what it holds.
	post, line := call(t, writer, "get_feed_post", fmt.Sprintf(`{"story_id":%q}`, wal))
	require.Empty(t, line)

	thread := post["thread"].([]any)
	require.Len(t, thread, 2)
	assert.Equal(t, "And would it need a rebuild?", thread[1].(object)["text"])

	s.close()

	reply := func(turn, key, text string) object {
		t.Helper()

		texts = append(texts, text)
		got, line := call(t, writer, "reply_feed_comment", fmt.Sprintf(`{"story_id":%q,"comment_id":%q,"text":%q,"retry_key":%q}`, wal, turn, text, key))
		require.Empty(t, line)

		return got
	}

	r1 := reply(c2, "claude-r1", "No: wal2 converts the journal in place.")
	assert.Equal(t, "created", r1["status"])

	r1id := r1["comment"].(object)["comment_id"].(string)

	for key, status := range map[string]string{"claude-r1": "replayed", "claude-r2": "covered"} {
		got := reply(c2, key, "No: wal2 converts the journal in place.")
		assert.Equal(t, status, got["status"], key)
		assert.Equal(t, r1id, got["comment"].(object)["comment_id"], "the one reply")
	}

	s = l.listen(t, phone)
	code, page := l.do(t, http.MethodGet, "/api/feed/"+wal+"/comments?after="+c2, "", phone)
	require.Equal(t, http.StatusOK, code, page)
	require.Len(t, page["comments"], 1)
	assert.Equal(t, r1id, page["comments"].([]any)[0].(object)["comment_id"])
	assert.Equal(t, object{"comments": 3.0, "unanswered": []any{}, "closed": false, "waiting": false, "handoff": ""}, page["discussion"])

	// A turn answered before it is sent is cancelled, not sent.
	c3, d := turn(wal, "Should the backups move to wal2 too?", "web-3", r1id, http.StatusCreated)
	assert.Equal(t, "pending", d["handoff"])
	told("comment", wal, c3)

	r3 := reply(c3, "claude-r3", "Yes, once the journal has converted.")["comment"].(object)["comment_id"].(string)
	told("reply", wal, r3)

	l.run(t)
	assert.Len(t, gw.bodies(), 1)

	// A second story: a delivery that fails at once is tried again with the same bytes, and one refused fails.
	s1, _ := turn(soil, "Which radio do the boards use?", "web-4", "", http.StatusCreated)
	told("comment", soil, s1)
	gw.answer(http.StatusServiceUnavailable)
	l.run(t)
	assert.Equal(t, "pending", discussion(soil)["handoff"], "a delivery tried again is still pending")

	l.pass(time.Hour)
	l.run(t)
	told("handoff", soil, s1)
	assert.Equal(t, "accepted", discussion(soil)["handoff"])

	sent := gw.bodies()
	require.Len(t, sent, 3)
	assert.Equal(t, sent[1], sent[2], "the same bytes")

	s2, _ := turn(soil, "Could it run on the cabin's solar?", "web-5", s1, http.StatusCreated)
	told("comment", soil, s2)
	gw.answer(http.StatusBadRequest)
	l.run(t)
	told("handoff", soil, s2)
	assert.Equal(t, object{"comments": 2.0, "unanswered": []any{s1, s2}, "closed": false, "waiting": false, "handoff": "failed"}, discussion(soil),
		"the handoff failed, so no reply shows as awaited, and the turns stay unanswered")

	l.pass(time.Hour)
	l.run(t)
	assert.Len(t, gw.bodies(), 4, "a refusal is not tried again")

	// Portal is down until its route lapses: the turn waits on its retries, then fails with the route, which the open
	// page hears, and Portal binds the route again once it is back.
	lapsed, _ := turn(wal, "Is wal2 in a release yet?", "web-lapse", r3, http.StatusCreated)
	told("comment", wal, lapsed)
	gw.answer(http.StatusServiceUnavailable)
	l.run(t)
	assert.Equal(t, "pending", discussion(wal)["handoff"])

	l.pass(25 * time.Hour)
	l.run(t)
	told("handoff", wal, lapsed)
	assert.Equal(t, "failed", discussion(wal)["handoff"])
	gw.bind(t, l)

	// A turn queued as the server stops is handed off as it starts; restored from a snapshot taken while it waited, it is
	// sent again with its id and bytes, which the gateway takes as the event it kept.
	c4, _ := turn(wal, "How long does a conversion take?", "web-6", r3, http.StatusCreated)
	told("comment", wal, c4)

	b, err := backup.New(l.st.DB, l.dir, &config.Config{Timezone: "UTC", Backup: config.Backup{At: "03:00", Keep: 1}})
	require.NoError(t, err)

	snapshotPath, err := b.Run(t.Context(), filepath.Join(t.TempDir(), "backup"))
	require.NoError(t, err)

	snapshot, err := os.ReadFile(snapshotPath)
	require.NoError(t, err)

	l.halt(t)
	s.ends(t)
	l.start(t, true, gw.srv.URL)
	s = l.listen(t, phone)
	l.run(t)
	told("handoff", wal, c4)
	assert.Equal(t, "accepted", discussion(wal)["handoff"])
	require.Len(t, gw.taken(t), 3)

	l.halt(t)
	s.ends(t)

	for _, f := range []string{"recallsynapsis.db", "recallsynapsis.db-wal", "recallsynapsis.db-shm"} {
		require.NoError(t, os.RemoveAll(filepath.Join(l.dir, f)))
	}

	require.NoError(t, os.WriteFile(filepath.Join(l.dir, "recallsynapsis.db"), snapshot, 0o600)) //nolint:gosec // the test's own directory

	l.start(t, true, gw.srv.URL)
	s = l.listen(t, phone)
	assert.Equal(t, "pending", discussion(wal)["handoff"], "as the snapshot held it")

	l.run(t)
	told("handoff", wal, c4)
	assert.Equal(t, "accepted", discussion(wal)["handoff"])
	assert.Len(t, gw.taken(t), 3, "the event sent again is the one kept")

	sent = gw.bodies()
	assert.Equal(t, sent[len(sent)-2], sent[len(sent)-1])

	code, found = l.do(t, http.MethodGet, "/api/search?q=watering", "", phone)
	require.Equal(t, http.StatusOK, code, found)
	assert.Len(t, found["groups"], 1, "the restored index finds the story")

	// Switched off, the feed serves and sends nothing, keeps its stories, discussions and feedback, and ends its routes
	// with what waited on them; switched on, it gives back all it kept, sends nothing bound before, and hands off no
	// turn until Portal binds again, which replays nothing.
	paused, d := turn(wal, "Does it change the backups?", "web-paused", c4, http.StatusCreated)
	assert.Equal(t, "pending", d["handoff"])
	told("comment", wal, paused)

	l.halt(t)
	s.ends(t)
	l.start(t, false, gw.srv.URL)

	for _, rq := range []struct{ method, path, auth string }{
		{http.MethodGet, "/api/feed", phone},
		{http.MethodGet, "/api/feed/" + wal, phone},
		{http.MethodPost, "/api/feed/" + wal + "/comments", ada},
		{http.MethodGet, "/api/feed/event-routes", claude},
	} {
		code, _ = l.do(t, rq.method, rq.path, `{"text":"Hello?","retry_key":"web-off"}`, rq.auth)
		assert.Equal(t, http.StatusNotFound, code, rq.path)
	}

	code, found = l.do(t, http.MethodGet, "/api/search?q=watering", "", phone)
	require.Equal(t, http.StatusOK, code, found)
	assert.Empty(t, found["groups"])

	writer, err = l.connect(t, claude)
	require.NoError(t, err)

	tools, err := writer.ListTools(t.Context(), nil)
	require.NoError(t, err)

	for _, tl := range tools.Tools {
		assert.NotContains(t, tl.Name, "feed", "no tool of the feed while it is off")
	}

	l.run(t)

	l.halt(t)
	l.start(t, true, gw.srv.URL)
	s = l.listen(t, phone)

	before := len(gw.bodies())

	l.run(t)
	told("handoff", wal, paused)
	assert.Len(t, gw.bodies(), before, "the turn that waited as the feed was switched off is never sent")

	code, full := l.do(t, http.MethodGet, "/api/feed/"+wal, "", phone)
	require.Equal(t, http.StatusOK, code, full)
	assert.Len(t, full["thread"], 8)
	assert.NotNil(t, full["feedback"].(object)["bookmarked_at"])
	assert.Equal(t, object{"comments": 8.0, "unanswered": []any{lapsed, c4, paused}, "closed": false, "waiting": false, "handoff": "failed"},
		full["discussion"])

	fresh, d := turn(wal, "Still there?", "web-fresh", paused, http.StatusCreated)
	assert.Equal(t, []any{false, ""}, []any{d["waiting"], d["handoff"]}, "no route, so the turn is handed to none")
	told("comment", wal, fresh)

	gw.bind(t, l)
	l.run(t)
	assert.Len(t, gw.bodies(), before, "a new binding replays nothing")
	assert.Empty(t, discussion(wal)["handoff"])

	// Revoking the writer ends its route with what waits on it, so a turn's handoff fails, which the page hears at the
	// job's next run, nothing is sent, and the token reaches nothing more.
	c5, d := turn(wal, "And the search index?", "web-7", fresh, http.StatusCreated)
	assert.Equal(t, []any{true, "pending"}, []any{d["waiting"], d["handoff"]}, "bound again, a new turn is handed off")
	told("comment", wal, c5)

	code, text := l.raw(t, http.MethodDelete, fmt.Sprintf("/api/tokens/%d", l.ids["claude"]), "", ada)
	require.Equal(t, http.StatusNoContent, code, text)
	assert.Equal(t, []any{false, "failed"}, []any{discussion(wal)["waiting"], discussion(wal)["handoff"]})

	before = len(gw.bodies())

	l.run(t)
	told("handoff", wal, c5)
	assert.Len(t, gw.bodies(), before)

	code, _ = l.do(t, http.MethodGet, "/api/feed", "", claude)
	assert.Equal(t, http.StatusUnauthorized, code)

	_, err = l.connect(t, claude)
	require.Error(t, err)

	_, d = turn(wal, "Is anyone there?", "web-8", c5, http.StatusCreated)
	assert.Empty(t, d["handoff"], "no route to hand it to")

	// Nothing of the routes' key, the tokens or the discussion reaches an answer of a refusal, the log or a notification.
	l.mu.Lock()
	defer l.mu.Unlock()

	assert.Empty(t, l.sent, "the feed sends no notification")

	secrets := append([]string{gw.secret(), gw.secret()[len("whsec_"):], strings.TrimPrefix(claude, "Bearer "), strings.TrimPrefix(phone, "Bearer ")}, texts...)
	for _, secret := range secrets {
		assert.NotContains(t, logged.String(), secret)

		for _, answer := range l.refused {
			assert.NotContains(t, answer, secret)
		}
	}

	assert.NotContains(t, logged.String(), gw.route, "the route, a capability, is never logged")
	assert.Contains(t, logged.String(), "Portal refused it with 400")
}
