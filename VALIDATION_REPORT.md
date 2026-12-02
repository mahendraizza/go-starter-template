# Laporan Validasi Data & Kelayakan Implementasi

**Proyek:** Starter Framework Backend Go  
**Tanggal validasi:** 2 Desember 2026  
**Status gerbang:** `AMBER — CONDITIONALLY APPROVED, MENUNGGU REVIEW`  
**Kode/desain yang sudah ditulis:** **Belum ada.** Laporan ini adalah gate sebelum implementasi.

---

## 0. Ringkasan Eksekutif

1. **Dokumen arsitektur utama valid secara garis besar.** Klaim runtime Go 1.27.4, Green Tea GC, `encoding/json/v2`, `goroutineleak`, `b.Loop()`, container-aware `GOMAXPROCS`, dan perilaku drain `net/http` terverifikasi terhadap dokumentasi resmi Go dan probe lokal.
2. **Namun dokumen tersebut bukan spesifikasi normatif.** PDF tidak memiliki author, versi dokumen, changelog, atau tanda review; beberapa detail API/Module path salah atau sudah tertinggal dari versi library per Desember 2026.
3. **Ada 12 koreksi yang wajib dilakukan sebelum coding** (River module path, `QueryExecModeExec`, `MinIdleConns`, UUIDv7 di PostgreSQL 17, `pgtestdb`, `valkeylimiter`, pilihan `benchgate`, baseline toolchain, cgo untuk sqllint, wiring `goose`, angka drain HTTP, dan `GOAMD64`). Detail di §4.
4. **Buku referensi tidak dapat dipakai sebagai sumber API modern.** *Mastering Go* adalah edisi 2018 untuk Go 1.10; buku ini masih berguna untuk konsep concurrency, testing, profiling, dan HTTP, tetapi contoh `b.N`, default mux, dan layout pre-modules tidak boleh disalin.
5. **Lingkungan lokal siap untuk implementasi bertahap, dengan catatan.** Go 1.27.2 terpasang (bukan 1.27.4), Docker 28.3.3 tersedia, tetapi workspace belum berupa git repo dan unduhan toolchain 1.27.4 tidak selesai dalam jendela validasi.
6. **Rekomendasi:** setujui arsitektur sebagai baseline dengan koreksi §4, lalu putuskan 10 keputusan di §8. Setelah itu implementasi dapat dimulai dengan vertical slice `orders`.

**Verdict:** `GO` untuk desain dengan koreksi; `NO-GO` untuk menyalin dokumen apa adanya ke kode.

---

## 1. Ruang Lingkup & Metode

### 1.1 Yang divalidasi

- Isi dan metadata kedua PDF.
- Klaim runtime/toolchain Go 1.27.
- Nama API dan perilaku paket standar yang akan dipakai (`encoding/json/v2`, `net/http`, `testing`, `runtime/pprof`).
- Module path, versi, dan API utama library pihak ketiga.
- Klaim performa/keamanan yang menjadi dasar keputusan arsitektur.
- Kesiapan lingkungan lokal (Go, Docker, resource, repo).

### 1.2 Yang tidak divalidasi penuh

- Seluruh 226 referensi di dokumen arsitektur (validasi sampling pada klaim yang menentukan).
- Benchmark pihak ketiga secara independen (angka ditandai `INDIKATIF`).
- Integrasi end-to-end dengan PostgreSQL/Valkey/testcontainers (belum dijalankan).
- Build `pg_query_go/v6` dengan cgo (unduhan/build melewati batas waktu).
- Keamanan kriptografis PASETO secara formal (hanya API dan primitif yang dicek).
- Audit lisensi/legal seluruh dependensi.

### 1.3 Metode

1. Ekstraksi teks PDF dengan `pypdf` dan Ghostscript; gambar chart pada hal. 23 dan 32 diekstrak dan dibaca manual.
2. Inventaris klaim dari dokumen arsitektur dan buku.
3. Verifikasi ke sumber primer: `go.dev`, `pkg.go.dev`, `proxy.golang.org`, GitHub API, dokumentasi PostgreSQL, Docker Hub.
4. Probe lokal: `go doc`, kompilasi program kecil, `pprof.Lookup`, `go env`, Docker version.
5. Klasifikasi status dan penyusunan rekomendasi.

### 1.4 Legenda status

| Status | Arti |
|---|---|
| ✅ `TERVERIFIKASI` | Cocok dengan sumber primer dan/atau probe lokal. |
| 🟡 `SEBAGIAN` | Konsep benar, tetapi detail/angka bergantung konteks atau perlu klarifikasi. |
| ⚠️ `INDIKATIF` | Berasal dari benchmark vendor/blog; belum direproduksi. |
| ❌ `KOREKSI` | Bertentangan dengan sumber primer/API aktual. |
| ⏳ `BELUM` | Belum diverifikasi dalam jendela validasi ini. |

