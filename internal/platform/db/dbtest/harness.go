package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/mahendraizza/go-service-starter/migrations"
)

const (
	// PostgresImage adalah tag terpaku PostgreSQL 17 untuk seluruh test integrasi.
	PostgresImage = "postgres:17-alpine"

	// TestPoolMaxConns membatasi koneksi per database uji agar aman saat t.Parallel().
	TestPoolMaxConns int32 = 3
)

// Harness mengelola siklus hidup instance PostgreSQL uji, template database
// yang sudah dimigrasi sekali, dan kloning database per test tanpa menahan pool
// terbuka melintasi m.Run().
type Harness struct {
	ctr        *tcpostgres.PostgresContainer
	adminDSN   string
	templateDB string
	cloneMu    sync.Mutex
}

// Start menyiapkan Harness menggunakan TEST_DATABASE_URL bila tersedia, atau
// menyalakan kontainer PostgreSQL 17 via testcontainers, memigrasikan satu
// template database, dan menutup seluruh koneksi sebelum kembali.
func Start(ctx context.Context) (*Harness, error) {
	adminDSN := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	var ctr *tcpostgres.PostgresContainer
	if adminDSN == "" {
		var err error
		ctr, err = tcpostgres.Run(
			ctx,
			PostgresImage,
			tcpostgres.WithDatabase("postgres"),
			tcpostgres.WithUsername("postgres"),
			tcpostgres.WithPassword("postgres"),
			tcpostgres.BasicWaitStrategies(),
		)
		if err != nil {
			return nil, fmt.Errorf("start postgres testcontainer: %w", err)
		}
		adminDSN, err = ctr.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			_ = ctr.Terminate(context.WithoutCancel(ctx))
			return nil, fmt.Errorf("resolve container connection string: %w", err)
		}
	}

	templateDB, err := randomIdentifier("tmpl")
	if err != nil {
		if ctr != nil {
			_ = ctr.Terminate(context.WithoutCancel(ctx))
		}
		return nil, err
	}

	cleanupAbort := func(cause error) (*Harness, error) {
		abortCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_ = execAdmin(abortCtx, adminDSN, "DROP DATABASE IF EXISTS "+sanitizeIdent(templateDB)+" WITH (FORCE)")
		if ctr != nil {
			_ = ctr.Terminate(abortCtx)
		}
		return nil, cause
	}

	if err := execAdmin(ctx, adminDSN, "CREATE DATABASE "+sanitizeIdent(templateDB)); err != nil {
		return cleanupAbort(fmt.Errorf("create template database %s: %w", templateDB, err))
	}

	templateDSN, err := ReplaceDatabase(adminDSN, templateDB)
	if err != nil {
		return cleanupAbort(fmt.Errorf("build template dsn: %w", err))
	}

	if _, err := migrations.Up(ctx, templateDSN); err != nil {
		return cleanupAbort(fmt.Errorf("migrate template database %s: %w", templateDB, err))
	}

	if err := waitZeroConnections(ctx, adminDSN, templateDB); err != nil {
		return cleanupAbort(err)
	}

	return &Harness{
		ctr:        ctr,
		adminDSN:   adminDSN,
		templateDB: templateDB,
	}, nil
}

// RunMain mengatur siklus hidup TestMain: melewati penyalaan database bila
// flag -short aktif, menyalakan Harness sekali untuk paket, dan menutupnya.
func RunMain(m *testing.M, dst **Harness) int {
	flag.Parse()
	if testing.Short() {
		return m.Run()
	}

	startCtx, startCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	h, err := Start(startCtx)
	startCancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "dbtest start: %v\n", err)
		return 1
	}
	*dst = h

	code := m.Run()

	closeCtx, closeCancel := context.WithTimeout(context.Background(), 30*time.Second)
	closeErr := h.Close(closeCtx)
	closeCancel()
	if closeErr != nil {
		fmt.Fprintf(os.Stderr, "dbtest close: %v\n", closeErr)
		if code == 0 {
			code = 1
		}
	}
	return code
}

// Close menghapus template database dan menghentikan kontainer bila dinyalakan
// oleh Harness ini.
func (h *Harness) Close(ctx context.Context) error {
	if h == nil {
		return nil
	}
	var errsList []error
	if h.templateDB != "" && h.adminDSN != "" {
		if err := execAdmin(ctx, h.adminDSN, "DROP DATABASE IF EXISTS "+sanitizeIdent(h.templateDB)+" WITH (FORCE)"); err != nil {
			errsList = append(errsList, fmt.Errorf("drop template database %s: %w", h.templateDB, err))
		}
	}
	if h.ctr != nil {
		if err := h.ctr.Terminate(ctx); err != nil {
			errsList = append(errsList, fmt.Errorf("terminate postgres testcontainer: %w", err))
		}
	}
	return errors.Join(errsList...)
}

// AdminDSN mengembalikan DSN administrasi yang dipakai Harness.
func (h *Harness) AdminDSN() string {
	if h == nil {
		return ""
	}
	return h.adminDSN
}

// TemplateDB mengembalikan nama template database milik Harness ini.
func (h *Harness) TemplateDB() string {
	if h == nil {
		return ""
	}
	return h.templateDB
}

