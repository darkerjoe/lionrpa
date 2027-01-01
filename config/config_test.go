// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: config/config_test
// +----------------------------------------------------------------------
package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/config"
)

const validJSON = `{
  "account": {
    "store_root": "C:\\rpa-data",
    "lock_lease": "2m",
    "lock_heartbeat": "20s"
  },
  "browser": {
    "executable_path": "C:\\Chrome\\chrome.exe",
    "auto_download_browser": false,
    "user_data_root": "C:\\rpa-data\\browser",
    "headless": true,
    "no_sandbox": true,
    "max_workers": 1,
    "idle_timeout": "30s",
    "health_check_interval": "30s",
    "page_pool_size": 2
  },
  "keeper": {
    "workflow": "wechat.videos.login",
    "interval": "6h",
    "max_jitter": "30m",
    "max_backoff": "24h",
    "alert_after": 3
  },
  "api": {
    "listen": "127.0.0.1:8090",
    "consumer_id": "example-consumer",
    "audit_path": "C:\\rpa-data\\audit\\api.jsonl",
    "rate_limit_per_minute": 120
  },
  "tasks": {
    "store_root": "C:\\rpa-data"
  },
  "worker": {
    "id": "worker-1",
    "lease": "5m",
    "poll_interval": "2s",
    "retry_backoff": "30s"
  }
}`

func TestLoadValidConfig(t *testing.T) {
	cfg, err := config.Load([]byte(validJSON))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Account.StoreRoot != `C:\rpa-data` || cfg.Account.LockLease.Std() != 2*time.Minute ||
		cfg.Account.LockHeartbeat.Std() != 20*time.Second || cfg.Browser.MaxWorkers != 1 || cfg.Browser.IdleTimeout.Std() != 30*time.Second {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg.Keeper.Interval.Std() != 6*time.Hour || cfg.Keeper.MaxJitter.Std() != 30*time.Minute ||
		cfg.Keeper.MaxBackoff.Std() != 24*time.Hour || cfg.Keeper.AlertAfter != 3 {
		t.Fatalf("keeper = %+v", cfg.Keeper)
	}
	if cfg.API.Listen != "127.0.0.1:8090" || cfg.API.ConsumerID != "example-consumer" ||
		cfg.API.AuditPath != `C:\rpa-data\audit\api.jsonl` || cfg.API.RateLimitPerMinute != 120 {
		t.Fatalf("api = %+v", cfg.API)
	}
	if cfg.Tasks.StoreRoot != `C:\rpa-data` || cfg.Worker.ID != "worker-1" ||
		cfg.Worker.Lease.Std() != 5*time.Minute || cfg.Worker.PollInterval.Std() != 2*time.Second ||
		cfg.Worker.RetryBackoff.Std() != 30*time.Second {
		t.Fatalf("tasks/worker = %+v %+v", cfg.Tasks, cfg.Worker)
	}
	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(validJSON)...)
	if _, err := config.Load(withBOM); err != nil {
		t.Fatalf("Load with UTF-8 BOM: %v", err)
	}
}

func TestLoadFileAndExample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rpa.json")
	if err := os.WriteFile(path, []byte(validJSON), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if cfg, err := config.LoadFile(path); err != nil || cfg.Account.StoreRoot == "" {
		t.Fatalf("LoadFile = %+v, %v", cfg, err)
	}
	example, err := os.ReadFile(filepath.Join("..", "configs", "rpa.example.json"))
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	if _, err := config.Load(example); err != nil {
		t.Fatalf("example config is invalid: %v", err)
	}
}

func TestProductionDeploymentExample(t *testing.T) {
	example, err := os.ReadFile(filepath.Join("..", "deploy", "config", "rpa.production.example.json"))
	if err != nil {
		t.Fatalf("read production example: %v", err)
	}
	if _, err := config.Load(example); err != nil {
		t.Fatalf("production example is invalid: %v", err)
	}
}

func TestLoadMultiConsumerAPIConfig(t *testing.T) {
	body := `{
  "account": {"store_root": "C:\\rpa-data"},
  "browser": {"user_data_root": "C:\\rpa-data\\browser"},
  "api": {
    "listen": "127.0.0.1:8090",
    "consumers": [
      {"id": "consumer-a", "token_env": "RPA_TOKEN_A"},
      {"id": "consumer-b", "token_env": "RPA_TOKEN_B"}
    ],
    "audit_path": "C:\\rpa-data\\audit\\api.jsonl",
    "rate_limit_per_minute": 30
  }
}`
	cfg, err := config.Load([]byte(body))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.API.Consumers) != 2 || cfg.API.Consumers[1].TokenEnv != "RPA_TOKEN_B" ||
		cfg.API.RateLimitPerMinute != 30 || cfg.API.ConsumerID != "" {
		t.Fatalf("api = %+v", cfg.API)
	}
}

