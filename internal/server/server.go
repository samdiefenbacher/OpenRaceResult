// Package server is the local web UI and JSON API.
package server

import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/samdiefenbacher/OpenRaceResult/internal/app"
	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
	"github.com/samdiefenbacher/OpenRaceResult/internal/reader"
	"github.com/samdiefenbacher/OpenRaceResult/internal/relay"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

// The SvelteKit build (web/) is copied into dist/ by `make web`.
//
//go:embed all:dist
var dist embed.FS

type Server struct {
	a        *app.App
	version  string
	shutdown func()
}

func New(a *app.App, version string, shutdown func()) http.Handler {
	s := &Server{a: a, version: version, shutdown: shutdown}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("GET /api/ports", s.ports)
	mux.HandleFunc("POST /api/detect", s.detect)
	mux.HandleFunc("POST /api/reader/start", s.readerStart)
	mux.HandleFunc("POST /api/reader/stop", s.readerStop)
	mux.HandleFunc("POST /api/reader/command", s.readerCommand)
	mux.HandleFunc("GET /api/raw", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.a.RecentRaw()) })

	mux.HandleFunc("GET /api/passings", s.passings)
	mux.HandleFunc("GET /api/passings.csv", s.passingsCSV)
	mux.HandleFunc("GET /api/reads", s.reads)
	mux.HandleFunc("GET /api/reads.csv", s.readsCSV)
	mux.HandleFunc("POST /api/passings", s.manualPassing)
	mux.HandleFunc("DELETE /api/passings", s.clearPassings)
	mux.HandleFunc("GET /api/runs", s.runs)
	mux.HandleFunc("GET /api/runs.csv", s.runsCSV)
	mux.HandleFunc("PUT /api/runs/{id}/session", s.fileRun)

	mux.HandleFunc("GET /api/sessions", s.sessions)
	mux.HandleFunc("POST /api/sessions", s.saveSession)
	mux.HandleFunc("POST /api/sessions/template", s.sessionTemplate)
	mux.HandleFunc("PUT /api/sessions/{id}", s.saveSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", s.deleteSession)
	mux.HandleFunc("POST /api/sessions/{id}/status", s.sessionStatus)
	mux.HandleFunc("POST /api/sessions/{id}/move", s.moveSession)
	mux.HandleFunc("GET /api/sessions/{id}/results", s.sessionResults)
	mux.HandleFunc("POST /api/sessions/{id}/seed", s.seedSession)
	mux.HandleFunc("PUT /api/sessions/{id}/heats", s.setHeat)

	mux.HandleFunc("GET /api/participants", s.participants)
	mux.HandleFunc("POST /api/participants", s.saveParticipant)
	mux.HandleFunc("PUT /api/participants/{id}", s.saveParticipant)
	mux.HandleFunc("DELETE /api/participants/{id}", s.deleteParticipant)
	mux.HandleFunc("POST /api/participants/import", s.importParticipants)
	mux.HandleFunc("POST /api/assign", s.assign)
	mux.HandleFunc("DELETE /api/assign", s.unassign)

	mux.HandleFunc("GET /api/destinations", s.destinations)
	mux.HandleFunc("POST /api/destinations", s.saveDestination)
	mux.HandleFunc("PUT /api/destinations/{id}", s.saveDestination)
	mux.HandleFunc("DELETE /api/destinations/{id}", s.deleteDestination)
	mux.HandleFunc("POST /api/destinations/{id}/test", s.testDestination)
	mux.HandleFunc("POST /api/destinations/{id}/retry", s.retryDestination)
	mux.HandleFunc("POST /api/destinations/{id}/backfill", s.backfillDestination)

	mux.HandleFunc("POST /api/shutdown", s.quit)
	mux.HandleFunc("GET /ws", s.ws)
	mux.Handle("/", s.ui())
	return guard(mux)
}

// guard blocks cross-site requests to the local API (a web page in the same
// browser must not be able to drive the timing box or exfiltrate results).
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && r.Method != http.MethodGet {
			if !strings.EqualFold(strings.TrimPrefix(strings.TrimPrefix(origin, "http://"), "https://"), r.Host) {
				http.Error(w, "cross-origin request blocked", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ui serves the embedded SPA, falling back to index.html for client routes.
func (s *Server) ui() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(sub, path); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			fmt.Fprintln(w, "OpenRaceResult API is running, but the web UI was not built into this binary.\nRun `make web` (or `cd web && npm run build`) and rebuild.")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

// ------------------------------------------------------------------ helpers

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, store.ErrNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// ------------------------------------------------------------- reader/status

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	n, _ := s.a.Store.PassingCount(r.Context())
	writeJSON(w, 200, map[string]any{
		"version":  s.version,
		"reader":   s.a.Reader.Status(),
		"passings": n,
		"assign":   s.a.AssignArmed(),
	})
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	set, err := s.a.Store.Settings(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, set)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var set store.Settings
	if err := readJSON(r, &set); err != nil {
		writeErr(w, err)
		return
	}
	if set.EventDate != "" {
		if _, err := time.Parse("2006-01-02", set.EventDate); err != nil {
			writeErr(w, errors.New("event date must be YYYY-MM-DD"))
			return
		}
	}
	if set.Timezone != "" {
		if _, err := time.LoadLocation(set.Timezone); err != nil {
			writeErr(w, fmt.Errorf("unknown time zone %q", set.Timezone))
			return
		}
	}
	if err := s.a.Store.SaveSettings(r.Context(), set); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, set)
}

func (s *Server) ports(w http.ResponseWriter, r *http.Request) {
	ports, err := reader.Ports()
	resp := map[string]any{"ports": ports}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, 200, resp)
}

