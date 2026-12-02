package uow

import "context"

// TxManager menjalankan fn di dalam satu transaksi. Jika context sudah
// membawa transaksi aktif, implementasi wajib bergabung, bukan membuka
// transaksi baru.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type txKey struct{}
type forcePrimaryKey struct{}

// WithTx menyisipkan handle transaksi ke context. Paket ini sengaja tidak
// mengenal tipe transaksi infrastruktur.
func WithTx(ctx context.Context, tx any) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// TxFromContext mengembalikan handle transaksi aktif, jika ada.
func TxFromContext(ctx context.Context) (any, bool) {
	tx, ok := ctx.Value(txKey{}).(any)
	return tx, ok
}

// WithForcePrimary menandai pembacaan harus diarahkan ke Primary.
func WithForcePrimary(ctx context.Context) context.Context {
	return context.WithValue(ctx, forcePrimaryKey{}, true)
}

// IsForcePrimary melaporkan apakah context meminta pembacaan dari Primary.
func IsForcePrimary(ctx context.Context) bool {
	v, _ := ctx.Value(forcePrimaryKey{}).(bool)
	return v
}