func TestAPIConsumerTokenEnvsAndTrustedProxies(t *testing.T) {
	body := `{
  "account": {"store_root": "C:\\rpa-data"},
  "browser": {"user_data_root": "C:\\rpa-data\\browser"},
  "api": {
    "listen": "127.0.0.1:8090",
    "consumers": [
      {"id": "example-consumer", "token_envs": ["API_TOKEN_OLD", "API_TOKEN_NEW"]}
    ],
    "trusted_proxies": ["127.0.0.1/32", "::1/128"]
  }
}`
	cfg, err := config.Load([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	names := cfg.API.Consumers[0].TokenEnvNames()
	if len(names) != 2 || names[0] != "API_TOKEN_OLD" || names[1] != "API_TOKEN_NEW" {
		t.Fatalf("token envs = %#v", names)
	}
	if len(cfg.API.TrustedProxies) != 2 {
		t.Fatalf("trusted proxies = %#v", cfg.API.TrustedProxies)
	}
	badToken := strings.Replace(body, `"API_TOKEN_NEW"`, `""`, 1)
	if _, err := config.Load([]byte(badToken)); err == nil {
		t.Fatal("empty token_envs entry accepted")
	}
	badProxy := strings.Replace(body, `"127.0.0.1/32"`, `"not-a-cidr"`, 1)
	if _, err := config.Load([]byte(badProxy)); err == nil {
		t.Fatal("invalid trusted proxy accepted")
	}
}

func TestNotificationsConfig(t *testing.T) {
	body := `{
  "account": {"store_root": "C:\\rpa-data"},
  "browser": {"user_data_root": "C:\\rpa-data\\browser"},
  "notifications": {
    "webhook_url_env": "LIONRPA_WEBHOOK_URL",
    "webhook_secret_env": "LIONRPA_WEBHOOK_SECRET"
  }
}`
	cfg, err := config.Load([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Notifications.WebhookURLEnv != "LIONRPA_WEBHOOK_URL" || cfg.Notifications.WebhookSecretEnv != "LIONRPA_WEBHOOK_SECRET" {
		t.Fatalf("notifications = %+v", cfg.Notifications)
	}
	bad := strings.Replace(body, `"webhook_secret_env": "LIONRPA_WEBHOOK_SECRET"`, `"webhook_secret_env": ""`, 1)
	if _, err := config.Load([]byte(bad)); err == nil {
		t.Fatal("partial notification configuration accepted")
	}
}

func TestLoadRejectsInvalidConfig(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"unknown field", `{"account":{"store_root":"x"},"browser":{"user_data_root":"y"},"extra":1}`},
		{"invalid duration", strings.Replace(validJSON, `"idle_timeout": "30s"`, `"idle_timeout": "bad"`, 1)},
		{"missing account root", strings.Replace(validJSON, `"store_root": "C:\\rpa-data"`, `"store_root": ""`, 1)},
		{"missing user data root", strings.Replace(validJSON, `"user_data_root": "C:\\rpa-data\\browser"`, `"user_data_root": ""`, 1)},
		{"negative workers", strings.Replace(validJSON, `"max_workers": 1`, `"max_workers": -1`, 1)},
		{"invalid lock heartbeat", strings.Replace(validJSON, `"lock_heartbeat": "20s"`, `"lock_heartbeat": "2m"`, 1)},
		{"negative lock lease", strings.Replace(validJSON, `"lock_lease": "2m"`, `"lock_lease": "-1s"`, 1)},
		{"keeper without interval", strings.Replace(validJSON, `"interval": "6h"`, `"interval": "0s"`, 1)},
		{"keeper timing without workflow", strings.Replace(validJSON, `"workflow": "wechat.videos.login"`, `"workflow": ""`, 1)},
		{"negative max backoff", strings.Replace(validJSON, `"max_backoff": "24h"`, `"max_backoff": "-1s"`, 1)},
		{"negative alert after", strings.Replace(validJSON, `"alert_after": 3`, `"alert_after": -1`, 1)},
		{"api incomplete", strings.Replace(validJSON, `"consumer_id": "example-consumer"`, `"consumer_id": ""`, 1)},
		{"negative api rate", strings.Replace(validJSON, `"rate_limit_per_minute": 120`, `"rate_limit_per_minute": -1`, 1)},
		{"duplicate consumers", `{"account":{"store_root":"x"},"browser":{"user_data_root":"y"},"api":{"listen":"127.0.0.1:1","consumers":[{"id":"a","token_env":"A"},{"id":"a","token_env":"B"}]}}`},
		{"consumers without listen", `{"account":{"store_root":"x"},"browser":{"user_data_root":"y"},"api":{"consumers":[{"id":"a","token_env":"A"}]}}`},
		{"consumers with consumer_id", strings.Replace(validJSON, `"consumer_id": "example-consumer",`, `"consumer_id": "example-consumer", "consumers":[{"id":"a","token_env":"A"}],`, 1)},
		{"negative worker lease", strings.Replace(validJSON, `"lease": "5m"`, `"lease": "-1s"`, 1)},
		{"negative worker poll", strings.Replace(validJSON, `"poll_interval": "2s"`, `"poll_interval": "-1s"`, 1)},
		{"trailing value", validJSON + `{}`},
	}
	for _, tc := range cases {
		if _, err := config.Load([]byte(tc.body)); err == nil {
			t.Fatalf("%s: Load succeeded", tc.name)
		}
	}

	if _, err := config.LoadFile(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("LoadFile missing succeeded")
	}
	var zero config.Duration
	if err := zero.UnmarshalJSON([]byte(`123`)); err == nil {
		t.Fatal("numeric duration accepted")
	}
	if err := zero.UnmarshalJSON([]byte(`""`)); err == nil {
		t.Fatal("empty duration accepted")
	}
}