func (s *Server) detect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LAN bool `json:"lan"`
	}
	_ = readJSON(r, &req)
	set, _ := s.a.Store.Settings(r.Context())
	skip := ""
	if s.a.Reader.Running() && set.SourceType == "serial" {
		skip = set.SerialPort // can't open a port we are already reading
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, 200, map[string]any{"found": reader.Detect(ctx, set.BaudRate, skip, req.LAN), "skipped": skip})
}

func (s *Server) readerStart(w http.ResponseWriter, r *http.Request) {
	if err := s.a.StartReader(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, s.a.Reader.Status())
}

func (s *Server) readerStop(w http.ResponseWriter, r *http.Request) {
	s.a.Reader.Stop()
	writeJSON(w, 200, s.a.Reader.Status())
}

func (s *Server) readerCommand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" || strings.ContainsAny(cmd, "\r\n") {
		writeErr(w, errors.New("enter one command"))
		return
	}
	if err := s.a.Reader.Send(cmd); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"sent": true})
}

// ---------------------------------------------------------------- passings

func (s *Server) passings(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 5000 {
		limit = 200
	}
	ps, err := s.a.Store.RecentPassings(r.Context(), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, ps)
}

// passingsCSV exports every chip read (kept for existing links).
func (s *Server) passingsCSV(w http.ResponseWriter, r *http.Request) {
	s.writeReadsCSV(w, r, store.ReadFilter{}, "chip-reads.csv")
}

// readFilter parses ?q=&point=&kind=&from=&to=&before=&limit= . Times accept
// RFC 3339 or the browser's local "2006-01-02T15:04" form.
func readFilter(r *http.Request) (store.ReadFilter, error) {
	q := r.URL.Query()
	f := store.ReadFilter{Search: q.Get("q"), Point: q.Get("point"), Kind: q.Get("kind")}
	parse := func(v string) (time.Time, error) {
		if v == "" {
			return time.Time{}, nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("can't read the time %q", v)
	}
	var err error
	if f.From, err = parse(q.Get("from")); err != nil {
		return f, err
	}
	if f.To, err = parse(q.Get("to")); err != nil {
		return f, err
	}
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	return f, nil
}

// reads pages through the full chip-read history.
func (s *Server) reads(w http.ResponseWriter, r *http.Request) {
	f, err := readFilter(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	rows, total, err := s.a.Store.Reads(r.Context(), f)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"reads": rows, "total": total})
}

func (s *Server) readsCSV(w http.ResponseWriter, r *http.Request) {
	f, err := readFilter(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	f.Limit, f.BeforeID = 0, 0
	s.writeReadsCSV(w, r, f, "chip-reads.csv")
}

func (s *Server) writeReadsCSV(w http.ResponseWriter, r *http.Request, f store.ReadFilter, name string) {
	ps, _, err := s.a.Store.Reads(r.Context(), f)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "timestamp", "timing_point", "type", "transponder", "bib", "first_name", "last_name", "category",
		"device", "passing_no", "loop_id", "stored", "hits", "rssi", "battery", "source", "received_at", "raw"})
	for i := len(ps) - 1; i >= 0; i-- {
		p := ps[i]
		var bib, fn, ln, cat string
		if p.Participant != nil {
			bib, fn, ln, cat = p.Participant.Bib, p.Participant.FirstName, p.Participant.LastName, p.Participant.Category
		}
		kind := p.Flag
		if kind == "" {
			kind = "race"
		}
		_ = cw.Write([]string{strconv.FormatInt(p.ID, 10), p.Timestamp.Format(time.RFC3339Nano), p.TimingPoint, kind, p.Transponder,
			bib, fn, ln, cat, p.Detail.BoxID, strconv.Itoa(p.Detail.PassingNo), strconv.Itoa(p.Detail.LoopID),
			strconv.FormatBool(p.Detail.Stored), strconv.Itoa(p.Detail.Hits), strconv.FormatFloat(p.Detail.RSSI, 'f', 2, 64),
			strconv.FormatFloat(p.Detail.Battery, 'f', 2, 64), p.Source, p.ReceivedAt.Format(time.RFC3339Nano), p.Raw})
	}
	cw.Flush()
}

