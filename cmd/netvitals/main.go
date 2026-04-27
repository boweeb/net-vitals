// Command netvitals is the NetVitals exporter entrypoint.
//
// Day 1: load and validate configuration on startup, then exit cleanly. The
// probe engine, metrics collector, and HTTP server are wired in later phases.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/boweeb/net-vitals/internal/config"
)

func main() {
	configPath := flag.String("config", "configs/config.example.yaml", "path to config.yaml")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Printf("netvitals: config error: %v", err)
		os.Exit(1)
	}

	log.Printf(
		"netvitals: config loaded (path=%s interval=%s gateway=%s local=%d remote=%d outlier_rejection=%t bind=%s:%d)",
		*configPath,
		cfg.Interval,
		cfg.Gateway,
		len(cfg.Zones.Local),
		len(cfg.Zones.Remote),
		cfg.OutlierRejection,
		cfg.BindAddr,
		cfg.Port,
	)

	// TODO(day-5): wire the probe.Engine, metrics collector, and HTTP
	// server together; the engine library landed in Day 3.
	log.Printf("netvitals: stub exit (engine not yet wired into main)")
}
