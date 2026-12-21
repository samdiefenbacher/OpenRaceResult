package store

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
)

func open(t *testing.T) (*Store, context.Context) {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, context.Background()
}

var base = time.Date(2026, 7, 4, 10, 0, 0, 0, time.UTC)

type reader struct {
	st  *Store
	set Settings
	n   int
}

// loop stores a read from a loop; box stores a live read at the box.
func (r *reader) loop(t *testing.T, chip string, loopID int, at time.Duration) {
	r.add(t, chip, loopID, at)
}
func (r *reader) box(t *testing.T, chip string, at time.Duration) { r.add(t, chip, 0, at) }

func (r *reader) add(t *testing.T, chip string, loopID int, at time.Duration) {
	t.Helper()
	r.n++
	p := &protocol.Passing{PassingNo: r.n, Transponder: chip, Time: base.Add(at).Format("15:04:05.000"),
		LoopOnly: loopID > 0, LoopID: loopID, BoxID: "B"}
	if _, _, err := r.st.InsertPassing(context.Background(), "test", p, base.Add(at), r.set.PointFor(p), "", ""); err != nil {
		t.Fatal(err)
	}
}

func threeLoopCourse(t *testing.T, st *Store, ctx context.Context) Settings {
	t.Helper()
	set := DefaultSettings()
	set.Course = []CoursePoint{
		{Name: "Start", Source: SourceLoop, LoopID: 1},
		{Name: "Split 1", Source: SourceLoop, LoopID: 2, DistanceM: 400},
		{Name: "Split 2", Source: SourceLoop, LoopID: 3, DistanceM: 900},
		{Name: "Finish", Source: SourceBox, DistanceM: 1400},
	}
	if err := st.SaveSettings(ctx, set); err != nil {
		t.Fatal(err)
	}
	set, _ = st.Settings(ctx)
	return set
}

func TestCourseSplits(t *testing.T) {
	st, ctx := open(t)
	set := threeLoopCourse(t, st, ctx)
	if set.StartPoint != "Start" || set.FinishPoint != "Finish" || set.Course[1].Role != RoleSplit {
		t.Fatalf("course not normalised: %+v", set)
	}
	r := &reader{st: st, set: set}
	// Store Mode: every loop time is read out at the box with the finish,
	// in no particular order.
	r.loop(t, "A", 2, 20*time.Second)
	r.loop(t, "A", 1, 0)
	r.loop(t, "A", 3, 45*time.Second)
	r.box(t, "A", 70*time.Second)
	runs, err := st.Runs(ctx, set)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %+v err %v", runs, err)
	}
	run := runs[0]
	if run.ElapsedMS != 70000 || len(run.Splits) != 2 {
		t.Fatalf("run %+v", run)
	}
	if s := run.Splits[0]; s.Point != "Split 1" || s.ElapsedMS != 20000 || s.SectorMS != 20000 {
		t.Fatalf("split 1 %+v", s)
	}
	if s := run.Splits[1]; s.Point != "Split 2" || s.ElapsedMS != 45000 || s.SectorMS != 25000 {
		t.Fatalf("split 2 %+v", s)
	}
}

func TestCourseValidation(t *testing.T) {
	st, ctx := open(t)
	set := DefaultSettings()
	for _, bad := range [][]CoursePoint{
		{{Name: "Start", Source: SourceLoop, LoopID: 1}},
		{{Name: "Start", Source: SourceLoop, LoopID: 1}, {Name: "Mid", Source: SourceLoop, LoopID: 1}, {Name: "Finish", Source: SourceBox}},
		{{Name: "Start", Source: SourceLoop, LoopID: 1}, {Name: "start", Source: SourceBox}},
		{{Name: "Start", Source: SourceLoop}, {Name: "Finish", Source: SourceBox}},
	} {
		set.Course = bad
		if err := st.SaveSettings(ctx, set); err == nil {
			t.Errorf("course %+v accepted", bad)
		}
	}
}

