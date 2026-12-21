package protocol

import (
	"testing"
	"time"
)

func TestParsePushedPassing(t *testing.T) {
	// Verbatim example from the decoder protocol docs (push mode).
	l := ParseLine("#P;1;592;0000-00-00;12:30:12.322;888;4;-52.778000;38cd1c;0;;;;;;;;D-4476\r\n")
	if l.Kind != KindPassing {
		t.Fatalf("kind = %v, want passing", l.Kind)
	}
	p := l.Passing
	if p.PassingNo != 1 || p.Transponder != "592" || p.Time != "12:30:12.322" || p.EventID != "888" {
		t.Fatalf("unexpected passing: %+v", p)
	}
	if p.Hits != 4 || p.RSSI != -52.778 || p.IsActive || p.BoxName != "D-4476" || p.BoxID != "D-4476" || !p.Pushed {
		t.Fatalf("unexpected passing details: %+v", p)
	}
}

func TestParseActivePassing(t *testing.T) {
	// Active transponder example from the docs (one field fewer than the full layout).
	l := ParseLine("1;ZZZZZ52;0000-00-00;00:00:01.434;0;19;9;f2d3ef;1;0;0;10240;2.97;26.60;0;D-4476")
	if l.Kind != KindPassing {
		t.Fatalf("kind = %v, want passing", l.Kind)
	}
	if p := l.Passing; p.Transponder != "ZZZZZ52" || !p.IsActive || p.Pushed {
		t.Fatalf("unexpected passing: %+v", p)
	}
}

func TestParseFullLayout(t *testing.T) {
	in := &Passing{PassingNo: 7750, Transponder: "ZCMBG52", Date: "2026-05-01", Time: "10:50:00.477",
		Hits: 72, RSSI: -60.5, BoxName: "D-5662", FileNumber: 3, Antenna: 2, BoxID: "D-5662"}
	l := ParseLine("#P;" + in.Format())
	if l.Kind != KindPassing {
		t.Fatalf("kind = %v, want passing (%q)", l.Kind, in.Format())
	}
	p := l.Passing
	if p.FileNumber != 3 || p.Antenna != 2 || p.BoxID != "D-5662" || p.Date != "2026-05-01" {
		t.Fatalf("round trip lost fields: %+v", p)
	}
}

func TestParseOther(t *testing.T) {
	cases := []struct {
		in   string
		kind Kind
	}{
		{"PING;PONG", KindReply},
		{"PASSINGS;159;17", KindReply},
		{"SETPUSHPASSINGS;1;0", KindReply},
		{"ONLY 12", KindReply},
		{"#W;KCBKM93", KindPrewarn},
		{"KCBKM93", KindChip},
		{"AAAA-0001", KindChip},
		{"", KindEmpty},
		{"12", KindUnknown},
		{"#P;garbage", KindUnknown},
		{"hello world", KindUnknown},
	}
	for _, c := range cases {
		if got := ParseLine(c.in).Kind; got != c.kind {
			t.Errorf("ParseLine(%q) = %v, want %v", c.in, got, c.kind)
		}
	}
	if l := ParseLine("PASSINGS;159;17"); l.Command != "PASSINGS" || len(l.Args) != 2 || l.Args[0] != "159" {
		t.Errorf("reply not split: %+v", l)
	}
}

func TestTimestamp(t *testing.T) {
	event := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	p := &Passing{Date: "0000-00-01", Time: "08:15:30.250"}
	ts, ok := p.Timestamp(event, time.UTC)
	want := time.Date(2026, 6, 15, 8, 15, 30, 250_000_000, time.UTC)
	if !ok || !ts.Equal(want) {
		t.Fatalf("Timestamp = %v, want %v", ts, want)
	}
	p = &Passing{Date: "2026-06-20", Time: "23:59:59.999"}
	ts, _ = p.Timestamp(event, time.UTC)
	if want := time.Date(2026, 6, 20, 23, 59, 59, 999_000_000, time.UTC); !ts.Equal(want) {
		t.Fatalf("GPS Timestamp = %v, want %v", ts, want)
	}
}

func TestParseStatus(t *testing.T) {
	// Full protocol 2.x layout with an Active Extension and loop attached.
	l := ParseLine("GETSTATUS;2026-06-14;09:12:00.100;1;11110000;1;3;1;49.72,8.25;1;87;31.5;40.25;EU;1;4;2;80;1;0;1;GPS;0;0;80;12.6")
	if l.Kind != KindReply || l.Command != "GETSTATUS" {
		t.Fatalf("not a GETSTATUS reply: %+v", l)
	}
	s := ParseStatus(l.Args)
	if !s.HasPower || len(s.Antennas) != 8 || !s.Antennas[3] || s.Antennas[4] || s.FileNumber != 3 || !s.GPSFix {
		t.Fatalf("head fields wrong: %+v", s)
	}
	if s.LoopChannel != "4" || s.LoopID != "2" || s.LoopPower != "80" || s.LoopConnected == nil || !*s.LoopConnected {
		t.Fatalf("loop fields wrong: %+v", s)
	}
	if s.ErrorFlags != 80 || len(s.Errors) != 2 || s.External12V == nil || *s.External12V != 12.6 {
		t.Fatalf("error flags wrong: %+v", s)
	}
	// Short (pre-2.0, no Active Extension) reply still decodes the head.
	s = ParseStatus(ParseLine("GETSTATUS;0000-00-00;12:43:29.942;1;11111111;1;50;1;49.721,8.254939;1;0").Args)
	if s.FileNumber != 50 || s.Latitude != "49.721" || s.LoopConnected != nil {
		t.Fatalf("short status wrong: %+v", s)
	}
}

func TestStoredLoopPassing(t *testing.T) {
	in := &Passing{PassingNo: 9, Transponder: "KCBKM93", Date: "0000-00-00", Time: "10:01:02.500", Hits: 1,
		IsActive: true, Channel: 3, LoopID: 1, LoopOnly: true, Wakeup: 10240, Battery: 2.97, ActiveFlags: 0x40, BoxName: "A-1"}
	p := ParseLine("#P;" + in.Format()).Passing
	if p == nil || !p.LoopOnly || !p.Stored || p.LoopID != 1 || p.Channel != 3 || p.Wakeup != 10240 || !p.FromLoop() {
		t.Fatalf("stored loop passing lost fields: %+v", p)
	}
}
