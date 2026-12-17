package probe

import (
	"sync"
	"time"
)

// SendGap is the minimum spacing between the send slots of any two echo
// requests, across all targets. Requests sent together get delayed on the path, inflating RTT.
const SendGap = 10 * time.Millisecond

// pacer hands out send slots at least gap apart. It is safe for concurrent
// use.
type pacer struct {
	gap  time.Duration
	mu   sync.Mutex
	next time.Time
}

// reserve claims the next free slot, which is now if the pacer is idle. The
// caller waits for it.
func (p *pacer) reserve() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	slot := time.Now()
	if p.next.After(slot) {
		slot = p.next
	}
	p.next = slot.Add(p.gap)
	return slot
}
