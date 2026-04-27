package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// constCollector emits one fixed gauge so /metrics output is predictable
// without needing a probe.Engine.
type constCollector struct {
	desc *prometheus.Desc
}

func newConstCollector() *constCollector {
	return &constCollector{
		desc: prometheus.NewDesc("netvitals_test_metric", "test metric", nil, nil),
	}
}

func (c *constCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }
func (c *constCollector) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, 1)
}

// TestHealthzAlwaysOK pins liveness as a thin signal: if the process can
// answer, it is alive regardless of probe state.
func TestHealthzAlwaysOK(t *testing.T) {
	h := NewHandler(prometheus.NewRegistry(), func() bool { return false })

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "ok") {
		t.Errorf("body = %q, want to contain \"ok\"", rr.Body.String())
	}
}

// TestReadyzReflectsReadyFunc proves readiness flips with the closure so
// the collector's "no synthetic zero" rule stays paired with an explicit
// not-ready signal during startup.
func TestReadyzReflectsReadyFunc(t *testing.T) {
	var ready atomic.Bool
	h := NewHandler(prometheus.NewRegistry(), ready.Load)

	// Not ready: 503.
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("not-ready status = %d, want 503", rr.Code)
	}

	// Flip and try again.
	ready.Store(true)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusOK {
		t.Errorf("ready status = %d, want 200", rr.Code)
	}
}

// TestMetricsServesRegistry verifies /metrics serves the supplied
// registry and ignores the default global registry.
func TestMetricsServesRegistry(t *testing.T) {
	reg := prometheus.NewRegistry()
	reg.MustRegister(newConstCollector())
	h := NewHandler(reg, func() bool { return true })

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "netvitals_test_metric 1") {
		t.Errorf("body missing test metric:\n%s", body)
	}
	// Default global registry's go_* metrics must not leak through.
	if strings.Contains(body, "go_goroutines") {
		t.Errorf("body unexpectedly contains default-registry metric:\n%s", body)
	}
}

// TestNilReadyFuncReportsNotReady guards a defensive default so a
// misconfigured handler does not falsely advertise readiness.
func TestNilReadyFuncReportsNotReady(t *testing.T) {
	h := NewHandler(prometheus.NewRegistry(), nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rr.Code)
	}
}
