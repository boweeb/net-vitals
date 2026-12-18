package probe

import (
	"slices"
	"sync"
	"testing"
	"time"
)

func TestPacerSpacesConcurrentReservations(t *testing.T) {
	p := &pacer{gap: SendGap}
	slots := make([]time.Time, 100)
	var wg sync.WaitGroup
	for i := range slots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots[i] = p.reserve()
		}()
	}
	wg.Wait()

	slices.SortFunc(slots, time.Time.Compare)
	for i := 1; i < len(slots); i++ {
		if got := slots[i].Sub(slots[i-1]); got < SendGap {
			t.Fatalf("slots %d and %d are %v apart, want at least %v", i-1, i, got, SendGap)
		}
	}
}

func TestPacerIdleDoesNotDelay(t *testing.T) {
	p := &pacer{gap: time.Hour, next: time.Now().Add(-time.Second)}
	before := time.Now()
	if slot := p.reserve(); slot.Before(before) || slot.After(time.Now()) {
		t.Errorf("slot %v is not now", slot)
	}
}
