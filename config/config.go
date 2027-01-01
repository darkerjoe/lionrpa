// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: config/config
// +----------------------------------------------------------------------
// Package config loads and validates the non-secret RPA runtime configuration
// file. Environment variables are reserved for sensitive values such as keys,
// passwords, tokens or cookies.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/darkerjoe/lionrpa/netutil"
)

// Duration is a JSON-friendly Go duration string such as "30s" or "6h".
type Duration time.Duration

// UnmarshalJSON parses a Go duration string.
func (d *Duration) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("config: duration must be a string: %w", err)
	}
	if raw == "" {
		return errors.New("config: duration must not be empty")
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("config: invalid duration %q: %w", raw, err)
	}
	*d = Duration(parsed)
	return nil
}

// MarshalJSON renders the duration as a Go duration string.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// Std returns the standard-library duration.
func (d Duration) Std() time.Duration {
	return time.Duration(d)
}

// File is the RPA runtime configuration. It contains no credentials.
type File struct {
	Account       AccountConfig       `json:"account"`
	Browser       BrowserConfig       `json:"browser"`
	Keeper        KeeperConfig        `json:"keeper"`
	API           APIConfig           `json:"api"`
	Tasks         TasksConfig         `json:"tasks"`
	Worker        WorkerConfig        `json:"worker"`
	Datasets      DatasetsConfig      `json:"datasets"`
	Notifications NotificationsConfig `json:"notifications"`
}

// NotificationsConfig selects the webhook URL and HMAC secret environment
// variables. Empty fields disable notifications.
type NotificationsConfig struct {
	WebhookURLEnv    string `json:"webhook_url_env"`
	WebhookSecretEnv string `json:"webhook_secret_env"`
}

// DatasetsConfig selects the canonical dataset store.
type DatasetsConfig struct {
	StoreRoot string `json:"store_root"`
}

// TasksConfig selects the persistent task queue store.
type TasksConfig struct {
	StoreRoot string `json:"store_root"`
}

// WorkerConfig configures the generic task worker loop.
type WorkerConfig struct {
	ID           string   `json:"id"`
	Lease        Duration `json:"lease"`
	PollInterval Duration `json:"poll_interval"`
	RetryBackoff Duration `json:"retry_backoff"`
}

// APIConsumerConfig maps one service consumer to one or more token
// environment variables. TokenEnv is the legacy single-token field; TokenEnvs
// allows overlapping old/new tokens during rotation.
type APIConsumerConfig struct {
	ID        string   `json:"id"`
	TokenEnv  string   `json:"token_env"`
	TokenEnvs []string `json:"token_envs,omitempty"`
}

// TokenEnvNames returns the configured environment variable names.
func (c APIConsumerConfig) TokenEnvNames() []string {
	names := make([]string, 0, len(c.TokenEnvs)+1)
	seen := make(map[string]bool)
	add := func(raw string) {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		names = append(names, name)
	}
	add(c.TokenEnv)
	for _, env := range c.TokenEnvs {
		add(env)
	}
	return names
}

// APIConfig configures the optional account/task HTTP API listener.
// ConsumerID is the legacy single-consumer scope paired with RPA_API_TOKEN.
// Consumers enables multiple service credentials; each token is read from its
// configured environment variable.
type APIConfig struct {
	Listen             string              `json:"listen"`
	DatasetListen      string              `json:"dataset_listen"`
	ConsumerID         string              `json:"consumer_id"`
	Consumers          []APIConsumerConfig `json:"consumers"`
	AuditPath          string              `json:"audit_path"`
	RateLimitPerMinute int                 `json:"rate_limit_per_minute"`
	TrustedProxies     []string            `json:"trusted_proxies"`
}

// AccountConfig selects the persistent account metadata store and the
// cross-process Profile lock lease. Zero durations use the locker defaults.
type AccountConfig struct {
	StoreRoot     string   `json:"store_root"`
	LockLease     Duration `json:"lock_lease"`
	LockHeartbeat Duration `json:"lock_heartbeat"`
}

// BrowserConfig mirrors the browser manager settings needed by the Web
// channel. The browser package remains independent from the core module.
type BrowserConfig struct {
	ExecutablePath      string   `json:"executable_path"`
	AutoDownloadBrowser bool     `json:"auto_download_browser"`
	UserDataRoot        string   `json:"user_data_root"`
	Headless            bool     `json:"headless"`
	NoSandbox           bool     `json:"no_sandbox"`
	MaxWorkers          int      `json:"max_workers"`
	IdleTimeout         Duration `json:"idle_timeout"`
	HealthCheckInterval Duration `json:"health_check_interval"`
	PagePoolSize        int      `json:"page_pool_size"`
}

