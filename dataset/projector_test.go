// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/projector_test
// +----------------------------------------------------------------------
package dataset

import (
	"context"
	"testing"
)

func TestProjectXHSSearchAndDetail(t *testing.T) {
	search := []byte(`{
	  "captured_at": "2026-12-31T12:00:00Z",
	  "source_url": "https://www.xiaohongshu.com/search_result?keyword=x",
	  "truncated": false,
	  "items": [{
	    "platform_id": "note-1", "title": "标题", "author": "作者", "author_id": "user-1",
	    "published_at_text": "1小时前", "likes": "赞", "media_type": "video",
	    "cover_url": "https://example.test/cover", "url": "https://www.xiaohongshu.com/explore/note-1"
	  }]
	}`)
	env, err := ProjectWorkflow("xiaohongshu.notes.search", []byte(`{"account_id":"acc-1"}`), search)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 1 || env.Datasets[0].Name != DatasetXiaohongshuNote {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	item := env.Datasets[0].Items[0]
	if item["source_url"] != "https://www.xiaohongshu.com/explore/note-1" {
		t.Fatalf("source_url = %#v", item["source_url"])
	}
	likes := item["metrics"].(map[string]any)["likes"].(map[string]any)
	if likes["value"] != nil || likes["raw"] != "赞" {
		t.Fatalf("likes = %#v", likes)
	}
	if env.Datasets[0].Coverage.Complete {
		t.Fatal("search observation unexpectedly complete")
	}
	if env.Source.AccountID != "acc-1" || env.Source.Mode != "public_search" {
		t.Fatalf("source = %#v", env.Source)
	}

	detail := []byte(`{
	  "note_id": "note-1", "source_url": "https://www.xiaohongshu.com/explore/note-1?xsec_token=x",
	  "observed_at": "ignored", "type": "video", "media_type": "video", "title": "标题",
	  "description": "描述", "tags": ["话题"], "published_at": "2026-12-23T17:48:43+08:00",
	  "ip_location": "江西", "author": {"id":"user-1","name":"作者","avatar_url":"https://example.test/avatar"},
	  "metrics": {"likes":"188","comments":"47","favorites":"68","shares":"52"},
	  "images": [{"url":"https://example.test/image","width":1080,"height":1920}],
	  "cover_url": "https://example.test/cover",
	  "video": {"url":"https://example.test/video.mp4","backup_urls":[],"width":1080,"height":1920,"codec":"h264","format":"mp4","bitrate":6000000,"default":true},
	  "captured_at": "2026-12-31T12:01:00Z"
	}`)
	env, err = ProjectWorkflow("xiaohongshu.notes.detail", []byte(`{"account_id":"acc-1"}`), detail)
	if err != nil {
		t.Fatal(err)
	}
	if !env.Datasets[0].Coverage.Complete {
		t.Fatalf("detail not complete: %v", env.Datasets[0].Coverage.MissingFields)
	}
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(context.Background(), DatasetXiaohongshuNote, CanonicalID("xiaohongshu", "note", "note-1")); err != nil {
		t.Fatal(err)
	}
}

func TestProjectXHSComments(t *testing.T) {
	raw := []byte(`{
	  "note_id":"note-1","source_url":"https://www.xiaohongshu.com/explore/note-1?xsec_token=x",
	  "title":"标题","description":"描述","comment_count":2,"truncated":false,
	  "captured_at":"2026-12-31T12:02:00Z",
	  "comments":[{
	    "comment_id":"c1","author":"作者1","author_id":"u1","content":"顶部评论","likes":"赞",
	    "date_text":"1天前","location":"浙江","is_author":false,
	    "replies":[{"comment_id":"c2","author":"作者2","author_id":"u2","content":"回复","likes":"1","date_text":"1天前","location":"四川","is_author":false}]
	  }]
	}`)
	env, err := ProjectWorkflow("xiaohongshu.notes.comments", []byte(`{"account_id":"acc-1"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 2 {
		t.Fatalf("datasets = %d", len(env.Datasets))
	}
	comments := env.Datasets[1]
	if comments.Name != DatasetXiaohongshuComment || len(comments.Items) != 2 {
		t.Fatalf("comments = %#v", comments)
	}
	reply := comments.Items[1]
	if reply["parent_id"] != CanonicalID("xiaohongshu", "comment", "c1") {
		t.Fatalf("parent_id = %#v", reply["parent_id"])
	}
	if comments.Coverage.Truncated || !comments.Coverage.Complete {
		t.Fatalf("coverage = %#v", comments.Coverage)
	}
}

func TestProjectWechatCommentsKeepMissingValuesNull(t *testing.T) {
	raw := []byte(`{
	  "captured_at":"2026-12-31T12:03:00Z","source_url":"",
	  "truncated":false,"total_count":1,
	  "profile":{"name":"芯造新能源","finder_id":"finder-1"},
	  "items":[{
	    "platform_id":"video-1","metrics":{"views":"1","likes":"0","comments":"1","shares":"0","favorites":"0"},
	    "comments_truncated":true,
	    "comments":[{"commentId":"c1","commentContent":"只有正文"}]
	  }]
	}`)
	env, err := ProjectWorkflow("wechat.videos.crawl", []byte(`{"account_id":"acc-wechat"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 3 {
		t.Fatalf("datasets = %d", len(env.Datasets))
	}
	comments := env.Datasets[1]
	if comments.Coverage.Complete || !comments.Coverage.Truncated {
		t.Fatalf("coverage = %#v", comments.Coverage)
	}
	if comments.Coverage.Total == nil || *comments.Coverage.Total != 1 {
		t.Fatalf("total = %#v", comments.Coverage.Total)
	}
	item := comments.Items[0]
	for _, field := range []string{"likes", "published_at", "is_author", "location", "source_url"} {
		if item[field] != nil {
			t.Fatalf("%s = %#v, want nil", field, item[field])
		}
	}
	author := item["author"].(map[string]any)
	for _, field := range []string{"id", "name", "avatar_url"} {
		if author[field] != nil {
			t.Fatalf("author.%s = %#v, want nil", field, author[field])
		}
	}
	if comments.Coverage.Complete {
		t.Fatal("missing fields should make comment coverage incomplete")
	}
}

func TestProjectWechatCreatorsCrawl(t *testing.T) {
	raw := []byte(`{
	  "captured_at":"2026-12-31T12:03:00Z","source_url":"https://channels.weixin.qq.com/platform",
	  "truncated":false,"total_count":0,
	  "profile":{"name":"芯造新能源","finder_id":"finder-1","avatar_url":"https://example.test/avatar.jpg","video_count":3,"followers":712},
	  "items":[]
	}`)
	env, err := ProjectWorkflow("wechat.creators.crawl", []byte(`{"account_id":"acc-wechat"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if env.Source.Workflow != "wechat.creators.crawl" || env.Source.WorkflowVersion != "0.2.0" {
		t.Fatalf("source = %#v", env.Source)
	}
	if len(env.Datasets) != 3 || env.Datasets[2].Name != DatasetWechatCreator {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	creator := env.Datasets[2].Items[0]
	if creator["id"] != "wechat:creator:finder-1" || creator["name"] != "芯造新能源" || creator["avatar_url"] != "https://example.test/avatar.jpg" {
		t.Fatalf("creator = %#v", creator)
	}
	if followers := creator["followers"].(map[string]any); followers["value"] != int64(712) || followers["unit"] != "count" {
		t.Fatalf("followers = %#v", followers)
	}
}

func TestProjectWechatVideos(t *testing.T) {
	raw := []byte(`{
	  "captured_at":"2026-12-31T12:03:00Z","source_url":"https://channels.weixin.qq.com/platform/post/list",
	  "truncated":false,"total_count":1,
	  "profile":{"name":"芯造新能源","finder_id":"finder-1","avatar_url":"https://example.test/avatar.jpg","video_count":3,"followers":712},
	  "items":[{
	    "platform_id":"video-1","title":"标题","short_title":"短标题","description":"描述","status":"published",
	    "published_at":"2026-12-21T06:08:15+08:00","url":"https://weixin.qq.com/sph/x","cover_url":"https://example.test/cover",
	    "metrics":{"views":"913","likes":"0","comments":"2","shares":"2","favorites":"6"},
	    "comments":[{
	      "commentId":"c1","commentNickname":"评论用户","commentContent":"评论正文","commentCreatetime":"1798663297",
	      "commentLikeCount":0,"commentHeadurl":"https://example.test/avatar","username":"u1",
	      "levelTwoComment":[{
	        "commentId":"c2","commentNickname":"回复用户","commentContent":"回复正文","commentCreatetime":"1798663397",
	        "commentLikeCount":1,"commentHeadurl":"","username":"u2","levelTwoComment":[]
	      }]
	    }]
	  }]
	}`)
	env, err := ProjectWorkflow("wechat.videos.crawl", []byte(`{"account_id":"acc-wechat"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 3 || env.Datasets[0].Name != DatasetWechatVideo || env.Datasets[1].Name != DatasetWechatComment || env.Datasets[2].Name != DatasetWechatCreator {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	creator := env.Datasets[2].Items[0]
	if creator["id"] != "wechat:creator:finder-1" || creator["name"] != "芯造新能源" || !env.Datasets[2].Coverage.Complete {
		t.Fatalf("creator = %#v coverage=%#v", creator, env.Datasets[2].Coverage)
	}
	if followers := creator["followers"].(map[string]any); followers["value"] != int64(712) {
		t.Fatalf("followers = %#v", followers)
	}
	if videoCount := creator["video_count"].(map[string]any); videoCount["value"] != int64(3) {
		t.Fatalf("video_count = %#v", videoCount)
	}
	item := env.Datasets[0].Items[0]
	if item["id"] != "wechat:video:video-1" {
		t.Fatalf("id = %#v", item["id"])
	}
	author := item["author"].(map[string]any)
	if author["id"] != "finder-1" || author["name"] != "芯造新能源" || author["avatar_url"] != "https://example.test/avatar.jpg" {
		t.Fatalf("author = %#v", author)
	}
	if !env.Datasets[0].Coverage.Complete {
		t.Fatalf("coverage = %#v", env.Datasets[0].Coverage)
	}
	comments := env.Datasets[1]
	if comments.Coverage.Total == nil || *comments.Coverage.Total != 2 || comments.Coverage.Returned != 2 || !comments.Coverage.Complete {
		t.Fatalf("comment coverage = %#v", comments.Coverage)
	}
	parent := comments.Items[0]
	if parent["id"] != "wechat:comment:c1" || parent["video_id"] != "wechat:video:video-1" || parent["parent_id"] != nil {
		t.Fatalf("parent comment = %#v", parent)
	}
	if parent["published_at"] != "2026-12-30T20:41:37Z" {
		t.Fatalf("published_at = %#v", parent["published_at"])
	}
	reply := comments.Items[1]
	if reply["id"] != "wechat:comment:c2" || reply["parent_id"] != "wechat:comment:c1" {
		t.Fatalf("reply = %#v", reply)
	}
	if reply["is_author"] != nil || reply["location"] != nil {
		t.Fatalf("missing reply fields should remain null: %#v", reply)
	}
}
