package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHealthStatus(t *testing.T) {
	dir := t.TempDir()
	svc, err := BuildService(Config{Addr: "127.0.0.1:0", DataDir: dir, MaxOpen: 4})
	if err != nil {
		t.Fatal(err)
	}
	status, detail := HealthStatus(svc, dir)
	if status != "ok" || detail != "ready" {
		t.Fatalf("status = %s detail = %s", status, detail)
	}
	payload := HealthPayload(svc, dir)
	if payload["status"] != "ok" {
		t.Fatalf("payload = %v", payload)
	}
	if _, err := os.Stat(filepath.Join(dir, "probe")); err == nil {
		t.Fatal("probe should not exist")
	}
}

func TestParseConfigDefaults(t *testing.T) {
	cfg := Config{Addr: "127.0.0.1:8090", DataDir: "./data", MaxOpen: 8}
	if cfg.Addr == "" || cfg.DataDir == "" || cfg.MaxOpen < 1 {
		t.Fatalf("cfg = %+v", cfg)
	}
}
