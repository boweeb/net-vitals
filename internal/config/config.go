// Package config holds NetVitals configuration types, loading, and validation.
//
// Day 0: only package boundaries and a placeholder type exist. The real
// schema, YAML parsing, env-var overrides, and IP-literal validation land in
// Day 1 (see docs/day-1.md).
package config

// Placeholder exists so the package compiles before Day 1 introduces the real
// Config type. It carries no fields by design.
type Placeholder struct{}

// TODO(day-1): define Config with interval, gateway, zones.local,
// zones.remote, and outlier_rejection. Add Load(path string) (*Config, error)
// and Validate() that enforces IP-literal targets and a positive interval.
