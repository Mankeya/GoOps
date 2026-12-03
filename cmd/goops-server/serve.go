package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mankeya/goops/internal/platform/metrics"
)

// metricsMux serves only GET /metrics; everything else is 404.
func metricsMux(reg *metrics.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", reg.Handler())
	return mux
}

// namedServer is an HTTP server with a name for errors and logs.
type namedServer struct {
	name string
	srv  *http.Server
}

// serve runs every server until ctx is cancelled or one of them fails, then
// shuts all of them down within shutdownTimeout.
func serve(ctx context.Context, servers []namedServer) error {
	errc := make(chan error, len(servers))
	for _, s := range servers {
		go func() {
			if err := s.srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				errc <- fmt.Errorf("%s server: %w", s.name, err)
				return
			}
			errc <- nil
		}()
	}
	var first error
	pending := len(servers)
	select {
	case first = <-errc:
		pending--
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	errs := []error{first}
	for _, s := range servers {
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown %s: %w", s.name, err))
		}
	}
	for range pending {
		errs = append(errs, <-errc)
	}
	return errors.Join(errs...)
}
