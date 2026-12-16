package feed

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	randv2 "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhersson/recallsynapsis/internal/module"
	"github.com/mhersson/recallsynapsis/internal/store"
)

const (
	eventName = "feed.comment.created"
	// keyFile is the data directory's key that seals each route's key in the
	// database, so a snapshot, which never holds the file, holds no route's key.
	keyFile     = "feed-events.key"
	sendTimeout = 10 * time.Second
	// lease is how long a claimed attempt holds its delivery, so one a stop
	// cut short is tried again once it runs out.
	lease      = time.Minute
	firstRetry = 15 * time.Second
	lastRetry  = time.Hour
	perRun     = 20 // the deliveries one run attempts before it wakes the next
)

// definition is the feed's one event as Portal discovers it.
const definition = `{"name":"` + eventName + `",
	"description":"The owner added a turn to the discussion of a story of their private feed and awaits a reply. ` +
	`Read the story with get_feed_post, then answer with reply_feed_comment, naming comment_id.",
	"delivery":["webhook"],
	"inputSchema":{"type":"object","properties":{},"additionalProperties":false},
	"payloadSchema":{"type":"object","properties":{
		"story_id":{"type":"string","pattern":"^[1-9][0-9]*$","description":"the story's story_id"},
		"comment_id":{"type":"string","pattern":"^[1-9][0-9]*$","description":"the comment_id of the owner's turn that awaits a reply"}},
		"required":["story_id","comment_id"],"additionalProperties":false}}`

// routeID is the form of a route: 16 random bytes as lowercase hex.
var routeID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Only fully qualified Kubernetes Service names in the default cluster domain.
const dnsLabel = `[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?`

var clusterService = regexp.MustCompile(`^` + dnsLabel + `\.` + dnsLabel + `\.svc\.cluster\.local$`)

// checkPortal requires a bare origin. HTTP beyond loopback is opt-in.
func checkPortal(s string, allowClusterHTTP bool) error {
	u, err := url.Parse(s)
	if err == nil && u.Host != "" && s == u.Scheme+"://"+u.Host {
		host := u.Hostname()
		allowHTTP := net.ParseIP(host).IsLoopback() || allowClusterHTTP && clusterService.MatchString(host)

		if u.Scheme == "https" || u.Scheme == "http" && allowHTTP {
			return nil
		}
	}

	return errors.New("portal_url: use an https origin without a path, query or user, or http on loopback or a cluster Service with allow_cluster_http")
}

// courier is what delivers the feed's events: its wake, its client and the
// data directory's sealing key once read.
type courier struct {
	wake   chan struct{}
	client *http.Client
	mu     sync.Mutex
	aead   cipher.AEAD
}

func newCourier() *courier {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil // Portal's origin is private: what is sent goes to it and through no other host.

	c := &courier{wake: make(chan struct{}, 1), client: &http.Client{
		Transport:     tr,
		Timeout:       sendTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	c.poke() // the first run, as the server starts, sends what waits

	return c
}

// poke wakes the delivery job, unless a wake already waits.
func (c *courier) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// sealer gives the AEAD of the key file in dir, made with 32 random bytes and
// mode 0600 the first time it is needed.
func (c *courier) sealer(dir string) (cipher.AEAD, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.aead != nil {
		return c.aead, nil
	}

	path := filepath.Join(dir, keyFile)

	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, 32)
		_, _ = rand.Read(key) // never returns an error
		err = os.WriteFile(path, key, 0o600)
	}

	if err == nil && len(key) != 32 {
		err = fmt.Errorf("%s holds %d bytes, not 32; remove it, and Portal's next refresh of each route seals its key again", path, len(key))
	}

	if err != nil {
		return nil, fmt.Errorf("feed: sealing key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("feed: sealing key: %w", err)
	}

	c.aead, err = cipher.NewGCM(block)

	return c.aead, err
}

// seal gives key sealed for the route, a random nonce before it.
func (c *courier) seal(dir, route string, key []byte) ([]byte, error) {
	aead, err := c.sealer(dir)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)

	return aead.Seal(nonce, nonce, key, []byte(route)), nil
}

// open gives the key seal sealed for the route.
func (c *courier) open(dir, route string, sealed []byte) ([]byte, error) {
	aead, err := c.sealer(dir)
	if err != nil {
		return nil, err
	}

	if len(sealed) < aead.NonceSize() {
		return nil, errors.New("feed: a route's key is cut short")
	}

	return aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], []byte(route))
}

