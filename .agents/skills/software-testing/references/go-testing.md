# Go testing patterns

## Fake clock
```go
type Clock interface{ Now() time.Time }

type FakeClock struct{ t time.Time }

func (c *FakeClock) Now() time.Time          { return c.t }
func (c *FakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }
```

## Fake prober for scheduler/state tests
```go
type fakeProber struct{ results []Result; i int }

func (f *fakeProber) Probe(ctx context.Context, c Check) Result {
	r := f.results[f.i]
	f.i++
	return r
}
```

## Local TCP listener (no real network)
```go
func TestProbeTCPOpenPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	res := probeTCP(context.Background(), ln.Addr().String(), time.Second)
	if res.Outcome != OutcomeOK {
		t.Fatalf("got %+v", res)
	}
}
```
Closed-port case: listen, grab the address, close the listener, then probe. Timeout case: probe a non-routable address only if CI allows it; otherwise unit-test `classify` with synthetic errors.

## Waiting without sleep
```go
select {
case got := <-events:
	// assert
case <-time.After(2 * time.Second):
	t.Fatal("timed out waiting for event")
}
```

## Integration tests (tagged)
`//go:build integration` at the top; helper `newTestDB(t)` creates a fresh schema/database, applies migrations, registers `t.Cleanup` to drop it. Run: `go test -tags=integration ./...` behind `make test-integration`.

## Commands
`go test ./...` (fast), `go test -race -shuffle=on ./...` (CI), `go test -tags=integration ./...`, `go test -run TestName ./internal/pkg` (focus), `go test -bench=. -run=^$ ./internal/pkg`.
