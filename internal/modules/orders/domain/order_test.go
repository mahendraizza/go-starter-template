package domain

import (
	"errors"
	"testing"

	"uuid"
)

func item(quantity, price int64) LineItem {
	return LineItem{ProductID: uuid.NewV7(), Quantity: quantity, UnitPriceMinor: price}
}

func TestNewDraftComputesTotal(t *testing.T) {
	tenant := uuid.NewV7()
	a := item(2, 1500)
	b := item(3, 2000)
	order, err := NewDraft(tenant, "IDR", []LineItem{a, b})
	if err != nil {
		t.Fatalf("NewDraft: %v", err)
	}
	if order.TotalMinor != 2*1500+3*2000 {
		t.Fatalf("total = %d, want %d", order.TotalMinor, 2*1500+3*2000)
	}
	if order.Status != StatusDraft || order.Revision != 1 {
		t.Fatalf("unexpected order: %+v", order)
	}
	if order.ID == uuid.Nil() || order.TenantID != tenant {
		t.Fatalf("unexpected ids: %+v", order)
	}
}

func TestNewDraftValidates(t *testing.T) {
	tenant := uuid.NewV7()
	cases := []struct {
		name     string
		currency string
		items    []LineItem
		want     error
	}{
		{"invalid currency", "idr", []LineItem{item(1, 1)}, ErrInvalidCurrency},
		{"short currency", "ID", []LineItem{item(1, 1)}, ErrInvalidCurrency},
		{"zero quantity", "IDR", []LineItem{item(0, 1)}, ErrInvalidQuantity},
		{"too large quantity", "IDR", []LineItem{item(MaxQuantity+1, 1)}, ErrInvalidQuantity},
		{"negative price", "IDR", []LineItem{item(1, -1)}, ErrInvalidPrice},
		{"too large price", "IDR", []LineItem{item(1, MaxUnitPriceMinor+1)}, ErrInvalidPrice},
		{"duplicate product", "IDR", []LineItem{{ProductID: uuid.NewV7(), Quantity: 1, UnitPriceMinor: 1}, {ProductID: uuid.NewV7(), Quantity: 1, UnitPriceMinor: 1}}, nil},
	}
	// make the duplicate case actually duplicate
	cases[6].items[1].ProductID = cases[6].items[0].ProductID
	cases[6].want = ErrDuplicateProduct

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewDraft(tenant, tc.currency, tc.items)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestTooManyItems(t *testing.T) {
	items := make([]LineItem, MaxLineItems+1)
	for i := range items {
		items[i] = item(1, 1)
	}
	if _, err := NewDraft(uuid.NewV7(), "IDR", items); !errors.Is(err, ErrTooManyItems) {
		t.Fatalf("err = %v, want %v", err, ErrTooManyItems)
	}
}

func TestStateMachine(t *testing.T) {
	order, err := NewDraft(uuid.NewV7(), "IDR", []LineItem{item(1, 100)})
	if err != nil {
		t.Fatal(err)
	}

	if err := order.Pay(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("pay draft: %v", err)
	}
	if err := order.Place(); err != nil {
		t.Fatalf("place: %v", err)
	}
	if err := order.Place(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("place twice: %v", err)
	}
	if err := order.ReplaceLineItems([]LineItem{item(1, 1)}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("replace on placed: %v", err)
	}
	if err := order.Pay(); err != nil {
		t.Fatalf("pay: %v", err)
	}
	if err := order.Fulfill(); err != nil {
		t.Fatalf("fulfill: %v", err)
	}
	if err := order.Cancel(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("cancel fulfilled: %v", err)
	}
}

func TestPlaceRequiresLineItem(t *testing.T) {
	order, err := NewDraft(uuid.NewV7(), "IDR", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.Place(); !errors.Is(err, ErrEmptyOrder) {
		t.Fatalf("place empty: %v", err)
	}
}

func TestCancelFromDraftAndPlaced(t *testing.T) {
	draft, _ := NewDraft(uuid.NewV7(), "IDR", nil)
	if err := draft.Cancel(); err != nil {
		t.Fatalf("cancel draft: %v", err)
	}

	placed, _ := NewDraft(uuid.NewV7(), "IDR", []LineItem{item(1, 1)})
	if err := placed.Place(); err != nil {
		t.Fatal(err)
	}
	if err := placed.Cancel(); err != nil {
		t.Fatalf("cancel placed: %v", err)
	}
}
