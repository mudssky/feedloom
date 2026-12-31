// Package config loads and validates FeedLoom runtime configuration from
// defaults, optional TOML files, environment variables, and *_FILE secrets.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/toml/v2"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// ErrInvalidConfig indicates a missing, conflicting, or malformed setting.
var ErrInvalidConfig = errors.New("invalid configuration")

// Config holds all runtime settings for the FeedLoom server and CLI.
type Config struct {
	ListenAddr           string        `koanf:"listen_addr"`
	DatabaseURL          string        `koanf:"database_url"`
	VaultMasterKey       string        `koanf:"vault_master_key"`
	WorkerAPIToken       string        `koanf:"worker_api_token"`
	AuthPassword         string        `koanf:"auth_password"`
	LogLevel             string        `koanf:"log_level"`
	ShutdownTimeout      time.Duration `koanf:"shutdown_timeout"`
	DiscoveryPeriod      time.Duration `koanf:"discovery_period"`
	JobPollInterval      time.Duration `koanf:"job_poll_interval"`
	JobSchedulerInterval time.Duration `koanf:"job_scheduler_interval"`
	MaxMediaBytes        int64         `koanf:"max_media_bytes"`
	Storage              StorageConfig `koanf:"storage"`
	AllowPrivateHTTP     bool          `koanf:"allow_private_http"`
}

// StorageConfig configures the gocloud.dev/blob backend (file, s3, or memory).
type StorageConfig struct {
	Driver         string `koanf:"driver"`
	LocalDir       string `koanf:"local_dir"`
	S3Endpoint     string `koanf:"s3_endpoint"`
	S3Bucket       string `koanf:"s3_bucket"`
	S3Region       string `koanf:"s3_region"`
	S3AccessKeyID  string `koanf:"s3_access_key_id"`
	S3SecretKey    string `koanf:"s3_secret_access_key"`
	S3UsePathStyle bool   `koanf:"s3_use_path_style"`
	S3KeyPrefix    string `koanf:"s3_key_prefix"`
}

// String redacts all sensitive credentials when logged or formatted.
func (c Config) String() string {
	return fmt.Sprintf("Config{listen_addr:%q storage_driver:%q log_level:%q auth_enabled:%t}",
		c.ListenAddr, c.Storage.Driver, c.LogLevel, c.AuthPassword != "")
}

