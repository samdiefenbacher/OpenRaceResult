package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Session kinds. Practice and qualifying rank riders by their best counted
// run; heat rounds and finals rank each heat by finish order.
const (
	KindPractice   = "practice"
	KindQualifying = "qualifying"
	KindHeats      = "heats"
	KindFinal      = "final"
)

// Session statuses. Exactly one session can be running; completed runs are
// filed under it.
const (
	StatusUpcoming = "upcoming"
	StatusRunning  = "running"
	StatusDone     = "done"
)

const raceSchema = `
CREATE TABLE IF NOT EXISTS sessions (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL,
  kind       TEXT NOT NULL,
  day        INTEGER NOT NULL DEFAULT 1,
  position   INTEGER NOT NULL DEFAULT 0,
  status     TEXT NOT NULL DEFAULT 'upcoming',
  max_runs   INTEGER NOT NULL DEFAULT 0,
  advance    INTEGER NOT NULL DEFAULT 0,
  heat_size  INTEGER NOT NULL DEFAULT 4,
  category   TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS session_runs (
  finish_id  INTEGER PRIMARY KEY REFERENCES passings(id) ON DELETE CASCADE,
  session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS heat_riders (
  session_id     INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
  heat_no        INTEGER NOT NULL,
  seed           INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (session_id, participant_id)
);
`

// Session is one block of the race-day schedule.
type Session struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Day      int    `json:"day"`      // 1-based race day
	Position int    `json:"position"` // order within the event
	Status   string `json:"status"`
	// MaxRuns counts only each rider's first N runs (0 = all runs count).
	MaxRuns int `json:"max_runs"`
	// Advance is how many riders move on: top N overall for practice and
	// qualifying, top N of each heat for heat rounds. 0 = nobody is cut.
	Advance  int    `json:"advance"`
	HeatSize int    `json:"heat_size"` // riders per heat (heats and finals)
	Category string `json:"category"`  // only riders in this category ("" = everyone)
	Runs     int    `json:"runs"`      // runs filed under this session
}

// Heated reports whether the session runs riders in heats ranked by finish order.
func (s Session) Heated() bool { return s.Kind == KindHeats || s.Kind == KindFinal }

const sessionCols = `s.id, s.name, s.kind, s.day, s.position, s.status, s.max_runs, s.advance, s.heat_size, s.category,
	(SELECT COUNT(*) FROM session_runs r WHERE r.session_id = s.id)`

func scanSession(sc interface{ Scan(...any) error }) (Session, error) {
	var x Session
	err := sc.Scan(&x.ID, &x.Name, &x.Kind, &x.Day, &x.Position, &x.Status, &x.MaxRuns, &x.Advance, &x.HeatSize, &x.Category, &x.Runs)
	return x, err
}

func (s *Store) Sessions(ctx context.Context) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionCols+` FROM sessions s ORDER BY s.day, s.position, s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) Session(ctx context.Context, id int64) (Session, error) {
	x, err := scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionCols+` FROM sessions s WHERE s.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// RunningSession returns the session currently running, if any.
func (s *Store) RunningSession(ctx context.Context) (*Session, error) {
	x, err := scanSession(s.db.QueryRowContext(ctx, `SELECT `+sessionCols+` FROM sessions s WHERE s.status=? LIMIT 1`, StatusRunning))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

func validKind(k string) bool {
	return k == KindPractice || k == KindQualifying || k == KindHeats || k == KindFinal
}

// SaveSession inserts (ID 0) or updates a session's setup.
func (s *Store) SaveSession(ctx context.Context, x *Session) error {
	x.Name = strings.TrimSpace(x.Name)
	if x.Name == "" {
		return errors.New("give the session a name")
	}
	if !validKind(x.Kind) {
		return errors.New("choose practice, qualifying, heats or final")
	}
	if x.Day < 1 {
		x.Day = 1
	}
	if x.HeatSize < 2 {
		x.HeatSize = 4
	}
	if x.MaxRuns < 0 || x.Advance < 0 {
		return errors.New("runs and advancing riders can't be negative")
	}
	if x.ID == 0 {
		if x.Position == 0 {
			_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(position),0)+1 FROM sessions WHERE day=?`, x.Day).Scan(&x.Position)
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO sessions(name,kind,day,position,status,max_runs,advance,heat_size,category,created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`, x.Name, x.Kind, x.Day, x.Position, StatusUpcoming, x.MaxRuns, x.Advance, x.HeatSize, x.Category, now())
		if err != nil {
			return err
		}
		x.ID, _ = res.LastInsertId()
		x.Status = StatusUpcoming
		return nil
	}
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET name=?,kind=?,day=?,position=?,max_runs=?,advance=?,heat_size=?,category=? WHERE id=?`,
		x.Name, x.Kind, x.Day, x.Position, x.MaxRuns, x.Advance, x.HeatSize, x.Category, x.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id=?`, id)
	return err
}

