// Command netvitals is the NetVitals exporter entrypoint.
//
// Day 0: the entrypoint is a thin stub. It accepts a -config flag, logs a
// startup message, and exits cleanly. Real configuration loading, probing,
// and metrics serving are added in later phases.
package main

import (
	"flag"
	"log"

	"github.com/boweeb/net-vitals/internal/config"
)

func main() {
	configPath := flag.String("config", "configs/config.example.yaml", "path to config.yaml")
	flag.Parse()

	log.Printf("netvitals: starting (config=%s)", *configPath)

	// TODO(day-1): load and validate configuration via config.Load.
	_ = config.Placeholder{}

	log.Printf("netvitals: stub exit (no probe engine yet)")
}
