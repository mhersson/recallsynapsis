package feed

import (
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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mhersson/recallsynapsis/internal/auth"
	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

// maxEvent is the largest body Portal takes, 256 KiB.
const maxEvent = 256 << 10

// portal is a fake Portal's private listener. It checks each delivery as the
// contract has it, against its own clock, keeps each event once by its route
// and id, and answers first what the test asks of it, in order: a status, 0
// to drop the connection, or 307 to send it elsewhere.
type portal struct {
	srv       *httptest.Server
	elsewhere *httptest.Server // where a redirect points, which no delivery may reach
	clock     atomic.Int64     // the Unix second it checks a timestamp against

	mu      sync.Mutex
	keys    map[string][]byte // each route's key, as Portal made it
	retired map[string]bool
	kept    map[string][]byte // each body accepted, by route and event id
	got     []arrival         // every request, in order
	answers []int
	hold    chan struct{} // when set, an accepted delivery is answered only once it closes
	arrived chan struct{} // told of each delivery hold holds
}

// arrival is one request Portal got.
type arrival struct {
	path   string
	header http.Header
	body   []byte
}

func (p *portal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, maxEvent+1))

	p.mu.Lock()
	p.got = append(p.got, arrival{r.URL.Path, r.Header.Clone(), body})

	var status int
	if len(p.answers) > 0 {
		status, p.answers = p.answers[0], p.answers[1:]
	} else {
		status = p.accept(r, body)
	}

	hold, arrived := p.hold, p.arrived
	p.mu.Unlock()

	switch {
	case hold != nil:
		arrived <- struct{}{}

		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	case status == 0:
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}

		return
	case status == http.StatusTemporaryRedirect:
		http.Redirect(w, r, p.elsewhere.URL+r.URL.Path, status) //nolint:gosec // to the test's own server

		return
	}

	w.WriteHeader(status)
}

// accept is Portal's check of a delivery: 204 once it keeps the event or
// for an identical replay, 409 for another body under a kept id, and 410 for
// a retired route.
func (p *portal) accept(r *http.Request, body []byte) int {
	route, ok := strings.CutPrefix(r.URL.Path, "/internal/events/v1/")
	key, known := p.keys[route]
	id, stamp := r.Header.Get("webhook-id"), r.Header.Get("webhook-timestamp")
	at, err := strconv.ParseInt(stamp, 10, 64)

	var e struct {
		EventID string `json:"eventId"`
	}

	switch {
	case !ok || r.Method != http.MethodPost || r.Header.Get("X-MCP-Subscription-Id") != route || len(body) > maxEvent:
		return http.StatusBadRequest
	case p.retired[route]:
		return http.StatusGone
	case !known:
		return http.StatusNotFound
	case err != nil || max(at-p.clock.Load(), p.clock.Load()-at) > 300 || !verify(key, id, stamp, body, r.Header.Get("webhook-signature")):
		return http.StatusUnauthorized
	case json.Unmarshal(body, &e) != nil || e.EventID != id:
		return http.StatusBadRequest
	}

	if was, ok := p.kept[route+" "+id]; ok {
		if bytes.Equal(was, body) {
			return http.StatusNoContent
		}

		return http.StatusConflict
	}

	p.kept[route+" "+id] = body

	return http.StatusNoContent
}

// verify is Portal's check of a webhook-signature: v1, then the padded
// base64 of HMAC-SHA256 under key of id.timestamp.body, in constant time.
func verify(key []byte, id, timestamp string, body []byte, signature string) bool {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(id + "." + timestamp + "."))
	_, _ = mac.Write(body)

	for s := range strings.FieldsSeq(signature) {
		if b64, ok := strings.CutPrefix(s, "v1,"); ok {
			if got, err := base64.StdEncoding.DecodeString(b64); err == nil && hmac.Equal(got, mac.Sum(nil)) {
				return true
			}
		}
	}

	return false
}

// requests gives what Portal got, in order.
func (p *portal) requests() []arrival {
	p.mu.Lock()
	defer p.mu.Unlock()

	return slices.Clone(p.got)
}

// answer has Portal answer the next deliveries with statuses, in order.
func (p *portal) answer(statuses ...int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.answers = append(p.answers, statuses...)
}

