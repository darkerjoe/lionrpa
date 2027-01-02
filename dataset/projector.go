// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/projector
// +----------------------------------------------------------------------
package dataset

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrUnsupportedWorkflow means the workflow has no collection projection.
var ErrUnsupportedWorkflow = errors.New("dataset: unsupported workflow")

type accountInput struct {
	AccountID string `json:"account_id"`
}

type xhsSearchOutput struct {
	CapturedAt time.Time `json:"captured_at"`
	Truncated  bool      `json:"truncated"`
	SourceURL  string    `json:"source_url"`
	Items      []struct {
		PlatformID      string `json:"platform_id"`
		Title           string `json:"title"`
		Author          string `json:"author"`
		AuthorID        string `json:"author_id"`
		AuthorURL       string `json:"author_url"`
		PublishedAtText string `json:"published_at_text"`
		Likes           string `json:"likes"`
		MediaType       string `json:"media_type"`
		CoverURL        string `json:"cover_url"`
		URL             string `json:"url"`
		AccessURL       string `json:"access_url"`
		XSecToken       string `json:"xsec_token"`
	} `json:"items"`
}

type xhsDetailOutput struct {
	NoteID         string   `json:"note_id"`
	SourceURL      string   `json:"source_url"`
	Type           string   `json:"type"`
	MediaType      string   `json:"media_type"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	DescriptionRaw string   `json:"description_raw"`
	Tags           []string `json:"tags"`
	PublishedAt    string   `json:"published_at"`
	IPLocation     string   `json:"ip_location"`
	Author         struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	} `json:"author"`
	Metrics struct {
		Likes     string `json:"likes"`
		Comments  string `json:"comments"`
		Favorites string `json:"favorites"`
		Shares    string `json:"shares"`
	} `json:"metrics"`
	Images []struct {
		URL    string `json:"url"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"images"`
	CoverURL string `json:"cover_url"`
	Video    *struct {
		URL        string   `json:"url"`
		BackupURLs []string `json:"backup_urls"`
		Width      int      `json:"width"`
		Height     int      `json:"height"`
		Codec      string   `json:"codec"`
		Format     string   `json:"format"`
		Bitrate    int64    `json:"bitrate"`
		Default    bool     `json:"default"`
	} `json:"video"`
	CapturedAt time.Time `json:"captured_at"`
}

type xhsCrawlOutput struct {
	CapturedAt time.Time `json:"captured_at"`
	Truncated  bool      `json:"truncated"`
	TotalCount int       `json:"total_count"`
	SourceURL  string    `json:"source_url"`
	Items      []struct {
		PlatformID  string            `json:"platform_id"`
		Title       string            `json:"title"`
		Type        string            `json:"type"`
		PublishedAt string            `json:"published_at"`
		URL         string            `json:"url"`
		CoverURL    string            `json:"cover_url"`
		Metrics     map[string]string `json:"metrics"`
	} `json:"items"`
}

type xhsCommentsOutput struct {
	NoteID       string    `json:"note_id"`
	SourceURL    string    `json:"source_url"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	CommentCount *int      `json:"comment_count"`
	Truncated    bool      `json:"truncated"`
	CapturedAt   time.Time `json:"captured_at"`
	Comments     []struct {
		CommentID string `json:"comment_id"`
		Author    string `json:"author"`
		AuthorID  string `json:"author_id"`
		Content   string `json:"content"`
		Likes     string `json:"likes"`
		DateText  string `json:"date_text"`
		Location  string `json:"location"`
		IsAuthor  bool   `json:"is_author"`
		Replies   []struct {
			CommentID string `json:"comment_id"`
			Author    string `json:"author"`
			AuthorID  string `json:"author_id"`
			Content   string `json:"content"`
			Likes     string `json:"likes"`
			DateText  string `json:"date_text"`
			Location  string `json:"location"`
			IsAuthor  bool   `json:"is_author"`
		} `json:"replies"`
	} `json:"comments"`
}

