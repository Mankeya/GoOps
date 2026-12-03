// Command goops-server runs the GoOps API, the Monitor Engine and the
// maintenance tasks (and later the Agent Gateway) in one process (ADR 0003).
//
// Usage:
//
//	goops-server          serve the API
//	goops-server migrate  apply database migrations and exit
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/config"
	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/metrics"
	"github.com/Mankeya/goops/internal/platform/version"
)

const (
	shutdownTimeout = 10 * time.Second
	// maintenanceTick is how often the maintenance runner looks for due tasks.
	maintenanceTick = 30 * time.Second
)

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

	reg := metrics.New(version.Version)
	reg.RegisterPool(pool)
	a, err := newApp(pool, cfg, logger, reg, time.Now)
	if err != nil {
		return err
	}
	// Partitions must exist before results are written (ADR 0008). A failure
	// is logged, /readyz reports it, and the hourly run retries.
	if err := a.maintenance.RunNow(ctx, checks.TaskPartitions); err != nil {
		logger.Error("initial partition creation failed", "error", err)
	}

	servers := []namedServer{{"api", httpserver.New(cfg.Addr, a.handler)}}
	if cfg.MetricsAddr != config.MetricsOff {
		servers = append(servers, namedServer{"metrics", httpserver.New(cfg.MetricsAddr, metricsMux(reg))})
	}
	logger.Info("goops-server starting", "addr", cfg.Addr, "metrics_addr", cfg.MetricsAddr,
		"version", version.Version, "env", cfg.Environment)

	bg, cancelBg := context.WithCancel(ctx)
	var wg sync.WaitGroup
	ticker := time.NewTicker(maintenanceTick)
	defer ticker.Stop()
	wg.Go(func() { a.maintenance.Run(bg, ticker.C) })
	wg.Go(func() { a.health.Run(bg) })
	wg.Go(func() { a.engine.Run(bg) })

	err = serve(ctx, servers)
	cancelBg()
	wg.Wait()
	if err != nil {
		return err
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
