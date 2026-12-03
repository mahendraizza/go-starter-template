package explain_test

import (
	"strings"
	"testing"

	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

func TestWalkSeqScansVisitsEveryNestedPlanNode(t *testing.T) {
	t.Parallel()

	const planJSON = `[
		{
			"Plan": {
				"Node Type": "Aggregate",
				"Plans": [
					{
						"Node Type": "Hash Join",
						"Plans": [
							{"Node Type": "Seq Scan", "Schema": "orders", "Relation Name": "orders", "Alias": "o"},
							{
								"Node Type": "Hash",
								"Plans": [
									{"Node Type": "Index Scan", "Schema": "orders", "Relation Name": "line_items", "Alias": "li"}
								]
							}
						]
					},
					{"Node Type": "Seq Scan", "Schema": "platform", "Relation Name": "idempotency_keys", "Alias": "ik"}
				]
			}
		}
	]`

	scans, err := explain.WalkSeqScans([]byte(planJSON))
	if err != nil {
		t.Fatalf("WalkSeqScans: %v", err)
	}

	if len(scans) != 2 {
		t.Fatalf("scans = %+v, want 2 seq scans", scans)
	}
	if scans[0].Schema != "orders" || scans[0].Relation != "orders" || scans[0].Alias != "o" {
		t.Fatalf("scans[0] = %+v, want orders.orders as o", scans[0])
	}
	if scans[1].Schema != "platform" || scans[1].Relation != "idempotency_keys" || scans[1].Alias != "ik" {
		t.Fatalf("scans[1] = %+v, want platform.idempotency_keys as ik", scans[1])
	}
}

func TestWalkSeqScansTreatsParallelSeqScanAsSeqScan(t *testing.T) {
	t.Parallel()

	const planJSON = `[
		{
			"Plan": {
				"Node Type": "Gather",
				"Plans": [
					{"Node Type": "Parallel Seq Scan", "Schema": "orders", "Relation Name": "orders", "Alias": "o"}
				]
			}
		}
	]`

	scans, err := explain.WalkSeqScans([]byte(planJSON))
	if err != nil {
		t.Fatalf("WalkSeqScans: %v", err)
	}
	if len(scans) != 1 || scans[0].Relation != "orders" {
		t.Fatalf("scans = %+v, want the Parallel Seq Scan on orders", scans)
	}
}

func TestWalkSeqScansRejectsMalformedJSON(t *testing.T) {
	t.Parallel()

	_, err := explain.WalkSeqScans([]byte(`{"Plan":`))
	if err == nil {
		t.Fatal("WalkSeqScans accepted malformed JSON")
	}
	if !strings.Contains(err.Error(), "explain json") {
		t.Fatalf("error = %q, want it to mention explain json", err)
	}
}