// manualPassing records a hand-entered passing (missed chip, or testing).
func (s *Server) manualPassing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Transponder string `json:"transponder"`
		Bib         string `json:"bib"`
		Start       bool   `json:"start"` // record at the loop (start) point instead of the box
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	chip := strings.TrimSpace(req.Transponder)
	if chip == "" && req.Bib != "" {
		ps, _ := s.a.Store.Participants(r.Context())
		for _, p := range ps {
			if p.Bib == req.Bib {
				chip = p.Transponder
			}
		}
		if chip == "" {
			writeErr(w, fmt.Errorf("bib %s has no transponder assigned", req.Bib))
			return
		}
	}
	if chip == "" {
		writeErr(w, errors.New("enter a transponder or bib"))
		return
	}
	now := time.Now()
	p := &protocol.Passing{Transponder: chip, Date: now.Format("2006-01-02"), Time: now.Format("15:04:05.000"), LoopOnly: req.Start}
	if req.Start {
		p.LoopID = -1 // falls through to the default loop point name
	}
	if err := s.a.Record("manual", p, ""); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]bool{"ok": true})
}

func (s *Server) clearPassings(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "yes" {
		writeErr(w, errors.New("add ?confirm=yes to delete every passing"))
		return
	}
	if err := s.a.Store.ClearPassings(r.Context()); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"cleared": true})
}

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	set, _ := s.a.Store.Settings(r.Context())
	runs, err := s.a.Store.Runs(r.Context(), set)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, runs)
}

func (s *Server) runsCSV(w http.ResponseWriter, r *http.Request) {
	set, _ := s.a.Store.Settings(r.Context())
	runs, err := s.a.Store.Runs(r.Context(), set)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="runs.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"bib", "first_name", "last_name", "category", "transponder", "run_no", "start", "finish", "elapsed", "elapsed_ms"})
	for i := len(runs) - 1; i >= 0; i-- {
		run := runs[i]
		var bib, fn, ln, cat string
		if run.Participant != nil {
			bib, fn, ln, cat = run.Participant.Bib, run.Participant.FirstName, run.Participant.LastName, run.Participant.Category
		}
		_ = cw.Write([]string{bib, fn, ln, cat, run.Transponder, strconv.Itoa(run.RunNo), run.Start.Format(time.RFC3339Nano),
			run.Finish.Format(time.RFC3339Nano), relay.FormatElapsed(run.ElapsedMS), strconv.FormatInt(run.ElapsedMS, 10)})
	}
	cw.Flush()
}

// ------------------------------------------------------------ participants

func (s *Server) participants(w http.ResponseWriter, r *http.Request) {
	ps, err := s.a.Store.Participants(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, ps)
}

func (s *Server) saveParticipant(w http.ResponseWriter, r *http.Request) {
	var p store.Participant
	if err := readJSON(r, &p); err != nil {
		writeErr(w, err)
		return
	}
	p.ID = pathID(r)
	if err := s.a.Store.SaveParticipant(r.Context(), &p); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) deleteParticipant(w http.ResponseWriter, r *http.Request) {
	if err := s.a.Store.DeleteParticipant(r.Context(), pathID(r)); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

// importParticipants takes CSV with a header row. Recognised columns (any
// order, case-insensitive): bib, first_name/first/firstname, last_name/last/
// lastname/surname, name (split on the first space), category/class/division,
// transponder/chip/tag.
func (s *Server) importParticipants(w http.ResponseWriter, r *http.Request) {
	cr := csv.NewReader(io.LimitReader(r.Body, 8<<20))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		writeErr(w, fmt.Errorf("CSV: %w", err))
		return
	}
	if len(rows) < 2 {
		writeErr(w, errors.New("CSV needs a header row and at least one participant"))
		return
	}
	col := map[string]int{}
	aliases := map[string]string{"first": "first_name", "firstname": "first_name", "first name": "first_name",
		"last": "last_name", "lastname": "last_name", "last name": "last_name", "surname": "last_name",
		"class": "category", "division": "category", "chip": "transponder", "tag": "transponder",
		"transponder code": "transponder", "bib number": "bib", "number": "bib"}
	for i, h := range rows[0] {
		k := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, bom)))
		if a, ok := aliases[k]; ok {
			k = a
		}
		col[k] = i
	}
	get := func(row []string, k string) string {
		if i, ok := col[k]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	var ps []store.Participant
	for _, row := range rows[1:] {
		p := store.Participant{Bib: get(row, "bib"), FirstName: get(row, "first_name"), LastName: get(row, "last_name"),
			Category: get(row, "category"), Transponder: get(row, "transponder")}
		if p.FirstName == "" && p.LastName == "" {
			p.FirstName, p.LastName, _ = strings.Cut(get(row, "name"), " ")
		}
		if p.Bib == "" && p.FirstName == "" && p.LastName == "" && p.Transponder == "" {
			continue
		}
		ps = append(ps, p)
	}
	n, err := s.a.Store.ImportParticipants(r.Context(), ps)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"imported": n})
}