// portal serves a fake Portal and points the feed at it, with ada's token
// writer, the feed's writer, as Portal's token, beside her token writer+1,
// and ada opted in to discussions. The wake the feed holds as it starts is
// taken, so a test sees each wake that follows.
func (fx *fixture) portal(t *testing.T) *portal {
	t.Helper()

	p := &portal{keys: map[string][]byte{}, retired: map[string]bool{}, kept: map[string][]byte{}}
	p.srv, p.elsewhere = httptest.NewServer(p), httptest.NewServer(p)
	t.Cleanup(p.srv.Close)
	t.Cleanup(p.elsewhere.Close)

	fx.feed.settings.PortalURL = p.srv.URL

	for id, name := range map[int64]string{writer: "claude", writer + 1: "laptop"} {
		_, err := fx.st.ExecContext(t.Context(), `INSERT INTO api_tokens (id, user_id, name, access, token_hash, created_at)
			VALUES (?, ?, ?, 'write', ?, 0)`, id, fx.users["ada"], name, name)
		require.NoError(t, err)
	}

	_, err := fx.feed.setControls(fx.as("ada", "web"), adjust{Discussion: new(true)})
	require.NoError(t, err)

	woken(fx)

	return p
}

// woken reports whether the delivery job was woken, and takes the wake.
func woken(fx *fixture) bool {
	select {
	case <-fx.feed.events.wake:
		return true
	default:
		return false
	}
}

// random gives n random bytes.
func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)

	return b
}

// secret is key as Portal sends it.
func secret(key []byte) string { return "whsec_" + base64.StdEncoding.EncodeToString(key) }

// until is a binding of key until the moment at.
func until(key []byte, at time.Time) binding {
	return binding{Name: eventName, Arguments: &struct{}{}, ExpiresAt: at.UTC().Format(time.RFC3339), Secret: secret(key)}
}

// bind binds a new route of ada's to a new key, which p keeps, until an hour
// after the fixture's clock, as the writer, and gives the route.
func (fx *fixture) bind(t *testing.T, p *portal) string {
	t.Helper()

	route, key := hex.EncodeToString(random(16)), random(32)
	require.NoError(t, fx.feed.bind(fx.as("ada", "claude"), route, until(key, fx.now.Add(time.Hour))))

	p.mu.Lock()
	p.keys[route] = key
	p.mu.Unlock()

	return route
}

// run runs the delivery job once, at the fixture's clock, which p checks against.
func (fx *fixture) run(t *testing.T, p *portal) {
	t.Helper()

	p.clock.Store(fx.now.Unix())
	require.NoError(t, fx.feed.deliver(t.Context()))
}

// restart opens fx's data directory again, as the binary does after a stop,
// with a feed of its own that delivers to p, and gives it.
func (fx *fixture) restart(t *testing.T, p *portal) *fixture {
	t.Helper()

	again := openFixture(t, fx.dir)
	again.users, again.now = fx.users, fx.now
	again.load(t, true)
	again.feed.settings.PortalURL = p.srv.URL

	return again
}

// delivery is a row of feed_deliveries.
type delivery struct {
	Route, Event, State string
	Attempts            int
	NextAt              time.Time
	Error               string
}

func (fx *fixture) deliveries(t *testing.T) []delivery {
	t.Helper()

	rs, err := fx.st.QueryContext(t.Context(), `SELECT route, event, state, attempts, next_at, error FROM feed_deliveries ORDER BY event, route`)
	require.NoError(t, err)

	defer rs.Close()

	var out []delivery

	for rs.Next() {
		var (
			d  delivery
			at int64
		)

		require.NoError(t, rs.Scan(&d.Route, &d.Event, &d.State, &d.Attempts, &at, &d.Error))
		d.NextAt = time.UnixMilli(at).UTC()
		out = append(out, d)
	}

	require.NoError(t, rs.Err())

	return out
}

