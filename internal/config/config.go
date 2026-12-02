package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Secret membungkus nilai sensitif agar tidak pernah tercetak.
type Secret string

func (s Secret) Reveal() string { return string(s) }
func (s Secret) String() string { return "[REDACTED]" }
func (s Secret) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	DB       DBConfig
	Auth     AuthConfig
	Ops      OpsConfig
	Pprof    PprofConfig
	Shutdown ShutdownConfig
}

type AppConfig struct {
	Env string `env:"APP_ENV" envDefault:"development"`
}

type HTTPConfig struct {
	Addr               string   `env:"HTTP_ADDR" envDefault:":8080"`
	MaxBodyBytes       int64    `env:"HTTP_MAX_BODY_BYTES" envDefault:"1048576"`
	CORSAllowedOrigins []string `env:"HTTP_CORS_ALLOWED_ORIGINS" envSeparator:","`
}

type DBConfig struct {
	DatabaseURL           Secret        `env:"DATABASE_URL,required"`
	MigrationDatabaseURL  Secret        `env:"MIGRATION_DATABASE_URL"`
	MaxConns              int32         `env:"DB_MAX_CONNS" envDefault:"25"`
	MinConns              int32         `env:"DB_MIN_CONNS" envDefault:"5"`
	MinIdleConns          int32         `env:"DB_MIN_IDLE_CONNS" envDefault:"5"`
	QueryExecMode         string        `env:"DB_QUERY_EXEC_MODE" envDefault:"cache_statement"`
	MaxConnLifetime       time.Duration `env:"DB_MAX_CONN_LIFETIME" envDefault:"30m"`
	MaxConnLifetimeJitter time.Duration `env:"DB_MAX_CONN_LIFETIME_JITTER" envDefault:"5m"`
	MaxConnIdleTime       time.Duration `env:"DB_MAX_CONN_IDLE_TIME" envDefault:"5m"`
	HealthCheckPeriod     time.Duration `env:"DB_HEALTH_CHECK_PERIOD" envDefault:"15s"`
	SlowQueryThreshold    time.Duration `env:"DB_SLOW_QUERY_THRESHOLD" envDefault:"100ms"`
	IdempotencyTTL        time.Duration `env:"IDEMPOTENCY_TTL" envDefault:"24h"`
}

type AuthConfig struct {
	Issuer     string `env:"AUTH_ISSUER" envDefault:"go-service-starter"`
	Audience   string `env:"AUTH_AUDIENCE" envDefault:"go-service-starter-api"`
	Keyring    string `env:"AUTH_KEYRING"`
	KeyID      string `env:"AUTH_KEY_ID"`
	PublicKey  string `env:"AUTH_PUBLIC_KEY"`
	PrivateKey Secret `env:"AUTH_PRIVATE_KEY"`
}

type OpsConfig struct {
	Addr string `env:"OPS_ADDR" envDefault:"0.0.0.0:9090"`
}

type PprofConfig struct {
	Enabled bool   `env:"PPROF_ENABLED" envDefault:"false"`
	Addr    string `env:"PPROF_ADDR" envDefault:"127.0.0.1:6060"`
}

type ShutdownConfig struct {
	PreDrainDelay time.Duration `env:"SHUTDOWN_PRE_DRAIN_DELAY" envDefault:"5s"`
}

// MigrationConfig hanya memuat konfigurasi yang dibutuhkan cmd/migrate.
type MigrationConfig struct {
	DatabaseURL          Secret `env:"DATABASE_URL,required"`
	MigrationDatabaseURL Secret `env:"MIGRATION_DATABASE_URL"`
}

// LoadMigration membaca DATABASE_URL dan MIGRATION_DATABASE_URL tanpa
// mewajibkan konfigurasi auth/HTTP.
func LoadMigration() (MigrationConfig, error) {
	cfg, err := env.ParseAs[MigrationConfig]()
	if err != nil {
		return MigrationConfig{}, fmt.Errorf("parse migration env: %w", err)
	}
	if strings.TrimSpace(cfg.DatabaseURL.Reveal()) == "" {
		return MigrationConfig{}, errors.New("DATABASE_URL is required")
	}
	return cfg, nil
}

