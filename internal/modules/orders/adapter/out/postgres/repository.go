package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/out/postgres/sqlcgen"
	"github.com/mahendraizza/go-service-starter/internal/modules/orders/domain"
	"github.com/mahendraizza/go-service-starter/internal/platform/db"
	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) queries(ctx context.Context) *sqlcgen.Queries {
	return sqlcgen.New(db.Querier(ctx, r.pool))
}

func (r *Repository) Create(ctx context.Context, order *domain.Order) error {
	q := r.queries(ctx)
	row, err := q.CreateOrder(ctx, sqlcgen.CreateOrderParams{
		ID:         toPGUUID(order.ID),
		TenantID:   toPGUUID(order.TenantID),
		Status:     string(order.Status),
		Currency:   order.Currency,
		TotalMinor: order.TotalMinor,
		Revision:   order.Revision,
		CreatedAt:  toPGTime(order.CreatedAt),
		UpdatedAt:  toPGTime(order.UpdatedAt),
	})
	if err != nil {
		return fmt.Errorf("create order: %w", err)
	}
	if err := r.insertLineItems(ctx, q, order.ID, order.LineItems); err != nil {
		return err
	}
	applyRow(order, row)
	return nil
}

func (r *Repository) Get(ctx context.Context, tenantID, orderID uuid.UUID) (*domain.Order, error) {
	q := r.queries(ctx)
	row, err := q.GetOrder(ctx, sqlcgen.GetOrderParams{
		TenantID: toPGUUID(tenantID),
		ID:       toPGUUID(orderID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.New(errs.KindNotFound, "order_not_found", "order not found")
	}
	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}
	items, err := q.ListLineItems(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list line items: %w", err)
	}
	return toDomain(row, items), nil
}

func (r *Repository) List(ctx context.Context, tenantID uuid.UUID, cursor *uuid.UUID, limit int) ([]*domain.Order, *uuid.UUID, error) {
	q := r.queries(ctx)
	fetch := int32(limit + 1)
	var (
		rows []sqlcgen.OrdersOrder
		err  error
	)
	if cursor == nil {
		rows, err = q.ListOrdersFirstPage(ctx, sqlcgen.ListOrdersFirstPageParams{
			TenantID: toPGUUID(tenantID),
			Limit:    fetch,
		})
	} else {
		rows, err = q.ListOrdersAfter(ctx, sqlcgen.ListOrdersAfterParams{
			TenantID: toPGUUID(tenantID),
			ID:       toPGUUID(*cursor),
			Limit:    fetch,
		})
	}
	if err != nil {
		return nil, nil, fmt.Errorf("list orders: %w", err)
	}

	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		id := fromPGUUID(rows[len(rows)-1].ID)
		next = &id
	}
	if len(rows) == 0 {
		return []*domain.Order{}, next, nil
	}

	ids := make([]pgtype.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	allItems, err := q.ListLineItemsByOrderIDs(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("list line items: %w", err)
	}
	byOrder := make(map[uuid.UUID][]sqlcgen.OrdersLineItem, len(rows))
	for _, item := range allItems {
		key := fromPGUUID(item.OrderID)
		byOrder[key] = append(byOrder[key], item)
	}

	out := make([]*domain.Order, 0, len(rows))
	for _, row := range rows {
		key := fromPGUUID(row.ID)
		out = append(out, toDomain(row, byOrder[key]))
	}
	return out, next, nil
}

func (r *Repository) ReplaceLineItems(ctx context.Context, order *domain.Order, expectedRevision int64) error {
	q := r.queries(ctx)
	if err := q.DeleteLineItems(ctx, toPGUUID(order.ID)); err != nil {
		return fmt.Errorf("delete line items: %w", err)
	}
	if err := r.insertLineItems(ctx, q, order.ID, order.LineItems); err != nil {
		return err
	}
	row, err := q.UpdateOrderState(ctx, sqlcgen.UpdateOrderStateParams{
		TenantID:   toPGUUID(order.TenantID),
		ID:         toPGUUID(order.ID),
		Status:     string(order.Status),
		TotalMinor: order.TotalMinor,
		Revision:   expectedRevision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return r.classifyUpdateMiss(ctx, order.TenantID, order.ID, expectedRevision)
	}
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}
	applyRow(order, row)
	return nil
}

func (r *Repository) UpdateState(ctx context.Context, order *domain.Order, expectedRevision int64) error {
	q := r.queries(ctx)
	row, err := q.UpdateOrderState(ctx, sqlcgen.UpdateOrderStateParams{
		TenantID:   toPGUUID(order.TenantID),
		ID:         toPGUUID(order.ID),
		Status:     string(order.Status),
		TotalMinor: order.TotalMinor,
		Revision:   expectedRevision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return r.classifyUpdateMiss(ctx, order.TenantID, order.ID, expectedRevision)
	}
	if err != nil {
		return fmt.Errorf("update order state: %w", err)
	}
	applyRow(order, row)
	return nil
}

func (r *Repository) insertLineItems(ctx context.Context, q *sqlcgen.Queries, orderID uuid.UUID, items []domain.LineItem) error {
	for _, item := range items {
		if err := q.InsertLineItem(ctx, sqlcgen.InsertLineItemParams{
			OrderID:        toPGUUID(orderID),
			ProductID:      toPGUUID(item.ProductID),
			Quantity:       item.Quantity,
			UnitPriceMinor: item.UnitPriceMinor,
		}); err != nil {
			return fmt.Errorf("insert line item: %w", err)
		}
	}
	return nil
}

func (r *Repository) classifyUpdateMiss(ctx context.Context, tenantID, orderID uuid.UUID, expectedRevision int64) error {
	_, err := r.Get(ctx, tenantID, orderID)
	if err == nil {
		return errs.New(errs.KindPreconditionFailed, "revision_mismatch", "order revision does not match If-Match")
	}
	if de, ok := errs.From(err); ok && de.Kind() == errs.KindNotFound {
		return err
	}
	return fmt.Errorf("classify update miss (expected revision %d): %w", expectedRevision, err)
}

func toDomain(row sqlcgen.OrdersOrder, items []sqlcgen.OrdersLineItem) *domain.Order {
	lines := make([]domain.LineItem, 0, len(items))
	for _, item := range items {
		lines = append(lines, domain.LineItem{
			ProductID:      fromPGUUID(item.ProductID),
			Quantity:       item.Quantity,
			UnitPriceMinor: item.UnitPriceMinor,
		})
	}
	return &domain.Order{
		ID:         fromPGUUID(row.ID),
		TenantID:   fromPGUUID(row.TenantID),
		Status:     domain.Status(row.Status),
		Currency:   row.Currency,
		LineItems:  lines,
		TotalMinor: row.TotalMinor,
		Revision:   row.Revision,
		CreatedAt:  fromPGTime(row.CreatedAt),
		UpdatedAt:  fromPGTime(row.UpdatedAt),
	}
}

func applyRow(order *domain.Order, row sqlcgen.OrdersOrder) {
	order.ID = fromPGUUID(row.ID)
	order.TenantID = fromPGUUID(row.TenantID)
	order.Status = domain.Status(row.Status)
	order.Currency = row.Currency
	order.TotalMinor = row.TotalMinor
	order.Revision = row.Revision
	order.CreatedAt = fromPGTime(row.CreatedAt)
	order.UpdatedAt = fromPGTime(row.UpdatedAt)
}

func toPGUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}

func fromPGUUID(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}

func toPGTime(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

func fromPGTime(t pgtype.Timestamptz) time.Time {
	if !t.Valid {
		return time.Time{}
	}
	return t.Time
}
