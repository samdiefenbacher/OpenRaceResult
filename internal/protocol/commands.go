package protocol

import "fmt"

// Commands sent to a decoder. Every command ends with CRLF.
const (
	CmdPing        = "PING"        // -> PING;PONG
	CmdPassings    = "PASSINGS"    // -> PASSINGS;<count>[;<fileNo>]
	CmdGetStatus   = "GETSTATUS"   // -> GETSTATUS;<date>;<time>;...
	CmdGetProtocol = "GETPROTOCOL" // -> GETPROTOCOL;<current>;<min>;<max>
	CmdGetTime     = "GETTIME"     // -> GETTIME;<date>;<time>
)

// MaxProtocol is the newest protocol version whose record layout we parse.
const MaxProtocol = "2.9"

// Encode terminates a command with CRLF.
func Encode(cmd string) []byte { return []byte(cmd + "\r\n") }

// SetProtocol asks for the highest supported protocol version up to MaxProtocol.
func SetProtocol() string { return "SETPROTOCOL;<=" + MaxProtocol }

// SetPush enables pushed passings. from is the passing number to start from
// (protocol >= 1.9); 0 pushes only new passings.
func SetPush(from int) string {
	if from <= 0 {
		return "SETPUSHPASSINGS;1;0"
	}
	return fmt.Sprintf("SETPUSHPASSINGS;1;%d", from)
}

// FetchRange requests count passings starting at start ("<S>:<C>").
func FetchRange(start, count int) string { return fmt.Sprintf("%d:%d", start, count) }

// Device information commands, polled for the device panel.
const (
	CmdFirmware     = "GETFIRMWAREVERSION" // -> GETFIRMWAREVERSION;1.94
	CmdActiveStatus = "GETACTIVESTATUS"    // Active Extension / loop box status
	CmdGetMode      = "GETMODE"            // -> GETMODE;OPERATION | GETMODE;TEST
)
