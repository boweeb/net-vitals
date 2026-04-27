package status

import (
	"testing"
	"time"

	"github.com/boweeb/net-vitals/internal/probe"
)

const ms = time.Millisecond

func successResult(target string, zone probe.Zone, lat time.Duration) probe.Result {
	return probe.Result{
		Target:     target,
		Zone:       zone,
		Sent:       probe.BurstSize,
		Received:   probe.BurstSize,
		LossRatio:  0,
		Latency:    lat,
		HasLatency: true,
	}
}

func partialLossResult(target string, zone probe.Zone, recv int, lat time.Duration) probe.Result {
	return probe.Result{
		Target:     target,
		Zone:       zone,
		Sent:       probe.BurstSize,
		Received:   recv,
		LossRatio:  float64(probe.BurstSize-recv) / float64(probe.BurstSize),
		Latency:    lat,
		HasLatency: recv > 0,
	}
}

func fullLossResult(target string, zone probe.Zone) probe.Result {
	return probe.Result{
		Target:    target,
		Zone:      zone,
		Sent:      probe.BurstSize,
		Received:  0,
		LossRatio: 1.0,
	}
}

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name string
		snap *probe.Snapshot
		want Code
	}{
		{
			name: "online: gateway and all remotes ok, low latency",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
					successResult("8.8.8.8", probe.ZoneRemote, 30*ms),
				},
				RemoteComposite:    25 * ms,
				HasRemoteComposite: true,
			},
			want: CodeOnline,
		},
		{
			name: "local down: gateway zero replies",
			snap: &probe.Snapshot{
				Gateway: fullLossResult("192.168.1.1", probe.ZoneLocal),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
				},
				RemoteComposite:    20 * ms,
				HasRemoteComposite: true,
			},
			want: CodeLocalDown,
		},
		{
			name: "local down takes precedence over remote outage",
			snap: &probe.Snapshot{
				Gateway: fullLossResult("192.168.1.1", probe.ZoneLocal),
				Remote: []probe.Result{
					fullLossResult("1.1.1.1", probe.ZoneRemote),
					fullLossResult("8.8.8.8", probe.ZoneRemote),
				},
			},
			want: CodeLocalDown,
		},
		{
			name: "internet outage: gateway ok, all remotes full loss",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					fullLossResult("1.1.1.1", probe.ZoneRemote),
					fullLossResult("8.8.8.8", probe.ZoneRemote),
				},
			},
			want: CodeInternetOutage,
		},
		{
			name: "degraded: partial remote failure",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 20*ms),
					fullLossResult("8.8.8.8", probe.ZoneRemote),
				},
				RemoteComposite:    20 * ms,
				HasRemoteComposite: true,
			},
			want: CodeDegraded,
		},
		{
			name: "degraded: any remote with partial loss flags loss",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					partialLossResult("1.1.1.1", probe.ZoneRemote, 3, 20*ms),
					successResult("8.8.8.8", probe.ZoneRemote, 30*ms),
				},
				RemoteComposite:    25 * ms,
				HasRemoteComposite: true,
			},
			want: CodeDegraded,
		},
		{
			name: "degraded: composite latency just above 250ms threshold",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 251*ms),
				},
				RemoteComposite:    251 * ms,
				HasRemoteComposite: true,
			},
			want: CodeDegraded,
		},
		{
			name: "online: composite latency exactly at 250ms is not degraded",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 250*ms),
				},
				RemoteComposite:    250 * ms,
				HasRemoteComposite: true,
			},
			want: CodeOnline,
		},
		{
			name: "online: composite latency just below threshold",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote: []probe.Result{
					successResult("1.1.1.1", probe.ZoneRemote, 249*ms),
				},
				RemoteComposite:    249 * ms,
				HasRemoteComposite: true,
			},
			want: CodeOnline,
		},
		{
			name: "online: no remotes configured (composite absent), gateway ok",
			snap: &probe.Snapshot{
				Gateway: successResult("192.168.1.1", probe.ZoneLocal, 2*ms),
				Remote:  nil,
			},
			want: CodeOnline,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := Evaluate(tt.snap)
			if got != tt.want {
				t.Errorf("Evaluate = %d (%s), want %d (%s)",
					got, got, tt.want, tt.want)
			}
		})
	}
}

func TestCodeString(t *testing.T) {
	cases := []struct {
		code Code
		want string
	}{
		{CodeOnline, "ONLINE"},
		{CodeDegraded, "DEGRADED"},
		{CodeLocalDown, "LOCAL DOWN"},
		{CodeInternetOutage, "INTERNET OUTAGE"},
		{Code(99), "UNKNOWN"},
	}
	for _, tt := range cases {
		if got := tt.code.String(); got != tt.want {
			t.Errorf("Code(%d).String() = %q, want %q", tt.code, got, tt.want)
		}
	}
}
