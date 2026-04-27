package metrics

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/boweeb/net-vitals/internal/probe"
)

const ms = time.Millisecond

// staticSource is an in-memory SnapshotSource for collector tests.
type staticSource struct{ snap *probe.Snapshot }

func (s staticSource) Snapshot() *probe.Snapshot { return s.snap }

func successResult(target string, zone probe.Zone, lat time.Duration) probe.Result {
	return probe.Result{
		Target:     target,
		Zone:       zone,
		Sent:       probe.BurstSize,
		Received:   probe.BurstSize,
		LossRatio:  0,
		Latency:    lat,
		HasLatency: true,
	}
}

func partialLossResult(target string, zone probe.Zone, recv int, lat time.Duration) probe.Result {
	return probe.Result{
		Target:     target,
		Zone:       zone,
		Sent:       probe.BurstSize,
		Received:   recv,
		LossRatio:  float64(probe.BurstSize-recv) / float64(probe.BurstSize),
		Latency:    lat,
		HasLatency: recv > 0,
	}
}

func fullLossResult(target string, zone probe.Zone) probe.Result {
	return probe.Result{
		Target:    target,
		Zone:      zone,
		Sent:      probe.BurstSize,
		Received:  0,
		LossRatio: 1.0,
	}
}

// TestCollectorEmitsNothingBeforeFirstCycle asserts the collector stays
// silent until the engine publishes a snapshot, so /metrics doesn't expose
// fabricated zeroes during startup.
func TestCollectorEmitsNothingBeforeFirstCycle(t *testing.T) {
	c := NewCollector(staticSource{snap: nil})
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)

	mfs, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	if len(mfs) != 0 {
		t.Errorf("expected zero metric families, got %d", len(mfs))
	}
}

