package page

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/validation"
)

func ptr[T any](v T) *T { return &v }

func TestParse(t *testing.T) {
	t.Parallel()
	valid := encode(uuid.MustParse("01938a3e-0000-7000-8000-000000000001"))
	tests := []struct {
		name      string
		limit     *int
		cursor    *string
		wantLimit int
		wantErr   bool
	}{
		{"defaults", nil, nil, DefaultLimit, false},
		{"explicit", ptr(10), ptr(valid), 10, false},
		{"empty cursor", nil, ptr(""), DefaultLimit, false},
		{"zero limit", ptr(0), nil, 0, true},
		{"over max", ptr(201), nil, 0, true},
		{"garbage cursor", nil, ptr("%%%"), 0, true},
		{"short cursor", nil, ptr("AAAA"), 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req, err := Parse(tc.limit, tc.cursor)
			if tc.wantErr {
				var verrs validation.Errors
				if !errors.As(err, &verrs) {
					t.Fatalf("Parse() error = %v, want validation.Errors", err)
				}
				return
			}
			if err != nil || req.Limit != tc.wantLimit {
				t.Fatalf("Parse() = %+v, %v; want limit %d", req, err, tc.wantLimit)
			}
		})
	}
}

func TestBuild_CursorRoundTrip(t *testing.T) {
	t.Parallel()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	idOf := func(u uuid.UUID) uuid.UUID { return u }

	p := Build(ids, 2, idOf)
	if len(p.Items) != 2 || p.NextCursor == nil {
		t.Fatalf("Build() = %d items, cursor %v; want 2 items and a cursor", len(p.Items), p.NextCursor)
	}
	req, err := Parse(nil, p.NextCursor)
	if err != nil || req.After != ids[1] {
		t.Fatalf("cursor decodes to %v (%v), want %v", req.After, err, ids[1])
	}

	last := Build(ids[:1], 2, idOf)
	if last.NextCursor != nil {
		t.Fatal("last page must not have a cursor")
	}
	if empty := Build[uuid.UUID](nil, 2, idOf); empty.Items == nil {
		t.Fatal("empty page must encode as [] not null")
	}
}