// body is the body kept for the event with the id.
func (fx *fixture) body(t *testing.T, id string) []byte {
	t.Helper()

	var b []byte
	require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT body FROM feed_events WHERE id = ?`, id).Scan(&b))

	return b
}

func TestTheSharedVectorSignsAndAByteChangedDoesNot(t *testing.T) {
	t.Parallel()

	const line = `{"eventId":"evt_42","name":"feed.comment.created","timestamp":"2026-10-01T00:00:00Z",` +
		`"data":{"story_id":"17","comment_id":"42"},"cursor":null}`

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}

	body, err := json.Marshal(event{
		ID: "evt_42", Name: eventName, Timestamp: time.Unix(1790812800, 0).UTC().Format(time.RFC3339),
		Data: payload{"17", "42"},
	})
	require.NoError(t, err)
	assert.True(t, bytes.Equal([]byte(line), body), "the feed writes an event as the contract's example, byte for byte: %s", body)

	want := "v1,0Hs9E7vsOooTkbUWkob8/7GTjbXQNhiwvTLM91r3VgU="
	assert.Equal(t, want, sign(key, "evt_42", 1790812800, body))
	assert.True(t, verify(key, "evt_42", "1790812800", body, want))

	for _, i := range []int{0, len(line) / 2, len(line) - 1} {
		mutated := []byte(line)
		mutated[i] ^= 1

		assert.NotEqual(t, want, sign(key, "evt_42", 1790812800, mutated), "byte %d", i)
		assert.False(t, verify(key, "evt_42", "1790812800", mutated, want), "byte %d", i)
	}

	assert.NotEqual(t, want, sign(key, "evt_42", 1790812801, body), "the timestamp is signed too")
}

func TestAPortalIsPrivateOrOnThisHost(t *testing.T) {
	t.Parallel()

	for _, s := range []string{"https://portal.lan", "https://portal.lan:8443", "http://127.0.0.1:8090", "http://[::1]:8090"} {
		require.NoError(t, (&settings{PortalURL: s}).Check(), s)
	}

	for _, s := range []string{
		"http://portal.lan:8090", "http://localhost:8090", "https://portal.lan/", "https://portal.lan/internal", "https://ada@portal.lan",
		"https://portal.lan?x=1", "ftp://portal.lan", "portal.lan", "HTTPS://portal.lan",
	} {
		err := (&settings{PortalURL: s}).Check()
		require.Error(t, err, s)
		assert.True(t, strings.HasPrefix(err.Error(), "portal_url: "), "the key is named: %v", err)
	}
}

func TestANewOwnerTurnIsQueuedWithItAndDeliveredSignedOnceCommitted(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	route := fx.bind(t, p)

	// A route Portal let expire takes no event.
	lapsed := hex.EncodeToString(random(16))
	require.NoError(t, fx.feed.bind(fx.as("ada", "claude"), lapsed, until(random(32), fx.now.Add(time.Minute))))

	s := fx.make(t, "ada", news("wal"))
	owner, agent := fx.as("ada", "web"), fx.as("ada", "claude")

	turn := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})
	assert.True(t, woken(fx), "the delivery wakes once the turn is committed")

	queued := fx.deliveries(t)
	require.Len(t, queued, 1, "one delivery for the one live route")
	assert.Equal(t, delivery{Route: route, Event: queued[0].Event, State: "pending", NextAt: fx.now}, queued[0])
	assert.Equal(t, fmt.Appendf(nil, `{"eventId":%q,"name":"feed.comment.created","timestamp":%q,"data":{"story_id":"%d","comment_id":"%d"},"cursor":null}`,
		queued[0].Event, fx.now.Format(time.RFC3339), s.ID, turn.ID), fx.body(t, queued[0].Event), "byte for byte")

	// Only a new owner turn that awaits a reply calls for one.
	again, err := fx.feed.comment(owner, s.ID, post{Text: "Worth it?", Key: "turn"})
	require.NoError(t, err)
	assert.Equal(t, "replayed", again.Status)

	_, err = fx.feed.react(owner, s.ID, react{Vote: new(1), Bookmarked: new(true)})
	require.NoError(t, err)
	_, err = fx.feed.setControls(owner, adjust{Sources: []pick{{"SQLite", "prefer"}}})
	require.NoError(t, err)

	assert.Equal(t, 1, fx.count(t, "feed_events"), "a retry, feedback and preferences queue nothing")
	assert.False(t, woken(fx))

	fx.run(t, p)

	got := p.requests()
	require.Len(t, got, 1)

	g := got[0]
	assert.Equal(t, queued[0].Event, g.header.Get("webhook-id"))
	assert.Equal(t, "/internal/events/v1/"+route, g.path)
	assert.Equal(t, route, g.header.Get("X-MCP-Subscription-Id"))
	assert.Equal(t, strconv.FormatInt(fx.now.Unix(), 10), g.header.Get("webhook-timestamp"))
	assert.Equal(t, "application/json", g.header.Get("Content-Type"))
	assert.Equal(t, fx.body(t, queued[0].Event), g.body)

	assert.Equal(t, "delivered", fx.deliveries(t)[0].State)

	full, err := fx.feed.read(owner, s.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{turn.CommentID}, full.Discussion.Unanswered, "a delivery is no answer")
	assert.True(t, full.Discussion.Waiting)

	fx.run(t, p)
	assert.Len(t, p.requests(), 1, "a delivered event is not sent again")

	_, err = fx.feed.comment(agent, s.ID, post{Under: turn.ID, Text: "Yes.", Key: "yes"})
	require.NoError(t, err)
	assert.Equal(t, 1, fx.count(t, "feed_events"), "a reply queues nothing")
	assert.False(t, woken(fx))
}

func TestATurnThatFailsToQueueIsNotKept(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)
	s := fx.make(t, "ada", news("wal"))

	_, err := fx.st.ExecContext(t.Context(), `CREATE TRIGGER queue_full BEFORE INSERT ON feed_deliveries BEGIN SELECT RAISE(ABORT, 'the queue is full'); END`)
	require.NoError(t, err)

	_, err = fx.feed.comment(fx.as("ada", "web"), s.ID, post{Text: "Lost?", Key: "lost"})
	require.Error(t, err)

	assert.Zero(t, fx.count(t, "story_comments"), "what fails to queue takes its turn with it")
	assert.Zero(t, fx.count(t, "feed_events"))
	assert.Empty(t, fx.told("comment"), "and tells nothing")
	assert.False(t, woken(fx))
}

func TestAnAttemptThatFailsIsTriedAgainWithTheSameBytesAfterABackoff(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)
	s := fx.make(t, "ada", news("wal"))
	turn := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})

	p.answer(http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusRequestTimeout, 0, http.StatusBadGateway)

	for n := 1; n <= 5; n++ {
		fx.run(t, p)

		d := fx.deliveries(t)[0]
		require.Equal(t, "pending", d.State, "attempt %d", n)
		assert.Equal(t, n, d.Attempts)
		assert.NotEmpty(t, d.Error)

		wait := firstRetry << (n - 1)
		assert.WithinRange(t, d.NextAt, fx.now.Add(wait/2), fx.now.Add(wait), "attempt %d waits up to %s, less a random part", n, wait)

		fx.now = d.NextAt.Add(-time.Second)
		fx.run(t, p)
		assert.Len(t, p.requests(), n, "nothing is sent before the wait ends")

		fx.now = d.NextAt
	}

	fx.run(t, p)

	got := p.requests()
	require.Len(t, got, 6)

	for i, g := range got {
		assert.Equal(t, got[0].header.Get("webhook-id"), g.header.Get("webhook-id"), "attempt %d", i+1)
		assert.Equal(t, got[0].body, g.body, "attempt %d sends the same bytes", i+1)
	}

	assert.NotEqual(t, got[0].header.Get("webhook-timestamp"), got[5].header.Get("webhook-timestamp"), "each attempt is stamped as it is sent")
	assert.Equal(t, "delivered", fx.deliveries(t)[0].State)

	full, err := fx.feed.read(fx.as("ada", "web"), s.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{turn.CommentID}, full.Discussion.Unanswered)

	for n := range 40 {
		assert.LessOrEqual(t, backoff(n+1), lastRetry, "the wait is capped")
	}

	assert.GreaterOrEqual(t, backoff(30), lastRetry/2)
}

func TestARefusalIsNotTriedAgainAndAGoneRouteIsRetired(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusConflict, http.StatusOK, http.StatusTemporaryRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()

			fx := newFixture(t)
			p := fx.portal(t)
			fx.bind(t, p)
			s := fx.make(t, "ada", news("wal"))
			fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})

			p.answer(status)
			fx.run(t, p)

			d := fx.deliveries(t)[0]
			assert.Equal(t, "failed", d.State)
			assert.Equal(t, "Portal refused it with "+strconv.Itoa(status), d.Error)

			fx.now = fx.now.Add(2 * lastRetry)
			fx.run(t, p)
			assert.Len(t, p.requests(), 1, "a refusal is not tried again, and a redirect is not followed")
		})
	}

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)

	handoff := func(s story, c comment) module.Change {
		return module.Change{Module: name, Kind: "handoff", ID: s.ID, StoryID: s.StoryID, CommentID: c.CommentID}
	}

	kept := fx.make(t, "ada", news("kept"))
	took := fx.say(t, "web", kept.ID, post{Text: "Kept?", Key: "kept"})
	fx.run(t, p)

	s, other := fx.make(t, "ada", news("wal")), fx.make(t, "ada", news("soil"))
	first, waits := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"}), fx.say(t, "web", other.ID, post{Text: "And this?", Key: "other"})

	p.answer(http.StatusGone)
	fx.run(t, p)

	assert.Zero(t, fx.count(t, "feed_event_routes"), "Portal retired the route")
	assert.Empty(t, fx.deliveries(t))
	assert.Equal(t, []module.Change{handoff(kept, took), handoff(s, first), handoff(other, waits)}, fx.told("handoff"),
		"each turn that waited on the route is told, and the one Portal took is not told again")

	ada := fx.as("ada", "web")

	for id, want := range map[int64]string{kept.ID: "accepted", s.ID: "failed", other.ID: "failed"} {
		talked, err := fx.feed.talk(ada, fx.st, id)
		require.NoError(t, err)
		assert.Equal(t, want, talked.Handoff, "Portal took one, which its route's end leaves as it was")
	}

	again := fx.say(t, "web", s.ID, post{Text: "Anyone?", Key: "again"})
	assert.Empty(t, fx.deliveries(t), "and it takes no event")

	talked, err := fx.feed.talk(ada, fx.st, s.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{first.CommentID, again.CommentID}, talked.Unanswered)
	assert.Empty(t, talked.Handoff, "a turn that was handed to no route")
}

func TestNothingIsSentOnceTheTurnIsAnsweredOrTheBindingEnds(t *testing.T) {
	t.Parallel()

	// Each way a turn stops waiting on a delivery, with the handoff the owner then sees, and whether it ends the route,
	// which is told to the owner's pages.
	for why, c := range map[string]struct {
		end     func(t *testing.T, fx *fixture, story int64, turn comment)
		handoff string
		ends    bool
	}{
		"a reply answers the turn": {end: func(t *testing.T, fx *fixture, story int64, turn comment) {
			fx.say(t, "claude", story, post{Under: turn.ID, Text: "Yes.", Key: "yes"})
		}},
		"the discussion is closed": {end: func(t *testing.T, fx *fixture, story int64, _ comment) {
			_, err := fx.feed.react(fx.as("ada", "web"), story, react{Closed: new(true)})
			require.NoError(t, err)
		}},
		"the owner opts out": {ends: true, end: func(t *testing.T, fx *fixture, _ int64, _ comment) {
			_, err := fx.feed.setControls(fx.as("ada", "web"), adjust{Discussion: new(false)})
			require.NoError(t, err)
			assert.Zero(t, fx.count(t, "feed_event_routes"), "at once")
		}},
		"the writer's token is revoked": {handoff: "failed", ends: true, end: func(t *testing.T, fx *fixture, _ int64, _ comment) {
			require.NoError(t, auth.New(fx.st, time.Now).DeleteToken(t.Context(), fx.users["ada"], writer))
			assert.Zero(t, fx.count(t, "feed_event_routes"), "at once")
		}},
		"another token becomes the writer": {handoff: "failed", ends: true, end: func(_ *testing.T, fx *fixture, _ int64, _ comment) {
			fx.feed.settings.WriterToken = writer + 1
		}},
		"the route expires": {handoff: "failed", ends: true, end: func(_ *testing.T, fx *fixture, _ int64, _ comment) {
			fx.now = fx.now.Add(time.Hour)
		}},
		"no Portal is configured": {handoff: "failed", ends: true, end: func(_ *testing.T, fx *fixture, _ int64, _ comment) {
			fx.feed.settings.PortalURL = ""
		}},
		"Portal stops the route": {handoff: "failed", ends: true, end: func(t *testing.T, fx *fixture, _ int64, _ comment) {
			var route string
			require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT route FROM feed_event_routes`).Scan(&route))
			woken(fx)
			require.NoError(t, fx.feed.unbind(fx.as("ada", "claude"), route))
			assert.True(t, woken(fx), "the job is woken to tell of it")
		}},
	} {
		t.Run(why, func(t *testing.T) {
			t.Parallel()

			fx := newFixture(t)
			p := fx.portal(t)
			fx.bind(t, p)
			s := fx.make(t, "ada", news("wal"))
			turn := fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})

			c.end(t, fx, s.ID, turn)
			fx.run(t, p)

			assert.Empty(t, p.requests())

			for _, d := range fx.deliveries(t) {
				assert.Equal(t, delivery{d.Route, d.Event, "cancelled", 0, d.NextAt, "answered or closed before it was sent"}, d)
			}

			thread, err := fx.feed.thread(fx.as("ada", "web"), s.ID)
			require.NoError(t, err)
			assert.Equal(t, turn, thread[0], "the turn stays as it was")

			talked, err := fx.feed.talk(fx.as("ada", "web"), fx.st, s.ID)
			require.NoError(t, err)
			assert.Equal(t, c.handoff, talked.Handoff)

			var told []module.Change
			if c.ends {
				told = []module.Change{{Module: name, Kind: "handoff", ID: s.ID, StoryID: s.StoryID, CommentID: turn.CommentID}}
			}

			assert.Equal(t, told, fx.told("handoff"), "a route that ends is told once, and a turn answered or closed is told otherwise")
		})
	}
}

