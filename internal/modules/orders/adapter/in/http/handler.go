package http

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/in/http/oapi"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/usecase"
	"github.com/mahendraizza/go-service-starter/internal/platform/auth"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
)

type Handler struct {
	svc *usecase.Service
}

func NewHandler(svc *usecase.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListOrders(ctx context.Context, req oapi.ListOrdersRequestObject) (oapi.ListOrdersResponseObject, error) {
	tenantID, err := tenantFromContext(ctx)
	if err != nil {
		return nil, err
	}
	var cursor *uuid.UUID
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		cursor, err = decodeCursor(*req.Params.Cursor)
		if err != nil {
			return nil, err
		}
	}
	limit := 20
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	orders, next, err := h.svc.List(ctx, tenantID, cursor, limit)
	if err != nil {
		return nil, err
	}
	items := make([]oapi.Order, 0, len(orders))
	for _, order := range orders {
		items = append(items, toOAPIOrder(order))
	}
	var nextCursor *string
	if next != nil {
		encoded := encodeCursor(*next)
		nextCursor = &encoded
	}
	return oapi.ListOrders200JSONResponse(oapi.OrderList{Items: items, NextCursor: nextCursor}), nil
}

func (h *Handler) CreateOrder(ctx context.Context, req oapi.CreateOrderRequestObject) (oapi.CreateOrderResponseObject, error) {
	tenantID, err := tenantFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errs.New(errs.KindMalformedInput, "missing_body", "request body is required")
	}
	order, err := h.svc.Create(ctx, tenantID, req.Body.Currency, toDomainLineItems(req.Body.LineItems))
	if err != nil {
		return nil, err
	}
	return oapi.CreateOrder201JSONResponse{
		Body: toOAPIOrder(order),
		Headers: oapi.CreateOrder201ResponseHeaders{
			ETag:     ptr(etag(order.Revision)),
			Location: ptr("/orders/" + order.ID.String()),
		},
	}, nil
}

func (h *Handler) GetOrder(ctx context.Context, req oapi.GetOrderRequestObject) (oapi.GetOrderResponseObject, error) {
	tenantID, err := tenantFromContext(ctx)
	if err != nil {
		return nil, err
	}
	order, err := h.svc.Get(ctx, tenantID, uuid.UUID(req.Id))
	if err != nil {
		return nil, err
	}
	return oapi.GetOrder200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.GetOrder200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) ReplaceLineItems(ctx context.Context, req oapi.ReplaceLineItemsRequestObject) (oapi.ReplaceLineItemsResponseObject, error) {
	tenantID, err := tenantFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errs.New(errs.KindMalformedInput, "missing_body", "request body is required")
	}
	revision, err := parseIfMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	order, err := h.svc.ReplaceLineItems(ctx, tenantID, uuid.UUID(req.Id), revision, toDomainLineItems(req.Body.LineItems))
	if err != nil {
		return nil, err
	}
	return oapi.ReplaceLineItems200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.ReplaceLineItems200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) PlaceOrder(ctx context.Context, req oapi.PlaceOrderRequestObject) (oapi.PlaceOrderResponseObject, error) {
	order, err := h.transition(ctx, req.Id, req.Params.IfMatch, usecase.ActionPlace)
	if err != nil {
		return nil, err
	}
	return oapi.PlaceOrder200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.PlaceOrder200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) PayOrder(ctx context.Context, req oapi.PayOrderRequestObject) (oapi.PayOrderResponseObject, error) {
	order, err := h.transition(ctx, req.Id, req.Params.IfMatch, usecase.ActionPay)
	if err != nil {
		return nil, err
	}
	return oapi.PayOrder200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.PayOrder200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) FulfillOrder(ctx context.Context, req oapi.FulfillOrderRequestObject) (oapi.FulfillOrderResponseObject, error) {
	order, err := h.transition(ctx, req.Id, req.Params.IfMatch, usecase.ActionFulfill)
	if err != nil {
		return nil, err
	}
	return oapi.FulfillOrder200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.FulfillOrder200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) CancelOrder(ctx context.Context, req oapi.CancelOrderRequestObject) (oapi.CancelOrderResponseObject, error) {
	order, err := h.transition(ctx, req.Id, req.Params.IfMatch, usecase.ActionCancel)
	if err != nil {
		return nil, err
	}
	return oapi.CancelOrder200JSONResponse{
		Body:    toOAPIOrder(order),
		Headers: oapi.CancelOrder200ResponseHeaders{ETag: ptr(etag(order.Revision))},
	}, nil
}