// sign gives the webhook-signature of body as the event id sends it at the
// Unix second at: HMAC-SHA256 under key of id.at.body, as Standard Webhooks has it.
func sign(key []byte, id string, at int64, body []byte) string {
	m := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(m, "%s.%d.", id, at)
	_, _ = m.Write(body)

	return "v1," + base64.StdEncoding.EncodeToString(m.Sum(nil))
}

// event is the body of a delivery, its fields in the contract's order.
type event struct {
	ID        string  `json:"eventId"`
	Name      string  `json:"name"`
	Timestamp string  `json:"timestamp"`
	Data      payload `json:"data"`
	Cursor    *string `json:"cursor"` // always null: there is no replay cursor
}

type payload struct {
	StoryID   string `json:"story_id"`
	CommentID string `json:"comment_id"`
}

// queue writes in tx the event of c, the owner's new turn that awaits a
// reply, and a pending delivery of it to each of the owner's live routes,
// and reports whether it queued one. Its body is written once, so every
// attempt sends the same bytes; nothing here waits on Portal.
func (f feed) queue(ctx context.Context, tx *sql.Tx, story int64, c comment) (bool, error) {
	if f.settings.PortalURL == "" {
		return false, nil
	}

	u, _ := module.CallerFrom(ctx)
	id, now := "evt_"+rand.Text(), f.Now().UnixMilli()

	body, err := json.Marshal(event{ID: id, Name: eventName, Timestamp: c.At.Format(time.RFC3339), Data: payload{c.StoryID, c.CommentID}})
	if err != nil {
		return false, fmt.Errorf("feed: queue: %w", err)
	}

	// ?1 to ?4 are the user, the writer, now and the event's id in both.
	const live = ` FROM feed_event_routes WHERE user_id = ?1 AND token_id = ?2 AND expires_at > ?3`

	res, err := tx.ExecContext(ctx, `INSERT INTO feed_events (id, user_id, story_id, comment_id, body)
		SELECT ?4, ?1, ?5, ?6, ?7 WHERE EXISTS (SELECT 1`+live+`)`, u.UserID, f.settings.WriterToken, now, id, story, c.ID, body)
	if err != nil {
		return false, fmt.Errorf("feed: queue: %w", err)
	}

	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO feed_deliveries (user_id, route, event, state, attempts, next_at, error)
		SELECT user_id, route, ?4, 'pending', 0, ?3, ''`+live, u.UserID, f.settings.WriterToken, now, id); err != nil {
		return false, fmt.Errorf("feed: queue: %w", err)
	}

	return true, nil
}

// binding is what Portal binds a route with.
type binding struct {
	Name      string    `json:"name"`
	Arguments *struct{} `json:"arguments"`
	ExpiresAt string    `json:"expires_at"`
	Secret    string    `json:"secret"`
}

// check gives the key and the expiry of b, refusing anything but the feed's
// event with no arguments, an expiry to come in UTC and a key of 32 bytes.
// No refusal quotes the secret.
func (b binding) check(now time.Time) ([]byte, time.Time, error) {
	expires, err := time.Parse(time.RFC3339, b.ExpiresAt)

	switch {
	case b.Name != eventName:
		return nil, expires, fmt.Errorf("name %q is no event of the feed, which offers %s: %w", b.Name, eventName, store.ErrInvalid)
	case b.Arguments == nil:
		return nil, expires, fmt.Errorf("arguments is {}: the event takes none: %w", store.ErrInvalid)
	case err != nil || !strings.HasSuffix(b.ExpiresAt, "Z"):
		return nil, expires, fmt.Errorf("expires_at %q is not a moment in UTC, such as 2026-10-01T01:00:00Z: %w", b.ExpiresAt, store.ErrInvalid)
	case !expires.After(now):
		return nil, expires, fmt.Errorf("expires_at %s is past: %w", b.ExpiresAt, store.ErrInvalid)
	}

	raw, ok := strings.CutPrefix(b.Secret, "whsec_")

	key, err := base64.StdEncoding.DecodeString(raw)
	if !ok || err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != raw {
		return nil, expires, fmt.Errorf("secret is whsec_ and the padded standard base64 of 32 random bytes: %w", store.ErrInvalid)
	}

	return key, expires, nil
}

// binder gives the caller of ctx when it is the writer's token and the feed
// delivers its events to a Portal.
func (f feed) binder(ctx context.Context) (module.Caller, error) {
	c, _ := module.CallerFrom(ctx)

	switch {
	case !f.writer(c):
		return c, &module.Refusal{Status: http.StatusForbidden, Text: "only the API token writer_token names binds the feed's events"}
	case f.settings.PortalURL == "":
		return c, &module.Refusal{Status: http.StatusNotFound, Text: "the feed delivers no events: [modules.feed] names no portal_url"}
	}

	return c, nil
}

// optedIn reports whether the user opts in to discussing their stories with an agent, read through q.
func optedIn(ctx context.Context, q querier, user int64) (bool, error) {
	var on bool
	if err := q.QueryRowContext(ctx, `SELECT coalesce((SELECT discussion FROM feed_settings WHERE user_id = ?), 0)`, user).Scan(&on); err != nil {
		return false, fmt.Errorf("feed: events: %w", err)
	}

	return on, nil
}

// catalog is the events the feed offers its writer's owner.
type catalog struct {
	Events []json.RawMessage `json:"events"`
}

// catalog gives the feed's one event, or none while the owner has not opted in to discussions.
func (f feed) catalog(ctx context.Context) (catalog, error) {
	c, err := f.binder(ctx)
	if err != nil {
		return catalog{}, err
	}

	on, err := optedIn(ctx, f.Store, c.UserID)

	out := catalog{Events: []json.RawMessage{}}
	if on {
		out.Events = append(out.Events, json.RawMessage(definition))
	}

	return out, err
}

// bind binds the route for the writer's owner to the key b gives until its
// expiry, or refreshes it: the route keeps its key, and its expiry only moves
// later. A route bound to another key, and a key another route has, are a
// conflict, so a key is rotated with a new route. An expired route, and one
// of a token that is no longer the writer, is no route.
func (f feed) bind(ctx context.Context, route string, b binding) error {
	c, err := f.binder(ctx)
	if err != nil {
		return err
	}

	if !routeID.MatchString(route) {
		return fmt.Errorf("a route is 32 lowercase hexadecimal digits: %w", store.ErrInvalid)
	}

	now := f.Now()

	key, expires, err := b.check(now)
	if err != nil {
		return err
	}

	sealed, err := f.events.seal(f.Dir, route, key)
	if err != nil {
		return err
	}

	sum := sha256.Sum256(key)

	return f.Store.Tx(ctx, func(tx *sql.Tx) error {
		on, err := optedIn(ctx, tx, c.UserID)
		if err != nil {
			return err
		}

		if !on {
			return &module.Refusal{
				Status: http.StatusForbidden,
				Text:   "the owner has not opted in to discussing their stories with an agent; they turn it on in the web app",
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM feed_event_routes WHERE route = ? AND (expires_at <= ? OR token_id <> ?)`,
			route, now.UnixMilli(), c.TokenID); err != nil {
			return fmt.Errorf("feed: bind: %w", err)
		}

		var was []byte

		err = tx.QueryRowContext(ctx, `SELECT key_sum FROM feed_event_routes WHERE route = ?`, route).Scan(&was)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, `INSERT INTO feed_event_routes (route, user_id, token_id, key_sum, secret, expires_at)
				VALUES (?, ?, ?, ?, ?, ?)`, route, c.UserID, c.TokenID, sum[:], sealed, expires.UnixMilli())
			if store.IsUniqueViolation(err) {
				return fmt.Errorf("the secret is another route's key; each route has a key of its own: %w", store.ErrConflict)
			}
		case err != nil:
		case !bytes.Equal(was, sum[:]):
			return fmt.Errorf("route %s is bound to another key; a key is rotated with a new route: %w", route, store.ErrConflict)
		default:
			_, err = tx.ExecContext(ctx, `UPDATE feed_event_routes SET secret = ?, expires_at = max(expires_at, ?) WHERE route = ?`,
				sealed, expires.UnixMilli(), route)
		}

		if err != nil {
			return fmt.Errorf("feed: bind: %w", err)
		}

		return nil
	})
}

