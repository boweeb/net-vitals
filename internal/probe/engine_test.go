package probe

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeProber is an in-memory ProbeFunc for tests. Each target maps to a
// canned Result; unknown targets return full loss. fakeProber is safe
// for concurrent use because results are written once at construction
// and only the call counter is mutated at runtime.
type fakeProber struct {
	results map[string]Result
	calls   atomic.Int64

	// hold blocks Probe until released, simulating a slow cycle for
	// cancellation tests.
	hold chan struct{}
}

func newFakeProber(results map[string]Result) *fakeProber {
	return &fakeProber{results: results}
}

func (f *fakeProber) probe(ctx context.Context, target string, zone Zone) (Result, error) {
	f.calls.Add(1)
	if f.hold != nil {
		select {
		case <-ctx.Done():
			return Result{Target: target, Zone: zone, Sent: BurstSize, LossRatio: 1.0}, ctx.Err()
		case <-f.hold:
		}
	}
	if r, ok := f.results[target]; ok {
		r.Target = target
		r.Zone = zone
		return r, nil
	}
	return Result{Target: target, Zone: zone, Sent: BurstSize, LossRatio: 1.0}, nil
}

func successResult(lat time.Duration) Result {
	return Result{
		Sent:       BurstSize,
		Received:   BurstSize,
		LossRatio:  0,
		Latency:    lat,
		HasLatency: true,
	}
}

func TestNewEngineDefaultsToProbeWhenNil(t *testing.T) {
	eng := NewEngine(EngineConfig{}, nil)
	if eng.probe == nil {
		t.Fatal("expected default probe func to be installed")
	}
	if _, err := eng.probe(context.Background(), "not-an-ip", ZoneRemote); err == nil {
		t.Fatal("expected default probe func to reject a non-IP target")
	}
}

func TestEngineCycleAssembly(t *testing.T) {
	const ms = time.Millisecond

	cases := []struct {
		name             string
		cfg              EngineConfig
		results          map[string]Result
		wantGatewayLoss  float64
		wantRemoteHasLat []bool
		wantLocalLen     int
		wantRemoteLen    int
		wantHasComposite bool
		wantComposite    time.Duration
	}{
		{
			name: "all success with outlier rejection trims",
			cfg: EngineConfig{
				Interval:         time.Hour,
				Gateway:          "192.168.1.1",
				Local:            []string{"192.168.1.2"},
				Remote:           []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"},
				OutlierRejection: true,
			},
			results: map[string]Result{
				"192.168.1.1": successResult(2 * ms),
				"192.168.1.2": successResult(3 * ms),
				"1.1.1.1":     successResult(10 * ms),
				"8.8.8.8":     successResult(30 * ms),
				"9.9.9.9":     successResult(100 * ms),
			},
			wantGatewayLoss:  0,
			wantRemoteHasLat: []bool{true, true, true},
			wantLocalLen:     1,
			wantRemoteLen:    3,
			wantHasComposite: true,
			wantComposite:    30 * ms,
		},
		{
			name: "partial remote failure plain mean",
			cfg: EngineConfig{
				Interval:         time.Hour,
				Gateway:          "192.168.1.1",
				Remote:           []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"},
				OutlierRejection: true,
			},
			results: map[string]Result{
				"192.168.1.1": successResult(2 * ms),
				"1.1.1.1":     successResult(20 * ms),
				"8.8.8.8":     successResult(60 * ms),
				// 9.9.9.9 falls through to default full-loss
			},
			wantGatewayLoss:  0,
			wantRemoteHasLat: []bool{true, true, false},
			wantLocalLen:     0,
			wantRemoteLen:    3,
			wantHasComposite: true,
			wantComposite:    40 * ms,
		},
		{
			name: "all remotes fail leaves composite absent",
			cfg: EngineConfig{
				Interval: time.Hour,
				Gateway:  "192.168.1.1",
				Remote:   []string{"1.1.1.1", "8.8.8.8"},
			},
			results: map[string]Result{
				"192.168.1.1": successResult(2 * ms),
			},
			wantGatewayLoss:  0,
			wantRemoteHasLat: []bool{false, false},
			wantLocalLen:     0,
			wantRemoteLen:    2,
			wantHasComposite: false,
		},
		{
			name: "gateway failure does not affect composite math",
			cfg: EngineConfig{
				Interval: time.Hour,
				Gateway:  "192.168.1.1",
				Remote:   []string{"1.1.1.1"},
			},
			results: map[string]Result{
				"1.1.1.1": successResult(50 * ms),
			},
			wantGatewayLoss:  1.0,
			wantRemoteHasLat: []bool{true},
			wantLocalLen:     0,
			wantRemoteLen:    1,
			wantHasComposite: true,
			wantComposite:    50 * ms,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			fp := newFakeProber(tt.results)
			eng := NewEngine(tt.cfg, fp.probe)

			snap := eng.cycle(context.Background())
			if snap == nil {
				t.Fatal("cycle returned nil snapshot")
			}
			if snap.Gateway.Target != tt.cfg.Gateway {
				t.Errorf("gateway target = %q, want %q", snap.Gateway.Target, tt.cfg.Gateway)
			}
			if snap.Gateway.LossRatio != tt.wantGatewayLoss {
				t.Errorf("gateway loss = %v, want %v", snap.Gateway.LossRatio, tt.wantGatewayLoss)
			}
			if len(snap.Local) != tt.wantLocalLen {
				t.Errorf("len(Local) = %d, want %d", len(snap.Local), tt.wantLocalLen)
			}
			if len(snap.Remote) != tt.wantRemoteLen {
				t.Fatalf("len(Remote) = %d, want %d", len(snap.Remote), tt.wantRemoteLen)
			}
			for i, want := range tt.wantRemoteHasLat {
				if snap.Remote[i].HasLatency != want {
					t.Errorf("Remote[%d].HasLatency = %v, want %v", i, snap.Remote[i].HasLatency, want)
				}
				if snap.Remote[i].Target != tt.cfg.Remote[i] {
					t.Errorf("Remote[%d].Target = %q, want %q", i, snap.Remote[i].Target, tt.cfg.Remote[i])
				}
			}
			if snap.HasRemoteComposite != tt.wantHasComposite {
				t.Errorf("HasRemoteComposite = %v, want %v", snap.HasRemoteComposite, tt.wantHasComposite)
			}
			if tt.wantHasComposite && snap.RemoteComposite != tt.wantComposite {
				t.Errorf("RemoteComposite = %v, want %v", snap.RemoteComposite, tt.wantComposite)
			}
			if !snap.EndedAt.After(snap.StartedAt) && !snap.EndedAt.Equal(snap.StartedAt) {
				t.Errorf("EndedAt %v before StartedAt %v", snap.EndedAt, snap.StartedAt)
			}

			expectedCalls := int64(1 + len(tt.cfg.Local) + len(tt.cfg.Remote))
			if got := fp.calls.Load(); got != expectedCalls {
				t.Errorf("probe calls = %d, want %d", got, expectedCalls)
			}
		})
	}
}

