---
status: accepted
date: 2026-12-02
---

# Pisahkan Scope, Runtime Profile, dan Milestone

Dokumen arsitektur memakai satu sumbu "Fase Inti" untuk dua hal berbeda: cakupan yang harus dibangun dan komponen yang langsung aktif saat clone. Akibatnya Valkey menjadi wajib hanya karena rate limiting dianggap "Inti". Kami memisahkan tiga sumbu: Scope, Runtime Profile, dan Milestone.

## Keputusan

- **Scope** hanya punya dua nilai: `Core` (harus dibangun dan dipelihara) dan `Optional` (dibangun saat ada konsumen nyata).
- **Runtime Profile** hanya punya dua nilai: `minimal` dan `full`. Profil `minimal` menyala saat clone tanpa infrastruktur tambahan; profil `full` mengaktifkan komponen yang membutuhkan Valkey, NATS, River, atau eksportir OTel.
- **Milestone** `M1` mengirim slice `orders` end-to-end dengan profil `minimal`; `M2` memperluas cakupan Core dan Optional.
- Profil `minimal` M1 mencakup: PostgreSQL, chi/net/http, `json/v2`, RFC 9457 (`errs`), `uow`, Idempotency-Key berbasis tabel PostgreSQL, `slog` JSON sinkron, Request-ID, security headers, `/healthz` `/readyz` `/metrics` pada listener ops terpisah, serta verifier PASETO v4.public stateless + keyring `kid` + `cmd/devtoken` khusus pengembangan.
- Profil `minimal` tidak menyalakan Valkey, NATS, River, cache L2, OTel exporter, gRPC, refresh-token rotation, atau `jti` deny-list. Semua itu ada di `full` atau M2.
- Adapter Optional hanya dibuat ketika adapter atau konsumen pertamanya lahir. Tidak ada port atau contract test kosong yang dirancang sebelum ada pemakaian nyata. Di M1 port yang ada hanya `uow`, `AuthN`, `OrderRepository`, dan `IdempotencyStore`; `JobQueue` lahir bersama adapter River di M2.
- Slice `orders` adalah satu-satunya modul referensi di M1.

## Konsekuensi

- `docker compose up -d` hanya menyalakan PostgreSQL; endpoint `orders` dapat diuji langsung setelah clone.
- Komponen `full` tidak boleh bocor ke jalur startup `minimal`; feature flag divalidasi secara kondisional di `Config.Validate()`.
- Batas arsitektur NATS/Kafka/cache/gRPC didokumentasikan di ADR, tetapi tidak diwujudkan sebagai kode sampai ada studi kasus.

## Alternatif yang ditolak

- **Mempertahankan definisi dokumen** (semua "Fase Inti" aktif saat clone): menolak constraint bahwa tim baru tidak boleh dipaksa menyalakan Valkey.
- **Menunda semua komponen non-PostgreSQL ke M2**: membuat `orders` tidak pernah menguji pemetaan `401/403`, Idempotency-Key, dan observability minimal secara end-to-end.
- **Membuat port untuk cache/broker/gRPC sekarang**: berisiko menghasilkan abstraksi yang salah sebelum ada adapter nyata.