// unbind stops the writer's owner's route, its pending deliveries with it; a route they lack is stopped already.
func (f feed) unbind(ctx context.Context, route string) error {
	c, _ := module.CallerFrom(ctx)

	switch {
	case !f.writer(c):
		return &module.Refusal{Status: http.StatusForbidden, Text: "only the API token writer_token names binds the feed's events"}
	case !routeID.MatchString(route):
		return fmt.Errorf("a route is 32 lowercase hexadecimal digits: %w", store.ErrInvalid)
	}

	if _, err := f.Store.ExecContext(ctx, `DELETE FROM feed_event_routes WHERE route = ? AND user_id = ?`, route, c.UserID); err != nil {
		return fmt.Errorf("feed: unbind: %w", err)
	}

	f.events.poke() // to tell of the handoffs that went with it

	return nil
}

// retire ends every route as the feed starts switched off, with what waited
// on it, so switching the feed on again sends nothing bound before and Portal
// binds again; the stories, their discussions and the feedback stay.
func (f feed) retire(ctx context.Context) error {
	if _, err := f.Store.ExecContext(ctx, `DELETE FROM feed_event_routes`); err != nil {
		return fmt.Errorf("feed: retire routes: %w", err)
	}

	return nil
}

// deliver retires every route that is no longer live, then attempts the
// deliveries due, the longest due first, and wakes itself again after
// perRun. It tells of the handoffs that changed after the retirement and
// after each delivery it claims, so a route that ended otherwise, as with
// its token revoked, is told at its next run.
func (f feed) deliver(ctx context.Context) error {
	if _, err := f.Store.ExecContext(ctx, `DELETE FROM feed_event_routes WHERE expires_at <= ?1 OR token_id <> ?2 OR ?3 = ''
		OR NOT EXISTS (SELECT 1 FROM feed_settings s WHERE s.user_id = feed_event_routes.user_id AND s.discussion = 1)`,
		f.Now().UnixMilli(), f.settings.WriterToken, f.settings.PortalURL); err != nil {
		return fmt.Errorf("feed: retire routes: %w", err)
	}

	if err := f.handedOff(ctx); err != nil || f.settings.PortalURL == "" {
		return err
	}

	for range perRun {
		d, err := f.claim(ctx)
		if err != nil || d == nil {
			return err
		}

		if d.send {
			f.attempt(ctx, *d)
		}

		if ctx.Err() != nil {
			return nil
		}

		if err := f.handedOff(ctx); err != nil {
			return err
		}
	}

	f.events.poke()

	return nil
}

