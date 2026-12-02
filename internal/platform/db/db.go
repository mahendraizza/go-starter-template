package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mahendraizza/go-service-starter/internal/platform/uow"
)

type Config struct {
	DSN                   string
	MaxConns              int32
	MinConns              int32
	MinIdleConns          int32
	QueryExecMode         string
	MaxConnLifetime       time.Duration
	MaxConnLifetimeJitter time.Duration
	MaxConnIdleTime       time.Duration
	HealthCheckPeriod     time.Duration
}

func NewPool(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pc.MaxConns = cfg.MaxConns
	pc.MinConns = cfg.MinConns
	pc.MinIdleConns = cfg.MinIdleConns
	pc.MaxConnLifetime = cfg.MaxConnLifetime
	pc.MaxConnLifetimeJitter = cfg.MaxConnLifetimeJitter
	pc.MaxConnIdleTime = cfg.MaxConnIdleTime
	pc.HealthCheckPeriod = cfg.HealthCheckPeriod
	pc.ConnConfig.DefaultQueryExecMode = queryExecMode(cfg.QueryExecMode)

	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func queryExecMode(s string) pgx.QueryExecMode {
	switch s {
	case "exec":
		return pgx.QueryExecModeExec
	case "cache_describe":
		return pgx.QueryExecModeCacheDescribe
	case "simple_protocol":
		return pgx.QueryExecModeSimpleProtocol
	default:
		return pgx.QueryExecModeCacheStatement
	}
}

// DBTX is the subset used by generated sqlc queries.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TxFromContext mengembalikan transaksi pgx aktif.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	v, ok := uow.TxFromContext(ctx)
	if !ok {
		return nil, false
	}
	tx, ok := v.(pgx.Tx)
	return tx, ok
}

// Querier memilih transaksi aktif atau pool.
func Querier(ctx context.Context, pool *pgxpool.Pool) DBTX {
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}
	return pool
}

type TxManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

func (m *TxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := TxFromContext(ctx); ok {
		return fn(ctx)
	}
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	txCtx := uow.WithTx(ctx, tx)
	if err := fn(txCtx); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

type AccessMode int

const (
	AccessRead AccessMode = iota
	AccessWrite
)

// Router adalah titik ekstensi sharding. M1 memakai satu klaster.
type Router struct {
	primary *pgxpool.Pool
}

func NewRouter(primary *pgxpool.Pool) *Router {
	return &Router{primary: primary}
}

func (r *Router) PoolFor(ctx context.Context, _ []byte, mode AccessMode) *pgxpool.Pool {
	_ = ctx
	_ = mode
	return r.primary
}

func (r *Router) Reset(ctx context.Context) {
	_ = ctx
	r.primary.Reset()
}

// IsFailoverError melaporkan SQLSTATE yang menandakan primary demote.
func IsFailoverError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "25006" || pgErr.Code == "0A000"
}
