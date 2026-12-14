# NetVitals Grafana Dashboards

This directory is mounted into the Grafana container by
[docker-compose.yml](../../../../docker-compose.yml) and provisioned via
[netvitals.yml](./netvitals.yml). Grafana JSON does not support comments,
so dashboard intent is captured here.

## `netvitals-overview.json`

Starter dashboard reflecting the [TDD](../../../../docs/TDD.md) metric
schema. Datasource is referenced by the fixed UID `netvitals-prometheus`
from [datasources/prometheus.yml](../datasources/prometheus.yml); changing
that UID requires a matching update in the dashboard JSON.

Written in the v2 dashboard schema (`dashboard.grafana.app/v2`), which
requires a Grafana release that serves v2 dashboards natively (verified on
13.0.1). `metadata.name` is the dashboard UID. Viz `version` is left empty
so Grafana applies panel-plugin defaults and migrations on load, as the v1
file did without a `pluginVersion`.

Panels:

| Panel | Source | Notes |
| :---- | :----- | :---- |
| Network Status | `netvitals_status_code` | Truth-table mapping per [internal/status/status.go](../../../../internal/status/status.go). Background colored by state. |
| Remote Composite Latency | `netvitals_composite_latency_seconds` | Single-cycle trimmed-or-plain mean. `noValue` shows "no remote reachable" so the absent-by-design case is legible. |
| Daily Availability | `netvitals:availability:1d_ratio` | Backed by [recording rule](../../../prometheus/rules/netvitals.yml). |
| Per-target Latency | `netvitals_latency_seconds{zone,target}` | `spanNulls: false` so a fully-failed burst breaks the line rather than rendering as 0. |
| Per-target Packet Loss | `netvitals_packet_loss_ratio{zone,target}` | Range pinned to `[0, 1]` since the metric is always `lost / sent`. |
| Composite Latency (live + 1h avg) | live + `netvitals:latency:1h_avg` | 0.25 s yellow threshold mirrors `DegradedLatencyThreshold` in [internal/status/status.go](../../../../internal/status/status.go). |
| Status Code Over Time | `netvitals_status_code` | Step plot so state transitions are unambiguous. |

## Absence semantics

Several metrics are deliberately absent in failure modes (see
[internal/probe/snapshot.go](../../../../internal/probe/snapshot.go) and
[internal/metrics/collector.go](../../../../internal/metrics/collector.go)).
Panels rely on Grafana's null handling rather than synthesizing zeros:
`spanNulls: false` for time series, `noValue` strings for stat panels.
