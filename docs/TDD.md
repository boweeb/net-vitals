# Technical Design Document: "NetVitals" Internet Uptime Exporter


## 1. Executive Summary

**NetVitals** is a specialized Prometheus Exporter written in Go, deployed as a container image on **Arch Linux (x86_64)** hosts. It performs high-reliability, dual-zone ICMP probing (Local LAN and Remote WAN) and exposes these metrics for scraping. The project provides a complete environment as a Docker Compose stack: the exporter alongside Prometheus and Grafana for "push-button" visualization.


## 2. Core Requirements


### 2.1 Dual-Zone Monitoring (The "Probe Engine")

- **Internal Ticker:** A Go-based internal `time.Ticker` (default 30s) ensures consistent probing intervals.
- **Zone A (Local):** Concurrent pings to internal infrastructure (Gateway, APs, Switches).
- **Zone B (Remote):** Concurrent pings to a pool of public Anycast endpoints. **Mandatory:** Targets must be defined by IP address to avoid DNS-lookup dependencies during outages.
- **ICMP Implementation:** Using `golang.org/x/net/icmp` with a strict **5-second context timeout** per probe to prevent overlapping cycles.
- **Pacing:** Echo requests are scheduled at least 10 ms apart across all targets. Requests sent together are delayed on the path, which inflates RTT (see [latency-inflation.md](./latency-inflation.md)). Config is limited to 25 targets, the gateway included, to bound the send schedule.


### 2.2 Metrics & Logic (Prometheus Schema)

- `netvitals_latency_seconds`: Gauge labeled by `zone` and `target`. Unloaded path RTT: the mean of the replies to paced requests.
- `netvitals_packet_loss_ratio`: Gauge (0.0 to 1.0) representing loss in the current window.
- `netvitals_composite_latency_seconds`: Calculated **Trimmed Mean** (dropping min/max) for the Remote Zone.
- `netvitals_status_code`: Enum gauge:
    - `0`: **ONLINE** (Gateway OK, Remotes OK)
    - `1`: **DEGRADED** (High latency or partial remote loss)
    - `2`: **LOCAL DOWN** (Gateway unreachable)
    - `3`: **INTERNET OUTAGE** (Gateway OK, All Remotes fail)


## 3. Platform & Tech Stack (Arch Linux x86_64)

| Component          | Recommendation         | Reasoning                                                          |
| :----------------- | :--------------------- | :----------------------------------------------------------------- |
| **Logic/Prober**   | Go (Golang)            | Native performance on Arch; single static binary.                  |
| **Task Runner**    | **Taskfile (go-task)** | Modern YAML-based build tool; replaces Makefile.                   |
| **Runtime**        | **Docker Compose**     | Distroless container, in the same stack as Prometheus and Grafana. |
| **Release**        | goreleaser + ko        | Static binary and distroless image, with no Dockerfile.            |
| **TSDB**           | Prometheus             | Docker-based; handles all time-series logic.                       |
| **Frontend**       | Grafana                | Docker-based; robust visualization.                                |
| **Privilege Mgmt** | None required          | Unprivileged ICMP datagram sockets; host `ping_group_range` must include the process GID. |


## 4. Configuration Strategy

- **Environment Variables:** Used for service binding (`NETVITALS_BIND_ADDR`, `NETVITALS_PORT`).
- **YAML Configuration (`config.yaml`):** * `interval`: Duration (e.g., `30s`).
    - `zones`: Nested list of `local` and `remote` IPs.
    - `outlier_rejection`: Boolean to toggle Trimmed Mean logic.


## 5. Deployment & Data Robustness


### 5.1 Push-Button Deployment

- **Exporter:** Built as a distroless (`static:nonroot`) container image and run with host networking.
- **Stack:** `docker-compose.yml` orchestrates the exporter, Prometheus, and Grafana.

#### Why container-first

The original bare-metal directive was a simplification, and the native service existed mostly to contain the privilege that raw ICMP sockets required.
The prober now uses unprivileged ICMP datagram sockets, so the container can run fully locked down (see §6), and the hardening of a native service unit would mostly duplicate what the container runtime provides.
Prometheus and Grafana already run under Compose, so the exporter joins them.
Native packaging is retired rather than maintained as a second deployment contract.

#### Why host networking

- The exporter should measure the host's real network path. Bridge mode adds a veth hop and NAT/conntrack translation to every probe; the overhead is small, but a measurement tool should not sit behind translation it does not need. Bridge mode is rejected for fidelity, not feasibility.
- Prometheus scrapes the exporter at `host.docker.internal:<port>`.
- Port mappings do not apply, so `NETVITALS_BIND_ADDR` alone decides where `/metrics` is exposed. The default `0.0.0.0` exposes it on every host interface. A narrower address must still be reachable from the Prometheus container: `host.docker.internal` resolves to a host gateway address, so binding only to `127.0.0.1` would break the scrape.

#### Host requirement: `ping_group_range`

Datagram ICMP sockets require the process's GID to fall within the `net.ipv4.ping_group_range` sysctl, which under host networking is read from the host's network namespace.
Arch's systemd defaults it to `0 2147483647`, which covers distroless nonroot (GID 65532).
If the range excludes the process, the exporter keeps running but cannot send probes: every target reports full loss (so the status reads LOCAL DOWN), and each cycle logs an error naming the sysctl and the GID.

#### Distribution scope

NetVitals is not intended for wide distribution.
The supported target is a container image deployed across the author's personal machines, which are amd64 Arch Linux.
No effort goes into supporting special environments beyond that.
Release builds also cover `arm64` and `darwin`; see [plan 4](./plan-4-repo-configuration.md#d8-build-targets-accepted).


### 5.2 Long-term Retention (Recording Rules)

To support the "1 Year" view without lagging the UI, the Prometheus deployment will include **Recording Rules**:

- `netvitals:latency:1h_avg`: Aggregates 30s probes into 1-hour buckets for long-term historical trends.
- `netvitals:availability:1d_ratio`: Calculates daily uptime percentages.


## 6. Implementation Detail: Go Architecture

1. **The Collector:** Implements `prometheus.Collector`. It serves the results of the _most recent_ internal ticker cycle upon scrape.
2. **The Prober:** Uses `sync.WaitGroup` to probe all targets concurrently, with one shared pacer spacing their sends. Results are cached in a thread-safe `atomic.Value` or Mutex-protected struct.
3. **Security:** The exporter needs no privileges beyond a host `net.ipv4.ping_group_range` that includes its GID (see §5.1). The container runs as a non-root user, with all capabilities dropped, a read-only root filesystem, and `no-new-privileges`.


## 7. Diagnostic Logic (The "Truth Table")

| Gateway Status | Remote Status | Result Code | Status Text         |
| :------------- | :------------ | :---------- | :------------------ |
| Reachable      | All Reachable | 0           | **ONLINE**          |
| Reachable      | Partial Fail  | 1           | **DEGRADED**        |
| Unreachable    | N/A           | 2           | **LOCAL DOWN**      |
| Reachable      | 0% Reachable  | 3           | **INTERNET OUTAGE** |


## 8. Future Phases (Deferred)

- **Alerting:** Prometheus Alertmanager integration.
- **Web UI for Config:** Live-reloading configuration dashboard.