// KeeperConfig configures the periodic account health checker.
type KeeperConfig struct {
	Workflow   string   `json:"workflow"`
	Interval   Duration `json:"interval"`
	MaxJitter  Duration `json:"max_jitter"`
	MaxBackoff Duration `json:"max_backoff"`
	AlertAfter int      `json:"alert_after"`
}

// LoadFile reads, parses and validates a RPA runtime configuration file.
func LoadFile(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("config: read %s: %w", path, err)
	}
	cfg, err := Load(data)
	if err != nil {
		return File{}, fmt.Errorf("config: %s: %w", path, err)
	}
	return cfg, nil
}

// Load parses and validates a RPA runtime configuration document.
func Load(data []byte) (File, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var cfg File
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return File{}, fmt.Errorf("decode: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return File{}, errors.New("decode: unexpected trailing JSON value")
		}
		return File{}, fmt.Errorf("decode trailing JSON: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return File{}, err
	}
	return cfg, nil
}

// Validate checks required paths and timeouts.
func (c File) Validate() error {
	if c.Account.StoreRoot == "" {
		return errors.New("config: account.store_root is required")
	}
	if c.Account.LockLease < 0 || c.Account.LockHeartbeat < 0 {
		return errors.New("config: account lock durations must not be negative")
	}
	if c.Account.LockLease > 0 && c.Account.LockHeartbeat >= c.Account.LockLease {
		return errors.New("config: account.lock_heartbeat must be shorter than account.lock_lease")
	}
	if c.Browser.UserDataRoot == "" {
		return errors.New("config: browser.user_data_root is required")
	}
	if c.Browser.MaxWorkers < 0 {
		return errors.New("config: browser.max_workers must not be negative")
	}
	if c.Browser.PagePoolSize < 0 {
		return errors.New("config: browser.page_pool_size must not be negative")
	}
	if c.Browser.IdleTimeout < 0 {
		return errors.New("config: browser.idle_timeout must not be negative")
	}
	if c.Browser.HealthCheckInterval < 0 {
		return errors.New("config: browser.health_check_interval must not be negative")
	}
	if c.Keeper.MaxJitter < 0 {
		return errors.New("config: keeper.max_jitter must not be negative")
	}
	if c.Keeper.MaxBackoff < 0 {
		return errors.New("config: keeper.max_backoff must not be negative")
	}
	if c.Keeper.AlertAfter < 0 {
		return errors.New("config: keeper.alert_after must not be negative")
	}
	if c.Keeper.Workflow != "" && c.Keeper.Interval <= 0 {
		return errors.New("config: keeper.interval must be positive when keeper.workflow is set")
	}
	if c.Keeper.Workflow == "" && (c.Keeper.Interval > 0 || c.Keeper.MaxJitter > 0 || c.Keeper.MaxBackoff > 0 || c.Keeper.AlertAfter > 0) {
		return errors.New("config: keeper.workflow is required when keeper timing or alerts are configured")
	}
	if len(c.API.Consumers) == 0 {
		if (c.API.Listen == "") != (c.API.ConsumerID == "") {
			return errors.New("config: api.listen and api.consumer_id must be configured together")
		}
	} else {
		if c.API.Listen == "" {
			return errors.New("config: api.listen is required when api.consumers is configured")
		}
		if c.API.ConsumerID != "" {
			return errors.New("config: api.consumer_id cannot be combined with api.consumers")
		}
		seen := make(map[string]bool, len(c.API.Consumers))
		for _, consumer := range c.API.Consumers {
			if strings.TrimSpace(consumer.ID) == "" {
				return errors.New("config: each api consumer requires id")
			}
			for _, envName := range consumer.TokenEnvs {
				if strings.TrimSpace(envName) == "" {
					return errors.New("config: api consumer token_envs must not contain empty entries")
				}
			}
			if len(consumer.TokenEnvNames()) == 0 {
				return errors.New("config: each api consumer requires token_env or token_envs")
			}
			if seen[consumer.ID] {
				return errors.New("config: duplicate api consumer id")
			}
			seen[consumer.ID] = true
		}
	}
	if c.API.RateLimitPerMinute < 0 {
		return errors.New("config: api.rate_limit_per_minute must not be negative")
	}
	if _, err := netutil.ParseTrustedProxies(c.API.TrustedProxies); err != nil {
		return fmt.Errorf("config: api.trusted_proxies: %w", err)
	}
	if c.Worker.Lease < 0 || c.Worker.PollInterval < 0 || c.Worker.RetryBackoff < 0 {
		return errors.New("config: worker durations must not be negative")
	}
	urlEnv := strings.TrimSpace(c.Notifications.WebhookURLEnv)
	secretEnv := strings.TrimSpace(c.Notifications.WebhookSecretEnv)
	if (urlEnv == "") != (secretEnv == "") {
		return errors.New("config: notifications.webhook_url_env and notifications.webhook_secret_env must be configured together")
	}
	return nil
}
