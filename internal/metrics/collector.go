// Package metrics implements the prometheus.Collector for NetVitals.
//
// Day 0: stub only. The real collector serves the most recent ticker cycle's
// results and exposes netvitals_latency_seconds, netvitals_packet_loss_ratio,
// netvitals_composite_latency_seconds, and netvitals_status_code.
package metrics

// Collector is the placeholder for the future prometheus.Collector
// implementation. It exists so the package compiles during Day 0.
type Collector struct{}

// TODO(day-2+): implement prometheus.Collector with Describe and Collect.
// Register against a *prometheus.Registry owned by the exporter.
