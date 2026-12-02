package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/mahendraizza/go-service-starter/internal/config"
	"github.com/mahendraizza/go-service-starter/migrations"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.LoadMigration()
	if err != nil {
		log.ErrorContext(ctx, "load config", "error", err)
		os.Exit(1)
	}
	dsn := cfg.MigrationDatabaseURL.Reveal()
	if dsn == "" {
		dsn = cfg.DatabaseURL.Reveal()
	}

	applied, err := migrations.Up(ctx, dsn)
	if err != nil {
		log.ErrorContext(ctx, "apply migrations", "error", err)
		os.Exit(1)
	}
	for _, item := range applied {
		log.InfoContext(ctx, "migrations applied", "schema", item.Schema, "count", item.Count)
	}
}
