package datasetapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darkerjoe/lionrpa/dataset"
)

func TestDatasetAPIAuthAndQueries(t *testing.T) {
	store, err := dataset.OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	search, err := dataset.ProjectWorkflow("xiaohongshu.notes.search", []byte(`{"account_id":"acc-1"}`), []byte(`{
	  "captured_at":"2026-12-31T12:00:00Z","source_url":"https://www.xiaohongshu.com/search_result?keyword=x",
	  "truncated":false,"items":[{"platform_id":"note-1","title":"标题","author":"作者","author_id":"u1",
	  "likes":"1","media_type":"video","cover_url":"https://example.test/cover","url":"https://www.xiaohongshu.com/explore/note-1"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	wechat, err := dataset.ProjectWorkflow("wechat.videos.crawl", []byte(`{"account_id":"acc-1"}`), []byte(`{
	  "captured_at":"2026-12-31T12:03:00Z","source_url":"https://channels.weixin.qq.com/platform/post/list",
	  "truncated":false,"total_count":1,"profile":{"name":"账号","finder_id":"finder-1"},
	  "items":[{"platform_id":"video-1","title":"视频","description":"描述","status":"published",
	  "published_at":"2026-12-21T06:08:15+08:00","url":"https://weixin.qq.com/sph/x","cover_url":"https://example.test/cover",
	  "metrics":{"views":"1","likes":"0","comments":"0","shares":"0","favorites":"0"}}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(ctx, search); err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(ctx, wechat); err != nil {
		t.Fatal(err)
	}
	server, err := New(Options{Store: store, Consumers: []ConsumerCredential{{ID: "example-consumer", Token: "secret"}}})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/datasets", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/datasets", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), dataset.DatasetXiaohongshuNote) {
		t.Fatalf("catalog body = %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/datasets?name=xiaohongshu.note&name=wechat.video&limit=10", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bundle status = %d body=%s", rec.Code, rec.Body.String())
	}
	var envelope dataset.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Datasets) != 2 || envelope.Datasets[0].Name != dataset.DatasetXiaohongshuNote {
		t.Fatalf("envelope = %#v", envelope)
	}
	if envelope.Datasets[0].Coverage.Returned != 1 {
		t.Fatalf("coverage = %#v", envelope.Datasets[0].Coverage)
	}

	id := dataset.CanonicalID("xiaohongshu", "note", "note-1")
	req = httptest.NewRequest(http.MethodGet, "/datasets/xiaohongshu.note/"+id, nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("item status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), id) {
		t.Fatalf("item body = %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/datasets/unknown", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown status = %d", rec.Code)
	}
}

func TestDatasetAPIRateLimitAndAudit(t *testing.T) {
	store, err := dataset.OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	auditPath := filepath.Join(t.TempDir(), "audit", "dataset-api.jsonl")
	server, err := New(Options{
		Store:              store,
		Consumers:          []ConsumerCredential{{ID: "example-consumer", Token: "secret"}},
		AuditPath:          auditPath,
		RateLimitPerMinute: 1,
		TrustedProxies:     []string{"192.0.2.1/32"},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ready status = %d body=%s", rec.Code, rec.Body.String())
	}

	request := func() int {
		req := httptest.NewRequest(http.MethodGet, "/datasets?name=xiaohongshu.note", nil)
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	if status := request(); status != http.StatusOK {
		t.Fatalf("first status = %d", status)
	}
	if status := request(); status != http.StatusTooManyRequests {
		t.Fatalf("second status = %d", status)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("audit lines = %d: %s", len(lines), data)
	}
	if !strings.Contains(lines[0], `"status":200`) || !strings.Contains(lines[1], `"status":429`) ||
		!strings.Contains(lines[0], `"remote_addr":"203.0.113.7"`) {
		t.Fatalf("audit = %s", data)
	}
}

func TestDatasetAPIAcceptsRotatingTokensForConsumer(t *testing.T) {
	store, err := dataset.OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(Options{
		Store: store,
		Consumers: []ConsumerCredential{
			{ID: "example-consumer", Token: "old-token"},
			{ID: "example-consumer", Token: "new-token"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()
	for _, token := range []string{"old-token", "new-token"} {
		req := httptest.NewRequest(http.MethodGet, "/datasets?name=xiaohongshu.note", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("token %s status = %d body=%s", token, rec.Code, rec.Body.String())
		}
	}
}

func TestDatasetAPIQueryWindow(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/datasets?limit=0", nil)
	if _, _, ok := queryWindow(req); ok {
		t.Fatal("limit=0 accepted")
	}
	req = httptest.NewRequest(http.MethodGet, "/datasets?limit=10&offset=2", nil)
	limit, offset, ok := queryWindow(req)
	if !ok || limit != 10 || offset != 2 {
		t.Fatalf("window = %d/%d/%v", limit, offset, ok)
	}
}