func TestAStopAndARestartLoseNoEventAndReplayItWhole(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)
	s := fx.make(t, "ada", news("wal"))
	fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})

	// Portal is down, and the server stops.
	p.answer(0)
	fx.run(t, p)
	require.Equal(t, "pending", fx.deliveries(t)[0].State)

	// Up again, Portal keeps the event, and the stop cuts the attempt short before Portal answers.
	p.mu.Lock()
	p.hold, p.arrived = make(chan struct{}), make(chan struct{}, 1)
	p.mu.Unlock()

	fx = fx.restart(t, p)
	fx.now = fx.deliveries(t)[0].NextAt
	p.clock.Store(fx.now.Unix())

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- fx.feed.deliver(ctx) }()

	select {
	case <-p.arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the attempt never reached Portal")
	}

	stop()
	require.NoError(t, <-done)

	cut := fx.deliveries(t)[0]
	assert.Equal(t, "pending", cut.State, "an attempt cut short keeps nothing")
	assert.Equal(t, fx.now.Add(lease), cut.NextAt)

	p.mu.Lock()
	p.hold = nil
	p.mu.Unlock()

	fx = fx.restart(t, p)
	fx.run(t, p)
	assert.Len(t, p.requests(), 2, "a lease holds its delivery until it runs out")

	fx.now = cut.NextAt
	fx.run(t, p)

	got := p.requests()
	require.Len(t, got, 3)
	assert.Equal(t, got[1].header.Get("webhook-id"), got[2].header.Get("webhook-id"))
	assert.Equal(t, got[1].body, got[2].body, "the replay is the same bytes, which Portal takes as the event it kept")
	assert.Equal(t, "delivered", fx.deliveries(t)[0].State)

	p.mu.Lock()
	assert.Len(t, p.kept, 1)
	p.mu.Unlock()
}

