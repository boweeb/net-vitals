# NetVitals

NetVitals is a Prometheus exporter that performs dual-zone ICMP probing — a
Local LAN gateway plus a pool of Remote Anycast endpoints — and exposes a
status code derived from a documented truth table. See
[docs/TDD.md](./docs/TDD.md) for the design and
[docs/PLAN.md](./docs/PLAN.md) for the day-by-day implementation plan.

## Quickstart

```sh
# Compile the binary.
task build

# Run unit tests.
task test

# Format Go sources (alias: task fmt).
task format

# Lint with gofmt + go vet.
task lint

# Run against the example config.
task run
```

## Configuration

See [configs/config.example.yaml](./configs/config.example.yaml) for the shape
of the configuration file. The exporter binds via the environment variables
`NETVITALS_BIND_ADDR` (default `0.0.0.0`) and `NETVITALS_PORT` (default
`9876`). All probe targets must be IP literals — DNS lookups during outages
are not allowed.

The exporter exposes three HTTP endpoints:

- `GET /metrics` — Prometheus exposition.
- `GET /healthz` — liveness; always 200 once the process is running.
- `GET /readyz` — readiness; 200 once the first probe cycle has published.

## Deployment

> [!NOTE]
> Deployment is moving to a container image in the compose stack; see
> [plan 2](./docs/plan-2-container-first-docs.md) and
> [plan 3](./docs/plan-3-container-packaging.md). The native instructions below
> apply until plan 3 lands.

NetVitals runs natively under systemd on the target host. The visualization
stack (Prometheus + Grafana) runs from `docker-compose.yml` and reaches the
exporter over the host network.

### Install on the host

```sh
# Build, install, and apply cap_net_raw to the installed binary.
task install

# Enable and start the service.
sudo systemctl enable --now netvitals

# Confirm it is up.
systemctl status netvitals
curl -s http://localhost:9876/readyz
```

`task install` performs these steps:

1. Creates the `netvitals` system user and group if missing.
2. Installs the binary at `/usr/local/bin/netvitals` and applies
   `cap_net_raw+ep` (no longer required; see the capability model below).
3. Seeds `/etc/netvitals/config.yaml` from the example config and
   `/etc/netvitals/netvitals.env` from the example env file (existing files
   are preserved).
4. Installs the systemd unit at `/etc/systemd/system/netvitals.service` and
   reloads systemd.

To remove the service:

```sh
task uninstall
```

Uninstall stops and disables the unit, removes the binary and unit file,
and reloads systemd. The `/etc/netvitals` config tree is preserved on
purpose so an upgrade path does not drop operator state.

### Capability model

The exporter needs no capabilities. It probes with unprivileged ICMP datagram
sockets, which requires the `net.ipv4.ping_group_range` sysctl to include a GID
of the service user (the Arch default allows all groups).

`CAP_NET_RAW` is unused but still granted by the install tooling and the unit at
[deploy/systemd/netvitals.service](./deploy/systemd/netvitals.service):

- File capability on the binary: `setcap cap_net_raw+ep` applied by
  `task install` (or `task setcap` for an in-place dev binary).
- Systemd directives: `CapabilityBoundingSet=CAP_NET_RAW`,
  `AmbientCapabilities=CAP_NET_RAW`, plus `NoNewPrivileges=true` and the
  hardening directives documented in the unit file.

### Visualization stack

```sh
docker compose up -d prometheus grafana
```

Prometheus listens on `:9090`, Grafana on `:3000`. The compose file maps
`host.docker.internal` to `host-gateway` so
[deploy/prometheus/prometheus.yml](./deploy/prometheus/prometheus.yml) can
scrape the host-resident exporter at `host.docker.internal:9876` on Linux,
macOS, and Windows. Update the target if you change `NETVITALS_PORT`.

Long-term recording rules live in
[deploy/prometheus/rules/](./deploy/prometheus/rules/) and the starter
Grafana dashboard is provisioned from
[deploy/grafana/provisioning/dashboards/](./deploy/grafana/provisioning/dashboards/).

## Layout

```text
cmd/netvitals/        # main entrypoint
internal/config/      # config types, loading, validation
internal/probe/       # ICMP probe engine and ticker loop
internal/metrics/     # prometheus.Collector implementation
internal/status/      # status truth-table evaluation
internal/server/      # HTTP handler (/metrics, /healthz, /readyz)
configs/              # example configuration
deploy/               # systemd unit, prometheus and grafana scaffolding
docs/                 # planning and design docs
```
