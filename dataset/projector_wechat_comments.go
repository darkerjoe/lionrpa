// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/projector_wechat_comments
// +----------------------------------------------------------------------
package dataset

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func projectWechatCommentDataset(out wechatVideoOutput, defs map[string]Definition) Dataset {
	items := make([]map[string]any, 0)
	totalKnown := true
	total := 0
	truncated := out.Truncated
	for _, video := range out.Items {
		if strings.TrimSpace(video.PlatformID) == "" {
			totalKnown = false
			continue
		}
		videoID := CanonicalID("wechat", "video", video.PlatformID)
		sourceURL := strings.TrimSpace(video.URL)
		if sourceURL == "" {
			sourceURL = out.SourceURL
		}
		collectWechatComments(video.Comments, videoID, sourceURL, "", &items)
		if video.CommentsTruncated {
			truncated = true
		}
		metric := ParseCount(video.Metrics["comments"])
		if metric.Value == nil {
			totalKnown = false
			continue
		}
		total += int(*metric.Value)
	}
	var totalPtr *int
	if totalKnown {
		totalPtr = intPtr(total)
		if len(items) < total {
			truncated = true
		}
	}
	return makeDataset(defs[DatasetWechatComment], items, totalPtr, truncated)
}

func collectWechatComments(comments []map[string]any, videoID, sourceURL, parentID string, out *[]map[string]any) {
	for _, raw := range comments {
		commentID, _ := wechatValue(raw, "commentId")
		commentID = strings.TrimSpace(commentID)
		if commentID == "" {
			continue
		}
		id := CanonicalID("wechat", "comment", commentID)
		var parent any
		if parentID != "" {
			parent = parentID
		}
		authorID, _ := wechatValue(raw, "username")
		authorName, _ := wechatValue(raw, "commentNickname")
		avatarURL, _ := wechatValue(raw, "commentHeadurl")
		content, _ := wechatValue(raw, "commentContent")
		var likes any
		if rawLikes, ok := wechatValue(raw, "commentLikeCount"); ok {
			likes = MetricMap(rawLikes)
		}
		var publishedAt any
		if rawTime, ok := wechatValue(raw, "commentCreatetime"); ok {
			if timestamp, valid := parseWechatTimestamp(rawTime); valid {
				publishedAt = timestamp.Format(time.RFC3339)
			}
		}
		var source any
		if sourceURL != "" {
			source = sourceURL
		}
		*out = append(*out, map[string]any{
			"id": id, "platform_id": commentID, "platform": "wechat", "entity": "comment",
			"video_id": videoID, "parent_id": parent,
			"author": map[string]any{
				"id": nilIfEmpty(authorID), "name": nilIfEmpty(authorName),
				"avatar_url": nilIfEmpty(avatarURL),
			},
			"content": nilIfEmpty(content), "likes": likes, "published_at": publishedAt,
			"is_author": nil, "location": nil, "source_url": source,
		})
		for _, reply := range wechatReplies(raw["levelTwoComment"]) {
			collectWechatComments([]map[string]any{reply}, videoID, sourceURL, id, out)
		}
	}
}

func wechatReplies(value any) []map[string]any {
	switch replies := value.(type) {
	case []map[string]any:
		return replies
	case []any:
		result := make([]map[string]any, 0, len(replies))
		for _, item := range replies {
			if raw, ok := item.(map[string]any); ok {
				result = append(result, raw)
			}
		}
		return result
	default:
		return nil
	}
}

func wechatValue(raw map[string]any, key string) (string, bool) {
	value, ok := raw[key]
	if !ok || value == nil {
		return "", false
	}
	switch typed := value.(type) {
	case string:
		return typed, true
	case json.Number:
		return typed.String(), true
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 64), true
	default:
		return fmt.Sprint(value), true
	}
}

func parseWechatTimestamp(raw string) (time.Time, bool) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return time.Time{}, false
	}
	if value >= 1_000_000_000_000 {
		value /= 1000
	}
	return time.Unix(value, 0).UTC(), true
}

func nilIfEmpty(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