---

## 2. Inventaris Sumber

| Sumber | Ukuran | Halaman | SHA-256 | Metadata | Kualitas ekstraksi |
|---|---:|---:|---|---|---|
| `Arsitektur Starter Framework Backend Go.pdf` | 2,5 MB | 60 | `6f902c085cc2342363104fbc63cdfe4fb2469f4c3760bca32778bb87fe26b5ba` | Title saja; Producer: Skia/PDF m160 Google Docs Renderer; tanpa author/tanggal/versi | Teks terbaca, tetapi spasi antarkata rusak; 2 halaman berupa gambar chart (hal. 23, 32) |
| `Packt.Mastering.Go.www.EBooksWorld.ir_copy.pdf` | 10,6 MB | 598 | `38e216e1db62fc02fc154acf9bd68c99a6dc09cf9a5fcbdd223074d3bc974b45` | Author: Mihalis Tsoukalos; CreationDate: 2018-04-30; Title: Mastering Go; Packt Publishing | Teks baik; chapter relevan diekstrak terpisah |

**Catatan provenance:** Dokumen arsitektur tidak memiliki author, versi, changelog, atau tanda tangan review. Karena itu ia diperlakukan sebagai **design proposal**, bukan sumber normatif. Buku referensi adalah **edisi pertama 2018** dan secara eksplisit memakai **Go 1.10** (lihat Chapter 11, hal. cetak 419).

### 2.1 Otoritas sumber

| Peringkat | Sumber | Dipakai untuk |
|---|---|---|
| 1 | `go.dev`, `pkg.go.dev`, `proxy.golang.org`, GitHub API, PostgreSQL docs, Docker Hub | Fakta runtime, API, versi, image |
| 2 | Dokumen arsitektur PDF | Niat desain, keputusan, struktur |
| 3 | *Mastering Go* (2018) | Konsep dasar, bukan API 2026 |
| 4 | Blog/vendor benchmark yang dikutip PDF | Angka indikatif, bukan bukti |

---

## 3. Hasil Validasi

### 3.1 Runtime & Toolchain Go

| # | Klaim dokumen | Status | Bukti / catatan |
|---|---|---|---|
| R1 | Go 1.27.4 dirilis 10 November 2026 | ✅ | `go.dev/doc/devel/release`: `go1.27.4 (released 2026-11-10)` |
| R2 | Go 1.27.0 dirilis 19 Agustus 2026 | ✅ | Halaman yang sama: `go1.27.0 (released 2026-08-19)` |
| R3 | Go 1.25 EOL 19 Agustus 2026 | ✅ | Kebijakan “supported until two newer major releases”; 1.27.0 dirilis tanggal tersebut |
| R4 | Green Tea GC default sejak Go 1.26 | ✅ | Go 1.26 release notes: “enabled by default”; ekspektasi 10–40% pengurangan overhead GC |
| R5 | Size-specialized malloc: ≤30% untuk alokasi <80 byte, ~1% overall, +60 KB biner | ✅ | Go 1.27 release notes, bagian “Faster memory allocation” |
| R6 | `encoding/json/v2` + `jsontext` GA di Go 1.27 | ✅ | Go 1.27 release notes; blog “A new Go API for JSON” bertanggal 4 November 2026 |
| R7 | `goroutineleak` profile GA | ✅ | Go 1.27 release notes; probe lokal `pprof.Lookup("goroutineleak")` mengembalikan non-nil pada Go 1.27.2 |
| R8 | `b.Loop()` tidak lagi menghambat inlining sejak Go 1.26 | ✅ | Go 1.26 release notes, bagian benchmark; `go doc testing.B.Loop` tersedia lokal |
| R9 | Container-aware `GOMAXPROCS` sejak Go 1.25 | ✅ | Go 1.25 release notes, bagian Runtime |
| R10 | HTTP/1 `Response.Body` otomatis drain saat `Close()` di Go 1.27 | ✅ | Go 1.27 release notes: “up to a conservative limit” |
| R11 | Batas drain ~256 KiB / 50 ms | ⚠️ | Angka ini pengamatan komunitas, bukan angka resmi; jangan dijadikan kontrak |
| R12 | `GOAMD64=v3` adalah “batas atas aman” | 🟡 | Ini kebijakan deployment, bukan fakta universal; v3 membutuhkan fitur CPU tertentu. Validasi terhadap fleet target |

**Kesimpulan:** klaim runtime utama akurat. Yang perlu diperbaiki hanyalah cara menyajikan angka drain dan `GOAMD64`.

### 3.2 Standard Library & Perilaku API

