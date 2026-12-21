package relay

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/hub"
	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

func setup(t *testing.T) (*store.Store, context.Context) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return st, ctx
}

// race stores a stored-loop start and a live finish 47.312s later for one rider.
func race(t *testing.T, ctx context.Context, st *store.Store) {
	t.Helper()
	set, _ := st.Settings(ctx)
	if err := st.SaveParticipant(ctx, &store.Participant{Bib: "12", FirstName: "Ada", LastName: "Lovelace", Transponder: "KCBKM93"}); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC)
	for i, p := range []*protocol.Passing{
		{PassingNo: 1, Transponder: "KCBKM93", Time: "10:00:00.000", LoopOnly: true, LoopID: 1, BoxID: "B"},
		{PassingNo: 2, Transponder: "KCBKM93", Time: "10:00:47.312", BoxID: "B"},
	} {
		ts := base
		if i == 1 {
			ts = base.Add(47312 * time.Millisecond)
		}
		id, ok, err := st.InsertPassing(ctx, "test", p, ts, set.PointFor(p), "", "")
		if err != nil || !ok {
			t.Fatalf("insert: %v %v", ok, err)
		}
		if err := st.Enqueue(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestWebhookDeliversSignedBatchWithRun(t *testing.T) {
	st, ctx := setup(t)
	var (
		mu   sync.Mutex
		got  []Payload
		sigs []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		want := "sha256=" + Sign("s3cret", []byte(r.Header.Get("X-ORR-Timestamp")+"."+string(body)))
		var p Payload
		_ = json.Unmarshal(body, &p)
		mu.Lock()
		got = append(got, p)
		sigs = append(sigs, boolStr(r.Header.Get("X-ORR-Signature") == want))
		mu.Unlock()
	}))
	defer srv.Close()

	d := &store.Destination{Name: "hook", Kind: "webhook", URL: srv.URL, Secret: "s3cret", Enabled: true}
	if err := st.SaveDestination(ctx, d); err != nil {
		t.Fatal(err)
	}
	race(t, ctx, st)
	m := NewManager(st, hub.New(), slog.New(slog.DiscardHandler))
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { s, _ := st.Stats(ctx, d.ID); return s.Delivered == 2 })

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || len(got[0].Passings) != 2 || sigs[0] != "true" {
		t.Fatalf("want one signed batch of 2, got %d batches, sigs %v", len(got), sigs)
	}
	start, finish := got[0].Passings[0], got[0].Passings[1]
	if start.TimingPoint != "Start" || finish.TimingPoint != "Finish" || finish.Bib != "12" {
		t.Fatalf("timing points/bib wrong: %+v / %+v", start, finish)
	}
	if finish.Run == nil || finish.Run.ElapsedMS != 47312 || finish.Run.RunNo != 1 {
		t.Fatalf("run not attached: %+v", finish.Run)
	}
}

func TestRetryThenPermanentFailure(t *testing.T) {
	st, ctx := setup(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable) // transient: retried
			return
		}
		w.WriteHeader(http.StatusBadRequest) // rejected: parked as failed
		_, _ = w.Write([]byte("bad bib"))
	}))
	defer srv.Close()

	d := &store.Destination{Name: "flaky", Kind: "webhook", URL: srv.URL, Enabled: true}
	_ = st.SaveDestination(ctx, d)
	race(t, ctx, st)
	m := NewManager(st, hub.New(), slog.New(slog.DiscardHandler))
	_ = m.Start(ctx)
	waitFor(t, func() bool { s, _ := st.Stats(ctx, d.ID); return s.Failed == 2 })
	s, _ := st.Stats(ctx, d.ID)
	if calls.Load() != 2 || !strings.Contains(s.LastError, "bad bib") {
		t.Fatalf("calls=%d stats=%+v", calls.Load(), s)
	}
	if n, _ := st.RetryFailed(ctx, d.ID); n != 2 {
		t.Fatalf("RetryFailed requeued %d, want 2", n)
	}
}

