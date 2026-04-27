# NetVitals — Agent Guidance

This file gives repo-wide guidance for AI agents working on NetVitals.
Keep changes small, focused, and aligned with the Day 0 / Day 1 plan in [docs/](./docs/).

## Project Snapshot

NetVitals is a Prometheus exporter written in Go that performs dual-zone ICMP
probing (Local LAN gateway + Remote Anycast endpoints) and exposes metrics
plus a status code derived from a documented truth table. See [docs/TDD.md](./docs/TDD.md)
for the full design.

- Go module path: `github.com/boweeb/net-vitals`
- Target platform: bare-metal Arch Linux (x86_64), but builds anywhere Go does.
- Runtime model: single static binary scraped by Prometheus; visualized via Grafana.

## Phased Workflow

The repository is being built in explicit phases. Stay inside the current phase
unless the user redirects you.

- **Day 0 — scaffolding only.** Repository shape, support files, compile-ready
  stubs, and high-level declarative infra. No business logic. See [docs/day-0.md](./docs/day-0.md).
- **Day 1 — kickoff.** Exactly one application-code task: configuration loading
  and startup validation. See [docs/day-1.md](./docs/day-1.md).
- **Day 0 plan rationale.** See [docs/day-0-plan.md](./docs/day-0-plan.md).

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
- `task lint`   — `gofmt` + `go vet`
- `task run`    — run the stub binary against `configs/config.example.yaml`
- `go build ./...` — sanity check that the skeleton still compiles

## Conventions

- Use repo-relative markdown links inside `docs/` (e.g. `[day-1.md](./day-1.md)`).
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

## Definition of Done

When wrapping up a task, run `~/.config/agents/skills/definition-of-done/scripts/verify.sh`
and summarize which checks were applicable, passed, or skipped. Skipping is fine
when a target legitimately does not exist yet — say so explicitly.
