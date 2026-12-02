---
status: accepted
date: 2026-12-02
---

# Slice Referensi `orders`: Agregat, State Machine, dan Kontrak Endpoint M1

`orders` adalah satu-satunya modul referensi M1 dan harus cukup nyata untuk menguji heksagonal, `uow`, Idempotency-Key, optimistic locking, domain error, dan keyset pagination tanpa berubah menjadi aplikasi e-commerce lengkap.

## Model Domain

**Order** memiliki: `id` (UUIDv7), `tenant_id`, `status`, `currency`, `line_items`, `total_minor`, `revision`, `created_at`, `updated_at`.

**Line Item** memiliki: `product_id`, `quantity`, `unit_price_minor`.

**State machine:** `Draft → Placed → Paid → Fulfilled`; `Cancelled` hanya dari `Draft` atau `Placed`. `Paid`, `Fulfilled`, dan `Cancelled` adalah status terminal. `Pay` dan `Fulfill` disimulasikan tanpa payment gateway.

**Invarian:**

- `Place` membutuhkan minimal satu line item.
- `quantity` 1..1.000.000; `unit_price_minor` 0..1.000.000.000; maksimal 100 line item.
- Perkalian dan penjumlahan memakai checked arithmetic; `total_minor` tidak boleh melewati `math.MaxInt64`.
- `currency` adalah ISO 4217 tiga huruf kapital ASCII dan tidak berubah setelah Order dibuat.
- `total_minor` selalu sama dengan Σ(`quantity × unit_price_minor`) dan hanya boleh diubah melalui agregat.
- `tenant_id` tidak berubah; setiap query repository menyertakan `tenant_id`.
- **Revision** naik satu setiap mutasi yang berhasil. Di penyimpanan ia adalah kolom `revision`; di API ia direpresentasikan sebagai strong ETag quoted `"<revision>"`.

## Kontrak Endpoint

| Endpoint | Status sukses | Precondition | Idempotency-Key | Scope |
|---|---|---|---|---|
| `POST /orders` | `201 Created` + `Location` + `ETag` | — | Wajib | `orders:write` |
| `GET /orders/{id}` | `200 OK` + `ETag` | — | — | `orders:read` |
| `GET /orders` | `200 OK` (keyset) | — | — | `orders:read` |
| `PUT /orders/{id}/line-items` | `200 OK` + `ETag` | `If-Match`; hanya Draft, selain itu `409` | — | `orders:write` |
| `POST /orders/{id}/place` | `200 OK` + `ETag` | `If-Match` | Wajib | `orders:write` |
| `POST /orders/{id}/pay` | `200 OK` + `ETag` | `If-Match` | Wajib | `orders:write` |
| `POST /orders/{id}/fulfill` | `200 OK` + `ETag` | `If-Match` | Wajib | `orders:write` |
| `POST /orders/{id}/cancel` | `200 OK` + `ETag` | `If-Match` | Wajib | `orders:write` |

- Transisi tidak valid (misalnya `pay` pada `Cancelled`) → `409 Conflict` dengan `KindConflict`.
- Resource milik tenant lain → `404 Not Found`; tenant sama tanpa scope → `403 Forbidden`.
- Daftar memakai indeks komposit `(tenant_id, id DESC)` dan query `WHERE tenant_id = $1 AND id < $2 ORDER BY id DESC LIMIT $3 + 1`; kursor dienkode Base64URL buram; tidak ada `COUNT(*)`.
- Fingerprint Idempotency-Key = hash `(method, path_with_id, canonical_body_hash)`.
- ETag adalah strong ETag quoted dari Revision, misalnya `"7"`; tidak ada field `revision` terpisah yang menjadi sumber kebenaran di body.

## Di Luar Cakupan M1

Tidak ada payment gateway, inventory reservation, refund, invoice, atau modul bisnis lain. `Pay`/`Fulfill` adalah transisi status referensi, bukan integrasi eksternal.

## Konsekuensi

- Endpoint transisi tanpa body tetap memerlukan Idempotency-Key dan `If-Match`.
- `POST /orders` menerima line item inline pada body pembuatan.
- Klien list memakai kursor buram, bukan nomor halaman.

## Alternatif yang ditolak

- **CRUD demo tanpa state machine:** tidak menguji domain error, `uow`, atau optimistic locking.
- **E-commerce lengkap:** menambah payment/inventory/refund yang bukan tujuan service starter.
- **`version` di body:** diganti `If-Match`/ETag (ADR-0007).
