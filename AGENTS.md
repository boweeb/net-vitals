# NetVitals — Agent Guidance

This file gives repo-wide guidance for AI agents working on NetVitals.

## Project Snapshot

NetVitals is a Prometheus exporter written in Go that performs dual-zone ICMP
probing (Local LAN gateway + Remote Anycast endpoints) and exposes metrics
plus a status code derived from a documented truth table. See [docs/TDD.md](./docs/TDD.md)
for the full design.

- Target platform: bare-metal Arch Linux (x86_64), but builds anywhere Go does.
- Runtime model: single static binary scraped by Prometheus; visualized via Grafana.

## Implementation Plan

The MVP build-out followed an explicit phased plan in
[docs/PLAN.md](./docs/PLAN.md), which still serves as the historical record
and the deferred-work backlog. Source files no longer reference the build
phases; new work should describe behavior directly rather than attaching
itself to a phase label.

## Conventions

- Add new directories only when the existing layout cannot host the change.
- Use the Taskfile rather than ad-hoc commands when possible.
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
