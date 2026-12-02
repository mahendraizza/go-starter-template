---
status: accepted
date: 2026-12-02
---

# Konfigurasi ENV Fail-Fast dan Tipe `Secret`

Seluruh konfigurasi aplikasi berasal dari ENV dan divalidasi sekali saat startup. Kami memakai `caarlos0/env/v11` dengan `Validate()` eksplisit, dan membungkus nilai sensitif dalam tipe `Secret` agar log error maupun inspeksi konfigurasi tidak pernah mencetak kredensial.

## Keputusan

- **Loader:** `github.com/caarlos0/env/v11` dengan `env.ParseAs[Config]()`. Zero-dependency, mendukung `envDefault`, `required`, `envPrefix`, dan `envSeparator`.
- **Validasi:** `Config.Validate()` eksplisit memeriksa batas pool, durasi positif, kombinasi feature flag, dan nilai enum. `env.Options{RequiredIfNoDef: true}` tidak diaktifkan pada struct akar karena akan memaksa field Optional gagal saat flag-nya mati.
- **Tipe `Secret`:** field sensitif (`DATABASE_URL`, `MIGRATION_DATABASE_URL`, kunci keyring) memakai wrapper `Secret` yang mengimplementasikan `slog.LogValuer` dan `fmt.Stringer` dengan keluaran `[REDACTED]`. Nilai asli hanya dapat dibaca melalui metode eksplisit yang dipanggil di composition root.
- **Feature flag:** validasi kondisional memastikan `REPLICA_DSN`, `VALKEY_ADDRS`, dan `NATS_URL` hanya wajib ketika fitur terkait diaktifkan.
- **Status `json/v2`:** ketersediaan `encoding/json/v2` tanpa `GOEXPERIMENT` diverifikasi di CI pada toolchain terpin; status GA dicatat di dokumentasi build, bukan diasumsikan.

## Konsekuensi

- Error startup menyebut nama variabel dan aturan yang dilanggar, bukan nilainya.
- Menambah konfigurasi baru berarti menambah field, tag, dan aturan validasi; tidak ada pembacaan ENV tersebar di kode bisnis.
- `Secret` mencegah kebocoran melalui `%v`, `%+v`, `slog.Any`, atau log struct konfigurasi.

## Alternatif yang ditolak

- **`spf13/viper`:** dependensi berat, global singleton, dan masalah decoding nested struct dari ENV.
- **`knadh/koanf`:** berguna untuk multi-sumber YAML/Vault, tetapi belum ada kebutuhan pada M1.
- **`os.LookupEnv` manual:** menghilangkan boilerplate tetapi memicu pengulangan parser di setiap modul baru.
