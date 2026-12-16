---
title: Probe latency is inflated relative to ping
status: open (needs analysis)
created: 2026-12-16
author: Jesse Butcher (with Claude)
see also:
  - plan-1-icmp-crosstalk.md
  - TDD.md
---

# Probe Latency Is Inflated Relative to `ping`

## Summary

NetVitals reports RTTs several times higher than `ping` from the same host, most visibly for the LAN gateway.
This was originally bundled into the report that led to [plan 1](./plan-1-icmp-crosstalk.md), but it is a separate problem: it persists after the cross-talk fix.
Loss reporting is not known to be affected.

This doc records what has been observed so far to seed a closer analysis.
No fix has been chosen.

## Observations

### Original report

Before the cross-talk fix, a downstream consumer saw every target at about 31–33 ms, while `ping` showed about 7.5 ms to the gateway and about 24.5 ms to `1.1.1.1`.
Cross-talk explains why the targets looked alike, but not why they were all so high.

### Exporter after the fix

Measured 2026-12-16 with the fixed binary, unprivileged, `interval: 5s`, probing the gateway, the example anycast remotes, and a black-holed `192.0.2.1`.
`ping -q -c 10 -i 0.5` was run sequentially per target immediately after the exporter was stopped.

| Target | Exporter per-cycle mean, approx. range across samples | `ping` avg | `ping` mdev |
| :-- | --: | --: | --: |
| `192.168.11.1` (gateway) | 41–62 ms | 7.1 ms | 1.3 ms |
| `1.1.1.1` | 45–75 ms | 19.3 ms | 2.4 ms |
| `8.8.8.8` | 51–68 ms | 29.9 ms | 7.1 ms |
| `9.9.9.9` | 45–57 ms | 31.5 ms | 15.9 ms |
| `208.67.222.222` | 51–62 ms | 34.8 ms | 15.8 ms |

The absolute inflation is large even for the gateway, and the targets are compressed toward each other.

### Send pattern, outside of Go

Gateway RTT timed with the standalone Python script in the appendix, on the same host and the same kind of socket, with a 2.5 s idle before each run and the patterns interleaved.
No exporter code is involved.

| Send pattern | Median | Min | Max |
| :-- | --: | --: | --: |
| One packet, gateway only | 9.3 ms | 8.6 ms | 12.8 ms |
| Back-to-back burst, gateway only | 14.9 ms | 10.9 ms | 20.8 ms |
| Back-to-back burst to the gateway and remotes at once | 29.9 ms | 19.8 ms | 57.6 ms |

## What This Does and Does Not Show

- **Shown:** on this host, measured gateway RTT depends strongly on how many echo requests are in flight at once, and the effect reproduces without Go or any NetVitals code.
- **Inferred:** the leading explanation is self-induced queueing, because `cycle()` starts every burst concurrently and `burst()` sends its packets back-to-back.
- **Not shown:** *where* the delay is added. The experiment does not distinguish the local qdisc, the NIC, the gateway, or userspace receive scheduling.
- **Not explained:** the exporter's gateway numbers (41–62 ms) are higher again than the script's all-at-once median (~30 ms).
- **Weak evidence:** this is one host, one short session, and small samples. The `ping` baseline was not interleaved with the exporter run and used a different cadence.

## Hypotheses

Not mutually exclusive.

1. **Queueing on the send or return path.** Predicts that pacing packets and staggering targets recovers most of the gap.
2. **Gateway ICMP rate limiting or slow-path handling.** Consumer routers often answer echo for their own address on the CPU. Predicts a larger effect on the gateway than on a non-router LAN host under the same pattern.
3. **Idle wake-up cost.** NIC power saving, EEE, or CPU idle states. `ping -i 0.5` keeps the path warm, while the exporter is idle between cycles. Predicts dependence on the idle gap alone, with packet count held constant.
4. **Userspace timestamping.** `recvAt` is taken after `ReadFrom` returns, and reading does not begin until the whole burst has been sent. Predicts a gap between userspace RTT and kernel RX timestamps (`SO_TIMESTAMPNS`) or a packet capture.
5. **Averaging.** The exporter reports the mean of a small burst, so one slow reply moves it a lot. Predicts that min or median RTT per burst tracks `ping` much better than the mean.

## Suggested Lines of Analysis

- [ ] Record per-packet RTT by sequence number, to see whether later packets in a burst are systematically slower.
- [ ] Capture with `tcpdump` during a cycle and compare wire RTT to reported RTT, to split network delay from userspace delay.
- [ ] Vary burst size, intra-burst spacing, target stagger, and idle gap independently.
- [ ] Repeat against a non-router LAN host, and at the default `30s` interval.
- [ ] Control for the interface. The measurement host had default routes on both wired USB Ethernet (preferred) and Wi-Fi, in the same subnet.
- [ ] Compare against how established tools handle this, such as `fping` inter-packet intervals or `blackbox_exporter`.

## Design Questions for Any Fix

- What should `netvitals_latency_seconds` mean: unloaded path RTT, or RTT as experienced under a small burst? [PLAN.md](./PLAN.md) currently defines it as the mean of successful replies in the cycle.
- Pacing and staggering lengthen a cycle and must still fit the strict 5-second deadline, including the time left to wait for the last reply.
- The degraded latency threshold, recording rules, and dashboard thresholds were chosen against this metric and may need revisiting if its values shift.

## Appendix: Measurement Script

Runs unprivileged wherever `net.ipv4.ping_group_range` includes the user.
Set `GW` to the local gateway.

```python
import socket, struct, time, select, statistics as st
GW = "192.168.11.1"
ALL = [GW, "1.1.1.1", "8.8.8.8", "9.9.9.9", "208.67.222.222"]

def run(targets, n):
    socks = {}
    for t in targets:
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM, socket.IPPROTO_ICMP)
        socks[s] = (t, {})
    for s, (t, sent) in socks.items():
        for seq in range(n):
            sent[seq] = time.perf_counter()
            s.sendto(struct.pack("!BBHHH", 8, 0, 0, 0, seq) + b"netvitals", (t, 0))
    out, end = [], time.perf_counter() + 2
    while time.perf_counter() < end and any(v[1] for v in socks.values()):
        for s in select.select(list(socks), [], [], 0.1)[0]:
            b = s.recv(1500); now = time.perf_counter()
            t, sent = socks[s]
            t0 = sent.pop(struct.unpack("!H", b[6:8])[0], None)
            if t0 is not None and t == GW:
                out.append((now - t0) * 1e3)
    for s in socks: s.close()
    return out

cases = [("gateway only, 1 packet", [GW], 1), ("gateway only, 4 back-to-back", [GW], 4), ("all targets, 4 each (exporter pattern)", ALL, 4)]
res = {c[0]: [] for c in cases}
for _ in range(8):
    for name, targets, n in cases:
        time.sleep(2.5)
        res[name] += run(targets, n)
for k, v in res.items():
    print(f"{k:42s} gateway rtt median {st.median(v):6.1f} ms  min {min(v):6.1f}  max {max(v):6.1f}")
```
