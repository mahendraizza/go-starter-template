package config

import (
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		App:  AppConfig{Env: "development"},
		HTTP: HTTPConfig{Addr: ":8080", MaxBodyBytes: 1024},
		DB: DBConfig{
			DatabaseURL:           Secret("postgres://example"),
			MaxConns:              10,
			MinConns:              1,
			MinIdleConns:          1,
			QueryExecMode:         "cache_statement",
			MaxConnLifetime:       time.Hour,
			MaxConnLifetimeJitter: time.Minute,
			MaxConnIdleTime:       time.Minute,
			HealthCheckPeriod:     time.Second,
			SlowQueryThreshold:    time.Millisecond,
			IdempotencyTTL:        time.Hour,
		},
		Auth:     AuthConfig{Issuer: "iss", Audience: "aud", KeyID: "k1", PublicKey: "abcd"},
		Ops:      OpsConfig{Addr: ":9090"},
		Pprof:    PprofConfig{Enabled: false, Addr: "127.0.0.1:6060"},
		Shutdown: ShutdownConfig{PreDrainDelay: time.Second},
	}
}

func TestValidateValid(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRejectsBadPoolBounds(t *testing.T) {
	cfg := validConfig()
	cfg.DB.MinConns = cfg.DB.MaxConns + 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateRejectsBadQueryMode(t *testing.T) {
	cfg := validConfig()
	cfg.DB.QueryExecMode = "prepared"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateRequiresAuthKeys(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.KeyID = ""
	cfg.Auth.PublicKey = ""
	cfg.Auth.Keyring = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateRejectsBadEnv(t *testing.T) {
	cfg := validConfig()
	cfg.App.Env = "staging"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}
