# NetVitals Day 2+ Plan

> [!NOTE]
> This is the historical record of the MVP build-out. Its native systemd deployment and `CAP_NET_RAW` privilege model are superseded by the container-first decision; see [plan 2](./plan-2-container-first-docs.md) and [TDD.md](./TDD.md) §5.1.

This plan continues from the completed scaffolding and configuration work in
[day-0.md](./.arx/day-0.md) and [day-1.md](./.arx/day-1.md). From this point onward,
[TDD.md](./TDD.md) is the source of truth for exporter behavior. The goal is a
TDD-complete NetVitals exporter without pulling deferred work from
Section 8 of [TDD.md](./TDD.md) into the core implementation path.

## Planning Goal

Deliver the remaining exporter in small, testable phases that each close one
coherent slice of behavior:

- implement real ICMP probing with the documented timeout and burst model
- cache the latest probe cycle in a concurrency-safe runtime path
- evaluate the truth-table status code and expose the documented metrics
- serve the exporter over HTTP with clean startup and shutdown behavior
- finish the deployment and visualization assets so the repository matches the
  TDD's push-button operating model

## Completed Prerequisites

The following are already complete and should be treated as fixed inputs for the
remaining phases:

- repository scaffolding from [day-0.md](./.arx/day-0.md)
- configuration loading and startup validation from [day-1.md](./.arx/day-1.md)
- explicit `gateway` config instead of inferring local status from
  `zones.local`
- IP-literal-only targets in config; no DNS lookups during outages
- environment-based HTTP bind via `NETVITALS_BIND_ADDR` and `NETVITALS_PORT`
- empty `zones.local` allowed; `zones.remote` must remain non-empty

## Remaining Non-Goals

The following stay out of scope for this plan even if they become tempting once
the exporter is running:

- Alertmanager integration from Section 8 of [TDD.md](./TDD.md)
- a web UI or live config reload path
- DNS target support
- speculative abstractions added only for possible future protocols or backends

## Cross-Cutting Decisions To Lock In

These decisions keep later phases aligned and close the gaps that the TDD leaves
implicit.

| Topic | Planned Decision |
| :---- | :--------------- |
| ICMP implementation | Use `golang.org/x/net/icmp` as the primary implementation path, matching [TDD.md](./TDD.md). Do not shell out to `ping`, and do not introduce a custom raw-socket implementation unless `x/net/icmp` proves blocked on the target platform. |
| Privilege model | **Superseded** by [plan 2](./plan-2-container-first-docs.md). Originally: Assume Linux capability-based operation: the binary gets `cap_net_raw` via `setcap`, and systemd keeps `CapabilityBoundingSet=CAP_NET_RAW`. If an unprivileged datagram path works cleanly behind the same code path, treat it as an implementation detail, not a second deployment contract. |
| Probe burst model | Each target is probed with a 4-packet ICMP burst per cycle. The full burst must finish within a strict 5-second context deadline so cycles do not pile up. |
| Per-target latency | `netvitals_latency_seconds` represents unloaded path RTT: the mean RTT of successful replies for that target within the current cycle, with sends paced across targets ([plan 5](./plan-5-probe-pacing.md)). If all four packets fail, latency is absent for that cycle rather than forced to `0`. |
| Packet loss metric | `netvitals_packet_loss_ratio` uses `lost / 4` and is emitted per target with the same `zone` and `target` labels as the latency metric. |
| Remote composite latency | `netvitals_composite_latency_seconds` is computed from successful remote target latencies only. If `outlier_rejection` is true and at least three remote latencies exist, drop the minimum and maximum before averaging. With one or two latencies, fall back to a plain mean. With zero successful remotes, the metric is absent for that cycle. |
| Status metric shape | Keep `netvitals_status_code` as the single enum gauge required by [TDD.md](./TDD.md). Do not add a parallel info metric for status text in the first implementation. |
| Truth-table inputs | Gateway reachability comes only from the explicit gateway probe. Other `zones.local` targets remain diagnostic metrics and do not change the truth-table result. |
| Degraded threshold | `DEGRADED` includes the documented `0.250` second remote composite latency threshold and any partial remote loss short of a full outage. |
| Startup behavior | Run one probe cycle immediately at process start, then continue on the configured ticker interval. Scrapes should read the latest complete cycle rather than partially built state. |
| Health endpoints | `/metrics` is mandatory. Add lightweight `/healthz` and `/readyz` endpoints during runtime wiring if they stay thin: liveness means the process is running, readiness means the first probe snapshot exists. Neither endpoint replaces the status metric. |
| Logging | Use the standard library only, with structured key-value logging via `log/slog`. Keep messages short and factual. |

