package principal

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestAuthorize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		ctx     context.Context
		action  Action
		wantErr error
	}{
		{"no principal read", context.Background(), ActionRead, ErrUnauthenticated},
		{"no principal write", context.Background(), ActionWrite, ErrUnauthenticated},
		{"admin read", With(context.Background(), Principal{UserID: uuid.New(), Role: RoleAdmin}), ActionRead, nil},
		{"admin write", With(context.Background(), Principal{UserID: uuid.New(), Role: RoleAdmin}), ActionWrite, nil},
		{"user read", With(context.Background(), Principal{UserID: uuid.New(), Role: RoleUser}), ActionRead, nil},
		{"user write", With(context.Background(), Principal{UserID: uuid.New(), Role: RoleUser}), ActionWrite, ErrForbidden},
		{"unknown role read", With(context.Background(), Principal{UserID: uuid.New(), Role: "root"}), ActionRead, ErrForbidden},
		{"admin unknown action", With(context.Background(), Principal{UserID: uuid.New(), Role: RoleAdmin}), "delete-all", ErrForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Authorize(tc.ctx, tc.action)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Authorize(%q) error = %v, want %v", tc.action, err, tc.wantErr)
			}
		})
	}
}
