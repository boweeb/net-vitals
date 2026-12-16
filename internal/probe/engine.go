package probe

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// ProbeFunc is the per-target probe primitive. The engine calls it once
// per target per cycle. Production wiring passes Probe; tests pass an
// in-memory fake so cycle assembly can be exercised without opening
// ICMP sockets.
type ProbeFunc func(ctx context.Context, target string, zone Zone) (Result, error)

// EngineConfig is the slice of NetVitals configuration the engine needs
// to drive one cycle. Keeping this distinct from config.Config keeps
// internal/probe independent of the YAML schema.
type EngineConfig struct {
	Interval         time.Duration
	Gateway          string
	Local            []string
	Remote           []string
	OutlierRejection bool
}

// Engine runs the dual-zone probe ticker and publishes the most recent
// complete cycle as an immutable Snapshot. Slow cycles cannot overlap:
// each cycle runs in the engine's own goroutine and Run waits for it
// before consuming the next tick. time.Ticker drops queued ticks so
// nothing piles up while a cycle is in flight.
type Engine struct {
	cfg      EngineConfig
	probe    ProbeFunc
	snapshot atomic.Pointer[Snapshot]
}

// NewEngine constructs an Engine bound to the supplied probe primitive.
// Pass Probe for production. Pass a fake for tests.
func NewEngine(cfg EngineConfig, p ProbeFunc) *Engine {
	if p == nil {
		p = Probe
	}
	return &Engine{cfg: cfg, probe: p}
}

// Snapshot returns the most recent complete cycle snapshot, or nil if no
// cycle has finished yet. Safe for concurrent reads.
func (e *Engine) Snapshot() *Snapshot {
	return e.snapshot.Load()
}

// Run executes one cycle immediately, then continues on the configured
// ticker interval until ctx is cancelled. Run returns ctx.Err() when the
// loop exits. Partial cycles interrupted by cancellation are discarded
// rather than published.
func (e *Engine) Run(ctx context.Context) error {
	if snap := e.cycle(ctx); snap != nil {
		e.snapshot.Store(snap)
	}

	ticker := time.NewTicker(e.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if snap := e.cycle(ctx); snap != nil {
				e.snapshot.Store(snap)
			}
		}
	}
}

// targetSpec is one cycle slot: which address to probe, in which zone,
// and where to write the result inside the Snapshot.
type targetSpec struct {
	addr string
	zone Zone
}

// plan returns the per-cycle target list in stable order:
// [gateway, local..., remote...].
func (e *Engine) plan() []targetSpec {
	out := make([]targetSpec, 0, 1+len(e.cfg.Local)+len(e.cfg.Remote))
	out = append(out, targetSpec{addr: e.cfg.Gateway, zone: ZoneLocal})
	for _, t := range e.cfg.Local {
		out = append(out, targetSpec{addr: t, zone: ZoneLocal})
	}
	for _, t := range e.cfg.Remote {
		out = append(out, targetSpec{addr: t, zone: ZoneRemote})
	}
	return out
}

// cycle probes every configured target concurrently and assembles the
// resulting Snapshot. Returns nil when ctx was cancelled before the
// cycle could finish, so partial state is never published.
func (e *Engine) cycle(ctx context.Context) *Snapshot {
	plan := e.plan()
	results := make([]Result, len(plan))
	started := time.Now()

	var wg sync.WaitGroup
	for i, spec := range plan {
		wg.Add(1)
		go func(i int, spec targetSpec) {
			defer wg.Done()
			res, err := e.probe(ctx, spec.addr, spec.zone)
			if err != nil && ctx.Err() == nil {
				slog.Error("probe failed", "target", spec.addr, "zone", spec.zone, "err", err)
			}
			// Setup errors (e.g. invalid IP) can leave Target unset.
			// Backfill so the snapshot is always coherent: full loss,
			// no latency, correct labels for downstream metrics.
			if res.Target == "" {
				res = Result{
					Target:    spec.addr,
					Zone:      spec.zone,
					Sent:      BurstSize,
					LossRatio: 1.0,
				}
			}
			results[i] = res
		}(i, spec)
	}
	wg.Wait()

	if ctx.Err() != nil {
		return nil
	}

	localCount := len(e.cfg.Local)
	snap := &Snapshot{
		StartedAt: started,
		EndedAt:   time.Now(),
		Gateway:   results[0],
		Local:     results[1 : 1+localCount],
		Remote:    results[1+localCount:],
	}
	snap.RemoteComposite, snap.HasRemoteComposite = computeComposite(snap.Remote, e.cfg.OutlierRejection)
	return snap
}