## Phase Workflow

Every phase should end with the same verification sequence before the next phase
starts:

1. `task format`
2. `task build`
3. `task test`
4. `task lint`

If a phase reveals a missing helper target, documentation gap, or deployment
rough edge, capture that change inside the phase that discovered it rather than
carrying an undocumented assumption forward.

## Ordered Day 2+ Plan

### Day 2

Goal: implement the real ICMP burst prober and the per-target result model.

#### Why This Comes Next

The rest of the exporter depends on having a trustworthy per-target probe result
for one cycle. This is the narrowest remaining slice of real behavior after
configuration.

#### In Scope

- replace the `internal/probe` stub with a real per-target burst probe path
- introduce the result types needed to describe one target's current-cycle data
- use `golang.org/x/net/icmp` with the documented timeout behavior
- send four ICMP echo requests per target and compute loss ratio from that burst
- measure RTT for successful replies and compute the per-target latency value
- keep the implementation dependency set minimal; only add what the ICMP path
  and tests genuinely require
- add table-driven unit tests for burst aggregation and timeout/error handling

#### Out of Scope

- no ticker loop yet
- no multi-target cycle orchestration yet
- no status evaluation yet
- no Prometheus collector or HTTP server yet

#### Ordered Checklist

1. Define the Day 2 probe result shape.
   - [ ] Capture target, zone, sent count, received count, loss ratio, and
         optional latency for the current cycle.
   - [ ] Keep the types close to the probe package unless another package needs
         them immediately.

2. Implement one-target burst probing.
   - [ ] Open the ICMP socket path that matches the chosen IP family.
   - [ ] Send four echo requests inside one 5-second context window.
   - [ ] Match replies to requests and compute RTT for successful packets.

3. Implement burst aggregation.
   - [ ] Compute `lost / 4` for packet loss.
   - [ ] Compute mean latency across successful replies only.
   - [ ] Leave latency absent when the burst has zero successful replies.

4. Verify the target-level slice.
   - [ ] Add table-driven tests for full success, partial loss, total loss, and
         timeout/error cases.
   - [ ] Keep any privileged live probe coverage opt-in rather than part of
         `task test`.

#### Day 2 Acceptance Criteria

- the code can probe one IP-literal target with a 4-packet ICMP burst
- burst results carry enough information for later status and metrics work
- zero-success bursts report full loss without inventing a latency value
- the normal verification sequence passes

### Day 3

Goal: build the full dual-zone probe engine, cycle snapshot, and
concurrency-safe cache.

#### Why This Comes Here

Once one burst works, the next smallest slice is one complete ticker cycle that
probes gateway, local targets, and remote targets, then publishes a stable
snapshot for other packages to consume.

#### In Scope

- implement the engine loop in `internal/probe`
- run gateway, local, and remote targets concurrently during one cycle
- serialize cycles so a slow cycle cannot overlap the next one
- store the latest complete snapshot in a thread-safe cache
- calculate the remote composite latency for the cycle
- honor `outlier_rejection` exactly as defined in the decision table above
- add tests around cycle assembly, caching, and cancellation behavior

#### Out of Scope

- no truth-table evaluation yet
- no Prometheus collector yet
- no HTTP server yet

#### Ordered Checklist

1. Define the cycle snapshot.
   - [ ] Capture cycle timing, gateway result, local target results, remote
         target results, and derived remote composite latency.
   - [ ] Keep the snapshot shape stable enough that status and metrics can read
         it without reaching back into transport details.

2. Implement the engine lifecycle.
   - [ ] Run one cycle immediately on startup.
   - [ ] Continue on the configured ticker interval.
   - [ ] Stop cleanly on context cancellation.

3. Implement cycle fan-out and caching.
   - [ ] Probe all configured targets concurrently.
   - [ ] Publish only complete cycle snapshots.
   - [ ] Make concurrent readers safe without locking the hot path more than
         needed.

4. Implement remote composite latency.
   - [ ] Build it from successful remote target latencies only.
   - [ ] Drop min/max only when outlier rejection is enabled and at least three
         remote latencies exist.
   - [ ] Fall back to a plain mean otherwise.

