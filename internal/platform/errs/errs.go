package errs

import (
	"errors"
	"fmt"
)

// Kind adalah kategori error domain yang stabil untuk pemetaan protokol.
type Kind string

const (
	KindMalformedInput       Kind = "malformed_input"
	KindValidation           Kind = "validation"
	KindUnauthenticated      Kind = "unauthenticated"
	KindForbidden            Kind = "forbidden"
	KindNotFound             Kind = "not_found"
	KindConflict             Kind = "conflict"
	KindRateLimited          Kind = "rate_limited"
	KindInternal             Kind = "internal"
	KindPreconditionRequired Kind = "precondition_required"
	KindPreconditionFailed   Kind = "precondition_failed"
)

// FieldError menjelaskan satu pelanggaran validasi.
type FieldError struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Code   string `json:"code,omitempty"`
}

// DomainError adalah error lintas lapisan yang aman dipetakan ke protokol.
type DomainError struct {
	kind    Kind
	code    string
	message string
	fields  []FieldError
	cause   error
}

// New membuat DomainError baru.
func New(kind Kind, code, message string) *DomainError {
	return &DomainError{kind: kind, code: code, message: message}
}

// Wrap membungkus error lain tanpa mengekspos detail internal ke klien.
func Wrap(err error, kind Kind, code, message string) *DomainError {
	return &DomainError{kind: kind, code: code, message: message, cause: err}
}

// WithFields mengembalikan salinan dengan field error tambahan.
func (e *DomainError) WithFields(fields ...FieldError) *DomainError {
	if e == nil {
		return nil
	}
	out := *e
	out.fields = append(append([]FieldError(nil), e.fields...), fields...)
	return &out
}

func (e *DomainError) Kind() Kind {
	if e == nil {
		return KindInternal
	}
	return e.kind
}

func (e *DomainError) Code() string {
	if e == nil {
		return "internal_error"
	}
	return e.code
}

func (e *DomainError) Message() string {
	if e == nil {
		return "internal server error"
	}
	return e.message
}

func (e *DomainError) Fields() []FieldError {
	if e == nil {
		return nil
	}
	return append([]FieldError(nil), e.fields...)
}

func (e *DomainError) Error() string {
	if e == nil {
		return "domain error"
	}
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.kind, e.message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.kind, e.message)
}

func (e *DomainError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// From mengekstrak DomainError dari rantai error.
func From(err error) (*DomainError, bool) {
	var de *DomainError
	if errors.As(err, &de) {
		return de, true
	}
	return nil, false
}
