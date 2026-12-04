// Package config parses and validates the server configuration from the
// environment once at startup.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Environments.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

const minSecretBytes = 32

// Monitor Engine pool bounds (ADR 0018).
const (
	defaultEngineWorkers = 256
	minEngineWorkers     = 16
	maxEngineWorkers     = 2048
)

// MetricsOff disables the metrics listener (GOOPS_METRICS_ADDR=off).
const MetricsOff = "off"

// Config is the validated server configuration.
type Config struct {
	DatabaseURL string
	JWTSecret   []byte
	Addr        string
	Environment string
	// MetricsAddr is the separate listener for /metrics (ADR 0015), or
	// MetricsOff. It never shares the API port.
	MetricsAddr string
	// EngineWorkers is the Monitor Engine probe pool size (ADR 0018), 16..2048.
	EngineWorkers int
	// DNSCanaries and ICMPCanaries feed the probe breakers (ADR 0019);
	// empty lists fall back to evidence from results.
	DNSCanaries  []string
	ICMPCanaries []netip.Addr
	// WebDir serves the web client from disk instead of the embedded build
	// (GOOPS_WEB_DIR, for development; ADR 0009).
	WebDir string
}

// SecureCookies reports whether cookies must carry the Secure flag.
func (c Config) SecureCookies() bool { return c.Environment != EnvDevelopment }

// Load reads the configuration through getenv (os.Getenv in main) and fails
// with every problem listed at once. Secret values never appear in errors.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL: getenv("DATABASE_URL"),
		JWTSecret:   []byte(getenv("JWT_SECRET")),
		Addr:        getenv("GOOPS_ADDR"),
		Environment: getenv("GOOPS_ENV"),
		MetricsAddr: getenv("GOOPS_METRICS_ADDR"),
		WebDir:      getenv("GOOPS_WEB_DIR"),
	}
	if cfg.Environment == "" {
		cfg.Environment = EnvDevelopment
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:8080"
	}
	if cfg.MetricsAddr == "" {
		cfg.MetricsAddr = "127.0.0.1:8081"
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.Environment != EnvDevelopment && cfg.Environment != EnvProduction {
		errs = append(errs, fmt.Errorf("GOOPS_ENV must be %q or %q", EnvDevelopment, EnvProduction))
	}
	switch {
	case len(cfg.JWTSecret) < minSecretBytes:
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretBytes))
	case cfg.Environment == EnvProduction && strings.Contains(string(cfg.JWTSecret), "change-me"):
		errs = append(errs, errors.New("JWT_SECRET still holds the .env.example placeholder"))
	}
	cfg.EngineWorkers = defaultEngineWorkers
	if v := getenv("GOOPS_ENGINE_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minEngineWorkers || n > maxEngineWorkers {
			errs = append(errs, fmt.Errorf("GOOPS_ENGINE_WORKERS must be an integer between %d and %d", minEngineWorkers, maxEngineWorkers))
		}
		cfg.EngineWorkers = n
	}
	cfg.DNSCanaries = list(getenv("GOOPS_PROBE_DNS_CANARIES"))
	for _, s := range list(getenv("GOOPS_PROBE_ICMP_CANARIES")) {
		addr, err := netip.ParseAddr(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("GOOPS_PROBE_ICMP_CANARIES: %q is not an IP address", s))
			continue
		}
		cfg.ICMPCanaries = append(cfg.ICMPCanaries, addr.Unmap())
	}
	if cfg.MetricsAddr != MetricsOff {
		if err := validListenAddr(cfg.MetricsAddr); err != nil {
			errs = append(errs, fmt.Errorf("GOOPS_METRICS_ADDR must be host:port or %q: %w", MetricsOff, err))
		} else if cfg.MetricsAddr == cfg.Addr {
			errs = append(errs, errors.New("GOOPS_METRICS_ADDR must differ from GOOPS_ADDR"))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// validListenAddr accepts host:port with a numeric port in 1..65535.
func validListenAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid port %q", port)
	}
	return nil
}

// list splits a comma-separated value, dropping empty items and spaces.
func list(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
