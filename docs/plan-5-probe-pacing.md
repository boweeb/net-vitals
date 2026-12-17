---
title: Pace echo requests so latency reflects the unloaded path
status: implemented (not released)
created: 2026-12-17
author: Jesse Butcher (with Claude)
see also:
  - latency-inflation.md
  - TDD.md
  - PLAN.md
---

# Pace Echo Requests So Latency Reflects the Unloaded Path

## Summary

The exporter sends every target's burst at once, and the gateway delays the packets that pile up.
Reported latency is several times what `ping` shows.
Spacing sends 10 ms apart across all targets removed the inflation in a prototype.
Evidence: [latency-inflation.md](./latency-inflation.md#analysis-2026-12-17).

## Decisions

- `netvitals_latency_seconds` means unloaded path RTT. It stays the mean of the successful replies in a cycle.
- One pacer is shared by all targets. Spacing only within a burst, or only staggering targets, still lets sends coincide.
- The gap is a 10 ms constant, not a config key. 5 ms still left the gateway slightly high.
- The pacer is a small mutex-guarded "next send slot" in `internal/probe`. `golang.org/x/time/rate` would do the same, but is a new dependency.
- Config loading rejects more than 25 targets, the gateway included.
  - At 4 packets each, 25 targets keep the send schedule within 1 s, leaving about 4 s of the deadline to wait for replies.
  - The guard fails closed at startup, so an existing config over the limit will refuse to start.
  - The limit is a conservative send budget. Packets would go unsent, and report as false loss, only well above it, at about 125 targets.

## Design

The pacer hands out send slots at least the gap apart.
It is safe for concurrent use, and it persists across cycles.

A prober type owns the pacer, and its probe method matches `ProbeFunc`.
No unpaced path remains: remove the package-level `Probe` and the `nil` fallback in `NewEngine`, so that missing wiring fails to compile or fails loudly.
[`main.go`](../cmd/netvitals/main.go), which passes `nil` today, and the namespace test, which calls `Probe`, change with it.

`burst()` in [`icmp.go`](../internal/probe/icmp.go) must read replies while it is still sending.
It currently reads only after the last send, so adding sleeps to the send loop would count the wait as RTT.
One goroutine per burst is enough:

1. Reserve the next slot.
2. Wait for the slot, reading and recording replies, with the earlier of the slot time and the context deadline as the read deadline.
3. Send, then repeat until all packets are sent.
4. Restore the context deadline, and read until every reply arrives or it passes.

A read timeout at a slot time is expected and must not end the burst.
With no reply outstanding, waiting for a slot still has to be cancelable.

Cancellation should also interrupt a blocked read, which it does not today: shutdown can wait out the full deadline on a dead target.
`context.AfterFunc` can set the read deadline to now.
Because setting the next deadline can overwrite that, check `ctx.Err()` after each set.

Loss accounting, reply validation, and `BurstTimeout` do not change.

## Planned Changes

- [x] Add the pacer, cancelable while waiting, with unit tests: concurrent reservations are at least the gap apart, and an idle pacer does not delay the first send.
- [x] Restructure `burst()` to interleave sends and reads.
- [x] Replace `Probe` and the `nil` default with the paced prober.
- [x] Add an opt-in namespace test beside [icmp_netns_linux_test.go](../internal/probe/icmp_netns_linux_test.go): loopback RTT stays well under the gap. This catches reading after sending.
  - `netnsScript` hardcodes `-test.run='^TestBurstCrosstalk$'`. Parameterize it, or the new test re-runs the cross-talk test and passes without measuring anything.
- [x] Add a namespace test that canceling the context ends a burst to a dead target promptly.
- [x] Add the target limit to [`config.go`](../internal/config/config.go), with tests at and over the limit. Add a test that `25 * BurstSize * gap` stays within 1 s, so the limit cannot drift from the pacer.
- [x] Update the latency definition in [TDD.md](./TDD.md) §2 and [PLAN.md](./PLAN.md), correct the "fire all pings in parallel" line in TDD §6, and document the target limit in [config.example.yaml](../configs/config.example.yaml).

## Deliberately Out of Scope

- Reporting min or median instead of the mean. Revisit if paced results are still noisy.
- Kernel timestamps. Userspace delay was about 0.1 ms.
- Configurable gap or burst size.
- Changing the gateway's settings.

## Effects on Consumers

Latency values drop, while metric names and labels are unchanged.
The 250 ms degraded threshold is far above the values measured either way.
Check the dashboard thresholds against the new values.
Recorded history will show a step at the upgrade.

A config with more than 25 targets stops loading.
The exporter no longer reveals how the path behaves under a small burst.

## Acceptance Criteria

- `task lint` and `task test` pass, as does `NETVITALS_NETNS_TEST=1 go test -count=1 ./internal/probe`.
- On the real host, per-target medians are within a few ms of `ping` run in the same session, with the two not running at the same time.
- A black-holed target still reports full loss, and live targets report none.
- The same holds in the container deployment.

## Results (2026-12-17)

The pacing, shared-pacer, and cancellation tests are in [icmp_netns_linux_test.go](../internal/probe/icmp_netns_linux_test.go).
The pacing and cancellation tests failed when the behavior they guard was removed: latency read 15 ms with the slot wait counted, and a canceled burst took the full 5 s.
CI runs them all.
`go test ./...`, with and without `-race`, and the namespace tests passed.
`golangci-lint` is not installed on this host, so the lint ran as `go run` of the version CI pins, with no issues.

On the real network at `interval: 5s`, medians in ms, with `ping` averages taken right after the exporter stopped:

| Target | Exporter | `ping` |
| :-- | --: | --: |
| `192.168.11.1` | 7.6 | 6.9 |
| `192.168.11.192` | 0.4 | 0.4 |
| `1.1.1.1` | 24.0 | 26.7 |
| `8.8.8.8` | 27.3 | 27.5 |
| `9.9.9.9` | 25.8 | 25.8 |
| `208.67.222.222` | 28.8 | 33.4 |

The black-holed `192.0.2.1` reported full loss, and live targets reported none.

In a container from the published image, with the compose service's restrictions and the new static binary mounted over the entrypoint, medians were in line with the above.
A released image has not been tested.

