package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mahendraizza/go-service-starter/internal/config"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders"
	"github.com/mahendraizza/go-service-starter/internal/platform/auth"
	"github.com/mahendraizza/go-service-starter/internal/platform/db"
	"github.com/mahendraizza/go-service-starter/internal/platform/httpserver"
	"github.com/mahendraizza/go-service-starter/internal/platform/httpserver/middleware"
	"github.com/mahendraizza/go-service-starter/internal/platform/idempotency"
	"github.com/mahendraizza/go-service-starter/internal/platform/requestid"
)

type Container struct {
	cfg   config.Config
	log   *slog.Logger
	pool  *pgxpool.Pool
	api   *httpserver.Server
	ops   *httpserver.Server
	pprof *httpserver.Server
	ready atomic.Bool
}

func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*Container, error) {
	pool, err := db.NewPool(ctx, db.Config{
		DSN:                   cfg.DB.DatabaseURL.Reveal(),
		MaxConns:              cfg.DB.MaxConns,
		MinConns:              cfg.DB.MinConns,
		MinIdleConns:          cfg.DB.MinIdleConns,
		QueryExecMode:         cfg.DB.QueryExecMode,
		MaxConnLifetime:       cfg.DB.MaxConnLifetime,
		MaxConnLifetimeJitter: cfg.DB.MaxConnLifetimeJitter,
		MaxConnIdleTime:       cfg.DB.MaxConnIdleTime,
		HealthCheckPeriod:     cfg.DB.HealthCheckPeriod,
	})
	if err != nil {
		return nil, err
	}

	var keyring *auth.Keyring
	if strings.TrimSpace(cfg.Auth.Keyring) != "" {
		keyring, err = auth.ParseKeyring(cfg.Auth.Keyring)
	} else {
		keyring, err = auth.NewKeyringFromSingle(cfg.Auth.KeyID, cfg.Auth.PublicKey)
	}
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("load auth keyring: %w", err)
	}
	verifier, err := auth.NewVerifier(keyring, cfg.Auth.Issuer, cfg.Auth.Audience)
	if err != nil {
		pool.Close()
		return nil, err
	}

	tx := db.NewTxManager(pool)
	idem := idempotency.NewStore(pool, cfg.DB.IdempotencyTTL)

	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	router.Use(middleware.MaxBytes(cfg.HTTP.MaxBodyBytes))
	router.Use(middleware.SecurityHeaders)

	if err := registerModules(router, orders.Deps{
		Pool:        pool,
		Tx:          tx,
		Auth:        verifier,
		Idempotency: idem,
		Logger:      log,
	}); err != nil {
		pool.Close()
		return nil, err
	}

	c := &Container{cfg: cfg, log: log, pool: pool}
	c.api = httpserver.New("api", cfg.HTTP.Addr, router, log)
	c.ops = httpserver.New("ops", cfg.Ops.Addr, httpserver.OpsHandler(&c.ready), log)
	if cfg.Pprof.Enabled {
		c.pprof = httpserver.New("pprof", cfg.Pprof.Addr, httpserver.PprofHandler(), log)
	}
	return c, nil
}

func (c *Container) Run(ctx context.Context) error {
	errCh := make(chan error, 3)
	c.api.Start(errCh)
	c.ops.Start(errCh)
	if c.pprof != nil {
		c.pprof.Start(errCh)
	}
	c.ready.Store(true)
	c.log.Info("application ready", "env", c.cfg.App.Env)

	var runErr error
	select {
	case <-ctx.Done():
		c.log.Info("shutdown signal received")
	case runErr = <-errCh:
		c.log.Error("server failed", "error", runErr)
	}

	c.ready.Store(false)
	if d := c.cfg.Shutdown.PreDrainDelay; d > 0 {
		timer := time.NewTimer(d)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	apiErr := c.api.Shutdown(shutdownCtx)
	opsErr := c.ops.Shutdown(shutdownCtx)
	var pprofErr error
	if c.pprof != nil {
		pprofErr = c.pprof.Shutdown(shutdownCtx)
	}
	c.pool.Close()
	c.log.Info("application stopped")
	return errors.Join(runErr, apiErr, opsErr, pprofErr)
}
