// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/schema_v1
// +----------------------------------------------------------------------
package dataset

import "strings"

func ensureKeys(m map[string]any, keys ...string) {
	for _, key := range keys {
		if _, ok := m[key]; !ok {
			m[key] = nil
		}
	}
}

func ensureMapField(m map[string]any, key string, keys ...string) {
	if value, ok := m[key]; ok {
		if child, ok := value.(map[string]any); ok {
			ensureKeys(child, keys...)
		}
	}
}

func ensureMetric(value any) {
	metric, ok := value.(map[string]any)
	if !ok {
		return
	}
	ensureKeys(metric, "value", "raw", "unit")
}

func ensureMetrics(m map[string]any) {
	value, ok := m["metrics"]
	if !ok || value == nil {
		return
	}
	metrics, ok := value.(map[string]any)
	if !ok {
		return
	}
	ensureKeys(metrics, "likes", "comments", "favorites", "shares", "views")
	for _, key := range []string{"likes", "comments", "favorites", "shares", "views"} {
		ensureMetric(metrics[key])
	}
}

func ensureMedia(m map[string]any) {
	value, ok := m["media"]
	if !ok || value == nil {
		return
	}
	media, ok := value.(map[string]any)
	if !ok {
		return
	}
	ensureKeys(media, "cover_url", "images", "video")
	if video, ok := media["video"].(map[string]any); ok {
		ensureKeys(video, "url", "backup_urls", "width", "height", "codec", "format", "bitrate", "default")
	}
	if images, ok := media["images"].([]any); ok {
		for _, image := range images {
			if item, ok := image.(map[string]any); ok {
				ensureKeys(item, "url", "width", "height")
			}
		}
	}
}

func normalizeNote(item map[string]any) map[string]any {
	ensureKeys(item, "id", "platform_id", "platform", "entity", "media_type", "title",
		"description", "tags", "author", "published_at", "published_at_text", "ip_location",
		"metrics", "media", "source_url")
	ensureMapField(item, "author", "id", "name", "avatar_url")
	ensureMetrics(item)
	ensureMedia(item)
	return item
}

func normalizeComment(item map[string]any) map[string]any {
	ensureKeys(item, "id", "platform_id", "platform", "entity", "note_id", "parent_id",
		"author", "content", "likes", "published_at_text", "location", "is_author", "source_url")
	ensureMapField(item, "author", "id", "name", "avatar_url")
	ensureMetric(item["likes"])
	return item
}

func normalizeWechatVideo(item map[string]any) map[string]any {
	ensureKeys(item, "id", "platform_id", "platform", "entity", "media_type", "title",
		"short_title", "description", "status", "author", "published_at", "url", "cover_url",
		"metrics", "source_url")
	ensureMapField(item, "author", "id", "name", "avatar_url")
	ensureMetrics(item)
	return item
}

func missingIfNil(item map[string]any, fields ...string) []string {
	var missing []string
	for _, field := range fields {
		if value, ok := item[field]; !ok || value == nil {
			missing = append(missing, field)
		}
	}
	return missing
}

func missingNested(item map[string]any, parent string, fields ...string) []string {
	value, ok := item[parent]
	if !ok || value == nil {
		return nil
	}
	child, ok := value.(map[string]any)
	if !ok {
		return []string{parent}
	}
	var missing []string
	for _, field := range fields {
		if value, ok := child[field]; !ok || value == nil {
			missing = append(missing, parent+"."+field)
		}
	}
	return missing
}

