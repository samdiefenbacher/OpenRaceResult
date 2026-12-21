package reader

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
)

// Simulator behaves like an Active USB Timing Box at the finish of a
// downhill course with Store Mode loops on it: each rider produces a stored
// passing for every loop (the start and any splits, read out of the tag at
// the finish) followed by a live passing at the box. It answers the same commands as a decoder,
// so the whole app can be exercised without hardware.
type Simulator struct {
	in  *io.PipeReader // device -> app
	out *io.PipeWriter
	cmd *io.PipeWriter // app -> device

	mu       sync.Mutex
	passings []protocol.Passing
	pushFrom int // -1 = push disabled
	closed   chan struct{}
	once     sync.Once
	loops    []int // loop IDs in course order; the first is the start
}

var simChips = []string{"KCBKM93", "ZCMBG52", "HTRWP17", "LMNQA40", "BXVTD88", "PRSKE21", "QWDFG65", "TYNMC09"}

// NewSimulator simulates a course with the given loop IDs (default: one
// start loop with ID 1).
func NewSimulator(loops ...int) *Simulator {
	if len(loops) == 0 {
		loops = []int{1}
	}
	r, w := io.Pipe()
	cr, cw := io.Pipe()
	s := &Simulator{in: r, out: w, cmd: cw, pushFrom: -1, closed: make(chan struct{}), loops: loops}
	go s.commands(cr)
	go s.race()
	return s
}

func (s *Simulator) Read(p []byte) (int, error)  { return s.in.Read(p) }
func (s *Simulator) Write(p []byte) (int, error) { return s.cmd.Write(p) }
func (s *Simulator) Close() error {
	s.once.Do(func() {
		close(s.closed)
		s.out.Close()
		s.cmd.Close()
	})
	return nil
}

func (s *Simulator) send(line string) {
	_, _ = s.out.Write([]byte(line + "\r\n"))
}

func (s *Simulator) commands(r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		cmd := strings.TrimSpace(sc.Text())
		f := strings.Split(cmd, ";")
		switch f[0] {
		case "PING":
			s.send("PING;PONG")
		case "SETPROTOCOL":
			s.send("SETPROTOCOL;2.9")
		case "GETPROTOCOL":
			s.send("GETPROTOCOL;2.9;1.0;2.9")
		case "GETFIRMWAREVERSION":
			s.send("GETFIRMWAREVERSION;sim-1.0")
		case "GETMODE":
			s.send("GETMODE;OPERATION")
		case "GETTIME":
			s.send("GETTIME;0000-00-00;" + time.Now().Format("15:04:05.000"))
		case "GETSTATUS":
			// Full 2.x layout: USB box with an Active loop reporting in.
			s.send("GETSTATUS;0000-00-00;" + time.Now().Format("15:04:05.000") +
				";1;10000000;1;1;0;,;1;" + strconv.Itoa(80+rand.IntN(5)) + ";31.5;;;1;3;1;" +
				strconv.Itoa(70+rand.IntN(10)) + ";1;0;1;internal;0;0;0;")
		case "GETACTIVESTATUS":
			s.send("GETACTIVESTATUS;1;3;1;ok")
		case "PASSINGS":
			s.mu.Lock()
			n := len(s.passings)
			s.mu.Unlock()
			s.send(fmt.Sprintf("PASSINGS;%d;1", n))
		case "SETPUSHPASSINGS":
			from := 0
			if len(f) > 2 {
				from, _ = strconv.Atoi(f[2])
			}
			s.send(cmd)
			s.mu.Lock()
			if len(f) > 1 && f[1] == "0" {
				s.pushFrom = -1
				s.mu.Unlock()
				continue
			}
			s.pushFrom = 0
			backlog := []protocol.Passing{}
			if from > 0 && from <= len(s.passings) {
				backlog = append(backlog, s.passings[from-1:]...)
			}
			s.mu.Unlock()
			for _, p := range backlog {
				s.send("#P;" + p.Format())
			}
		default:
			if cmd != "" {
				s.send(f[0] + ";ERROR")
			}
		}
	}
}

// race emits a rider every few seconds once pushes are on (or after 3s in
// listen mode, when no commands arrive).
func (s *Simulator) race() {
	start := time.Now()
	for i := 0; ; i++ {
		select {
		case <-s.closed:
			return
		case <-time.After(time.Duration(3500+rand.IntN(3000)) * time.Millisecond):
		}
		s.mu.Lock()
		if s.pushFrom < 0 && time.Since(start) > 3*time.Second && len(s.passings) == 0 {
			s.pushFrom = 0 // nobody asked: behave like a box that just streams
		}
		pushing := s.pushFrom >= 0
		s.mu.Unlock()
		if !pushing {
			continue
		}
		chip := simChips[i%len(simChips)]
		finish := time.Now()
		run := time.Duration(38000+rand.IntN(25000)) * time.Millisecond
		battery := 2.9 + rand.Float64()*0.2
		var emit []protocol.Passing
		for k, loop := range s.loops {
			// loops spread evenly along the run, each sector a little uneven
			frac := float64(k) / float64(len(s.loops))
			if k > 0 {
				frac += (rand.Float64() - 0.5) * 0.08
			}
			at := finish.Add(-run + time.Duration(frac*float64(run)))
			emit = append(emit, protocol.Passing{Transponder: chip, Date: "0000-00-00", Time: at.Format("15:04:05.000"),
				Hits: 1, IsActive: true, Channel: 3, LoopID: loop, LoopOnly: true, Wakeup: 10000 + i, Battery: battery,
				ActiveFlags: 0x40, BoxName: "SIM-USB", BoxID: "SIM-USB"})
		}
		finishP := protocol.Passing{Transponder: chip, Date: "0000-00-00", Time: finish.Format("15:04:05.000"),
			Hits: 6 + rand.IntN(10), RSSI: -45 - rand.Float64()*20, IsActive: true, Channel: 3, Wakeup: 10000 + i,
			Battery: battery, BoxName: "SIM-USB", BoxID: "SIM-USB"}
		for _, p := range append(emit, finishP) {
			s.mu.Lock()
			p.PassingNo = len(s.passings) + 1
			s.passings = append(s.passings, p)
			s.mu.Unlock()
			s.send("#P;" + p.Format())
		}
	}
}
