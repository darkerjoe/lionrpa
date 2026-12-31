// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: notify/notify
// +----------------------------------------------------------------------
// Package notify delivers signed operational webhooks for task and account
// events. It never includes workflow input/output or credentials in a
// notification payload.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/task"
)

const (
	// Version is the notification payload version.
	Version = "lionrpa.notification/v1"

	defaultMaxAttempts = 3
	defaultBackoff     = 500 * time.Millisecond
	defaultTimeout     = 5 * time.Second
)

// Event is one operational notification. Task events populate task fields;
// account events populate account fields.
type Event struct {
	Version     string    `json:"version"`
	Event       string    `json:"event"`
	At          time.Time `json:"at"`
	ConsumerID  string    `json:"consumer_id,omitempty"`
	TaskID      string    `json:"task_id,omitempty"`
	Workflow    string    `json:"workflow,omitempty"`
	Status      string    `json:"status,omitempty"`
	Attempts    int       `json:"attempts,omitempty"`
	MaxAttempts int       `json:"max_attempts,omitempty"`
	Error       string    `json:"error,omitempty"`
	AccountID   string    `json:"account_id,omitempty"`
	Kind        string    `json:"kind,omitempty"`
	Failures    int       `json:"failures,omitempty"`
	Message     string    `json:"message,omitempty"`
}

// Options configures a webhook Notifier.
type Options struct {
	URL         string
	Secret      string
	Logger      *slog.Logger
	Client      *http.Client
	MaxAttempts int
	Backoff     time.Duration
	Timeout     time.Duration
}

// Notifier posts JSON events to an HTTP(S) endpoint.
type Notifier struct {
	url         string
	secret      []byte
	client      *http.Client
	timeout     time.Duration
	maxAttempts int
	backoff     time.Duration
	logger      *slog.Logger
}

// NewFromConfig constructs a Notifier from environment variable names. Both
// configuration fields empty means notifications are disabled.
func NewFromConfig(cfg config.NotificationsConfig, logger *slog.Logger) (*Notifier, error) {
	urlEnv := strings.TrimSpace(cfg.WebhookURLEnv)
	secretEnv := strings.TrimSpace(cfg.WebhookSecretEnv)
	if urlEnv == "" && secretEnv == "" {
		return nil, nil
	}
	if urlEnv == "" || secretEnv == "" {
		return nil, errors.New("notify: webhook_url_env and webhook_secret_env must be configured together")
	}
	webhookURL := strings.TrimSpace(os.Getenv(urlEnv))
	if webhookURL == "" {
		return nil, fmt.Errorf("notify: environment variable %s is required", urlEnv)
	}
	secret := strings.TrimSpace(os.Getenv(secretEnv))
	if secret == "" {
		return nil, fmt.Errorf("notify: environment variable %s is required", secretEnv)
	}
	return New(Options{URL: webhookURL, Secret: secret, Logger: logger})
}

// New creates a webhook Notifier.
func New(opts Options) (*Notifier, error) {
	webhookURL := strings.TrimSpace(opts.URL)
	if webhookURL == "" {
		return nil, errors.New("notify: webhook URL is required")
	}
	parsed, err := url.Parse(webhookURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("notify: webhook URL must be an absolute http(s) URL")
	}
	secret := strings.TrimSpace(opts.Secret)
	if secret == "" {
		return nil, errors.New("notify: webhook secret is required")
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = defaultMaxAttempts
	}
	if maxAttempts < 1 {
		return nil, errors.New("notify: max attempts must be positive")
	}
	backoff := opts.Backoff
	if backoff == 0 {
		backoff = defaultBackoff
	}
	if backoff < 0 {
		return nil, errors.New("notify: backoff must not be negative")
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	if timeout < 0 {
		return nil, errors.New("notify: timeout must not be negative")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{}
	}
	return &Notifier{
		url: webhookURL, secret: []byte(secret), client: client,
		timeout: timeout, maxAttempts: maxAttempts, backoff: backoff, logger: logger,
	}, nil
}

// TaskEvent builds a task.failed / task.needs_human event. Workflow input and
// output are intentionally excluded.
func TaskEvent(item task.Task) Event {
	at := time.Now().UTC()
	if item.FinishedAt != nil {
		at = item.FinishedAt.UTC()
	}
	return Event{
		Version: Version, Event: "task." + string(item.Status), At: at,
		ConsumerID: item.ConsumerID, TaskID: item.ID, Workflow: item.Workflow,
		Status: string(item.Status), Attempts: item.Attempts, MaxAttempts: item.MaxAttempts,
		Error: item.Error,
	}
}

// Notify posts one event. It retries network errors, 429, and 5xx responses;
// other 4xx responses are treated as permanent failures.
func (n *Notifier) Notify(ctx context.Context, event Event) error {
	if n == nil {
		return nil
	}
	if strings.TrimSpace(event.Event) == "" {
		return errors.New("notify: event name is required")
	}
	if event.Version == "" {
		event.Version = Version
	}
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("notify: encode event: %w", err)
	}
	digest := hmac.New(sha256.New, n.secret)
	_, _ = digest.Write(body)
	signature := "sha256=" + hex.EncodeToString(digest.Sum(nil))
	if ctx == nil {
		ctx = context.Background()
	}
	var lastErr error
	for attempt := 1; attempt <= n.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		attemptCtx, cancel := context.WithTimeout(ctx, n.timeout)
		request, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, n.url, bytes.NewReader(body))
		if err != nil {
			cancel()
			return fmt.Errorf("notify: build request: %w", err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("User-Agent", "LionRPA-Notifier/1")
		request.Header.Set("X-LionRPA-Event", event.Event)
		request.Header.Set("X-LionRPA-Signature", signature)
		response, err := n.client.Do(request)
		cancel()
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("webhook returned HTTP %d", response.StatusCode)
			if response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests {
				return lastErr
			}
		} else {
			lastErr = err
		}
		n.logger.Debug("notification attempt failed", "event", event.Event, "attempt", attempt, "error", lastErr)
		if attempt < n.maxAttempts {
			timer := time.NewTimer(n.backoff * time.Duration(1<<(attempt-1)))
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("notify: delivery failed after %d attempts: %w", n.maxAttempts, lastErr)
}
