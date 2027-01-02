// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: notify/notify_test
// +----------------------------------------------------------------------
package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/darkerjoe/lionrpa/config"
	"github.com/darkerjoe/lionrpa/task"
)

func TestNotifySignsAndSendsTaskEvent(t *testing.T) {
	var body []byte
	var signature string
	var eventHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		signature = r.Header.Get("X-LionRPA-Signature")
		eventHeader = r.Header.Get("X-LionRPA-Event")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	notifier, err := New(Options{URL: server.URL, Secret: "test-secret", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	finished := time.Unix(100, 0).UTC()
	item := task.Task{
		ID: "task-1", ConsumerID: "example-consumer", Workflow: "wechat.videos.crawl",
		Status: task.StatusNeedsHuman, Attempts: 1, MaxAttempts: 2, Error: "login required",
		Input: []byte(`{"secret":"must-not-leak"}`), Output: []byte(`{"secret":"must-not-leak"}`),
		FinishedAt: &finished,
	}
	if err := notifier.Notify(context.Background(), TaskEvent(item)); err != nil {
		t.Fatal(err)
	}
	if eventHeader != "task.needs_human" {
		t.Fatalf("event header = %q", eventHeader)
	}
	mac := hmac.New(sha256.New, []byte("test-secret"))
	_, _ = mac.Write(body)
	wantSignature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if signature != wantSignature {
		t.Fatalf("signature = %q, want %q", signature, wantSignature)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["event"] != "task.needs_human" || payload["task_id"] != "task-1" ||
		payload["consumer_id"] != "example-consumer" || payload["error"] != "login required" {
		t.Fatalf("payload = %#v", payload)
	}
	if _, ok := payload["input"]; ok {
		t.Fatal("notification leaked task input")
	}
	if _, ok := payload["output"]; ok {
		t.Fatal("notification leaked task output")
	}
}

func TestNotifyRetriesServerErrors(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	notifier, err := New(Options{URL: server.URL, Secret: "s", MaxAttempts: 2, Backoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := notifier.Notify(context.Background(), Event{Event: "task.failed", TaskID: "task-2"}); err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d", attempts.Load())
	}
}

func TestNotifyDoesNotRetryClientErrors(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	notifier, err := New(Options{URL: server.URL, Secret: "s", MaxAttempts: 3, Backoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := notifier.Notify(context.Background(), Event{Event: "task.failed"}); err == nil {
		t.Fatal("400 accepted")
	}
	if attempts.Load() != 1 {
		t.Fatalf("attempts = %d", attempts.Load())
	}
}

func TestNewFromConfig(t *testing.T) {
	if notifier, err := NewFromConfig(config.NotificationsConfig{}, nil); err != nil || notifier != nil {
		t.Fatalf("disabled config = %v, %v", notifier, err)
	}
	t.Setenv("TEST_WEBHOOK_URL", "https://example.test/hook")
	t.Setenv("TEST_WEBHOOK_SECRET", "secret")
	notifier, err := NewFromConfig(config.NotificationsConfig{
		WebhookURLEnv: "TEST_WEBHOOK_URL", WebhookSecretEnv: "TEST_WEBHOOK_SECRET",
	}, nil)
	if err != nil || notifier == nil {
		t.Fatalf("configured notifier = %v, %v", notifier, err)
	}
	t.Setenv("TEST_WEBHOOK_URL", "")
	if _, err := NewFromConfig(config.NotificationsConfig{
		WebhookURLEnv: "TEST_WEBHOOK_URL", WebhookSecretEnv: "TEST_WEBHOOK_SECRET",
	}, nil); err == nil {
		t.Fatal("missing webhook URL accepted")
	}
}

func TestEventDefaultsVersionAndTime(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	notifier, err := New(Options{URL: server.URL, Secret: "s", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := notifier.Notify(context.Background(), Event{Event: "account.alert"}); err != nil {
		t.Fatal(err)
	}
	var payload Event
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Version != Version || payload.At.IsZero() {
		t.Fatalf("payload = %#v", payload)
	}
}
