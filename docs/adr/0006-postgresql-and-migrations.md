---
status: accepted
date: 2026-12-02
---

# PostgreSQL: pgxpool, sqlc, Goose per Skema, dan Keyset Pagination

Kami memakai jalur native PostgreSQL (`pgx/v5` + `pgxpool` + `sqlc`) untuk throughput dan kontrol rencana kueri, migrasi `goose` dengan advisory lock per skema, dan keyset pagination sebagai standar seluruh endpoint daftar. Setiap modul memiliki skema PostgreSQL sendiri agar modular monolith siap dipecah tanpa mengubah domain.

## Keputusan

- **Driver & query:** `pgx/v5/pgxpool` native (bukan `database/sql`) + `sqlc` dengan `sql_package: "pgx/v5"`. Tidak ada ORM.
- **PgBouncer:** default `QueryExecModeCacheStatement`; di belakang transaction pooling gunakan `QueryExecModeExec` atau `cache_describe`, jangan `describe_exec`. `exec` memakai format teks, bukan biner.
- **Pool:** `MaxConns` dihitung dari anggaran DB per pod; `MinConns` untuk warm floor; `MinIdleConns` untuk idle floor; `MaxConnLifetime` 30 menit + jitter 5 menit; `MaxConnIdleTime` 5 menit; `HealthCheckPeriod` 15 detik. `pool.Stat()` diekspor ke Prometheus.
- **Routing:** `DBRouter` mengelola pool Primary dan Replica terpisah; fallback Replica → Primary jika replica DSN kosong. `ValidateConnectTargetSessionAttrsReadWrite` pada Primary, plus `Pool.Reset()` saat galat `25006`/`0A000`. `uow.IsForcePrimary(ctx)` memaksa baca ke Primary setelah mutasi.
- **Migrasi:** `pressly/goose/v3` dengan `goose.NewProvider` per skema dan `goose.WithSessionLocker(lock.NewPostgresSessionLocker(...))`. Migrasi memakai `*sql.DB` via `pgx/v5/stdlib` dan wajib `Close()` segera setelah selesai.
- **Bypass PgBouncer:** `MIGRATION_DATABASE_URL` opsional (fallback ke `DATABASE_URL`) agar migrasi produksi menembus koneksi PostgreSQL langsung. Session-level advisory lock tidak kompatibel dengan transaction pooling.
- **Isolasi modul:** satu PostgreSQL SCHEMA per modul (`orders.*`, `invoices.*`) dengan tabel versi Goose terskop; foreign key lintas skema dilarang.
- **Kunci & sharding:** seluruh PK memakai UUIDv7; setiap tabel bisnis inti memiliki `tenant_id`/`shard_key`; akuisisi pool melewati `DBRouter.PoolFor(ctx, shardKey, AccessMode)` dengan implementasi default `SingleClusterRouter`.
- **Keyset pagination:** standar wajib seluruh endpoint daftar. Kursor tunggal `(tenant_id, id DESC)` untuk urutan waktu pembuatan; tuple `(created_at, id)` hanya bila waktu bisnis dapat di-backdate. Kolom kursor wajib `NOT NULL`; bandingkan tuple berarah seragam; tarik `LIMIT + 1` untuk `has_next`; kursor dienkode Base64URL buram. `OFFSET` hanya untuk tabel admin kecil (<100.000 baris, maksimal halaman 100).

## Konsekuensi

- Tidak ada `COUNT(*)` di jalur daftar; perkiraan total memakai `pg_class.reltuples` atau subkueri berbatas.
- Migrasi tidak boleh dijalankan melalui PgBouncer transaction pooling.
- `TraceQueryEnd` baru selesai setelah `Rows.Close()`/iterasi tuntas; `defer rows.Close()` wajib di seluruh repositori.

## Alternatif yang ditolak

- **ORM (GORM/sqlx):** menyembunyikan kueri dan rencana eksekusi; sulit menegakkan larangan `SELECT *`.
- **`golang-migrate`:** tidak mendukung migrasi Go dan penomoran sekuensial rawan bentrok antar cabang.
- **Atlas:** fitur tata kelola CI yang penting berada di paket berbayar.
- **`pgtestdb`:** rilis terakhir 2024; diganti helper template-clone internal (ADR-0008).
