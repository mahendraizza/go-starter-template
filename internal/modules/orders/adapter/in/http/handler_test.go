package http

import (
	"testing"

	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
)

func TestParseIfMatch(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   int64
		kind   errs.Kind
	}{
		{name: "missing", header: "", kind: errs.KindPreconditionRequired},
		{name: "wildcard", header: "*", kind: errs.KindMalformedInput},
		{name: "weak", header: `W/"1"`, kind: errs.KindMalformedInput},
		{name: "unquoted", header: "1", kind: errs.KindMalformedInput},
		{name: "zero", header: `"0"`, kind: errs.KindMalformedInput},
		{name: "non numeric", header: `"abc"`, kind: errs.KindMalformedInput},
		{name: "list", header: `"1", "2"`, kind: errs.KindMalformedInput},
		{name: "valid", header: `"7"`, want: 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIfMatch(tc.header)
			if tc.kind != "" {
				de, ok := errs.From(err)
				if !ok || de.Kind() != tc.kind {
					t.Fatalf("err = %v, want kind %s", err, tc.kind)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("revision = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestETag(t *testing.T) {
	if got := etag(42); got != `"42"` {
		t.Fatalf("etag = %q", got)
	}
}

func TestCursorRoundTrip(t *testing.T) {
	id := uuid.NewV7()
	cursor := encodeCursor(id)
	got, err := decodeCursor(cursor)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if *got != id {
		t.Fatalf("cursor = %s, want %s", got, id)
	}
}

func TestDecodeCursorRejectsInvalid(t *testing.T) {
	for _, cursor := range []string{"not-base64!", "bm90LWEtdXVpZA"} {
		if _, err := decodeCursor(cursor); err == nil {
			t.Fatalf("expected error for %q", cursor)
		}
	}
}
