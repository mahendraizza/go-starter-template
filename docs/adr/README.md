# Architecture Decision Records

Keputusan arsitektur untuk service starter backend Go. Setiap ADR mencatat keputusan, alasan, dan konsekuensi yang tidak terlihat langsung dari kode.

| ADR | Keputusan | Status |
|---|---|---|
| [0001](0001-scope-runtime-profile-milestone.md) | Pisahkan Scope, Runtime Profile, dan Milestone | accepted |
| [0002](0002-toolchain-baseline-and-corrections.md) | Baseline Go/PostgreSQL/UUID dan koreksi validasi K-01…K-12 | accepted |
| [0003](0003-hexagonal-uow-errors-explicit-di.md) | Heksagonal, `uow` murni, RFC 9457, DI eksplisit | accepted |
| [0004](0004-api-contract-and-json.md) | chi + oapi-codegen strict, OpenAPI 3.0.3, codec `json/v2` | accepted |
| [0005](0005-authn-authz.md) | PASETO v4.public, keyring `kid`, isolasi tenant | accepted |
| [0006](0006-postgresql-and-migrations.md) | pgxpool/sqlc, Goose per skema, keyset pagination | accepted |
| [0007](0007-idempotency-and-optimistic-locking.md) | Idempotency-Key per tenant dan `If-Match`/ETag | accepted |
| [0008](0008-testing-and-ci.md) | Testcontainers, template DB, gate CI deterministik | accepted |
| [0009](0009-config-and-secrets.md) | ENV fail-fast dan tipe `Secret` | accepted |
| [0010](0010-repo-identity-and-distribution.md) | Identitas repo, Apache-2.0, `make init`/`gonew` | accepted |
| [0011](0011-orders-reference-slice.md) | Kontrak slice referensi `orders` | accepted |

## Konvensi

- Nomor berurutan; jangan mengubah ADR yang sudah accepted — buat ADR baru yang men-supersede.
- ADR hanya untuk keputusan yang sulit dibalik, mengejutkan tanpa konteks, dan merupakan hasil trade-off nyata.
- Glosarium istilah ada di [`GLOSSARY.md`](../GLOSSARY.md).
