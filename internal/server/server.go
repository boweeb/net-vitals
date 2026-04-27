// Package server provides the NetVitals HTTP surface.
//
// Day 5 scope: build a small http.Handler exposing /metrics (via promhttp
// against an exporter-owned registry), /healthz (liveness), and /readyz
// (true once the probe engine has published its first complete cycle).
// Process lifecycle, signal handling, and graceful shutdown live in
// cmd/netvitals (see docs/PLAN.md).
package server

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// ReadyFunc reports whether the exporter is ready to serve meaningful
// metrics. It is true once the probe engine has produced at least one
// complete cycle snapshot. Keeping readiness as a closure avoids leaking
// engine internals into this package.
type ReadyFunc func() bool

// NewHandler returns the exporter HTTP handler. The supplied registry is
// the only source for /metrics so default-global state cannot leak in.
// ready is invoked on every /readyz request.
func NewHandler(reg *prometheus.Registry, ready ReadyFunc) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		Registry: reg,
	}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if ready != nil && ready() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready\n"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("not ready\n"))
	})
	return mux
}
