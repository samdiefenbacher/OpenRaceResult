// Package reader connects to a timing device, reads its ASCII lines and hands
// parsed passings to a callback. It reconnects on its own and, in decoder
// mode, resumes pushes from the last stored passing so nothing is missed.
package reader

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"

	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
	"github.com/samdiefenbacher/OpenRaceResult/internal/store"
)

const (
	pingEvery   = 5 * time.Second  // GETSTATUS doubles as the keepalive
	idleTimeout = 35 * time.Second // no bytes at all for this long = dead link (decoder mode)
	retryDelay  = 3 * time.Second
)

// Status is what the UI shows about the device link.
type Status struct {
	State     string    `json:"state"` // stopped | connecting | connected | error
	Source    string    `json:"source"`
	Detail    string    `json:"detail"`
	Error     string    `json:"error,omitempty"`
	Since     time.Time `json:"since"`
	LastLine  time.Time `json:"last_line,omitempty"`
	Lines     int64     `json:"lines"`
	Passings  int64     `json:"passings"`
	Protocol  string    `json:"protocol,omitempty"`
	DeviceNow string    `json:"device_time,omitempty"`
	Firmware  string    `json:"firmware,omitempty"`
	Mode      string    `json:"mode,omitempty"` // OPERATION | TEST
	// Device is the latest decoded GETSTATUS (antennas, loop, power, GPS, errors).
	Device *protocol.DeviceStatus `json:"device,omitempty"`
	// ActiveStatus is the raw GETACTIVESTATUS reply (Active Extension / loop box).
	ActiveStatus []string  `json:"active_status,omitempty"`
	StatusAt     time.Time `json:"status_at,omitempty"`
}

// Handler receives parsed lines. raw is the original text.
type Handler interface {
	OnPassing(source string, p *protocol.Passing, raw string)
	OnRaw(dir, line string) // dir: "rx" or "tx"
	OnStatus(Status)
}

// Ports lists serial ports available on this machine.
func Ports() ([]string, error) {
	ports, err := serial.GetPortsList()
	if ports == nil {
		ports = []string{}
	}
	return ports, err
}

// Reader runs one device connection at a time.
type Reader struct {
	h        Handler
	st       *store.Store
	log      *slog.Logger
	mu       sync.Mutex
	cancel   context.CancelFunc
	done     chan struct{}
	status   Status
	writeMu  sync.Mutex
	conn     io.ReadWriteCloser
	lastPass map[string]int // box|file -> last passing number seen, for resume
}

func New(st *store.Store, h Handler, log *slog.Logger) *Reader {
	return &Reader{st: st, h: h, log: log, status: Status{State: "stopped", Since: time.Now()}}
}

func (r *Reader) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

func (r *Reader) setStatus(f func(*Status)) {
	r.mu.Lock()
	f(&r.status)
	s := r.status
	r.mu.Unlock()
	r.h.OnStatus(s)
}

// Running reports whether a connection loop is active.
func (r *Reader) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cancel != nil
}

// Start connects using set, replacing any existing connection.
func (r *Reader) Start(parent context.Context, set store.Settings) {
	r.Stop()
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	r.mu.Lock()
	r.cancel, r.done = cancel, done
	r.lastPass = map[string]int{}
	r.mu.Unlock()
	go func() {
		defer close(done)
		r.loop(ctx, set)
	}()
}

// Stop closes the connection and waits for the loop to exit.
func (r *Reader) Stop() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.cancel, r.done = nil, nil
	r.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	r.closeConn()
	<-done
	r.setStatus(func(s *Status) {
		*s = Status{State: "stopped", Since: time.Now(), Lines: s.Lines, Passings: s.Passings}
	})
}

func (r *Reader) closeConn() {
	r.writeMu.Lock()
	if r.conn != nil {
		r.conn.Close()
	}
	r.writeMu.Unlock()
}

// Send writes a raw command to the device (used by the UI console).
func (r *Reader) Send(cmd string) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if r.conn == nil {
		return errors.New("not connected")
	}
	r.h.OnRaw("tx", cmd)
	_, err := r.conn.Write(protocol.Encode(cmd))
	return err
}

