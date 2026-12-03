package usecase_test

import (
	"context"
	"fmt"
	"testing"

	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/usecase"
)

// benchRepository adalah fake tanpa I/O agar hasil benchmark hanya
// mencerminkan biaya jalur panas usecase, bukan database.
type benchRepository struct {
	order    *domain.Order
	listPage []*domain.Order
}

func (r *benchRepository) Create(context.Context, *domain.Order) error { return nil }

func (r *benchRepository) Get(_ context.Context, _, _ uuid.UUID) (*domain.Order, error) {
	order := *r.order
	order.LineItems = append([]domain.LineItem(nil), r.order.LineItems...)
	return &order, nil
}

func (r *benchRepository) List(context.Context, uuid.UUID, *uuid.UUID, int) ([]*domain.Order, *uuid.UUID, error) {
	return r.listPage, nil, nil
}

func (r *benchRepository) ReplaceLineItems(context.Context, *domain.Order, int64) error { return nil }

func (r *benchRepository) UpdateState(context.Context, *domain.Order, int64) error { return nil }

type benchTxManager struct{}

func (benchTxManager) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

var benchSink any

func newBenchFixture(tb testing.TB) (*usecase.Service, uuid.UUID, *domain.Order, []domain.LineItem) {
	tb.Helper()

	tenant := uuid.MustParse("01900000-0000-7000-8000-0000000000aa")
	items := make([]domain.LineItem, 0, 4)
	for i := range 4 {
		product := uuid.MustParse(fmt.Sprintf("01900010-0000-7000-8000-%012d", i+1))
		item, err := domain.NewLineItem(product, 2, 15_000)
		if err != nil {
			tb.Fatalf("new line item: %v", err)
		}
		items = append(items, item)
	}

	order, err := domain.NewDraft(tenant, "IDR", items)
	if err != nil {
		tb.Fatalf("new draft: %v", err)
	}
	listPage := make([]*domain.Order, 20)
	for i := range listPage {
		listPage[i] = order
	}

	repo := &benchRepository{order: order, listPage: listPage}
	return usecase.NewService(repo, benchTxManager{}), tenant, order, items
}

func BenchmarkOrders(b *testing.B) {
	b.Run("Create", func(b *testing.B) {
		svc, tenant, _, items := newBenchFixture(b)
		ctx := context.Background()
		b.ReportAllocs()
		for b.Loop() {
			order, err := svc.Create(ctx, tenant, "IDR", items)
			if err != nil {
				b.Fatalf("Create: %v", err)
			}
			benchSink = order
		}
	})

	b.Run("Get", func(b *testing.B) {
		svc, tenant, order, _ := newBenchFixture(b)
		ctx := context.Background()
		b.ReportAllocs()
		for b.Loop() {
			got, err := svc.Get(ctx, tenant, order.ID)
			if err != nil {
				b.Fatalf("Get: %v", err)
			}
			benchSink = got
		}
	})

	b.Run("List", func(b *testing.B) {
		svc, tenant, _, _ := newBenchFixture(b)
		ctx := context.Background()
		b.ReportAllocs()
		for b.Loop() {
			page, next, err := svc.List(ctx, tenant, nil, 20)
			if err != nil {
				b.Fatalf("List: %v", err)
			}
			benchSink = page
			_ = next
		}
	})
}