func (s *Server) assign(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParticipantID int64  `json:"participant_id"`
		Transponder   string `json:"transponder"` // set directly instead of waiting for a read
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if req.Transponder != "" {
		p, err := s.a.Store.AssignTransponder(r.Context(), req.ParticipantID, strings.TrimSpace(req.Transponder))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
		return
	}
	if _, err := s.a.Store.Participant(r.Context(), req.ParticipantID); err != nil {
		writeErr(w, err)
		return
	}
	s.a.ArmAssign(req.ParticipantID)
	writeJSON(w, 200, map[string]any{"armed": req.ParticipantID})
}

func (s *Server) unassign(w http.ResponseWriter, r *http.Request) {
	s.a.ArmAssign(0)
	writeJSON(w, 200, map[string]any{"armed": 0})
}

// ------------------------------------------------------------ destinations

type destView struct {
	store.Destination
	Stats store.DeliveryStats `json:"stats"`
}

func (s *Server) destinations(w http.ResponseWriter, r *http.Request) {
	ds, err := s.a.Store.Destinations(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]destView, len(ds))
	for i, d := range ds {
		st, _ := s.a.Store.Stats(r.Context(), d.ID)
		out[i] = destView{d, st}
	}
	writeJSON(w, 200, map[string]any{"destinations": out, "placeholders": relay.Placeholders})
}

func (s *Server) saveDestination(w http.ResponseWriter, r *http.Request) {
	var d store.Destination
	if err := readJSON(r, &d); err != nil {
		writeErr(w, err)
		return
	}
	d.ID = pathID(r)
	d.Name, d.URL = strings.TrimSpace(d.Name), strings.TrimSpace(d.URL)
	if d.Kind != "webhook" && d.Kind != "template" {
		writeErr(w, errors.New("kind must be webhook or template"))
		return
	}
	if !strings.HasPrefix(d.URL, "http://") && !strings.HasPrefix(d.URL, "https://") {
		writeErr(w, errors.New("URL must start with http:// or https://"))
		return
	}
	if d.Name == "" {
		d.Name = d.URL
	}
	if err := s.a.Store.SaveDestination(r.Context(), &d); err != nil {
		writeErr(w, err)
		return
	}
	_ = s.a.Store.RetryNow(r.Context(), d.ID)
	_ = s.a.Relay.Reload()
	writeJSON(w, 200, d)
}

func (s *Server) deleteDestination(w http.ResponseWriter, r *http.Request) {
	if err := s.a.Store.DeleteDestination(r.Context(), pathID(r)); err != nil {
		writeErr(w, err)
		return
	}
	_ = s.a.Relay.Reload()
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) testDestination(w http.ResponseWriter, r *http.Request) {
	d, err := s.a.Store.Destination(r.Context(), pathID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	if err := s.a.Relay.SendTest(r.Context(), d); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) retryDestination(w http.ResponseWriter, r *http.Request) {
	n, err := s.a.Store.RetryFailed(r.Context(), pathID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	s.a.Relay.Notify()
	writeJSON(w, 200, map[string]int64{"requeued": n})
}

func (s *Server) backfillDestination(w http.ResponseWriter, r *http.Request) {
	n, err := s.a.Store.Backfill(r.Context(), pathID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	s.a.Relay.Notify()
	writeJSON(w, 200, map[string]int64{"queued": n})
}

func (s *Server) quit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]bool{"stopping": true})
	go func() {
		time.Sleep(200 * time.Millisecond)
		s.shutdown()
	}()
}

// ------------------------------------------------------------------- live

// ws streams hub events as JSON text frames. Local clients only by default;
// the origin check rejects other sites' pages.
func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	events, cancel := s.a.Hub.Subscribe()
	defer cancel()
	ctx := c.CloseRead(r.Context())

	// Send the current reader status first so a fresh page is in sync.
	hello, _ := json.Marshal(map[string]any{"type": "status", "at": time.Now().UTC(), "data": s.a.Reader.Status()})
	_ = c.Write(ctx, websocket.MessageText, hello)
	for {
		select {
		case <-ctx.Done():
			return
		case b, ok := <-events:
			if !ok {
				return
			}
			wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.Write(wctx, websocket.MessageText, b)
			wcancel()
			if err != nil {
				return
			}
		}
	}
}

// bom is the UTF-8 byte order mark Excel puts at the start of CSV exports.
const bom = "\uFEFF"