5. Verify the engine behavior.
   - [ ] Add table-driven tests with a fake burst prober for all-success,
         partial-failure, and all-remote-failure cycles.
   - [ ] Test that immediate startup probing happens before the first full
         ticker interval elapses.
   - [ ] Test that cancellation stops the loop without publishing partial data.

#### Day 3 Acceptance Criteria

- the engine can produce a stable snapshot for one full dual-zone cycle
- later scrapes or status checks can read the most recent complete cycle safely
- outlier rejection behavior is documented in code and covered by tests
- the normal verification sequence passes

### Day 4

Goal: implement truth-table status evaluation and Prometheus metric collection.

#### Why This Comes Here

At this point the code can probe and cache a full cycle. The next coherent slice
is exporter semantics: map that snapshot into the TDD's status code and metric
schema.

#### In Scope

- replace the `internal/status` stub with a real evaluator
- replace the `internal/metrics` stub with a real collector implementation
- expose the exact metric names defined in [TDD.md](./TDD.md)
- register metrics against an exporter-owned `prometheus.Registry`
- add precise tests for truth-table outcomes and collector output

#### Out of Scope

- no HTTP server wiring yet
- no process signal handling yet
- no deployment asset finalization yet

#### Ordered Checklist

1. Implement the truth table.
   - [ ] Return `LOCAL DOWN` when the gateway has zero successful replies in the
         current burst.
   - [ ] Return `INTERNET OUTAGE` when the gateway is reachable and all remote
         targets report full loss.
   - [ ] Return `DEGRADED` when the gateway is reachable, at least one remote is
         reachable, and either any remote has packet loss or the remote
         composite latency exceeds `0.250` seconds.
   - [ ] Return `ONLINE` otherwise.

2. Implement the collector.
   - [ ] Emit `netvitals_latency_seconds{zone,target}` for targets with a
         current-cycle latency.
   - [ ] Emit `netvitals_packet_loss_ratio{zone,target}` for every probed
         target.
   - [ ] Emit `netvitals_composite_latency_seconds` only when a remote
         composite latency exists.
   - [ ] Emit `netvitals_status_code` once per snapshot.

3. Keep collection semantics stable.
   - [ ] Serve the most recent complete cycle on scrape.
   - [ ] Avoid emitting placeholder zeroes that would hide loss or missing data.
   - [ ] Keep label cardinality fixed to the configured targets.

4. Verify exporter semantics.
   - [ ] Add table-driven tests for every truth-table row and degraded threshold
         boundary.
   - [ ] Add collector tests that assert exact metric families and sample
         values.

#### Day 4 Acceptance Criteria

- the status package matches the documented truth table and degraded threshold
- the collector exposes the documented metric names and label sets
- missing latency is handled intentionally rather than as a silent zero
- the normal verification sequence passes

### Day 5

Goal: turn the binary into a long-running exporter with HTTP serving,
structured logging, and graceful shutdown.

#### Why This Comes Here

By Day 4 the exporter semantics exist but are not yet wired into a real process.
Day 5 makes the binary usable without pulling deployment work into the same
change.

#### In Scope

- update `cmd/netvitals/main.go` to build the runtime from config, engine,
  status, and metrics pieces
- serve `/metrics` on the configured bind address and port
- add lightweight `/healthz` and `/readyz` endpoints if they remain thin
- handle `SIGINT` and `SIGTERM`
- stop the probe engine and HTTP server cleanly on shutdown
- switch logging to structured standard-library logging
- add runtime and handler tests

#### Out of Scope

- no packaging or installation targets yet
- no Grafana dashboard or Prometheus deployment finalization yet

#### Ordered Checklist

1. Wire the runtime together.
   - [ ] Load config, construct the probe engine, construct the collector, and
         register everything on a dedicated registry.
   - [ ] Keep `main.go` thin; do not move probe or metrics logic into the
         command package.

2. Expose the HTTP surface.
   - [ ] Serve `/metrics` via `promhttp`.
   - [ ] Add `/healthz` as a liveness endpoint.
   - [ ] Add `/readyz` to indicate whether at least one probe snapshot exists.

3. Implement process lifecycle behavior.
   - [ ] Start probing before the process begins accepting normal steady-state
         scrapes.
   - [ ] Handle `SIGINT` and `SIGTERM`.
   - [ ] Shut down the HTTP server and probe loop cleanly.

