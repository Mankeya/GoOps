package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/principal"
)

// Token lifetimes and claims (ADR 0007).
const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 7 * 24 * time.Hour
	issuer          = "goops"
	audience        = "goops-api"
	// DefaultBcryptCost is the minimum allowed by ADR 0007.
	DefaultBcryptCost = 12
)

// Rate limits per window. Login is limited per IP and per e-mail (lockout).
const (
	limitWindow       = time.Minute
	lockoutWindow     = 15 * time.Minute
	registerPerIP     = 5
	loginPerIP        = 10
	loginPerEmail     = 10
	refreshPerIP      = 30
	refreshTokenBytes = 32
)

// Options tune the service; zero values select production defaults.
type Options struct {
	Now        func() time.Time
	BcryptCost int
}

// Service implements authentication. Safe for concurrent use.
type Service struct {
	store      Store
	auditor    Auditor
	secret     []byte
	now        func() time.Time
	bcryptCost int
	dummyHash  []byte

	registerIP *rateLimiter
	loginIP    *rateLimiter
	loginEmail *rateLimiter
	refreshIP  *rateLimiter
}

// NewService wires the service. secret signs access tokens (>= 32 bytes,
// enforced by config).
func NewService(store Store, auditor Auditor, secret []byte, opts Options) (*Service, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.BcryptCost == 0 {
		opts.BcryptCost = DefaultBcryptCost
	}
	// Compared against when the e-mail is unknown, so both paths cost one bcrypt.
	dummy, err := bcrypt.GenerateFromPassword([]byte("goops-dummy-password"), opts.BcryptCost)
	if err != nil {
		return nil, fmt.Errorf("auth: dummy hash: %w", err)
	}
	return &Service{
		store: store, auditor: auditor, secret: secret, now: opts.Now,
		bcryptCost: opts.BcryptCost, dummyHash: dummy,
		registerIP: newRateLimiter(registerPerIP, limitWindow, opts.Now),
		loginIP:    newRateLimiter(loginPerIP, limitWindow, opts.Now),
		loginEmail: newRateLimiter(loginPerEmail, lockoutWindow, opts.Now),
		refreshIP:  newRateLimiter(refreshPerIP, limitWindow, opts.Now),
	}, nil
}

func limited(l *rateLimiter, key string) error {
	if wait := l.allow(key); wait > 0 {
		return &RateLimitError{RetryAfter: wait}
	}
	return nil
}

// Register creates the first user as admin. Afterwards it always fails with
// ErrRegistrationClosed (more users come with admin user management).
func (s *Service) Register(ctx context.Context, in Credentials) (User, error) {
	ip := audit.SourceIP(ctx)
	if err := limited(s.registerIP, ip.String()); err != nil {
		return User{}, err
	}
	in.Email = normalizeEmail(in.Email)
	if err := in.validateRegistration(); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.bcryptCost)
	if err != nil {
		return User{}, fmt.Errorf("register: hash password: %w", err)
	}
	u := User{ID: id.New(), Email: in.Email, PasswordHash: hash, Role: principal.RoleAdmin, CreatedAt: s.now().UTC()}
	if err := s.store.CreateFirstUser(ctx, u); err != nil {
		if errors.Is(err, ErrRegistrationClosed) {
			s.record(ctx, nil, "user.register", "", audit.ResultDenied)
		}
		return User{}, fmt.Errorf("register: %w", err)
	}
	s.record(ctx, &u.ID, "user.register", u.ID.String(), audit.ResultSuccess)
	return u, nil
}

// Login verifies credentials and opens a new token family.
func (s *Service) Login(ctx context.Context, in Credentials) (Session, error) {
	ip := audit.SourceIP(ctx)
	email := normalizeEmail(in.Email)
	if err := limited(s.loginIP, ip.String()); err != nil {
		return Session{}, err
	}
	if err := limited(s.loginEmail, email); err != nil {
		return Session{}, err
	}
	u, err := s.store.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, ErrNotFound):
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(in.Password))
		s.record(ctx, nil, "user.login", "", audit.ResultFailure)
		return Session{}, ErrInvalidCredentials
	case err != nil:
		return Session{}, fmt.Errorf("login: %w", err)
	}
	if bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(in.Password)) != nil {
		s.record(ctx, &u.ID, "user.login", u.ID.String(), audit.ResultFailure)
		return Session{}, ErrInvalidCredentials
	}
	sess, err := s.issue(ctx, u, id.New())
	if err != nil {
		return Session{}, fmt.Errorf("login: %w", err)
	}
	s.record(ctx, &u.ID, "user.login", u.ID.String(), audit.ResultSuccess)
	return sess, nil
}

