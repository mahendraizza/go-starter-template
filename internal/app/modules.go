package app

import (
	"github.com/go-chi/chi/v5"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders"
)

// registerModules merakit modul secara eksplisit tanpa init() atau God Struct.
func registerModules(r chi.Router, deps orders.Deps) error {
	mod, err := orders.NewModule(deps)
	if err != nil {
		return err
	}
	mod.RegisterHTTP(r)
	return nil
}