type wechatVideoOutput struct {
	CapturedAt time.Time `json:"captured_at"`
	SourceURL  string    `json:"source_url"`
	Truncated  bool      `json:"truncated"`
	TotalCount int       `json:"total_count"`
	Profile    *struct {
		Name       string `json:"name"`
		FinderID   string `json:"finder_id"`
		AvatarURL  string `json:"avatar_url"`
		VideoCount *int   `json:"video_count"`
		Followers  *int   `json:"followers"`
	} `json:"profile"`
	Items []struct {
		PlatformID        string            `json:"platform_id"`
		Title             string            `json:"title"`
		ShortTitle        string            `json:"short_title"`
		Description       string            `json:"description"`
		Status            string            `json:"status"`
		PublishedAt       string            `json:"published_at"`
		URL               string            `json:"url"`
		CoverURL          string            `json:"cover_url"`
		Metrics           map[string]string `json:"metrics"`
		Comments          []map[string]any  `json:"comments"`
		CommentsTruncated bool              `json:"comments_truncated"`
	} `json:"items"`
}

// ProjectWorkflow converts one completed workflow output into observations.
// The workflow output remains the workflow's own debug/raw format.
func ProjectWorkflow(workflow string, input, output json.RawMessage) (Envelope, error) {
	var account accountInput
	_ = json.Unmarshal(input, &account)
	env := Envelope{Contract: ContractVersion, Source: Source{AccountID: strings.TrimSpace(account.AccountID)}}
	defs := DefinitionsV1()
	var err error
	switch workflow {
	case "xiaohongshu.notes.search":
		env, err = projectXHSSearch(output, env, defs)
	case "xiaohongshu.notes.detail":
		env, err = projectXHSDetail(output, env, defs)
	case "xiaohongshu.notes.crawl":
		env, err = projectXHSCrawl(output, env, defs)
	case "xiaohongshu.notes.comments":
		env, err = projectXHSComments(output, env, defs)
	case "wechat.videos.crawl":
		env, err = projectWechatVideos(output, env, defs, "wechat.videos.crawl", "0.9.0")
	case "wechat.creators.crawl":
		env, err = projectWechatVideos(output, env, defs, "wechat.creators.crawl", "0.2.0")
	case "wechat.leaders.crawl":
		env, err = projectWechatLeaders(output, env, defs)
	case "wechat.leader_products.crawl":
		env, err = projectWechatLeaderProducts(output, env, defs)
	case "wechat.merchants.crawl":
		env, err = projectWechatMerchants(output, env, defs)
	default:
		return Envelope{}, ErrUnsupportedWorkflow
	}
	if err != nil {
		return Envelope{}, err
	}
	if env.CollectedAt.IsZero() {
		env.CollectedAt = time.Now().UTC()
	}
	return env, nil
}

func projectXHSSearch(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out xhsSearchOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "xiaohongshu.notes.search"
	env.Source.WorkflowVersion = "0.1.0"
	env.Source.Platform = "xiaohongshu"
	env.Source.Mode = "public_search"
	env.Source.SourceURL = out.SourceURL
	items := make([]map[string]any, 0, len(out.Items))
	for _, item := range out.Items {
		if item.PlatformID == "" {
			continue
		}
		mediaType := item.MediaType
		items = append(items, map[string]any{
			"id":          CanonicalID("xiaohongshu", "note", item.PlatformID),
			"platform_id": item.PlatformID, "platform": "xiaohongshu", "entity": "note",
			"media_type": mediaType, "title": item.Title,
			"published_at_text": item.PublishedAtText,
			"author":            map[string]any{"id": item.AuthorID, "name": item.Author, "avatar_url": nil},
			"metrics":           map[string]any{"likes": MetricMap(item.Likes)},
			"media":             map[string]any{"cover_url": item.CoverURL},
			"source_url":        publicXHSURL(item.PlatformID),
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetXiaohongshuNote], items, nil, out.Truncated))
	return env, nil
}

