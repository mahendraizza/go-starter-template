package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestStrictBodyValidationRejectsUnknownField(t *testing.T) {
	router := chi.NewRouter()
	router.Use(StrictBodyValidation)
	router.Post("/orders", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"currency":"IDR","line_items":[],"unknown":true}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestStrictBodyValidationAcceptsKnownFields(t *testing.T) {
	router := chi.NewRouter()
	router.Use(StrictBodyValidation)
	router.Post("/orders", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "line_items") {
			t.Fatalf("body was not restored: %q", string(body))
		}
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"currency":"IDR","line_items":[]}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestStrictBodyValidationRejectsUnknownLineItemField(t *testing.T) {
	router := chi.NewRouter()
	router.Use(StrictBodyValidation)
	router.Put("/orders/{id}/line-items", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	body := `{"line_items":[{"product_id":"22222222-2222-7222-8222-222222222222","quantity":1,"unit_price_minor":100,"typo":true}]}`
	req := httptest.NewRequest(http.MethodPut, "/orders/11111111-1111-7111-8111-111111111111/line-items", strings.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}
