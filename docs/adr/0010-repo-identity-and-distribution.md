---
status: accepted
date: 2026-12-02
---

# Identitas Repo, Lisensi, dan Cara Konsumsi Service Starter

Repo ini adalah **service starter** yang di-clone dan di-rename, bukan pustaka yang diimpor permanen. Module path, lisensi, dan alat rename harus dikunci sebelum kode pertama ditulis agar tidak ada churn import path di seluruh package.

## Keputusan

- **Module path:** `github.com/mahendraizza/go-service-starter` (nama final menunggu konfirmasi pada review ADR ini).
- **Lisensi:** Apache-2.0 dengan berkas `NOTICE` sejak commit pertama. Lisensi ini memberi patent grant eksplisit dan lebih aman untuk adopsi korporat.
- **Pemeriksaan lisensi:** CI menjalankan pemeriksaan allowlist lisensi dependensi dan menghasilkan SBOM; dependensi copyleft yang tidak disetujui menggagalkan build rilis.
- **Konsumsi template:** `make init MODULE=github.com/<org>/<repo>` menjadi jalur utama. Script memvalidasi sintaks Go module path, menolak berjalan jika working tree Git kotor, hanya mengubah berkas proyek, dan tidak menyentuh direktori `.git`. `gonew` didokumentasikan sebagai alternatif.
- **Bukan library:** tidak ada komitmen API stability untuk package internal; konsumen mengganti module path ke proyek mereka.

## Konsekuensi

- Nama repo dan module path harus final sebelum publikasi pertama; menggantinya setelah kode tersebar mahal.
- Setiap dependensi baru harus lolos allowlist lisensi.
- Scaffolding dan dokumentasi onboarding harus menyebut langkah rename module.

## Alternatif yang ditolak

- **`go-starter-framework`:** menyiratkan pustaka yang diimpor, bukan starter yang di-clone.
- **MIT:** sederhana, tetapi tidak memberi patent grant eksplisit.
- **Dipakai sebagai library:** memaksa kompatibilitas API internal dan mengaburkan batas domain.
