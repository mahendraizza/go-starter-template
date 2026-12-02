package domain

import (
	"math"
	"time"

	"uuid"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPlaced    Status = "placed"
	StatusPaid      Status = "paid"
	StatusFulfilled Status = "fulfilled"
	StatusCancelled Status = "cancelled"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusPlaced, StatusPaid, StatusFulfilled, StatusCancelled:
		return true
	default:
		return false
	}
}

func (s Status) Terminal() bool {
	return s == StatusFulfilled || s == StatusCancelled
}

const (
	MaxLineItems      = 100
	MaxQuantity       = 1_000_000
	MaxUnitPriceMinor = 1_000_000_000
)

type LineItem struct {
	ProductID      uuid.UUID
	Quantity       int64
	UnitPriceMinor int64
}

type Order struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Status     Status
	Currency   string
	LineItems  []LineItem
	TotalMinor int64
	Revision   int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func NewLineItem(productID uuid.UUID, quantity, unitPriceMinor int64) (LineItem, error) {
	if productID == uuid.Nil() {
		return LineItem{}, ErrInvalidProduct
	}
	if quantity < 1 || quantity > MaxQuantity {
		return LineItem{}, ErrInvalidQuantity
	}
	if unitPriceMinor < 0 || unitPriceMinor > MaxUnitPriceMinor {
		return LineItem{}, ErrInvalidPrice
	}
	return LineItem{ProductID: productID, Quantity: quantity, UnitPriceMinor: unitPriceMinor}, nil
}

func NewDraft(tenantID uuid.UUID, currency string, items []LineItem) (*Order, error) {
	if tenantID == uuid.Nil() {
		return nil, ErrTenantRequired
	}
	if !validCurrency(currency) {
		return nil, ErrInvalidCurrency
	}
	total, err := validateItems(items)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return &Order{
		ID:         uuid.NewV7(),
		TenantID:   tenantID,
		Status:     StatusDraft,
		Currency:   currency,
		LineItems:  cloneItems(items),
		TotalMinor: total,
		Revision:   1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

func (o *Order) ReplaceLineItems(items []LineItem) error {
	if o.Status != StatusDraft {
		return ErrInvalidTransition
	}
	total, err := validateItems(items)
	if err != nil {
		return err
	}
	o.LineItems = cloneItems(items)
	o.TotalMinor = total
	o.UpdatedAt = time.Now().UTC()
	return nil
}

func (o *Order) Place() error {
	if o.Status != StatusDraft {
		return ErrInvalidTransition
	}
	if len(o.LineItems) == 0 {
		return ErrEmptyOrder
	}
	o.Status = StatusPlaced
	o.UpdatedAt = time.Now().UTC()
	return nil
}

func (o *Order) Pay() error {
	if o.Status != StatusPlaced {
		return ErrInvalidTransition
	}
	o.Status = StatusPaid
	o.UpdatedAt = time.Now().UTC()
	return nil
}

func (o *Order) Fulfill() error {
	if o.Status != StatusPaid {
		return ErrInvalidTransition
	}
	o.Status = StatusFulfilled
	o.UpdatedAt = time.Now().UTC()
	return nil
}

func (o *Order) Cancel() error {
	if o.Status != StatusDraft && o.Status != StatusPlaced {
		return ErrInvalidTransition
	}
	o.Status = StatusCancelled
	o.UpdatedAt = time.Now().UTC()
	return nil
}

func validateItems(items []LineItem) (int64, error) {
	if len(items) > MaxLineItems {
		return 0, ErrTooManyItems
	}
	seen := make(map[uuid.UUID]struct{}, len(items))
	var total int64
	for _, item := range items {
		if item.ProductID == uuid.Nil() {
			return 0, ErrInvalidProduct
		}
		if _, exists := seen[item.ProductID]; exists {
			return 0, ErrDuplicateProduct
		}
		seen[item.ProductID] = struct{}{}
		if item.Quantity < 1 || item.Quantity > MaxQuantity {
			return 0, ErrInvalidQuantity
		}
		if item.UnitPriceMinor < 0 || item.UnitPriceMinor > MaxUnitPriceMinor {
			return 0, ErrInvalidPrice
		}
		if item.UnitPriceMinor > 0 && item.Quantity > math.MaxInt64/item.UnitPriceMinor {
			return 0, ErrOverflow
		}
		line := item.Quantity * item.UnitPriceMinor
		if total > math.MaxInt64-line {
			return 0, ErrOverflow
		}
		total += line
	}
	return total, nil
}

func validCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func cloneItems(items []LineItem) []LineItem {
	if len(items) == 0 {
		return []LineItem{}
	}
	return append([]LineItem(nil), items...)
}
