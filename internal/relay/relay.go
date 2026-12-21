// Package relay delivers stored passings to remote HTTP endpoints.
//
// It uses a persistent outbox: every passing is queued per destination in
// SQLite before any network call, so nothing is lost when the venue's
// internet drops. Each destination has its own worker that sends due
// deliveries in order, retries with exponential backoff, and keeps going
// until the remote accepts them.
//
// Two destination kinds are supported:
//
//   - webhook:  POST a JSON batch of passings, signed with HMAC-SHA256.
//   - template: one request per passing to a URL with {placeholders}, for
//     services that take simple GET/POST calls (e.g. a results platform's
//     "save value" API).
package relay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/hub"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

const (
	pollEvery  = time.Second
	minBackoff = 2 * time.Second
	maxBackoff = 2 * time.Minute
)

// Payload is the JSON body POSTed to webhook destinations.
type Payload struct {
	Type        string          `json:"type"` // "passings" or "test"
	DeliveryID  string          `json:"delivery_id"`
	SentAt      time.Time       `json:"sent_at"`
	EventName   string          `json:"event_name"`
	TimingPoint string          `json:"timing_point"`
	Passings    []PassingRecord `json:"passings"`
}

// PassingRecord is one passing as sent to remote services.
type PassingRecord struct {
	ID          int64              `json:"id"`
	Transponder string             `json:"transponder"`
	Timestamp   time.Time          `json:"timestamp"`
	Date        string             `json:"date"`
	Time        string             `json:"time"`
	Bib         string             `json:"bib"`
	Participant *store.Participant `json:"participant"`
	TimingPoint string             `json:"timing_point"`
	Hits        int                `json:"hits"`
	RSSI        float64            `json:"rssi"`
	Device      string             `json:"device"`
	PassingNo   int                `json:"passing_no"`
	IsActive    bool               `json:"is_active"`
	Battery     float64            `json:"battery,omitempty"`
	Source      string             `json:"source"`
	// Run is set on the passing that completes a start->finish run (normally
	// the finish; the start when its stored read arrives after the finish).
	Run *store.Run `json:"run,omitempty"`
}

func Record(p store.Passing, run *store.Run) PassingRecord {
	r := PassingRecord{
		ID: p.ID, Transponder: p.Transponder, Timestamp: p.Timestamp, Date: p.Detail.Date, Time: p.Detail.Time,
		Participant: p.Participant, TimingPoint: p.TimingPoint, Run: run, Hits: p.Detail.Hits, RSSI: p.Detail.RSSI,
		Device: p.Detail.BoxID, PassingNo: p.Detail.PassingNo, IsActive: p.Detail.IsActive,
		Battery: p.Detail.Battery, Source: p.Source,
	}
	if p.Participant != nil {
		r.Bib = p.Participant.Bib
	}
	return r
}

// Manager runs one worker per destination.
type Manager struct {
	store  *store.Store
	hub    *hub.Hub
	client *http.Client
	log    *slog.Logger

	mu      sync.Mutex
	workers map[int64]context.CancelFunc
	wake    map[int64]chan struct{}
	ctx     context.Context
}

func NewManager(st *store.Store, h *hub.Hub, log *slog.Logger) *Manager {
	return &Manager{
		store: st, hub: h, log: log,
		client:  &http.Client{Timeout: 15 * time.Second},
		workers: map[int64]context.CancelFunc{},
		wake:    map[int64]chan struct{}{},
	}
}

// Start launches workers for all enabled destinations.
func (m *Manager) Start(ctx context.Context) error {
	m.ctx = ctx
	return m.Reload()
}

// Reload restarts workers to match the destinations table.
func (m *Manager) Reload() error {
	dests, err := m.store.Destinations(m.ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, cancel := range m.workers {
		cancel()
		delete(m.workers, id)
		delete(m.wake, id)
	}
	for _, d := range dests {
		if !d.Enabled {
			continue
		}
		ctx, cancel := context.WithCancel(m.ctx)
		wake := make(chan struct{}, 1)
		m.workers[d.ID] = cancel
		m.wake[d.ID] = wake
		go m.run(ctx, d.ID, wake)
	}
	return nil
}

// Notify wakes every worker (called after a new passing is queued).
func (m *Manager) Notify() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ch := range m.wake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) run(ctx context.Context, destID int64, wake <-chan struct{}) {
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		for m.flush(ctx, destID) {
			// keep draining while full batches go out
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-t.C:
		}
	}
}