| # | Klaim/perilaku | Status | Bukti / catatan |
|---|---|---|---|
| S1 | `json/v2` menyediakan `MarshalWrite`, `UnmarshalRead`, `MarshalEncode`, `UnmarshalDecode`, `RejectUnknownMembers` | ✅ | `go doc encoding/json/v2` pada Go 1.27.2 |
| S2 | Nama paket adalah `json`, bukan `jsonv2` | 🟡 | Import alias `jsonv2` hanya konvensi; kode harus `import jsonv2 "encoding/json/v2"` |
| S3 | `nil` slice/map dimarshal sebagai `[]`/`{}` | ✅ | Probe lokal: `{"nil_slice":[],"nil_map":{}}` |
| S4 | `omitempty` menghilangkan representasi JSON kosong; integer `0` tetap dicetak | ✅ | Probe lokal: `"zero_int":0` tetap ada |
| S5 | `omitzero` menghilangkan zero value Go | ✅ | Probe lokal: field `zero_int2` hilang |
| S6 | Duplicate key dan invalid UTF-8 ditolak secara default | ✅ | Probe lokal: error `duplicate object member name` dan `invalid UTF-8` |
| S7 | Case-insensitive unmarshal bukan default | ✅ | Probe lokal: `{"FOO":1}` tidak mengisi field `foo`; perlu `MatchCaseInsensitiveNames(true)` |
| S8 | `RejectUnknownMembers(true)` menolak field tak dikenal | ✅ | Probe lokal |
| S9 | `http.ResponseController` punya `SetReadDeadline`, `SetWriteDeadline`, `Flush` | ✅ | `go doc net/http.ResponseController` |
| S10 | `http.MaxBytesReader` tersedia | ✅ | `go doc net/http.MaxBytesReader` |
| S11 | `net/http` belum punya HTTP/3 produksi; quic-go opsional | ⏳ | Tidak diverifikasi mendalam; perlu cek rilis `quic-go/http3` saat implementasi |
| S12 | `103 Early Hints` sejak Go 1.19 | 🟡 | Konsep benar; tidak diuji pada Go 1.27 |

**Kesimpulan:** API `json/v2` yang dipakai dokumen valid. Perhatikan import alias dan perbedaan semantik `omitempty`/`omitzero`.

### 3.3 Database, Migrasi, dan Query

| # | Klaim dokumen | Status | Bukti / catatan |
|---|---|---|---|
| D1 | `pgx/v5` + `pgxpool` adalah driver native pilihan | ✅ | `github.com/jackc/pgx/v5 v5.13.0` (2026-11-11) |
| D2 | Default `QueryExecModeCacheStatement` | ✅ | Source `conn.go`: default mode |
| D3 | `QueryExecModeExec` = 1 round-trip, **hasil biner**, tanpa server-side state | ❌ | Source pgx: mode ini memakai **text-formatted parameters and results**. Bukan biner |
| D4 | `QueryExecModeExec`/`cache_describe` aman untuk PgBouncer; `describe_exec` tidak | ✅ | Dokumentasi source pgx; `describe_exec` bermasalah pada transaction pooling |
| D5 | `pgxpool.Config` punya `MaxConns`, `MinConns`, `MaxConnLifetimeJitter`, `HealthCheckPeriod` | ✅ | `go doc pgxpool.Config` v5.13.0 |
| D6 | Tidak ada padanan `SetMaxIdleConns`; gunakan `MinConns` | ❌ | v5.13.0 punya `MinIdleConns`; dokumentasinya menyebut lebih superior dari `MinConns` untuk menjaga idle floor |
| D7 | Default `MaxConns` = `max(4, runtime.NumCPU())` | ✅ | Source `pgxpool/pool.go` |
| D8 | `ValidateConnectTargetSessionAttrsReadWrite` tersedia | ✅ | `go doc pgconn.ValidateConnectTargetSessionAttrsReadWrite` |
| D9 | `Pool.Reset()` untuk invalidasi saat 25006/0A000 | ✅ | `go doc pgxpool.Pool.Reset`; kode error PostgreSQL valid |
| D10 | `TraceQueryEnd` baru terpanggil setelah `Rows.Close()`/iterasi selesai | ✅ | Source `rows.go` memanggil tracer saat close/EOF |
| D11 | `goose.NewProvider` + `lock.NewPostgresSessionLocker` | ✅ | `go doc` v3.30.2; namun harus dipasang via `goose.WithSessionLocker(locker)` |
| D12 | `sqlc/db-prepare` valid di `sqlc.yaml` v2 | ✅ | Dokumentasi sqlc; sqlc terbaru v1.31.1 |
| D13 | `pg_query_go/v6` menyediakan `Parse` | ✅ | Source v6.2.5; build cgo belum diselesaikan |
| D14 | Semua PK UUIDv7 pada PostgreSQL 17 | ❌ | PostgreSQL 17 **tidak** punya `uuidv7()`; fungsi native ada di PostgreSQL 18+. PG17 hanya `gen_random_uuid()` (v4) |
| D15 | `pgtestdb` untuk clone DB per test | 🟡 | Path yang benar: `github.com/peterldowns/pgtestdb` v0.1.1 (2024-10-15); rilis terakhir sudah lama |
| D16 | Image `postgres:17-alpine` dan `valkey/valkey:8.0-alpine` | ✅ | Docker Hub: kedua tag aktif (update Nov 2026) |