func projectXHSDetail(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out xhsDetailOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "xiaohongshu.notes.detail"
	env.Source.WorkflowVersion = "0.1.0"
	env.Source.Platform = "xiaohongshu"
	env.Source.Mode = "public_detail"
	env.Source.SourceURL = out.SourceURL
	images := make([]any, 0, len(out.Images))
	for _, image := range out.Images {
		images = append(images, map[string]any{"url": image.URL, "width": image.Width, "height": image.Height})
	}
	media := map[string]any{
		"cover_url": out.CoverURL,
		"images":    images,
		"video":     nil,
	}
	if out.Video != nil {
		backup := make([]any, 0, len(out.Video.BackupURLs))
		for _, url := range out.Video.BackupURLs {
			backup = append(backup, url)
		}
		media["video"] = map[string]any{
			"url": out.Video.URL, "backup_urls": backup, "width": out.Video.Width,
			"height": out.Video.Height, "codec": out.Video.Codec, "format": out.Video.Format,
			"bitrate": out.Video.Bitrate, "default": out.Video.Default,
		}
	}
	mediaType := out.MediaType
	if mediaType == "" {
		if strings.EqualFold(out.Type, "video") {
			mediaType = "video"
		} else {
			mediaType = "image"
		}
	}
	tags := make([]any, 0, len(out.Tags))
	for _, tag := range out.Tags {
		tags = append(tags, tag)
	}
	item := map[string]any{
		"id":          CanonicalID("xiaohongshu", "note", out.NoteID),
		"platform_id": out.NoteID, "platform": "xiaohongshu", "entity": "note",
		"media_type": mediaType, "title": out.Title, "description": out.Description,
		"tags": tags, "author": map[string]any{"id": out.Author.ID, "name": out.Author.Name, "avatar_url": out.Author.AvatarURL},
		"published_at": out.PublishedAt, "published_at_text": nil, "ip_location": out.IPLocation,
		"metrics": map[string]any{
			"likes": MetricMap(out.Metrics.Likes), "comments": MetricMap(out.Metrics.Comments),
			"favorites": MetricMap(out.Metrics.Favorites), "shares": MetricMap(out.Metrics.Shares),
		},
		"media": media, "source_url": publicXHSURL(out.NoteID),
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetXiaohongshuNote], []map[string]any{item}, intPtr(1), false))
	return env, nil
}

func projectXHSCrawl(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out xhsCrawlOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "xiaohongshu.notes.crawl"
	env.Source.WorkflowVersion = "0.1.0"
	env.Source.Platform = "xiaohongshu"
	env.Source.Mode = "creator_manage"
	env.Source.SourceURL = out.SourceURL
	items := make([]map[string]any, 0, len(out.Items))
	for _, item := range out.Items {
		if item.PlatformID == "" {
			continue
		}
		mediaType := item.Type
		if mediaType != "video" && mediaType != "image" {
			mediaType = ""
		}
		metricValues := map[string]any{
			"likes": MetricMap(item.Metrics["likes"]), "comments": MetricMap(item.Metrics["comments"]),
			"favorites": MetricMap(item.Metrics["favorites"]), "shares": MetricMap(item.Metrics["shares"]),
			"views": MetricMap(item.Metrics["views"]),
		}
		items = append(items, map[string]any{
			"id":          CanonicalID("xiaohongshu", "note", item.PlatformID),
			"platform_id": item.PlatformID, "platform": "xiaohongshu", "entity": "note",
			"media_type": mediaType, "title": item.Title, "published_at": item.PublishedAt,
			"metrics": metricValues, "media": map[string]any{"cover_url": item.CoverURL},
			"source_url": item.URL,
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetXiaohongshuNote], items, intPtr(out.TotalCount), out.Truncated))
	return env, nil
}

func projectXHSComments(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out xhsCommentsOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "xiaohongshu.notes.comments"
	env.Source.WorkflowVersion = "0.2.0"
	env.Source.Platform = "xiaohongshu"
	env.Source.Mode = "public_comments"
	env.Source.SourceURL = out.SourceURL
	noteURL := publicXHSURL(out.NoteID)
	noteMetrics := map[string]any{}
	if out.CommentCount != nil {
		noteMetrics["comments"] = MetricMap(fmt.Sprintf("%d", *out.CommentCount))
	}
	noteItems := []map[string]any{}
	if out.NoteID != "" {
		noteItems = append(noteItems, map[string]any{
			"id":          CanonicalID("xiaohongshu", "note", out.NoteID),
			"platform_id": out.NoteID, "platform": "xiaohongshu", "entity": "note",
			"title": out.Title, "description": out.Description, "metrics": noteMetrics,
			"source_url": noteURL,
		})
	}
	commentItems := make([]map[string]any, 0, len(out.Comments))
	for _, comment := range out.Comments {
		parentID := CanonicalID("xiaohongshu", "comment", comment.CommentID)
		commentItems = append(commentItems, map[string]any{
			"id": parentID, "platform_id": comment.CommentID, "platform": "xiaohongshu",
			"entity": "comment", "note_id": CanonicalID("xiaohongshu", "note", out.NoteID),
			"parent_id": nil, "author": map[string]any{"id": comment.AuthorID, "name": comment.Author},
			"content": comment.Content, "likes": MetricMap(comment.Likes),
			"published_at_text": comment.DateText, "location": comment.Location,
			"is_author": comment.IsAuthor, "source_url": noteURL,
		})
		for _, reply := range comment.Replies {
			commentItems = append(commentItems, map[string]any{
				"id":          CanonicalID("xiaohongshu", "comment", reply.CommentID),
				"platform_id": reply.CommentID, "platform": "xiaohongshu", "entity": "comment",
				"note_id": CanonicalID("xiaohongshu", "note", out.NoteID), "parent_id": parentID,
				"author":  map[string]any{"id": reply.AuthorID, "name": reply.Author},
				"content": reply.Content, "likes": MetricMap(reply.Likes),
				"published_at_text": reply.DateText, "location": reply.Location,
				"is_author": reply.IsAuthor, "source_url": noteURL,
			})
		}
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetXiaohongshuNote], noteItems, intPtr(1), false))
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetXiaohongshuComment], commentItems, out.CommentCount, out.Truncated))
	return env, nil
}

