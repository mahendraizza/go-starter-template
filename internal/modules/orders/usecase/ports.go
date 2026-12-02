package usecase

import (
	"context"

	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
)

// Repository adalah Outbound Port untuk persistensi Order.
type Repository interface {
	Create(ctx context.Context, order *domain.Order) error
	Get(ctx context.Context, tenantID, orderID uuid.UUID) (*domain.Order, error)
	List(ctx context.Context, tenantID uuid.UUID, cursor *uuid.UUID, limit int) ([]*domain.Order, *uuid.UUID, error)
	ReplaceLineItems(ctx context.Context, order *domain.Order, expectedRevision int64) error
	UpdateState(ctx context.Context, order *domain.Order, expectedRevision int64) error
}

type Action string

const (
	ActionPlace   Action = "place"
	ActionPay     Action = "pay"
	ActionFulfill Action = "fulfill"
	ActionCancel  Action = "cancel"
)

func (a Action) Valid() bool {
	switch a {
	case ActionPlace, ActionPay, ActionFulfill, ActionCancel:
		return true
	default:
		return false
	}
}