// MoveSession swaps a session with its neighbour on the same day (dir -1 up, +1 down).
func (s *Store) MoveSession(ctx context.Context, id int64, dir int) error {
	list, err := s.Sessions(ctx)
	if err != nil {
		return err
	}
	var day []Session
	for _, x := range list {
		if cur, _ := s.Session(ctx, id); x.Day == cur.Day {
			day = append(day, x)
		}
	}
	for i, x := range day {
		j := i + dir
		if x.ID != id || j < 0 || j >= len(day) {
			continue
		}
		day[i], day[j] = day[j], day[i]
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for pos, y := range day {
			if _, err := tx.ExecContext(ctx, `UPDATE sessions SET position=? WHERE id=?`, pos+1, y.ID); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	return nil
}

// SetSessionStatus starts, finishes or reopens a session. Starting one
// finishes whichever session was running.
func (s *Store) SetSessionStatus(ctx context.Context, id int64, status string) error {
	if status != StatusUpcoming && status != StatusRunning && status != StatusDone {
		return errors.New("unknown status")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if status == StatusRunning {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET status=? WHERE status=? AND id<>?`, StatusDone, StatusRunning, id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE sessions SET status=? WHERE id=?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// FileRun puts a run (by its finish passing) under a session; 0 removes it.
func (s *Store) FileRun(ctx context.Context, finishID, sessionID int64) error {
	if sessionID == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM session_runs WHERE finish_id=?`, finishID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO session_runs(finish_id, session_id) VALUES(?,?)
		ON CONFLICT(finish_id) DO UPDATE SET session_id=excluded.session_id`, finishID, sessionID)
	return err
}

func (s *Store) runSessions(ctx context.Context) (map[int64]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT finish_id, session_id FROM session_runs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]int64{}
	for rows.Next() {
		var f, sid int64
		if err := rows.Scan(&f, &sid); err != nil {
			return nil, err
		}
		m[f] = sid
	}
	return m, rows.Err()
}

// ------------------------------------------------------------------ results

// Standing is one rider's line in a practice or qualifying session.
type Standing struct {
	Rank        int          `json:"rank"`
	Transponder string       `json:"transponder"`
	Participant *Participant `json:"participant"`
	Runs        []Run        `json:"runs"`   // counted runs, in order
	Extra       int          `json:"extra"`  // runs beyond MaxRuns (not counted)
	Best        *Run         `json:"best"`   // fastest counted run
	GapMS       int64        `json:"gap_ms"` // behind the leader
	Advances    bool         `json:"advances"`
}

// HeatLine is one rider in a heat.
type HeatLine struct {
	Participant Participant `json:"participant"`
	Seed        int         `json:"seed"`
	Place       int         `json:"place"` // 0 = no finish yet
	Run         *Run        `json:"run"`
	Advances    bool        `json:"advances"`
}

type Heat struct {
	No     int        `json:"no"`
	Riders []HeatLine `json:"riders"`
}

// SessionResults is everything the Race day page shows for a session.
type SessionResults struct {
	Session   Session    `json:"session"`
	Standings []Standing `json:"standings,omitempty"`
	Heats     []Heat     `json:"heats,omitempty"`
	Unseeded  []Run      `json:"unseeded,omitempty"` // heat-session runs by riders not in a heat
}

// Results ranks a session.
func (s *Store) Results(ctx context.Context, set Settings, id int64) (SessionResults, error) {
	sess, err := s.Session(ctx, id)
	if err != nil {
		return SessionResults{}, err
	}
	all, err := s.Runs(ctx, set)
	if err != nil {
		return SessionResults{}, err
	}
	var runs []Run // oldest first
	for i := len(all) - 1; i >= 0; i-- {
		r := all[i]
		if r.SessionID != id {
			continue
		}
		if sess.Category != "" && (r.Participant == nil || !strings.EqualFold(r.Participant.Category, sess.Category)) {
			continue
		}
		runs = append(runs, r)
	}
	out := SessionResults{Session: sess}
	if sess.Heated() {
		out.Heats, out.Unseeded, err = s.heatResults(ctx, sess, runs)
		return out, err
	}
	out.Standings = standings(sess, runs)
	return out, nil
}

func standings(sess Session, runs []Run) []Standing {
	byChip := map[string]*Standing{}
	var order []string
	for _, r := range runs {
		st := byChip[r.Transponder]
		if st == nil {
			st = &Standing{Transponder: r.Transponder, Participant: r.Participant}
			byChip[r.Transponder] = st
			order = append(order, r.Transponder)
		}
		if sess.MaxRuns > 0 && len(st.Runs) >= sess.MaxRuns {
			st.Extra++
			continue
		}
		st.Runs = append(st.Runs, r)
		if st.Best == nil || r.ElapsedMS < st.Best.ElapsedMS {
			rr := r
			st.Best = &rr
		}
	}
	out := make([]Standing, 0, len(order))
	for _, c := range order {
		out = append(out, *byChip[c])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Best.ElapsedMS < out[j].Best.ElapsedMS })
	for i := range out {
		out[i].Rank = i + 1
		out[i].GapMS = out[i].Best.ElapsedMS - out[0].Best.ElapsedMS
		out[i].Advances = sess.Advance > 0 && i < sess.Advance
	}
	return out
}

func (s *Store) heatResults(ctx context.Context, sess Session, runs []Run) ([]Heat, []Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT h.heat_no, h.seed, `+participantCols+` FROM heat_riders h
		JOIN participants ON participants.id = h.participant_id WHERE h.session_id=? ORDER BY h.heat_no, h.seed`, sess.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	heats := map[int]*Heat{}
	var nos []int
	inHeat := map[string]bool{}
	for rows.Next() {
		var no, seed int
		var p Participant
		if err := rows.Scan(&no, &seed, &p.ID, &p.Bib, &p.FirstName, &p.LastName, &p.Category, &p.Transponder); err != nil {
			return nil, nil, err
		}
		h := heats[no]
		if h == nil {
			h = &Heat{No: no}
			heats[no] = h
			nos = append(nos, no)
		}
		h.Riders = append(h.Riders, HeatLine{Participant: p, Seed: seed})
		if p.Transponder != "" {
			inHeat[p.Transponder] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	// each rider's first finish in this session counts
	first := map[string]Run{}
	var unseeded []Run
	for _, r := range runs {
		if !inHeat[r.Transponder] {
			unseeded = append(unseeded, r)
			continue
		}
		if _, ok := first[r.Transponder]; !ok {
			first[r.Transponder] = r
		}
	}
	out := make([]Heat, 0, len(nos))
	for _, no := range nos {
		h := heats[no]
		for i := range h.Riders {
			if r, ok := first[h.Riders[i].Participant.Transponder]; ok {
				rr := r
				h.Riders[i].Run = &rr
			}
		}
		sort.SliceStable(h.Riders, func(i, j int) bool {
			a, b := h.Riders[i].Run, h.Riders[j].Run
			switch {
			case a != nil && b != nil:
				return a.Finish.Before(b.Finish) // finish order
			case a != nil:
				return true
			case b != nil:
				return false
			}
			return h.Riders[i].Seed < h.Riders[j].Seed
		})
		for i := range h.Riders {
			if h.Riders[i].Run != nil {
				h.Riders[i].Place = i + 1
				h.Riders[i].Advances = sess.Kind == KindHeats && sess.Advance > 0 && i < sess.Advance
			}
		}
		out = append(out, *h)
	}
	return out, unseeded, nil
}

// ------------------------------------------------------------------ seeding

// Qualified lists the riders who move on from a session, best first.
func (s *Store) Qualified(ctx context.Context, set Settings, id int64) ([]Participant, error) {
	res, err := s.Results(ctx, set, id)
	if err != nil {
		return nil, err
	}
	var out []Participant
	if res.Session.Heated() {
		// winners of every heat first, then second places, ...
		for place := 1; ; place++ {
			found := false
			for _, h := range res.Heats {
				for _, l := range h.Riders {
					if l.Place == place {
						found = true
						if l.Advances || res.Session.Advance == 0 {
							out = append(out, l.Participant)
						}
					}
				}
			}
			if !found {
				break
			}
		}
		return out, nil
	}
	for _, st := range res.Standings {
		if st.Participant == nil {
			continue // unassigned chips can't be seeded
		}
		if res.Session.Advance == 0 || st.Advances {
			out = append(out, *st.Participant)
		}
	}
	return out, nil
}

// SeedHeats fills a heat session from another session's results using
// serpentine seeding, so every heat gets an even spread of fast riders.
func (s *Store) SeedHeats(ctx context.Context, set Settings, id, fromID int64) (int, error) {
	sess, err := s.Session(ctx, id)
	if err != nil {
		return 0, err
	}
	if !sess.Heated() {
		return 0, errors.New("only heat rounds and finals have heats")
	}
	riders, err := s.Qualified(ctx, set, fromID)
	if err != nil {
		return 0, err
	}
	if len(riders) == 0 {
		return 0, errors.New("that session has no ranked riders yet")
	}
	size := sess.HeatSize
	if size < 2 {
		size = 4
	}
	nHeats := (len(riders) + size - 1) / size
	if sess.Kind == KindFinal {
		nHeats = 1
		if len(riders) > size {
			riders = riders[:size]
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM heat_riders WHERE session_id=?`, id); err != nil {
		return 0, err
	}
	for i, p := range riders {
		row, col := i/nHeats, i%nHeats
		heat := col
		if row%2 == 1 {
			heat = nHeats - 1 - col // snake back
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO heat_riders(session_id, participant_id, heat_no, seed) VALUES(?,?,?,?)`,
			id, p.ID, heat+1, i+1); err != nil {
			return 0, err
		}
	}
	return len(riders), tx.Commit()
}

// SetHeat moves a rider to a heat (heat 0 removes them from the session).
func (s *Store) SetHeat(ctx context.Context, sessionID, participantID int64, heat int) error {
	if heat <= 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM heat_riders WHERE session_id=? AND participant_id=?`, sessionID, participantID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO heat_riders(session_id, participant_id, heat_no, seed)
		VALUES(?,?,?,(SELECT COALESCE(MAX(seed),0)+1 FROM heat_riders WHERE session_id=?))
		ON CONFLICT(session_id, participant_id) DO UPDATE SET heat_no=excluded.heat_no`, sessionID, participantID, heat, sessionID)
	return err
}

// ---------------------------------------------------------------- templates

// AddTemplate appends a typical schedule to a day.
func (s *Store) AddTemplate(ctx context.Context, name string, day int) error {
	var list []Session
	switch name {
	case "downhill":
		list = []Session{
			{Name: "Practice", Kind: KindPractice},
			{Name: "Qualifying", Kind: KindQualifying, MaxRuns: 2, Advance: 16},
			{Name: "Quarterfinals", Kind: KindHeats, HeatSize: 4, Advance: 2},
			{Name: "Semifinals", Kind: KindHeats, HeatSize: 4, Advance: 2},
			{Name: "Final", Kind: KindFinal, HeatSize: 4},
		}
	case "time-trial":
		list = []Session{
			{Name: "Practice", Kind: KindPractice},
			{Name: "Timed runs", Kind: KindQualifying, MaxRuns: 3},
		}
	default:
		return fmt.Errorf("unknown template %q", name)
	}
	for i := range list {
		list[i].Day = day
		if err := s.SaveSession(ctx, &list[i]); err != nil {
			return err
		}
	}
	return nil
}

// RaceDays lists the event's dates, day 1 first.
func (set Settings) RaceDays() []time.Time {
	start, err := time.ParseInLocation("2006-01-02", set.EventDate, time.Local)
	if err != nil {
		start = time.Now()
	}
	n := set.EventDays
	if n < 1 {
		n = 1
	}
	days := make([]time.Time, n)
	for i := range days {
		days[i] = start.AddDate(0, 0, i)
	}
	return days
}
