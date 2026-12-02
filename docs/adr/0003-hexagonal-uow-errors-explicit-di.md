---
status: accepted
date: 2026-12-02
---

# Bentuk Heksagonal, Kontrak `uow` Murni, Pemetaan Error, dan DI Eksplisit

Inti bisnis harus bebas dari infrastruktur, tetapi usecase tetap perlu mengikat mutasi repositori, audit, dan job queue dalam satu transaksi ACID tanpa mengekspos `pgx.Tx`. Kami memakai empat lapisan heksagonal, paket kontrak transaksi murni, dan composition root manual tanpa `init()` maupun reflection container.

## Keputusan

- **Lapisan:** `domain` (entitas, value object, invarian, typed error; nol impor infrastruktur), `usecase` (orkestrasi, Inbound/Outbound Ports), `adapter/in` dan `adapter/out` (protokol dan teknologi), serta `platform` (kontrak dan adapter lintas modul).
- **`internal/platform/uow`** hanya mengimpor `context` dan mendefinisikan `TxManager.WithinTx(ctx, fn)` serta `WithForcePrimary(ctx)`/`IsForcePrimary(ctx)`. Tidak ada impor `pgx` di paket ini.
- **`internal/platform/db`** menyediakan `PgxTxManager.WithinTx` yang membuka `pgx.Tx`, menyisipkannya ke context melalui key unexported, dan menangani commit/rollback. Adaptor Postgres mengekstrak transaksi aktif melalui `db.ExtractTx(ctx)`.
- **`internal/platform/errs`** mendefinisikan `DomainError` dengan `Kind`, `Code`, pesan publik, dan `FieldErrors`. Inbound adapter memetakannya ke RFC 9457 (`application/problem+json`) dan gRPC status. `KindMalformedInput` → 400, `KindValidation` → 422, `KindConflict` → 409, plus `KindPreconditionRequired` → 428 dan `KindPreconditionFailed` → 412 (lihat ADR-0007).
- **DI:** composition root manual di `internal/app`. Tidak ada `init()`, tidak ada God Struct, tidak ada reflection container. Setiap modul menerima struct `Deps` spesifik dan memvalidasi dependensi wajib secara fail-fast di `NewModule`.
- **Siklus hidup:** tujuh tahap deterministik (config → logger/tracer/metrics → adapter infrastruktur → registrasi modul → tiga listener → pre-drain SIGTERM → penutupan LIFO).
- **Batas impor** ditegakkan `depguard`: `domain` tidak boleh mengimpor `platform`, `net/http`, `pgx`, `valkey`, atau modul lain; `usecase` hanya boleh mengimpor domain sendiri, `errs`, `uow`, `context`, dan `log/slog`.

## Konsekuensi

- Mengganti teknologi outbound (PostgreSQL, Valkey, queue) tidak mengubah domain/usecase.
- Handler dan worker berbagi pemetaan error yang sama.
- Penambahan modul memerlukan registrasi eksplisit; scaffolding AST menulis titik registrasi, bukan string replacement berbasis komentar.

## Alternatif yang ditolak

- **`google/wire`/`goforj/wire`:** codegen tambahan dengan keuntungan kecil pada ukuran graf M1.
- **`uber-go/fx`/`dig`:** reflection container menyembunyikan graf konstruksi dan menambah risiko gagal saat deploy.
- **Mengekspos `pgx.Tx` ke usecase:** melanggar batas heksagonal dan `depguard`.
