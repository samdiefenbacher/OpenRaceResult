package protocol

import (
	"strconv"
	"strings"
)

// DeviceStatus is a decoded GETSTATUS reply. The documented field order
// (protocol >= 2.0, Active Extension fields always present) is:
//
//	GETSTATUS;<Date>;<Time>;<HasPower>;<Antennas>;<IsInOperationMode>;<FileNumber>;
//	<GPSHasFix>;<Latitude>,<Longitude>;<ReaderIsHealthy>;<BatteryCharge>;
//	<BoardTemperature>;<ReaderTemperature>;<UHFFrequency>;<ActiveExtConnected>;
//	[<Channel>];[<LoopID>];[<LoopPower>];[<LoopConnected>];[<LoopUnderPower>];
//	<TimeIsRunning>;<TimeSource>;<ScheduledStandbyEnabled>;<IsInStandby>;
//	<ErrorFlags>;[<External12Volt>]
//
// Older protocols drop the Active fields when no Active Extension is
// connected, so the tail is only decoded when enough fields are present.
// Fields is always kept so the UI can show the raw values.
type DeviceStatus struct {
	Date             string   `json:"date"`
	Time             string   `json:"time"`
	HasPower         bool     `json:"has_power"`
	Antennas         []bool   `json:"antennas"` // one per antenna port, true = connected
	OperationMode    bool     `json:"operation_mode"`
	FileNumber       int      `json:"file_number"`
	GPSFix           bool     `json:"gps_fix"`
	Latitude         string   `json:"latitude,omitempty"`
	Longitude        string   `json:"longitude,omitempty"`
	ReaderHealthy    bool     `json:"reader_healthy"`
	BatteryCharge    int      `json:"battery_charge"` // percent; 0 when on mains without battery
	BoardTemp        *float64 `json:"board_temp,omitempty"`
	ReaderTemp       *float64 `json:"reader_temp,omitempty"`
	UHFFrequency     string   `json:"uhf_frequency,omitempty"`
	ActiveConnected  bool     `json:"active_connected"` // Active Extension / loop box attached
	LoopChannel      string   `json:"loop_channel,omitempty"`
	LoopID           string   `json:"loop_id,omitempty"`
	LoopPower        string   `json:"loop_power,omitempty"`
	LoopConnected    *bool    `json:"loop_connected,omitempty"`
	LoopUnderPower   *bool    `json:"loop_under_power,omitempty"`
	TimeRunning      *bool    `json:"time_running,omitempty"`
	TimeSource       string   `json:"time_source,omitempty"`
	StandbyScheduled *bool    `json:"standby_scheduled,omitempty"`
	InStandby        *bool    `json:"in_standby,omitempty"`
	ErrorFlags       int      `json:"error_flags"`
	Errors           []string `json:"errors"`
	External12V      *float64 `json:"external_12v,omitempty"`
	Fields           []string `json:"fields"` // raw values after "GETSTATUS"
}

// ErrorFlag bits from the GETSTATUS reply.
var ErrorFlagNames = []struct {
	Bit  int
	Name string
}{
	{1, "UHF reader error"},
	{16, "Loop error"},
	{32, "Loop limit reached"},
	{64, "Active connection lost"},
	{256, "GPS sync error"},
	{512, "GPS communication error"},
	{1024, "Active time sync error"},
}

// ParseStatus decodes the fields of a GETSTATUS reply (without the command name).
func ParseStatus(f []string) DeviceStatus {
	get := func(i int) string {
		if i < len(f) {
			return strings.TrimSpace(f[i])
		}
		return ""
	}
	s := DeviceStatus{Fields: f, Errors: []string{}}
	s.Date, s.Time = get(0), get(1)
	s.HasPower = get(2) == "1"
	for _, c := range get(3) {
		s.Antennas = append(s.Antennas, c == '1')
	}
	s.OperationMode = get(4) == "1"
	s.FileNumber = atoi(get(5))
	s.GPSFix = get(6) == "1"
	if lat, lon, ok := strings.Cut(get(7), ","); ok {
		s.Latitude, s.Longitude = lat, lon
	}
	s.ReaderHealthy = get(8) == "1"
	s.BatteryCharge = atoi(get(9))
	s.BoardTemp = optFloat(get(10))
	s.ReaderTemp = optFloat(get(11))
	s.UHFFrequency = get(12)
	s.ActiveConnected = get(13) == "1"

	if len(f) >= 24 {
		s.LoopChannel, s.LoopID, s.LoopPower = get(14), get(15), get(16)
		s.LoopConnected, s.LoopUnderPower = optBool(get(17)), optBool(get(18))
		s.TimeRunning = optBool(get(19))
		s.TimeSource = get(20)
		s.StandbyScheduled, s.InStandby = optBool(get(21)), optBool(get(22))
		s.ErrorFlags = atoi(get(23))
		s.External12V = optFloat(get(24))
	}
	for _, e := range ErrorFlagNames {
		if s.ErrorFlags&e.Bit != 0 {
			s.Errors = append(s.Errors, e.Name)
		}
	}
	return s
}

func optFloat(s string) *float64 {
	if s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil {
		return nil
	}
	return &v
}

func optBool(s string) *bool {
	if s != "0" && s != "1" {
		return nil
	}
	b := s == "1"
	return &b
}
