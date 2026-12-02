package app

import (
	"github.com/go-chi/chi/v5"

	"github.com/mahendraizza/go-service-starter/internal/config"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders"
	"github.com/mahendraizza/go-service-starter/internal/platform/httpserver/middleware"
	"github.com/mahendraizza/go-service-starter/internal/platform/requestid"
)

// NewRouter merakit rantai middleware global dan seluruh Module. Dipakai oleh
// composition root dan integration test agar wiring produksi tidak terduplikasi.
func NewRouter(cfg config.Config, deps orders.Deps) (*chi.Mux, error) {
	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	router.Use(middleware.MaxBytes(cfg.HTTP.MaxBodyBytes))
	router.Use(middleware.SecurityHeaders)

	if err := registerModules(router, deps); err != nil {
		return nil, err
	}
	return router, nil
}
