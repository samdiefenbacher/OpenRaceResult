package server

import (
	"net/http"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/hub"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

type raceDay struct {
	Day  int    `json:"day"`
	Date string `json:"date"`
}

// sessions returns the race-day schedule grouped by day.
func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	set, _ := s.a.Store.Settings(r.Context())
	list, err := s.a.Store.Sessions(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	var days []raceDay
	for i, d := range set.RaceDays() {
		days = append(days, raceDay{Day: i + 1, Date: d.Format("2006-01-02")})
	}
	today := time.Now().Format("2006-01-02")
	todayNo := 0
	for _, d := range days {
		if d.Date == today {
			todayNo = d.Day
		}
	}
	writeJSON(w, 200, map[string]any{"sessions": list, "days": days, "today": todayNo})
}

func (s *Server) changed() { s.a.Hub.Publish(hub.TypeSchedule, nil) }

func (s *Server) saveSession(w http.ResponseWriter, r *http.Request) {
	var x store.Session
	if err := readJSON(r, &x); err != nil {
		writeErr(w, err)
		return
	}
	x.ID = pathID(r)
	if err := s.a.Store.SaveSession(r.Context(), &x); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, x)
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request) {
	if err := s.a.Store.DeleteSession(r.Context(), pathID(r)); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) sessionTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string `json:"template"`
		Day      int    `json:"day"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if req.Day < 1 {
		req.Day = 1
	}
	if err := s.a.Store.AddTemplate(r.Context(), req.Template, req.Day); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) sessionStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.a.Store.SetSessionStatus(r.Context(), pathID(r), req.Status); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) moveSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir int `json:"dir"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.a.Store.MoveSession(r.Context(), pathID(r), req.Dir); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) sessionResults(w http.ResponseWriter, r *http.Request) {
	set, _ := s.a.Store.Settings(r.Context())
	res, err := s.a.Store.Results(r.Context(), set, pathID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) seedSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From int64 `json:"from"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	set, _ := s.a.Store.Settings(r.Context())
	n, err := s.a.Store.SeedHeats(r.Context(), set, pathID(r), req.From)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]int{"seeded": n})
}

func (s *Server) setHeat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParticipantID int64 `json:"participant_id"`
		Heat          int   `json:"heat"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.a.Store.SetHeat(r.Context(), pathID(r), req.ParticipantID, req.Heat); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// fileRun moves a run (by its finish passing id) to another session.
func (s *Server) fileRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID int64 `json:"session_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.a.Store.FileRun(r.Context(), pathID(r), req.SessionID); err != nil {
		writeErr(w, err)
		return
	}
	s.changed()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
