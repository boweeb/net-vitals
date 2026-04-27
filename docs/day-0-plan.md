# NetVitals Day 0 Plan

This planning note aligns NetVitals with the repository's definitions of **Day 0** and **Day 1**. The earlier version of this document described a working vertical slice; under the clarified terminology, that is too large for Day 0. Day 0 is scaffolding only. Day 1 is where the first real application task begins.

## Terminology Alignment

- `docs/day-0.md` should be the execution checklist for repository scaffolding.
- `docs/day-1.md` should be the kickoff note for the first implementation task plus the follow-up process review.
- This file remains the planning source that explains what those two docs should contain and how the work should be split.

## Day 0 Goal

Create the shape of the project so the repository is ready for implementation work:

- the directory layout exists
- the main support files exist
- proactive `AGENTS.md` guidance exists
- application code compiles as a thin skeleton
- infrastructure files exist as high-level placeholders
- expected workflow commands exist and run without error

No business logic is required on Day 0. That means no real probing, no metrics computation, no status truth-table logic, and no end-to-end exporter behavior yet.

## Day 0 Scope

### In Scope

- planning docs for Day 0 and Day 1
- root support files such as `README.md`, `.editorconfig`, `.gitignore`, `Taskfile.yml`, and `go.mod`
- proactive `AGENTS.md` files where agent guidance will help future work
- repository directory structure and stub files
- minimal Go entrypoint and package skeletons that compile
- high-level declarative infrastructure files such as `docker-compose.yml`, Prometheus config, Grafana provisioning scaffolds, and systemd unit files
- workflow commands that exist and complete successfully even if they only exercise the skeleton

### Out of Scope

- ICMP implementation
- Prometheus collector behavior
- status-code evaluation
- packet-loss calculation
- trimmed-mean logic
- real Grafana dashboards beyond starter placeholders
- operational hardening and production verification

## Expected Day 0 Layout

The Day 0 scaffold should create the following shape, with stub files where appropriate:

```text
AGENTS.md
README.md
.editorconfig
.gitignore
Taskfile.yml
go.mod
docker-compose.yml
cmd/netvitals/main.go
internal/config/config.go
internal/probe/engine.go
internal/metrics/collector.go
internal/status/status.go
configs/config.example.yaml
deploy/systemd/netvitals.service
deploy/prometheus/prometheus.yml
deploy/prometheus/rules/netvitals.yml
deploy/grafana/provisioning/
docs/TDD.md
docs/day-0.md
docs/day-1.md
docs/day-0-plan.md
```

Additional scoped `AGENTS.md` files should be added only where the local rules genuinely differ from the repo-wide guidance. The likely candidates are `docs/` and `deploy/`, but only if those directories need instructions that would be noisy at the root.

## Ordered Day 0 Plan

1. Split execution docs by phase.
   - Create `docs/day-0.md` as the actionable Day 0 checklist.
   - Create `docs/day-1.md` as the Day 1 kickoff target and retrospective prompt.
   - Keep `docs/day-0-plan.md` as the higher-level planning and terminology document.

2. Add proactive agent guidance.
   - Create a root `AGENTS.md` that explains repo layout, preferred commands, and the intended Day 0 to Day 1 workflow.
   - Add narrower `AGENTS.md` files under `docs/` or `deploy/` only if those folders need different conventions.

3. Bootstrap repository support files.
   - Initialize `go.mod` as `github.com/boweeb/net-vitals`.
   - Add `README.md` with a short project summary and the expected commands.
   - Add `.editorconfig` and `.gitignore`.
   - Add `Taskfile.yml` with at least `build`, `test`, `lint`, and `run` targets. Extra targets such as `stack-up` and `stack-down` are fine if they remain lightweight.

4. Create the compile-ready application skeleton.
   - Add `cmd/netvitals/main.go` with the thinnest possible startup path that compiles.
   - Add stub package files under `internal/` that define the initial package boundaries without implementing business logic.
   - Prefer placeholder types, interfaces, and TODO markers over speculative abstractions.

5. Create high-level configuration and infrastructure files.
   - Add `configs/config.example.yaml` with the agreed config shape and representative placeholder values.
   - Add `docker-compose.yml` with the high-level services expected for Prometheus and Grafana.
   - Add starter Prometheus, Grafana, and systemd files with enough structure to show intent, but avoid detailed operational wiring.

6. Wire workflow commands so they do not error.
   - `task build` should call into a compile path such as `go build ./...`.
   - `task test` should exist and run cleanly, even if there are no tests yet.
   - `task lint` should exist and return success using lightweight tooling available in a fresh environment.
   - `task run` should start the stub application or emit a controlled placeholder message, not crash because the scaffold is incomplete.

7. Document what moves to Day 1.
   - Make it explicit that probing, metrics, status logic, and stack behavior are not part of Day 0.
   - Identify the first implementation task so Day 1 starts with a narrow target instead of another planning pass.

## Locked Decisions For Day 0 And Beyond

These decisions are accepted and should shape the scaffold now, even though most of their actual behavior will not be implemented until Day 1 or later:

- Go module path: `github.com/boweeb/net-vitals`.
- Config contract: include an explicit `gateway` IP instead of inferring it from `zones.local` ordering.
- Initial remote anycast IPs for examples and future defaults: `1.1.1.1`, `8.8.8.8`, `9.9.9.9`, and `208.67.222.222`.
- High-latency degraded threshold for later implementation: remote composite latency above `0.250` seconds when at least one remote is still reachable.
- Packet loss model for later implementation: a 4-packet burst inside one ticker cycle, with `netvitals_packet_loss_ratio` reported as `lost / 4`.
- Grafana direction: automatic provisioning on Day 0 scaffolding, starting with one Prometheus datasource and one starter dashboard placeholder.

## Recommended Day 1 First Task

Day 1 should complete exactly one application-code task: implement configuration loading and startup validation.

That first task should cover:

- reading `config.yaml`
- reading `NETVITALS_BIND_ADDR` and `NETVITALS_PORT`
- supporting `interval`, `gateway`, `zones.local`, `zones.remote`, and `outlier_rejection`
- validating that `gateway` and remote targets are IP literals
- wiring the validated config into the stub startup path

This is the best first slice because it locks the external contract early without requiring the probe engine or metrics logic to exist yet.

## Day 1 Review Prompt

After the first implementation task is complete, Day 1 should explicitly review the development experience:

- Does `docs/` need more guidance or examples?
- Does `README.md` need a clearer quickstart?
- Does `AGENTS.md` need sharper instructions for future AI assistance?
- Does `Taskfile.yml` need more helpers or better defaults?
- Is there an obvious script worth adding for repetitive setup or verification?

## Updated Day 0 Exit Criteria

Day 0 is complete when all of the following are true:

- the expected repository layout exists
- the root support files exist
- the necessary `AGENTS.md` guidance exists
- `docs/day-0.md` and `docs/day-1.md` exist and reflect the intended split
- `task build`, `task test`, and `task lint` all exist and run without error
- `go build ./...` runs without error against the stub application
- `task run` behaves predictably against the skeleton
- the remaining work is clearly framed as Day 1+ implementation rather than hidden inside Day 0
