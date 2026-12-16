---
title: Reframe design docs as container-first
status: implemented
created: 2026-12-03
author: Jesse Butcher (with Claude)
priority: no rush
depends on:
  - plan-1-icmp-crosstalk.md
blocks:
  - plan-3-container-packaging.md
see also:
  - TDD.md
  - PLAN.md
---

# Reframe Design Docs as Container-First

## Summary

Record the decision to make NetVitals container-first before any packaging work begins, so that [plan 3](./plan-3-container-packaging.md) implements a documented decision rather than silently making one. This is a docs-only change.

## Background and Rationale

The "bare-metal Arch Linux" directive was originally a simplification. In practice, the native systemd route existed mostly to contain the `CAP_NET_RAW` privilege that raw ICMP sockets required. Once [plan 1](./plan-1-icmp-crosstalk.md) moves the prober to unprivileged ICMP datagram sockets, the exporter needs no capabilities at all, and that reasoning inverts:

- A container can run fully locked down: distroless `static:nonroot`, all capabilities dropped, read-only root filesystem, and `no-new-privileges`. With raw sockets, it would have needed `NET_RAW` retained (Docker grants it by default, but then `cap_drop: [ALL]` is impossible), and file capabilities on a binary inside a non-root image are awkward.
- The systemd unit's hardening mostly duplicated what the container runtime already provides.
- Prometheus and Grafana already run under Docker Compose ([`docker-compose.yml`](../docker-compose.yml)); the exporter joining that stack is the coherent end state.

### Distribution scope (unchanged intent, now explicit)

NetVitals is not intended for wide distribution. The supported target is a container image deployed across the author's personal machines, which are amd64 Arch Linux. No effort goes into supporting special environments beyond that.

### Networking model

The exporter container runs with **host networking** (`network_mode: host`):

- It measures the host's real network path. Bridge mode adds a veth hop and NAT/conntrack translation to every probe. The overhead is microseconds, but a network-measurement tool should not sit behind translation it does not need.
- `net.ipv4.ping_group_range` is read from the host's network namespace. Arch's systemd defaults it to `0 2147483647`, which covers distroless nonroot (GID 65532). This is an implicit host dependency; plan 1 makes a violation fail loudly with an actionable log line.
- Prometheus continues to scrape `host.docker.internal:<port>` unchanged.
- Container port mappings do not apply under host networking, so the bind address must be chosen deliberately via `NETVITALS_BIND_ADDR`. The current default is `0.0.0.0`, which exposes `/metrics` on every host interface.

Bridge mode would also work (Docker 20.10+ sets a wide `ping_group_range` in new container network namespaces by default; Podman's defaults differ). It is rejected here for measurement fidelity, not feasibility.

## Planned Changes

- [x] [AGENTS.md](../AGENTS.md)
  - "Project Snapshot": replace "bare-metal Arch Linux" with the container-first target and distribution scope.
  - "Runtime model": single static binary shipped as a distroless container image, scraped by Prometheus.
  - "Layout": update the `deploy/` description once systemd scaffolding is removed (or defer that line to plan 3). (Not applicable: the section was removed in `0da3e60`.)
  - "Locked Decisions": add the container-first decision, host networking, and unprivileged ICMP datagram sockets so they are not re-litigated.
- [x] [TDD.md](./TDD.md)
  - §3 table: replace the "Service Mgr: systemd" and "Privilege Mgmt: libcap / setcap" rows with container runtime and "none required (unprivileged ICMP datagram sockets; requires host `ping_group_range` to include the process GID)". Consider adding a "Release" row for goreleaser + ko.
  - §5.1: the exporter is built as a container image and runs in the compose stack alongside Prometheus and Grafana, rather than as a systemd unit under a dedicated user.
  - §6 item 3 ("Security"): replace the `setcap` / `CapabilityBoundingSet` description with the container hardening posture.
- [x] [PLAN.md](./PLAN.md)
  - "Cross-Cutting Decisions → Privilege model": mark as superseded and point to this document. Prefer a short superseded note over rewriting history, since PLAN.md is the historical record of the MVP build-out.
- [x] [README.md](../README.md): defer the substantive rewrite (install steps, privilege model section) to plan 3, which changes the actual workflow. At most, add a short note pointing to these plans.

## Deliberately Out of Scope

- Any code, build, or deployment changes (plans 1 and 3).
- Removing native packaging files (plan 3).

## Acceptance Criteria

- No document in `docs/` or [AGENTS.md](../AGENTS.md) still describes bare-metal systemd or `CAP_NET_RAW` as the intended deployment model, except as clearly marked history.
- The rationale above (why container-first, why host networking, the `ping_group_range` dependency, and distribution scope) is captured in the TDD or AGENTS.md, not only in this plan.
