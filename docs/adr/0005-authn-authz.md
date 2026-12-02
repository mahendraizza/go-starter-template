---
status: accepted
date: 2026-12-02
---

# AuthN/AuthZ: PASETO v4.public, Keyring `kid`, dan Isolasi Tenant

AuthN harus berlatensi rendah, tidak membutuhkan infrastruktur tambahan pada profil `minimal`, dan tetap siap dipecah menjadi layanan terpisah. Kami memakai PASETO v4.public (Ed25519) dengan keyring multi-`kid`, klaim ketat, dan otorisasi berbasis scope; refresh-token rotation, `jti` deny-list, dan adapter OIDC masuk M2.

## Keputusan

- **Token:** PASETO v4.public. Layanan AuthN menandatangani dengan private key; layanan lain memverifikasi dengan public key. v4.local hanya jika aplikasi dijamin monolith tunggal dan payload wajib terenkripsi.
- **Keyring:** multi-kunci terindeks `kid`. `kid` berada di footer PASETO yang tidak terautentikasi, sehingga verifier wajib memvalidasi format footer secara ketat sebelum lookup, menolak `kid` yang tidak dikenal, dan gagal saat startup jika keyring kosong.
- **Klaim wajib:** `sub`, `tid`, `roles` atau `scopes`, `iss`, `aud`, `exp`, `nbf`, `iat`, `jti`; toleransi clock skew maksimal 30 detik.
- **Scope minimal M1:** `orders:read` untuk `GET`, `orders:write` untuk seluruh mutasi.
- **Kode status:** `401` untuk token tidak ada/tidak valid; `403` untuk tenant yang sama tetapi scope tidak mencukupi; `404` untuk resource milik tenant lain meskipun pemanggil memiliki `orders:write`. Semua query repository wajib menyertakan `tenant_id`; "tidak ada" dan "milik tenant lain" tidak boleh dibedakan di respons.
- **`cmd/devtoken`:** generator token lokal untuk pengujian; menolak berjalan saat `APP_ENV=production` dan tidak dibangun/di-copy ke image rilis produksi.
- **M2:** refresh-token rotation dengan deteksi reuse, `jti` deny-list di Valkey, dan adapter OIDC/JWKS di balik port `AuthN`.

## Konsekuensi

- Profil `minimal` tidak membutuhkan Valkey untuk AuthN; hanya verifikasi stateless yang berjalan.
- `tid` di klaim harus cocok dengan `tenant_id` pada resource; ketidakcocokan dipetakan ke `404`.
- Test matrix M1 wajib menutup `401`, `403`, dan `404` secara nyata dengan dua scope di atas.

## Alternatif yang ditolak

- **JWT/OIDC sejak awal:** menambah ketergantungan IdP eksternal yang belum ada; port `AuthN` tetap disiapkan agar adapter OIDC bisa masuk kemudian.
- **PASETO v4.local sebagai default:** tidak siap untuk pemisahan layanan karena verifikasi membutuhkan secret yang sama.
- **`403` untuk resource lintas tenant:** membocorkan keberadaan resource dan mempermudah enumerasi.
