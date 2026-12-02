package idempotency

import "testing"

func TestFingerprintCanonicalJSON(t *testing.T) {
	a := Fingerprint("POST", "/orders", []byte(`{"currency":"IDR","line_items":[]}`))
	b := Fingerprint("POST", "/orders", []byte("{\n  \"line_items\": [],\n  \"currency\": \"IDR\"\n}"))
	if a != b {
		t.Fatalf("canonical fingerprints differ: %s vs %s", a, b)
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