func TestTemplateExpandsRunPlaceholders(t *testing.T) {
	st, ctx := setup(t)
	var mu sync.Mutex
	var urls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		urls = append(urls, r.URL.RawQuery)
		mu.Unlock()
	}))
	defer srv.Close()

	d := &store.Destination{Name: "tmpl", Kind: "template", Method: "GET", Enabled: true,
		URL: srv.URL + "/save?bib={bib}&point={timing_point}&elapsed={elapsed}"}
	_ = st.SaveDestination(ctx, d)
	race(t, ctx, st)
	m := NewManager(st, hub.New(), slog.New(slog.DiscardHandler))
	_ = m.Start(ctx)
	waitFor(t, func() bool { s, _ := st.Stats(ctx, d.ID); return s.Delivered == 2 })
	mu.Lock()
	defer mu.Unlock()
	if len(urls) != 2 || urls[1] != "bib=12&point=Finish&elapsed=0%3A47.312" {
		t.Fatalf("template urls = %v", urls)
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestRunsIgnoreImpossiblePairings(t *testing.T) {
	st, ctx := setup(t)
	set, _ := st.Settings(ctx)
	base := time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC)
	add := func(no int, loop bool, at time.Duration) {
		p := &protocol.Passing{PassingNo: no, Transponder: "ZCMBG52", Time: base.Add(at).Format("15:04:05.000"), LoopOnly: loop, LoopID: 1, BoxID: "B"}
		if _, _, err := st.InsertPassing(ctx, "test", p, base.Add(at), set.PointFor(p), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	add(1, true, 0)                    // start
	add(2, false, 20*time.Millisecond) // stray read right after the start: not a run
	add(3, false, 41*time.Second)      // real finish
	runs, err := st.Runs(ctx, set)
	if err != nil || len(runs) != 1 || runs[0].ElapsedMS != 41000 {
		t.Fatalf("runs = %+v, err %v", runs, err)
	}
}

func TestRunsPairByArrivalWhenRidersOverlap(t *testing.T) {
	st, ctx := setup(t)
	set, _ := st.Settings(ctx)
	base := time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC)
	n := 0
	add := func(chip string, loop bool, at time.Duration) {
		n++
		p := &protocol.Passing{PassingNo: n, Transponder: chip, Time: base.Add(at).Format("15:04:05.000"), LoopOnly: loop, LoopID: 1, BoxID: "B"}
		if _, _, err := st.InsertPassing(ctx, "test", p, base.Add(at), set.PointFor(p), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	// Run 1 of chip A ends at 0:45. Its second run started at 0:40 (top of the
	// hill) but that stored start only reaches the box with run 2's finish.
	add("A", true, 0)
	add("A", false, 45*time.Second)
	add("A", false, 90*time.Second) // run 2 finish arrives first...
	add("A", true, 40*time.Second)  // ...then its stored start
	runs, err := st.Runs(ctx, set)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %+v, err %v", runs, err)
	}
	if runs[0].ElapsedMS != 50000 || runs[1].ElapsedMS != 45000 || runs[0].RunNo != 2 {
		t.Fatalf("wrong pairing: %+v", runs)
	}
}

func TestFlaggedReadsAreKeptButNotRaced(t *testing.T) {
	st, ctx := setup(t)
	set, _ := st.Settings(ctx)
	_ = st.SaveDestination(ctx, &store.Destination{Name: "x", Kind: "webhook", URL: "http://127.0.0.1:1", Enabled: true})
	race(t, ctx, st) // stored start + live finish for bib 12
	base := time.Date(2026, 6, 14, 10, 0, 48, 0, time.UTC)
	for i, flag := range []string{store.FlagRepeat, store.FlagAssign} {
		p := &protocol.Passing{PassingNo: 10 + i, Transponder: "KCBKM93", Time: base.Format("15:04:05.000"), BoxID: "B"}
		if _, _, err := st.InsertPassing(ctx, "test", p, base.Add(time.Duration(i)*time.Second), set.PointFor(p), flag, ""); err != nil {
			t.Fatal(err)
		}
	}
	all, total, err := st.Reads(ctx, store.ReadFilter{})
	if err != nil || total != 4 || len(all) != 4 || all[0].Flag != store.FlagAssign {
		t.Fatalf("all reads: total=%d len=%d first=%+v err=%v", total, len(all), all, err)
	}
	if _, n, _ := st.Reads(ctx, store.ReadFilter{Kind: "race"}); n != 2 {
		t.Fatalf("race reads = %d, want 2", n)
	}
	if _, n, _ := st.Reads(ctx, store.ReadFilter{Search: "Lovelace", Kind: store.FlagRepeat}); n != 1 {
		t.Fatalf("search by rider name + repeat = %d, want 1", n)
	}
	page, _, _ := st.Reads(ctx, store.ReadFilter{Limit: 3})
	older, _, _ := st.Reads(ctx, store.ReadFilter{BeforeID: page[len(page)-1].ID})
	if len(page) != 3 || len(older) != 1 {
		t.Fatalf("paging: %d then %d", len(page), len(older))
	}
	runs, _ := st.Runs(ctx, set)
	if len(runs) != 1 || runs[0].ElapsedMS != 47312 {
		t.Fatalf("flagged reads changed runs: %+v", runs)
	}
	if n, _ := st.Backfill(ctx, 1); n != 2 {
		t.Fatalf("backfill queued %d, want only the 2 race passings", n)
	}
}