func TestQualifyingCountsFirstRunsOnly(t *testing.T) {
	st, ctx := open(t)
	set, _ := st.Settings(ctx)
	q := &Session{Name: "Qualifying", Kind: KindQualifying, MaxRuns: 2, Advance: 2}
	if err := st.SaveSession(ctx, q); err != nil {
		t.Fatal(err)
	}
	r := &reader{st: st, set: set}
	// A: 50s, 48s, then a 40s third run that doesn't count. B: 49s. C: 60s.
	times := []struct {
		chip     string
		start, d time.Duration
	}{{"A", 0, 50}, {"B", 10, 49}, {"A", 100, 48}, {"C", 120, 60}, {"A", 200, 40}}
	for _, x := range times {
		r.loop(t, x.chip, 1, x.start*time.Second)
		r.box(t, x.chip, (x.start+x.d)*time.Second)
	}
	runs, _ := st.Runs(ctx, set)
	for _, run := range runs {
		if err := st.FileRun(ctx, run.FinishID, q.ID); err != nil {
			t.Fatal(err)
		}
	}
	res, err := st.Results(ctx, set, q.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, s := range res.Standings {
		got += fmt.Sprintf("%d:%s:%d:%v:%d ", s.Rank, s.Transponder, s.Best.ElapsedMS/1000, s.Advances, s.Extra)
	}
	if want := "1:A:48:true:1 2:B:49:true:0 3:C:60:false:0 "; got != want {
		t.Fatalf("standings\n got %s\nwant %s", got, want)
	}
}

func TestSeedHeatsSerpentineAndFinishOrder(t *testing.T) {
	st, ctx := open(t)
	set, _ := st.Settings(ctx)
	r := &reader{st: st, set: set}
	q := &Session{Name: "Qualifying", Kind: KindQualifying}
	_ = st.SaveSession(ctx, q)
	// eight riders, rider i qualifies in 40+i seconds
	for i := 1; i <= 8; i++ {
		chip := fmt.Sprintf("C%d", i)
		if err := st.SaveParticipant(ctx, &Participant{Bib: fmt.Sprint(i), FirstName: "R", LastName: fmt.Sprint(i), Transponder: chip}); err != nil {
			t.Fatal(err)
		}
		start := time.Duration(i*100) * time.Second
		r.loop(t, chip, 1, start)
		r.box(t, chip, start+time.Duration(40+i)*time.Second)
	}
	runs, _ := st.Runs(ctx, set)
	for _, run := range runs {
		_ = st.FileRun(ctx, run.FinishID, q.ID)
	}
	semi := &Session{Name: "Semifinals", Kind: KindHeats, HeatSize: 4, Advance: 2}
	_ = st.SaveSession(ctx, semi)
	if n, err := st.SeedHeats(ctx, set, semi.ID, q.ID); err != nil || n != 8 {
		t.Fatalf("seeded %d, err %v", n, err)
	}
	res, _ := st.Results(ctx, set, semi.ID)
	seeds := func(h Heat) (s []int) {
		for _, l := range h.Riders {
			s = append(s, l.Seed)
		}
		return
	}
	// serpentine over 2 heats: heat 1 = seeds 1,4,5,8; heat 2 = 2,3,6,7
	if len(res.Heats) != 2 || fmt.Sprint(seeds(res.Heats[0])) != "[1 4 5 8]" || fmt.Sprint(seeds(res.Heats[1])) != "[2 3 6 7]" {
		t.Fatalf("heats %+v", res.Heats)
	}
	// heat 1 race: seed 8 (C8) finishes first, then C1; C4 and C5 don't finish
	_ = st.SetSessionStatus(ctx, semi.ID, StatusRunning)
	for _, x := range []struct {
		chip string
		fin  time.Duration
	}{{"C8", 3050}, {"C1", 3051}} {
		r.loop(t, x.chip, 1, 3000*time.Second)
		r.box(t, x.chip, x.fin*time.Second)
	}
	runs, _ = st.Runs(ctx, set)
	for _, run := range runs[:2] {
		_ = st.FileRun(ctx, run.FinishID, semi.ID)
	}
	res, _ = st.Results(ctx, set, semi.ID)
	h := res.Heats[0]
	if h.Riders[0].Participant.Transponder != "C8" || h.Riders[0].Place != 1 || !h.Riders[0].Advances ||
		h.Riders[1].Participant.Transponder != "C1" || !h.Riders[1].Advances || h.Riders[2].Place != 0 {
		t.Fatalf("heat 1 order %+v", h.Riders)
	}
	if s, _ := st.Session(ctx, q.ID); s.Status != StatusUpcoming {
		t.Fatalf("starting a session changed another's status: %s", s.Status)
	}
}

func TestTimestampAtAnchorsToReceiveDay(t *testing.T) {
	loc := time.UTC
	recv := time.Date(2026, 7, 6, 0, 0, 30, 0, loc) // day 3, just after midnight
	p := &protocol.Passing{Date: "0000-00-00", Time: "23:59:58.500"}
	ts, _ := p.TimestampAt(recv, loc)
	if want := time.Date(2026, 7, 5, 23, 59, 58, 500_000_000, loc); !ts.Equal(want) {
		t.Fatalf("late read = %v, want %v", ts, want)
	}
	p = &protocol.Passing{Date: "0000-00-02", Time: "09:15:00.000"} // box running since day 1
	ts, _ = p.TimestampAt(time.Date(2026, 7, 6, 9, 15, 1, 0, loc), loc)
	if want := time.Date(2026, 7, 6, 9, 15, 0, 0, loc); !ts.Equal(want) {
		t.Fatalf("day-offset read = %v, want %v", ts, want)
	}
}
