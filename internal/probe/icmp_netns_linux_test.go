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
exec "$0" -test.run='^TestBurstCrosstalk$' -test.v -test.count=1
`

func TestBurstCrosstalk(t *testing.T) {
	if os.Getenv(netnsInsideEnv) != "" {
		testBurstCrosstalk(t)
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
	cmd := exec.Command("unshare", "-rn", "sh", "-c", netnsScript, exe)
	cmd.Env = append(os.Environ(), netnsInsideEnv+"=1")
	out, err := cmd.CombinedOutput()
	t.Logf("namespaced run:\n%s", out)
	if err != nil {
		t.Fatalf("namespaced run failed: %v", err)
	}
}

func testBurstCrosstalk(t *testing.T) {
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
				dead, deadErr = Probe(ctx, tt.dead, ZoneRemote)
				elapsed = time.Since(start)
			}()

			// Let the dead burst reach its read loop before any live reply exists.
			time.Sleep(200 * time.Millisecond)
			live, liveErr := Probe(ctx, tt.live, ZoneLocal)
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
