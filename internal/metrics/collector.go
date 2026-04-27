// Package metrics implements the prometheus.Collector for NetVitals.
//
// Day 4 scope: build a Collector that, on each scrape, reads the most recent
// complete cycle snapshot from a probe.Engine-shaped source and emits the
// metrics documented in docs/TDD.md:
//
//   - netvitals_latency_seconds{zone,target}     (gauge)
//   - netvitals_packet_loss_ratio{zone,target}   (gauge)
//   - netvitals_composite_latency_seconds        (gauge)
//   - netvitals_status_code                      (gauge)
//
// HTTP serving and process wiring are deferred to Day 5 (see docs/PLAN.md).
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/boweeb/net-vitals/internal/probe"
	"github.com/boweeb/net-vitals/internal/status"
)

// SnapshotSource yields the most recent complete probe cycle snapshot, or
// nil if no cycle has finished yet. *probe.Engine satisfies this interface.
type SnapshotSource interface {
	Snapshot() *probe.Snapshot
}

// Collector exposes NetVitals snapshot data as Prometheus gauges. The
// collector is stateless aside from its descriptors; values come from the
// SnapshotSource on every scrape so cardinality follows configured targets.
type Collector struct {
	src SnapshotSource

	latencyDesc   *prometheus.Desc
	lossDesc      *prometheus.Desc
	compositeDesc *prometheus.Desc
	statusDesc    *prometheus.Desc
}

// NewCollector returns a Collector that reads from src on every scrape.
func NewCollector(src SnapshotSource) *Collector {
	return &Collector{
		src: src,
		latencyDesc: prometheus.NewDesc(
			"netvitals_latency_seconds",
			"Mean RTT in seconds of successful replies in the most recent ICMP burst, per target.",
			[]string{"zone", "target"},
			nil,
		),
		lossDesc: prometheus.NewDesc(
			"netvitals_packet_loss_ratio",
			"Packet loss ratio (lost/sent) in the most recent ICMP burst, per target.",
			[]string{"zone", "target"},
			nil,
		),
		compositeDesc: prometheus.NewDesc(
			"netvitals_composite_latency_seconds",
			"Composite latency in seconds across remote targets for the most recent cycle.",
			nil, nil,
		),
		statusDesc: prometheus.NewDesc(
			"netvitals_status_code",
			"NetVitals status per the truth table: 0=ONLINE, 1=DEGRADED, 2=LOCAL DOWN, 3=INTERNET OUTAGE.",
			nil, nil,
		),
	}
}

// Describe sends every descriptor the collector can emit. Implementing this
// fully lets prometheus.Registry detect collisions at registration time.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.latencyDesc
	ch <- c.lossDesc
	ch <- c.compositeDesc
	ch <- c.statusDesc
}

// Collect emits one sample per metric for the latest complete snapshot.
// Before the first cycle finishes the collector emits nothing; readiness
// is reported separately via /readyz in Day 5 rather than as a synthetic
// status code here.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	snap := c.src.Snapshot()
	if snap == nil {
		return
	}

	c.emitTarget(ch, snap.Gateway)
	for _, r := range snap.Local {
		c.emitTarget(ch, r)
	}
	for _, r := range snap.Remote {
		c.emitTarget(ch, r)
	}

	if snap.HasRemoteComposite {
		ch <- prometheus.MustNewConstMetric(
			c.compositeDesc,
			prometheus.GaugeValue,
			snap.RemoteComposite.Seconds(),
		)
	}

	code := status.Evaluate(snap)
	ch <- prometheus.MustNewConstMetric(
		c.statusDesc,
		prometheus.GaugeValue,
		float64(code),
	)
}

// emitTarget writes the per-target loss ratio (always) and latency (only
// when the burst had at least one successful reply, so missing data does
// not silently masquerade as a zero RTT).
func (c *Collector) emitTarget(ch chan<- prometheus.Metric, r probe.Result) {
	zone := string(r.Zone)
	ch <- prometheus.MustNewConstMetric(
		c.lossDesc,
		prometheus.GaugeValue,
		r.LossRatio,
		zone, r.Target,
	)
	if r.HasLatency {
		ch <- prometheus.MustNewConstMetric(
			c.latencyDesc,
			prometheus.GaugeValue,
			r.Latency.Seconds(),
			zone, r.Target,
		)
	}
}
