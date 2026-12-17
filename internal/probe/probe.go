// Package probe implements per-target ICMP burst probing for NetVitals.
//
// Sends a fixed-size ICMP echo burst to a single IP-literal target inside
// a strict context deadline, then aggregates the burst into a Result
// describing loss and mean latency for the current cycle. Multi-target
// orchestration, the ticker loop, and result caching live alongside in
// the same package (see engine.go and snapshot.go).
package probe

import (
	"context"
	"fmt"
	"net"
	"time"
)

// BurstSize is the number of ICMP echo requests sent per target per cycle.
// The TDD pins this at four; loss is reported as lost/BurstSize.
const BurstSize = 4

// BurstTimeout is the strict per-burst context deadline. Cycles must not
// pile up, so a single burst is bounded regardless of caller deadlines.
const BurstTimeout = 5 * time.Second

// Zone identifies which probe zone a target belongs to. The string values
// double as Prometheus label values in later phases.
type Zone string

const (
	ZoneLocal  Zone = "local"
	ZoneRemote Zone = "remote"
)

// Result captures one target's burst outcome for a single cycle.
//
// Latency is the mean RTT across successful replies only; HasLatency is
// false when no reply was received, so the caller can omit the latency
// metric instead of forcing a misleading zero.
type Result struct {
	Target     string
	Zone       Zone
	Sent       int
	Received   int
	LossRatio  float64
	Latency    time.Duration
	HasLatency bool
}

// aggregate produces a Result from the RTT samples of successful replies in
// a burst of `sent` packets. rtts must contain only successful replies.
func aggregate(target string, zone Zone, sent int, rtts []time.Duration) Result {
	if sent <= 0 {
		return Result{Target: target, Zone: zone}
	}
	received := len(rtts)
	res := Result{
		Target:    target,
		Zone:      zone,
		Sent:      sent,
		Received:  received,
		LossRatio: float64(sent-received) / float64(sent),
	}
	if received == 0 {
		return res
	}
	var total time.Duration
	for _, r := range rtts {
		total += r
	}
	res.Latency = total / time.Duration(received)
	res.HasLatency = true
	return res
}

// Prober probes targets, pacing echo requests across all of them. Share one
// between every concurrent probe.
type Prober struct {
	pace *pacer
}

// NewProber returns a Prober that spaces sends SendGap apart.
func NewProber() *Prober {
	return &Prober{pace: &pacer{gap: SendGap}}
}

// Probe sends a BurstSize ICMP echo burst to target and returns the
// aggregated Result. The burst is bounded by BurstTimeout; the caller's
// context can shorten but not extend that bound.
//
// A returned error indicates a transport-level setup failure (invalid
// target, socket creation, marshal error). Ordinary packet loss and read
// timeouts are not errors: they are reflected in the Result's loss ratio
// and absent latency.
func (p *Prober) Probe(ctx context.Context, target string, zone Zone) (Result, error) {
	ip := net.ParseIP(target)
	if ip == nil {
		return Result{}, fmt.Errorf("probe: %q is not an IP literal", target)
	}

	ctx, cancel := context.WithTimeout(ctx, BurstTimeout)
	defer cancel()

	rtts, err := burst(ctx, p.pace, ip)
	if err != nil {
		// Setup failed; report full loss for this cycle.
		return aggregate(target, zone, BurstSize, nil), err
	}
	return aggregate(target, zone, BurstSize, rtts), nil
}
