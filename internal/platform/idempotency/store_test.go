package idempotency

import "testing"

func TestFingerprintCanonicalJSON(t *testing.T) {
	bodyA := []byte(`{"currency":"IDR","line_items":[{"product_id":"01900000-0000-7000-8000-000000000001","quantity":2,"unit_price_minor":10000}]}`)
	bodyB := []byte("{\n  \"line_items\": [\n    { \"unit_price_minor\": 10000, \"quantity\": 2, \"product_id\": \"01900000-0000-7000-8000-000000000001\" }\n  ],\n  \"currency\": \"IDR\"\n}")
	for i := range 50 {
		a := Fingerprint("POST", "/orders", bodyA)
		b := Fingerprint("POST", "/orders", bodyB)
		if a != b {
			t.Fatalf("iteration %d: canonical fingerprints differ: %s vs %s", i, a, b)
		}
	}
}

func TestFingerprintChangesWithBodyAndPath(t *testing.T) {
	base := Fingerprint("POST", "/orders", []byte(`{"currency":"IDR"}`))
	if base == Fingerprint("POST", "/orders", []byte(`{"currency":"USD"}`)) {
		t.Fatal("fingerprint did not change with body")
	}
	if base == Fingerprint("POST", "/orders/123/place", []byte(`{"currency":"IDR"}`)) {
		t.Fatal("fingerprint did not change with path")
	}
}

func TestFingerprintEmptyBody(t *testing.T) {
	a := Fingerprint("POST", "/orders/1/place", nil)
	b := Fingerprint("POST", "/orders/1/place", []byte{})
	if a != b {
		t.Fatalf("empty body fingerprints differ: %s vs %s", a, b)
	}
}
