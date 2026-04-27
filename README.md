# NetVitals

NetVitals is a Prometheus exporter that performs dual-zone ICMP probing — a
Local LAN gateway plus a pool of Remote Anycast endpoints — and exposes a
status code derived from a documented truth table.

**Day 1** is complete: the binary loads and validates `config.yaml`, applies
environment overrides for the HTTP bind, and fails fast on bad input. Probing,
metrics, status evaluation, and the HTTP server itself are still deferred.
See [docs/day-0.md](./docs/day-0.md) and [docs/day-1.md](./docs/day-1.md) for
the active plan, and [docs/TDD.md](./docs/TDD.md) for the design.

## Quickstart

```sh
# Build the stub binary.
task build

# Run unit tests.
task test

# Format Go sources (alias: task fmt).
task format

# Lint with gofmt + go vet.
task lint

# Run the stub against the example config.
task run
```

You can also use the underlying Go tooling directly:

```sh
go build ./...
go test ./...
go vet ./...
```

## Layout

```text
cmd/netvitals/        # main entrypoint
internal/config/      # config types, loading, validation
internal/probe/       # ICMP probe engine and ticker loop
internal/metrics/     # prometheus.Collector implementation
internal/status/      # status truth-table evaluation
configs/              # example configuration
deploy/               # systemd, prometheus, grafana scaffolding
docs/                 # planning and design docs
```

## Configuration

See [configs/config.example.yaml](./configs/config.example.yaml) for the shape
of the configuration file. The exporter binds via the environment variables
`NETVITALS_BIND_ADDR` and `NETVITALS_PORT`. All probe targets must be IP
literals — DNS lookups during outages are not allowed.

## Status

Day 0 is scaffolding only. Day 1 implements configuration loading and startup
validation as the first real application task.