**Kesimpulan:** fondasi PostgreSQL kuat, tetapi ada dua koreksi teknis penting (D3, D6) dan satu gap arsitektural (D14). UUIDv7 harus dibuat di aplikasi atau baseline DB dinaikkan ke 18/19.

### 3.4 Library & Pola Arsitektur

| # | Klaim dokumen | Status | Bukti / catatan |
|---|---|---|---|
| L1 | `chi/v5` ramping, nol dependensi | ✅ | `go.mod` chi v5.5.0 tidak memiliki `require` eksternal |
| L2 | `caarlos0/env/v11` + `env.ParseAs[T]()` | ✅ | `go doc` v11.4.2 |
| L3 | PASETO v4.public (Ed25519) dan v4.local | ✅ | `aidanwoods.dev/go-paseto v1.6.0`; tipe kunci dan protokol v4 tersedia |
| L4 | `valkey-go` + `valkeylimiter` GCRA | ✅ | `valkey-go v1.0.80`; `valkeylimiter` adalah **modul terpisah** v1.0.80 |
| L5 | GCRA memakai `redis.call("TIME")` dan TAT per key | ✅ | Source `valkeylimiter/limiter.go` |
| L6 | `otter/v2` punya `ExpiryAccessing`, `RefreshWriting`, `Invalidate`, `InvalidateAll` | ✅ | `go doc` v2.4.0 |
| L7 | River adalah adapter default, `InsertTx` atomik | ✅ | API `Client[TTx].InsertTx(ctx, tx, args, opts)`; tetapi module path dokumen salah |
| L8 | Module path River `riverqueue/river` | ❌ | Yang benar `github.com/riverqueue/river` v0.51.2 (2026-11-09) |
| L9 | River stabil untuk produksi | 🟡 | Versi masih `v0.x`; API dapat berubah sebelum v1 |
| L10 | `sony/gobreaker/v2` dengan `ErrOpenState`/`ErrTooManyRequests` | ✅ | `go doc` v2.4.0 |
| L11 | `cenkalti/backoff/v5` dengan `RetryAfterError` | ✅ | `go doc` v5.0.3; konstruktor `RetryAfter(seconds int)` dan tipe `RetryAfterError` ada |
| L12 | `goforj/wire` adalah fork aktif; `google/wire` diarsipkan | ✅ | GitHub API: google/wire archived; goforj/wire v1.3.1 aktif |
| L13 | `benchgate` untuk gate alokasi | 🟡 | Dua proyek berbeda: `github.com/ofershap/benchgate` v0.1.0 dan `github.com/luthersystems/elps/cmd/benchgate`; pilih satu |
| L14 | `oapi-codegen` / Huma v2 tersedia | ✅ | oapi-codegen v2.9.0; Huma v2.41.0 |
| L15 | `testcontainers-go` + modul postgres/valkey | ✅ | v0.45.0; modul `modules/postgres`, `modules/valkey` tersedia |
| L16 | `diode.NewWriter` untuk async log | ✅ | `github.com/rs/zerolog/diode` v1.35.1 |

**Kesimpulan:** mayoritas library valid. Risiko utama ada pada River (path + pre-v1), `pgtestdb` (maintenance), dan pemilihan `benchgate`.

### 3.5 Klaim Performa & Keamanan

| # | Klaim | Status | Catatan |
|---|---|---|---|
| P1 | `json/v2` menyamai Sonic di ARM64 dengan memori 54% lebih hemat | ⚠️ | Chart hal. 23 bersumber dari Skoredin.pro; bukan reproduksi independen |
| P2 | Otter v2 unggul 1,5x atas Theine, hit ratio 72,2%/55,5% | ⚠️ | Chart hal. 32 dari benchmark vendor Otter |
| P3 | `valkey-go` ~14x throughput vs go-redis | ⚠️ | Klaim vendor; perlu harness sendiri |
| P4 | River ~46.000 jobs/detik | ⚠️ | Benchmark vendor |
| P5 | pgxpool MaxConns 10→25 memangkas p99 247→28 ms | ⚠️ | Studi kasus, bukan jaminan |
| P6 | Keyset pagination ~6.000x lebih cepat dari OFFSET dalam | ⚠️ | Blog/lab; angka sangat bergantung dataset |
| P7 | Casbin melonjak 23,9–90,3 ms pada 110.000 aturan | ⚠️ | Benchmark vendor |
| P8 | Brotli level 4–5 ~40 MB/s/core | ⚠️ | Analisis vendor |
| P9 | Green Tea GC memangkas 10–40% overhead | 🟡 | Angka resmi adalah **ekspektasi**, bukan jaminan per workload |
| P10 | BREACH mitigation, RFC 9457, PASETO, GCRA | 🟡 | Desain konseptual benar; keamanan aktual harus diuji (threat model, test vectors) |