func (h *Handler) transition(ctx context.Context, id openapi_types.UUID, ifMatch string, action usecase.Action) (*domain.Order, error) {
	tenantID, err := tenantFromContext(ctx)
	if err != nil {
		return nil, err
	}
	revision, err := parseIfMatch(ifMatch)
	if err != nil {
		return nil, err
	}
	return h.svc.Transition(ctx, tenantID, uuid.UUID(id), revision, action)
}

func tenantFromContext(ctx context.Context) (uuid.UUID, error) {
	tenantID, ok := auth.TenantID(ctx)
	if !ok {
		return uuid.UUID{}, errs.New(errs.KindUnauthenticated, "missing_tenant", "authentication required")
	}
	return tenantID, nil
}

func toOAPIOrder(order *domain.Order) oapi.Order {
	items := make([]oapi.LineItem, 0, len(order.LineItems))
	for _, item := range order.LineItems {
		items = append(items, oapi.LineItem{
			ProductId:      openapi_types.UUID(item.ProductID),
			Quantity:       item.Quantity,
			UnitPriceMinor: item.UnitPriceMinor,
		})
	}
	return oapi.Order{
		CreatedAt:  order.CreatedAt,
		Currency:   order.Currency,
		Id:         openapi_types.UUID(order.ID),
		LineItems:  items,
		Revision:   order.Revision,
		Status:     oapi.OrderStatus(order.Status),
		TenantId:   openapi_types.UUID(order.TenantID),
		TotalMinor: order.TotalMinor,
		UpdatedAt:  order.UpdatedAt,
	}
}

func toDomainLineItems(items []oapi.LineItem) []domain.LineItem {
	out := make([]domain.LineItem, 0, len(items))
	for _, item := range items {
		out = append(out, domain.LineItem{
			ProductID:      uuid.UUID(item.ProductId),
			Quantity:       item.Quantity,
			UnitPriceMinor: item.UnitPriceMinor,
		})
	}
	return out
}

func parseIfMatch(header string) (int64, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0, errs.New(errs.KindPreconditionRequired, "missing_precondition", "If-Match header is required")
	}
	if header == "*" {
		return 0, errs.New(errs.KindMalformedInput, "invalid_if_match", "wildcard If-Match is not supported")
	}
	if len(header) < 3 || header[0] != '"' || header[len(header)-1] != '"' {
		return 0, errs.New(errs.KindMalformedInput, "invalid_if_match", "If-Match must be a single quoted strong ETag")
	}
	revision, err := strconv.ParseInt(header[1:len(header)-1], 10, 64)
	if err != nil || revision <= 0 {
		return 0, errs.New(errs.KindMalformedInput, "invalid_if_match", "If-Match must contain a positive revision")
	}
	return revision, nil
}

func etag(revision int64) string {
	return `"` + strconv.FormatInt(revision, 10) + `"`
}

func encodeCursor(id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id.String()))
}

func decodeCursor(cursor string) (*uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, errs.New(errs.KindMalformedInput, "invalid_cursor", "cursor is not valid base64")
	}
	id, err := uuid.Parse(string(raw))
	if err != nil {
		return nil, errs.New(errs.KindMalformedInput, "invalid_cursor", "cursor does not contain a UUID")
	}
	return &id, nil
}

func ptr[T any](v T) *T {
	return &v
}
