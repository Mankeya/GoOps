package auth

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

type fakeStore struct {
	mu     sync.Mutex
	users  map[uuid.UUID]User
	tokens []*RefreshToken
}

func newFakeStore() *fakeStore { return &fakeStore{users: map[uuid.UUID]User{}} }

func (f *fakeStore) CreateFirstUser(_ context.Context, u User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.users) > 0 {
		return ErrRegistrationClosed
	}
	f.users[u.ID] = u
	return nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, email string) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (f *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) CreateRefreshToken(_ context.Context, t RefreshToken) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens = append(f.tokens, &t)
	return nil
}

func (f *fakeStore) ConsumeRefreshToken(_ context.Context, hash []byte, now time.Time) (RefreshToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.tokens {
		if !bytes.Equal(t.Hash, hash) {
			continue
		}
		if t.RevokedAt != nil || !now.Before(t.ExpiresAt) {
			return *t, ErrTokenUnusable
		}
		n := now
		t.RevokedAt = &n
		return *t, nil
	}
	return RefreshToken{}, ErrNotFound
}

func (f *fakeStore) RevokeFamily(_ context.Context, family uuid.UUID, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.tokens {
		if t.FamilyID == family && t.RevokedAt == nil {
			n := now
			t.RevokedAt = &n
		}
	}
	return nil
}

func (f *fakeStore) activeInFamily(family uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, t := range f.tokens {
		if t.FamilyID == family && t.RevokedAt == nil {
			n++
		}
	}
	return n
}

type fakeAuditor struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAuditor) Record(_ context.Context, e audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
	return nil
}

func (a *fakeAuditor) has(action, result string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, e := range a.events {
		if e.Action == action && e.Result == result {
			return true
		}
	}
	return false
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

var secret = []byte("0123456789abcdef0123456789abcdef")

const password = "correct horse battery"

type fixture struct {
	svc   *Service
	store *fakeStore
	audit *fakeAuditor
	clock *clock
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{store: newFakeStore(), audit: &fakeAuditor{}, clock: &clock{t: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}}
	svc, err := NewService(f.store, f.audit, secret, Options{Now: f.clock.Now, BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = svc
	return f
}

func ipCtx(ip string) context.Context {
	return audit.WithSourceIP(context.Background(), netip.MustParseAddr(ip))
}

func (f fixture) registerAdmin(t *testing.T) User {
	t.Helper()
	u, err := f.svc.Register(ipCtx("10.0.0.1"), Credentials{Email: "Admin@Example.com", Password: password})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return u
}

func TestRegister_BootstrapOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	u := f.registerAdmin(t)
	if u.Role != principal.RoleAdmin || u.Email != "admin@example.com" {
		t.Fatalf("first user = %+v, want lower-cased admin", u)
	}
	if bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(password)) != nil {
		t.Fatal("password not hashed with bcrypt")
	}
	_, err := f.svc.Register(ipCtx("10.0.0.2"), Credentials{Email: "second@example.com", Password: password})
	if !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("second Register() error = %v, want ErrRegistrationClosed", err)
	}
	if !f.audit.has("user.register", audit.ResultDenied) {
		t.Fatal("denied registration not audited")
	}
}

func TestRegister_Validation(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, email, password string }{
		{"bad email", "not-an-email", password},
		{"display name", "Admin <admin@example.com>", password},
		{"short password", "a@example.com", "short"},
		{"long password", "a@example.com", string(make([]byte, 73))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			_, err := f.svc.Register(ipCtx("10.0.0.1"), Credentials{Email: tc.email, Password: tc.password})
			var verrs validation.Errors
			if !errors.As(err, &verrs) {
				t.Fatalf("error = %v, want validation.Errors", err)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.registerAdmin(t)

	sess, err := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: " ADMIN@example.com", Password: password})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	p, err := f.svc.AuthenticateToken(context.Background(), sess.AccessToken)
	if err != nil || p.UserID != admin.ID || p.Role != principal.RoleAdmin {
		t.Fatalf("access token principal = %+v, %v", p, err)
	}
	if sess.RefreshToken == "" || len(f.store.tokens) != 1 || bytes.Contains(f.store.tokens[0].Hash, []byte(sess.RefreshToken)) {
		t.Fatal("refresh token must be stored hashed only")
	}

	_, errWrong := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: "wrong password!"})
	_, errUnknown := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "ghost@example.com", Password: password})
	if !errors.Is(errWrong, ErrInvalidCredentials) || !errors.Is(errUnknown, ErrInvalidCredentials) {
		t.Fatalf("errors = %v / %v, want uniform ErrInvalidCredentials", errWrong, errUnknown)
	}
	if !f.audit.has("user.login", audit.ResultFailure) || !f.audit.has("user.login", audit.ResultSuccess) {
		t.Fatal("login success/failure not audited")
	}
}

func TestLogin_RateLimitedPerEmail(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	var err error
	for i := range loginPerEmail + 1 {
		// Different IPs: the per-e-mail lockout must still trigger.
		ip := netip.AddrFrom4([4]byte{10, 0, 1, byte(i)})
		_, err = f.svc.Login(audit.WithSourceIP(context.Background(), ip), Credentials{Email: "admin@example.com", Password: "wrong password!"})
	}
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter <= 0 {
		t.Fatalf("error = %v, want RateLimitError", err)
	}
	f.clock.Advance(lockoutWindow)
	if _, err := f.svc.Login(ipCtx("10.0.2.1"), Credentials{Email: "admin@example.com", Password: password}); err != nil {
		t.Fatalf("after the lockout window login must work: %v", err)
	}
}

