package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

func TestServe_StopsAllOnCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, []namedServer{
			{"a", httpserver.New("127.0.0.1:0", http.NotFoundHandler())},
			{"b", httpserver.New("127.0.0.1:0", http.NotFoundHandler())},
		})
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve() = %v, want nil after cancel", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve() did not return after cancel")
	}
}

func TestServe_OneFailureStopsTheOthers(t *testing.T) {
	t.Parallel()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	done := make(chan error, 1)
	go func() {
		done <- serve(context.Background(), []namedServer{
			{"api", httpserver.New("127.0.0.1:0", http.NotFoundHandler())},
			{"metrics", httpserver.New(busy.Addr().String(), http.NotFoundHandler())},
		})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("serve() = nil, want the listen error of the metrics server")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve() did not return after a server failed")
	}
}

func TestMetricsMux_ServesOnlyMetrics(t *testing.T) {
	t.Parallel()
	h := metricsMux(metrics.New("test"))
	for path, want := range map[string]int{"/metrics": 200, "/": 404, "/api/v1/devices": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}
