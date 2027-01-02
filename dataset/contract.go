// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/contract
// +----------------------------------------------------------------------
// Package dataset defines the workflow-independent collection result
// contract and the canonical entity store.
package dataset

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	// ContractVersion is the public collection envelope version.
	ContractVersion = "lionrpa.collection/v1"

	// DatasetXiaohongshuNote is a normalized Xiaohongshu note.
	DatasetXiaohongshuNote = "xiaohongshu.note"
	// DatasetXiaohongshuComment is a normalized Xiaohongshu comment or reply.
	DatasetXiaohongshuComment = "xiaohongshu.comment"
	// DatasetWechatCreator is a normalized WeChat Channels creator profile.
	DatasetWechatCreator = "wechat.creator"
	// DatasetWechatVideo is a normalized WeChat Channels video.
	DatasetWechatVideo = "wechat.video"
	// DatasetWechatComment is a normalized WeChat Channels comment or reply.
	DatasetWechatComment = "wechat.comment"
	// DatasetWechatLeader is a WeChat store leader (机构/团长) record.
	DatasetWechatLeader = "wechat.leader"
	// DatasetWechatLeaderProduct is a WeChat store leader-product record.
	DatasetWechatLeaderProduct = "wechat.leader_product"
	// DatasetWechatMerchant is a WeChat store merchant record.
	DatasetWechatMerchant = "wechat.merchant"
)

// Source describes where an observation came from. Workflow fields are
// provenance only and are not part of the data contract semantics.
type Source struct {
	Workflow        string   `json:"workflow,omitempty"`
	WorkflowVersion string   `json:"workflow_version,omitempty"`
	Workflows       []string `json:"workflows,omitempty"`
	Platform        string   `json:"platform,omitempty"`
	AccountID       string   `json:"account_id,omitempty"`
	Mode            string   `json:"mode,omitempty"`
	SourceURL       string   `json:"source_url,omitempty"`
}

// Coverage describes how complete a dataset response is.
type Coverage struct {
	Returned      int      `json:"returned"`
	Total         *int     `json:"total"`
	Truncated     bool     `json:"truncated"`
	Complete      bool     `json:"complete"`
	MissingFields []string `json:"missing_fields"`
	Errors        []string `json:"errors,omitempty"`
}

// Dataset is one named, versioned collection of canonical items.
type Dataset struct {
	Name          string           `json:"dataset"`
	SchemaVersion string           `json:"schema_version"`
	Coverage      Coverage         `json:"coverage"`
	Items         []map[string]any `json:"items"`
}

// Envelope is the standard multi-dataset result envelope.
type Envelope struct {
	Contract    string    `json:"contract"`
	CollectedAt time.Time `json:"collected_at"`
	Source      Source    `json:"source,omitempty"`
	Datasets    []Dataset `json:"datasets"`
}

// Definition describes one versioned canonical dataset.
type Definition struct {
	Name          string
	SchemaVersion string
	Schema        json.RawMessage
	Normalize     func(map[string]any) map[string]any
	MissingFields func(map[string]any) []string
}

// CanonicalID builds a stable, namespaced entity ID.
func CanonicalID(platform, entity, platformID string) string {
	return strings.ToLower(strings.TrimSpace(platform)) + ":" +
		strings.ToLower(strings.TrimSpace(entity)) + ":" + strings.TrimSpace(platformID)
}

// Now returns the current UTC collection time.
func Now() time.Time { return time.Now().UTC() }

// DefinitionsV1 returns the frozen v1 contract definitions.
func DefinitionsV1() map[string]Definition {
	return map[string]Definition{
		DatasetXiaohongshuNote:     noteDefinition(),
		DatasetXiaohongshuComment:  commentDefinition(),
		DatasetWechatCreator:       wechatCreatorDefinition(),
		DatasetWechatVideo:         wechatVideoDefinition(),
		DatasetWechatComment:       wechatCommentDefinition(),
		DatasetWechatLeader:        wechatLeaderDefinition(),
		DatasetWechatLeaderProduct: wechatLeaderProductDefinition(),
		DatasetWechatMerchant:      wechatMerchantDefinition(),
	}
}

// Metric is the canonical representation of a platform count.
// Value is nil when the platform does not expose a numeric count.
type Metric struct {
	Value *int64 `json:"value"`
	Raw   string `json:"raw"`
	Unit  string `json:"unit"`
}

// Author is a canonical author reference.
type Author struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// Image is a canonical image descriptor.
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// VideoMedia is a canonical video stream descriptor.
type VideoMedia struct {
	URL        string   `json:"url"`
	BackupURLs []string `json:"backup_urls"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Codec      string   `json:"codec"`
	Format     string   `json:"format"`
	Bitrate    int64    `json:"bitrate"`
	Default    bool     `json:"default"`
}

func noteDefinition() Definition {
	return Definition{
		Name:          DatasetXiaohongshuNote,
		SchemaVersion: "1.0.0",
		Schema:        json.RawMessage(noteSchema),
		Normalize:     normalizeNote,
		MissingFields: missingNoteFields,
	}
}

func commentDefinition() Definition {
	return Definition{
		Name:          DatasetXiaohongshuComment,
		SchemaVersion: "1.0.0",
		Schema:        json.RawMessage(commentSchema),
		Normalize:     normalizeComment,
		MissingFields: missingCommentFields,
	}
}

func wechatVideoDefinition() Definition {
	return Definition{
		Name:          DatasetWechatVideo,
		SchemaVersion: "1.0.0",
		Schema:        json.RawMessage(wechatVideoSchema),
		Normalize:     normalizeWechatVideo,
		MissingFields: missingWechatVideoFields,
	}
}
