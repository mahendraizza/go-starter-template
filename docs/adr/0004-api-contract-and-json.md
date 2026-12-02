---
status: accepted
date: 2026-12-02
---

# Kontrak API: chi + oapi-codegen Strict, OpenAPI 3.0.3, dan Codec `json/v2`

Kontrak API adalah sumber kebenaran lintas tim, jadi kami memilih spec-first: OpenAPI ditulis lebih dulu, `oapi-codegen` menghasilkan `StrictServerInterface` di atas chi, dan `errs` tetap menjadi satu-satunya pemeta error RFC 9457. Untuk menghindari split-brain antara decoder v1 dan serializer v2, seluruh binding request/response diarahkan ke `encoding/json/v2` melalui codec resmi `oapi-codegen/runtime`.

## Keputusan

- **Router:** `net/http` + `go-chi/chi/v5`. Handler tetap `http.Handler` biasa; tidak terkunci ke context framework.
- **Generator:** `oapi-codegen` strict server (`chi-server: true`, `strict-server: true`). `NewStrictHandlerWithOptions` memasang `RequestErrorHandlerFunc` dan `ResponseErrorHandlerFunc` yang memetakan `errs.DomainError` ke RFC 9457.
- **Versi OpenAPI:** M1 menargetkan **3.0.3**. Dukungan penuh 3.1 pada `oapi-codegen` belum terverifikasi; naik ke 3.1 hanya setelah ada uji generasi di repo.
- **Codec JSON:** pin `github.com/oapi-codegen/runtime v1.9.1` dan panggil `runtime.SetJSONCodec` sekali di composition root dan `TestMain` dengan codec berbasis `encoding/json/v2`. Codec mengimplementasikan `StreamingJSONCodec` (`MarshalWrite`/`UnmarshalRead`) sehingga binding request dan encoding response sama-sama memakai v2. Tidak ada fork template `strict-http.tmpl`.
- **Unknown fields:** codec global bersifat **lenient** untuk menjaga forward compatibility saat rolling deployment. Route sensitif divalidasi eksplisit oleh middleware `StrictBodyValidation` yang mendekode body dengan `json/v2` + `RejectUnknownMembers(true)` sebelum handler. Pendekatan penanda pada `r.Body` ditolak setelah implementasi: `runtime.JSONUnmarshalRead` membungkus reader lewat helper `nonEmpty`, sehingga antarmuka penanda hilang sebelum codec dipanggil.
- **Urutan middleware** dari luar ke dalam: `MaxBytesReader` → `AuthN` → `Idempotency-Key` (hanya `POST`) → `StrictBodyValidation` → handler generated. `MaxBytesReader` dan middleware idempotency boleh mengganti `r.Body`; validasi strict harus dipasang paling dalam agar membaca body final. Wajib ada satu integration test yang mengaktifkan keempatnya bersamaan.
- **Uji strict di M1:** karena endpoint auth/webhook baru ada di M2, M1 wajib memiliki satu route mutasi sensitif nyata (atau route uji transport) yang memverifikasi `RejectUnknownMembers(true)` end-to-end di CI.
- **Validasi runtime:** `oapi-codegen` hanya melakukan decoding tipe, bukan validasi constraint OpenAPI (`minLength`, `minimum`, regex, `required`). Validasi constraint dilakukan eksplisit di boundary DTO/domain; tidak ada middleware `kin-openapi` di hot path. Kepatuhan penuh terhadap OpenAPI diuji di contract test.

## Konsekuensi

- `SetJSONCodec` bersifat process-wide dan tidak disinkronkan; hanya dipanggil sekali sebelum server mulai (dan di `TestMain`), tidak dari library.
- Response `json/v2` mengikuti semantik v2: slice `nil` menjadi `[]`, dan `omitempty` berbeda dari `omitzero`.
- `json/v2` menolak duplicate key dan UTF-8 tidak valid secara default; perilaku ini berlaku untuk seluruh body yang melewati codec.
- `StrictBodyValidation` mendekode body dua kali pada route mutasi (sekali untuk validasi, sekali oleh binder generated). Biaya ini diterima pada M1 karena hanya route mutasi dan jauh lebih murah daripada memelihara fork template.

## Alternatif yang ditolak

- **Fork `strict-http.tmpl`:** biaya sinkronisasi setiap upgrade generator lebih tinggi daripada hook codec resmi.
- **Penanda pada `r.Body`:** penanda hilang karena `runtime.JSONUnmarshalRead` membungkus reader; validasi eksplisit lebih dapat diuji.
- **Huma v2 code-first:** validasi dan error model Huma akan menjadi kontrak framework dan bersaing dengan `errs`; Huma dicatat sebagai *alternatives considered*, bukan profil yang dirawat.
- **`kin-openapi` validation middleware di hot path:** menambah alokasi dan menduplikasi aturan validasi domain.
