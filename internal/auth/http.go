package auth

import (
	"errors"
	"math"
	"net/http"
	"strconv"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
)

// Cookie names and paths (ADR 0007, OpenAPI securitySchemes).
const (
	refreshCookie = "refresh_token"
	accessPath    = "/api/v1"
	refreshPath   = "/api/v1/auth"
)

// Handler implements the auth operations of gen.ServerInterface.
type Handler struct {
	svc    *Service
	secure bool
}

// NewHandler returns the HTTP adapter. secure sets the cookie Secure flag
// (true outside development).
func NewHandler(svc *Service, secure bool) *Handler { return &Handler{svc: svc, secure: secure} }

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var body gen.UserRegister
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	u, err := h.svc.Register(r.Context(), Credentials{Email: string(body.Email), Password: body.Password})
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, toAPI(u))
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var body gen.UserLogin
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	sess, err := h.svc.Login(r.Context(), Credentials{Email: body.Email, Password: body.Password})
	if err != nil {
		writeError(w, r, err)
		return
	}
	h.writeSession(w, sess)
}

// Refresh handles POST /api/v1/auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		writeError(w, r, ErrInvalidCredentials)
		return
	}
	sess, err := h.svc.Refresh(r.Context(), c.Value)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			h.clearCookies(w)
		}
		writeError(w, r, err)
		return
	}
	h.writeSession(w, sess)
}

// Logout handles POST /api/v1/auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var token string
	if c, err := r.Cookie(refreshCookie); err == nil {
		token = c.Value
	}
	if err := h.svc.Logout(r.Context(), token); err != nil {
		writeError(w, r, err)
		return
	}
	h.clearCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

// GetMe handles GET /api/v1/auth/me.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.Me(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(u))
}

func (h *Handler) writeSession(w http.ResponseWriter, s Session) {
	h.setCookie(w, httpserver.AccessCookie, s.AccessToken, accessPath, int(AccessTokenTTL.Seconds()))
	h.setCookie(w, refreshCookie, s.RefreshToken, refreshPath, int(RefreshTokenTTL.Seconds()))
	httpserver.WriteJSON(w, http.StatusOK, gen.Session{User: toAPI(s.User), ExpiresIn: int(AccessTokenTTL.Seconds())})
}

func (h *Handler) clearCookies(w http.ResponseWriter) {
	h.setCookie(w, httpserver.AccessCookie, "", accessPath, -1)
	h.setCookie(w, refreshCookie, "", refreshPath, -1)
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value, path string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode,
	})
}

func toAPI(u User) gen.User {
	return gen.User{Id: u.ID, Email: openapi_types.Email(u.Email), Role: gen.Role(u.Role), CreatedAt: u.CreatedAt}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var rl *RateLimitError
	switch {
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(rl.RetryAfter.Seconds()))))
		httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "auth.rate_limited", "Too many attempts. Try again later.", nil)
	case errors.Is(err, ErrInvalidCredentials):
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "auth.invalid_credentials", "Invalid credentials.", nil)
	case errors.Is(err, ErrRegistrationClosed):
		httpserver.WriteProblem(w, r, http.StatusForbidden, "auth.registration_closed", "Registration is closed.", nil)
	default:
		httpserver.WriteError(w, r, err)
	}
}