// Load reads configuration in order: defaults < TOML file < FEEDLOOM_* env vars
// < *_FILE secret files. Unknown keys in the TOML file are rejected.
func Load(configPath string, getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	k := koanf.New(".")

	defaults := map[string]any{
		"listen_addr":               "127.0.0.1:8080",
		"log_level":                 "info",
		"shutdown_timeout":          "15s",
		"discovery_period":          "15s",
		"job_poll_interval":         "2s",
		"job_scheduler_interval":    "2s",
		"max_media_bytes":           int64(20 << 20),
		"storage.driver":            "file",
		"storage.local_dir":         "./data/media",
		"storage.s3_region":         "us-east-1",
		"storage.s3_use_path_style": true,
	}
	if err := k.Load(confmap.Provider(defaults, "."), nil); err != nil {
		return Config{}, fmt.Errorf("%w: load defaults: %w", ErrInvalidConfig, err)
	}

	if strings.TrimSpace(configPath) != "" {
		if err := k.Load(file.Provider(configPath), toml.Parser()); err != nil {
			return Config{}, fmt.Errorf("%w: load toml %q: %w", ErrInvalidConfig, configPath, err)
		}
	}

	if err := loadEnv(k, getenv); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := k.UnmarshalWithConf("", &cfg, koanf.UnmarshalConf{
		Tag:       "koanf",
		FlatPaths: false,
	}); err != nil {
		return Config{}, fmt.Errorf("%w: unmarshal: %w", ErrInvalidConfig, err)
	}

	if err := validateKnownKeys(k); err != nil {
		return Config{}, err
	}

	if err := resolveSecrets(&cfg, getenv); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadEnv(k *koanf.Koanf, getenv func(string) string) error {
	keys := []struct {
		suffix string
		target string
	}{
		{"LISTEN_ADDR", "listen_addr"},
		{"DATABASE_URL", "database_url"},
		{"VAULT_MASTER_KEY", "vault_master_key"},
		{"WORKER_API_TOKEN", "worker_api_token"},
		{"AUTH_PASSWORD", "auth_password"},
		{"LOG_LEVEL", "log_level"},
		{"SHUTDOWN_TIMEOUT", "shutdown_timeout"},
		{"DISCOVERY_PERIOD", "discovery_period"},
		{"JOB_POLL_INTERVAL", "job_poll_interval"},
		{"JOB_SCHEDULER_INTERVAL", "job_scheduler_interval"},
		{"MAX_MEDIA_BYTES", "max_media_bytes"},
		{"ALLOW_PRIVATE_HTTP", "allow_private_http"},
		{"STORAGE_DRIVER", "storage.driver"},
		{"STORAGE_LOCAL_DIR", "storage.local_dir"},
		{"STORAGE_S3_ENDPOINT", "storage.s3_endpoint"},
		{"STORAGE_S3_BUCKET", "storage.s3_bucket"},
		{"STORAGE_S3_REGION", "storage.s3_region"},
		{"STORAGE_S3_ACCESS_KEY_ID", "storage.s3_access_key_id"},
		{"STORAGE_S3_SECRET_ACCESS_KEY", "storage.s3_secret_access_key"},
		{"STORAGE_S3_USE_PATH_STYLE", "storage.s3_use_path_style"},
		{"STORAGE_S3_KEY_PREFIX", "storage.s3_key_prefix"},
	}

	overrides := make(map[string]any)
	for _, item := range keys {
		if val := getenv("FEEDLOOM_" + item.suffix); val != "" {
			overrides[item.target] = val
		}
	}
	if len(overrides) == 0 {
		return nil
	}
	// Use env provider only for standard normalization when needed; confmap keeps exact mapping.
	_ = env.Provider
	if err := k.Load(confmap.Provider(overrides, "."), nil); err != nil {
		return fmt.Errorf("%w: load env: %w", ErrInvalidConfig, err)
	}
	return nil
}

func resolveSecrets(cfg *Config, getenv func(string) string) error {
	secretBindings := []struct {
		envName string
		target  *string
	}{
		{"FEEDLOOM_DATABASE_URL", &cfg.DatabaseURL},
		{"FEEDLOOM_VAULT_MASTER_KEY", &cfg.VaultMasterKey},
		{"FEEDLOOM_WORKER_API_TOKEN", &cfg.WorkerAPIToken},
		{"FEEDLOOM_AUTH_PASSWORD", &cfg.AuthPassword},
		{"FEEDLOOM_STORAGE_S3_ACCESS_KEY_ID", &cfg.Storage.S3AccessKeyID},
		{"FEEDLOOM_STORAGE_S3_SECRET_ACCESS_KEY", &cfg.Storage.S3SecretKey},
	}

	for _, b := range secretBindings {
		fileVar := b.envName + "_FILE"
		filePath := strings.TrimSpace(getenv(fileVar))
		if filePath == "" {
			continue
		}
		if strings.TrimSpace(getenv(b.envName)) != "" {
			return fmt.Errorf("%w: %s and %s cannot both be set", ErrInvalidConfig, b.envName, fileVar)
		}
		raw, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("%w: read %s: %w", ErrInvalidConfig, fileVar, err)
		}
		*b.target = strings.TrimSpace(string(raw))
	}
	return nil
}

func validateKnownKeys(k *koanf.Koanf) error {
	allowed := map[string]struct{}{
		"listen_addr":                  {},
		"database_url":                 {},
		"vault_master_key":             {},
		"worker_api_token":             {},
		"auth_password":                {},
		"log_level":                    {},
		"shutdown_timeout":             {},
		"discovery_period":             {},
		"job_poll_interval":            {},
		"job_scheduler_interval":       {},
		"max_media_bytes":              {},
		"allow_private_http":           {},
		"storage.driver":               {},
		"storage.local_dir":            {},
		"storage.s3_endpoint":          {},
		"storage.s3_bucket":            {},
		"storage.s3_region":            {},
		"storage.s3_access_key_id":     {},
		"storage.s3_secret_access_key": {},
		"storage.s3_use_path_style":    {},
		"storage.s3_key_prefix":        {},
	}
	for _, key := range k.Keys() {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("%w: unknown config key %q", ErrInvalidConfig, key)
		}
	}
	return nil
}

// Validate checks required settings and bounds.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("%w: database_url is required", ErrInvalidConfig)
	}
	if strings.TrimSpace(c.VaultMasterKey) == "" {
		return fmt.Errorf("%w: vault_master_key is required", ErrInvalidConfig)
	}
	if strings.TrimSpace(c.WorkerAPIToken) == "" {
		return fmt.Errorf("%w: worker_api_token is required", ErrInvalidConfig)
	}
	if c.MaxMediaBytes <= 0 {
		return fmt.Errorf("%w: max_media_bytes must be positive", ErrInvalidConfig)
	}
	switch c.Storage.Driver {
	case "file":
		if strings.TrimSpace(c.Storage.LocalDir) == "" {
			return fmt.Errorf("%w: storage.local_dir is required for file driver", ErrInvalidConfig)
		}
	case "s3":
		if strings.TrimSpace(c.Storage.S3Bucket) == "" {
			return fmt.Errorf("%w: storage.s3_bucket is required for s3 driver", ErrInvalidConfig)
		}
	case "memory":
	default:
		return fmt.Errorf("%w: unsupported storage.driver %q", ErrInvalidConfig, c.Storage.Driver)
	}
	return nil
}
