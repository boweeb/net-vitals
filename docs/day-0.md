# NetVitals Day 0

Day 0 is for **basic scaffolding** only. The goal is to leave the repository with the correct shape, the right support files, and a compile-ready skeleton that future work can safely build on.

See [day-0-plan.md](./day-0-plan.md) for the rationale behind this checklist.

## Objective

Complete repository scaffolding so implementation can begin on Day 1 without another planning pass.

## Non-Goals

- no ICMP probing logic
- no Prometheus collector behavior
- no status-code evaluation
- no packet-loss or trimmed-mean implementation
- no real system integration beyond placeholders that show intent

## Locked Decisions

- Go module path: `github.com/boweeb/net-vitals`
- config includes an explicit `gateway` IP
- example remote anycast IPs: `1.1.1.1`, `8.8.8.8`, `9.9.9.9`, `208.67.222.222`
- future high-latency degraded threshold: `0.250` seconds
- future packet-loss model: 4-packet burst per ticker cycle
- Grafana should be scaffolded for automatic provisioning

## Execution Checklist

1. Planning docs
   - [ ] Keep [day-0-plan.md](./day-0-plan.md) aligned with repository terminology.
   - [ ] Create or refine this file as the actionable Day 0 checklist.
   - [ ] Create [day-1.md](./day-1.md) for the kickoff task.

2. Agent guidance
   - [ ] Add a root `AGENTS.md` with repo-wide guidance.
   - [ ] Decide whether `docs/AGENTS.md` is needed.
   - [ ] Decide whether `deploy/AGENTS.md` is needed.

3. Repository support files
   - [ ] Add `README.md` with a short project summary and quickstart commands.
   - [ ] Add `.editorconfig`.
   - [ ] Add `.gitignore`.
   - [ ] Add `Taskfile.yml`.
   - [ ] Initialize `go.mod` as `github.com/boweeb/net-vitals`.

4. Directory layout and stubs
   - [ ] Create `cmd/netvitals/` with a compile-ready `main.go`.
   - [ ] Create `internal/config/` with a stub `config.go`.
   - [ ] Create `internal/probe/` with a stub `engine.go`.
   - [ ] Create `internal/metrics/` with a stub `collector.go`.
   - [ ] Create `internal/status/` with a stub `status.go`.
   - [ ] Create `configs/` with `config.example.yaml`.

5. Declarative infrastructure scaffolding
   - [ ] Add `docker-compose.yml` with Prometheus and Grafana services at a high level.
   - [ ] Add `deploy/systemd/netvitals.service` as a placeholder unit file.
   - [ ] Add `deploy/prometheus/prometheus.yml`.
   - [ ] Add `deploy/prometheus/rules/netvitals.yml`.
   - [ ] Add Grafana provisioning placeholders under `deploy/grafana/provisioning/`.

6. Workflow commands
   - [ ] `task build` exists and runs without error.
   - [ ] `task test` exists and runs without error.
   - [ ] `task lint` exists and runs without error.
   - [ ] `task run` exists and behaves predictably against the skeleton.
   - [ ] `go build ./...` runs without error.

7. Scope guardrails
   - [ ] Confirm Day 0 does not implement business logic.
   - [ ] Leave TODO markers only where they point to near-term Day 1 work.
   - [ ] Avoid speculative abstractions that are not needed for the scaffold.

## Suggested Stub Content

Use the lightest possible content that still communicates intent:

- `main.go`: parse nothing or minimal flags, print or log a placeholder startup message, and exit cleanly or block in a trivial predictable way
- `internal/*`: define package names and one or two placeholder exported types or constructors if needed for compilation
- `config.example.yaml`: show the final expected shape without implementing full parsing yet
- deployment files: include enough structure to explain the intended services and future wiring, but leave detailed behavior for later

## Acceptance Criteria

Day 0 is complete when all of the following are true:

- the expected repository layout exists
- the main scaffolding files exist
- the necessary `AGENTS.md` files exist
- the application skeleton compiles
- `task build`, `task test`, and `task lint` run without error
- `task run` runs without crashing because something is missing
- the remaining work is clearly deferred to Day 1+

## Hand-Off To Day 1

When this checklist is complete, move directly to [day-1.md](./day-1.md). Day 1 starts real application work and should not revisit repository scaffolding except to fix concrete gaps discovered during the first implementation task.
