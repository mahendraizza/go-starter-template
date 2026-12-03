# Go Service Starter

Service starter backend Go yang di-clone untuk memulai layanan baru — bukan pustaka yang diimpor. Fokus M1: slice `orders` end-to-end dengan profil runtime `minimal` (PostgreSQL saja), wiring eksplisit, dan gate CI deterministik.

## Status

M1 dalam proses scaffolding. Kontrak dan keputusan ada di:

- [`GLOSSARY.md`](GLOSSARY.md) — bahasa domain.
- [`docs/adr/`](docs/adr/README.md) — keputusan arsitektur (ADR-0001…ADR-0011).

Sudah jalan:

- Config ENV fail-fast + tipe `Secret`.
- `uow`, `errs`/RFC 9457, codec `json/v2` untuk oapi-codegen.
- pgxpool + `TxManager`, migrasi Goose per skema.
- PASETO v4.public verifier, keyring `kid`, `cmd/devtoken`.
- Idempotency-Key per tenant + `If-Match`/strong ETag.
- Slice `orders` end-to-end: sqlc, oapi-codegen strict, handler HTTP.
- Unit test dan smoke test manual (create, replay, 401/403/404, 409/412/422/428).
- Gate EXPLAIN rekursif (`cmd/explaingate`): seed 100.000 baris + `ANALYZE`, menolak Seq Scan pada tabel besar.
- Gate benchmark (`cmd/benchgate`): `allocs/op` +0 dan `B/op` per grup dari `benchgate.yaml`, dengan waiver berplafon dan bertanggal.
- Workflow CI `.github/workflows/ci.yml`: lint, SQL, test, EXPLAIN, bench, security, dan license/SBOM; semua action dipin ke commit SHA.
- Compose PostgreSQL 17 dan Makefile dasar.

Belum diimplementasikan (masih stub atau M2):

- `cmd/scaffold`.
- Valkey/NATS/River/OTel/gRPC (profil `full`/M2).

## Prasyarat

- Go 1.27.4 (lokal boleh 1.27.2 dengan `GOTOOLCHAIN=local`).
- PostgreSQL 17 (via Docker Compose).
- Opsional: `sqlc`, `oapi-codegen`, `golangci-lint`, `govulncheck` di `PATH`.

## Mulai cepat

```sh
cp .env.example .env
make up          # PostgreSQL 17
make migrate     # migrasi Goose
make run         # API di HTTP_ADDR, ops di OPS_ADDR
make test        # unit test
make test-integration  # testcontainers PostgreSQL
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/gate?sslmode=disable make explaingate  # gate EXPLAIN (destruktif)
make bench       # benchmark base vs head + gate alokasi (BENCH_ALLOW_NEW=1 saat benchmark baru pertama kali)
```

## Struktur

```
cmd/                 # entrypoint: api, migrate, sqllint, explaingate, benchgate, devtoken, scaffold
internal/
  app/               # composition root, kontrak Module, registrasi eksplisit
  config/            # ENV fail-fast + Validate()
  platform/          # uow, errs, db, auth, idempotency, httpserver, observability
  modules/orders/    # slice referensi: domain, usecase, adapter in/out
api/openapi/         # kontrak OpenAPI 3.0.3
migrations/          # Goose per skema
```

## Catatan toolchain

`go.mod` memakai `go 1.27` + `toolchain go1.27.4`. Jika unduhan 1.27.4 belum tersedia di mesin lokal, jalankan perintah Go dengan `GOTOOLCHAIN=local`; CI tetap mem-pin 1.27.4.
