package auth

import (
	"net/http"
	"strings"

	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/httperr"
)

// Middleware memverifikasi bearer PASETO dan menyimpan claims ke context.
func Middleware(v *Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				httperr.Write(w, r, errs.New(errs.KindUnauthenticated, "missing_token", "missing bearer token"))
				return
			}
			claims, err := v.Verify(parts[1])
			if err != nil {
				httperr.Write(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

// RequireScope menolak request yang tidak memiliki scope tertentu.
func RequireScope(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := FromContext(r.Context())
			if !ok {
				httperr.Write(w, r, errs.New(errs.KindUnauthenticated, "missing_claims", "authentication required"))
				return
			}
			if !claims.HasScope(scope) {
				httperr.Write(w, r, errs.New(errs.KindForbidden, "insufficient_scope", "insufficient scope"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireScopeByMethod memakai read untuk GET/HEAD dan write untuk mutasi.
func RequireScopeByMethod(readScope, writeScope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := writeScope
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				scope = readScope
			}
			RequireScope(scope)(next).ServeHTTP(w, r)
		})
	}
}