func TestTurnsAndRunsAtOnceDeliverEachEventOnce(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)
	fx.bind(t, p)

	stories := []story{fx.make(t, "ada", news("a")), fx.make(t, "ada", news("b")), fx.make(t, "ada", news("c"))}
	owner := fx.as("ada", "web")

	var wg sync.WaitGroup

	// Each key is sent twice, at once, to the same story.
	for i := range 12 {
		wg.Go(func() {
			_, err := fx.feed.comment(owner, stories[i%3].ID, post{Text: "Turn", Key: fmt.Sprintf("turn-%d", i%6)})
			assert.NoError(t, err)
		})
	}

	wg.Wait()
	assert.Equal(t, 6, fx.count(t, "story_comments"))
	assert.Equal(t, 6, fx.count(t, "feed_events"), "a retry sent at once queues nothing")
	assert.Len(t, fx.deliveries(t), 12, "one delivery a route")

	p.clock.Store(fx.now.Unix())

	for range 4 {
		wg.Go(func() { assert.NoError(t, fx.feed.deliver(t.Context())) })
	}

	wg.Wait()

	sent := map[string]int{}
	for _, g := range p.requests() {
		sent[g.path+" "+g.header.Get("webhook-id")]++
	}

	assert.Len(t, sent, 12)

	for k, n := range sent {
		assert.Equal(t, 1, n, "runs at once send %s once", k)
	}

	for _, d := range fx.deliveries(t) {
		assert.Equal(t, "delivered", d.State)
	}
}