**Kesimpulan:** angka performa tidak boleh menjadi acceptance criteria tanpa harness internal. Dokumen sudah menyatakan ini, tetapi tabel-tabelnya tetap perlu ditandai “indikatif” agar tidak dikutip sebagai fakta.

---

## 4. Koreksi Wajib Sebelum Coding

| ID | Temuan | Dampak jika tidak dikoreksi | Tindakan |
|---|---|---|---|
| **K-01** | Module path River `riverqueue/river` salah | `go get`/import gagal | Gunakan `github.com/riverqueue/river`; pin v0.51.2; pantau v1 |
| **K-02** | `QueryExecModeExec` disebut “hasil biner” | Salah klaim performa/tipe; bisa memengaruhi encoding | Perbaiki ADR: mode ini memakai **text format**; pilih `cache_describe` bila butuh hasil biner dan PgBouncer mendukung prepared statement |
| **K-03** | `MinIdleConns` tidak ada dalam pemetaan | Konfigurasi pool tidak optimal | Tambahkan `DB_MIN_IDLE_CONNS`; gunakan `MinIdleConns` untuk idle floor, `MinConns` untuk warm floor |
| **K-04** | UUIDv7 native tidak ada di PostgreSQL 17 | Migrasi `uuidv7()` gagal | Generate UUIDv7 di Go (`google/uuid.NewV7`) atau naikkan baseline ke PostgreSQL 18/19 |
| **K-05** | `pgtestdb` tanpa path yang benar | Dependency salah/typo | Gunakan `github.com/peterldowns/pgtestdb` v0.1.1; evaluasi maintenance |
| **K-06** | `valkeylimiter` dianggap bagian dari `valkey-go` | `go get` parent tidak menarik package | Tambahkan modul terpisah `github.com/valkey-io/valkey-go/valkeylimiter` v1.0.80 |
| **K-07** | `benchgate` ambigu (dua proyek) | Gate CI tidak konsisten | Pilih `github.com/ofershap/benchgate` atau `luthersystems/elps/cmd/benchgate`; pin dan dokumentasikan threshold |
| **K-08** | Baseline Go 1.27.4 vs lokal 1.27.2 | Build tidak reprodusibel | Pin `go 1.27.4` + `toolchain go1.27.4`; siapkan image CI; verifikasi `go version` |
| **K-09** | `CGO_ENABLED=0` vs `pg_query_go/v6` | Build sqllint gagal | Pisahkan binary cgo atau gunakan `wasilibs/go-pgquery`; dokumentasikan matrix build |
| **K-10** | `goose.NewProvider` + locker wiring | Kode contoh tidak cocok API | Gunakan `goose.WithSessionLocker(lock.NewPostgresSessionLocker(...))` |
| **K-11** | Angka drain HTTP ~256 KiB/50 ms | Ekspektasi salah | Gunakan angka resmi “conservative limit”; tetap batasi body secara eksplisit |
| **K-12** | `GOAMD64=v3` dianggap universal | Crash SIGILL di CPU lama | Validasi fleet; jangan hardcode v3 tanpa matriks CPU |

**Koreksi minor:** tanggal arsip `google/wire` (22 vs 25 Agustus 2025), nama paket `json` vs alias `jsonv2`, dan tanggal “GA” `json/v2` (blog 4 Nov 2026 vs ketersediaan di Go 1.27.0 19 Agu 2026).

---

## 5. Buku Referensi: Yang Boleh dan Tidak Boleh Dipakai

**Identitas:** *Mastering Go*, Mihalis Tsoukalos, Packt Publishing, edisi pertama 2018, ISBN 978-1-78862-654-5. Chapter 11 secara eksplisit memakai **Go 1.10** (hal. cetak 419).

| Chapter | Topik | Relevansi untuk proyek | Caveat |
|---|---|---|---|
| 2 | Go internals, GC, unsafe, defer/panic/recover | Konsep dasar | GC yang dijelaskan adalah generasi pra-Green Tea; jangan dipakai untuk klaim 2026 |
| 6 | Packages, `init()`, tooling | Dasar packaging | Pre-modules; `GOPATH`/`go get` lama tidak berlaku |
| 7 | Reflection & interfaces | Dasar interface | Tidak mencakup generics (Go 1.18+) |
| 9 | Goroutines, channels, pipelines | Fondasi concurrency | Tetap relevan; modernkan dengan `context` dan `errgroup` |
| 10 | Select, timeout, mutex, race, context, worker pool | Fondasi concurrency | Pola timeout lama perlu disesuaikan dengan `context.Context` modern |
| 11 | Testing, benchmark, pprof, trace | Fondasi testing/profiling | Benchmark memakai `b.N`; proyek ini wajib `b.Loop()`. Contoh pprof memakai default mux |
| 12 | `net/http`, client/server, timeout | Fondasi HTTP | Contoh memakai `http.ListenAndServe`/default mux dan hanya `ReadTimeout`/`WriteTimeout`; tidak memenuhi standar split port + `ReadHeaderTimeout`/`IdleTimeout` |
| 13 | TCP/UDP/RPC server-client | Fondasi network programming | Tidak langsung dipakai untuk REST/gRPC modern |

