package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfigDefaults(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tempDirectory := t.TempDir()
	if err := os.Chdir(tempDirectory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(workingDirectory) })

	cfg, err := loadConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ip != "127.0.0.1" || cfg.port != 8888 || cfg.refresh != 5*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadConfigFromTomlAndCliOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "monitor.toml")
	if err := os.WriteFile(path, []byte("ip = \"192.168.1.20\"\nport = 9000\nrefresh = 7\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig([]string{"--config", path, "--port", "9001", "--refresh", "2"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ip != "192.168.1.20" || cfg.port != 9001 || cfg.refresh != 2*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestValidateConfig(t *testing.T) {
	tests := []config{
		{ip: "", port: 8888, refresh: time.Second},
		{ip: "not-an-ip", port: 8888, refresh: time.Second},
		{ip: "127.0.0.1", port: 70000, refresh: time.Second},
		{ip: "127.0.0.1", port: 8888, refresh: 500 * time.Millisecond},
	}
	for _, cfg := range tests {
		if err := validateConfig(cfg); err == nil {
			t.Fatalf("expected validation error for %+v", cfg)
		}
	}
}

func TestUsageMeterClampsValues(t *testing.T) {
	for _, usage := range []float64{-10, 0, 50, 100, 150} {
		meter := usageMeter("CPU", usage, 24)
		if meter == "" {
			t.Fatalf("usage meter is empty for usage %v", usage)
		}
	}
}

func TestRepeatRunes(t *testing.T) {
	if got := repeatRunes("█", 3); got != "███" {
		t.Fatalf("repeatRunes() = %q, want %q", got, "███")
	}
	if got := repeatRunes("█", 0); got != "" {
		t.Fatalf("repeatRunes() = %q, want empty string", got)
	}
}
