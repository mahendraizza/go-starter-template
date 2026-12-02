package httperr

import (
	jsonv2 "encoding/json/v2"
	"net/http"

	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/requestid"
)

// Problem adalah representasi RFC 9457 yang dipakai seluruh inbound adapter.
type Problem struct {
	Type          string            `json:"type"`
	Title         string            `json:"title"`
	Status        int               `json:"status"`
	Detail        string            `json:"detail,omitempty"`
	Instance      string            `json:"instance,omitempty"`
	Code          string            `json:"code,omitempty"`
	TraceID       string            `json:"trace_id,omitempty"`
	InvalidParams []errs.FieldError `json:"invalid_params,omitempty"`
}

// Status memetakan Kind ke kode HTTP.
func Status(kind errs.Kind) int {
	switch kind {
	case errs.KindMalformedInput:
		return http.StatusBadRequest
	case errs.KindValidation:
		return http.StatusUnprocessableEntity
	case errs.KindUnauthenticated:
		return http.StatusUnauthorized
	case errs.KindForbidden:
		return http.StatusForbidden
	case errs.KindNotFound:
		return http.StatusNotFound
	case errs.KindConflict:
		return http.StatusConflict
	case errs.KindRateLimited:
		return http.StatusTooManyRequests
	case errs.KindPreconditionRequired:
		return http.StatusPreconditionRequired
	case errs.KindPreconditionFailed:
		return http.StatusPreconditionFailed
	default:
		return http.StatusInternalServerError
	}
}

// TypeURI menghasilkan URI type stabil untuk klien mesin.
func TypeURI(kind errs.Kind) string {
	switch kind {
	case errs.KindMalformedInput:
		return "/problems/malformed-request"
	case errs.KindValidation:
		return "/problems/validation-failed"
	case errs.KindUnauthenticated:
		return "/problems/unauthenticated"
	case errs.KindForbidden:
		return "/problems/forbidden"
	case errs.KindNotFound:
		return "/problems/not-found"
	case errs.KindConflict:
		return "/problems/conflict"
	case errs.KindRateLimited:
		return "/problems/rate-limited"
	case errs.KindPreconditionRequired:
		return "/problems/precondition-required"
	case errs.KindPreconditionFailed:
		return "/problems/precondition-failed"
	default:
		return "/problems/internal-error"
	}
}

// ToProblem mengubah error apa pun menjadi Problem yang aman.
func ToProblem(r *http.Request, err error) Problem {
	de, ok := errs.From(err)
	if !ok {
		de = errs.New(errs.KindInternal, "internal_error", "internal server error")
	}
	status := Status(de.Kind())
	detail := de.Message()
	if de.Kind() == errs.KindInternal {
		detail = "internal server error"
	}
	return Problem{
		Type:          TypeURI(de.Kind()),
		Title:         http.StatusText(status),
		Status:        status,
		Detail:        detail,
		Instance:      r.URL.Path,
		Code:          de.Code(),
		TraceID:       requestid.FromContext(r.Context()),
		InvalidParams: de.Fields(),
	}
}

// Write menulis Problem sebagai application/problem+json.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	p := ToProblem(r, err)
	body, marshalErr := jsonv2.Marshal(p)
	if marshalErr != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
}
