package reader

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"

	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
)

// Found is a device that answered a probe.
type Found struct {
	Source   string                 `json:"source"`  // serial | tcp
	Address  string                 `json:"address"` // port name or host:port
	Firmware string                 `json:"firmware,omitempty"`
	Status   *protocol.DeviceStatus `json:"status,omitempty"`
	Lines    []string               `json:"lines"` // what it sent back
	Speaks   bool                   `json:"speaks_protocol"`
}

// Detect probes every serial port (except skip, the one in use) and, when
// scanLAN is set, every host on the local /24 networks on port 3601.
func Detect(ctx context.Context, baud int, skip string, scanLAN bool) []Found {
	var (
		mu  sync.Mutex
		out = []Found{}
		wg  sync.WaitGroup
	)
	add := func(f Found) {
		mu.Lock()
		out = append(out, f)
		mu.Unlock()
	}

	ports, _ := serial.GetPortsList()
	for _, p := range ports {
		if p == skip {
			continue
		}
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			if baud <= 0 {
				baud = 115200
			}
			conn, err := serial.Open(name, &serial.Mode{BaudRate: baud})
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.SetReadTimeout(200 * time.Millisecond)
			f := probe(ctx, conn, 2*time.Second)
			f.Source, f.Address = "serial", name
			add(f)
		}(p)
	}

	if scanLAN {
		sem := make(chan struct{}, 64)
		for _, host := range lanHosts() {
			wg.Add(1)
			go func(h string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				addr := net.JoinHostPort(h, "3601")
				conn, err := net.DialTimeout("tcp", addr, 400*time.Millisecond)
				if err != nil {
					return
				}
				defer conn.Close()
				f := probe(ctx, conn, 2*time.Second)
				f.Source, f.Address = "tcp", addr
				add(f)
			}(host)
		}
	}
	wg.Wait()
	return out
}

// probe sends PING, GETFIRMWAREVERSION and GETSTATUS and collects replies.
func probe(ctx context.Context, conn io.ReadWriter, wait time.Duration) Found {
	f := Found{Lines: []string{}}
	for _, c := range []string{protocol.CmdPing, protocol.CmdFirmware, protocol.CmdGetStatus} {
		_, _ = conn.Write(protocol.Encode(c))
	}
	if nc, ok := conn.(net.Conn); ok {
		_ = nc.SetReadDeadline(time.Now().Add(wait))
	}
	deadline := time.Now().Add(wait)
	sc := bufio.NewScanner(conn)
	sc.Split(scanLines)
	for time.Now().Before(deadline) && ctx.Err() == nil && len(f.Lines) < 20 {
		if !sc.Scan() {
			// serial read timeouts end the scanner; restart until the deadline
			if sc.Err() != nil {
				break
			}
			sc = bufio.NewScanner(conn)
			sc.Split(scanLines)
			continue
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		f.Lines = append(f.Lines, line)
		l := protocol.ParseLine(line)
		switch l.Command {
		case "PING":
			f.Speaks = true
		case "GETFIRMWAREVERSION":
			f.Speaks, f.Firmware = true, arg(l.Args, 0)
		case "GETSTATUS":
			ds := protocol.ParseStatus(l.Args)
			f.Speaks, f.Status = true, &ds
		}
		if f.Speaks && f.Firmware != "" && f.Status != nil {
			break
		}
	}
	return f
}

// lanHosts lists every address on this machine's private IPv4 /24 networks.
func lanHosts() []string {
	var hosts []string
	ifaces, _ := net.Interfaces()
	seen := map[string]bool{}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			base := ip.Mask(net.CIDRMask(24, 32))
			if seen[base.String()] {
				continue
			}
			seen[base.String()] = true
			for i := 1; i < 255; i++ {
				h := net.IPv4(base[0], base[1], base[2], byte(i))
				if !h.Equal(ip) {
					hosts = append(hosts, h.String())
				}
			}
		}
	}
	return hosts
}