// UsesExternalInstance melaporkan apakah Harness memakai TEST_DATABASE_URL.
func (h *Harness) UsesExternalInstance() bool {
	return h != nil && h.ctr == nil
}

// NewCloneDSN membuat satu database klon baru dari template menggunakan
// strategi WAL_LOG di bawah perlindungan mutex, lalu mendaftarkan DROP DATABASE
// WITH (FORCE) pada t.Cleanup.
func (h *Harness) NewCloneDSN(t testing.TB) (string, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	if h == nil {
		t.Fatal("dbtest harness is not initialized")
	}

	dbName, err := randomIdentifier("test")
	if err != nil {
		t.Fatalf("generate test db name: %v", err)
	}

	createSQL := fmt.Sprintf(
		"CREATE DATABASE %s TEMPLATE %s STRATEGY WAL_LOG",
		sanitizeIdent(dbName),
		sanitizeIdent(h.templateDB),
	)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	h.cloneMu.Lock()
	createErr := execAdmin(ctx, h.adminDSN, createSQL)
	h.cloneMu.Unlock()
	if createErr != nil {
		t.Fatalf("clone template database into %s: %v", dbName, createErr)
	}

	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dropCancel()
		if err := execAdmin(dropCtx, h.adminDSN, "DROP DATABASE IF EXISTS "+sanitizeIdent(dbName)+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database %s: %v", dbName, err)
		}
	})

	dsn, err := ReplaceDatabase(h.adminDSN, dbName)
	if err != nil {
		t.Fatalf("build test database dsn: %v", err)
	}
	return dsn, dbName
}

// NewPool membuat database klon terisolasi untuk test dan membuka pgxpool
// dengan MaxConns terbatas (2–4).
func (h *Harness) NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return h.NewPoolWithTracer(t, nil)
}

// NewPoolWithTracer membuat database klon terisolasi dan memasang QueryTracer
// opsional pada konfigurasi koneksi pgxpool.
func (h *Harness) NewPoolWithTracer(t testing.TB, tracer pgx.QueryTracer) *pgxpool.Pool {
	t.Helper()
	dsn, _ := h.NewCloneDSN(t)

	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test database dsn: %v", err)
	}
	pc.MaxConns = TestPoolMaxConns
	pc.MinConns = 0
	pc.MinIdleConns = 1
	pc.MaxConnLifetime = 5 * time.Minute
	pc.MaxConnIdleTime = time.Minute
	pc.HealthCheckPeriod = 30 * time.Second
	pc.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	if tracer != nil {
		pc.ConnConfig.Tracer = tracer
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// DatabaseExists memeriksa keberadaan database pada katalog pg_database.
func (h *Harness) DatabaseExists(ctx context.Context, dbName string) (bool, error) {
	var exists bool
	err := withAdminConn(ctx, h.adminDSN, func(conn *pgx.Conn) error {
		return conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", dbName).Scan(&exists)
	})
	if err != nil {
		return false, fmt.Errorf("query pg_database for %s: %w", dbName, err)
	}
	return exists, nil
}

// ReplaceDatabase mengganti nama database pada DSN PostgreSQL sambil menjaga
// kredensial, host (termasuk IPv6/socket), TLS, dan parameter runtime utuh.
func ReplaceDatabase(dsn, dbName string) (string, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", fmt.Errorf("parse postgres url: %w", err)
		}
		u.Path = "/" + dbName
		u.RawPath = ""
		return u.String(), nil
	}

	if _, err := pgconn.ParseConfig(dsn); err != nil {
		return "", fmt.Errorf("parse postgres dsn: %w", err)
	}
	escaped := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(dbName)
	return strings.TrimSpace(dsn) + " dbname='" + escaped + "'", nil
}

func withAdminConn(ctx context.Context, adminDSN string, fn func(*pgx.Conn) error) (retErr error) {
	connCfg, err := pgx.ParseConfig(adminDSN)
	if err != nil {
		return fmt.Errorf("parse admin dsn: %w", err)
	}
	connCfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		return fmt.Errorf("connect admin database: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if closeErr := conn.Close(closeCtx); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close admin connection: %w", closeErr))
		}
	}()
	return fn(conn)
}

func execAdmin(ctx context.Context, adminDSN, sqlText string) error {
	return withAdminConn(ctx, adminDSN, func(conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, sqlText)
		return err
	})
}

func waitZeroConnections(ctx context.Context, adminDSN, dbName string) error {
	deadlineCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return withAdminConn(deadlineCtx, adminDSN, func(conn *pgx.Conn) error {
		for {
			var active int
			err := conn.QueryRow(
				deadlineCtx,
				"SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()",
				dbName,
			).Scan(&active)
			if err != nil {
				return fmt.Errorf("check active connections on %s: %w", dbName, err)
			}
			if active == 0 {
				return nil
			}
			timer := time.NewTimer(10 * time.Millisecond)
			select {
			case <-deadlineCtx.Done():
				timer.Stop()
				return fmt.Errorf("template database %s still has %d active connection(s): %w", dbName, active, deadlineCtx.Err())
			case <-timer.C:
			}
		}
	})
}

func randomIdentifier(prefix string) (string, error) {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func sanitizeIdent(name string) string {
	return pgx.Identifier{name}.Sanitize()
}
