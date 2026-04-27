# NetVitals Day 1

Day 1 is the **kickoff** phase. It should complete exactly one real application-code task, then review whether the project scaffolding and workflow are good enough to support the rest of implementation.

See [day-0-plan.md](./day-0-plan.md) for the planning rationale and [day-0.md](./day-0.md) for the required scaffolding baseline.

## Day 1 Goal

Implement configuration loading and startup validation as the first real code task.

## Why This Is First

Configuration is the narrowest useful slice of real application behavior. It locks the external contract early, influences most later packages, and does not require the probe engine or Prometheus collector to exist yet.

## Task Scope

Implement only the configuration and startup path needed to accept valid inputs and reject invalid ones.

### In Scope

- read `config.yaml`
- read `NETVITALS_BIND_ADDR` and `NETVITALS_PORT`
- support `interval`, `gateway`, `zones.local`, `zones.remote`, and `outlier_rejection`
- validate that `interval` is positive
- validate that `gateway` is an IP literal
- validate that remote targets are IP literals
- wire validated config into the application startup skeleton

### Out of Scope

- sending ICMP probes
- computing metrics
- implementing Prometheus collectors
- evaluating the status truth table
- calculating packet loss or trimmed mean
- completing Grafana or Prometheus runtime behavior

## Accepted Inputs And Decisions

- module path: `github.com/boweeb/net-vitals`
- `gateway` is explicit config, not implicit ordering
- example remote anycast IPs remain `1.1.1.1`, `8.8.8.8`, `9.9.9.9`, and `208.67.222.222`
- later degraded threshold remains `0.250` seconds
- later packet-loss model remains a 4-packet burst per cycle

## Ordered Day 1 Checklist

1. Define the config shape in code.
   - [ ] Add config types that match the intended YAML structure.
   - [ ] Include bind address and port handling from environment variables.

2. Implement config loading.
   - [ ] Read from the chosen config file path.
   - [ ] Parse the YAML into the config types.
   - [ ] Apply environment overrides for bind settings.

3. Implement startup validation.
   - [ ] Reject non-positive `interval` values.
   - [ ] Reject invalid `gateway` values.
   - [ ] Reject non-IP remote targets.
   - [ ] Decide whether empty local lists are allowed for Day 1; document the choice.

4. Wire config into startup.
   - [ ] Make `main.go` load config during process startup.
   - [ ] Return clear errors for invalid configuration.
   - [ ] Keep the runtime path thin; do not start implementing probe behavior here.

5. Verify the first task.
   - [ ] `go build ./...` still works.
   - [ ] `task build` still works.
   - [ ] `task test` still works.
   - [ ] Add the smallest useful automated test coverage if validation logic becomes non-trivial.

## Review The Experience After The Task

Once the configuration task is complete, explicitly review the working experience before moving on:

- Does `docs/` need another guide or example?
- Does `README.md` need a clearer quickstart?
- Does `AGENTS.md` need sharper instructions for future AI assistance?
- Does `Taskfile.yml` need another helper target?
- Is there an obvious setup or verification script worth adding?
- Did the chosen directory layout feel natural once real code was added?

## Day 1 Acceptance Criteria

Day 1 is complete when all of the following are true:

- the app can load its config shape during startup
- invalid config fails fast with clear errors
- valid config reaches the stub runtime path cleanly
- no second application feature was started
- any gaps discovered in docs, tooling, or automation are captured before moving on

## Likely Next Step After Day 1

If Day 1 completes cleanly, the next implementation task should be the probe-engine skeleton: define the interfaces and runtime loop around the ticker without yet optimizing metrics or status logic.