func describe(set store.Settings) string {
	switch set.SourceType {
	case "tcp":
		return "tcp " + set.TCPAddress
	case "simulator":
		return "simulator"
	default:
		return fmt.Sprintf("serial %s @ %d", set.SerialPort, set.BaudRate)
	}
}

func open(ctx context.Context, set store.Settings) (io.ReadWriteCloser, error) {
	switch set.SourceType {
	case "tcp":
		addr := set.TCPAddress
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(addr, "3601")
		}
		var d net.Dialer
		dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return d.DialContext(dctx, "tcp", addr)
	case "simulator":
		var loops []int // loop IDs on the course, in course order
		for _, p := range set.CourseOrDefault() {
			if p.Source == store.SourceLoop {
				loops = append(loops, p.LoopID)
			}
		}
		return NewSimulator(loops...), nil
	default:
		if set.SerialPort == "" {
			return nil, errors.New("no serial port selected")
		}
		baud := set.BaudRate
		if baud <= 0 {
			baud = 115200
		}
		return serial.Open(set.SerialPort, &serial.Mode{BaudRate: baud, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit})
	}
}

func (r *Reader) loop(ctx context.Context, set store.Settings) {
	src := describe(set)
	for ctx.Err() == nil {
		r.setStatus(func(s *Status) {
			s.State, s.Source, s.Detail, s.Error, s.Since = "connecting", src, "opening "+src, "", time.Now()
		})
		conn, err := open(ctx, set)
		if err != nil {
			r.log.Warn("device open failed", "source", src, "err", err)
			r.setStatus(func(s *Status) { s.State, s.Error, s.Detail = "error", err.Error(), "retrying in 3s" })
			if !sleep(ctx, retryDelay) {
				return
			}
			continue
		}
		r.writeMu.Lock()
		r.conn = conn
		r.writeMu.Unlock()

		err = r.session(ctx, set, src, conn)
		conn.Close()
		r.writeMu.Lock()
		r.conn = nil
		r.writeMu.Unlock()
		if ctx.Err() != nil {
			return
		}
		msg := "connection closed"
		if err != nil {
			msg = err.Error()
		}
		r.log.Warn("device disconnected", "source", src, "err", msg)
		r.setStatus(func(s *Status) { s.State, s.Error, s.Detail = "error", msg, "reconnecting in 3s" })
		if !sleep(ctx, retryDelay) {
			return
		}
	}
}

func (r *Reader) session(ctx context.Context, set store.Settings, src string, conn io.ReadWriteCloser) error {
	lines := make(chan string, 64)
	readErr := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(conn)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		sc.Split(scanLines)
		for sc.Scan() {
			lines <- sc.Text()
		}
		err := sc.Err()
		if err == nil {
			err = io.EOF
		}
		readErr <- err
	}()

	decoder := set.Mode != "listen"
	state := "connected"
	detail := "listening for lines"
	if decoder {
		detail = "handshaking"
	}
	r.setStatus(func(s *Status) { s.State, s.Detail, s.Error, s.Since = state, detail, "", time.Now() })

	if decoder {
		// Ask for the newest record layout we understand, then how many
		// passings the current file holds so we can resume after a reconnect.
		_ = r.Send(protocol.SetProtocol())
		_ = r.Send(protocol.CmdFirmware)
		_ = r.Send(protocol.CmdGetMode)
		_ = r.Send(protocol.CmdGetStatus)
		_ = r.Send(protocol.CmdActiveStatus)
		_ = r.Send(protocol.CmdPassings)
	}

	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	lastRx := time.Now()
	pushed := false
	polls := 0
	pushTimer := time.NewTimer(3 * time.Second) // fall back to plain push if PASSINGS never answers
	defer pushTimer.Stop()
	if !decoder {
		pushTimer.Stop()
	}

	enablePush := func(from int) {
		if pushed {
			return
		}
		pushed = true
		_ = r.Send(protocol.SetPush(from))
		r.setStatus(func(s *Status) { s.Detail = "receiving pushed passings" })
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErr:
			return err
		case <-pushTimer.C:
			enablePush(1) // push everything; duplicates are dropped by the store
		case <-ping.C:
			if !decoder {
				continue
			}
			if time.Since(lastRx) > idleTimeout {
				return fmt.Errorf("no response from device for %s", idleTimeout)
			}
			_ = r.Send(protocol.CmdGetStatus)
			polls++
			if polls%6 == 0 { // every 30s
				_ = r.Send(protocol.CmdActiveStatus)
			}
		case raw := <-lines:
			lastRx = time.Now()
			r.h.OnRaw("rx", raw)
			l := protocol.ParseLine(raw)
			r.setStatus(func(s *Status) { s.Lines++; s.LastLine = lastRx })
			switch l.Kind {
			case protocol.KindPassing, protocol.KindChip:
				if l.Passing.PassingNo > 0 {
					r.lastPass[fmt.Sprintf("%s|%d", l.Passing.BoxID, l.Passing.FileNumber)] = l.Passing.PassingNo
				}
				r.setStatus(func(s *Status) { s.Passings++ })
				r.h.OnPassing(src, l.Passing, l.Raw)
			case protocol.KindReply:
				r.onReply(ctx, l, enablePush)
			}
		}
	}
}

