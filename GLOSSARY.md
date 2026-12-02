# Starter Framework Backend Go

Konteks tunggal untuk service starter backend Go dan slice referensi `orders`. Glosarium ini hanya memuat istilah yang spesifik untuk konteks ini; istilah implementasi seperti pgx, Valkey, atau ETag tidak dimasukkan.

## Language

### Pengiriman & Cakupan

**Service Starter**:
Repositori yang di-clone untuk memulai layanan backend baru; menyediakan wiring dan infrastruktur, bukan pustaka yang diimpor.
_Avoid_: Framework, library, template

**Scope**:
Batas komitmen cakupan: `Core` (harus dibangun dan dipelihara) atau `Optional` (dibangun saat ada konsumen nyata).
_Avoid_: Fase, phase

**Runtime Profile**:
Himpunan komponen yang menyala saat layanan dijalankan: `minimal` (tanpa Valkey/NATS/River) atau `full` (fitur opsional aktif).
_Avoid_: Fase aktif, mode

**Milestone**:
Tahap pengiriman yang dapat diverifikasi: `M1` (slice `orders` end-to-end) atau `M2` (memperluas cakupan Core dan Optional).
_Avoid_: Fase

**Module**:
Unit bisnis terisolasi dengan domain, usecase, adapter, dan skema PostgreSQL sendiri.
_Avoid_: Service, microservice (sebelum benar-benar dipecah)

**Vertical Slice**:
Implementasi end-to-end satu kemampuan bisnis dari domain sampai HTTP, bukan lapisan horizontal.
_Avoid_: Feature

### Orders

**Order**:
Agregat yang mencatat niat pelanggan untuk membeli satu atau lebih line item dalam satu tenant.
_Avoid_: Purchase, transaction, cart

**Line Item**:
Satu baris barang dalam Order dengan kuantitas dan harga satuan pada saat ditambahkan.
_Avoid_: Order line, item

**Tenant**:
Batas isolasi data dan kewenangan; setiap Order dimiliki tepat satu Tenant.
_Avoid_: Account, organization, customer

**Currency**:
Kode ISO 4217 tiga huruf kapital yang berlaku untuk seluruh Order dan tidak berubah setelah dibuat.
_Avoid_: Money, denomination

**Total**:
Jumlah uang dalam minor units yang sama dengan Σ(kuantitas × harga satuan) seluruh Line Item.
_Avoid_: Amount, sum, subtotal

**Order Status**:
Posisi Order dalam siklus hidup: Draft, Placed, Paid, Fulfilled, atau Cancelled.
_Avoid_: State, stage

**Draft**:
Order yang masih dapat diubah line item-nya dan belum dikunci untuk diproses.
_Avoid_: Open, pending

**Placed**:
Order yang sudah dikunci dan siap diproses; line item tidak dapat diubah lagi.
_Avoid_: Submitted, confirmed

**Paid**:
Order Placed yang pembayarannya telah dicatat; pada slice referensi ini transisinya disimulasikan tanpa payment gateway.
_Avoid_: Settled, completed

**Fulfilled**:
Order Paid yang seluruh barangnya telah dipenuhi; status terminal.
_Avoid_: Completed, shipped, delivered

**Cancelled**:
Order Draft atau Placed yang dibatalkan; status terminal.
_Avoid_: Voided, aborted, deleted

**Place**:
Transisi Draft → Placed yang mengunci line item dan memvalidasi invarian Order.
_Avoid_: Submit, confirm

**Pay**:
Transisi Placed → Paid yang mencatat pembayaran.
_Avoid_: Settle, charge

**Fulfill**:
Transisi Paid → Fulfilled yang menandai pemenuhan selesai.
_Avoid_: Complete, ship

**Cancel**:
Transisi Draft/Placed → Cancelled yang menghentikan Order.
_Avoid_: Void, abort, delete

**Order Revision**:
Bilangan naik yang berubah setiap kali keadaan Order dimutasi; dipakai untuk mendeteksi penulisan bersamaan. Disimpan sebagai kolom `revision` dan direpresentasikan pada API sebagai strong ETag quoted `"<revision>"`.
_Avoid_: Version (dalam percakapan domain), ETag (sebagai nama konsep)
