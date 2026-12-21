package store

import (
	"errors"
	"fmt"
	"strings"

	"github.com/samdiefenbacher/OpenRaceResult/internal/protocol"
)

// Course point roles, in course order: exactly one start, any number of
// splits, exactly one finish.
const (
	RoleStart  = "start"
	RoleSplit  = "split"
	RoleFinish = "finish"
)

// Course point sources: a loop (identified by the loop ID set on the loop
// box, read live or out of the tag in Store Mode) or a box's own antenna
// reads (the USB box at the finish, or a decoder mat).
const (
	SourceLoop = "loop"
	SourceBox  = "box"
)

// CoursePoint is one timing point on the course.
type CoursePoint struct {
	Name      string  `json:"name"`
	Role      string  `json:"role"`
	Source    string  `json:"source"`
	LoopID    int     `json:"loop_id,omitempty"`
	BoxID     string  `json:"box_id,omitempty"`     // box source: only reads from this box ("" = any box)
	DistanceM float64 `json:"distance_m,omitempty"` // distance from the start, for speeds
}

// CourseOrDefault returns the configured course, or one built from the
// original single-loop settings (loop 1 = Start, box reads = Finish).
func (set Settings) CourseOrDefault() []CoursePoint {
	if len(set.Course) > 0 {
		return set.Course
	}
	var c []CoursePoint
	for _, lp := range set.LoopPoints {
		role := RoleSplit
		if lp.Name == set.StartPoint {
			role = RoleStart
		}
		c = append(c, CoursePoint{Name: lp.Name, Role: role, Source: SourceLoop, LoopID: lp.LoopID})
	}
	c = append(c, CoursePoint{Name: set.TimingPoint, Role: RoleFinish, Source: SourceBox})
	// keep the start first
	for i, p := range c {
		if p.Role == RoleStart && i > 0 {
			c[0], c[i] = c[i], c[0]
		}
	}
	return c
}

// Splits returns the split points in course order.
func (set Settings) Splits() []CoursePoint {
	var out []CoursePoint
	for _, p := range set.CourseOrDefault() {
		if p.Role == RoleSplit {
			out = append(out, p)
		}
	}
	return out
}

// PointFor names the timing point of a passing.
func (set Settings) PointFor(p *protocol.Passing) string {
	course := set.CourseOrDefault()
	if p.FromLoop() {
		for _, cp := range course {
			if cp.Source == SourceLoop && cp.LoopID == p.LoopID {
				return cp.Name
			}
		}
		if set.LoopDefault != "" {
			return set.LoopDefault
		}
		return fmt.Sprintf("Loop %d", p.LoopID)
	}
	var anyBox string
	for _, cp := range course {
		if cp.Source != SourceBox {
			continue
		}
		if cp.BoxID != "" && strings.EqualFold(cp.BoxID, p.BoxID) {
			return cp.Name
		}
		if cp.BoxID == "" && anyBox == "" {
			anyBox = cp.Name
		}
	}
	if anyBox != "" {
		return anyBox
	}
	return "Box " + p.BoxID
}

// NormalizeCourse validates the course and fills the legacy single-point
// fields the rest of the app (and older clients) read.
func (set *Settings) NormalizeCourse() error {
	c := set.Course
	if len(c) == 0 {
		return nil
	}
	if len(c) < 2 {
		return errors.New("a course needs at least a start and a finish")
	}
	names := map[string]bool{}
	loops := map[int]string{}
	for i := range c {
		p := &c[i]
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			return fmt.Errorf("timing point %d needs a name", i+1)
		}
		if names[strings.ToLower(p.Name)] {
			return fmt.Errorf("two timing points are called %q", p.Name)
		}
		names[strings.ToLower(p.Name)] = true
		switch p.Source {
		case SourceLoop:
			if p.LoopID < 1 {
				return fmt.Errorf("%s: choose the loop ID set on the loop box", p.Name)
			}
			if other, ok := loops[p.LoopID]; ok {
				return fmt.Errorf("%s and %s both use loop ID %d", other, p.Name, p.LoopID)
			}
			loops[p.LoopID] = p.Name
			p.BoxID = ""
		case SourceBox:
			p.LoopID = 0
		default:
			return fmt.Errorf("%s: choose how it is detected", p.Name)
		}
		want := RoleSplit
		if i == 0 {
			want = RoleStart
		} else if i == len(c)-1 {
			want = RoleFinish
		}
		p.Role = want // order defines the role: first = start, last = finish
		if i > 0 && p.DistanceM > 0 && c[i-1].DistanceM > 0 && p.DistanceM <= c[i-1].DistanceM {
			return fmt.Errorf("%s is closer to the start than %s", p.Name, c[i-1].Name)
		}
	}
	set.StartPoint, set.FinishPoint = c[0].Name, c[len(c)-1].Name
	set.LoopPoints = nil
	set.TimingPoint = ""
	for _, p := range c {
		if p.Source == SourceLoop {
			set.LoopPoints = append(set.LoopPoints, LoopPoint{LoopID: p.LoopID, Name: p.Name})
		} else if set.TimingPoint == "" {
			set.TimingPoint = p.Name
		}
	}
	return nil
}