func TestRefresh_RotatesWithinFamily(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	first, err := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.Refresh(ipCtx("10.0.0.1"), first.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if second.RefreshToken == first.RefreshToken || second.AccessToken == "" {
		t.Fatal("refresh must issue a new refresh token")
	}
	family := f.store.tokens[0].FamilyID
	if f.store.tokens[1].FamilyID != family || f.store.activeInFamily(family) != 1 {
		t.Fatal("rotation must stay in the family and leave exactly one active token")
	}
}

func TestRefresh_ReuseRevokesFamily(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	first, _ := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})
	second, err := f.svc.Refresh(ipCtx("10.0.0.1"), first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	// An attacker replays the rotated token.
	if _, err := f.svc.Refresh(ipCtx("10.6.6.6"), first.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("reuse error = %v, want ErrInvalidCredentials", err)
	}
	if f.store.activeInFamily(f.store.tokens[0].FamilyID) != 0 {
		t.Fatal("reuse must revoke the whole family")
	}
	if _, err := f.svc.Refresh(ipCtx("10.0.0.1"), second.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("legitimate token after reuse: error = %v, want ErrInvalidCredentials", err)
	}
	if !f.audit.has("user.refresh_reuse", audit.ResultDenied) {
		t.Fatal("token reuse not audited")
	}
}

func TestRefresh_ExpiredAndUnknown(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	sess, _ := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})
	if _, err := f.svc.Refresh(ipCtx("10.0.0.1"), "unknown-token"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown token: %v", err)
	}
	f.clock.Advance(RefreshTokenTTL)
	if _, err := f.svc.Refresh(ipCtx("10.0.0.1"), sess.RefreshToken); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestLogout_RevokesFamily(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	sess, _ := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})
	if err := f.svc.Logout(context.Background(), sess.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if f.store.activeInFamily(f.store.tokens[0].FamilyID) != 0 {
		t.Fatal("logout must revoke the family")
	}
	if err := f.svc.Logout(context.Background(), "nope"); err != nil {
		t.Fatalf("logout must be idempotent: %v", err)
	}
}

func TestAuthenticateToken_Rejects(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.registerAdmin(t)
	sess, _ := f.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})

	sign := func(method jwt.SigningMethod, key any, mutate func(*claims)) string {
		now := f.clock.Now()
		c := claims{RegisteredClaims: jwt.RegisteredClaims{
			Subject: admin.ID.String(), Issuer: issuer, Audience: jwt.ClaimStrings{audience},
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}, Role: principal.RoleAdmin}
		mutate(&c)
		s, err := jwt.NewWithClaims(method, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	same := func(*claims) {}
	tests := map[string]string{
		"tampered":     sess.AccessToken[:len(sess.AccessToken)-2] + "xx",
		"alg none":     sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, same),
		"other alg":    sign(jwt.SigningMethodHS512, secret, same),
		"other secret": sign(jwt.SigningMethodHS256, []byte("another-secret-another-secret-xx"), same),
		"wrong issuer": sign(jwt.SigningMethodHS256, secret, func(c *claims) { c.Issuer = "evil" }),
		"no audience":  sign(jwt.SigningMethodHS256, secret, func(c *claims) { c.Audience = nil }),
		"no expiry":    sign(jwt.SigningMethodHS256, secret, func(c *claims) { c.ExpiresAt = nil }),
		"bad role":     sign(jwt.SigningMethodHS256, secret, func(c *claims) { c.Role = "root" }),
		"bad subject":  sign(jwt.SigningMethodHS256, secret, func(c *claims) { c.Subject = "admin" }),
	}
	for name, token := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := f.svc.AuthenticateToken(context.Background(), token); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("error = %v, want ErrInvalidCredentials", err)
			}
		})
	}

	t.Run("expired", func(t *testing.T) {
		t.Parallel()
		g := newFixture(t)
		g.registerAdmin(t)
		s, _ := g.svc.Login(ipCtx("10.0.0.1"), Credentials{Email: "admin@example.com", Password: password})
		g.clock.Advance(AccessTokenTTL + time.Second)
		if _, err := g.svc.AuthenticateToken(context.Background(), s.AccessToken); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("expired token accepted: %v", err)
		}
	})
}

func TestMe(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.registerAdmin(t)
	if _, err := f.svc.Me(context.Background()); !errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("anonymous Me: %v", err)
	}
	ctx := principal.With(context.Background(), principal.Principal{UserID: admin.ID, Role: principal.RoleAdmin})
	if u, err := f.svc.Me(ctx); err != nil || u.ID != admin.ID {
		t.Fatalf("Me = %+v, %v", u, err)
	}
	ghost := principal.With(context.Background(), principal.Principal{UserID: uuid.New(), Role: principal.RoleUser})
	if _, err := f.svc.Me(ghost); !errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("deleted user Me: %v", err)
	}
}
