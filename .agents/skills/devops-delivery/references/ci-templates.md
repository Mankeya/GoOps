# CI skeletons (verify action versions in the Marketplace; pin third-party actions to SHAs)

## ci.yml
```yaml
name: ci
on:
  pull_request:
  push:
    branches: [main]
permissions:
  contents: read
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
jobs:
  go:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:17
        env: { POSTGRES_PASSWORD: ci, POSTGRES_DB: app }
        ports: ["5432:5432"]
        options: >-
          --health-cmd "pg_isready -U postgres" --health-interval 5s
          --health-timeout 3s --health-retries 10
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version-file: go.mod }
      - run: go vet ./...
      - run: go test -race -shuffle=on ./...
      - run: go test -tags=integration ./...
        env: { DATABASE_URL: postgres://postgres:ci@localhost:5432/app?sslmode=disable }
      - run: go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...
  flutter:
    runs-on: ubuntu-latest
    defaults: { run: { working-directory: client } }
    steps:
      - uses: actions/checkout@v4
      - uses: subosito/flutter-action@v2    # pin to SHA
        with: { channel: stable, cache: true }
      - run: flutter pub get
      - run: dart format --set-exit-if-changed .
      - run: flutter analyze
      - run: flutter test
```
Add: golangci-lint action, API contract check, secret scan (e.g. gitleaks), path filters per component.

## release.yml (tag-driven)
```yaml
name: release
on:
  push:
    tags: ["v*"]
permissions:
  contents: write      # only this workflow publishes releases
jobs:
  binaries:
    runs-on: ubuntu-latest
    strategy:
      matrix:
        include:
          - { goos: linux,   goarch: amd64 }
          - { goos: linux,   goarch: arm64 }
          - { goos: windows, goarch: amd64 }
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version-file: go.mod }
      - run: |
          ext=""; [ "${{ matrix.goos }}" = windows ] && ext=".exe"
          CGO_ENABLED=0 GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }} \
            go build -trimpath -ldflags "-s -w -X main.version=${GITHUB_REF_NAME}" \
            -o dist/agent-${{ matrix.goos }}-${{ matrix.goarch }}$ext ./cmd/agent
      - run: cd dist && sha256sum * > checksums-${{ matrix.goos }}-${{ matrix.goarch }}.txt
      - uses: actions/upload-artifact@v4
        with: { name: dist-${{ matrix.goos }}-${{ matrix.goarch }}, path: dist/* }
```
A final job downloads artifacts and creates the GitHub Release. Flutter desktop: build Windows on `windows-latest`, Linux on `ubuntu-latest`; Android: build signed AAB/APK with keystore from environment secrets.
