// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/store_test
// +----------------------------------------------------------------------
package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestParseCount(t *testing.T) {
	cases := []struct {
		raw   string
		value any
	}{
		{"188", int64(188)},
		{"1.2万", int64(12000)},
		{"赞", nil},
		{"", nil},
		{"0", int64(0)},
	}
	for _, tc := range cases {
		metric := ParseCount(tc.raw)
		if tc.value == nil {
			if metric.Value != nil {
				t.Fatalf("ParseCount(%q) value = %d, want nil", tc.raw, *metric.Value)
			}
			continue
		}
		if metric.Value == nil || *metric.Value != tc.value.(int64) {
			t.Fatalf("ParseCount(%q) = %#v", tc.raw, metric.Value)
		}
		if metric.Raw != tc.raw || metric.Unit != "count" {
			t.Fatalf("ParseCount(%q) raw/unit = %q/%q", tc.raw, metric.Raw, metric.Unit)
		}
	}
}

func TestDefinitionsSchemas(t *testing.T) {
	defs := DefinitionsV1()
	for name, def := range defs {
		if !json.Valid(def.Schema) {
			t.Fatalf("%s schema is invalid JSON", name)
		}
		if def.SchemaVersion == "" || def.Normalize == nil || def.MissingFields == nil {
			t.Fatalf("%s definition is incomplete", name)
		}
	}
}

func TestMergeItemDoesNotNullOverwrite(t *testing.T) {
	current := map[string]any{"title": "old", "author": map[string]any{"name": "old"}}
	incoming := map[string]any{"title": nil, "description": "new", "author": map[string]any{"id": "u1"}}
	merged := MergeItem(current, incoming)
	if merged["title"] != "old" || merged["description"] != "new" {
		t.Fatalf("merged = %#v", merged)
	}
	author := merged["author"].(map[string]any)
	if author["name"] != "old" || author["id"] != "u1" {
		t.Fatalf("author = %#v", author)
	}
}

