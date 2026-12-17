// Command netvitals is the NetVitals exporter entrypoint.
//
// Loads and validates configuration, builds the probe engine, registers
// the Prometheus collector against an exporter-owned registry, serves
// /metrics, /healthz, and /readyz over HTTP, and shuts everything down
// cleanly on SIGINT or SIGTERM.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/boweeb/net-vitals/internal/config"
	"github.com/boweeb/net-vitals/internal/metrics"
	"github.com/boweeb/net-vitals/internal/probe"
	"github.com/boweeb/net-vitals/internal/server"
)

// shutdownTimeout bounds graceful HTTP shutdown so a wedged client cannot
// block process exit indefinitely.
const shutdownTimeout = 5 * time.Second

// Set at link time by goreleaser.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	configPath := flag.String("config", "configs/config.example.yaml", "path to config.yaml")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)
	logger.Info("netvitals starting", "version", version, "commit", commit, "date", date)

	if err := run(*configPath, logger); err != nil {
		logger.Error("netvitals exited with error", "err", err)
		os.Exit(1)
	}
}

// run owns the full process lifecycle so main can stay tiny and tests (or
// future signal-driven harnesses) can drive the same path with a
// pre-built context.
func run(configPath string, logger *slog.Logger) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	logger.Info("config loaded",
		"path", configPath,
		"interval", cfg.Interval,
		"gateway", cfg.Gateway,
		"local_targets", len(cfg.Zones.Local),
		"remote_targets", len(cfg.Zones.Remote),
		"outlier_rejection", cfg.OutlierRejection,
		"bind", net.JoinHostPort(cfg.BindAddr, strconv.Itoa(cfg.Port)),
	)

	engine := probe.NewEngine(probe.EngineConfig{
		Interval:         cfg.Interval,
		Gateway:          cfg.Gateway,
		Local:            cfg.Zones.Local,
		Remote:           cfg.Zones.Remote,
		OutlierRejection: cfg.OutlierRejection,
	}, probe.NewProber().Probe)

	registry := prometheus.NewRegistry()
	registry.MustRegister(metrics.NewCollector(engine))

	handler := server.NewHandler(registry, func() bool {
		return engine.Snapshot() != nil
	})

	httpSrv := &http.Server{
		Addr:              net.JoinHostPort(cfg.BindAddr, strconv.Itoa(cfg.Port)),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Cancel on SIGINT/SIGTERM so the engine and server share one shutdown
	// signal. signal.NotifyContext handles registration + cleanup.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup

	// Probe engine: Run blocks until ctx is cancelled, then returns
	// context.Canceled. That is the expected shutdown path.
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := engine.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("probe engine stopped with error", "err", err)
		}
	}()

	// HTTP server: ListenAndServe returns http.ErrServerClosed on graceful
	// shutdown; anything else is a real error.
	httpErrCh := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		logger.Info("http server listening", "addr", httpSrv.Addr)
		err := httpSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			httpErrCh <- err
			return
		}
		httpErrCh <- nil
	}()

	// Block until either a signal arrives or the HTTP server fails.
	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-httpErrCh:
		if err != nil {
			runErr = err
			logger.Error("http server failed", "err", err)
		}
		// Either way, fall through to coordinated shutdown.
		stop()
	}

	// Graceful HTTP shutdown with its own timeout context; the parent ctx
	// is already cancelled, so signal.NotifyContext won't block us.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown error", "err", err)
		if runErr == nil {
			runErr = err
		}
	}

	wg.Wait()
	logger.Info("netvitals stopped")
	return runErr
}