func TestEngineRunsImmediateCycleBeforeTickerInterval(t *testing.T) {
	cfg := EngineConfig{
		Interval: time.Hour, // ticker should not fire during the test
		Gateway:  "192.168.1.1",
		Remote:   []string{"1.1.1.1"},
	}
	fp := newFakeProber(map[string]Result{
		"192.168.1.1": successResult(1 * time.Millisecond),
		"1.1.1.1":     successResult(20 * time.Millisecond),
	})
	eng := NewEngine(cfg, fp.probe)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- eng.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for eng.Snapshot() == nil {
		if time.Now().After(deadline) {
			t.Fatal("no snapshot published within 2s of Run start")
		}
		time.Sleep(time.Millisecond)
	}

	snap := eng.Snapshot()
	if snap.Gateway.Target != cfg.Gateway {
		t.Errorf("gateway target = %q, want %q", snap.Gateway.Target, cfg.Gateway)
	}
	if !snap.HasRemoteComposite {
		t.Error("expected composite latency on first cycle")
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

func TestEngineCancellationDuringCycleDoesNotPublish(t *testing.T) {
	cfg := EngineConfig{
		Interval: time.Hour,
		Gateway:  "192.168.1.1",
		Remote:   []string{"1.1.1.1"},
	}
	fp := newFakeProber(map[string]Result{
		"192.168.1.1": successResult(time.Millisecond),
		"1.1.1.1":     successResult(time.Millisecond),
	})
	fp.hold = make(chan struct{})

	eng := NewEngine(cfg, fp.probe)
	ctx, cancel := context.WithCancel(context.Background())

	var (
		wg     sync.WaitGroup
		runErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		runErr = eng.Run(ctx)
	}()

	// Wait until the cycle has started (probes have been called) so we
	// know cancellation lands mid-cycle, then cancel and release the
	// fake so goroutines unblock.
	deadline := time.Now().Add(time.Second)
	for fp.calls.Load() == 0 {
		if time.Now().After(deadline) {
			cancel()
			close(fp.hold)
			wg.Wait()
			t.Fatal("probes never started")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	close(fp.hold)
	wg.Wait()

	if !errors.Is(runErr, context.Canceled) {
		t.Errorf("Run returned %v, want context.Canceled", runErr)
	}
	if snap := eng.Snapshot(); snap != nil {
		t.Errorf("expected no snapshot published, got %+v", snap)
	}
}

func TestEngineCancellationBeforeRunPublishesNothing(t *testing.T) {
	cfg := EngineConfig{
		Interval: time.Hour,
		Gateway:  "192.168.1.1",
		Remote:   []string{"1.1.1.1"},
	}
	fp := newFakeProber(map[string]Result{})
	fp.hold = make(chan struct{})
	close(fp.hold) // never block, but force the goroutine path

	eng := NewEngine(cfg, fp.probe)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancelled before Run

	err := eng.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run returned %v, want context.Canceled", err)
	}
	// First cycle still ran (probes are not gated on ctx pre-cycle), but
	// the post-cycle cancellation check must drop the snapshot.
	if snap := eng.Snapshot(); snap != nil {
		t.Errorf("expected no snapshot when context is pre-cancelled, got %+v", snap)
	}
}

func TestEngineRunPublishesUpdatedSnapshotOnTick(t *testing.T) {
	cfg := EngineConfig{
		Interval: 50 * time.Millisecond,
		Gateway:  "192.168.1.1",
		Remote:   []string{"1.1.1.1"},
	}

	var phase atomic.Int64
	eng := NewEngine(cfg, func(_ context.Context, target string, zone Zone) (Result, error) {
		mk := func(lat time.Duration) Result {
			return Result{
				Target:     target,
				Zone:       zone,
				Sent:       BurstSize,
				Received:   BurstSize,
				LossRatio:  0,
				Latency:    lat,
				HasLatency: true,
			}
		}
		switch phase.Load() {
		case 0:
			if zone == ZoneLocal {
				return mk(1 * time.Millisecond), nil
			}
			return mk(20 * time.Millisecond), nil
		default:
			if zone == ZoneLocal {
				return mk(2 * time.Millisecond), nil
			}
			return mk(40 * time.Millisecond), nil
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- eng.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for {
		snap := eng.Snapshot()
		if snap != nil && snap.HasRemoteComposite && snap.RemoteComposite == 20*time.Millisecond {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("Run returned %v, want context.Canceled", err)
			}
			t.Fatal("initial snapshot was not published")
		}
		time.Sleep(time.Millisecond)
	}

	phase.Store(1)
	deadline = time.Now().Add(2 * time.Second)
	for {
		snap := eng.Snapshot()
		if snap != nil && snap.HasRemoteComposite && snap.RemoteComposite == 40*time.Millisecond {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("Run returned %v, want context.Canceled", err)
			}
			t.Fatal("ticked snapshot was not published")
		}
		time.Sleep(time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

func TestEngineCycleBackfillsEmptyProbeResults(t *testing.T) {
	cfg := EngineConfig{
		Interval: time.Hour,
		Gateway:  "192.168.1.1",
		Local:    []string{"192.168.1.2"},
		Remote:   []string{"1.1.1.1"},
	}
	eng := NewEngine(cfg, func(context.Context, string, Zone) (Result, error) {
		return Result{}, errors.New("boom")
	})

	snap := eng.cycle(context.Background())
	if snap == nil {
		t.Fatal("cycle returned nil snapshot")
	}

	checks := []Result{snap.Gateway, snap.Local[0], snap.Remote[0]}
	wants := []struct {
		target string
		zone   Zone
	}{
		{target: cfg.Gateway, zone: ZoneLocal},
		{target: cfg.Local[0], zone: ZoneLocal},
		{target: cfg.Remote[0], zone: ZoneRemote},
	}
	for i, got := range checks {
		want := wants[i]
		if got.Target != want.target {
			t.Errorf("result[%d] target = %q, want %q", i, got.Target, want.target)
		}
		if got.Zone != want.zone {
			t.Errorf("result[%d] zone = %q, want %q", i, got.Zone, want.zone)
		}
		if got.Sent != BurstSize {
			t.Errorf("result[%d] sent = %d, want %d", i, got.Sent, BurstSize)
		}
		if got.LossRatio != 1.0 {
			t.Errorf("result[%d] loss = %v, want 1.0", i, got.LossRatio)
		}
		if got.HasLatency {
			t.Errorf("result[%d] HasLatency = true, want false", i)
		}
	}
}
