// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/schema_wechat_comment
// +----------------------------------------------------------------------
package dataset

import "encoding/json"

func normalizeWechatComment(item map[string]any) map[string]any {
	ensureKeys(item, "id", "platform_id", "platform", "entity", "video_id", "parent_id",
		"author", "content", "likes", "published_at", "is_author", "location", "source_url")
	ensureMapField(item, "author", "id", "name", "avatar_url")
	ensureMetric(item["likes"])
	return item
}

func missingWechatCommentFields(item map[string]any) []string {
	missing := missingIfNil(item, "id", "platform_id", "platform", "entity", "video_id",
		"author", "content", "likes", "published_at", "source_url")
	missing = append(missing, missingNested(item, "author", "id", "name")...)
	return missing
}

func wechatCommentDefinition() Definition {
	return Definition{
		Name:          DatasetWechatComment,
		SchemaVersion: "1.0.0",
		Schema:        json.RawMessage(wechatCommentSchema),
		Normalize:     normalizeWechatComment,
		MissingFields: missingWechatCommentFields,
	}
}

const wechatCommentSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "wechat.comment v1",
  "type": "object",
  "additionalProperties": false,
  "required": ["id","platform_id","platform","entity","video_id","parent_id","author","content","likes","published_at","source_url"],
  "properties": {
    "id": {"type": "string"},
    "platform_id": {"type": "string"},
    "platform": {"const": "wechat"},
    "entity": {"const": "comment"},
    "video_id": {"type": ["string","null"]},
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
    "published_at": {"type": ["string","null"], "format": "date-time"},
    "is_author": {"type": ["boolean","null"]},
    "location": {"type": ["string","null"]},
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