// handedOff tells the owner's open pages of each turn whose handoff changed,
// as the triggers recorded it, once and after it is stored; a page reads the
// discussion again to learn how. A handoff whose event is gone is dropped.
func (f feed) handedOff(ctx context.Context) error {
	type told struct {
		user   int64
		change module.Change
	}

	var out []told

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		rs, err := tx.QueryContext(ctx, `SELECT DISTINCT h.user_id, e.story_id, e.comment_id, coalesce(s.area_id, 0)
			FROM feed_handoffs h JOIN feed_events e ON e.user_id = h.user_id AND e.id = h.event JOIN stories s ON s.id = e.story_id
			ORDER BY e.story_id, e.comment_id`)
		if err != nil {
			return err
		}
		defer rs.Close()

		for rs.Next() {
			var user, story, turn, area int64
			if err := rs.Scan(&user, &story, &turn, &area); err != nil {
				return err
			}

			out = append(out, told{user, module.Change{Module: name, Kind: "handoff", ID: story, Area: area, StoryID: decimal(story), CommentID: decimal(turn)}})
		}

		if err := rs.Err(); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `DELETE FROM feed_handoffs`)

		return err
	})
	if err != nil {
		return fmt.Errorf("feed: tell handoffs: %w", err)
	}

	for _, t := range out {
		f.Changed(module.WithCaller(ctx, module.Caller{UserID: t.user}), t.change)
	}

	return nil
}

// due is a delivery claimed for an attempt, or settled without one.
type due struct {
	route, event string
	attempts     int
	body, sealed []byte
	send         bool
}

