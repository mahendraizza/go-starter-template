package idempotency

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/mahendraizza/go-service-starter/internal/platform/auth"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/httperr"
	"github.com/mahendraizza/go-service-starter/internal/platform/uow"
)

var errRollback = errors.New("idempotency rollback")

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newRecorder() *recorder {
	return &recorder{header: make(http.Header)}
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(b)
}

// Middleware menerapkan Idempotency-Key pada seluruh POST. Claim dan respons
// disimpan dalam transaksi yang sama dengan mutasi bisnis.
func Middleware(store *Store, tx uow.TxManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}

			claims, ok := auth.FromContext(r.Context())
			if !ok {
				httperr.Write(w, r, errs.New(errs.KindUnauthenticated, "missing_claims", "authentication required"))
				return
			}
			tenantID, err := claims.TenantUUID()
			if err != nil {
				httperr.Write(w, r, errs.New(errs.KindUnauthenticated, "invalid_tenant", "token tenant is invalid"))
				return
			}

			key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			if key == "" {
				httperr.Write(w, r, errs.New(errs.KindMalformedInput, "missing_idempotency_key", "Idempotency-Key header is required"))
				return
			}

			body, err := io.ReadAll(r.Body)
			if err != nil {
				httperr.Write(w, r, errs.New(errs.KindMalformedInput, "read_body_failed", "cannot read request body"))
				return
			}
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))

			fingerprint := Fingerprint(r.Method, r.URL.Path, body)
			rec := newRecorder()

			err = tx.WithinTx(r.Context(), func(ctx context.Context) error {
				claimed, existing, err := store.Claim(ctx, tenantID, key, fingerprint)
				if err != nil {
					return err
				}
				if !claimed {
					if existing.Fingerprint != fingerprint {
						return errs.New(errs.KindValidation, "idempotency_key_reuse", "Idempotency-Key was reused with a different request")
					}
					if existing.State == "in_flight" {
						return errs.New(errs.KindConflict, "idempotency_in_flight", "a request with this Idempotency-Key is still in flight")
					}
					for k, v := range existing.Headers {
						rec.Header().Set(k, v)
					}
					rec.status = existing.Status
					_, _ = rec.Write(existing.Body)
					return nil
				}

				next.ServeHTTP(rec, r.WithContext(ctx))
				if rec.status >= 200 && rec.status < 300 {
					return store.Complete(ctx, tenantID, key, rec.status, headersToMap(rec.Header()), rec.body.Bytes())
				}
				return errRollback
			})

			if err != nil {
				if errors.Is(err, errRollback) {
					writeRecorder(w, rec)
					return
				}
				httperr.Write(w, r, err)
				return
			}
			writeRecorder(w, rec)
		})
	}
}

func headersToMap(h http.Header) map[string]string {
	out := make(map[string]string, 3)
	for _, k := range []string{"Content-Type", "ETag", "Location"} {
		if v := h.Get(k); v != "" {
			out[k] = v
		}
	}
	return out
}

func writeRecorder(w http.ResponseWriter, rec *recorder) {
	for k, v := range rec.header {
		if len(v) > 0 {
			w.Header().Set(k, v[0])
		}
	}
	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(rec.body.Bytes())
}
