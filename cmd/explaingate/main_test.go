package main

import (
	"strings"
	"testing"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/out/postgres/query"
	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

func TestParseNamedQueriesExtractsEverySQLCQuery(t *testing.T) {
	t.Parallel()

	queries := parseNamedQueries(query.OrdersSQL)
	wantNames := []string{
		"CreateOrder",
		"GetOrder",
		"ListOrdersFirstPage",
		"ListOrdersAfter",
		"UpdateOrderState",
		"DeleteLineItems",
		"InsertLineItem",
		"ListLineItems",
		"ListLineItemsByOrderIDs",
	}
	for _, name := range wantNames {
		if _, ok := queries[name]; !ok {
			t.Fatalf("query %q was not parsed", name)
		}
	}
	if got := queries["GetOrder"]; !strings.Contains(got, "WHERE tenant_id = $1 AND id = $2") {
		t.Fatalf("GetOrder SQL = %q", got)
	}
	if strings.Contains(queries["GetOrder"], "-- name:") {
		t.Fatal("parsed SQL still contains the sqlc name annotation")
	}
}

func TestDefaultCasesUseEmbeddedQueries(t *testing.T) {
	t.Parallel()

	cases, err := defaultCases(explain.DefaultSeedRows)
	if err != nil {
		t.Fatalf("defaultCases: %v", err)
	}
	wantNames := []string{
		"GetOrder",
		"ListOrdersFirstPage",
		"ListOrdersAfter",
		"ListLineItems",
		"ListLineItemsByOrderIDs",
	}
	if len(cases) != len(wantNames) {
		t.Fatalf("cases = %d, want %d", len(cases), len(wantNames))
	}
	for i, name := range wantNames {
		if cases[i].Name != name {
			t.Fatalf("cases[%d].Name = %q, want %q", i, cases[i].Name, name)
		}
		if cases[i].SQL == "" || len(cases[i].Args) == 0 {
			t.Fatalf("case %q is missing SQL or args", name)
		}
	}
}
