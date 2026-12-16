package feed_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/api"
	"github.com/mhersson/recallsynapsis/internal/auth"
	"github.com/mhersson/recallsynapsis/internal/config"
	"github.com/mhersson/recallsynapsis/internal/core"
	"github.com/mhersson/recallsynapsis/internal/feed"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/notes"
	"github.com/mhersson/recallsynapsis/internal/store"
)

type object = map[string]any

const password = "correct horse battery"

// passwordHash is password's hash, made once since each costs an argon2 run.
var passwordHash = sync.OnceValue(func() string {
	h, err := auth.HashPassword(password)
	if err != nil {
		panic(err)
	}

	return h
})

// experiment and idea are the synthetic stories of the tests: one that
// proposes an experiment for the project Garden, and one that proposes a new
// project.
const (
	experiment = `{"key":"lwn-sqlite-wal2","headline":"SQLite adds a second write-ahead log","publisher":"LWN",
		"summary":"The **wal2** mode switches between two logs, so a checkpoint never waits for a reader.",
		"url":"https://lwn.net/Articles/990001/?utm_source=rss","published":"2026-12-10",
		"sources":[{"publisher":"SQLite Forum","url":"https://sqlite.org/forum/forumpost/1"}],"tags":["sqlite"],
		"media":{"kind":"link","url":"https://youtu.be/dQw4w9WgXcQ","alt":"The talk that announced it"},
		"proposal":{"area":"garden","feature":"Try wal2 for the watering log","rationale":"Checkpoints stall the watering log at dawn.",
			"experiment":"Switch one sensor's log to wal2 for a week and count the stalls."}}`
	idea = `{"key":"hn-soil-sensors","headline":"Cheap soil sensors go open hardware","publisher":"Hacker News",
		"summary":"A maker publishes the boards and the firmware of a soil sensor that costs under 5 EUR.",
		"url":"https://news.ycombinator.com/item?id=4242","published":"2026-12-14","tags":["hardware"],
		"proposal":{"feature":"A sensor network for the allotment","rationale":"Open boards make ten sensors cheap enough to try."}}`
)

// storyID is the form of a story_id: a positive decimal.
var storyID = regexp.MustCompile(`^[1-9][0-9]*$`)

// fixture serves a database whose user ada has her personal area and the
// project Garden, with the tokens claude, the feed's writer, laptop, which
// writes, and phone, which reads, and whose user grace has her personal area
// and the token tablet, which writes. Notes is switched on beside the feed.
type fixture struct {
	h      http.Handler
	auth   *auth.Service
	tokens map[string]string // the Authorization header of each token, by its name
	users  map[string]int64
	writer int64
	garden int64
}

func newFixture(t *testing.T, on bool) *fixture {
	t.Helper()

	return newFixtureAt(t, on, "")
}

// newFixtureAt is newFixture with the feed's portal_url, "" for none.
func newFixtureAt(t *testing.T, on bool, portal string) *fixture {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "recallsynapsis.db"), slices.Concat(auth.Migrations, core.Migrations))
	require.NoError(t, err)

	t.Cleanup(func() { _ = st.Close() })

	f := &fixture{auth: auth.New(st, time.Now), tokens: map[string]string{}, users: map[string]int64{}}
	areas, users := core.New(st), f.users

	for _, name := range []string{"ada", "grace"} {
		var id int64
		require.NoError(t, st.QueryRowContext(t.Context(), `INSERT INTO users (name, created_at) VALUES (?, 0) RETURNING id`, name).Scan(&id))
		require.NoError(t, areas.EnsurePersonal(t.Context(), id))
		require.NoError(t, f.auth.SetPasswordHash(t.Context(), id, passwordHash()))

		users[name] = id
	}

	for _, tk := range []struct{ user, name, access string }{
		{"ada", "claude", "write"}, {"ada", "laptop", "write"}, {"ada", "phone", "read"}, {"grace", "tablet", "write"},
	} {
		made, text, err := f.auth.CreateToken(t.Context(), users[tk.user], tk.name, tk.access)
		require.NoError(t, err)

		if tk.name == "claude" {
			f.writer = made.ID
		}

		f.tokens[tk.name] = "Bearer " + text
	}

	garden, err := areas.CreateProject(t.Context(), module.Caller{UserID: users["ada"]}, "Garden", "")
	require.NoError(t, err)

	f.garden = garden.ID
	hub := api.NewHub(t.Context().Done())
	tables := map[string]map[string]any{"notes": {"enabled": true}, "feed": {"enabled": on, "writer_token": f.writer, "portal_url": portal}}

	ms, err := areas.LoadModules(t.Context(), []func(module.Deps) module.Module{notes.New, feed.New}, &config.Config{Modules: tables},
		module.Deps{Now: time.Now, Zone: time.UTC, Dir: t.TempDir(), Changed: hub.Changed})
	require.NoError(t, err)

	f.h = api.New(api.Deps{Auth: f.auth, Core: areas, Modules: ms, PublicURL: "https://recall.example.org", Hub: hub})

	return f
}