// flush sends one batch. It reports whether more work may be waiting.
func (m *Manager) flush(ctx context.Context, destID int64) bool {
	d, err := m.store.Destination(ctx, destID)
	if err != nil {
		return false
	}
	batch := d.BatchSize
	if d.Kind == "template" {
		batch = 1
	}
	ids, err := m.store.Due(ctx, destID, batch)
	if err != nil || len(ids) == 0 {
		return false
	}
	set, _ := m.store.Settings(ctx)

	var send []store.Passing
	var skip []int64
	for _, id := range ids {
		p, err := m.store.GetPassing(ctx, id)
		if err != nil {
			skip = append(skip, id)
			continue
		}
		if d.OnlyKnown && p.Participant == nil {
			skip = append(skip, id)
			continue
		}
		send = append(send, p)
	}
	if len(skip) > 0 {
		_ = m.store.MarkSkipped(ctx, destID, skip)
	}
	if len(send) == 0 {
		m.publishStats(ctx, destID)
		return true
	}

	sendIDs := make([]int64, len(send))
	for i, p := range send {
		sendIDs[i] = p.ID
	}
	err = m.Send(ctx, d, set, send)
	if err != nil {
		attempts, _ := m.store.Attempts(ctx, destID, sendIDs[0]) // the batch shares one schedule
		next := time.Now().Add(backoff(attempts))
		permanent := errors.Is(err, errPermanent)
		m.log.Warn("relay delivery failed", "destination", d.Name, "passings", len(send), "err", err, "retry_in", time.Until(next).Round(time.Second))
		_ = m.store.MarkFailed(ctx, destID, sendIDs, err.Error(), next, permanent)
		m.publishStats(ctx, destID)
		return false
	}
	_ = m.store.MarkDelivered(ctx, destID, sendIDs)
	m.publishStats(ctx, destID)
	return len(ids) == batch
}

func (m *Manager) publishStats(ctx context.Context, destID int64) {
	st, err := m.store.Stats(ctx, destID)
	if err == nil {
		m.hub.Publish(hub.TypeDelivery, map[string]any{"destination_id": destID, "stats": st})
	}
}

func backoff(attempts int) time.Duration {
	d := minBackoff << min(attempts, 10)
	if d > maxBackoff || d <= 0 {
		return maxBackoff
	}
	return d
}

var errPermanent = errors.New("permanent")

type permanentError struct{ msg string }

func (e permanentError) Error() string        { return e.msg }
func (e permanentError) Is(target error) bool { return target == errPermanent }

// Send delivers passings to a destination once, without touching the outbox.
func (m *Manager) Send(ctx context.Context, d store.Destination, set store.Settings, ps []store.Passing) error {
	switch d.Kind {
	case "template":
		for _, p := range ps {
			if err := m.sendTemplate(ctx, d, set, p, m.runFor(ctx, set, p)); err != nil {
				return err
			}
		}
		return nil
	default:
		recs := make([]PassingRecord, len(ps))
		for i, p := range ps {
			recs[i] = Record(p, m.runFor(ctx, set, p))
		}
		return m.sendWebhook(ctx, d, Payload{
			Type: "passings", DeliveryID: deliveryID(d.ID, ps), SentAt: time.Now().UTC(),
			EventName: set.EventName, TimingPoint: set.TimingPoint, Passings: recs,
		})
	}
}

func (m *Manager) runFor(ctx context.Context, set store.Settings, p store.Passing) *store.Run {
	if (p.TimingPoint != set.FinishPoint && p.TimingPoint != set.StartPoint) || p.ID == 0 {
		return nil
	}
	run, _ := m.store.RunFor(ctx, set, p.ID)
	return run
}

// SendTest posts a sample payload so a destination can be checked from the UI.
func (m *Manager) SendTest(ctx context.Context, d store.Destination) error {
	set, _ := m.store.Settings(ctx)
	sample := store.Passing{
		ID: 0, Source: "test", Transponder: "TEST001", Timestamp: time.Now().UTC(), TimingPoint: set.FinishPoint,
		Participant: &store.Participant{Bib: "0", FirstName: "Test", LastName: "Rider"},
	}
	run := &store.Run{Transponder: "TEST001", Participant: sample.Participant, Start: sample.Timestamp.Add(-47312 * time.Millisecond),
		Finish: sample.Timestamp, ElapsedMS: 47312, RunNo: 1}
	sample.Detail.Time = time.Now().Format("15:04:05.000")
	sample.Detail.Date = time.Now().Format("2006-01-02")
	if d.Kind == "template" {
		return m.sendTemplate(ctx, d, set, sample, run)
	}
	return m.sendWebhook(ctx, d, Payload{
		Type: "test", DeliveryID: fmt.Sprintf("test-%d", time.Now().UnixNano()), SentAt: time.Now().UTC(),
		EventName: set.EventName, TimingPoint: set.TimingPoint, Passings: []PassingRecord{Record(sample, run)},
	})
}

// deliveryID is stable for the same batch, so receivers can de-duplicate retries.
func deliveryID(destID int64, ps []store.Passing) string {
	return fmt.Sprintf("d%d-p%d-%d", destID, ps[0].ID, ps[len(ps)-1].ID)
}

