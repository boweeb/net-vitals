# NetVitals — Agent Guidance

This file gives repo-wide guidance for AI agents working on NetVitals.

## Project Snapshot

NetVitals is a Prometheus exporter written in Go that performs dual-zone ICMP
probing (Local LAN gateway + Remote Anycast endpoints) and exposes metrics
plus a status code derived from a documented truth table. See [docs/TDD.md](./docs/TDD.md)
for the full design.

- Go module path: `github.com/boweeb/net-vitals`
- Target platform: bare-metal Arch Linux (x86_64), but builds anywhere Go does.
- Runtime model: single static binary scraped by Prometheus; visualized via Grafana.

## Phased Workflow

The repository is being built in explicit phases using "Day-N" terminology to represent phases.
(For example, "day 1", "day 2", "day 3", etc.)

See [docs/PLAN.md](./docs/PLAN.md) for implementation plan.

When unsure whether a change belongs in the current phase, prefer doing less
and leave a TODO marker that names the future phase.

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

Add new directories only when the existing layout cannot host the change.

## Preferred Commands

Use the Taskfile rather than ad-hoc commands when possible.

- `task build`  — `go build ./...`
- `task test`   — `go test ./...`
- `task format` (alias `task fmt`) — `gofmt -w .`
- `task lint`   — `gofmt -l` + `go vet`
- `task run`    — run the stub binary against `configs/config.example.yaml`
- `go build ./...` — sanity check that the skeleton still compiles

## Conventions

- Keep stubs minimal; do not introduce speculative abstractions.
- Validate inputs at boundaries (config loading, env vars). Trust internal calls.
- Targets in config must be IP literals. DNS lookups during outages are forbidden.
- Comments and log messages should be short and factual.

## Locked Decisions (Reflect, Do Not Re-Litigate)

- Go module path: `github.com/boweeb/net-vitals`.
- Config carries an explicit `gateway` IP (not inferred from `zones.local`).
- Example remote anycast IPs: `1.1.1.1`, `8.8.8.8`, `9.9.9.9`, `208.67.222.222`.
- Future degraded latency threshold: `0.250` seconds.
- Future packet-loss model: 4-packet burst per ticker cycle.
- Grafana is scaffolded for automatic provisioning.
