package usecase

import (
	"context"
	"errors"

	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
	"github.com/mahendraizza/go-service-starter/internal/platform/uow"
)

type Service struct {
	repo Repository
	tx   uow.TxManager
}

func NewService(repo Repository, tx uow.TxManager) *Service {
	return &Service{repo: repo, tx: tx}
}

func (s *Service) Create(ctx context.Context, tenantID uuid.UUID, currency string, items []domain.LineItem) (*domain.Order, error) {
	order, err := domain.NewDraft(tenantID, currency, items)
	if err != nil {
		return nil, mapDomainError(err)
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		return s.repo.Create(ctx, order)
	}); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *Service) Get(ctx context.Context, tenantID, orderID uuid.UUID) (*domain.Order, error) {
	return s.repo.Get(ctx, tenantID, orderID)
}

func (s *Service) List(ctx context.Context, tenantID uuid.UUID, cursor *uuid.UUID, limit int) ([]*domain.Order, *uuid.UUID, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.List(ctx, tenantID, cursor, limit)
}

func (s *Service) ReplaceLineItems(ctx context.Context, tenantID, orderID uuid.UUID, expectedRevision int64, items []domain.LineItem) (*domain.Order, error) {
	if expectedRevision <= 0 {
		return nil, errs.New(errs.KindPreconditionRequired, "missing_precondition", "If-Match is required")
	}
	var updated *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		order, err := s.repo.Get(ctx, tenantID, orderID)
		if err != nil {
			return err
		}
		if err := order.ReplaceLineItems(items); err != nil {
			return mapDomainError(err)
		}
		if err := s.repo.ReplaceLineItems(ctx, order, expectedRevision); err != nil {
			return err
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Transition(ctx context.Context, tenantID, orderID uuid.UUID, expectedRevision int64, action Action) (*domain.Order, error) {
	if expectedRevision <= 0 {
		return nil, errs.New(errs.KindPreconditionRequired, "missing_precondition", "If-Match is required")
	}
	if !action.Valid() {
		return nil, errs.New(errs.KindValidation, "invalid_action", "unsupported order action")
	}
	var updated *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		order, err := s.repo.Get(ctx, tenantID, orderID)
		if err != nil {
			return err
		}
		switch action {
		case ActionPlace:
			err = order.Place()
		case ActionPay:
			err = order.Pay()
		case ActionFulfill:
			err = order.Fulfill()
		case ActionCancel:
			err = order.Cancel()
		}
		if err != nil {
			return mapDomainError(err)
		}
		if err := s.repo.UpdateState(ctx, order, expectedRevision); err != nil {
			return err
		}
		updated = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidTransition):
		return errs.Wrap(err, errs.KindConflict, "invalid_transition", "invalid order status transition")
	case errors.Is(err, domain.ErrEmptyOrder):
		return errs.Wrap(err, errs.KindValidation, "empty_order", "an order must contain at least one line item")
	case errors.Is(err, domain.ErrInvalidCurrency):
		return errs.Wrap(err, errs.KindValidation, "invalid_currency", "currency must be a three-letter uppercase ISO 4217 code")
	case errors.Is(err, domain.ErrInvalidProduct):
		return errs.Wrap(err, errs.KindValidation, "invalid_product", "product id is required")
	case errors.Is(err, domain.ErrInvalidQuantity):
		return errs.Wrap(err, errs.KindValidation, "invalid_quantity", "quantity must be between 1 and 1000000")
	case errors.Is(err, domain.ErrInvalidPrice):
		return errs.Wrap(err, errs.KindValidation, "invalid_price", "unit price is out of range")
	case errors.Is(err, domain.ErrTooManyItems):
		return errs.Wrap(err, errs.KindValidation, "too_many_items", "an order can contain at most 100 line items")
	case errors.Is(err, domain.ErrDuplicateProduct):
		return errs.Wrap(err, errs.KindValidation, "duplicate_product", "a product can appear only once per order")
	case errors.Is(err, domain.ErrOverflow):
		return errs.Wrap(err, errs.KindValidation, "amount_overflow", "order total is too large")
	default:
		return err
	}
}
