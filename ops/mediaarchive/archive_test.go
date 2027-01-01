package mediaarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunArchivesReferencedMedia(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/cover.jpg":
			writer.Header().Set("Content-Type", "image/jpeg")
			_, _ = writer.Write([]byte("cover-image"))
		case "/avatar.png":
			writer.Header().Set("Content-Type", "image/png")
			_, _ = writer.Write([]byte("avatar-image"))
		case "/video.mp4":
			writer.Header().Set("Content-Type", "video/mp4")
			_, _ = writer.Write([]byte("video-content"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	writeMediaRecord(t, root, "wechat.video", "wechat:video:v1", map[string]any{
		"id":        "wechat:video:v1",
		"cover_url": server.URL + "/cover.jpg",
		"url":       server.URL + "/page-not-media",
		"author":    map[string]any{"avatar_url": server.URL + "/avatar.png"},
	})
	writeMediaRecord(t, root, "xiaohongshu.note", "xiaohongshu:note:n1", map[string]any{
		"id": "xiaohongshu:note:n1",
		"media": map[string]any{
			"cover_url": server.URL + "/cover.jpg",
			"video":     map[string]any{"url": server.URL + "/video.mp4"},
		},
	})
	report, err := Run(context.Background(), Options{StoreRoot: root, AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.UniqueURLs != 3 || report.Archived != 3 || report.Failed != 0 {
		t.Fatalf("report = %#v", report)
	}
	if report.ScannedItems != 2 || report.MediaReferences != 4 {
		t.Fatalf("scan report = %#v", report)
	}
	manifest, err := loadManifest(filepath.Join(root, ".media", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Objects) != 3 {
		t.Fatalf("objects = %#v", manifest.Objects)
	}
	if _, ok := manifest.Objects[server.URL+"/page-not-media"]; ok {
		t.Fatal("page url was archived as media")
	}
	cover := manifest.Objects[server.URL+"/cover.jpg"]
	if cover.SHA256 == "" || cover.ContentType != "image/jpeg" || !strings.HasSuffix(cover.Path, ".jpg") {
		t.Fatalf("cover = %#v", cover)
	}
	if len(cover.ReferencedBy) != 2 {
		t.Fatalf("references = %#v", cover.ReferencedBy)
	}
	digest := sha256.Sum256([]byte("cover-image"))
	if cover.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("sha256 = %s", cover.SHA256)
	}
	if _, err := os.Stat(filepath.Join(root, ".media", filepath.FromSlash(cover.Path))); err != nil {
		t.Fatalf("archived file: %v", err)
	}
	report, err = Run(context.Background(), Options{StoreRoot: root, AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Reused != 3 || report.Archived != 0 {
		t.Fatalf("second report = %#v", report)
	}
}

func TestRunDryRunAndFailures(t *testing.T) {
	root := t.TempDir()
	writeMediaRecord(t, root, "wechat.video", "wechat:video:v1", map[string]any{
		"id":        "wechat:video:v1",
		"cover_url": "http://127.0.0.1:1/cover.jpg",
	})
	report, err := Run(context.Background(), Options{StoreRoot: root, DryRun: true, AllowPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.WouldArchive != 1 || report.Archived != 0 {
		t.Fatalf("dry report = %#v", report)
	}
	if _, err := os.Stat(filepath.Join(root, ".media", "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote manifest: %v", err)
	}
	report, err = Run(context.Background(), Options{StoreRoot: root, AllowPrivate: true, RequestTimeout: 1000000000})
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 1 || report.Archived != 0 {
		t.Fatalf("failure report = %#v", report)
	}
	manifest, err := loadManifest(filepath.Join(root, ".media", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Failures) != 1 {
		t.Fatalf("failures = %#v", manifest.Failures)
	}
}

func TestRunBlocksPrivateAddressesByDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "image/jpeg")
		_, _ = writer.Write([]byte("private-image"))
	}))
	defer server.Close()
	root := t.TempDir()
	writeMediaRecord(t, root, "wechat.video", "wechat:video:v1", map[string]any{
		"id":        "wechat:video:v1",
		"cover_url": server.URL + "/cover.jpg",
	})
	report, err := Run(context.Background(), Options{StoreRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if report.Failed != 1 {
		t.Fatalf("report = %#v", report)
	}
}

func TestScanStoreFiltersDatasets(t *testing.T) {
	root := t.TempDir()
	writeMediaRecord(t, root, "wechat.video", "wechat:video:v1", map[string]any{
		"id":        "wechat:video:v1",
		"cover_url": "https://example.test/cover.jpg",
	})
	writeMediaRecord(t, root, "wechat.comment", "wechat:comment:c1", map[string]any{
		"id":     "wechat:comment:c1",
		"author": map[string]any{"avatar_url": "https://example.test/avatar.jpg"},
	})
	refs, report, err := scanStore(root, []string{"wechat.video"})
	if err != nil {
		t.Fatal(err)
	}
	if report.ScannedDatasets != 1 || len(refs) != 1 {
		t.Fatalf("report=%#v refs=%#v", report, refs)
	}
}

func writeMediaRecord(t *testing.T, root, dataset, id string, item map[string]any) {
	t.Helper()
	dir := filepath.Join(root, dataset)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := map[string]any{"dataset": dataset, "id": id, "item": item}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, strings.ReplaceAll(id, ":", "%3A")+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
