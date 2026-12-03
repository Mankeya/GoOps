package checks

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/principal"
)

func TestParseWindow(t *testing.T) {
	t.Parallel()
	to := fixedNow.Add(-time.Hour)
	tests := []struct {
		name      string
		from, to  *time.Time
		wantFrom  time.Time
		wantTo    time.Time
		wantCodes []string
	}{
		{"defaults", nil, nil, fixedNow.Add(-time.Hour), fixedNow, nil},
		{"to only", nil, &to, to.Add(-time.Hour), to, nil},
		{"exactly the maximum", ptr(fixedNow.Add(-48 * time.Hour)), nil, fixedNow.Add(-48 * time.Hour), fixedNow, nil},
		{"too long", ptr(fixedNow.Add(-49 * time.Hour)), nil, time.Time{}, time.Time{}, []string{"from=range.too_long"}},
		{"empty", &fixedNow, &fixedNow, time.Time{}, time.Time{}, []string{"from=range.invalid"}},
		{"reversed", &fixedNow, &to, time.Time{}, time.Time{}, []string{"from=range.invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w, err := ParseWindow(tt.from, tt.to, fixedNow, DefaultResultsWindow, MaxResultsWindow)
			if codes := codesOf(err); !slices.Equal(codes, tt.wantCodes) {
				t.Fatalf("codes = %v, want %v", codes, tt.wantCodes)
			}
			if err == nil && (!w.From.Equal(tt.wantFrom) || !w.To.Equal(tt.wantTo)) {
				t.Fatalf("window = %s..%s, want %s..%s", w.From, w.To, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestParseHistoryPage(t *testing.T) {
	t.Parallel()
	at := fixedNow.Truncate(time.Microsecond)
	tid := id.New()
	for _, c := range []HistoryCursor{{At: at}, {At: at, ID: tid}} {
		s := c.encode()
		_, got, err := ParseHistoryPage(nil, &s, 50, 200)
		if err != nil || !got.At.Equal(c.At) || got.ID != c.ID {
			t.Fatalf("round trip of %+v = %+v, %v", c, got, err)
		}
	}
	if n, c, err := ParseHistoryPage(nil, nil, 500, 1000); n != 500 || !c.IsZero() || err != nil {
		t.Fatalf("defaults = %d %+v %v", n, c, err)
	}
	bad := "AAAA"
	_, _, err := ParseHistoryPage(ptr(1001), &bad, 500, 1000)
	if codes := codesOf(err); !slices.Equal(codes, []string{"limit=limit.out_of_range", "cursor=cursor.invalid"}) {
		t.Fatalf("codes = %v", codes)
	}
}

func TestService_ResultsPaging(t *testing.T) {
	t.Parallel()
	svc, st, _ := newService()
	c, err := svc.Create(as(principal.RoleAdmin), testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	// The store returns limit+1 rows when there is a next page.
	st.results = []Result{{At: fixedNow.Add(-time.Second)}, {At: fixedNow.Add(-2 * time.Second)}, {At: fixedNow.Add(-3 * time.Second)}}
	w := Window{From: fixedNow.Add(-time.Hour), To: fixedNow}
	viewer := as(principal.RoleUser)
	p, err := svc.Results(viewer, c.ID, w, HistoryCursor{}, 2)
	if err != nil || len(p.Items) != 2 || p.NextCursor == nil {
		t.Fatalf("first page = %d items, cursor %v, err %v", len(p.Items), p.NextCursor, err)
	}
	_, next, err := ParseHistoryPage(nil, p.NextCursor, 2, 2)
	if err != nil || !next.At.Equal(fixedNow.Add(-2*time.Second)) {
		t.Fatalf("next cursor = %+v, %v; want the last item's time", next, err)
	}
	st.results = st.results[:1]
	if p, _ := svc.Results(viewer, c.ID, w, next, 2); len(p.Items) != 1 || p.NextCursor != nil {
		t.Fatalf("last page = %d items, cursor %v", len(p.Items), p.NextCursor)
	}
	// Unknown checks are 404, not an empty history; anonymous callers are refused.
	if _, err := svc.Results(viewer, id.New(), w, HistoryCursor{}, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown check = %v, want ErrNotFound", err)
	}
	if _, err := svc.Transitions(context.Background(), c.ID, HistoryCursor{}, 2); err == nil {
		t.Fatal("anonymous read allowed")
	}
	if rows, err := svc.Rollups(viewer, c.ID, w); err != nil || rows == nil {
		t.Fatalf("rollups = %v, %v; want an empty, non-nil list", rows, err)
	}
}