**Kesimpulan:** gunakan buku untuk **konsep** dan latihan, bukan untuk **API contract** atau **production hardening**. Setiap contoh harus dimodernisasi dan diuji ulang di Go 1.27.

---

## 6. Kesiapan Lingkungan

| Item | Hasil | Status |
|---|---|---|
| OS/arch | Linux amd64 | ✅ |
| Go terpasang | `go1.27.2 linux/amd64` | 🟡 bukan 1.27.4 |
| `GOTOOLCHAIN` | `auto` | ✅ |
| `GOPROXY` | `https://proxy.golang.org,direct` | ✅ |
| `CGO_ENABLED` | `1` | ✅ (cocok untuk `pg_query_go`, tetapi perlu matrix no-cgo) |
| `GOAMD64` | `v1` | 🟡 perlu keputusan deployment |
| `encoding/json/v2` | Tersedia; probe berhasil | ✅ |
| `testing.B.Loop` | Tersedia | ✅ |
| `goroutineleak` | `pprof.Lookup` non-nil | ✅ |
| Docker | 28.3.3 | ✅ |
| Docker Compose | v2.39.2-desktop.1 | ✅ |
| Git repo | Belum ada | ⏳ perlu `git init` |
| Workspace | Hanya dua PDF | ✅ bersih |
| RAM | 7,7 GiB (≈5,2 GiB available) | 🟡 cukup untuk Postgres+Valkey, ketat untuk full observability stack |
| Disk | ≈611 GiB free | ✅ |
| Go 1.27.4 toolchain | Tersedia di `go.dev/dl`; unduhan lokal tidak selesai | ⏳ perlu instalasi eksplisit |
| `pg_query_go/v6` build | Source ada; build cgo belum selesai | ⏳ perlu uji build |
| Testcontainers | Belum dijalankan | ⏳ perlu uji `postgres:17-alpine` + `valkey:8.0-alpine` |

---

## 7. Risiko & Gap

| ID | Risiko | Dampak | Mitigasi |
|---|---|---|---|
| **G-01** | Baseline toolchain tidak seragam (1.27.2 vs 1.27.4) | Build/benchmark tidak reprodusibel | Pin `go 1.27.4`, `toolchain`, dan image CI |
| **G-02** | UUIDv7 vs PostgreSQL 17 | Migrasi gagal / desain PK berubah | Generate UUIDv7 di Go atau naikkan baseline DB |
| **G-03** | River masih v0.x | Breaking change | Isolasi di balik `JobQueuePort`; pin dan uji upgrade |
| **G-04** | `pg_query_go` butuh cgo | CI `CGO_ENABLED=0` gagal | Binary sqllint terpisah atau `wasilibs/go-pgquery` |
| **G-05** | Belum ada git/module path | Tidak bisa `go mod`, CI, review | Putuskan module path dan `git init` |
| **G-06** | Benchmark vendor tidak reprodusibel | Keputusan teknologi bisa salah | Bangun harness internal; tandai semua angka indikatif |
| **G-07** | `benchgate` belum dipilih | Gate CI tidak jelas | Pilih satu tool, pin, tulis threshold/waiver |
| **G-08** | `pgtestdb` rilis 2024 | Maintenance risk | Evaluasi; fallback template DB + `CREATE DATABASE ... TEMPLATE` |
| **G-09** | RAM 7,7 GiB | OOM saat full stack | Profil compose terpisah; batasi container |
| **G-10** | Dokumen arsitektur tanpa versi/review | Scope drift | Buat ADR bernomor dan changelog; review per PR |
| **G-11** | Klaim keamanan belum diuji | False sense of security | Threat model, test vector PASETO, uji BREACH/rate-limit |
| **G-12** | `goforj/wire` pihak ketiga | Supply-chain risk | Review lisensi/maintainer; alternatif manual DI |

---

## 8. Keputusan yang Dibutuhkan (Review Gate)

> Implementasi **tidak dimulai** sampai keputusan berikut dicatat. Rekomendasi ada di kolom kanan.