// Load membaca ENV dan memvalidasi konfigurasi secara fail-fast.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse env: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
}

func (c Config) Validate() error {
	var errsList []error

	switch c.App.Env {
	case "development", "test", "production":
	default:
		errsList = append(errsList, fmt.Errorf("APP_ENV must be development, test, or production"))
	}

	if strings.TrimSpace(c.HTTP.Addr) == "" {
		errsList = append(errsList, errors.New("HTTP_ADDR is required"))
	}
	if c.HTTP.MaxBodyBytes <= 0 {
		errsList = append(errsList, errors.New("HTTP_MAX_BODY_BYTES must be > 0"))
	}

	if strings.TrimSpace(c.DB.DatabaseURL.Reveal()) == "" {
		errsList = append(errsList, errors.New("DATABASE_URL is required"))
	}
	if c.DB.MaxConns <= 0 {
		errsList = append(errsList, errors.New("DB_MAX_CONNS must be > 0"))
	}
	if c.DB.MinConns < 0 || c.DB.MinConns > c.DB.MaxConns {
		errsList = append(errsList, fmt.Errorf("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS (got %d)", c.DB.MinConns))
	}
	if c.DB.MinIdleConns < 0 || c.DB.MinIdleConns > c.DB.MaxConns {
		errsList = append(errsList, fmt.Errorf("DB_MIN_IDLE_CONNS must be between 0 and DB_MAX_CONNS (got %d)", c.DB.MinIdleConns))
	}
	if c.DB.MaxConnLifetime <= 0 || c.DB.MaxConnIdleTime <= 0 || c.DB.HealthCheckPeriod <= 0 {
		errsList = append(errsList, errors.New("DB_MAX_CONN_LIFETIME, DB_MAX_CONN_IDLE_TIME, and DB_HEALTH_CHECK_PERIOD must be > 0"))
	}
	if c.DB.MaxConnLifetimeJitter < 0 || c.DB.MaxConnLifetimeJitter >= c.DB.MaxConnLifetime {
		errsList = append(errsList, errors.New("DB_MAX_CONN_LIFETIME_JITTER must be >= 0 and < DB_MAX_CONN_LIFETIME"))
	}
	if c.DB.SlowQueryThreshold < 0 {
		errsList = append(errsList, errors.New("DB_SLOW_QUERY_THRESHOLD must be >= 0"))
	}
	switch c.DB.QueryExecMode {
	case "cache_statement", "exec", "cache_describe", "simple_protocol":
	default:
		errsList = append(errsList, fmt.Errorf("unsupported DB_QUERY_EXEC_MODE: %q", c.DB.QueryExecMode))
	}
	if c.DB.IdempotencyTTL <= 0 {
		errsList = append(errsList, errors.New("IDEMPOTENCY_TTL must be > 0"))
	}

	if strings.TrimSpace(c.Auth.Issuer) == "" || strings.TrimSpace(c.Auth.Audience) == "" {
		errsList = append(errsList, errors.New("AUTH_ISSUER and AUTH_AUDIENCE are required"))
	}
	if strings.TrimSpace(c.Auth.Keyring) == "" && (strings.TrimSpace(c.Auth.KeyID) == "" || strings.TrimSpace(c.Auth.PublicKey) == "") {
		errsList = append(errsList, errors.New("AUTH_KEYRING or AUTH_KEY_ID + AUTH_PUBLIC_KEY is required"))
	}

	if strings.TrimSpace(c.Ops.Addr) == "" {
		errsList = append(errsList, errors.New("OPS_ADDR is required"))
	}
	if c.Pprof.Enabled && strings.TrimSpace(c.Pprof.Addr) == "" {
		errsList = append(errsList, errors.New("PPROF_ADDR is required when PPROF_ENABLED=true"))
	}
	if c.Shutdown.PreDrainDelay < 0 {
		errsList = append(errsList, errors.New("SHUTDOWN_PRE_DRAIN_DELAY must be >= 0"))
	}

	return errors.Join(errsList...)
}
