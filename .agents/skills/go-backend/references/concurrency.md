# Concurrency patterns

## Graceful shutdown with errgroup (`golang.org/x/sync/errgroup`)
```go
func run(ctx context.Context, srv *http.Server, sched interface{ Run(context.Context) error }) error {
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	g.Go(func() error {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	})
	g.Go(func() error { return sched.Run(ctx) })
	return g.Wait()
}

// main
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

## Bounded worker pool
```go
func runPool(ctx context.Context, jobs <-chan Job, workers int, handle func(context.Context, Job)) {
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case j, ok := <-jobs:
					if !ok {
						return
					}
					handle(ctx, j) // handle applies its own per-job timeout
				}
			}
		}()
	}
	wg.Wait()
}
```

## Scheduler loop rules
- Use a ticker/timer per schedule granularity, not one goroutine sleeping per job.
- Add jitter to spread load; skip a run if the previous run of the same job is still active; per-job timeout < interval.
- Enqueue to a bounded channel; if full, count a metric and skip (backpressure is visible, not silent).
- Inject a clock interface (`Now()`, `NewTimer`) so tests advance time manually.

## Pitfalls
- Loop variable capture is fixed in Go 1.22+, but pass values explicitly if the module targets older versions (check `go.mod`).
- `time.After` in loops leaks until it fires; use `time.NewTimer` and `Stop`.
- Closing a channel twice or from the receiver panics.
- Never hold a mutex across I/O.
