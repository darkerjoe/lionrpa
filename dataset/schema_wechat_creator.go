// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/schema_wechat_creator
package dataset

func wechatCreatorDefinition() Definition {
	return Definition{
		Name:          DatasetWechatCreator,
		SchemaVersion: "1.0.0",
		Schema:        []byte(wechatCreatorSchema),
		Normalize:     normalizeWechatCreator,
		MissingFields: missingWechatCreatorFields,
	}
}

func normalizeWechatCreator(item map[string]any) map[string]any {
	ensureKeys(item, "id", "platform_id", "platform", "entity", "name", "avatar_url",
		"bio", "followers", "video_count", "source_url")
	ensureMetric(item["followers"])
	ensureMetric(item["video_count"])
	return item
}

func missingWechatCreatorFields(item map[string]any) []string {
	return missingIfNil(item, "id", "platform_id", "platform", "entity", "name",
		"followers", "video_count", "source_url")
}

const wechatCreatorSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "wechat.creator v1",
  "type": "object",
  "additionalProperties": false,
  "required": ["id","platform_id","platform","entity","name","avatar_url","bio","followers","video_count","source_url"],
  "properties": {
    "id": {"type": "string"},
    "platform_id": {"type": "string"},
    "platform": {"const": "wechat"},
    "entity": {"const": "creator"},
    "name": {"type": ["string","null"]},
    "avatar_url": {"type": ["string","null"]},
    "bio": {"type": ["string","null"]},
    "followers": {"oneOf": [{"$ref": "#/definitions/metric"}, {"type": "null"}]},
    "video_count": {"oneOf": [{"$ref": "#/definitions/metric"}, {"type": "null"}]},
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
    }
  }
}`