// Sign returns the hex HMAC-SHA256 of body with secret.
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *Manager) sendWebhook(ctx context.Context, d store.Destination, payload Payload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	method := strings.ToUpper(d.Method)
	if method == "" || method == "GET" {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, d.URL, bytes.NewReader(body))
	if err != nil {
		return permanentError{"bad URL: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "OpenRaceResult")
	req.Header.Set("Idempotency-Key", payload.DeliveryID)
	req.Header.Set("X-ORR-Delivery", payload.DeliveryID)
	if d.Secret != "" {
		ts := strconv.FormatInt(payload.SentAt.Unix(), 10)
		req.Header.Set("X-ORR-Timestamp", ts)
		req.Header.Set("X-ORR-Signature", "sha256="+Sign(d.Secret, []byte(ts+"."+string(body))))
	}
	for k, v := range d.Headers {
		req.Header.Set(k, v)
	}
	return m.do(req)
}

// Placeholders available in template URLs and bodies.
var Placeholders = []string{"{bib}", "{transponder}", "{time}", "{date}", "{timestamp}", "{unix_ms}",
	"{first_name}", "{last_name}", "{category}", "{timing_point}", "{event_name}", "{device}", "{passing_id}",
	"{elapsed}", "{elapsed_ms}", "{start_time}", "{run_no}"}

// FormatElapsed renders a run time as m:ss.mmm (h:mm:ss.mmm past an hour).
func FormatElapsed(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	h, m, s, frac := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, ms%1000
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%03d", h, m, s, frac)
	}
	return fmt.Sprintf("%d:%02d.%03d", m, s, frac)
}

func expand(tmpl string, set store.Settings, p store.Passing, run *store.Run, escape func(string) string) string {
	var bib, first, last, cat, elapsed, elapsedMS, startTime, runNo string
	if p.Participant != nil {
		bib, first, last, cat = p.Participant.Bib, p.Participant.FirstName, p.Participant.LastName, p.Participant.Category
	}
	if run != nil {
		elapsed, elapsedMS = FormatElapsed(run.ElapsedMS), strconv.FormatInt(run.ElapsedMS, 10)
		startTime, runNo = run.Start.Format(time.RFC3339Nano), strconv.Itoa(run.RunNo)
	}
	vals := []string{bib, p.Transponder, p.Detail.Time, p.Detail.Date, p.Timestamp.Format(time.RFC3339Nano),
		strconv.FormatInt(p.Timestamp.UnixMilli(), 10), first, last, cat, p.TimingPoint, set.EventName,
		p.Detail.BoxID, strconv.FormatInt(p.ID, 10), elapsed, elapsedMS, startTime, runNo}
	pairs := make([]string, 0, 2*len(vals))
	for i, ph := range Placeholders {
		pairs = append(pairs, ph, escape(vals[i]))
	}
	return strings.NewReplacer(pairs...).Replace(tmpl)
}

// jsonEscape makes a value safe inside a JSON string literal in a body template.
func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func (m *Manager) sendTemplate(ctx context.Context, d store.Destination, set store.Settings, p store.Passing, run *store.Run) error {
	u := expand(d.URL, set, p, run, url.QueryEscape)
	method := strings.ToUpper(d.Method)
	if method == "" {
		method = "GET"
	}
	var body io.Reader
	if d.Body != "" && method != "GET" {
		body = strings.NewReader(expand(d.Body, set, p, run, jsonEscape))
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return permanentError{"bad URL: " + err.Error()}
	}
	req.Header.Set("User-Agent", "OpenRaceResult")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("d%d-p%d", d.ID, p.ID))
	if body != nil && strings.HasPrefix(strings.TrimSpace(d.Body), "{") {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range d.Headers {
		req.Header.Set(k, v)
	}
	return m.do(req)
}

var reTags = regexp.MustCompile(`(?s)<(script|style)[^>]*>.*?</(script|style)>|<[^>]+>`)

// summarize turns a response body (often an HTML error page) into one short line.
func summarize(body []byte) string {
	text := strings.Join(strings.Fields(reTags.ReplaceAllString(string(body), " ")), " ")
	if len(text) > 160 {
		text = text[:157] + "..."
	}
	return text
}

func (m *Manager) do(req *http.Request) error {
	resp, err := m.client.Do(req)
	if err != nil {
		return err // network errors are always retried
	}
	defer resp.Body.Close()
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg := fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	if text := summarize(snippet); text != "" {
		msg += ": " + text
	}
	// 4xx means the remote rejected the request itself; retrying will not help
	// (except timeouts and rate limits). Those wait for a manual retry.
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 408 && resp.StatusCode != 429 {
		return permanentError{msg}
	}
	return errors.New(msg)
}