// TestCollectorOnlineAllSuccess pins the full happy-path output: every
// target gets loss + latency, a composite is emitted, status is 0.
func TestCollectorOnlineAllSuccess(t *testing.T) {
	snap := &probe.Snapshot{
		Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
		Local: []probe.Result{
			successResult("192.168.1.2", probe.ZoneLocal, 3*ms),
		},
		Remote: []probe.Result{
			successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
			successResult("8.8.8.8", probe.ZoneRemote, 30*ms),
		},
		RemoteComposite:    25 * ms,
		HasRemoteComposite: true,
	}
	c := NewCollector(staticSource{snap: snap})

	want := `
# HELP netvitals_composite_latency_seconds Composite latency in seconds across remote targets for the most recent cycle.
# TYPE netvitals_composite_latency_seconds gauge
netvitals_composite_latency_seconds 0.025
# HELP netvitals_latency_seconds Mean RTT in seconds of successful replies in the most recent ICMP burst, per target.
# TYPE netvitals_latency_seconds gauge
netvitals_latency_seconds{target="1.1.1.1",zone="remote"} 0.02
netvitals_latency_seconds{target="192.168.1.1",zone="local"} 0.002
netvitals_latency_seconds{target="192.168.1.2",zone="local"} 0.003
netvitals_latency_seconds{target="8.8.8.8",zone="remote"} 0.03
# HELP netvitals_packet_loss_ratio Packet loss ratio (lost/sent) in the most recent ICMP burst, per target.
# TYPE netvitals_packet_loss_ratio gauge
netvitals_packet_loss_ratio{target="1.1.1.1",zone="remote"} 0
netvitals_packet_loss_ratio{target="192.168.1.1",zone="local"} 0
netvitals_packet_loss_ratio{target="192.168.1.2",zone="local"} 0
netvitals_packet_loss_ratio{target="8.8.8.8",zone="remote"} 0
# HELP netvitals_status_code NetVitals status per the truth table: 0=ONLINE, 1=DEGRADED, 2=LOCAL DOWN, 3=INTERNET OUTAGE.
# TYPE netvitals_status_code gauge
netvitals_status_code 0
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want)); err != nil {
		t.Errorf("metrics mismatch:\n%v", err)
	}
}

// TestCollectorOmitsLatencyForFullLossTarget proves a fully lost target
// still reports loss=1 but contributes no latency sample.
func TestCollectorOmitsLatencyForFullLossTarget(t *testing.T) {
	snap := &probe.Snapshot{
		Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
		Remote: []probe.Result{
			successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
			fullLossResult("8.8.8.8", probe.ZoneRemote),
		},
		RemoteComposite:    20 * ms,
		HasRemoteComposite: true,
	}
	c := NewCollector(staticSource{snap: snap})

	// Two latency samples: gateway and 1.1.1.1; not 8.8.8.8.
	if got := testutil.CollectAndCount(c, "netvitals_latency_seconds"); got != 2 {
		t.Errorf("latency sample count = %d, want 2", got)
	}
	// Loss is reported for every probed target.
	if got := testutil.CollectAndCount(c, "netvitals_packet_loss_ratio"); got != 3 {
		t.Errorf("loss sample count = %d, want 3", got)
	}
}

// TestCollectorOmitsCompositeWhenAbsent makes sure a missing composite is
// not silently coerced to zero.
func TestCollectorOmitsCompositeWhenAbsent(t *testing.T) {
	snap := &probe.Snapshot{
		Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
		Remote: []probe.Result{
			fullLossResult("1.1.1.1", probe.ZoneRemote),
		},
		HasRemoteComposite: false,
	}
	c := NewCollector(staticSource{snap: snap})
	if got := testutil.CollectAndCount(c, "netvitals_composite_latency_seconds"); got != 0 {
		t.Errorf("composite sample count = %d, want 0", got)
	}
}

// TestCollectorStatusReflectsTruthTable asserts the status sample matches
// the evaluator across the four documented cases.
func TestCollectorStatusReflectsTruthTable(t *testing.T) {
	cases := []struct {
		name string
		snap *probe.Snapshot
		want float64
	}{
		{
			name: "online",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
				},
				RemoteComposite:    20 * ms,
				HasRemoteComposite: true,
			},
			want: 0,
		},
		{
			name: "degraded via partial remote loss",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					partialLossResult("1.1.1.1", probe.ZoneRemote, 2, 20*ms),
				},
				RemoteComposite:    20 * ms,
				HasRemoteComposite: true,
			},
			want: 1,
		},
		{
			name: "local down",
			snap: &probe.Snapshot{
				Gateway: fullLossResult("192.168.1.1", probe.ZoneLocal),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
				},
				RemoteComposite:    20 * ms,
				HasRemoteComposite: true,
			},
			want: 2,
		},
		{
			name: "internet outage",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					fullLossResult("1.1.1.1", probe.ZoneRemote),
				},
			},
			want: 3,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			c := NewCollector(staticSource{snap: tt.snap})
			got := testutil.ToFloat64(statusOnly(c))
			if got != tt.want {
				t.Errorf("netvitals_status_code = %v, want %v", got, tt.want)
			}
		})
	}
}

// statusOnly wraps a Collector so testutil.ToFloat64 can isolate the
// single-sample status_code metric.
type statusOnlyCollector struct {
	inner *Collector
}

func statusOnly(c *Collector) *statusOnlyCollector { return &statusOnlyCollector{inner: c} }

func (s *statusOnlyCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- s.inner.statusDesc
}

func (s *statusOnlyCollector) Collect(ch chan<- prometheus.Metric) {
	snap := s.inner.src.Snapshot()
	if snap == nil {
		return
	}
	// Reuse the inner collector's evaluator path by routing through a
	// throwaway channel and forwarding only the status sample.
	tmp := make(chan prometheus.Metric, 64)
	go func() {
		s.inner.Collect(tmp)
		close(tmp)
	}()
	for m := range tmp {
		desc := m.Desc()
		if desc == s.inner.statusDesc {
			ch <- m
		}
	}
}
