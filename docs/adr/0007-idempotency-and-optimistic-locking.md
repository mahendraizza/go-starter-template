---
status: accepted
date: 2026-12-02
---

# Idempotency-Key dan Optimistic Locking dengan ETag

Retry jaringan pada mutasi finansial atau transisi status tidak boleh menggandakan efek, dan penulisan bersamaan tidak boleh saling menimpa. Kami memakai tabel klaim Idempotency-Key yang ter-scope per tenant serta `If-Match` dengan strong ETag untuk optimistic locking, dengan urutan evaluasi yang mengutamakan replay idempoten.

## Keputusan

### Idempotency-Key

- Berlaku pada **seluruh endpoint `POST`**: `POST /orders`, `place`, `pay`, `fulfill`, dan `cancel`. Header bersifat **wajib**: permintaan tanpa `Idempotency-Key` ditolak `400 Bad Request` (`KindMalformedInput`); tidak ada fallback yang memproses mutasi tanpa kunci.
- Tabel klaim PostgreSQL dengan primary/unique key **`(tenant_id, idempotency_key)`**, bukan key global, agar tidak ada benturan atau kebocoran response antar-tenant.
- Fingerprint = hash dari `(method, path_with_id, canonical_body_hash)`. Pemakaian ulang key pada order ID berbeda atau payload berbeda menghasilkan `422`.
- Status respons: `400` jika header wajib tidak dikirim; `409` jika permintaan identik masih in-flight atau replay tidak diizinkan; `422` jika key dipakai ulang dengan fingerprint/endpoint berbeda; replay respons tersimpan untuk retry yang sah.
- `expires_at` sudah ada sejak M1; kunci kedaluwarsa secara logis sebelum dihapus fisik. Cleanup worker baru berjalan di M2 dan tidak boleh membuat key lama diproses ulang secara diam-diam.

### Optimistic Locking

- Resource Order mengeluarkan **strong ETag** berformat quoted, misalnya `"7"`, yang diturunkan dari Order Revision. Weak ETag (`W/"7"`) tidak dipakai karena `If-Match` memakai strong comparison.
- `If-Match` wajib pada `PUT /orders/{id}/line-items` dan seluruh endpoint transisi. Header hilang → **`428 Precondition Required`**; ETag tidak cocok → **`412 Precondition Failed`**; format header tidak valid atau wildcard `If-Match: *` → **`400 Bad Request`**.
- `errs` menambahkan `KindPreconditionRequired` (428) dan `KindPreconditionFailed` (412). `KindConflict` (409) tetap khusus konflik state dan idempotency.
- **Urutan middleware:** `MaxBytesReader` → `AuthN` → `Idempotency-Key` (hanya `POST`) → `StrictBodyValidation` → handler generated.
- **Urutan evaluasi:** lookup Idempotency-Key dilakukan **sebelum** validasi `If-Match`. Pada retry sah (key sama, `If-Match` lama setelah request pertama menaikkan revision), server harus memutar ulang respons sukses, bukan mengembalikan `412`.

## Konsekuensi

- Klien mutasi wajib menyimpan ETag terbaru; respons mutasi mengembalikan ETag baru.
- `POST /orders` tidak membutuhkan `If-Match` (resource belum ada) tetapi tetap membutuhkan Idempotency-Key dan mengembalikan `201 Created` + `Location` + `ETag`.
- Tabel idempotency menjadi bagian dari transaksi `uow` yang sama dengan mutasi bisnis.

## Alternatif yang ditolak

- **`version` di body + `409`:** konsisten dengan tabel error dokumen lama, tetapi menyalahgunakan `409` untuk kegagalan precondition dan mudah terlupa oleh klien.
- **Weak ETag:** tidak akan pernah cocok dengan `If-Match` strong comparison.
- **Validasi `If-Match` sebelum Idempotency-Key:** retry yang sah akan salah mendapat `412`.
- **Key idempotency global:** bocor antar-tenant dan menimbulkan `422` palsu.