// claim takes the delivery due the longest and checks it as it stands now:
// one whose route expired, whose owner opted out or whose route's token is
// no longer the writer retires the route with its deliveries, and one whose
// turn was answered or whose discussion closed is cancelled. Else it holds
// the delivery for an attempt until the lease runs out. It gives nil when
// none is due.
func (f feed) claim(ctx context.Context) (*due, error) {
	var d *due

	err := f.Store.Tx(ctx, func(tx *sql.Tx) error {
		now := f.Now().UnixMilli()

		var (
			x              due
			live, answered bool
		)

		err := tx.QueryRowContext(ctx, `SELECT d.route, d.event, d.attempts, e.body, r.secret,
				r.expires_at > ?1 AND r.token_id = ?2 AND EXISTS (SELECT 1 FROM feed_settings WHERE user_id = d.user_id AND discussion = 1),
				EXISTS (SELECT 1 FROM story_answers WHERE story_id = e.story_id AND turn = e.comment_id)
					OR EXISTS (SELECT 1 FROM story_feedback WHERE user_id = e.user_id AND story_id = e.story_id AND closed_at IS NOT NULL)
			FROM feed_deliveries d JOIN feed_event_routes r USING (user_id, route) JOIN feed_events e ON e.user_id = d.user_id AND e.id = d.event
			WHERE d.state = 'pending' AND d.next_at <= ?1 ORDER BY d.next_at LIMIT 1`, now, f.settings.WriterToken).
			Scan(&x.route, &x.event, &x.attempts, &x.body, &x.sealed, &live, &answered)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("feed: claim: %w", err)
		case !live:
			_, err = tx.ExecContext(ctx, `DELETE FROM feed_event_routes WHERE route = ?`, x.route)
		case answered:
			_, err = tx.ExecContext(ctx, `UPDATE feed_deliveries SET state = 'cancelled', error = 'answered or closed before it was sent'
				WHERE route = ? AND event = ?`, x.route, x.event)
		default:
			x.attempts++
			x.send = true
			_, err = tx.ExecContext(ctx, `UPDATE feed_deliveries SET attempts = ?, next_at = ? WHERE route = ? AND event = ?`,
				x.attempts, now+lease.Milliseconds(), x.route, x.event)
		}

		if err != nil {
			return fmt.Errorf("feed: claim: %w", err)
		}

		d = &x

		return nil
	})

	return d, err
}

// attempt posts d to Portal and keeps how it went: delivered on 204; the
// route retired on 410; tried again after a backoff when Portal was not
// reached or answered 408, 429 or 5xx; and failed on any other answer. An
// attempt the stop cuts short keeps nothing, so its lease runs out.
func (f feed) attempt(ctx context.Context, d due) {
	var status int

	key, err := f.events.open(f.Dir, d.route, d.sealed)
	if err != nil {
		err = errors.New("the route's key does not open; Portal's next refresh of the route seals it again")
	} else {
		status, err = f.send(ctx, d, key)
	}

	if ctx.Err() != nil {
		return
	}

	var (
		query string
		args  = []any{d.route, d.event, d.attempts}
		line  = fmt.Sprintf("Portal refused it with %d", status)
	)

	switch {
	case err == nil && status == http.StatusNoContent:
		query, line = `UPDATE feed_deliveries SET state = 'delivered', error = '' WHERE route = ? AND event = ? AND attempts = ?`, ""
	case err == nil && status == http.StatusGone:
		query, args, line = `DELETE FROM feed_event_routes WHERE route = ?`, args[:1], "Portal answered 410: the route is retired"
	case err != nil || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		if line = fmt.Sprintf("Portal answered %d", status); err != nil {
			line = err.Error()
		}

		query = `UPDATE feed_deliveries SET next_at = ?4, error = ?5 WHERE route = ?1 AND event = ?2 AND attempts = ?3`

		args = append(args, f.Now().Add(backoff(d.attempts)).UnixMilli(), line)
	default:
		query, args = `UPDATE feed_deliveries SET state = 'failed', error = ?4 WHERE route = ?1 AND event = ?2 AND attempts = ?3`, append(args, line)
	}

	if line != "" {
		slog.WarnContext(ctx, "feed: an event was not delivered", "event", d.event, "attempt", d.attempts, "err", line)
	}

	if _, err := f.Store.ExecContext(ctx, query, args...); err != nil {
		slog.ErrorContext(ctx, "feed: keep how a delivery went", "event", d.event, "err", err)
	}
}

// send posts d's body to Portal's route, signed with key at the moment now,
// and gives Portal's status. Its error never quotes the address.
func (f feed) send(ctx context.Context, d due, key []byte) (int, error) {
	at := f.Now().Unix()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.settings.PortalURL+"/internal/events/v1/"+d.route, bytes.NewReader(d.body))
	if err != nil {
		return 0, fmt.Errorf("feed: send: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("webhook-id", d.event)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(at, 10))
	req.Header.Set("webhook-signature", sign(key, d.event, at, d.body))
	req.Header.Set("X-MCP-Subscription-Id", d.route)

	resp, err := f.events.client.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}

		return 0, fmt.Errorf("no answer from Portal: %w", err)
	}

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	return resp.StatusCode, nil
}

// backoff is how long a delivery waits after its n-th attempt failed:
// firstRetry, doubled for each attempt before it up to lastRetry, less a
// random part of up to half, so retries spread.
func backoff(n int) time.Duration {
	d := lastRetry
	if n < 9 {
		d = min(firstRetry<<max(n-1, 0), lastRetry)
	}

	return d - randv2.N(d/2) //nolint:gosec // jitter that spreads retries, no secret
}
