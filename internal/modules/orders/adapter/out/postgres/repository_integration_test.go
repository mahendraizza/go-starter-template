//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/out/postgres"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
	"github.com/mahendraizza/go-service-starter/internal/platform/db"
	"github.com/mahendraizza/go-service-starter/internal/platform/db/dbtest"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
)

var testDB *dbtest.Harness

func TestMain(m *testing.M) {
	os.Exit(dbtest.RunMain(m, &testDB))
}

func TestRepositoryCreateGetAndTenantIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	pool := testDB.NewPool(t)
	repo := postgres.NewRepository(pool)
	txMgr := db.NewTxManager(pool)

	tenantA := uuid.NewV7()
	tenantB := uuid.NewV7()
	prod1 := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	prod2 := uuid.MustParse("01900000-0000-7000-8000-000000000002")

	item1, err := domain.NewLineItem(prod2, 3, 15_000)
	if err != nil {
		t.Fatalf("new line item 1: %v", err)
	}
	item2, err := domain.NewLineItem(prod1, 2, 10_000)
	if err != nil {
		t.Fatalf("new line item 2: %v", err)
	}
	order, err := domain.NewDraft(tenantA, "IDR", []domain.LineItem{item1, item2})
	if err != nil {
		t.Fatalf("new draft: %v", err)
	}

	if err := repo.Create(t.Context(), order); err != nil {
		t.Fatalf("create order: %v", err)
	}

	got, err := repo.Get(t.Context(), tenantA, order.ID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if got.ID != order.ID || got.TenantID != tenantA {
		t.Fatalf("identity mismatch: got (%s, %s), want (%s, %s)", got.ID, got.TenantID, order.ID, tenantA)
	}
	if got.Status != domain.StatusDraft || got.Currency != "IDR" || got.TotalMinor != 65_000 || got.Revision != 1 {
		t.Fatalf("unexpected order state: %+v", got)
	}
	if len(got.LineItems) != 2 || got.LineItems[0].ProductID != prod1 || got.LineItems[1].ProductID != prod2 {
		t.Fatalf("unexpected line items: %+v", got.LineItems)
	}

	// Isolasi lintas Tenant pada level SQL harus menghasilkan NotFound.
	if _, err := repo.Get(t.Context(), tenantB, order.ID); !hasErrKind(err, errs.KindNotFound) {
		t.Fatalf("cross-tenant Get err = %v, want KindNotFound", err)
	}
	if _, err := repo.Get(t.Context(), tenantA, uuid.NewV7()); !hasErrKind(err, errs.KindNotFound) {
		t.Fatalf("missing Get err = %v, want KindNotFound", err)
	}

	// Rollback uow membatalkan penyimpanan order dan line_items.
	rolledBack, err := domain.NewDraft(tenantA, "IDR", []domain.LineItem{item1})
	if err != nil {
		t.Fatalf("new draft for rollback: %v", err)
	}
	sentinel := errors.New("abort transaction")
	err = txMgr.WithinTx(t.Context(), func(ctx context.Context) error {
		if err := repo.Create(ctx, rolledBack); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithinTx err = %v, want sentinel", err)
	}
	if _, err := repo.Get(t.Context(), tenantA, rolledBack.ID); !hasErrKind(err, errs.KindNotFound) {
		t.Fatalf("rolled back order persisted: err = %v", err)
	}
}

func TestRepositoryOptimisticUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	pool := testDB.NewPool(t)
	repo := postgres.NewRepository(pool)
	txMgr := db.NewTxManager(pool)

	tenantA := uuid.NewV7()
	tenantB := uuid.NewV7()
	prod1 := uuid.NewV7()
	prod2 := uuid.NewV7()

	initialItem, _ := domain.NewLineItem(prod1, 1, 25_000)
	order, err := domain.NewDraft(tenantA, "IDR", []domain.LineItem{initialItem})
	if err != nil {
		t.Fatalf("new draft: %v", err)
	}
	if err := txMgr.WithinTx(t.Context(), func(ctx context.Context) error {
		return repo.Create(ctx, order)
	}); err != nil {
		t.Fatalf("create: %v", err)
	}

	// ReplaceLineItems dengan revision cocok menaikkan revision ke 2.
	newItem, _ := domain.NewLineItem(prod2, 4, 12_500)
	if err := order.ReplaceLineItems([]domain.LineItem{newItem}); err != nil {
		t.Fatalf("domain replace: %v", err)
	}
	if err := txMgr.WithinTx(t.Context(), func(ctx context.Context) error {
		return repo.ReplaceLineItems(ctx, order, 1)
	}); err != nil {
		t.Fatalf("repo replace rev 1: %v", err)
	}
	if order.Revision != 2 || order.TotalMinor != 50_000 {
		t.Fatalf("after replace: revision=%d total=%d", order.Revision, order.TotalMinor)
	}

	// ReplaceLineItems dengan revision basi harus gagal KindPreconditionFailed tanpa merusak line_items.
	staleAttempt := *order
	otherItem, _ := domain.NewLineItem(prod1, 9, 1_000)
	if err := staleAttempt.ReplaceLineItems([]domain.LineItem{otherItem}); err != nil {
		t.Fatalf("domain replace stale: %v", err)
	}
	err = txMgr.WithinTx(t.Context(), func(ctx context.Context) error {
		return repo.ReplaceLineItems(ctx, &staleAttempt, 1)
	})
	if !hasErrKind(err, errs.KindPreconditionFailed) {
		t.Fatalf("stale replace err = %v, want KindPreconditionFailed", err)
	}

	// Upaya lintas Tenant tidak boleh menghapus line_items milik tenantA.
	crossTenantAttempt := *order
	crossTenantAttempt.TenantID = tenantB
	err = txMgr.WithinTx(t.Context(), func(ctx context.Context) error {
		return repo.ReplaceLineItems(ctx, &crossTenantAttempt, 2)
	})
	if !hasErrKind(err, errs.KindNotFound) {
		t.Fatalf("cross-tenant replace err = %v, want KindNotFound", err)
	}

	persisted, err := repo.Get(t.Context(), tenantA, order.ID)
	if err != nil {
		t.Fatalf("get after failed replaces: %v", err)
	}
	if persisted.Revision != 2 || len(persisted.LineItems) != 1 || persisted.LineItems[0].ProductID != prod2 || persisted.TotalMinor != 50_000 {
		t.Fatalf("line items corrupted after failed replace: %+v", persisted)
	}

	// UpdateState optimistik: menang pada revision 2, ditolak pada revision basi, dan aman saat balapan paralel.
	if err := persisted.Place(); err != nil {
		t.Fatalf("domain place: %v", err)
	}
	if err := repo.UpdateState(t.Context(), persisted, 2); err != nil {
		t.Fatalf("update state place: %v", err)
	}
	if persisted.Revision != 3 || persisted.Status != domain.StatusPlaced {
		t.Fatalf("unexpected placed order: %+v", persisted)
	}

	var (
		wg          sync.WaitGroup
		outcomes    = make([]error, 2)
		startSignal = make(chan struct{})
	)
	payCopy := *persisted
	if err := payCopy.Pay(); err != nil {
		t.Fatalf("domain pay: %v", err)
	}
	cancelCopy := *persisted
	if err := cancelCopy.Cancel(); err != nil {
		t.Fatalf("domain cancel: %v", err)
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-startSignal
		outcomes[0] = repo.UpdateState(t.Context(), &payCopy, 3)
	}()
	go func() {
		defer wg.Done()
		<-startSignal
		outcomes[1] = repo.UpdateState(t.Context(), &cancelCopy, 3)
	}()
	close(startSignal)
	wg.Wait()

	var okCount, conflictCount int
	for _, outcome := range outcomes {
		switch {
		case outcome == nil:
			okCount++
		case hasErrKind(outcome, errs.KindPreconditionFailed):
			conflictCount++
		default:
			t.Fatalf("unexpected concurrent UpdateState error: %v", outcome)
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("concurrent optimistic lock outcomes: ok=%d precondition_failed=%d, want 1 and 1", okCount, conflictCount)
	}
}

func TestRepositoryKeysetPaginationWithoutCount(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	tracer := &sqlRecorder{}
	pool := testDB.NewPoolWithTracer(t, tracer)
	repo := postgres.NewRepository(pool)

	tenantA := uuid.NewV7()
	tenantB := uuid.NewV7()
	prod := uuid.NewV7()
	item, _ := domain.NewLineItem(prod, 2, 5_000)

	const totalTenantA = 7
	created := make([]*domain.Order, 0, totalTenantA)
	for i := range totalTenantA {
		time.Sleep(2 * time.Millisecond)
		ord, err := domain.NewDraft(tenantA, "IDR", []domain.LineItem{item})
		if err != nil {
			t.Fatalf("new draft %d: %v", i, err)
		}
		if i > 0 && strings.Compare(ord.ID.String(), created[i-1].ID.String()) <= 0 {
			t.Fatalf("non-monotonic UUIDv7 at %d: %s <= %s", i, ord.ID, created[i-1].ID)
		}
		if err := repo.Create(t.Context(), ord); err != nil {
			t.Fatalf("create tenantA order %d: %v", i, err)
		}
		created = append(created, ord)

		if i%2 == 0 {
			other, err := domain.NewDraft(tenantB, "USD", []domain.LineItem{item})
			if err != nil {
				t.Fatalf("new tenantB draft: %v", err)
			}
			if err := repo.Create(t.Context(), other); err != nil {
				t.Fatalf("create tenantB order: %v", err)
			}
		}
	}

	tracer.Reset()

	var (
		collected []uuid.UUID
		cursor    *uuid.UUID
		pages     int
	)
	for {
		page, next, err := repo.List(t.Context(), tenantA, cursor, 3)
		if err != nil {
			t.Fatalf("list page %d: %v", pages, err)
		}
		pages++
		if pages <= 2 && len(page) != 3 {
			t.Fatalf("page %d len = %d, want 3", pages, len(page))
		}
		if pages == 3 && len(page) != 1 {
			t.Fatalf("page 3 len = %d, want 1", len(page))
		}
		for _, ord := range page {
			if ord.TenantID != tenantA {
				t.Fatalf("leaked order from tenant %s", ord.TenantID)
			}
			if len(ord.LineItems) != 1 || ord.LineItems[0].ProductID != prod {
				t.Fatalf("missing hydrated line items on listed order %s: %+v", ord.ID, ord.LineItems)
			}
			collected = append(collected, ord.ID)
		}
		if next == nil {
			break
		}
		cursor = next
		if pages > 5 {
			t.Fatal("pagination did not terminate")
		}
	}

	if pages != 3 || len(collected) != totalTenantA {
		t.Fatalf("pages=%d collected=%d, want 3 and %d", pages, len(collected), totalTenantA)
	}
	for i := range totalTenantA {
		wantID := created[totalTenantA-1-i].ID
		if collected[i] != wantID {
			t.Fatalf("collected[%d] = %s, want %s (DESC order)", i, collected[i], wantID)
		}
	}

	queries := tracer.Queries()
	if len(queries) == 0 {
		t.Fatal("expected SQL tracer to capture list queries")
	}
	for _, sqlText := range queries {
		upper := strings.ToUpper(sqlText)
		if strings.Contains(upper, "COUNT(") {
			t.Fatalf("list executed forbidden COUNT query: %s", sqlText)
		}
		if strings.Contains(upper, "OFFSET") {
			t.Fatalf("list executed forbidden OFFSET query: %s", sqlText)
		}
	}
}

func hasErrKind(err error, want errs.Kind) bool {
	de, ok := errs.From(err)
	return ok && de.Kind() == want
}

type sqlRecorder struct {
	mu      sync.Mutex
	queries []string
}

func (r *sqlRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	r.queries = append(r.queries, data.SQL)
	r.mu.Unlock()
	return ctx
}

func (r *sqlRecorder) TraceQueryEnd(_ context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {}

func (r *sqlRecorder) Reset() {
	r.mu.Lock()
	r.queries = nil
	r.mu.Unlock()
}

func (r *sqlRecorder) Queries() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.queries...)
}
