package app

import "github.com/go-chi/chi/v5"

// Module adalah kontrak registrasi modul di composition root.
type Module interface {
	RegisterHTTP(r chi.Router)
}
