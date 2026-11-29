package id

import (
	"bytes"
	"testing"
)

func TestNew_VersionSevenAndIncreasing(t *testing.T) {
	t.Parallel()
	prev := New()
	if prev.Version() != 7 {
		t.Fatalf("version = %d, want 7", prev.Version())
	}
	for range 100 {
		next := New()
		if bytes.Compare(prev[:], next[:]) >= 0 {
			t.Fatalf("ids not increasing: %s then %s", prev, next)
		}
		prev = next
	}
}