// signIn gives the session of the user named name, as do takes it.
func (f *fixture) signIn(t *testing.T, name string) string {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"name":"`+name+`","password":"`+password+`"}`))
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)

	return "Cookie " + cookies[0].Name + "=" + cookies[0].Value
}

// do serves one request with auth, a token's Authorization header or a
// session as signIn gives it, and decodes its answer.
func (f *fixture) do(t *testing.T, method, target, body, auth string) (int, object) {
	t.Helper()

	rec := f.send(t, method, target, body, auth)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var got object
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got), rec.Body.String())

	return rec.Code, got
}

// send serves one request with auth, as do takes it, and gives its answer as it is written.
func (f *fixture) send(t *testing.T, method, target, body, auth string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if cookie, ok := strings.CutPrefix(auth, "Cookie "); ok {
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-Recallsynapsis-CSRF", "1")
	} else {
		req.Header.Set("Authorization", auth)
	}

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

// publish publishes the story body with auth, which must make it, and gives it.
func (f *fixture) publish(t *testing.T, body, auth string) object {
	t.Helper()

	code, got := f.do(t, http.MethodPost, "/api/feed", body, auth)
	require.Equal(t, http.StatusCreated, code, got)
	assert.Equal(t, true, got["created"])
	assert.Regexp(t, storyID, got["story_id"])

	return got
}

// client connects the SDK's client to /mcp with the token named name.
func (f *fixture) client(t *testing.T, name string) *mcp.ClientSession {
	t.Helper()

	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(f.tokens[name])}, MaxRetries: -1,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

// bearer sends every request with itself as its Authorization header.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", string(b))

	return http.DefaultTransport.RoundTrip(r)
}

// call calls the tool through cs with the arguments of the JSON object args,
// and gives its answer, or the one line of its error.
func call(t *testing.T, cs *mcp.ClientSession, tool, args string) (object, string) {
	t.Helper()

	var in object
	require.NoError(t, json.Unmarshal([]byte(args), &in))

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	require.NoError(t, err)

	if res.IsError {
		require.Len(t, res.Content, 1)

		text, ok := res.Content[0].(*mcp.TextContent)
		require.True(t, ok, "%T", res.Content[0])
		assert.NotContains(t, text.Text, "\n")

		return nil, text.Text
	}

	b, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)

	var got object
	require.NoError(t, json.Unmarshal(b, &got))

	return got, ""
}

func stories(t *testing.T, list object) []object {
	t.Helper()

	raw, ok := list["stories"].([]any)
	require.True(t, ok, list)

	out := []object{}

	for _, s := range raw {
		out = append(out, s.(object))
	}

	return out
}

func TestOnlyTheWriterAndTheOwnersSessionPublish(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)

	for _, name := range []string{"phone", "laptop", "tablet"} {
		code, got := f.do(t, http.MethodPost, "/api/feed", experiment, f.tokens[name])
		assert.Equal(t, http.StatusForbidden, code, "%s: %v", name, got)
	}

	made := f.publish(t, experiment, f.tokens["claude"])
	assert.Equal(t, "claude", made["created_by"], "the writer's own name, from its token")
	assert.Equal(t, "https://lwn.net/Articles/990001/", made["url"])
	assert.Equal(t, object{"kind": "link", "url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "alt": "The talk that announced it", "video": true},
		made["media"])
	assert.Equal(t, object{
		"area": "garden", "feature": "Try wal2 for the watering log", "rationale": "Checkpoints stall the watering log at dawn.",
		"experiment": "Switch one sensor's log to wal2 for a week and count the stalls.",
	}, made["proposal"], "the suggestion apart from the facts")

	code, again := f.do(t, http.MethodPost, "/api/feed", experiment, f.tokens["claude"])
	require.Equal(t, http.StatusOK, code, again)
	assert.Equal(t, false, again["created"])
	assert.Equal(t, made["story_id"], again["story_id"], "a publication sent again is the story it made")

	mine := f.publish(t, idea, f.signIn(t, "ada"))
	assert.Equal(t, "web", mine["created_by"])
	assert.NotContains(t, mine["proposal"], "area", "a new project")

	cs := f.client(t, "claude")
	got, line := call(t, cs, "create_feed_post", experiment)
	require.Empty(t, line)
	assert.Equal(t, false, got["created"])
	assert.Equal(t, made["story_id"], got["story_id"])

	for _, name := range []string{"phone", "laptop"} {
		_, line := call(t, f.client(t, name), "create_feed_post", strings.Replace(idea, "hn-soil", "lobsters-soil", 1))
		assert.NotEmpty(t, line, name)
	}

	_, line = call(t, cs, "create_feed_post", strings.Replace(idea, `"key"`, `"created_by":"the owner","key"`, 1))
	assert.NotEmpty(t, line, "no input names a creator")

	code, got = f.do(t, http.MethodPost, "/api/feed", strings.Replace(idea, `"key"`, `"created_by":"the owner","key"`, 1), f.tokens["claude"])
	assert.Equal(t, http.StatusBadRequest, code, got)

	// Revoked, its name made again is another token, which is no writer.
	require.NoError(t, f.auth.DeleteToken(t.Context(), f.users["ada"], f.writer))

	_, text, err := f.auth.CreateToken(t.Context(), f.users["ada"], "claude", "write")
	require.NoError(t, err)

	code, got = f.do(t, http.MethodPost, "/api/feed", strings.Replace(idea, "hn-soil", "lobsters-soil", 1), "Bearer "+text)
	assert.Equal(t, http.StatusForbidden, code, got)

	code, list := f.do(t, http.MethodGet, "/api/feed", "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, list)
	assert.Len(t, stories(t, list), 2, "nothing refused was published")
}

func TestEveryTokenOfTheOwnerReadsAndNoOtherUser(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	exp, newer := f.publish(t, experiment, f.tokens["claude"]), f.publish(t, idea, f.tokens["claude"])
	path := fmt.Sprintf("/api/feed/%s", exp["story_id"])

	code, list := f.do(t, http.MethodGet, "/api/feed", "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, list)
	assert.Equal(t, []any{newer["story_id"], exp["story_id"]}, []any{stories(t, list)[0]["story_id"], stories(t, list)[1]["story_id"]})
	assert.Empty(t, list["next"])

	code, list = f.do(t, http.MethodGet, "/api/feed?limit=1", "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, list)
	assert.Equal(t, newer["story_id"], list["next"])

	code, list = f.do(t, http.MethodGet, "/api/feed?limit=1&before="+newer["story_id"].(string), "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, list)
	assert.Equal(t, exp["story_id"], stories(t, list)[0]["story_id"])

	code, list = f.do(t, http.MethodGet, "/api/feed?area=personal&q=sensor&from=2026-12-14&to=2026-12-14", "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, list)
	require.Len(t, stories(t, list), 1)
	assert.Equal(t, newer["story_id"], stories(t, list)[0]["story_id"])

	code, full := f.do(t, http.MethodGet, path, "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, full)
	assert.Equal(t, object{"slug": "garden", "name": "Garden", "archived": false}, full["area"])
	assert.Equal(t, []any{}, full["thread"])
	assert.Equal(t, []any{}, full["linked_from"])

	cs := f.client(t, "phone")
	got, line := call(t, cs, "list_feed_posts", `{"area":"garden"}`)
	require.Empty(t, line)
	require.Len(t, stories(t, got), 1)
	assert.Equal(t, exp["story_id"], stories(t, got)[0]["story_id"])

	got, line = call(t, cs, "get_feed_post", fmt.Sprintf(`{"story_id":%q}`, exp["story_id"]))
	require.Empty(t, line)
	assert.Equal(t, full, got, "a tool reads what the route reads")

	_, line = call(t, cs, "get_feed_post", fmt.Sprintf(`{"story_id":"feed:%s"}`, exp["story_id"]))
	assert.Contains(t, line, "story_id")

	tablet := f.tokens["tablet"]
	code, list = f.do(t, http.MethodGet, "/api/feed", "", tablet)
	require.Equal(t, http.StatusOK, code, list)
	assert.Empty(t, stories(t, list))

	for _, target := range []string{path, "/api/feed?before=" + exp["story_id"].(string), "/api/feed?area=garden"} {
		code, got := f.do(t, http.MethodGet, target, "", tablet)
		assert.Equal(t, http.StatusNotFound, code, "%s: %v", target, got)
	}

	code, found := f.do(t, http.MethodGet, "/api/search?q=wal2", "", tablet)
	require.Equal(t, http.StatusOK, code, found)
	assert.Equal(t, []any{}, found["groups"])

	_, line = call(t, f.client(t, "tablet"), "get_feed_post", fmt.Sprintf(`{"story_id":%q}`, exp["story_id"]))
	assert.Contains(t, line, "not found")
}

func TestARequestOutOfBoundsIsRefused(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	claude, phone := f.tokens["claude"], f.tokens["phone"]

	for _, tt := range []struct {
		name, method, target, body string
		status                     int
	}{
		{"a body over 1 MiB", http.MethodPost, "/api/feed", `{"key":"` + strings.Repeat("k", module.MaxBody) + `"}`, http.StatusRequestEntityTooLarge},
		{"a field no story has", http.MethodPost, "/api/feed", strings.Replace(idea, `"key"`, `"author":"the owner","key"`, 1), http.StatusBadRequest},
		{"two stories", http.MethodPost, "/api/feed", idea + idea, http.StatusBadRequest},
		{"a summary over its cap", http.MethodPost, "/api/feed", strings.Replace(idea, "A maker", strings.Repeat("é", 4001), 1), http.StatusBadRequest},
		{"too many tags", http.MethodPost, "/api/feed", strings.Replace(idea, `["hardware"]`, `["`+strings.Repeat(`t","`, 21)+`t"]`, 1), http.StatusBadRequest},
		{"no key", http.MethodPost, "/api/feed", strings.Replace(idea, `"key":"hn-soil-sensors",`, "", 1), http.StatusBadRequest},
		{"a page over its cap", http.MethodGet, "/api/feed?limit=51", "", http.StatusBadRequest},
		{"a page that is no number", http.MethodGet, "/api/feed?limit=many", "", http.StatusBadRequest},
		{"a ref for a story_id", http.MethodGet, "/api/feed?before=feed:1", "", http.StatusBadRequest},
		{"a day that is none", http.MethodGet, "/api/feed?from=2026-02-30", "", http.StatusBadRequest},
		{"a path that is no story_id", http.MethodGet, "/api/feed/abc", "", http.StatusNotFound},
		{"a story_id with a leading zero", http.MethodGet, "/api/feed/01", "", http.StatusNotFound},
		{"a story_id of none", http.MethodGet, "/api/feed/0", "", http.StatusNotFound},
		{"an order that is none", http.MethodGet, "/api/feed?order=best", "", http.StatusBadRequest},
		{"a story_id as Saved's next", http.MethodGet, "/api/feed?order=saved&before=1", "", http.StatusBadRequest},
		{"a review over its cap", http.MethodGet, "/api/feed/feedback?limit=51", "", http.StatusBadRequest},
		{"a review that is no number", http.MethodGet, "/api/feed/feedback?limit=all", "", http.StatusBadRequest},
	} {
		auth := phone
		if tt.method == http.MethodPost {
			auth = claude
		}

		code, got := f.do(t, tt.method, tt.target, tt.body, auth)
		assert.Equal(t, tt.status, code, "%s: %v", tt.name, got)
	}

	cs := f.client(t, "claude")
	_, line := call(t, cs, "create_feed_post", strings.Replace(idea, "A maker", strings.Repeat("é", 4001), 1))
	assert.Contains(t, line, "summary")

	_, line = call(t, cs, "list_feed_posts", `{"limit":51}`)
	assert.Contains(t, line, "limit")

	_, line = call(t, f.client(t, "phone"), "list_feed_feedback", `{"limit":51}`)
	assert.Contains(t, line, "limit")

	code, list := f.do(t, http.MethodGet, "/api/feed", "", phone)
	require.Equal(t, http.StatusOK, code, list)
	assert.Empty(t, stories(t, list))
}

// listen opens the event stream with the token auth, and gives each of its
// data lines in turn. The stream is open once its answer begins, so it hears
// every write after.
func (f *fixture) listen(t *testing.T, auth string) func() string {
	t.Helper()

	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/events", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", auth)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	lines := make(chan string)

	go func() {
		defer close(lines)

		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				select {
				case lines <- data:
				case <-t.Context().Done():
					return
				}
			}
		}
	}()

	return func() string {
		t.Helper()

		select {
		case line, ok := <-lines:
			require.True(t, ok, "the stream ended")

			return line
		case <-time.After(10 * time.Second):
			require.FailNow(t, "the stream sent nothing")
		}

		return ""
	}
}

func TestAPublishedStoryReachesItsOwnersStreamAlone(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	ada, grace := f.listen(t, f.tokens["phone"]), f.listen(t, f.tokens["tablet"])

	told := func(s object, area int64) string {
		return fmt.Sprintf(`{"module":"feed","kind":"story","id":%s,"area":%d,"story_id":%q}`, s["story_id"], area, s["story_id"])
	}

	exp := f.publish(t, experiment, f.tokens["claude"])
	code, _ := f.do(t, http.MethodPost, "/api/feed", experiment, f.tokens["claude"])
	require.Equal(t, http.StatusOK, code)

	newer := f.publish(t, idea, f.tokens["claude"])
	theirs := f.publish(t, idea, f.signIn(t, "grace"))

	assert.JSONEq(t, told(exp, f.garden), ada())
	assert.JSONEq(t, told(newer, 0), ada(), "a story sent again is told no more")
	assert.JSONEq(t, told(theirs, 0), grace(), "grace hears her own story alone")
}

func TestALinkToAStoryShowsItAndTheStoryListsTheLink(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	laptop := f.tokens["laptop"]
	exp, newer := f.publish(t, experiment, f.tokens["claude"]), f.publish(t, idea, f.tokens["claude"])

	code, note := f.do(t, http.MethodPost, "/api/notes", `{"title":"The wal2 plan","area":"garden"}`, laptop)
	require.Equal(t, http.StatusCreated, code, note)

	code, note = f.do(t, http.MethodPatch, fmt.Sprintf("/api/notes/%v", note["id"]), fmt.Sprintf(`{"revision":1,"links":[%q]}`, exp["ref"]), laptop)
	require.Equal(t, http.StatusOK, code, note)

	link := object{"ref": exp["ref"], "kind": "story", "state": "", "title": exp["headline"], "available": true}
	assert.Equal(t, []any{link}, note["links"])

	code, full := f.do(t, http.MethodGet, "/api/feed/"+exp["story_id"].(string), "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, full)
	assert.Equal(t, []any{object{"ref": note["ref"], "kind": "note", "state": "filed", "title": "The wal2 plan", "available": true}}, full["linked_from"])

	update := strings.Replace(strings.Replace(experiment, "lwn-sqlite-wal2", "lwn-sqlite-wal2-final", 1), `"key"`,
		fmt.Sprintf(`"predecessor":%q,"key"`, exp["story_id"]), 1)
	f.publish(t, update, f.tokens["claude"])

	code, note = f.do(t, http.MethodGet, fmt.Sprintf("/api/notes/%v", note["id"]), "", laptop)
	require.Equal(t, http.StatusOK, code, note)

	link["state"] = "updated"
	assert.Equal(t, []any{link}, note["links"], "a story an update follows")

	for q, want := range map[string]object{"watering": {"area": "garden", "ref": exp["ref"]}, "allotment": {"area": "personal", "ref": newer["ref"]}} {
		code, found := f.do(t, http.MethodGet, "/api/search?q="+q, "", f.tokens["phone"])
		require.Equal(t, http.StatusOK, code, found)

		groups := found["groups"].([]any)
		require.Len(t, groups, 1, q)

		group := groups[0].(object)
		assert.Equal(t, "feed", group["module"])

		hit := group["hits"].([]any)[0].(object)
		assert.Equal(t, want, object{"area": hit["area"], "ref": hit["ref"]}, q)
		assert.Equal(t, "story", hit["kind"])
	}
}

func TestAFeedSwitchedOffServesNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t, false)
	ada := f.signIn(t, "ada")

	for _, tt := range []struct{ method, target, body, auth string }{
		{http.MethodGet, "/api/feed", "", f.tokens["phone"]},
		{http.MethodGet, "/api/feed/1", "", f.tokens["phone"]},
		{http.MethodPost, "/api/feed", idea, f.tokens["claude"]},
		{http.MethodGet, "/api/feed/feedback", "", f.tokens["phone"]},
		{http.MethodPatch, "/api/feed/1/feedback", `{"vote":1}`, ada},
		{http.MethodGet, "/api/feed/preferences", "", ada},
		{http.MethodPatch, "/api/feed/preferences", `{"discussion":true}`, ada},
		{http.MethodPost, "/api/feed/1/comments", `{"text":"Hm.","retry_key":"k"}`, ada},
		{http.MethodGet, "/api/feed/1/comments", "", f.tokens["phone"]},
	} {
		code, got := f.do(t, tt.method, tt.target, tt.body, tt.auth)
		assert.Equal(t, http.StatusNotFound, code, "%s %s: %v", tt.method, tt.target, got)
	}

	res, err := f.client(t, "claude").ListTools(t.Context(), nil)
	require.NoError(t, err)

	for _, tl := range res.Tools {
		assert.NotContains(t, tl.Name, "feed", "no tool of the feed")
	}
}

func TestTheOwnersSessionAloneVotesSavesSwitchesAndClears(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	ada, phone := f.signIn(t, "ada"), f.tokens["phone"]
	next := f.listen(t, phone)
	exp := f.publish(t, experiment, f.tokens["claude"])
	id := exp["story_id"].(string)
	path := "/api/feed/" + id + "/feedback"
	told := func(kind string) string {
		return fmt.Sprintf(`{"module":"feed","kind":%q,"id":%s,"area":%d,"story_id":%q}`, kind, id, f.garden, id)
	}

	assert.JSONEq(t, told("story"), next())

	code, prefs := f.do(t, http.MethodGet, "/api/feed/preferences", "", ada)
	require.Equal(t, http.StatusOK, code, prefs)
	assert.Equal(t, object{"discussion": false, "sources": []any{}}, prefs, "the owner has not opted in to discussions")

	for _, name := range []string{"claude", "laptop", "phone"} {
		for _, req := range []struct{ method, target, body string }{
			{http.MethodPatch, path, `{"vote":1}`},
			{http.MethodPatch, "/api/feed/preferences", `{"discussion":true}`},
			{http.MethodGet, "/api/feed/preferences", ""},
		} {
			code, got := f.do(t, req.method, req.target, req.body, f.tokens[name])
			assert.Equal(t, http.StatusForbidden, code, "%s %s %s: %v", name, req.method, req.target, got)
		}
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, path, strings.NewReader(`{"vote":1}`))
	req.Header.Set("Cookie", strings.TrimPrefix(ada, "Cookie "))

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, "a session's change needs the CSRF header")

	code, got := f.do(t, http.MethodPatch, path, `{"vote":1}`, f.signIn(t, "grace"))
	assert.Equal(t, http.StatusNotFound, code, "grace finds no story of ada's: %v", got)

	for _, tt := range []struct{ target, body string }{
		{path, `{}`},
		{path, `{"vote":2}`},
		{path, `{"vote":"1"}`},
		{path, `{"vote":1,"closed":true}`},
		{path, `{"bookmarked":1}`},
		{path, `{"vote":1}{"vote":1}`},
		{"/api/feed/preferences", `{}`},
		{"/api/feed/preferences", `{"discussion":"yes"}`},
		{"/api/feed/preferences", `{"sources":[{"publisher":"LWN","preference":"love"}]}`},
		{"/api/feed/preferences", `{"sources":[{"publisher":"LWN","preference":"mute"}],"muted":true}`},
	} {
		code, got := f.do(t, http.MethodPatch, tt.target, tt.body, ada)
		assert.Equal(t, http.StatusBadRequest, code, "%s %s: %v", tt.target, tt.body, got)
	}

	code, got = f.do(t, http.MethodPatch, "/api/feed/abc/feedback", `{"vote":1}`, ada)
	assert.Equal(t, http.StatusNotFound, code, got)

	react := func(body string) object {
		t.Helper()

		code, got := f.do(t, http.MethodPatch, path, body, ada)
		require.Equal(t, http.StatusOK, code, got)
		assert.Equal(t, id, got["story_id"])

		return got
	}
	feedback := func(o object) object { return o["feedback"].(object) }
	tally := func(saved, up, down float64) object { return object{"saved": saved, "up": up, "down": down} }

	up := react(`{"vote":1}`)
	assert.InDelta(t, 1, feedback(up)["vote"], 0)
	assert.NotNil(t, feedback(up)["voted_at"])
	assert.Nil(t, feedback(up)["bookmarked_at"])
	assert.Equal(t, tally(0, 1, 0), up["counts"])
	assert.Equal(t, up, react(`{"vote":1}`), "a vote sent again stays as it was")

	saved := react(`{"bookmarked":true}`)
	assert.NotNil(t, feedback(saved)["bookmarked_at"])
	assert.Equal(t, feedback(up)["voted_at"], feedback(saved)["voted_at"])
	assert.Equal(t, saved, react(`{"bookmarked":true}`), "a bookmark sent again keeps its moment")

	down := react(`{"vote":-1}`)
	assert.InDelta(t, -1, feedback(down)["vote"], 0)
	assert.Equal(t, feedback(saved)["bookmarked_at"], feedback(down)["bookmarked_at"], "switching keeps the bookmark's place")
	assert.Equal(t, tally(1, 0, 1), down["counts"])

	// An agent reads the feedback, and changes none of it.
	cs := f.client(t, "phone")
	review, line := call(t, cs, "list_feed_feedback", `{}`)
	require.Empty(t, line)

	code, rest := f.do(t, http.MethodGet, "/api/feed/feedback", "", phone)
	require.Equal(t, http.StatusOK, code, rest)
	assert.Equal(t, rest, review, "the tool reads what the route reads")
	assert.Equal(t, []any{object{
		"story_id": id, "headline": exp["headline"], "publisher": "LWN", "tags": []any{"sqlite"}, "area": "garden", "feedback": feedback(down),
	}}, review["recent"])
	assert.Equal(t, object{
		"topics":  []any{object{"name": "sqlite", "votes": float64(-1), "weight": -0.25}},
		"sources": []any{object{"name": "LWN", "votes": float64(-1), "weight": -0.25}},
	}, review["preferences"])

	res, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)

	var tools []string

	for _, tl := range res.Tools {
		if strings.Contains(tl.Name, "feed") {
			tools = append(tools, tl.Name)
		}
	}

	assert.ElementsMatch(t, []string{"create_feed_post", "list_feed_posts", "get_feed_post", "reply_feed_comment", "list_feed_feedback"}, tools,
		"no tool votes, saves or sets a preference")

	cleared := react(`{"vote":0}`)
	assert.Equal(t, object{"bookmarked_at": feedback(saved)["bookmarked_at"], "vote": float64(0), "voted_at": nil, "closed_at": nil},
		feedback(cleared))
	assert.Equal(t, cleared, react(`{"vote":0}`))

	code, list := f.do(t, http.MethodGet, "/api/feed?order=saved", "", phone)
	require.Equal(t, http.StatusOK, code, list)
	require.Len(t, stories(t, list), 1)
	assert.Equal(t, feedback(cleared), stories(t, list)[0]["feedback"])
	assert.Equal(t, tally(1, 0, 0), list["counts"])

	unsaved := react(`{"bookmarked":false}`)
	assert.Equal(t, object{"bookmarked_at": nil, "vote": float64(0), "voted_at": nil, "closed_at": nil}, feedback(unsaved))

	code, list = f.do(t, http.MethodGet, "/api/feed?order=saved", "", phone)
	require.Equal(t, http.StatusOK, code, list)
	assert.Empty(t, stories(t, list))

	for range 5 {
		assert.JSONEq(t, told("feedback"), next(), "each change told once, and none as a comment")
	}

	mute := `{"discussion":false,"sources":[{"publisher":"LWN","preference":"mute"}]}`
	code, prefs = f.do(t, http.MethodPatch, "/api/feed/preferences", mute, ada)
	require.Equal(t, http.StatusOK, code, prefs)

	code, again := f.do(t, http.MethodPatch, "/api/feed/preferences", mute, ada)
	require.Equal(t, http.StatusOK, code, again)
	assert.Equal(t, prefs, again)

	code, got = f.do(t, http.MethodPatch, "/api/feed/preferences", `{"discussion":true}`, ada)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, true, got["discussion"])
	react(`{"vote":1}`)

	assert.JSONEq(t, `{"module":"feed","kind":"preferences","id":0,"area":0}`, next(), "a preference sent again is told no more")
	assert.JSONEq(t, `{"module":"feed","kind":"preferences","id":0,"area":0}`, next())
	assert.JSONEq(t, told("feedback"), next(), "opted in to discussions, a vote is still no comment")
}

func TestAMutedSourceLeavesForYouAloneAndSearchStaysOrdinary(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	ada, phone := f.signIn(t, "ada"), f.tokens["phone"]
	exp, newer := f.publish(t, experiment, f.tokens["claude"]), f.publish(t, idea, f.tokens["claude"])

	given := func(target string) []any {
		t.Helper()

		code, list := f.do(t, http.MethodGet, target, "", phone)
		require.Equal(t, http.StatusOK, code, list)

		out := []any{}
		for _, s := range stories(t, list) {
			out = append(out, s["story_id"])
		}

		return out
	}

	code, got := f.do(t, http.MethodPatch, "/api/feed/preferences", `{"sources":[{"publisher":"lwn","preference":"mute"}]}`, ada)
	require.Equal(t, http.StatusOK, code, got)

	assert.Equal(t, []any{newer["story_id"]}, given("/api/feed?order=for_you"))
	assert.Equal(t, []any{newer["story_id"], exp["story_id"]}, given("/api/feed"), "Latest keeps a muted source")
	assert.Equal(t, []any{exp["story_id"]}, given("/api/feed?q=wal2"))

	code, found := f.do(t, http.MethodGet, "/api/search?q=wal2", "", phone)
	require.Equal(t, http.StatusOK, code, found)
	require.Len(t, found["groups"], 1)
	assert.Equal(t, exp["ref"], found["groups"].([]any)[0].(object)["hits"].([]any)[0].(object)["ref"], "search finds a muted source's story")

	cs := f.client(t, "phone")
	list, line := call(t, cs, "list_feed_posts", `{"order":"for_you"}`)
	require.Empty(t, line)
	require.Len(t, stories(t, list), 1)
	assert.Equal(t, newer["story_id"], stories(t, list)[0]["story_id"])

	code, got = f.do(t, http.MethodPatch, "/api/feed/preferences", `{"sources":[{"publisher":"LWN","preference":""}]}`, ada)
	require.Equal(t, http.StatusOK, code, got)

	code, first := f.do(t, http.MethodGet, "/api/feed?order=for_you&limit=1", "", phone)
	require.Equal(t, http.StatusOK, code, first)
	require.NotEmpty(t, first["next"])

	code, second := f.do(t, http.MethodGet, "/api/feed?order=for_you&limit=1&before="+first["next"].(string), "", phone)
	require.Equal(t, http.StatusOK, code, second)
	assert.Empty(t, second["next"])
	assert.ElementsMatch(t, []any{exp["story_id"], newer["story_id"]},
		[]any{stories(t, first)[0]["story_id"], stories(t, second)[0]["story_id"]}, "each story once, read again unmuted")

	code, got = f.do(t, http.MethodGet, "/api/feed?order=for_you&before="+exp["story_id"].(string), "", phone)
	assert.Equal(t, http.StatusBadRequest, code, "a story_id is Latest's next alone: %v", got)

	_, line = call(t, cs, "list_feed_posts", fmt.Sprintf(`{"order":"saved","before":%q}`, first["next"]))
	assert.Contains(t, line, "before", "For you's next is not Saved's")
}

func TestTheOwnersSessionAloneCommentsAndTheWriterAloneReplies(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	ada := f.signIn(t, "ada")
	id := f.publish(t, experiment, f.tokens["claude"])["story_id"].(string)
	path := "/api/feed/" + id + "/comments"
	turn := `{"text":"Is wal2 **stable**?","retry_key":"turn-1"}`

	for _, name := range []string{"claude", "laptop", "phone"} {
		code, got := f.do(t, http.MethodPost, path, turn, f.tokens[name])
		assert.Equal(t, http.StatusForbidden, code, "no token speaks as the owner: %s: %v", name, got)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(turn))
	req.Header.Set("Cookie", strings.TrimPrefix(ada, "Cookie "))

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, "a session's comment needs the CSRF header")

	code, got := f.do(t, http.MethodPost, path, turn, f.signIn(t, "grace"))
	assert.Equal(t, http.StatusNotFound, code, "grace finds no story of ada's: %v", got)

	for _, body := range []string{
		`{"text":"Hi.","retry_key":"k","kind":"agent"}`,
		`{"text":"Hi.","retry_key":"k","author":"claude"}`,
		`{"text":"Hi.","retry_key":"k","label":"Claude"}`,
		`{"text":"Hi.","retry_key":"k","answers":"1"}`,
		`{"text":"Hi.","retry_key":"k"}{"text":"Hi.","retry_key":"k"}`,
		`{"text":"` + strings.Repeat("é", 4001) + `","retry_key":"k"}`,
		`{"text":"Hi."}`,
		`{"text":"Hi.","retry_key":"k","parent":1}`,
		`{"text":"Hi.","retry_key":"k","parent":"abc"}`,
		`{"text":"Hi.","retry_key":"k","parent":"999"}`,
	} {
		code, got := f.do(t, http.MethodPost, path, body, ada)
		assert.Equal(t, http.StatusBadRequest, code, "%s: %v", body, got)
	}

	code, got = f.do(t, http.MethodPost, path, `{"text":"`+strings.Repeat("k", module.MaxBody)+`"}`, ada)
	assert.Equal(t, http.StatusRequestEntityTooLarge, code, got)

	next, theirs := f.listen(t, f.tokens["phone"]), f.listen(t, f.tokens["tablet"])
	told := func(kind string, c object) string {
		return fmt.Sprintf(`{"module":"feed","kind":%q,"id":%s,"area":%d,"story_id":%q,"comment_id":%q}`, kind, id, f.garden, id, c["comment_id"])
	}

	code, made := f.do(t, http.MethodPost, path, turn, ada)
	require.Equal(t, http.StatusCreated, code, made)
	assert.Equal(t, "created", made["status"])

	o1 := made["comment"].(object)
	assert.Regexp(t, storyID, o1["comment_id"])
	assert.Equal(t, object{
		"comment_id": o1["comment_id"], "story_id": id, "kind": "owner", "author": "web", "label": "Owner", "text": "Is wal2 **stable**?",
		"parent": "", "answers": "", "retry_key": "turn-1", "at": o1["at"],
	}, o1)
	assert.Equal(t, object{"comments": float64(1), "unanswered": []any{o1["comment_id"]}, "closed": false, "waiting": false, "handoff": ""}, made["discussion"],
		"no reply is awaited while the owner has not opted in")
	assert.JSONEq(t, told("comment", o1), next())

	code, again := f.do(t, http.MethodPost, path, turn, ada)
	require.Equal(t, http.StatusOK, code, again)
	assert.Equal(t, "replayed", again["status"])
	assert.Equal(t, o1, again["comment"], "a retry gives the turn it made")

	code, got = f.do(t, http.MethodPost, path, `{"text":"Changed.","retry_key":"turn-1"}`, ada)
	assert.Equal(t, http.StatusConflict, code, got)

	reply := fmt.Sprintf(`{"story_id":%q,"comment_id":%q,"text":"Yes, since 3.50.","retry_key":"reply-1"}`, id, o1["comment_id"])

	for _, name := range []string{"laptop", "phone"} {
		_, line := call(t, f.client(t, name), "reply_feed_comment", reply)
		assert.NotEmpty(t, line, "only the writer replies: %s", name)
	}

	cs := f.client(t, "claude")

	for _, field := range []string{`"label":"Owner"`, `"kind":"owner"`, `"author":"web"`} {
		_, line := call(t, cs, "reply_feed_comment", strings.Replace(reply, `"text"`, field+`,"text"`, 1))
		assert.NotEmpty(t, line, "no input names its author: %s", field)
	}

	got, line := call(t, cs, "reply_feed_comment", reply)
	require.Empty(t, line)
	assert.Equal(t, "created", got["status"])

	a1 := got["comment"].(object)
	assert.Equal(t, object{
		"comment_id": a1["comment_id"], "story_id": id, "kind": "agent", "author": "claude", "label": "Assistant", "text": "Yes, since 3.50.",
		"parent": o1["comment_id"], "answers": o1["comment_id"], "retry_key": "reply-1", "at": a1["at"],
	}, a1, "the writer, by its token, under the turn it answers")
	assert.Equal(t, object{"comments": float64(2), "unanswered": []any{}, "closed": false, "waiting": false, "handoff": ""}, got["discussion"])
	assert.JSONEq(t, told("reply", a1), next())

	again, line = call(t, cs, "reply_feed_comment", reply)
	require.Empty(t, line)
	assert.Equal(t, object{"status": "replayed", "comment": a1, "discussion": got["discussion"]}, again)

	again, line = call(t, cs, "reply_feed_comment", strings.Replace(reply, "reply-1", "reply-2", 1))
	require.Empty(t, line)
	assert.Equal(t, object{"status": "covered", "comment": a1, "discussion": got["discussion"]}, again, "a delayed reply writes nothing")

	code, full := f.do(t, http.MethodGet, "/api/feed/"+id, "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, full)
	assert.Equal(t, []any{o1, a1}, full["thread"])
	assert.Equal(t, got["discussion"], full["discussion"])
	assert.Equal(t, []any{object{"publisher": "SQLite Forum", "url": "https://sqlite.org/forum/forumpost/1"}}, full["sources"])
	assert.Equal(t, object{"slug": "garden", "name": "Garden", "archived": false}, full["area"])

	read, line := call(t, f.client(t, "phone"), "get_feed_post", fmt.Sprintf(`{"story_id":%q}`, id))
	require.Empty(t, line)
	assert.Equal(t, full, read, "a tool reads what the route reads")

	code, made = f.do(t, http.MethodPost, path, fmt.Sprintf(`{"text":"And over NFS?","retry_key":"turn-2","parent":%q}`, a1["comment_id"]), ada)
	require.Equal(t, http.StatusCreated, code, made)

	o2 := made["comment"].(object)
	assert.Equal(t, a1["comment_id"], o2["parent"], "a follow-up under the reply")
	assert.JSONEq(t, told("comment", o2), next())

	// Revoked, the writer replies no more, and its name made again is another token.
	require.NoError(t, f.auth.DeleteToken(t.Context(), f.users["ada"], f.writer))

	followUp := fmt.Sprintf(`{"story_id":%q,"comment_id":%q,"text":"It locks badly.","retry_key":"reply-3"}`, id, o2["comment_id"])

	var args object
	require.NoError(t, json.Unmarshal([]byte(followUp), &args))

	_, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "reply_feed_comment", Arguments: args})
	require.Error(t, err, "a revoked token reaches no tool")

	_, text, err := f.auth.CreateToken(t.Context(), f.users["ada"], "claude", "write")
	require.NoError(t, err)

	f.tokens["remade"] = "Bearer " + text
	_, line = call(t, f.client(t, "remade"), "reply_feed_comment", followUp)
	assert.NotEmpty(t, line, "a token made again under the writer's name is no writer")

	code, page := f.do(t, http.MethodGet, path+"?after="+a1["comment_id"].(string), "", f.tokens["phone"])
	require.Equal(t, http.StatusOK, code, page)
	assert.Equal(t, []any{o2}, page["comments"], "nothing refused was written")
	assert.Equal(t, []any{o2["comment_id"]}, page["discussion"].(object)["unanswered"])

	_, listed := f.do(t, http.MethodGet, "/api/feed", "", ada)
	assert.EqualValues(t, 3, stories(t, listed)[0]["comments"])

	mine := f.publish(t, idea, f.signIn(t, "grace"))
	assert.JSONEq(t, fmt.Sprintf(`{"module":"feed","kind":"story","id":%s,"area":0,"story_id":%q}`, mine["story_id"], mine["story_id"]), theirs(),
		"grace's stream heard none of ada's discussion")
}

func TestAPageOfADiscussionReadsOnFromWhatTheStreamTold(t *testing.T) {
	t.Parallel()

	f := newFixture(t, true)
	ada, phone := f.signIn(t, "ada"), f.tokens["phone"]
	id := f.publish(t, experiment, f.tokens["claude"])["story_id"].(string)
	path := "/api/feed/" + id + "/comments"

	code, got := f.do(t, http.MethodPatch, "/api/feed/preferences", `{"discussion":true}`, ada)
	require.Equal(t, http.StatusOK, code, got)

	listen := f.listen(t, phone)
	heard := func() object {
		t.Helper()

		var c object
		require.NoError(t, json.Unmarshal([]byte(listen()), &c))

		return c
	}
	say := func(text, key string) object {
		t.Helper()

		code, made := f.do(t, http.MethodPost, path, fmt.Sprintf(`{"text":%q,"retry_key":%q}`, text, key), ada)
		require.Equal(t, http.StatusCreated, code, made)

		return made["comment"].(object)
	}
	page := func(query string) object {
		t.Helper()

		code, got := f.do(t, http.MethodGet, path+query, "", phone)
		require.Equal(t, http.StatusOK, code, got)

		return got
	}
	// With no portal_url no turn is handed off, so no reply shows as awaited.
	state := func(comments int, unanswered ...any) object {
		return object{"comments": float64(comments), "unanswered": append([]any{}, unanswered...), "closed": false, "waiting": false, "handoff": ""}
	}

	o1, o2 := say("Does it need a rebuild?", "o1"), say("And over NFS?", "o2")

	for _, o := range []object{o1, o2} {
		c := heard()
		assert.Equal(t, []any{"comment", o["comment_id"]}, []any{c["kind"], c["comment_id"]}, "each turn told")
	}

	first := page("?limit=1")
	assert.Equal(t, []any{o1}, first["comments"])
	assert.Equal(t, o1["comment_id"], first["next"])
	assert.Equal(t, state(2, o1["comment_id"], o2["comment_id"]), first["discussion"])

	rest := page("?after=" + first["next"].(string))
	assert.Equal(t, []any{o2}, rest["comments"])
	assert.Empty(t, rest["next"])

	cs := f.client(t, "claude")
	reply := func(turn object, key string) {
		t.Helper()

		_, line := call(t, cs, "reply_feed_comment", fmt.Sprintf(`{"story_id":%q,"comment_id":%q,"text":"Answered.","retry_key":%q}`,
			id, turn["comment_id"], key))
		require.Empty(t, line)
	}

	reply(o1, "r1")

	told := heard()
	assert.Equal(t, "reply", told["kind"], "a reply is told as no turn")

	since := page("?after=" + o2["comment_id"].(string))
	require.Len(t, since["comments"], 1)
	assert.Equal(t, told["comment_id"], since["comments"].([]any)[0].(object)["comment_id"], "the page reads what the stream told")
	assert.Equal(t, state(3, o2["comment_id"]), since["discussion"], "the later turn stays unanswered")

	reply(o2, "r2")
	heard()
	assert.Equal(t, state(4), page("?after=" + told["comment_id"].(string))["discussion"])

	for target, status := range map[string]int{
		path + "?limit=51":       http.StatusBadRequest,
		path + "?limit=many":     http.StatusBadRequest,
		path + "?after=abc":      http.StatusBadRequest,
		path + "?after=0":        http.StatusBadRequest,
		"/api/feed/abc/comments": http.StatusNotFound,
		"/api/feed/99/comments":  http.StatusNotFound,
	} {
		code, got := f.do(t, http.MethodGet, target, "", phone)
		assert.Equal(t, status, code, "%s: %v", target, got)
	}

	code, got = f.do(t, http.MethodGet, path, "", f.tokens["tablet"])
	assert.Equal(t, http.StatusNotFound, code, "grace reads no discussion of ada's: %v", got)
}

func TestTheWritersTokenAloneBindsTheFeedsEventsOverREST(t *testing.T) {
	t.Parallel()

	f := newFixtureAt(t, true, "http://127.0.0.1:9")
	cookie, writer := f.signIn(t, "ada"), f.tokens["claude"]

	const (
		base  = "/api/feed/event-routes"
		route = base + "/0123456789abcdef0123456789abcdef"
		key   = "whsec_AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	)

	bind := func(fields string) string {
		return `{"name":"feed.comment.created","arguments":{},"expires_at":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"` + fields + `}`
	}

	for name, auth := range map[string]string{
		"the session": cookie, "a write token": f.tokens["laptop"], "a read token": f.tokens["phone"],
		"another user's token": f.tokens["tablet"],
	} {
		for _, rq := range [][3]string{{http.MethodGet, base, ""}, {http.MethodPut, route, bind(`,"secret":"` + key + `"`)}, {http.MethodDelete, route, ""}} {
			assert.Equal(t, http.StatusForbidden, f.send(t, rq[0], rq[1], rq[2], auth).Code, "%s: %s", name, rq[0])
		}
	}

	code, got := f.do(t, http.MethodGet, base, "", writer)
	require.Equal(t, http.StatusOK, code, got)
	assert.Equal(t, object{"events": []any{}}, got, "no event while the owner has not opted in")
	assert.Equal(t, http.StatusForbidden, f.send(t, http.MethodPut, route, bind(`,"secret":"`+key+`"`), writer).Code)

	code, _ = f.do(t, http.MethodPatch, "/api/feed/preferences", `{"discussion":true}`, cookie)
	require.Equal(t, http.StatusOK, code)

	code, got = f.do(t, http.MethodGet, base, "", writer)
	require.Equal(t, http.StatusOK, code, got)

	events, _ := got["events"].([]any)
	require.Len(t, events, 1)

	definition, _ := events[0].(object)
	assert.NotEmpty(t, definition["description"])
	delete(definition, "description")

	decimal := object{"type": "string", "pattern": "^[1-9][0-9]*$"}

	for _, field := range []string{"story_id", "comment_id"} {
		props := definition["payloadSchema"].(object)["properties"].(object)[field].(object)
		assert.NotEmpty(t, props["description"], field)
		delete(props, "description")
	}

	assert.Equal(t, object{
		"name":          "feed.comment.created",
		"delivery":      []any{"webhook"},
		"inputSchema":   object{"type": "object", "properties": object{}, "additionalProperties": false},
		"payloadSchema": object{"type": "object", "properties": object{"story_id": decimal, "comment_id": decimal}, "required": []any{"story_id", "comment_id"}, "additionalProperties": false},
	}, definition)

	for _, refused := range []struct {
		body   string
		status int
	}{
		{bind(`,"secret":"` + key + `","url":"https://elsewhere.example"`), http.StatusBadRequest},
		{bind(`,"secret":"` + key + `","callback":"https://elsewhere.example"`), http.StatusBadRequest},
		{bind(`,"secret":"whsec_short"`), http.StatusBadRequest},
		{strings.Replace(bind(`,"secret":"`+key+`"`), `{}`, `{"story_id":"1"}`, 1), http.StatusBadRequest},
	} {
		rec := f.send(t, http.MethodPut, route, refused.body, writer)
		assert.Equal(t, refused.status, rec.Code, refused.body)
		assert.NotContains(t, rec.Body.String(), "AAECAwQF", "no answer quotes the key")
	}

	for range 2 {
		rec := f.send(t, http.MethodPut, route, bind(`,"secret":"`+key+`"`), writer)
		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String(), "bound or refreshed")
	}

	rec := f.send(t, http.MethodPut, route, bind(`,"secret":"whsec_`+strings.Repeat("A", 43)+`="`), writer)
	assert.Equal(t, http.StatusConflict, rec.Code, "a route keeps its key")

	for range 2 {
		assert.Equal(t, http.StatusNoContent, f.send(t, http.MethodDelete, route, "", writer).Code, "stopped, and stopped again")
	}

	none := newFixtureAt(t, true, "")
	code, got = none.do(t, http.MethodGet, base, "", none.tokens["claude"])
	assert.Equal(t, http.StatusNotFound, code, "a feed with no portal_url delivers no events: %v", got)

	off := newFixtureAt(t, false, "http://127.0.0.1:9")
	code, _ = off.do(t, http.MethodGet, base, "", off.tokens["claude"])
	assert.Equal(t, http.StatusNotFound, code, "a feed switched off serves no route")
}
