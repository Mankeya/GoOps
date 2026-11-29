// Package config parses and validates the server configuration from the
// environment once at startup.
package config

import (
	"errors"
	"fmt"
	"strings"
)

// Environments.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

const minSecretBytes = 32

// Config is the validated server configuration.
type Config struct {
	DatabaseURL string
	JWTSecret   []byte
	Addr        string
	Environment string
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
	}
	if cfg.Environment == "" {
		cfg.Environment = EnvDevelopment
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:8080"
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
	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}