func projectWechatVideos(raw json.RawMessage, env Envelope, defs map[string]Definition, workflow, workflowVersion string) (Envelope, error) {
	var out wechatVideoOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = workflow
	env.Source.WorkflowVersion = workflowVersion
	env.Source.Platform = "wechat"
	env.Source.Mode = "creator_manage"
	env.Source.SourceURL = out.SourceURL
	var author any
	if out.Profile != nil {
		author = map[string]any{"id": out.Profile.FinderID, "name": out.Profile.Name, "avatar_url": nullableString(out.Profile.AvatarURL)}
	}
	items := make([]map[string]any, 0, len(out.Items))
	for _, item := range out.Items {
		if item.PlatformID == "" {
			continue
		}
		metrics := map[string]any{}
		for _, key := range []string{"views", "likes", "comments", "shares", "favorites"} {
			metrics[key] = MetricMap(item.Metrics[key])
		}
		items = append(items, map[string]any{
			"id":          CanonicalID("wechat", "video", item.PlatformID),
			"platform_id": item.PlatformID, "platform": "wechat", "entity": "video",
			"media_type": "video", "title": item.Title, "short_title": item.ShortTitle,
			"description": item.Description, "status": item.Status, "author": author,
			"published_at": item.PublishedAt, "url": item.URL, "cover_url": item.CoverURL,
			"metrics": metrics, "source_url": out.SourceURL,
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetWechatVideo], items, intPtr(out.TotalCount), out.Truncated))
	env.Datasets = append(env.Datasets, projectWechatCommentDataset(out, defs))
	if out.Profile != nil && strings.TrimSpace(out.Profile.FinderID) != "" {
		creator := map[string]any{
			"id":          CanonicalID("wechat", "creator", out.Profile.FinderID),
			"platform_id": out.Profile.FinderID,
			"platform":    "wechat",
			"entity":      "creator",
			"name":        out.Profile.Name,
			"avatar_url":  nullableString(out.Profile.AvatarURL),
			"bio":         nil,
			"followers":   profileMetric(out.Profile.Followers),
			"video_count": profileMetric(out.Profile.VideoCount),
			"source_url":  out.SourceURL,
		}
		env.Datasets = append(env.Datasets, makeDataset(defs[DatasetWechatCreator], []map[string]any{creator}, intPtr(1), false))
	}
	return env, nil
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func profileMetric(value *int) any {
	if value == nil {
		return nil
	}
	return MetricMap(fmt.Sprintf("%d", *value))
}

func makeDataset(def Definition, items []map[string]any, total *int, truncated bool) Dataset {
	if items == nil {
		items = []map[string]any{}
	}
	missingSet := map[string]bool{}
	for i := range items {
		items[i] = def.Normalize(items[i])
		for _, field := range def.MissingFields(items[i]) {
			missingSet[field] = true
		}
	}
	missing := make([]string, 0, len(missingSet))
	for field := range missingSet {
		missing = append(missing, field)
	}
	sort.Strings(missing)
	return Dataset{
		Name:          def.Name,
		SchemaVersion: def.SchemaVersion,
		Coverage: Coverage{
			Returned:      len(items),
			Total:         total,
			Truncated:     truncated,
			Complete:      !truncated && len(missing) == 0,
			MissingFields: missing,
		},
		Items: items,
	}
}

func publicXHSURL(noteID string) string {
	if strings.TrimSpace(noteID) == "" {
		return ""
	}
	return "https://www.xiaohongshu.com/explore/" + noteID
}

func intPtr(value int) *int { return &value }
