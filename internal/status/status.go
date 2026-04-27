// Package status evaluates the NetVitals status truth table.
//
// Day 0: stub only. The real implementation maps gateway and remote
// reachability into the documented status codes (see docs/TDD.md).
package status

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

// TODO(day-3+): implement Evaluate(...) using the truth table from docs/TDD.md.
// The future degraded latency threshold is 0.250 seconds; the future
// packet-loss model is a 4-packet burst per ticker cycle.