4. Add structured logging.
   - [ ] Use `log/slog` with short factual messages.
   - [ ] Log startup configuration, listen address, cycle summaries, and fatal
         runtime errors.
   - [ ] Avoid per-packet logging in the default path.

5. Verify the runtime.
   - [ ] Add `httptest` coverage for `/metrics`, `/healthz`, and `/readyz`.
   - [ ] Add shutdown tests that prove the process stops cleanly on context or
         signal-driven shutdown.

#### Day 5 Acceptance Criteria

- the exporter runs continuously and serves its metrics over HTTP
- runtime lifecycle behavior is clean on startup and shutdown
- health endpoints stay operationally useful without duplicating status logic
- the normal verification sequence passes

### Day 6

Goal: finish packaging and host-level deployment wiring for the exporter.

#### Why This Comes Here

The binary should already work before deployment assets are finalized. Keeping
this phase separate makes it easier to distinguish product behavior from
operator workflow.

#### In Scope

- update `Taskfile.yml` with the smallest useful install and deployment helpers
- finalize the systemd unit and related deployment examples
- document or script capability assignment with `setcap`
- finish the Prometheus scrape configuration for the real exporter path
- make the Linux Docker-to-host scrape path explicit in `docker-compose.yml`
- add or update deployment-oriented docs where the new workflow needs them

#### Out of Scope

- no Alertmanager integration
- no config UI or reload mechanism

#### Ordered Checklist

1. Finalize host deployment guidance.
   - [ ] Document the binary install path, config path, and environment file
         path expected by systemd.
   - [ ] Document or automate `setcap cap_net_raw+ep` for the installed binary.
   - [ ] Keep capability expectations aligned between `Taskfile.yml` and the
         systemd unit.

2. Finalize scrape wiring.
   - [ ] Replace placeholder Prometheus comments with the real scrape target
         guidance for the Arch Linux host path.
   - [ ] Make `docker-compose.yml` usable for a Linux host deployment, including
         any `extra_hosts` or equivalent host-gateway wiring that the compose
         setup needs.

3. Finalize operator docs.
   - [ ] Update `README.md` with a real quickstart for build, run, and deploy.
   - [ ] Add any small example files needed for env-driven binding or systemd
         usage.

4. Verify the packaging slice.
   - [ ] Validate that the documented or scripted install path can run the
         exporter with ICMP privileges.
   - [ ] Keep the deployment helpers small and factual.

#### Day 6 Acceptance Criteria

- the repo shows a concrete path from source checkout to a working host
  deployment
- capability handling is documented and matches the systemd security model
- Prometheus can scrape the host exporter from the provided stack setup
- the normal verification sequence passes

### Day 7

Goal: complete the visualization assets, long-term recording rules, and final
TDD-alignment review.

#### Why This Is Last

Dashboards and recording rules should be built on top of stable metric names and
runtime behavior. Leaving them until the end avoids churn from upstream metric
changes.

#### In Scope

- finalize Prometheus recording rules for long-term retention
- complete Grafana provisioning with a starter dashboard that reflects the TDD
- review the repository against [TDD.md](./TDD.md) and capture any intentional
  deviations explicitly
- add final documentation or smoke-test notes needed to operate the complete
  exporter

#### Out of Scope

- alert routing or Alertmanager rules
- any post-TDD features from Section 8 of [TDD.md](./TDD.md)

#### Ordered Checklist

1. Finalize recording rules.
   - [ ] Confirm `netvitals:latency:1h_avg` matches the implemented composite
         latency metric.
   - [ ] Confirm `netvitals:availability:1d_ratio` matches the implemented
         status code semantics.

2. Finalize Grafana provisioning.
   - [ ] Provision the Prometheus datasource.
   - [ ] Add a starter dashboard for status code, per-target latency, packet
         loss, and long-term trend panels.

3. Perform the TDD-complete review.
   - [ ] Compare the final implementation to every active requirement in
         [TDD.md](./TDD.md).
   - [ ] Record any small follow-up gaps in docs instead of silently carrying
         them into later work.

4. Verify the final repository state.
   - [ ] Run the normal verification sequence.
   - [ ] Perform a manual smoke run for the exporter plus Prometheus and
         Grafana stack.

#### Day 7 Acceptance Criteria

