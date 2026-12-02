package requestid

import (
	"context"
	"net/http"
	"strings"

	"uuid"
)

const Header = "X-Request-ID"

type ctxKey struct{}

// Middleware membaca atau membangkitkan X-Request-ID dan menyimpannya ke
// context serta header respons.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get(Header))
		if id == "" || len(id) > 128 {
			id = uuid.NewV7().String()
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, id)
		w.Header().Set(Header, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// FromContext mengembalikan request ID, atau string kosong.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}
