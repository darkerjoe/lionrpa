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
	"time"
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
	Account AccountConfig `json:"account"`
	Browser BrowserConfig `json:"browser"`
	Keeper  KeeperConfig  `json:"keeper"`
}

// AccountConfig selects the persistent account metadata store.
type AccountConfig struct {
	StoreRoot string `json:"store_root"`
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
	Workflow  string   `json:"workflow"`
	Interval  Duration `json:"interval"`
	MaxJitter Duration `json:"max_jitter"`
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
	if c.Keeper.Workflow != "" && c.Keeper.Interval <= 0 {
		return errors.New("config: keeper.interval must be positive when keeper.workflow is set")
	}
	if c.Keeper.Workflow == "" && (c.Keeper.Interval > 0 || c.Keeper.MaxJitter > 0) {
		return errors.New("config: keeper.workflow is required when keeper timing is configured")
	}
	return nil
}
