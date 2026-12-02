package http

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"io"
	"net/http"
	"strings"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/in/http/oapi"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/httperr"
)

// StrictBodyValidation menolak member tak dikenal pada body mutasi orders.
// Pendekatan penanda pada r.Body tidak dipakai karena runtime
// JSONUnmarshalRead membungkus reader dan menghilangkan penanda tersebut.
func StrictBodyValidation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/orders":
			validateBody[oapi.CreateOrderRequest](w, r, next)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/orders/") && strings.HasSuffix(r.URL.Path, "/line-items"):
			validateBody[oapi.ReplaceLineItemsRequest](w, r, next)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func validateBody[T any](w http.ResponseWriter, r *http.Request, next http.Handler) {
	if r.Body == nil {
		next.ServeHTTP(w, r)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httperr.Write(w, r, errs.New(errs.KindMalformedInput, "read_body_failed", "cannot read request body"))
		return
	}
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(body))

	var decoded T
	if err := jsonv2.Unmarshal(body, &decoded, jsonv2.RejectUnknownMembers(true)); err != nil {
		httperr.Write(w, r, errs.Wrap(err, errs.KindMalformedInput, "invalid_body", "request body contains an unknown or invalid field"))
		return
	}
	next.ServeHTTP(w, r)
}
