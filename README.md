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

# Lint with golangci-lint v2 (includes gofmt and go vet checks).
task lint

# Run against the example config.
task run
```

See [CONTRIBUTING.md](./CONTRIBUTING.md) for how changes are landed and released, and [SECURITY.md](./SECURITY.md) for reporting vulnerabilities.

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

NetVitals runs as a distroless container alongside Prometheus and Grafana, all from [docker-compose.yml](./docker-compose.yml).

### Host requirement

The exporter probes with unprivileged ICMP datagram sockets and needs no capabilities.
The host's `net.ipv4.ping_group_range` must include the container's GID, `65532`.
The Arch default allows all groups.

```sh
sysctl net.ipv4.ping_group_range
```

If the range excludes it, every target reports full loss and the exporter logs an error naming the sysctl.

### Run the stack

If this host still runs the old native systemd service, it holds the exporter's port.
Follow the [migration steps](./docs/plan-3-container-packaging.md#migration-on-existing-hosts) instead, which stop it before starting the container.

```sh
# Edit the gateway and targets. The file must be readable by UID 65532.
cp configs/config.example.yaml configs/config.yaml

# Set GRAFANA_ADMIN_PASSWORD. Compose refuses to start while it is empty.
cp .env.example .env
$EDITOR .env

docker compose up -d

# Confirm the exporter is probing.
curl -s http://localhost:9876/readyz
```

Until the first stable release is published, the default image does not exist: use a [local build](#images-and-releases).

Prometheus listens on `:9090`, Grafana on `:3000`.
Log in to Grafana as `admin` with the password from `.env`.
Grafana applies that password only when it initializes its data volume; on an existing install, change the password in Grafana.

Prometheus and `/metrics` are unauthenticated, and `/metrics` carries LAN target IPs as labels.
The stack assumes a trusted LAN and is not meant to face the internet.

The exporter uses host networking, so `/metrics` is exposed on every host interface by default.
Set `NETVITALS_BIND_ADDR` to narrow that; the address must remain reachable from the Prometheus container, which scrapes `host.docker.internal:9876`, so `127.0.0.1` will not work.

Long-term recording rules live in [deploy/prometheus/rules/](./deploy/prometheus/rules/) and the starter Grafana dashboard is provisioned from [deploy/grafana/provisioning/dashboards/](./deploy/grafana/provisioning/dashboards/).

### Images and releases

Releases are cut with `task release -- vX.Y.Z` (see [CONTRIBUTING.md](./CONTRIBUTING.md#release)).
The `v*` tag it creates runs the [release workflow](./.github/workflows/release.yml), which publishes `ghcr.io/boweeb/net-vitals` with the version and `latest` tags (prereleases get only the version tag).
GHCR may create the package as private; after the first release, make it public in the package settings or `docker login ghcr.io` before pulling.

To run a local build instead of a published image (needs goreleaser, syft, and Docker):

```sh
task release:snapshot
NETVITALS_IMAGE=netvitals:dev docker compose up -d
```

## Layout

```text
cmd/netvitals/        # main entrypoint
internal/config/      # config types, loading, validation
internal/probe/       # ICMP probe engine and ticker loop
internal/metrics/     # prometheus.Collector implementation
internal/status/      # status truth-table evaluation
internal/server/      # HTTP handler (/metrics, /healthz, /readyz)
configs/              # example configuration
deploy/               # prometheus and grafana scaffolding
docs/                 # planning and design docs
```
