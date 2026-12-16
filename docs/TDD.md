# Technical Design Document: "NetVitals" Internet Uptime Exporter


## 1. Executive Summary

**NetVitals** is a specialized Prometheus Exporter written in Go, optimized for bare-metal **Arch Linux (x86_64)**. It performs high-reliability, dual-zone ICMP probing (Local LAN and Remote WAN) and exposes these metrics for scraping. The project provides a complete environment including a native systemd service for the exporter and a Docker-based Prometheus/Grafana stack for "push-button" visualization.


## 2. Core Requirements


### 2.1 Dual-Zone Monitoring (The "Probe Engine")

- **Internal Ticker:** A Go-based internal `time.Ticker` (default 30s) ensures consistent probing intervals.
- **Zone A (Local):** Concurrent pings to internal infrastructure (Gateway, APs, Switches).
- **Zone B (Remote):** Concurrent pings to a pool of public Anycast endpoints. **Mandatory:** Targets must be defined by IP address to avoid DNS-lookup dependencies during outages.
- **ICMP Implementation:** Using `golang.org/x/net/icmp` with a strict **5-second context timeout** per probe to prevent overlapping cycles.


### 2.2 Metrics & Logic (Prometheus Schema)

- `netvitals_latency_seconds`: Gauge labeled by `zone` and `target`.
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
| **Service Mgr**    | **systemd**            | Native Arch service management; handles `User` logic.              |
| **TSDB**           | Prometheus             | Docker-based; handles all time-series logic.                       |
| **Frontend**       | Grafana                | Docker-based; robust visualization.                                |
| **Privilege Mgmt** | None required          | Unprivileged ICMP datagram sockets, gated by `ping_group_range`.   |


## 4. Configuration Strategy

- **Environment Variables:** Used for service binding (`NETVITALS_BIND_ADDR`, `NETVITALS_PORT`).
- **YAML Configuration (`config.yaml`):** * `interval`: Duration (e.g., `30s`).
    - `zones`: Nested list of `local` and `remote` IPs.
    - `outlier_rejection`: Boolean to toggle Trimmed Mean logic.


## 5. Deployment & Data Robustness


### 5.1 Push-Button Deployment

- **Exporter:** Built and installed via `task`. A systemd unit is generated to run the binary as a dedicated `netvitals` user.
- **Stack:** `docker-compose.yml` orchestrates Prometheus/Grafana.


### 5.2 Long-term Retention (Recording Rules)

To support the "1 Year" view without lagging the UI, the Prometheus deployment will include **Recording Rules**:

- `netvitals:latency:1h_avg`: Aggregates 30s probes into 1-hour buckets for long-term historical trends.
- `netvitals:availability:1d_ratio`: Calculates daily uptime percentages.


## 6. Implementation Detail: Go Architecture

1. **The Collector:** Implements `prometheus.Collector`. It serves the results of the _most recent_ internal ticker cycle upon scrape.
2. **The Prober:** Uses `sync.WaitGroup` to fire all pings in parallel. Results are cached in a thread-safe `atomic.Value` or Mutex-protected struct.
3. **Security:** The prober uses unprivileged ICMP datagram sockets and needs no capabilities; the host's `net.ipv4.ping_group_range` must include the process GID. The Taskfile and systemd unit still grant `CAP_NET_RAW`, which is unused.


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
