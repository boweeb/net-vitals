package probe

import (
	"testing"
	"time"
)

func TestComputeComposite(t *testing.T) {
	const ms = time.Millisecond

	res := func(target string, lat time.Duration, has bool) Result {
		return Result{
			Target:     target,
			Zone:       ZoneRemote,
			Sent:       BurstSize,
			Received:   BurstSize,
			Latency:    lat,
			HasLatency: has,
		}
	}

	tests := []struct {
		name    string
		remotes []Result
		outlier bool
		wantDur time.Duration
		wantHas bool
	}{
		{
			name:    "zero successful remotes",
			remotes: []Result{res("9.9.9.9", 0, false)},
			outlier: true,
			wantHas: false,
		},
		{
			name:    "single success plain mean",
			remotes: []Result{res("1.1.1.1", 50*ms, true), res("9.9.9.9", 0, false)},
			outlier: true,
			wantDur: 50 * ms,
			wantHas: true,
		},
		{
			name: "two successes plain mean",
			remotes: []Result{
				res("1.1.1.1", 30*ms, true),
				res("8.8.8.8", 50*ms, true),
			},
			outlier: true,
			wantDur: 40 * ms,
			wantHas: true,
		},
		{
			name: "three successes outlier rejection drops min and max",
			remotes: []Result{
				res("1.1.1.1", 10*ms, true),
				res("8.8.8.8", 30*ms, true),
				res("9.9.9.9", 100*ms, true),
			},
			outlier: true,
			wantDur: 30 * ms,
			wantHas: true,
		},
		{
			name: "three successes plain mean when outlier disabled",
			remotes: []Result{
				res("1.1.1.1", 10*ms, true),
				res("8.8.8.8", 30*ms, true),
				res("9.9.9.9", 100*ms, true),
			},
			outlier: false,
			wantDur: (10*ms + 30*ms + 100*ms) / 3,
			wantHas: true,
		},
		{
			name: "four successes outlier rejection averages middle two",
			remotes: []Result{
				res("1.1.1.1", 10*ms, true),
				res("8.8.8.8", 20*ms, true),
				res("9.9.9.9", 40*ms, true),
				res("208.67.222.222", 100*ms, true),
			},
			outlier: true,
			wantDur: 30 * ms,
			wantHas: true,
		},
		{
			name: "all-equal latencies survive trim",
			remotes: []Result{
				res("1.1.1.1", 25*ms, true),
				res("8.8.8.8", 25*ms, true),
				res("9.9.9.9", 25*ms, true),
			},
			outlier: true,
			wantDur: 25 * ms,
			wantHas: true,
		},
		{
			name: "mixed success and failure averages successes only",
			remotes: []Result{
				res("1.1.1.1", 20*ms, true),
				res("8.8.8.8", 0, false),
				res("9.9.9.9", 60*ms, true),
			},
			outlier: false,
			wantDur: 40 * ms,
			wantHas: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, has := computeComposite(tt.remotes, tt.outlier)
			if has != tt.wantHas {
				t.Fatalf("has = %v, want %v", has, tt.wantHas)
			}
			if has && got != tt.wantDur {
				t.Errorf("composite = %v, want %v", got, tt.wantDur)
			}
		})
	}
}
