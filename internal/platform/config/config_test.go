package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// goodSecret is 32 bytes long; built at runtime so secret scanners do not flag it.
var goodSecret = strings.Repeat("s", 32)

func TestLoad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		vars    map[string]string
		wantErr string
	}{
		{"defaults", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret}, ""},
		{"missing db", map[string]string{"JWT_SECRET": goodSecret}, "DATABASE_URL is required"},
		{"short secret", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": "short"}, "at least 32 bytes"},
		{"bad env", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret, "GOOPS_ENV": "staging"}, "GOOPS_ENV"},
		{"bad metrics addr", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret, "GOOPS_METRICS_ADDR": "8081"}, "GOOPS_METRICS_ADDR"},
		{"bad metrics port", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret, "GOOPS_METRICS_ADDR": "127.0.0.1:http"}, "GOOPS_METRICS_ADDR"},
		{"metrics on api port", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret, "GOOPS_METRICS_ADDR": "127.0.0.1:8080"}, "must differ"},
		{"placeholder in production", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": "change-me-change-me-change-me-change-me", "GOOPS_ENV": "production"}, "placeholder"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := Load(env(tc.vars))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error = %v", err)
				}
				if cfg.Addr != "127.0.0.1:8080" || cfg.MetricsAddr != "127.0.0.1:8081" ||
					cfg.Environment != EnvDevelopment || cfg.SecureCookies() {
					t.Fatalf("unexpected defaults: %+v", cfg)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load() error = %v, want containing %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), tc.vars["JWT_SECRET"]) && tc.vars["JWT_SECRET"] != "" {
				t.Fatal("error message leaks the secret")
			}
		})
	}
}

func TestLoad_MetricsOff(t *testing.T) {
	t.Parallel()
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret, "GOOPS_METRICS_ADDR": "off"}))
	if err != nil || cfg.MetricsAddr != MetricsOff {
		t.Fatalf("Load() = %q, %v; want metrics off", cfg.MetricsAddr, err)
	}
}
