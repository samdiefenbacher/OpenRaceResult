// Package hub fans live events out to WebSocket subscribers (the web UI and
// any local scoreboard or announcer screen).
package hub

import (
	"encoding/json"
	"sync"
	"time"
)

// Event types sent over the live feed.
const (
	TypePassing  = "passing"  // a stored passing (store.Passing)
	TypeRaw      = "raw"      // a raw line from or to the device
	TypeStatus   = "status"   // reader status changed
	TypeAssign   = "assign"   // a chip was assigned to a participant
	TypeDelivery = "delivery" // relay stats changed for a destination
	TypeSchedule = "schedule" // race-day sessions, heats or filed runs changed
)

type Event struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
	Data any       `json:"data"`
}

type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func New() *Hub { return &Hub{subs: map[chan []byte]struct{}{}} }

// Publish sends an event to every subscriber. Slow subscribers drop events
// rather than blocking the reader.
func (h *Hub) Publish(typ string, data any) {
	b, err := json.Marshal(Event{Type: typ, At: time.Now().UTC(), Data: data})
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- b:
		default:
		}
	}
}

// Subscribe returns a channel of encoded events and a cancel func.
func (h *Hub) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 256)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}
