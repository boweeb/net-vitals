---
title: Probe latency is inflated relative to ping
status: fixed, not released (paced sends, plan 5)
created: 2026-12-16
author: Jesse Butcher (with Claude)
see also:
  - plan-5-probe-pacing.md
  - plan-1-icmp-crosstalk.md
  - TDD.md
---

# Probe Latency Is Inflated Relative to `ping`

## Summary

NetVitals reports RTTs several times higher than `ping` from the same host, most visibly for the LAN gateway.
This was originally bundled into the report that led to [plan 1](./plan-1-icmp-crosstalk.md), but it is a separate problem: it persists after the cross-talk fix.
Loss reporting is not known to be affected.

This doc records the observations and the [analysis](#analysis-2026-12-17) of them.
The fix, pacing the sends, is implemented per [plan 5](./plan-5-probe-pacing.md), which records the results.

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

## Analysis (2026-12-17)

Same host as above, one session, short samples.
All RTTs are medians in ms.

**Conclusion:** the inflation comes from sending every echo request at once, and the delay depends on the gateway being in the path.
Pacing the sends removed it in a Python prototype, and later in the exporter.

### Where the delay is added

Probes used `SO_TIMESTAMPING` for software TX and RX timestamps, which works unprivileged on ping sockets.
On the wired interface, userspace to qdisc to driver took under 0.1 ms, and kernel RX to userspace about 0.1 ms in the gateway patterns.
Nearly all of the RTT fell between driver TX and kernel RX.

A non-router LAN host (`192.168.11.192`) over the same interface did not show the effect:

| Send pattern | Gateway | LAN host |
| :-- | --: | --: |
| Back-to-back, 4 packets | 14.9 | 0.5 |
| Back-to-back, 20 packets | 41.2 | 0.7 |
| Alongside 4 packets to each of the gateway and remotes | 30.9 | 0.7 |

So the host, its adapter, and the local segment are not the source.

Traffic forwarded through the gateway is delayed too: `1.1.1.1` went from 24.4 for one packet to 32.6 for a back-to-back burst of 4.

### Position within a burst

Later packets in a back-to-back burst were slower.
To the gateway alone, the 4 sequence numbers had medians of 12.2, 13.7, 14.8, and 15.9.
In bursts of 20 the trend was upward but not monotonic, from 26.9 for the first to a high of 52.6.
The LAN host showed no such rise.

With all targets at once, even the fastest gateway reply was slow: 26.5 minimum on the wired interface.

### Interface

The wired adapter is a USB `r8152` with USB autosuspend off.
Wi-Fi (`mt7921e`, power save on) showed the inflation as well.

The mechanism inside the gateway is unknown.
Its MAC prefix appears to be Ubiquiti's, so features such as Smart Queues or IDS/IPS are worth checking. That is a guess.

### Pacing

4 packets to each of the gateway and remotes, sent round-robin with a fixed gap between any two sends:

| Gap | Gateway | `1.1.1.1` | `8.8.8.8` | `9.9.9.9` | `208.67.222.222` |
| --: | --: | --: | --: | --: | --: |
| none | 31.2 | 53.7 | 65.3 | 46.5 | 51.1 |
| 2 ms | 12.9 | 27.1 | 31.2 | 30.4 | 33.7 |
| 5 ms | 8.3 | 24.8 | 25.6 | 25.5 | 28.8 |
| 10 ms | 7.1 | 23.6 | 26.4 | 26.7 | 29.2 |
| 20 ms | 6.8 | 24.2 | 27.8 | 26.4 | 28.5 |

A second run with the [pacing script](#pacing-script) agreed.
Only round-robin pacing was tried; staggering targets without spacing packets within a burst was not.

`ping -c 10 -i 0.3`, run later in the session, one target at a time, averaged 10.0 for the gateway (one slow reply, minimum 5.9), 25.7 for `1.1.1.1`, 28.6 for `8.8.8.8`, 28.2 for `9.9.9.9`, and 28.9 for `208.67.222.222`.
The 10 ms row is in line with those.

### Idle gap

`ping` to the gateway averaged 6.6–10.3 across intervals of 0.2, 1, and 5 s, with no trend by interval.
A local exporter container, probing every 30 s, may still have been running during this `ping` test; it had stopped before the burst experiments.
In paced bursts, the first packet after an idle period was about 3 ms slower than the rest.

### Exporter

The exporter at `interval: 5s`, with the LAN host as a local target, reported medians of 36.2 for the gateway, 43–54 for the remotes, and 0.4 for the LAN host.
That is lower than the gateway range in [Exporter after the fix](#exporter-after-the-fix), and the difference is unexplained.

## What This Does and Does Not Show

These limits apply to the original observations above; the analysis narrows several of them.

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

### Verdicts

| Hypothesis | Verdict |
| :-- | :-- |
| 1. Queueing | Confirmed, but not in the local qdisc: it depends on the gateway |
| 2. Gateway ICMP handling | May contribute, but does not explain the delay to forwarded traffic |
| 3. Idle wake-up | Minor: a few ms on the first packet |
| 4. Userspace timestamping | Ruled out in the Python probes; the timestamping script is not preserved, and the exporter was not measured this way |
| 5. Averaging | Not the cause: even the fastest replies in the unpaced pattern were far above `ping` |

## Suggested Lines of Analysis

- [x] Record per-packet RTT by sequence number, to see whether later packets in a burst are systematically slower.
- [x] Split network delay from userspace delay. Done with kernel timestamps instead of `tcpdump`.
- [x] Vary burst size, send spacing, and idle gap.
- [ ] Vary target stagger on its own.
- [x] Repeat against a non-router LAN host.
- [ ] Repeat at the default `30s` interval.
- [x] Control for the interface. The measurement host had default routes on both wired USB Ethernet (preferred) and Wi-Fi, in the same subnet.
- [ ] Compare against how established tools handle this, such as `fping` inter-packet intervals or `blackbox_exporter`.

## Design Questions for Any Fix

Answered in [plan 5](./plan-5-probe-pacing.md).

- What should `netvitals_latency_seconds` mean: unloaded path RTT, or RTT as experienced under a small burst? [PLAN.md](./PLAN.md) currently defines it as the mean of successful replies in the cycle.
- Pacing and staggering lengthen a cycle and must still fit the strict 5-second deadline, including the time left to wait for the last reply.
- The degraded latency threshold, recording rules, and dashboard thresholds were chosen against this metric and may need revisiting if its values shift.

## Appendix: Measurement Scripts

### Burst script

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

### Pacing script

Same requirements as above.

```python
import random, select, socket, struct, time, statistics as st

GW = "192.168.11.1"
ALL = [GW, "1.1.1.1", "8.8.8.8", "9.9.9.9", "208.67.222.222"]


def run(gap, n=4):
    """One cycle: round-robin over targets, `gap` seconds between consecutive sends."""
    socks = {socket.socket(socket.AF_INET, socket.SOCK_DGRAM, socket.IPPROTO_ICMP): (t, {}) for t in ALL}
    out = []

    def poll(timeout):
        for s in select.select(list(socks), [], [], timeout)[0]:
            b, now = s.recv(1500), time.perf_counter()
            t, sent = socks[s]
            t0 = sent.pop(struct.unpack("!H", b[6:8])[0], None)
            if t0 is not None:
                out.append((t, (now - t0) * 1e3))

    due = time.perf_counter()
    for seq in range(n):
        for s, (t, sent) in socks.items():
            while (left := due - time.perf_counter()) > 0:
                poll(left)
            sent[seq] = time.perf_counter()
            s.sendto(struct.pack("!BBHHH", 8, 0, 0, 0, seq) + b"netvitals", (t, 0))
            due += gap
    end = time.perf_counter() + 1
    while time.perf_counter() < end and any(sent for _, sent in socks.values()):
        poll(0.05)
    for s in socks:
        s.close()
    return out


gaps = [0, 0.002, 0.005, 0.01, 0.02]
res = {g: [] for g in gaps}
for _ in range(8):
    for g in random.sample(gaps, len(gaps)):
        time.sleep(0.6)
        res[g] += run(g)
for g in gaps:
    meds = [f"{t} {st.median(v):.1f}" for t in ALL if (v := [r for tt, r in res[g] if tt == t])]
    print(f"gap {g * 1000:>4.0f} ms | " + " | ".join(meds))
```
