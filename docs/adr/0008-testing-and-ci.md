---
status: accepted
date: 2026-12-02
---

# Strategi Pengujian, Template DB, dan Gate CI Deterministik

Mock tidak menguji constraint, indeks unik, rencana kueri, atau perilaku PostgreSQL nyata. Kami memakai testcontainers untuk integration test, helper template-clone internal sebagai pengganti `pgtestdb`, dan gate CI yang memblokir regresi `allocs/op`/`B/op` tanpa bergantung pada `ns/op` di shared runner.

## Keputusan

- **Unit test:** domain dan usecase diuji tanpa database, cepat, dan aman untuk `t.Parallel()`.
- **Integration test:** `testcontainers-go` dengan `postgres:17-alpine` (tag terpaku, bukan `latest`); Valkey hanya dinyalakan saat menguji profil `full`. `TestMain` menyalakan satu container per paket, memakai wait strategy eksplisit, dan membersihkan container otomatis.
- **Template DB internal:** migrasi Goose dijalankan sekali ke template database; helper menutup seluruh pool dan `*sql.DB` sebelum `m.Run()`, lalu membuat database per test dengan `CREATE DATABASE ... TEMPLATE ...`. `CREATE DATABASE` dilindungi `sync.Mutex` karena `t.Parallel()` dapat memicu `SQLSTATE 55006`; strategi default `WAL_LOG` dipakai, bukan `FILE_COPY`.
- **Batas resource test:** `TEST_DATABASE_URL` opsional agar lokal/CI dapat berbagi satu instance PostgreSQL lintas paket; fallback ke testcontainers jika kosong. `MaxConns` pool per test 2–4, dan `t.Cleanup` menjalankan `DROP DATABASE IF EXISTS ... WITH (FORCE)`.
- **CI:** GitHub Actions, semua action dipin ke commit SHA penuh (bukan tag mengambang), Go dipin `1.27.4`. Job wajib: `golangci-lint` (depguard + sloglint), `sqlc generate` + `sqlc vet`, `cmd/sqllint` dengan `wasilibs/go-pgquery` + recursive EXPLAIN pada seeded DB, `go test -race ./...`, `govulncheck` + pemindai OSV/GHSA, serta pemeriksaan lisensi/SBOM.
- **Performance gate:** `cmd/benchgate` internal berbasis `golang.org/x/perf/benchfmt` dan `benchmath`. Membandingkan base vs head di runner dan job yang sama secara interleaved, bukan file baseline yang di-commit. Minimum `-count=6`; `allocs/op` pada hot path memakai ambang deterministik `+0`; `B/op` memakai ambang eksplisit per kelompok benchmark. Waiver memiliki plafon dan tanggal kedaluwarsa; waiver kedaluwarsa menggagalkan CI. `ns/op` tidak menjadi gate PR; ia hanya diuji di dedicated perf host pra-rilis.

## Konsekuensi

- Setiap paket integration membutuhkan satu container dan sejumlah database sementara; anggaran koneksi PostgreSQL harus dijaga.
- Regresi alokasi terdeteksi tanpa noise CPU shared runner.
- Menambah atau mengubah action CI wajib memperbarui SHA pin.

## Alternatif yang ditolak

- **`pgtestdb` v0.1.1:** rilis terakhir 2024 dan kurang terkontrol untuk skema per modul; helper internal hanya sekitar 100 baris.
- **`ofershap/benchgate` v0.1.0:** kebutuhan waiver + tanggal kedaluwarsa bersifat kustom dan dependensi `v0.1.0` menambah risiko.
- **Gate `ns/op` di shared runner:** ayunan noise CPU menghasilkan kegagalan palsu.
