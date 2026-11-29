# Examples (GoOps) - replace this file in other projects

- Layout proposal: root `go.mod`, `cmd/goops-server`, `cmd/goops-agent`, `internal/{devices,checks,incidents,agents,auth,sla}`, `internal/platform/{config,logging,db,httpserver,clock}`. One module keeps agent and server wire types shared without duplication.
- Monitor Engine = `internal/engine`: scheduler -> bounded probe pool -> result sink (batched writes) -> state evaluator. Started from `cmd/goops-server` inside the same errgroup as the HTTP server.
- Agent: collectors for CPU, memory, disk, OS info, services; outbound-only sender with bounded queue; `internal/agentcore` imports no database packages.
- Make targets: `make check` (fmt, vet, lint, test -race), `make build-agent` (cross-compile matrix).
