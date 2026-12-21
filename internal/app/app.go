// Package app wires the device reader, store, relay and live feed together.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/hub"
	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
	"github.com/samdiefenbacher/OpenRaceResult/internal/reader"
	"github.com/samdiefenbacher/OpenRaceResult/internal/relay"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

type App struct {
	Store  *store.Store
	Hub    *hub.Hub
	Relay  *relay.Manager
	Reader *reader.Reader
	Log    *slog.Logger
	ctx    context.Context

	mu       sync.Mutex
	assignTo int64 // participant waiting for the next chip read (0 = off)
	rawLog   *os.File
	recent   []RawLine // last rawKeep lines, for the console on page load
}

const rawKeep = 300

type RawLine struct {
	Dir  string    `json:"dir"`
	Line string    `json:"line"`
	At   time.Time `json:"at"`
}

// New opens the database and raw log in dataDir.
func New(ctx context.Context, dataDir string, log *slog.Logger) (*App, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	st, err := store.Open(filepath.Join(dataDir, "openraceresult.db"))
	if err != nil {
		return nil, err
	}
	raw, err := os.OpenFile(filepath.Join(dataDir, "raw.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Warn("raw log unavailable", "err", err) // keep running without it
	}
	h := hub.New()
	a := &App{Store: st, Hub: h, Log: log, ctx: ctx, rawLog: raw}
	a.Relay = relay.NewManager(st, h, log)
	a.Reader = reader.New(st, a, log)
	if err := a.Relay.Start(ctx); err != nil {
		return nil, err
	}
	if set, err := st.Settings(ctx); err == nil && set.AutoStart {
		a.Reader.Start(ctx, set)
	}
	return a, nil
}

func (a *App) Close() {
	a.Reader.Stop()
	if a.rawLog != nil {
		a.rawLog.Close()
	}
	a.Store.Close()
}

// StartReader (re)connects using the saved settings.
func (a *App) StartReader() error {
	set, err := a.Store.Settings(a.ctx)
	if err != nil {
		return err
	}
	a.Reader.Start(a.ctx, set)
	return nil
}

// ArmAssign makes the next chip read assign itself to participant id (0 disarms).
func (a *App) ArmAssign(id int64) {
	a.mu.Lock()
	a.assignTo = id
	a.mu.Unlock()
	a.Hub.Publish(hub.TypeAssign, map[string]any{"armed": id})
}

func (a *App) AssignArmed() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.assignTo
}

// OnRaw implements reader.Handler.
func (a *App) OnRaw(dir, line string) {
	a.Hub.Publish(hub.TypeRaw, map[string]string{"dir": dir, "line": line})
	a.mu.Lock()
	a.recent = append(a.recent, RawLine{Dir: dir, Line: line, At: time.Now().UTC()})
	if len(a.recent) > rawKeep {
		a.recent = a.recent[len(a.recent)-rawKeep:]
	}
	a.mu.Unlock()
	if a.rawLog != nil {
		fmt.Fprintf(a.rawLog, "%s %s %s\n", time.Now().Format(time.RFC3339Nano), dir, line)
	}
}

// RecentRaw returns a copy of the most recent device lines.
func (a *App) RecentRaw() []RawLine {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]RawLine{}, a.recent...)
}

// OnStatus implements reader.Handler.
func (a *App) OnStatus(s reader.Status) { a.Hub.Publish(hub.TypeStatus, s) }

// OnPassing implements reader.Handler: assign, store, queue, publish.
func (a *App) OnPassing(source string, p *protocol.Passing, raw string) {
	ctx := a.ctx
	if id := a.AssignArmed(); id != 0 && !p.FromLoop() {
		a.ArmAssign(0)
		part, err := a.Store.AssignTransponder(ctx, id, p.Transponder)
		if err != nil {
			a.Log.Warn("assign failed", "err", err)
			a.Hub.Publish(hub.TypeAssign, map[string]any{"error": err.Error()})
			return
		}
		a.Hub.Publish(hub.TypeAssign, map[string]any{"participant": part, "transponder": p.Transponder})
		// Keep the read for the record, but it is not a race passing.
		if err := a.save(source, p, raw, store.FlagAssign); err != nil {
			a.Log.Error("store assignment read", "err", err)
		}
		return
	}
	if err := a.Record(source, p, raw); err != nil {
		a.Log.Error("store passing", "err", err)
	}
}

// Record stores a race passing and queues it for every destination.
func (a *App) Record(source string, p *protocol.Passing, raw string) error {
	return a.save(source, p, raw, "")
}

// save keeps every chip read. Race passings (flag "") are queued for
// relaying; reads inside the repeat window are kept with the "repeat" flag.
func (a *App) save(source string, p *protocol.Passing, raw, flag string) error {
	ctx := a.ctx
	set, _ := a.Store.Settings(ctx)
	loc := time.Local
	if set.Timezone != "" {
		if l, err := time.LoadLocation(set.Timezone); err == nil {
			loc = l
		}
	}
	ts, ok := p.TimestampAt(time.Now(), loc)
	if !ok {
		ts = time.Now()
	}
	point := set.PointFor(p)

	if flag == "" && set.DedupeSeconds > 0 {
		if seen, _ := a.Store.SeenNear(ctx, p.Transponder, point, ts, time.Duration(set.DedupeSeconds)*time.Second); seen {
			flag = store.FlagRepeat
		}
	}
	id, inserted, err := a.Store.InsertPassing(ctx, source, p, ts, point, flag, raw)
	if err != nil || !inserted {
		return err
	}
	if flag == "" {
		if err := a.Store.Enqueue(ctx, id); err != nil {
			return err
		}
		a.Relay.Notify()
	}
	if sp, err := a.Store.GetPassing(ctx, id); err == nil {
		out := map[string]any{"passing": sp}
		if flag == "" && point != "" {
			if run, _ := a.Store.RunFor(ctx, set, id); run != nil {
				// file the finished run under the session that is running
				if run.SessionID == 0 {
					if sess, _ := a.Store.RunningSession(ctx); sess != nil {
						if err := a.Store.FileRun(ctx, run.FinishID, sess.ID); err == nil {
							run.SessionID = sess.ID
							a.Hub.Publish(hub.TypeSchedule, nil)
						}
					}
				}
				out["run"] = run
			}
		}
		a.Hub.Publish(hub.TypePassing, out)
	}
	return nil
}
