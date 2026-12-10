package config

import "testing"

func TestLoadObservability(t *testing.T) {
	t.Run("defaults disabled with safe local endpoint", func(t *testing.T) {
		cfg, err := loadObservability()
		if err != nil {
			t.Fatalf("loadObservability err=%v", err)
		}
		if cfg.Enabled {
			t.Fatal("expected XLH_OTEL_ENABLED default false")
		}
		if cfg.OTLPEndpoint != "http://127.0.0.1:4318" || cfg.ServiceName != "xiaolanhe" || cfg.SampleRatio != 1.0 {
			t.Fatalf("unexpected defaults: %+v", cfg)
		}
	})

	t.Run("accepts valid overrides", func(t *testing.T) {
		t.Setenv("XLH_OTEL_ENABLED", "true")
		t.Setenv("XLH_OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318/")
		t.Setenv("XLH_OTEL_SERVICE_NAME", "xiaolanhe-local")
		t.Setenv("XLH_OTEL_SAMPLE_RATIO", "0.5")

		cfg, err := loadObservability()
		if err != nil {
			t.Fatalf("loadObservability err=%v", err)
		}
		if !cfg.Enabled || cfg.OTLPEndpoint != "http://127.0.0.1:4318" || cfg.ServiceName != "xiaolanhe-local" || cfg.SampleRatio != 0.5 {
			t.Fatalf("unexpected overrides: %+v", cfg)
		}
	})

	t.Run("rejects invalid ratio or endpoint", func(t *testing.T) {
		t.Setenv("XLH_OTEL_SAMPLE_RATIO", "1.5")
		if _, err := loadObservability(); err == nil {
			t.Fatal("expected error for sample ratio > 1")
		}
		t.Setenv("XLH_OTEL_SAMPLE_RATIO", "1.0")
		t.Setenv("XLH_OTEL_EXPORTER_OTLP_ENDPOINT", "ftp://bad-scheme")
		if _, err := loadObservability(); err == nil {
			t.Fatal("expected error for non-http OTLP endpoint")
		}
	})
}