func (r *Reader) onReply(ctx context.Context, l protocol.Line, enablePush func(int)) {
	switch l.Command {
	case "SETPROTOCOL", "GETPROTOCOL":
		if len(l.Args) > 0 && l.Args[0] != "ERROR" {
			r.setStatus(func(s *Status) { s.Protocol = l.Args[0] })
		}
	case "PASSINGS":
		// PASSINGS;<count>[;<fileNo>]. Resume after the newest passing we
		// already stored for this file; a smaller count means a new file.
		count, _ := strconv.Atoi(arg(l.Args, 0))
		file, _ := strconv.Atoi(arg(l.Args, 1))
		last := 0
		for key, n := range r.lastPass {
			if strings.HasSuffix(key, fmt.Sprintf("|%d", file)) && n > last {
				last = n
			}
		}
		if last == 0 {
			last, _ = r.maxStored(ctx, file)
		}
		from := last + 1
		if last > count {
			from = 1
		}
		enablePush(from)
	case "SETPUSHPASSINGS":
		if arg(l.Args, 0) == "ERROR" {
			// Pre-1.9 decoders only accept 0/1; push the whole file instead.
			_ = r.Send("SETPUSHPASSINGS;1;1")
		}
	case "GETTIME":
		r.setStatus(func(s *Status) { s.DeviceNow = strings.Join(l.Args, " ") })
	case "GETSTATUS":
		ds := protocol.ParseStatus(l.Args)
		r.setStatus(func(s *Status) {
			s.Device, s.StatusAt = &ds, time.Now()
			s.DeviceNow = strings.TrimSpace(ds.Date + " " + ds.Time)
		})
	case "GETFIRMWAREVERSION":
		r.setStatus(func(s *Status) { s.Firmware = arg(l.Args, 0) })
	case "GETMODE":
		r.setStatus(func(s *Status) { s.Mode = arg(l.Args, 0) })
	case "GETACTIVESTATUS":
		r.setStatus(func(s *Status) { s.ActiveStatus = l.Args })
	}
}

// maxStored finds the newest stored passing number for this file from any box.
func (r *Reader) maxStored(ctx context.Context, file int) (int, error) {
	// The box id is not known until the first passing arrives, so check the
	// common case of a single decoder: any box with this file number.
	return r.st.MaxPassingNo(ctx, "", file)
}

func arg(a []string, i int) string {
	if i < len(a) {
		return strings.TrimSpace(a[i])
	}
	return ""
}

// scanLines splits on \n, \r\n or a lone \r (some devices only send CR).
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			j := i + 1
			if b == '\r' && j < len(data) && data[j] == '\n' {
				j++
			} else if b == '\r' && j == len(data) && !atEOF {
				return 0, nil, nil // wait: a \n may follow
			}
			return j, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