func missingNoteFields(item map[string]any) []string {
	missing := missingIfNil(item, "id", "platform_id", "platform", "entity", "media_type",
		"title", "description", "tags", "author", "published_at", "ip_location", "metrics",
		"media", "source_url")
	missing = append(missing, missingNested(item, "author", "id", "name")...)
	missing = append(missing, missingNested(item, "metrics", "likes", "comments", "favorites", "shares")...)
	if media, ok := item["media"].(map[string]any); ok && media != nil {
		missing = append(missing, missingIfNil(media, "cover_url")...)
		mediaType, _ := item["media_type"].(string)
		switch strings.ToLower(mediaType) {
		case "video":
			missing = append(missing, missingIfNil(media, "video")...)
			if video, ok := media["video"].(map[string]any); ok && video != nil {
				missing = append(missing, missingIfNil(video, "url")...)
			}
		case "image":
			missing = append(missing, missingIfNil(media, "images")...)
			if images, ok := media["images"].([]any); (!ok || len(images) == 0) && media["images"] != nil {
				missing = append(missing, "media.images")
			}
		}
	}
	return missing
}

func missingCommentFields(item map[string]any) []string {
	missing := missingIfNil(item, "id", "platform_id", "platform", "entity", "note_id",
		"author", "content", "likes", "published_at_text", "is_author", "source_url")
	missing = append(missing, missingNested(item, "author", "id", "name")...)
	return missing
}

func missingWechatVideoFields(item map[string]any) []string {
	missing := missingIfNil(item, "id", "platform_id", "platform", "entity", "media_type",
		"title", "description", "status", "author", "published_at", "url", "cover_url",
		"metrics", "source_url")
	missing = append(missing, missingNested(item, "author", "id", "name")...)
	missing = append(missing, missingNested(item, "metrics", "views", "likes", "comments", "shares", "favorites")...)
	return missing
}

const noteSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "xiaohongshu.note v1",
  "type": "object",
  "additionalProperties": false,
  "required": ["id","platform_id","platform","entity","media_type","title","description","tags","author","published_at","published_at_text","ip_location","metrics","media","source_url"],
  "properties": {
    "id": {"type": "string"},
    "platform_id": {"type": "string"},
    "platform": {"const": "xiaohongshu"},
    "entity": {"const": "note"},
    "media_type": {"type": ["string","null"], "enum": ["video","image",null]},
    "title": {"type": ["string","null"]},
    "description": {"type": ["string","null"]},
    "tags": {"type": ["array","null"], "items": {"type": "string"}},
    "author": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["id","name","avatar_url"],
      "properties": {
        "id": {"type": ["string","null"]},
        "name": {"type": ["string","null"]},
        "avatar_url": {"type": ["string","null"]}
      }
    },
    "published_at": {"type": ["string","null"], "format": "date-time"},
    "published_at_text": {"type": ["string","null"]},
    "ip_location": {"type": ["string","null"]},
    "metrics": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["likes","comments","favorites","shares","views"],
      "properties": {
        "likes": {"$ref": "#/definitions/metricOrNull"},
        "comments": {"$ref": "#/definitions/metricOrNull"},
        "favorites": {"$ref": "#/definitions/metricOrNull"},
        "shares": {"$ref": "#/definitions/metricOrNull"},
        "views": {"$ref": "#/definitions/metricOrNull"}
      }
    },
    "media": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["cover_url","images","video"],
      "properties": {
        "cover_url": {"type": ["string","null"]},
        "images": {"type": ["array","null"], "items": {"$ref": "#/definitions/image"}},
        "video": {"$ref": "#/definitions/videoOrNull"}
      }
    },
    "source_url": {"type": ["string","null"]}
  },
  "definitions": {
    "metric": {
      "type": "object",
      "additionalProperties": false,
      "required": ["value","raw","unit"],
      "properties": {
        "value": {"type": ["integer","null"]},
        "raw": {"type": "string"},
        "unit": {"type": "string"}
      }
    },
    "metricOrNull": {"oneOf": [{"$ref": "#/definitions/metric"}, {"type": "null"}]},
    "image": {
      "type": "object",
      "additionalProperties": false,
      "required": ["url","width","height"],
      "properties": {
        "url": {"type": ["string","null"]},
        "width": {"type": ["integer","null"]},
        "height": {"type": ["integer","null"]}
      }
    },
    "video": {
      "type": "object",
      "additionalProperties": false,
      "required": ["url","backup_urls","width","height","codec","format","bitrate","default"],
      "properties": {
        "url": {"type": ["string","null"]},
        "backup_urls": {"type": "array", "items": {"type": "string"}},
        "width": {"type": ["integer","null"]},
        "height": {"type": ["integer","null"]},
        "codec": {"type": ["string","null"]},
        "format": {"type": ["string","null"]},
        "bitrate": {"type": ["integer","null"]},
        "default": {"type": "boolean"}
      }
    },
    "videoOrNull": {"oneOf": [{"$ref": "#/definitions/video"}, {"type": "null"}]}
  }
}`

const commentSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "xiaohongshu.comment v1",
  "type": "object",
  "additionalProperties": false,
  "required": ["id","platform_id","platform","entity","note_id","parent_id","author","content","likes","published_at_text","location","is_author","source_url"],
  "properties": {
    "id": {"type": "string"},
    "platform_id": {"type": "string"},
    "platform": {"const": "xiaohongshu"},
    "entity": {"const": "comment"},
    "note_id": {"type": ["string","null"]},
    "parent_id": {"type": ["string","null"]},
    "author": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["id","name","avatar_url"],
      "properties": {
        "id": {"type": ["string","null"]},
        "name": {"type": ["string","null"]},
        "avatar_url": {"type": ["string","null"]}
      }
    },
    "content": {"type": ["string","null"]},
    "likes": {"$ref": "#/definitions/metricOrNull"},
    "published_at_text": {"type": ["string","null"]},
    "location": {"type": ["string","null"]},
    "is_author": {"type": ["boolean","null"]},
    "source_url": {"type": ["string","null"]}
  },
  "definitions": {
    "metric": {
      "type": "object",
      "additionalProperties": false,
      "required": ["value","raw","unit"],
      "properties": {
        "value": {"type": ["integer","null"]},
        "raw": {"type": "string"},
        "unit": {"type": "string"}
      }
    },
    "metricOrNull": {"oneOf": [{"$ref": "#/definitions/metric"}, {"type": "null"}]}
  }
}`

const wechatVideoSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "wechat.video v1",
  "type": "object",
  "additionalProperties": false,
  "required": ["id","platform_id","platform","entity","media_type","title","short_title","description","status","author","published_at","url","cover_url","metrics","source_url"],
  "properties": {
    "id": {"type": "string"},
    "platform_id": {"type": "string"},
    "platform": {"const": "wechat"},
    "entity": {"const": "video"},
    "media_type": {"const": "video"},
    "title": {"type": ["string","null"]},
    "short_title": {"type": ["string","null"]},
    "description": {"type": ["string","null"]},
    "status": {"type": ["string","null"]},
    "author": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["id","name","avatar_url"],
      "properties": {
        "id": {"type": ["string","null"]},
        "name": {"type": ["string","null"]},
        "avatar_url": {"type": ["string","null"]}
      }
    },
    "published_at": {"type": ["string","null"], "format": "date-time"},
    "url": {"type": ["string","null"]},
    "cover_url": {"type": ["string","null"]},
    "metrics": {
      "type": ["object","null"],
      "additionalProperties": false,
      "required": ["likes","comments","favorites","shares","views"],
      "properties": {
        "likes": {"$ref": "#/definitions/metricOrNull"},
        "comments": {"$ref": "#/definitions/metricOrNull"},
        "favorites": {"$ref": "#/definitions/metricOrNull"},
        "shares": {"$ref": "#/definitions/metricOrNull"},
        "views": {"$ref": "#/definitions/metricOrNull"}
      }
    },
    "source_url": {"type": ["string","null"]}
  },
  "definitions": {
    "metric": {
      "type": "object",
      "additionalProperties": false,
      "required": ["value","raw","unit"],
      "properties": {
        "value": {"type": ["integer","null"]},
        "raw": {"type": "string"},
        "unit": {"type": "string"}
      }
    },
    "metricOrNull": {"oneOf": [{"$ref": "#/definitions/metric"}, {"type": "null"}]}
  }
}`
