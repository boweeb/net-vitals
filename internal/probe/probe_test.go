package probe

import (
	"context"
	"testing"
	"time"
)

func TestAggregate(t *testing.T) {
	const ms = time.Millisecond

	tests := []struct {
		name        string
		target      string
		zone        Zone
		sent        int
		rtts        []time.Duration
		wantRecv    int
		wantLoss    float64
		wantLatency time.Duration
		wantHasLat  bool
	}{
		{
			name:        "full success",
			target:      "1.1.1.1",
			zone:        ZoneRemote,
			sent:        BurstSize,
			rtts:        []time.Duration{10 * ms, 20 * ms, 30 * ms, 40 * ms},
			wantRecv:    4,
			wantLoss:    0.0,
			wantLatency: 25 * ms,
			wantHasLat:  true,
		},
		{
			name:        "partial loss",
			target:      "1.1.1.1",
			zone:        ZoneRemote,
			sent:        BurstSize,
			rtts:        []time.Duration{10 * ms, 30 * ms, 50 * ms},
			wantRecv:    3,
			wantLoss:    0.25,
			wantLatency: 30 * ms,
			wantHasLat:  true,
		},
		{
			name:        "single reply",
			target:      "192.168.1.1",
			zone:        ZoneLocal,
			sent:        BurstSize,
			rtts:        []time.Duration{42 * ms},
			wantRecv:    1,
			wantLoss:    0.75,
			wantLatency: 42 * ms,
			wantHasLat:  true,
		},
		{
			name:        "total loss",
			target:      "9.9.9.9",
			zone:        ZoneRemote,
			sent:        BurstSize,
			rtts:        nil,
			wantRecv:    0,
			wantLoss:    1.0,
			wantLatency: 0,
			wantHasLat:  false,
		},
		{
			name:        "timeout error reported as full loss",
			target:      "8.8.8.8",
			zone:        ZoneRemote,
			sent:        BurstSize,
			rtts:        []time.Duration{},
			wantRecv:    0,
			wantLoss:    1.0,
			wantLatency: 0,
			wantHasLat:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := aggregate(tt.target, tt.zone, tt.sent, tt.rtts)

			if got.Target != tt.target {
				t.Errorf("Target = %q, want %q", got.Target, tt.target)
			}
			if got.Zone != tt.zone {
				t.Errorf("Zone = %q, want %q", got.Zone, tt.zone)
			}
			if got.Sent != tt.sent {
				t.Errorf("Sent = %d, want %d", got.Sent, tt.sent)
			}
			if got.Received != tt.wantRecv {
				t.Errorf("Received = %d, want %d", got.Received, tt.wantRecv)
			}
			if got.LossRatio != tt.wantLoss {
				t.Errorf("LossRatio = %v, want %v", got.LossRatio, tt.wantLoss)
			}
			if got.HasLatency != tt.wantHasLat {
				t.Errorf("HasLatency = %v, want %v", got.HasLatency, tt.wantHasLat)
			}
			if got.Latency != tt.wantLatency {
				t.Errorf("Latency = %v, want %v", got.Latency, tt.wantLatency)
			}
		})
	}
}

func TestAggregateZeroSent(t *testing.T) {
	got := aggregate("0.0.0.0", ZoneLocal, 0, nil)
	if got.Sent != 0 || got.Received != 0 || got.LossRatio != 0 || got.HasLatency {
		t.Errorf("zero-sent aggregate = %+v, want empty Result", got)
	}
}

func TestProbeRejectsNonIPLiteral(t *testing.T) {
	_, err := NewProber().Probe(context.Background(), "not-an-ip", ZoneRemote)
	if err == nil {
		t.Fatal("expected error for non-IP target, got nil")
	}
}

func TestProbeRejectsEmptyTarget(t *testing.T) {
	_, err := NewProber().Probe(context.Background(), "", ZoneRemote)
	if err == nil {
		t.Fatal("expected error for empty target, got nil")
	}
}
