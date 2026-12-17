// Package config holds NetVitals configuration types, loading, and validation.
//
// Defines the Config schema, loads YAML from disk, applies environment
// overrides for the HTTP bind, and validates inputs at the boundary.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

// Environment variables that override the HTTP bind.
const (
	EnvBindAddr = "NETVITALS_BIND_ADDR"
	EnvPort     = "NETVITALS_PORT"

	defaultBindAddr = "0.0.0.0"
	defaultPort     = 9876

	// maxTargets bounds the gateway plus both zones. Sends are paced, so
	// this keeps a cycle's send schedule short against the probe deadline.
	maxTargets = 25
)

// Zones holds the two probe zones. Targets must be IP literals — DNS lookups
// during outages are not allowed.
type Zones struct {
	Local  []string `yaml:"local"`
	Remote []string `yaml:"remote"`
}

// Config is the full NetVitals configuration. The HTTP bind fields are
// populated from the environment, not the YAML file.
type Config struct {
	Interval         time.Duration `yaml:"interval"`
	Gateway          string        `yaml:"gateway"`
	Zones            Zones         `yaml:"zones"`
	OutlierRejection bool          `yaml:"outlier_rejection"`

	// Populated by Load from EnvBindAddr / EnvPort. Not parsed from YAML.
	BindAddr string `yaml:"-"`
	Port     int    `yaml:"-"`
}

// rawConfig mirrors Config but treats Interval as a string so we can use
// time.ParseDuration and produce a clear error.
type rawConfig struct {
	Interval         string `yaml:"interval"`
	Gateway          string `yaml:"gateway"`
	Zones            Zones  `yaml:"zones"`
	OutlierRejection bool   `yaml:"outlier_rejection"`
}

// Load reads the YAML file at path, applies environment overrides for the
// HTTP bind, and validates the result. It returns the validated Config or an
// error describing the first problem encountered.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	cfg := &Config{
		Gateway:          raw.Gateway,
		Zones:            raw.Zones,
		OutlierRejection: raw.OutlierRejection,
	}

	if raw.Interval == "" {
		return nil, errors.New("config: interval is required")
	}
	dur, err := time.ParseDuration(raw.Interval)
	if err != nil {
		return nil, fmt.Errorf("config: invalid interval %q: %w", raw.Interval, err)
	}
	cfg.Interval = dur

	if err := applyBindEnv(cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// applyBindEnv reads NETVITALS_BIND_ADDR and NETVITALS_PORT, falling back to
// defaults when unset.
func applyBindEnv(cfg *Config) error {
	addr := os.Getenv(EnvBindAddr)
	if addr == "" {
		addr = defaultBindAddr
	}
	cfg.BindAddr = addr

	portStr := os.Getenv(EnvPort)
	if portStr == "" {
		cfg.Port = defaultPort
		return nil
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("config: invalid %s %q: %w", EnvPort, portStr, err)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("config: %s %d out of range (1-65535)", EnvPort, port)
	}
	cfg.Port = port
	return nil
}

// Validate enforces the boundary invariants: positive interval, IP-literal
// gateway, and IP-literal remote targets. Local targets are likewise required
// to be IP literals when present; an empty local list is allowed because the
// explicit gateway is the only mandatory local probe.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("config: nil")
	}
	if c.Interval <= 0 {
		return fmt.Errorf("config: interval must be positive, got %s", c.Interval)
	}
	if c.Gateway == "" {
		return errors.New("config: gateway is required")
	}
	if net.ParseIP(c.Gateway) == nil {
		return fmt.Errorf("config: gateway %q is not an IP literal", c.Gateway)
	}
	for i, ip := range c.Zones.Local {
		if net.ParseIP(ip) == nil {
			return fmt.Errorf("config: zones.local[%d] %q is not an IP literal", i, ip)
		}
	}
	if len(c.Zones.Remote) == 0 {
		return errors.New("config: zones.remote must list at least one IP literal")
	}
	if n := 1 + len(c.Zones.Local) + len(c.Zones.Remote); n > maxTargets {
		return fmt.Errorf("config: %d targets including the gateway, at most %d allowed", n, maxTargets)
	}
	for i, ip := range c.Zones.Remote {
		if net.ParseIP(ip) == nil {
			return fmt.Errorf("config: zones.remote[%d] %q is not an IP literal", i, ip)
		}
	}
	return nil
}
