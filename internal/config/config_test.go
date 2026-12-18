package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/boweeb/net-vitals/internal/probe"
)

func validConfig() *Config {
	return &Config{
		Interval: 30 * time.Second,
		Gateway:  "192.168.1.1",
		Zones: Zones{
			Local:  []string{"192.168.1.1"},
			Remote: []string{"1.1.1.1", "8.8.8.8"},
		},
		OutlierRejection: true,
		BindAddr:         "0.0.0.0",
		Port:             9876,
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(c *Config)
		wantErr bool
	}{
		{
			name:    "valid baseline",
			mutate:  func(c *Config) {},
			wantErr: false,
		},
		{
			name:    "zero interval is rejected",
			mutate:  func(c *Config) { c.Interval = 0 },
			wantErr: true,
		},
		{
			name:    "negative interval is rejected",
			mutate:  func(c *Config) { c.Interval = -1 * time.Second },
			wantErr: true,
		},
		{
			name:    "missing gateway is rejected",
			mutate:  func(c *Config) { c.Gateway = "" },
			wantErr: true,
		},
		{
			name:    "non-IP gateway is rejected",
			mutate:  func(c *Config) { c.Gateway = "gateway.local" },
			wantErr: true,
		},
		{
			name:    "IPv6 gateway is accepted",
			mutate:  func(c *Config) { c.Gateway = "fe80::1" },
			wantErr: false,
		},
		{
			name:    "non-IP local target is rejected",
			mutate:  func(c *Config) { c.Zones.Local = []string{"switch.lan"} },
			wantErr: true,
		},
		{
			name:    "empty local list is allowed",
			mutate:  func(c *Config) { c.Zones.Local = nil },
			wantErr: false,
		},
		{
			name:    "empty remote list is rejected",
			mutate:  func(c *Config) { c.Zones.Remote = nil },
			wantErr: true,
		},
		{
			name:    "non-IP remote target is rejected",
			mutate:  func(c *Config) { c.Zones.Remote = []string{"1.1.1.1", "dns.example"} },
			wantErr: true,
		},
		{
			name: "target limit is accepted",
			mutate: func(c *Config) {
				c.Zones.Local = nil
				c.Zones.Remote = slices.Repeat([]string{"1.1.1.1"}, maxTargets-1)
			},
			wantErr: false,
		},
		{
			name: "over the target limit is rejected",
			mutate: func(c *Config) {
				c.Zones.Local = []string{"192.168.1.2"}
				c.Zones.Remote = slices.Repeat([]string{"1.1.1.1"}, maxTargets-1)
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(cfg)
			err := cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoadValid(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	body := `
interval: 30s
gateway: 192.168.1.1
zones:
  local:
    - 192.168.1.1
  remote:
    - 1.1.1.1
    - 8.8.8.8
    - 9.9.9.9
    - 208.67.222.222
outlier_rejection: true
`
	path := writeTempConfig(t, body)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Interval != 30*time.Second {
		t.Errorf("Interval = %s, want 30s", cfg.Interval)
	}
	if cfg.Gateway != "192.168.1.1" {
		t.Errorf("Gateway = %q", cfg.Gateway)
	}
	if got := len(cfg.Zones.Remote); got != 4 {
		t.Errorf("len(Remote) = %d, want 4", got)
	}
	if !cfg.OutlierRejection {
		t.Errorf("OutlierRejection = false, want true")
	}
	if cfg.BindAddr != "0.0.0.0" {
		t.Errorf("BindAddr = %q, want default 0.0.0.0", cfg.BindAddr)
	}
	if cfg.Port != 9876 {
		t.Errorf("Port = %d, want default 9876", cfg.Port)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv(EnvBindAddr, "127.0.0.1")
	t.Setenv(EnvPort, "9100")

	body := `
interval: 5s
gateway: 10.0.0.1
zones:
  remote:
    - 1.1.1.1
`
	path := writeTempConfig(t, body)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BindAddr != "127.0.0.1" {
		t.Errorf("BindAddr = %q, want 127.0.0.1", cfg.BindAddr)
	}
	if cfg.Port != 9100 {
		t.Errorf("Port = %d, want 9100", cfg.Port)
	}
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv(EnvBindAddr, "")

	body := `
interval: 5s
gateway: 10.0.0.1
zones:
  remote:
    - 1.1.1.1
`
	path := writeTempConfig(t, body)

	t.Run("non-numeric port", func(t *testing.T) {
		t.Setenv(EnvPort, "abc")
		if _, err := Load(path); err == nil {
			t.Fatal("expected error for non-numeric port")
		}
	})
	t.Run("port out of range", func(t *testing.T) {
		t.Setenv(EnvPort, "70000")
		if _, err := Load(path); err == nil {
			t.Fatal("expected error for out-of-range port")
		}
	})
}

func TestLoadInvalidInterval(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	body := `
interval: nope
gateway: 10.0.0.1
zones:
  remote:
    - 1.1.1.1
`
	path := writeTempConfig(t, body)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for unparseable interval")
	}
}

func TestLoadMissingInterval(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	body := `
gateway: 10.0.0.1
zones:
  remote:
    - 1.1.1.1
`
	path := writeTempConfig(t, body)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for missing interval")
	}
}

func TestLoadMalformedYAML(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	body := "interval: [\n"
	path := writeTempConfig(t, body)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for malformed yaml")
	}
}

func TestLoadValidationError(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	body := `
interval: 5s
gateway: 10.0.0.1
zones:
  remote:
    - dns.example
`
	path := writeTempConfig(t, body)
	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error for non-IP remote target")
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestValidateNil(t *testing.T) {
	var cfg *Config
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for nil config")
	}
}

func TestLoadExampleConfig(t *testing.T) {
	t.Setenv(EnvBindAddr, "")
	t.Setenv(EnvPort, "")

	// configs/config.example.yaml relative to repo root; tests run from the
	// package directory, so walk up two levels.
	path := filepath.Join("..", "..", "configs", "config.example.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("example config not found: %v", err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("Load(%s): %v", path, err)
	}
}

// The target limit and the probe pacing are set apart; keep them consistent.
func TestTargetLimitFitsSendBudget(t *testing.T) {
	if got := maxTargets * probe.BurstSize * probe.SendGap; got > time.Second {
		t.Errorf("send schedule at the limit is %v, want at most 1s", got)
	}
}