| ID | Pertanyaan | Opsi | Rekomendasi |
|---|---|---|---|
| **D1** | Scope fase pertama? | (a) Core saja; (b) Core + Advanced; (c) vertical slice minimal | **(c) Core + satu vertical slice `orders`**, lalu Advanced via feature flag |
| **D2** | Baseline Go? | (a) 1.27.4; (b) 1.27.2 lokal | **(a) 1.27.4**, pin di `go.mod` dan CI |
| **D3** | Module path/repo? | Isi sendiri | `github.com/<org>/<nama>`; perlu keputusan Anda |
| **D4** | Database & UUID? | (a) PG17 + UUIDv7 di Go; (b) PG18/19 + `uuidv7()` | **(a)** jika PG17 dipertahankan; **(b)** jika greenfield dan boleh upgrade |
| **D5** | API contract? | (a) Spec-first oapi-codegen; (b) Code-first Huma | **(a)** untuk kontrak publik; (b) untuk tim tunggal |
| **D6** | Auth? | (a) PASETO v4.public; (b) JWT/OIDC; (c) keduanya | **(a)** default; (b) hanya jika ada IdP |
| **D7** | Queue/broker? | (a) River; (b) Asynq; (c) NATS JetStream | **(a)** default Core; Advanced opt-in |
| **D8** | Observability? | (a) OTel + Prometheus + Grafana; (b) Prometheus saja | **(a)** dengan compose profile terpisah |
| **D9** | Performance gate? | (a) `ofershap/benchgate`; (b) `elps/cmd/benchgate`; (c) internal | **(a)** atau internal berbasis `x/perf` |
| **D10** | CI platform? | GitHub Actions / GitLab / lain | Sesuaikan; butuh pinned Go 1.27.4 |

---

## 9. Checklist Pasca-Persetujuan (Belum Dikerjakan)

- [ ] `git init`, `go.mod` dengan `go 1.27.4` + `toolchain go1.27.4`, `.gitignore`, LICENSE.
- [ ] `docs/adr/` berisi ADR-001…ADR-0xx dengan koreksi K-01…K-12.
- [ ] Skeleton `cmd/api`, `internal/app`, `internal/config`, `internal/platform/{uow,errs,db,httpserver,...}`.
- [ ] Vertical slice `orders`: domain → usecase → postgres (sqlc) → HTTP (chi + json/v2) + unit test.
- [ ] Testcontainers Postgres 17 + Valkey 8; `go test -race`.
- [ ] `cmd/sqllint` (pg_query_go atau wasilibs) + `sqlc vet`.
- [ ] Middleware fondasi: Request-ID, CORS/security headers, MaxBytes, RFC 9457, Idempotency-Key.
- [ ] Split server: API, Ops (`/healthz`, `/readyz`, `/metrics`), Pprof loopback.
- [ ] Benchmark harness + baseline `allocs/op`/`B/op`; gate CI.
- [ ] `govulncheck` + OSV/GHSA; `golangci-lint` (depguard, sloglint).
- [ ] `compose.yaml` + `.env.example`; dokumentasi onboarding.

---

## 10. Lampiran

### A. Versi modul per 2 Desember 2026

Diambil dari `proxy.golang.org/@latest`; ini bukan komitmen, hanya titik awal pin.

| Modul | Versi | Tanggal |
|---|---|---|
| `github.com/jackc/pgx/v5` | v5.13.0 | 2026-11-11 |
| `github.com/go-chi/chi/v5` | v5.5.0 | 2026-10-14 |
| `github.com/pressly/goose/v3` | v3.30.2 | 2026-11-25 |
| `github.com/testcontainers/testcontainers-go` | v0.45.0 | 2026-11-05 |
| `github.com/caarlos0/env/v11` | v11.4.2 | 2026-11-02 |
| `aidanwoods.dev/go-paseto` | v1.6.0 | 2025-12-27 |
| `github.com/valkey-io/valkey-go` | v1.0.80 | 2026-11-16 |
| `github.com/valkey-io/valkey-go/valkeylimiter` | v1.0.80 | 2026-11-16 |
| `github.com/maypok86/otter/v2` | v2.4.0 | 2026-10-19 |
| `github.com/riverqueue/river` | v0.51.2 | 2026-11-09 |
| `github.com/nats-io/nats.go` | v1.56.0 | 2026-11-17 |
| `github.com/twmb/franz-go` | v1.22.3 | 2026-11-09 |
| `github.com/cenkalti/backoff/v5` | v5.0.3 | 2025-07-23 |
| `github.com/sony/gobreaker/v2` | v2.4.0 | 2026-01-01 |
| `github.com/pganalyze/pg_query_go/v6` | v6.2.5 | 2026-09-30 |
| `github.com/wasilibs/go-pgquery` | pseudo-version | 2026-12-01 |
| `github.com/oapi-codegen/oapi-codegen/v2` | v2.9.0 | 2026-11-21 |
| `github.com/danielgtaylor/huma/v2` | v2.41.0 | 2026-11-17 |
| `github.com/redis/rueidis` | v1.0.80 | 2026-11-16 |
| `github.com/klauspost/compress` | v1.20.5 | 2026-11-19 |
| `github.com/andybalholm/brotli` | v1.3.0 | 2026-11-09 |
| `github.com/vikstrous/dataloadgen` | v0.0.10 | 2025-08-06 |
| `github.com/peterldowns/pgtestdb` | v0.1.1 | 2024-10-15 |
| `github.com/goforj/wire` | v1.3.1 | 2026-10-21 |
| `golang.org/x/time` | v0.16.0 | 2026-08-19 |
| `golang.org/x/sync` | v0.25.0 | 2026-10-15 |
| `golang.org/x/perf` | pseudo-version | 2026-11-17 |
| `github.com/ofershap/benchgate` | v0.1.0 | 2026-11-13 |
| `github.com/rs/zerolog` | v1.35.1 | 2026-04-20 |
| `go.uber.org/zap` | v1.28.0 | 2026-04-28 |
| `github.com/prometheus/client_golang` | v1.25.0 | 2026-10-08 |
| `go.opentelemetry.io/otel` | v1.47.0 | 2026-10-02 |
| `github.com/hibiken/asynq` | v0.26.0 | 2026-02-03 |
| `github.com/google/uuid` | v1.6.0 | 2024-01-23 |