- recording rules and dashboards align with the exporter's real metrics
- the repository can be demonstrated end-to-end against the documented stack
- the remaining backlog is only the explicitly deferred work from Section 8 of
  [TDD.md](./TDD.md)

## TDD-Complete Exit Criteria

The implementation effort is complete when all of the following are true:

- the binary loads config, starts probing immediately, and continues on the
  configured ticker interval
- each target is measured with a 4-packet ICMP burst bounded by a 5-second
  context deadline
- per-target latency, packet loss, remote composite latency, and status code
  are exposed with the documented metric names
- the status code matches the truth table from [TDD.md](./TDD.md), including the
  `0.250` second degraded threshold
- `/metrics` is served over HTTP on the configured bind address and port
- process shutdown is clean under `SIGINT` and `SIGTERM`
- the systemd, Prometheus, and Grafana assets are usable for the documented
  host deployment model
- all remaining work is clearly outside the TDD-complete path and documented as
  future follow-up

## Likely Follow-Up After This Plan

If the Day 2 through Day 7 work completes cleanly, the next backlog items should
come only from the deferred list in Section 8 of [TDD.md](./TDD.md):

- Alertmanager integration
- a web UI for config and live reload behavior

## Day 7 TDD-Complete Closeout

Day 7 finalized the visualization assets and recording rules and closed out the
implementation effort against [TDD.md](./TDD.md). The remaining log captures
the review so later phases do not have to re-derive what is intentional.

### TDD requirement coverage

| TDD reference | Status | Implementation |
| :------------ | :----- | :------------- |
| §2.1 Internal ticker, dual-zone probing, IP-only targets, 5 s context | Met | [`internal/probe`](../internal/probe) |
| §2.2 `netvitals_latency_seconds` / `netvitals_packet_loss_ratio` / `netvitals_composite_latency_seconds` / `netvitals_status_code` | Met | [`internal/metrics/collector.go`](../internal/metrics/collector.go) |
| §4 Env-driven bind + YAML config (`interval`, zones, `outlier_rejection`) | Met | [`internal/config`](../internal/config), [`configs/config.example.yaml`](../configs/config.example.yaml) |
| §5.1 Push-button host install + compose viz stack | Met | [`Taskfile.yml`](../Taskfile.yml), `deploy/systemd` (since removed), [`docker-compose.yml`](../docker-compose.yml) |
| §5.2 Recording rules `netvitals:latency:1h_avg`, `netvitals:availability:1d_ratio` | Met | [`deploy/prometheus/rules/netvitals.yml`](../deploy/prometheus/rules/netvitals.yml) |
| §6 Collector reads most-recent cycle; thread-safe cache; `setcap` + `CapabilityBoundingSet` | Met | [`internal/probe`](../internal/probe), [`internal/metrics/collector.go`](../internal/metrics/collector.go), `deploy/systemd/netvitals.service` (since removed) |
| §7 Truth table including 0.250 s degraded threshold | Met | [`internal/status/status.go`](../internal/status/status.go) |

### Intentional deviations / additions beyond TDD

These are the small shape decisions made during implementation that go beyond
the strict text of [TDD.md](./TDD.md). They are recorded here so the deferred
work in Section 8 can be planned against the real surface.

- Explicit `gateway` field in config rather than inferring local status from
  `zones.local[0]`. Gateway reachability feeds the truth table; other
  `zones.local` targets stay diagnostic. See
  [Cross-Cutting Decisions To Lock In](#cross-cutting-decisions-to-lock-in).
- `/healthz` and `/readyz` endpoints alongside `/metrics`. They do not replace
  the status metric and exist for systemd / load-balancer style probes.
- "No synthetic zero" semantics. `netvitals_latency_seconds` and
  `netvitals_composite_latency_seconds` are absent rather than `0` when no
  packets succeeded; dashboards and recording rules cooperate with this via
  `spanNulls: false`, `noValue` strings, and `avg_over_time` (which simply
  skips absent points).
- Standard-library structured logging (`log/slog`) instead of an opinionated
  logging library.

### Things deliberately left for later phases

These remain out of scope and should only be revisited when explicitly
requested:

- Alertmanager integration (TDD §8).
- Web UI for live config reload (TDD §8).
- DNS-resolved targets, multi-arch / packaged release artifacts, IPv6 probing,
  and observability beyond `/metrics` + `/readyz` + `slog`.