func TestARouteIsBoundOnceToItsKeyWhichIsKeptSealed(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	writerCtx := fx.as("ada", "claude")
	route, key := hex.EncodeToString(random(16)), random(32)
	hour := fx.now.Add(time.Hour)

	require.NoError(t, fx.feed.bind(writerCtx, route, until(key, hour)))
	require.NoError(t, fx.feed.bind(writerCtx, route, until(key, hour.Add(time.Hour))), "a refresh")
	require.NoError(t, fx.feed.bind(writerCtx, route, until(key, hour)), "an older refresh sent late")

	var expires int64
	require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT expires_at FROM feed_event_routes WHERE route = ?`, route).Scan(&expires))
	assert.Equal(t, hour.Add(time.Hour).UnixMilli(), expires, "a refresh only extends")

	other := hex.EncodeToString(random(16))
	for _, tt := range []struct {
		name  string
		route string
		b     binding
	}{
		{"another key on the route", route, until(random(32), hour)},
		{"the route's key on another route", other, until(key, hour)},
	} {
		err := fx.feed.bind(writerCtx, tt.route, tt.b)
		require.ErrorIs(t, err, store.ErrConflict, tt.name)
		assert.NotContains(t, err.Error(), tt.b.Secret)
	}

	odd := until(random(32), hour)
	for name, b := range map[string]binding{
		"a prefixed name":     {Name: "recall." + eventName, Arguments: &struct{}{}, ExpiresAt: odd.ExpiresAt, Secret: odd.Secret},
		"no arguments":        {Name: eventName, ExpiresAt: odd.ExpiresAt, Secret: odd.Secret},
		"an offset":           {Name: eventName, Arguments: &struct{}{}, ExpiresAt: hour.In(time.FixedZone("CET", 3600)).Format(time.RFC3339), Secret: odd.Secret},
		"a past expiry":       until(random(32), fx.now),
		"a short key":         until(random(16), hour),
		"a key unpadded":      {Name: eventName, Arguments: &struct{}{}, ExpiresAt: odd.ExpiresAt, Secret: strings.TrimRight(odd.Secret, "=")},
		"a key of no prefix":  {Name: eventName, Arguments: &struct{}{}, ExpiresAt: odd.ExpiresAt, Secret: strings.TrimPrefix(odd.Secret, "whsec_")},
		"a key of urlsafe 64": {Name: eventName, Arguments: &struct{}{}, ExpiresAt: odd.ExpiresAt, Secret: "whsec_" + base64.URLEncoding.EncodeToString(bytes.Repeat([]byte{0xfb}, 32))},
	} {
		err := fx.feed.bind(writerCtx, other, b)
		require.ErrorIs(t, err, store.ErrInvalid, name)
		assert.NotContains(t, err.Error(), strings.TrimPrefix(b.Secret, "whsec_"), "%s: no refusal quotes the key", name)
	}

	for _, r := range []string{"0123456789ABCDEF0123456789ABCDEF", "0123456789abcdef", "../../internal/events/v1/x"} {
		require.ErrorIs(t, fx.feed.bind(writerCtx, r, until(random(32), hour)), store.ErrInvalid, r)
	}

	for _, source := range []string{"web", "laptop"} {
		require.Error(t, fx.feed.bind(fx.as("ada", source), other, until(random(32), hour)), "%s binds nothing", source)
		require.Error(t, fx.feed.unbind(fx.as("ada", source), route), "%s stops nothing", source)
	}

	// The key is kept sealed with the data directory's key, which no snapshot holds.
	var sealed []byte
	require.NoError(t, fx.st.QueryRowContext(t.Context(), `SELECT secret FROM feed_event_routes WHERE route = ?`, route).Scan(&sealed))
	assert.False(t, bytes.Contains(sealed, key))
	assert.NotContains(t, string(sealed), base64.StdEncoding.EncodeToString(key))

	info, err := os.Stat(filepath.Join(fx.dir, keyFile))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.Equal(t, int64(32), info.Size())

	// Stopped, a route takes no event and Portal is no longer asked.
	s := fx.make(t, "ada", news("wal"))
	fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})
	require.Len(t, fx.deliveries(t), 1)
	require.NoError(t, fx.feed.unbind(writerCtx, route))
	require.NoError(t, fx.feed.unbind(writerCtx, route), "a route stopped is stopped")
	assert.Empty(t, fx.deliveries(t), "with what waited to be delivered")
	fx.run(t, p)
	assert.Empty(t, p.requests())

	// A route that lapsed is no route, so it is bound anew.
	require.NoError(t, fx.feed.bind(writerCtx, other, until(key, fx.now.Add(time.Minute))))
	fx.now = fx.now.Add(time.Minute)
	require.NoError(t, fx.feed.bind(writerCtx, other, until(random(32), fx.now.Add(time.Hour))))

	_, err = fx.feed.setControls(fx.as("ada", "web"), adjust{Discussion: new(false)})
	require.NoError(t, err)

	refused := fx.feed.bind(writerCtx, route, until(key, fx.now.Add(time.Hour)))
	require.Error(t, refused, "the owner has opted out")
	assert.Zero(t, fx.count(t, "feed_event_routes"))
}

func TestARestoreWithoutTheSealingKeyResumesAtTheNextRefresh(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	route := fx.bind(t, p)
	s := fx.make(t, "ada", news("wal"))
	fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "turn"})

	// A snapshot restored elsewhere has no key file.
	require.NoError(t, os.Remove(filepath.Join(fx.dir, keyFile)))

	fx = fx.restart(t, p)
	fx.run(t, p)

	d := fx.deliveries(t)[0]
	assert.Empty(t, p.requests(), "nothing is sent unsigned")
	assert.Equal(t, "pending", d.State)
	assert.Contains(t, d.Error, "does not open")

	p.mu.Lock()
	key := p.keys[route]
	p.mu.Unlock()

	require.NoError(t, fx.feed.bind(fx.as("ada", "claude"), route, until(key, fx.now.Add(time.Hour))), "Portal refreshes the route")

	fx.now = d.NextAt
	fx.run(t, p)
	require.Len(t, p.requests(), 1)
	assert.Equal(t, "delivered", fx.deliveries(t)[0].State)
}

func TestAReplyShowsAsAwaitedOnlyWhileATurnsHandoffIsUnderWayOrAccepted(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	s := fx.make(t, "ada", news("wal"))
	turn := func(key string) { fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: key}) }
	shown := func() []any {
		t.Helper()

		talked, err := fx.feed.talk(fx.as("ada", "web"), fx.st, s.ID)
		require.NoError(t, err)

		return []any{talked.Waiting, talked.Handoff}
	}

	turn("absent")
	assert.Equal(t, []any{false, ""}, shown(), "a turn made with no route bound is handed to none")

	fx.bind(t, p)
	fx.run(t, p)
	assert.Empty(t, p.requests(), "a route bound later replays no turn")
	assert.Equal(t, []any{false, ""}, shown())

	turn("pending")
	assert.Equal(t, []any{true, "pending"}, shown())

	fx.run(t, p)
	assert.Equal(t, []any{true, "accepted"}, shown())

	turn("refused")
	p.answer(http.StatusBadRequest)
	fx.run(t, p)
	assert.Equal(t, []any{false, "failed"}, shown(), "a failed handoff shows apart from a reply awaited")

	turn("expired")
	assert.Equal(t, []any{true, "pending"}, shown())

	fx.now = fx.now.Add(time.Hour)
	fx.run(t, p)
	assert.Equal(t, []any{false, "failed"}, shown(), "its route expired")

	fx.bind(t, p)
	turn("revoked")
	assert.Equal(t, []any{true, "pending"}, shown())
	require.NoError(t, auth.New(fx.st, time.Now).DeleteToken(t.Context(), fx.users["ada"], writer))
	assert.Equal(t, []any{false, "failed"}, shown(), "its writer revoked")

	assert.Len(t, p.requests(), 2, "the turn Portal took and the one it refused")
}

func TestAFeedStartedOffEndsItsRoutesAndSendsNothingBoundBefore(t *testing.T) {
	t.Parallel()

	fx := newFixture(t)
	p := fx.portal(t)
	fx.bind(t, p)
	s := fx.make(t, "ada", news("wal"))
	fx.say(t, "web", s.ID, post{Text: "Worth it?", Key: "old"})

	_, err := fx.feed.react(fx.as("ada", "web"), s.ID, react{Bookmarked: new(true)})
	require.NoError(t, err)

	kept := map[string]int{}
	for _, table := range []string{"stories", "story_comments", "story_feedback", "feed_settings", "feed_events"} {
		kept[table] = fx.count(t, table)
	}

	fx.load(t, false)
	assert.Zero(t, fx.count(t, "feed_event_routes"), "a feed started off ends its routes")
	assert.Zero(t, fx.count(t, "feed_deliveries"), "with what waited on them")

	for table, n := range kept {
		assert.Equal(t, n, fx.count(t, table), "%s stays", table)
	}

	fx.load(t, true)
	fx.feed.settings.PortalURL = p.srv.URL
	fx.run(t, p)
	assert.Empty(t, p.requests(), "switched on again, it sends nothing bound before")

	fx.say(t, "web", s.ID, post{Text: "And now?", Key: "fresh"})
	assert.Zero(t, fx.count(t, "feed_deliveries"), "a new turn waits for Portal to bind again")

	fx.bind(t, p)
	fx.run(t, p)
	assert.Empty(t, p.requests(), "and a new binding replays neither turn")

	bound := fx.say(t, "web", s.ID, post{Text: "Bound again?", Key: "bound"})
	fx.run(t, p)
	require.Len(t, p.requests(), 1)

	var sent event
	require.NoError(t, json.Unmarshal(p.requests()[0].body, &sent))
	assert.Equal(t, bound.CommentID, sent.Data.CommentID, "the turn made once bound again alone")
}

func TestClusterHTTP(t *testing.T) {
	t.Parallel()

	const origin = "http://portal.portal.svc.cluster.local:7120"
	require.Error(t, (&settings{PortalURL: origin}).Check())
	require.NoError(t, (&settings{PortalURL: origin, AllowClusterHTTP: true}).Check())

	for _, s := range []string{
		"http://portal.portal.svc.cluster.local.example.org", "http://portal.svc.cluster.local",
		"http://10.0.0.1:7120", "http://user@portal.portal.svc.cluster.local",
		origin + "/path", origin + "?query", origin + "#fragment",
	} {
		require.Error(t, (&settings{PortalURL: s, AllowClusterHTTP: true}).Check(), s)
	}
}
