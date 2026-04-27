// Package status evaluates the NetVitals status truth table.
//
// Day 4 scope: map a probe.Snapshot into the documented status code using the
// truth table from docs/TDD.md and the degraded-latency threshold from
// docs/PLAN.md. Gateway reachability comes only from the explicit gateway
// probe; additional zones.local targets remain diagnostic and do not change
// the truth-table result. Metric emission lives in internal/metrics.
package status

import (
	"time"

	"github.com/boweeb/net-vitals/internal/probe"
)

// Code mirrors the netvitals_status_code values from the truth table.
type Code int

const (
	// CodeOnline indicates gateway OK and all remotes OK.
	CodeOnline Code = 0
	// CodeDegraded indicates high latency or partial remote loss.
	CodeDegraded Code = 1
	// CodeLocalDown indicates the gateway is unreachable.
	CodeLocalDown Code = 2
	// CodeInternetOutage indicates gateway OK but no remote reachable.
	CodeInternetOutage Code = 3
)

// DegradedLatencyThreshold is the remote composite latency above which a
// reachable network is reported as DEGRADED. Pinned by docs/PLAN.md at
// 0.250 seconds.
const DegradedLatencyThreshold = 250 * time.Millisecond

// String returns the human-readable status text from the truth table. It is
// intended for logging and tests; the exported metric is the numeric Code.
func (c Code) String() string {
	switch c {
	case CodeOnline:
		return "ONLINE"
	case CodeDegraded:
		return "DEGRADED"
	case CodeLocalDown:
		return "LOCAL DOWN"
	case CodeInternetOutage:
		return "INTERNET OUTAGE"
	default:
		return "UNKNOWN"
	}
}

// Evaluate maps a completed cycle snapshot into a status Code per the
// truth table:
//
//   - gateway full loss                              -> LOCAL DOWN
//   - gateway OK, every remote full loss             -> INTERNET OUTAGE
//   - gateway OK, ≥1 remote reachable AND
//     (any remote partial loss OR composite > 0.250s) -> DEGRADED
//   - otherwise                                       -> ONLINE
//
// Evaluate panics on a nil snapshot; callers must only invoke it once the
// engine has published its first complete cycle.
func Evaluate(snap *probe.Snapshot) Code {
	if gatewayUnreachable(snap.Gateway) {
		return CodeLocalDown
	}

	reachable := 0
	anyRemoteLoss := false
	for _, r := range snap.Remote {
		if r.Received > 0 {
			reachable++
		}
		if r.LossRatio > 0 {
			anyRemoteLoss = true
		}
	}

	// All remotes failed entirely.
	if len(snap.Remote) > 0 && reachable == 0 {
		return CodeInternetOutage
	}

	highLatency := snap.HasRemoteComposite && snap.RemoteComposite > DegradedLatencyThreshold
	if anyRemoteLoss || highLatency {
		return CodeDegraded
	}
	return CodeOnline
}

// gatewayUnreachable reports whether the gateway burst produced zero
// successful replies. The engine always probes the gateway, so a missing
// (zero-Sent) result is treated as unreachable rather than as "no data".
func gatewayUnreachable(g probe.Result) bool {
	return g.Received == 0
}
