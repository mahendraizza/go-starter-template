package orders

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ordershttp "github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/in/http"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/in/http/oapi"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/out/postgres"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/usecase"
	"github.com/mahendraizza/go-service-starter/internal/platform/auth"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/httperr"
	"github.com/mahendraizza/go-service-starter/internal/platform/idempotency"
	"github.com/mahendraizza/go-service-starter/internal/platform/uow"
)

type Deps struct {
	Pool        *pgxpool.Pool
	Tx          uow.TxManager
	Auth        *auth.Verifier
	Idempotency *idempotency.Store
	Logger      *slog.Logger
}

type Module struct {
	strict      oapi.ServerInterface
	verifier    *auth.Verifier
	idempotency *idempotency.Store
	tx          uow.TxManager
}

func NewModule(deps Deps) (*Module, error) {
	if deps.Pool == nil {
		return nil, fmt.Errorf("orders module: pool is required")
	}
	if deps.Tx == nil {
		return nil, fmt.Errorf("orders module: tx manager is required")
	}
	if deps.Auth == nil {
		return nil, fmt.Errorf("orders module: auth verifier is required")
	}
	if deps.Idempotency == nil {
		return nil, fmt.Errorf("orders module: idempotency store is required")
	}

	repo := postgres.NewRepository(deps.Pool)
	svc := usecase.NewService(repo, deps.Tx)
	handler := ordershttp.NewHandler(svc)
	strict := oapi.NewStrictHandlerWithOptions(handler, nil, oapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			httperr.Write(w, r, errs.Wrap(err, errs.KindMalformedInput, "invalid_request", "malformed request"))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			httperr.Write(w, r, err)
		},
	})
	return &Module{
		strict:      strict,
		verifier:    deps.Auth,
		idempotency: deps.Idempotency,
		tx:          deps.Tx,
	}, nil
}

func (m *Module) RegisterHTTP(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.Middleware(m.verifier))
		r.Use(auth.RequireScopeByMethod("orders:read", "orders:write"))
		r.Use(idempotency.Middleware(m.idempotency, m.tx))
		r.Use(ordershttp.StrictBodyValidation)
		oapi.HandlerWithOptions(m.strict, oapi.ChiServerOptions{
			BaseRouter: r,
			ErrorHandlerFunc: func(w http.ResponseWriter, req *http.Request, err error) {
				var required *oapi.RequiredHeaderError
				if errors.As(err, &required) && required.ParamName == "If-Match" {
					httperr.Write(w, req, errs.New(errs.KindPreconditionRequired, "missing_precondition", "If-Match header is required"))
					return
				}
				httperr.Write(w, req, errs.Wrap(err, errs.KindMalformedInput, "invalid_request", "malformed request"))
			},
		})
	})
}
