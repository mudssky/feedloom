package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mudssky/feedloom/internal/config"
)

func TestLoadFromEnvAndSecretFile(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "vault.key")
	if err := os.WriteFile(keyFile, []byte("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"FEEDLOOM_DATABASE_URL":          "postgres://127.0.0.1:5432/feedloom?sslmode=disable",
		"FEEDLOOM_VAULT_MASTER_KEY_FILE": keyFile,
		"FEEDLOOM_WORKER_API_TOKEN":      "worker-token-test",
		"FEEDLOOM_STORAGE_DRIVER":        "memory",
	}

	cfg, err := config.Load("", func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.VaultMasterKey != "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" {
		t.Fatalf("unexpected VaultMasterKey: %q", cfg.VaultMasterKey)
	}
	if strings.Contains(cfg.String(), "worker-token-test") || strings.Contains(cfg.String(), "pass") {
		t.Fatalf("Config.String() leaked secret: %s", cfg.String())
	}
}

func TestLoadRejectsConflictingSecretEnvAndFile(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "vault.key")
	if err := os.WriteFile(keyFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"FEEDLOOM_DATABASE_URL":          "postgres://127.0.0.1:5432/db",
		"FEEDLOOM_VAULT_MASTER_KEY":      "inline",
		"FEEDLOOM_VAULT_MASTER_KEY_FILE": keyFile,
		"FEEDLOOM_WORKER_API_TOKEN":      "tok",
	}

	_, err := config.Load("", func(k string) string { return env[k] })
	if !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestLoadRejectsUnknownTomlKey(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "feedloom.toml")
	content := `
database_url = "postgres://127.0.0.1:5432/db"
vault_master_key = "k"
worker_api_token = "t"
mystery_key = "boom"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load(cfgPath, func(string) string { return "" })
	if !errors.Is(err, config.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown key, got %v", err)
	}
}
