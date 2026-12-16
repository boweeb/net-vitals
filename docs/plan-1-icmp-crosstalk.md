---
title: Fix ICMP reply cross-talk between concurrent bursts
status: implemented (latency follow-up open)
created: 2026-12-03
author: Jesse Butcher (with Claude)
priority: no rush
blocks:
  - plan-2-container-first-docs.md
  - plan-3-container-packaging.md
see also:
  - TDD.md
  - PLAN.md
---

# Fix ICMP Reply Cross-Talk Between Concurrent Bursts

## Summary

Concurrent probe bursts consume each other's echo replies. Every target therefore reports roughly the same latency, and a dead target can report 0% loss. The fix switches the prober from raw ICMP sockets to unprivileged ICMP datagram sockets and validates every reply. As a side effect, the exporter no longer needs `CAP_NET_RAW`, which unlocks the container-first direction in [plan 2](./plan-2-container-first-docs.md) and [plan 3](./plan-3-container-packaging.md).

## Symptom (as reported)

A downstream consumer observed every target at about 31–33 ms, while `ping` from the same host showed about 7.5 ms to the gateway and about 24.5 ms to `1.1.1.1`.

## Root Cause

- [`engine.go`](../internal/probe/engine.go) `cycle()` runs every target's burst concurrently, one goroutine each.
- [`icmp.go`](../internal/probe/icmp.go) `burst()` opens its own raw socket on the wildcard address (`0.0.0.0` / `::`). On Linux, every raw ICMP socket receives a copy of every inbound ICMP packet, so all concurrent bursts see all targets' replies.
- Every burst uses the same echo ID (`os.Getpid() & 0xffff`) and the same sequence numbers (`0..BurstSize-1`).
- Replies are matched only on ID and sequence number. The peer address from `ReadFrom` is discarded, so each burst claims the first matching reply from *any* target.

### Secondary defect

Replies are never checked to be echo *replies*. `icmp.Echo` is the body type for both requests and replies, so an outgoing echo request seen by a raw socket (e.g. on loopback, or any target that routes back to the host) is counted as a near-zero-RTT reply.

### Not yet explained

Cross-talk explains why all targets show the *same* latency, but not the *magnitude* (31–33 ms). Naive "first reply wins" predicts every target converging on the gateway's ~7.5 ms. Candidate explanations include the gateway rate-limiting a 4×N burst arriving at once, goroutine scheduling, and per-socket send timestamps. Re-measure after the fix before investigating further; the anomaly may disappear with it.

## Reproduction

Confirmed without root using an unprivileged user + network namespace, which grants `CAP_NET_RAW` inside the namespace. A dummy interface black-holes traffic to the "dead" targets.

```sh
go test -c -o probe.test ./internal/probe   # with a temporary test probing the targets below
NV_REPRO=1 unshare -rn sh -c '
  ip link set lo up
  ip link add d0 type dummy; ip link set d0 up
  ip addr add 10.9.0.1/24 dev d0
  ./probe.test -test.run Crosstalk -test.v'
```

Targets: `127.0.0.1` (live), `10.9.0.2` and `10.9.0.3` (dead).

```text
concurrent:  127.0.0.1  recv=4/4  loss=0.00  lat=44.594µs
             10.9.0.2   recv=0/4  loss=1.00
             10.9.0.3   recv=1/4  loss=0.75   ← dead target "answered"
sequential:  10.9.0.2   recv=0/4  loss=1.00
             10.9.0.3   recv=0/4  loss=1.00
```

Leakage is only partial here because loopback replies arrive in microseconds, before every goroutine has opened its socket. With millisecond RTTs on a real network, every socket is open before any reply lands, so leakage approaches total. The ~45 µs loopback latency is also inflated by the secondary defect (outgoing requests counted as replies).

## Why Raw Sockets Were Chosen (Chesterton's Fence)

No technical requirement for raw sockets was found:

