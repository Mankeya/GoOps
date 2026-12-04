package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/auth"
	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/devices"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/engine/probe"
	"github.com/Mankeya/goops/internal/networks"
	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/config"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/maintenance"
	"github.com/Mankeya/goops/internal/platform/metrics"
	"github.com/Mankeya/goops/internal/platform/webui"
)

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
	probeStatus
}

var _ gen.ServerInterface = server{}

// app is the wired process: the HTTP handler and the background runners.
type app struct {
	handler     http.Handler
	maintenance *maintenance.Runner
	engine      *engine.Engine
	health      *probe.Health
}

// newApp wires every module on pool. now is the clock of the services and
// background tasks (time.Now in production); tune adjusts the engine
// configuration (tests).
func newApp(pool *pgxpool.Pool, cfg config.Config, logger *slog.Logger, reg *metrics.Registry, now func() time.Time,
	tune ...func(*engine.Config),
) (*app, error) {
	auditLog := audit.NewPgLog(pool)
	authMod, err := auth.New(pool, auditLog, cfg.JWTSecret, cfg.SecureCookies(), now)
	if err != nil {
		return nil, err
	}
	deviceSvc := devices.NewService(devices.NewPgStore(pool), auditLog, now)
	policy := probe.Policy{AllowLoopback: cfg.Environment == config.EnvDevelopment}
	for _, c := range cfg.ICMPCanaries {
		if !policy.Allowed(c) {
			return nil, fmt.Errorf("config: GOOPS_PROBE_ICMP_CANARIES: %s is denied by the outbound policy", c)
		}
	}

	// Monitor Engine (ADR 0018) with the TCP/ICMP prober (ADR 0016/0017) and
	// the probe health guards (ADR 0019).
	breakers := engine.NewBreakers(reg, logger, now())
	pinger := probe.NewProBing()
	prober := &probe.Prober{Policy: policy, Resolver: net.DefaultResolver, Pinger: pinger, Now: now}
	engineCfg := engine.DefaultConfig()
	engineCfg.Workers, engineCfg.Holder = cfg.EngineWorkers, holder()
	for _, f := range tune {
		f(&engineCfg)
	}
	eng := engine.New(engineCfg, engine.NewPgStore(pool), prober, breakers, reg, logger, now)
	probeHealth := probe.NewHealth(probe.HealthConfig{DNSCanaries: cfg.DNSCanaries, ICMPCanaries: cfg.ICMPCanaries},
		pinger, net.DefaultResolver, breakers, reg, logger, now)

	runner := maintenance.New(pool, reg, logger, now)
	checks.RegisterMaintenance(runner, pool, reg)
	auth.RegisterMaintenance(runner)
	engine.RegisterMaintenance(runner)
	audit.RegisterMaintenance(runner)

	srv := server{
		authAPI:     authMod.Handler,
		networksAPI: networks.New(pool, auditLog, now),
		devicesAPI:  devices.NewHandler(deviceSvc),
		checksAPI:   checks.New(pool, deviceLookup{deviceSvc}, policy, auditLog, eng, now),
		probeStatus: probeStatus{engine: eng, icmp: probeHealth, breakers: breakers},
		health: health{ready: []func(context.Context) error{
			pool.Ping,
			func(ctx context.Context) error { return checks.Ready(ctx, pool, now()) },
		}},
	}
	web, err := webui.New(cfg.WebDir)
	if err != nil {
		return nil, err
	}
	if !web.Included() {
		logger.Info("web client not included in this build; serving the API only", "hint", "make web")
	}
	return &app{handler: routes(srv, web, authMod.Service, logger, reg), maintenance: runner, engine: eng, health: probeHealth}, nil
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

// routes mounts the generated router and the web client (every path the
// API does not own, ADR 0009) behind the middleware chain
// (request id -> recover -> logging -> security headers -> client ip -> auth
// -> metrics). Metrics is innermost so it sees the route pattern the mux sets.
func routes(si gen.ServerInterface, web http.Handler, tokens httpserver.TokenAuthenticator, logger *slog.Logger, reg *metrics.Registry) http.Handler {
	base := http.NewServeMux()
	base.Handle("/", web)
	// Unknown API paths stay problem+json 404s; they never fall back to the client.
	base.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "route.not_found", "No such API endpoint.", nil)
	})
	mux := gen.HandlerWithOptions(si, gen.StdHTTPServerOptions{BaseRouter: base, ErrorHandlerFunc: httpserver.ParamError})
	return httpserver.Chain(mux,
		httpserver.RequestID,
		httpserver.Recover,
		httpserver.Logging(logger),
		httpserver.SecurityHeaders,
		httpserver.ClientIP,
		httpserver.Authenticate(tokens),
		httpserver.Metrics(reg),
	)
}

// holder identifies this process in engine_lease: host and pid.
func holder() string {
	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}
