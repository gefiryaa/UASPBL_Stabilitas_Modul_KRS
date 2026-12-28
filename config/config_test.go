package config

import (
	"testing"
)

func TestLoadDefaultConfig(t *testing.T) {
	t.Setenv("APP_NAME", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("PORT", "")
	t.Setenv("KRS_QUEUE", "")
	t.Setenv("WORKER_CONCURRENCY", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if cfg.AppName != "KRSFlow" {
		t.Errorf("expected AppName KRSFlow, got %s", cfg.AppName)
	}

	if cfg.Port != "3000" {
		t.Errorf("expected Port 3000, got %s", cfg.Port)
	}

	if cfg.KRSQueue != "krs.submission" {
		t.Errorf("unexpected queue: %s", cfg.KRSQueue)
	}

	if cfg.WorkerConcurrency != 5 {
		t.Errorf("expected concurrency 5, got %d", cfg.WorkerConcurrency)
	}
}

func TestLoadInvalidWorkerConcurrency(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "abc")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for invalid WORKER_CONCURRENCY")
	}
}