// Refresh rotates a refresh token within its family. Presenting a token that
// was already rotated or revoked revokes the whole family (theft signal).
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if err := limited(s.refreshIP, audit.SourceIP(ctx).String()); err != nil {
		return Session{}, err
	}
	now := s.now().UTC()
	old, err := s.store.ConsumeRefreshToken(ctx, hashToken(refreshToken), now)
	switch {
	case errors.Is(err, ErrNotFound):
		return Session{}, ErrInvalidCredentials
	case errors.Is(err, ErrTokenUnusable):
		if old.RevokedAt != nil {
			if err := s.store.RevokeFamily(ctx, old.FamilyID, now); err != nil {
				return Session{}, fmt.Errorf("refresh: %w", err)
			}
			s.record(ctx, &old.UserID, "user.refresh_reuse", old.UserID.String(), audit.ResultDenied)
		}
		return Session{}, ErrInvalidCredentials
	case err != nil:
		return Session{}, fmt.Errorf("refresh: %w", err)
	}
	u, err := s.store.GetUserByID(ctx, old.UserID)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("refresh: %w", err)
	}
	sess, err := s.issue(ctx, u, old.FamilyID)
	if err != nil {
		return Session{}, fmt.Errorf("refresh: %w", err)
	}
	return sess, nil
}

// Logout revokes the family of the presented refresh token. Unknown or
// empty tokens are ignored (logout is idempotent).
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	now := s.now().UTC()
	t, err := s.store.ConsumeRefreshToken(ctx, hashToken(refreshToken), now)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil && !errors.Is(err, ErrTokenUnusable):
		return fmt.Errorf("logout: %w", err)
	}
	if err := s.store.RevokeFamily(ctx, t.FamilyID, now); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	s.record(ctx, &t.UserID, "user.logout", t.UserID.String(), audit.ResultSuccess)
	return nil
}

// Me returns the authenticated user.
func (s *Service) Me(ctx context.Context) (User, error) {
	p, ok := principal.From(ctx)
	if !ok {
		return User{}, principal.ErrUnauthenticated
	}
	u, err := s.store.GetUserByID(ctx, p.UserID)
	if errors.Is(err, ErrNotFound) {
		return User{}, principal.ErrUnauthenticated
	}
	return u, err
}

type claims struct {
	jwt.RegisteredClaims
	Email string         `json:"email"`
	Role  principal.Role `json:"role"`
}

// AuthenticateToken validates an access token (HS256, issuer, audience,
// expiry) and returns its principal.
func (s *Service) AuthenticateToken(_ context.Context, token string) (principal.Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return principal.Principal{}, ErrInvalidCredentials
	}
	uid, err := uuid.Parse(c.Subject)
	if err != nil || !c.Role.Valid() {
		return principal.Principal{}, ErrInvalidCredentials
	}
	return principal.Principal{UserID: uid, Email: c.Email, Role: c.Role}, nil
}

// issue creates an access token and a refresh token in the given family.
func (s *Service) issue(ctx context.Context, u User, familyID uuid.UUID) (Session, error) {
	now := s.now().UTC()
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID.String(),
			Issuer:    issuer,
			Audience:  jwt.ClaimStrings{audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
			ID:        id.New().String(),
		},
		Email: u.Email,
		Role:  u.Role,
	}).SignedString(s.secret)
	if err != nil {
		return Session{}, fmt.Errorf("sign access token: %w", err)
	}
	raw := make([]byte, refreshTokenBytes)
	_, _ = rand.Read(raw)
	refresh := base64.RawURLEncoding.EncodeToString(raw)
	err = s.store.CreateRefreshToken(ctx, RefreshToken{
		ID: id.New(), UserID: u.ID, FamilyID: familyID, Hash: hashToken(refresh),
		ExpiresAt: now.Add(RefreshTokenTTL), CreatedAt: now,
	})
	if err != nil {
		return Session{}, err
	}
	return Session{User: u, AccessToken: access, RefreshToken: refresh}, nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func (s *Service) record(ctx context.Context, actor *uuid.UUID, action, target, result string) {
	err := s.auditor.Record(ctx, audit.Event{
		ActorID: actor, Action: action, TargetType: "user", TargetID: target,
		Result: result, SourceIP: audit.SourceIP(ctx),
	})
	if err != nil {
		slog.ErrorContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
