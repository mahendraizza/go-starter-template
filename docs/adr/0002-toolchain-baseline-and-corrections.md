---
status: accepted
date: 2026-12-02
---

# Baseline Toolchain dan Koreksi Validasi yang Mengikat

Laporan validasi menemukan dua belas koreksi teknis pada dokumen arsitektur. Koreksi itu diterima sebagai mengikat agar implementasi tidak menyalin klaim yang sudah terbukti salah.

## Keputusan

- **Go:** `go.mod` menulis `go 1.27` (floor bahasa) dan `toolchain go1.27.4`; CI dan benchmark mem-pin persis `1.27.4`. Menulis patch `1.27.4` sebagai direktif `go` ditolak agar konsumen starter tidak dipaksa menaikkan patch minor.
- **PostgreSQL:** floor `17` untuk portabilitas managed DB dan disiplin dialek SQL. `compose.yaml` memakai `postgres:17`; parser `sqlc` dan `go-pgquery` divalidasi terhadap dialek PG17. Matrix CI PG17+PG18 ditambahkan nanti; fitur SQL eksklusif PG18 ditahan sampai floor naik.
- **UUID:** UUIDv7 dibuat di Go memakai paket standar `uuid` (`uuid.NewV7()`), bukan fungsi DB. Implementasi stdlib memakai timestamp sub-milidetik dan menjamin urutan naik dalam satu proses. `google/uuid` hanya dipakai jika tooling (misalnya generator OpenAPI atau `sqlc`) memaksa.
- **K-01 River:** module path kanonis `github.com/riverqueue/river`, pin `v0.51.2`; isolasi di balik `JobQueue` karena masih `v0.x`.
- **K-02 `QueryExecModeExec`:** mode ini memakai format teks, bukan hasil biner. Untuk PgBouncer transaction pooling gunakan `exec` atau `cache_describe`; jangan gunakan `describe_exec`.
- **K-03 `MinIdleConns`:** field `pgxpool.Config.MinIdleConns` dipakai untuk idle floor; `MinConns` untuk warm floor. Tidak ada padanan `SetMaxIdleConns` 1:1.
- **K-04 UUIDv7/PG17:** tidak ada `uuidv7()` native di PG17; ID dibuat di aplikasi.
- **K-05 `pgtestdb`:** tidak dipakai; diganti helper template-clone internal (lihat ADR-0008).
- **K-06 `valkeylimiter`:** module terpisah `github.com/valkey-io/valkey-go/valkeylimiter`, bukan bagian dari parent `valkey-go`.
- **K-07 `benchgate`:** implementasi internal `cmd/benchgate` berbasis `golang.org/x/perf`, bukan salah satu proyek `v0.1.0`.
- **K-08 baseline toolchain:** lihat keputusan Go di atas.
- **K-09 cgo:** `cmd/api` dikompilasi `CGO_ENABLED=0`; `cmd/sqllint` memakai `wasilibs/go-pgquery` agar seluruh repo bebas cgo. Jika `pg_query_go` tetap dipakai, ia hanya boleh hidup sebagai binary perkakas terpisah.
- **K-10 goose wiring:** `goose.NewProvider` dipasang bersama `goose.WithSessionLocker(lock.NewPostgresSessionLocker(...))`.
- **K-11 drain HTTP:** angka resmi adalah "conservative limit"; angka `~256 KiB/50 ms` hanya pengamatan komunitas dan tidak dijadikan kontrak. Body tetap dibatasi eksplisit.
- **K-12 `GOAMD64`:** tidak di-hardcode ke `v3`. Build default memakai `GOAMD64=v1`; `v3` hanya setelah seluruh fleet target tervalidasi mendukung fiturnya.

## Konsekuensi

- Build lokal dan CI reprodusibel pada Go 1.27.4, tetapi konsumen tidak dipaksa menaikkan patch.
- Tidak ada kode produksi yang membutuhkan cgo; image dapat memakai distroless/scratch non-root.
- Migrasi tidak boleh memakai fitur SQL PG18 sampai floor dinaikkan secara eksplisit.

## Alternatif yang ditolak

- **PG18 native `uuidv7()`:** menambah baseline baru tanpa keuntungan karena ID tetap dibutuhkan sebelum insert.
- **`database/sql` + ORM:** kehilangan protokol biner pgx dan kontrol rencana kueri.
- **Pin `go 1.27.4` sebagai direktif `go`:** memaksa konsumen upgrade patch hanya untuk memakai starter.
