package probe

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

// Set by the operator to opt in, and by the test itself once re-executed
// inside the namespace.
const (
	netnsOptInEnv  = "NETVITALS_NETNS_TEST"
	netnsInsideEnv = "NETVITALS_NETNS_INSIDE"
)

// The dummy interface black-holes traffic to the dead targets. A new netns
// starts with ping sockets disabled, so the range is opened for gid 0.
const netnsScript = `
set -eu
ip link set lo up
ip link add d0 type dummy
ip link set d0 up
ip addr add 10.9.0.1/24 dev d0
ip addr add fd09::1/64 dev d0 nodad
echo '0 0' > /proc/sys/net/ipv4/ping_group_range
exec "$0" -test.run="^$1\$" -test.v -test.count=1
`

func TestBurstCrosstalk(t *testing.T) { inNetns(t, testBurstCrosstalk) }

func TestBurstPacing(t *testing.T) { inNetns(t, testBurstPacing) }

func TestBurstShared(t *testing.T) { inNetns(t, testBurstShared) }

func TestBurstCancel(t *testing.T) { inNetns(t, testBurstCancel) }

// inNetns runs body by re-executing the calling test inside a new network
// namespace.
func inNetns(t *testing.T, body func(*testing.T)) {
	t.Helper()
	if os.Getenv(netnsInsideEnv) != "" {
		body(t)
		return
	}
	if os.Getenv(netnsOptInEnv) == "" {
		t.Skipf("set %s=1 to run live probes in a network namespace", netnsOptInEnv)
	}
	if out, err := exec.Command("unshare", "-rn", "true").CombinedOutput(); err != nil {
		t.Skipf("unprivileged user namespaces unavailable: %v: %s", err, out)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("unshare", "-rn", "sh", "-c", netnsScript, exe, t.Name())
	cmd.Env = append(os.Environ(), netnsInsideEnv+"=1")
	out, err := cmd.CombinedOutput()
	t.Logf("namespaced run:\n%s", out)
	if err != nil {
		t.Fatalf("namespaced run failed: %v", err)
	}
}

// Loopback replies are immediate, so any RTT near SendGap means the wait for
// a send slot was counted.
func testBurstPacing(t *testing.T) {
	start := time.Now()
	res, err := NewProber().Probe(context.Background(), "127.0.0.1", ZoneLocal)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if res.Received != BurstSize {
		t.Fatalf("received %d/%d", res.Received, BurstSize)
	}
	if res.Latency >= SendGap/2 {
		t.Errorf("latency %v, want under %v", res.Latency, SendGap/2)
	}
	if want := (BurstSize - 1) * SendGap; elapsed < want {
		t.Errorf("burst took %v, want at least %v of pacing", elapsed, want)
	}
}

// Concurrent probes on one Prober share its send schedule.
func testBurstShared(t *testing.T) {
	const probes = 4
	prober := NewProber()
	results := make([]Result, probes)
	errs := make([]error, probes)

	var wg sync.WaitGroup
	start := time.Now()
	for i := range probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = prober.Probe(context.Background(), "127.0.0.1", ZoneLocal)
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	for i := range probes {
		if errs[i] != nil || results[i].Received != BurstSize {
			t.Errorf("probe %d: received %d/%d, err %v", i, results[i].Received, BurstSize, errs[i])
		}
	}
	if want := (probes*BurstSize - 1) * SendGap; elapsed < want {
		t.Errorf("probes took %v, want at least %v of shared pacing", elapsed, want)
	}
}

// Cancellation ends a burst both while it waits for replies and while it
// waits for a send slot.
func testBurstCancel(t *testing.T) {
	cases := []struct {
		name, target string
		gap          time.Duration
		received     int
	}{
		{name: "awaiting replies", target: "10.9.0.2", gap: SendGap, received: 0},
		{name: "awaiting a slot", target: "127.0.0.1", gap: time.Minute, received: 1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(200*time.Millisecond, cancel)

			prober := &Prober{pace: &pacer{gap: tt.gap}}
			start := time.Now()
			res, err := prober.Probe(ctx, tt.target, ZoneRemote)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			if res.Received != tt.received {
				t.Errorf("received %d, want %d", res.Received, tt.received)
			}
			// Returning before the cancel would mean the burst never waited.
			if elapsed < 150*time.Millisecond || elapsed > time.Second {
				t.Errorf("burst returned after %v, want about 200ms", elapsed)
			}
		})
	}
}

func testBurstCrosstalk(t *testing.T) {
	prober := NewProber()
	cases := []struct {
		name, live, dead string
	}{
		{name: "ipv4", live: "127.0.0.1", dead: "10.9.0.2"},
		{name: "ipv6", live: "::1", dead: "fd09::2"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			var (
				wg      sync.WaitGroup
				dead    Result
				deadErr error
				elapsed time.Duration
			)
			wg.Add(1)
			go func() {
				defer wg.Done()
				start := time.Now()
				dead, deadErr = prober.Probe(ctx, tt.dead, ZoneRemote)
				elapsed = time.Since(start)
			}()

			// Let the dead burst reach its read loop before any live reply exists.
			time.Sleep(200 * time.Millisecond)
			live, liveErr := prober.Probe(ctx, tt.live, ZoneLocal)
			wg.Wait()

			if liveErr != nil || deadErr != nil {
				t.Fatalf("probe errors: live=%v dead=%v", liveErr, deadErr)
			}
			if live.Received != BurstSize {
				t.Errorf("live %s: received %d/%d", tt.live, live.Received, BurstSize)
			}
			// An early return means nothing was sent, which would pass vacuously.
			if elapsed < 900*time.Millisecond {
				t.Errorf("dead %s: burst returned after %v, want it to wait out the deadline", tt.dead, elapsed)
			}
			if dead.Received != 0 || dead.LossRatio != 1 || dead.HasLatency {
				t.Errorf("dead %s: received %d/%d, want full loss", tt.dead, dead.Received, BurstSize)
			}
		})
	}
}
