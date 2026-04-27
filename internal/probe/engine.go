// Package probe implements the dual-zone ICMP probe engine.
//
// Day 0: stub only. The real engine uses golang.org/x/net/icmp with a strict
// 5-second per-probe context timeout, a configurable ticker, and concurrent
// fan-out across local and remote targets. See docs/TDD.md.
package probe

// Engine is the placeholder for the future probe engine. It exists so the
// package compiles and so callers can reference its zero value during Day 0.
type Engine struct{}

// TODO(day-2+): implement Engine with a ticker loop, sync.WaitGroup fan-out,
// and a thread-safe result cache (atomic.Value or mutex-guarded struct).