### B. Probe lokal yang dijalankan

```text
go version
go env GOTOOLCHAIN GOPROXY GOFLAGS GOAMD64 CGO_ENABLED
go list std | grep encoding/json
go doc encoding/json/v2
go doc encoding/json/v2.RejectUnknownMembers
go doc testing.B.Loop
go doc net/http.ResponseController
go doc net/http.MaxBytesReader
go doc github.com/jackc/pgx/v5/pgxpool.Config
go doc github.com/jackc/pgx/v5/pgconn.ValidateConnectTargetSessionAttrsReadWrite
go doc github.com/pressly/goose/v3.NewProvider
go doc github.com/pressly/goose/v3.WithSessionLocker
go doc github.com/pressly/goose/v3/lock.NewPostgresSessionLocker
go doc github.com/riverqueue/river.Client.InsertTx
go doc github.com/maypok86/otter/v2
go doc github.com/valkey-io/valkey-go/valkeylimiter
go doc github.com/sony/gobreaker/v2
go doc github.com/cenkalti/backoff/v5
```

Probe program kecil juga dijalankan untuk memverifikasi perilaku `json/v2` (nil slice/map, `omitempty`, `omitzero`, duplicate key, invalid UTF-8, case sensitivity, `RejectUnknownMembers`) dan `pprof.Lookup("goroutineleak")`.

### C. Sumber primer utama

- Go release history: <https://go.dev/doc/devel/release>
- Go 1.27 release notes: <https://go.dev/doc/go1.27>
- Go 1.26 release notes: <https://go.dev/doc/go1.26>
- Go 1.25 release notes: <https://go.dev/doc/go1.25>
- JSON v2 blog: <https://go.dev/blog/jsonv2>
- Go downloads: <https://go.dev/dl/?mode=json&include=all>
- PostgreSQL 17 UUID functions: <https://www.postgresql.org/docs/17/functions-uuid.html>
- PostgreSQL 18 UUID functions: <https://www.postgresql.org/docs/18/functions-uuid.html>
- sqlc configuration: <https://docs.sqlc.dev/en/latest/reference/config.html>
- Docker Hub tags: <https://hub.docker.com/v2/repositories/valkey/valkey/tags/8.0-alpine>, <https://hub.docker.com/v2/repositories/library/postgres/tags/17-alpine>
- GitHub API: `google/wire`, `goforj/wire`, `riverqueue/river`, `peterldowns/pgtestdb`, `ofershap/benchgate`

### D. Batasan validasi

- Ekstraksi teks PDF dapat menghilangkan tabel/gambar; dua chart utama (hal. 23 dan 32) sudah diperiksa manual.
- Tidak semua 226 referensi dokumen arsitektur diaudit; fokus pada klaim yang memengaruhi keputusan implementasi.
- Angka benchmark pihak ketiga tidak direproduksi; semua ditandai `INDIKATIF`.
- Toolchain Go 1.27.4 belum terpasang; unduhan melewati batas waktu.
- `pg_query_go/v6` belum berhasil dibangun dengan cgo dalam jendela validasi.
- Kontainer PostgreSQL/Valkey belum dijalankan; integrasi testcontainers belum diuji.
- Versi library dapat berubah setelah 2 Desember 2026; pin ulang saat implementasi.

---

**Status akhir laporan:** `AMBER` — data utama valid, koreksi wajib tercatat, implementasi menunggu keputusan §8.