- The choice originates in the pre-planning commit. [TDD.md](./TDD.md) §3 lists `libcap` / `setcap` as "Privilege Mgmt" to "allow ICMP raw sockets," and §6 item 3 repeats it. Neither weighs alternatives.
- [PLAN.md](./PLAN.md) "Cross-Cutting Decisions" explicitly allowed the alternative: *"If an unprivileged datagram path works cleanly behind the same code path, treat it as an implementation detail, not a second deployment contract."*
- The prober uses nothing raw sockets uniquely provide (IP header access, TTL/TOS, crafted payloads, non-echo ICMP types, or observing other processes' traffic).

The one genuine argument for raw sockets is portability: datagram ICMP sockets require the process's GID to fall within the `net.ipv4.ping_group_range` sysctl, which many distros and minimal images default to `1 0` (disabled). Arch's systemd ships `0 2147483647` (all groups), and the target platform is Arch only, so this argument does not hold for NetVitals. The fix below makes the remaining dependency loud rather than silent.

## Planned Changes

- [x] Open sockets with `icmp.ListenPacket("udp4", "0.0.0.0")` / `("udp6", "::")` instead of `ip4:icmp` / `ip6:ipv6-icmp`.
  - Destination becomes `*net.UDPAddr{IP: ip}` rather than `*net.IPAddr`.
  - The kernel rewrites the echo ID to a per-socket identifier and only delivers that socket's replies, which eliminates cross-talk at the source.
  - **Remove the `echo.ID != id` check**: the kernel-assigned ID will never equal the PID, so the current check would reject every reply. Keep sequence-number matching.
- [x] Validate every reply (defense in depth, independent of socket type):
  - message type is `ipv4.ICMPTypeEchoReply` / `ipv6.ICMPTypeEchoReply`;
  - peer address from `ReadFrom` equals the probed target.
- [x] On socket-open failure with `EACCES`/`EPERM`, return an error whose message names `net.ipv4.ping_group_range` and the process GID, so a misconfigured host yields an actionable log line instead of silent 100% loss.
- [x] Update the doc comment on `burst()` (it currently references `CAP_NET_RAW` and the raw-socket deployment model).
- [x] Add a regression test for cross-talk: concurrent bursts to one live and one black-holed target in an unprivileged `unshare -rn` namespace, asserting the dead target reports full loss. Skip (not fail) when user namespaces are unavailable. Keep it opt-in, consistent with PLAN.md's guidance on privileged live probe coverage.
- [x] Touch [TDD.md](./TDD.md) §3/§6 and [README.md](../README.md) only as far as needed to stop claiming raw sockets are required. The broader container-first rewrite of these documents belongs to [plan 2](./plan-2-container-first-docs.md).

## Deliberately Out of Scope

- Removing `setcap` from the Taskfile, install hook, and systemd unit. It becomes harmless but unnecessary; removal happens with the native packaging in [plan 3](./plan-3-container-packaging.md). This keeps this change a pure behavior fix that is deployable on the current native setup.
- Container packaging, goreleaser, and documentation reframing (plans 2 and 3).

## Acceptance Criteria

- Concurrent bursts to a live and a dead target report correct, independent loss in the regression test.
- On the real host, per-target latencies diverge and roughly match `ping` (gateway ≈ 7.5 ms, `1.1.1.1` ≈ 24.5 ms at time of report).
- The exporter probes successfully with no file capabilities on the binary (`setcap -r`), as the unprivileged `netvitals` user.
- `task lint` and `task test` pass.
- The 31–33 ms magnitude anomaly is either gone or has a follow-up note.

## Results (2026-12-16)

The regression test is [icmp_netns_linux_test.go](../internal/probe/icmp_netns_linux_test.go), run with `NETVITALS_NETNS_TEST=1 go test -run TestBurstCrosstalk -v ./internal/probe`.
It failed against the old code for both IPv4 and IPv6 (dead targets fully "answered") and passes with the fix.

On a real network, the fixed binary probed successfully with no file capabilities as an ordinary unprivileged user, reported no loss for live targets, and reported full loss for a black-holed target.
Running as the `netvitals` service user on the deployed host has not been checked.

The engine previously discarded probe errors, so it now logs them; otherwise the `ping_group_range` message would never have been seen.

## Follow-up: Latency Magnitude

The magnitude anomaly did **not** disappear with the fix, so reported latencies still do not match `ping`.
The exporter reported the gateway at roughly 40–60 ms while `ping` measured about 7 ms.

The likely cause is self-induced queueing: every target's burst is sent back-to-back at the same instant.
Timing gateway RTT with a standalone script on unprivileged ICMP sockets (no Go, no exporter code) on the same host:

| Send pattern | Median gateway RTT |
| :-- | --: |
| One packet, gateway only | ~9 ms |
| Back-to-back burst, gateway only | ~15 ms |
| Back-to-back burst to all targets at once | ~30 ms |

A candidate fix is pacing: space the packets within a burst and stagger targets within a cycle, still inside `BurstTimeout`.
That changes measurement semantics and is not part of this plan.
