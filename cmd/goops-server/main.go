// Command goops-server runs the GoOps API (and later the Monitor Engine and
// Agent Gateway) in one process (ADR 0003).
//
// Usage:
//
//	goops-server          serve the API
//	goops-server migrate  apply database migrations and exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/auth"
	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/devices"
	"github.com/Mankeya/goops/internal/engine/probe"
	"github.com/Mankeya/goops/internal/networks"
	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/config"
	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/version"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("goops-server stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := newLogger(cfg.Environment)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if len(args) > 0 {
		if args[0] != "migrate" {
			return fmt.Errorf("unknown command %q (want: migrate)", args[0])
		}
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
		logger.Info("migrations applied")
		return nil
	}

	handler, err := newHandler(pool, cfg, logger)
	if err != nil {
		return err
	}
	srv := httpserver.New(cfg.Addr, handler)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("goops-server listening", "addr", cfg.Addr, "version", version.Version, "env", cfg.Environment)

	select {
	case err := <-errc:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	logger.Info("goops-server stopped cleanly")
	return nil
}

func newLogger(env string) *slog.Logger {
	if env == config.EnvDevelopment {
		return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, nil))
}

// server composes the module handlers into the generated interface, so a
// mismatch between api/openapi.yaml and the code fails to compile.
// Aliases give each embedded handler a distinct field name.
type (
	authAPI     = auth.Handler
	networksAPI = networks.Handler
	devicesAPI  = devices.Handler
	checksAPI   = checks.Handler
)

type server struct {
	*authAPI
	*networksAPI
	*devicesAPI
	*checksAPI
	health
}

var _ gen.ServerInterface = server{}

func newHandler(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger) (http.Handler, error) {
	auditLog := audit.NewPgLog(pool)
	authMod, err := auth.New(pool, auditLog, cfg.JWTSecret, cfg.SecureCookies(), time.Now)
	if err != nil {
		return nil, err
	}
	deviceSvc := devices.NewService(devices.NewPgStore(pool), auditLog, time.Now)
	policy := probe.Policy{AllowLoopback: cfg.Environment == config.EnvDevelopment}
	srv := server{
		authAPI:     authMod.Handler,
		networksAPI: networks.New(pool, auditLog, time.Now),
		devicesAPI:  devices.NewHandler(deviceSvc),
		checksAPI:   checks.New(pool, deviceLookup{deviceSvc}, policy, auditLog, time.Now),
		health:      health{ping: pool.Ping},
	}
	return routes(srv, authMod.Service, logger), nil
}

// deviceLookup adapts the devices service to checks.Devices, keeping the
// two modules independent (the consumer owns the interface).
type deviceLookup struct{ svc *devices.Service }

// Lookup returns the device fields checks need, mapping not-found to checks.ErrDeviceNotFound.
func (l deviceLookup) Lookup(ctx context.Context, id uuid.UUID) (checks.Device, error) {
	d, err := l.svc.Get(ctx, id)
	if errors.Is(err, devices.ErrNotFound) {
		return checks.Device{}, checks.ErrDeviceNotFound
	}
	if err != nil {
		return checks.Device{}, err
	}
	return checks.Device{ID: d.ID, Host: d.Host, IntervalSeconds: d.IntervalSeconds, TimeoutSeconds: d.TimeoutSeconds}, nil
}

// routes mounts the generated router behind the middleware chain
// (request id -> recover -> logging -> security headers -> client ip -> auth).
func routes(si gen.ServerInterface, tokens httpserver.TokenAuthenticator, logger *slog.Logger) http.Handler {
	mux := gen.HandlerWithOptions(si, gen.StdHTTPServerOptions{ErrorHandlerFunc: httpserver.ParamError})
	return httpserver.Chain(mux,
		httpserver.RequestID,
		httpserver.Recover,
		httpserver.Logging(logger),
		httpserver.SecurityHeaders,
		httpserver.ClientIP,
		httpserver.Authenticate(tokens),
	)
}