func TestFileStoreMergesCrossWorkflowObservations(t *testing.T) {
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := CanonicalID("xiaohongshu", "note", "note-1")
	search := Envelope{
		Contract:    ContractVersion,
		CollectedAt: time.Unix(100, 0).UTC(),
		Source: Source{
			Workflow: "xiaohongshu.notes.search", WorkflowVersion: "0.1.0",
			Platform: "xiaohongshu", AccountID: "acc-1", Mode: "public_search",
		},
		Datasets: []Dataset{{
			Name:          DatasetXiaohongshuNote,
			SchemaVersion: "1.0.0",
			Items: []map[string]any{{
				"id": id, "platform_id": "note-1", "platform": "xiaohongshu", "entity": "note",
				"media_type": "video", "title": "标题", "source_url": "https://example.test/note-1",
				"author":  map[string]any{"id": "user-1", "name": "作者"},
				"metrics": map[string]any{"likes": MetricMap("1")},
				"media":   map[string]any{"cover_url": "https://example.test/cover"},
			}},
		}},
	}
	if err := store.Upsert(ctx, search); err != nil {
		t.Fatal(err)
	}
	item, err := store.Get(ctx, DatasetXiaohongshuNote, id)
	if err != nil {
		t.Fatal(err)
	}
	missing := missingNoteFields(item)
	if len(missing) == 0 {
		t.Fatal("search-only note unexpectedly complete")
	}
	if item["description"] != nil || item["author"].(map[string]any)["avatar_url"] != nil {
		t.Fatalf("normalized item = %#v", item)
	}

	detail := Envelope{
		Contract:    ContractVersion,
		CollectedAt: time.Unix(200, 0).UTC(),
		Source:      Source{Workflow: "xiaohongshu.notes.detail", WorkflowVersion: "0.1.0", Platform: "xiaohongshu", AccountID: "acc-1", Mode: "public_detail"},
		Datasets: []Dataset{{
			Name:          DatasetXiaohongshuNote,
			SchemaVersion: "1.0.0",
			Items:         []map[string]any{fullVideoNote(id, "note-1")},
		}},
	}
	if err := store.Upsert(ctx, detail); err != nil {
		t.Fatal(err)
	}
	item, err = store.Get(ctx, DatasetXiaohongshuNote, id)
	if err != nil {
		t.Fatal(err)
	}
	if missing := missingNoteFields(item); len(missing) != 0 {
		t.Fatalf("merged note still missing %v", missing)
	}
	list, err := store.List(ctx, DatasetXiaohongshuNote, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if list.Coverage.Returned != 1 || list.Coverage.Total == nil || *list.Coverage.Total != 1 || !list.Coverage.Complete {
		t.Fatalf("coverage = %#v", list.Coverage)
	}
	workflows, err := store.SourceWorkflows(ctx, DatasetXiaohongshuNote)
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 2 || workflows[0] != "xiaohongshu.notes.detail" || workflows[1] != "xiaohongshu.notes.search" {
		t.Fatalf("workflows = %#v", workflows)
	}
}

func TestFileStoreRejectsSchemaViolation(t *testing.T) {
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	item := fullVideoNote(CanonicalID("xiaohongshu", "note", "invalid"), "invalid")
	item["title"] = 123
	err = store.Upsert(context.Background(), Envelope{
		Contract: ContractVersion, CollectedAt: time.Now(), Source: Source{Workflow: "test.workflow"},
		Datasets: []Dataset{{
			Name: DatasetXiaohongshuNote, SchemaVersion: "1.0.0",
			Items: []map[string]any{item},
		}},
	})
	if err == nil {
		t.Fatal("invalid item accepted")
	}
	if _, getErr := store.Get(context.Background(), DatasetXiaohongshuNote, item["id"].(string)); !errors.Is(getErr, ErrNotFound) {
		t.Fatalf("Get error = %v", getErr)
	}
}

func TestFileStoreNotFound(t *testing.T) {
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(context.Background(), DatasetXiaohongshuNote, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get error = %v", err)
	}
}

func TestFileStoreTracksSourceTruncation(t *testing.T) {
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	total := 10
	item := fullVideoNote(CanonicalID("xiaohongshu", "note", "truncated"), "truncated")
	envelope := Envelope{
		Contract: ContractVersion, CollectedAt: time.Now(), Source: Source{Workflow: "test.workflow"},
		Datasets: []Dataset{{
			Name: DatasetXiaohongshuNote, SchemaVersion: "1.0.0",
			Coverage: Coverage{Returned: 1, Total: &total, Truncated: true},
			Items:    []map[string]any{item},
		}},
	}
	if err := store.Upsert(ctx, envelope); err != nil {
		t.Fatal(err)
	}
	list, err := store.List(ctx, DatasetXiaohongshuNote, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !list.Coverage.Truncated || list.Coverage.Complete || list.Coverage.Total == nil || *list.Coverage.Total != 10 {
		t.Fatalf("truncated coverage = %#v", list.Coverage)
	}

	envelope.Datasets[0].Coverage = Coverage{Returned: 1, Total: intPtr(1), Truncated: false}
	if err := store.Upsert(ctx, envelope); err != nil {
		t.Fatal(err)
	}
	list, err = store.List(ctx, DatasetXiaohongshuNote, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if list.Coverage.Truncated || !list.Coverage.Complete || list.Coverage.Total == nil || *list.Coverage.Total != 1 {
		t.Fatalf("cleared coverage = %#v", list.Coverage)
	}
}

func TestFileStoreListPagination(t *testing.T) {
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	items := []map[string]any{
		fullVideoNote(CanonicalID("xiaohongshu", "note", "a"), "a"),
		fullVideoNote(CanonicalID("xiaohongshu", "note", "b"), "b"),
	}
	if err := store.Upsert(ctx, Envelope{
		Contract: ContractVersion, CollectedAt: time.Now(), Source: Source{Workflow: "detail"},
		Datasets: []Dataset{{Name: DatasetXiaohongshuNote, SchemaVersion: "1.0.0", Items: items}},
	}); err != nil {
		t.Fatal(err)
	}
	list, err := store.List(ctx, DatasetXiaohongshuNote, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if list.Coverage.Returned != 1 || list.Coverage.Total == nil || *list.Coverage.Total != 2 ||
		!list.Coverage.Truncated || list.Coverage.Complete {
		t.Fatalf("coverage = %#v", list.Coverage)
	}
}

func fullVideoNote(id, platformID string) map[string]any {
	return map[string]any{
		"id": id, "platform_id": platformID, "platform": "xiaohongshu", "entity": "note",
		"media_type": "video", "title": "标题", "description": "描述",
		"tags": []any{"话题"}, "author": map[string]any{"id": "user-1", "name": "作者", "avatar_url": "https://example.test/avatar"},
		"published_at": "2026-12-23T17:48:43+08:00", "published_at_text": nil, "ip_location": "江西",
		"metrics": map[string]any{
			"likes": MetricMap("188"), "comments": MetricMap("47"),
			"favorites": MetricMap("68"), "shares": MetricMap("52"), "views": nil,
		},
		"media": map[string]any{
			"cover_url": "https://example.test/cover",
			"images":    []any{map[string]any{"url": "https://example.test/image", "width": 1080, "height": 1920}},
			"video": map[string]any{
				"url": "https://example.test/video.mp4", "backup_urls": []any{},
				"width": 1080, "height": 1920, "codec": "h264", "format": "mp4",
				"bitrate": 6000000, "default": true,
			},
		},
		"source_url": "https://example.test/note",
	}
}
