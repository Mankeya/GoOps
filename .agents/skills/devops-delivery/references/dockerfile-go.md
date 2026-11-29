# Dockerfile (Go service/agent), multi-stage

```dockerfile
# syntax=docker/dockerfile:1
FROM golang:1.xx AS build            # pin the exact version from go.mod
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/app ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app"]
```
- Replace `1.xx` and the distroless tag with current pinned versions; prefer digests in production.
- Distroless has no shell, so compose health checks call a built-in `app healthcheck` subcommand or an external probe.
- Compose hardening for a service: `read_only: true`, `cap_drop: [ALL]`, `security_opt: ["no-new-privileges:true"]`, `tmpfs` for scratch dirs.
- ICMP service: add `cap_add: [NET_RAW]` (or the `ping_group_range` sysctl for non-root) on that service only.

## Compose health pattern
```yaml
services:
  db:
    image: postgres:17            # pin the major version chosen in the profile
    environment:
      POSTGRES_PASSWORD_FILE: /run/secrets/db_password
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U app -d app"]
      interval: 5s
      timeout: 3s
      retries: 10
    volumes: [db_data:/var/lib/postgresql/data]
  server:
    build: .
    depends_on:
      db:
        condition: service_healthy
volumes:
  db_data:
```
