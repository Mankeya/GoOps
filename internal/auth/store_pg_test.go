//go:build integration

package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/principal"
)

func newUser(email string) User {
	return User{ID: id.New(), Email: email, PasswordHash: []byte("$2a$04$hash"), Role: principal.RoleAdmin,
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
}

func TestPgStore_CreateFirstUserIsAtomic(t *testing.T) {
	st := NewPgStore(dbtest.New(t))
	ctx := context.Background()

	const attempts = 8
	var wg sync.WaitGroup
	errs := make(chan error, attempts)
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- st.CreateFirstUser(ctx, newUser(uuid.NewString()[:8]+"@example.com"))
		}()
	}
	wg.Wait()
	close(errs)
	created := 0
	for err := range errs {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, ErrRegistrationClosed):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("concurrent bootstrap created %d users, want exactly 1", created)
	}
}

func TestPgStore_Users(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()
	u := newUser("admin@example.com")
	if err := st.CreateFirstUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	byEmail, err := st.GetUserByEmail(ctx, "admin@example.com")
	if err != nil || byEmail.ID != u.ID || string(byEmail.PasswordHash) != string(u.PasswordHash) || byEmail.Role != principal.RoleAdmin {
		t.Fatalf("GetUserByEmail() = %+v, %v", byEmail, err)
	}
	if _, err := st.GetUserByID(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetUserByEmail(ctx, "ghost@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown email: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, password_hash, role) VALUES ($1, 'Upper@Example.com', 'x', 'user')`, id.New()); err == nil {
		t.Fatal("database must reject non lower-case e-mails")
	}
}

func TestPgStore_RefreshTokens(t *testing.T) {
	st := NewPgStore(dbtest.New(t))
	ctx := context.Background()
	u := newUser("admin@example.com")
	if err := st.CreateFirstUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	family := id.New()
	mk := func(raw string, expires time.Time) RefreshToken {
		h := sha256.Sum256([]byte(raw))
		return RefreshToken{ID: id.New(), UserID: u.ID, FamilyID: family, Hash: h[:], ExpiresAt: expires, CreatedAt: now}
	}
	active, expired := mk("active", now.Add(time.Hour)), mk("expired", now.Add(-time.Second))
	for _, tok := range []RefreshToken{active, expired} {
		if err := st.CreateRefreshToken(ctx, tok); err != nil {
			t.Fatal(err)
		}
	}

	got, err := st.ConsumeRefreshToken(ctx, active.Hash, now)
	if err != nil || got.ID != active.ID || got.FamilyID != family {
		t.Fatalf("first consume = %+v, %v", got, err)
	}
	got, err = st.ConsumeRefreshToken(ctx, active.Hash, now)
	if !errors.Is(err, ErrTokenUnusable) || got.RevokedAt == nil {
		t.Fatalf("second consume = %+v, %v; want revoked + ErrTokenUnusable", got, err)
	}
	got, err = st.ConsumeRefreshToken(ctx, expired.Hash, now)
	if !errors.Is(err, ErrTokenUnusable) || got.RevokedAt != nil {
		t.Fatalf("expired consume = %+v, %v; want ErrTokenUnusable and not revoked", got, err)
	}
	unknown := sha256.Sum256([]byte("unknown"))
	if _, err := st.ConsumeRefreshToken(ctx, unknown[:], now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown consume: %v", err)
	}

	next := mk("next", now.Add(time.Hour))
	if err := st.CreateRefreshToken(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := st.RevokeFamily(ctx, family, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConsumeRefreshToken(ctx, next.Hash, now); !errors.Is(err, ErrTokenUnusable) {
		t.Fatalf("token of revoked family: %v", err)
	}
}

func TestPgAudit_Record(t *testing.T) {
	pool := dbtest.New(t)
	log := audit.NewPgLog(pool)
	ctx := context.Background()
	if err := log.Record(ctx, audit.Event{Action: "user.login", TargetType: "user", Result: audit.ResultFailure}); err != nil {
		t.Fatalf("anonymous event without ip: %v", err)
	}
	err := log.Record(ctx, audit.Event{Action: "user.login", Result: audit.ResultSuccess, SourceIP: netip.MustParseAddr("2001:db8::1")})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE source_ip = '2001:db8::1'::inet`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored inet rows = %d, %v", n, err)
	}
}
