package probe

import (
	"sort"
	"time"
)

// Snapshot captures one full dual-zone cycle's results plus the derived
// remote composite latency. The engine publishes only completed snapshots,
// so consumers always observe a coherent view of one cycle.
//
// Local does not include the gateway; Gateway is the dedicated
// truth-table input from cfg.Gateway. Additional local targets are
// diagnostic only (see docs/PLAN.md).
type Snapshot struct {
	StartedAt time.Time
	EndedAt   time.Time

	Gateway Result
	Local   []Result
	Remote  []Result

	// RemoteComposite is the trimmed-or-plain mean RTT of successful
	// remote replies for the cycle. HasRemoteComposite is false when no
	// remote target had a successful reply, so callers can omit the
	// metric instead of forcing a misleading zero.
	RemoteComposite    time.Duration
	HasRemoteComposite bool
}

// computeComposite derives the remote composite latency from successful
// remote results.
//
// With outlier_rejection enabled and at least three successful remote
// latencies, drop the minimum and maximum sample before averaging. With
// one or two successful latencies, fall back to a plain mean. With zero,
// the composite is absent for the cycle.
func computeComposite(remotes []Result, outlierRejection bool) (time.Duration, bool) {
	lats := make([]time.Duration, 0, len(remotes))
	for _, r := range remotes {
		if r.HasLatency {
			lats = append(lats, r.Latency)
		}
	}
	n := len(lats)
	if n == 0 {
		return 0, false
	}
	if outlierRejection && n >= 3 {
		sorted := make([]time.Duration, n)
		copy(sorted, lats)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		trimmed := sorted[1 : n-1]
		var total time.Duration
		for _, l := range trimmed {
			total += l
		}
		return total / time.Duration(len(trimmed)), true
	}
	var total time.Duration
	for _, l := range lats {
		total += l
	}
	return total / time.Duration(n), true
}
