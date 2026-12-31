// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/schema_wechat_store
// +----------------------------------------------------------------------
package dataset

import "encoding/json"

type simpleField struct {
	Name     string
	Type     string
	ItemType string
	Required bool
}

func simpleDefinition(name, version string, fields []simpleField, extraMissing func(map[string]any) []string) Definition {
	required := make([]string, 0, len(fields))
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
		if field.Required {
			required = append(required, field.Name)
		}
	}
	missing := func(item map[string]any) []string {
		result := missingIfNil(item, required...)
		if extraMissing != nil {
			result = append(result, extraMissing(item)...)
		}
		return result
	}
	return Definition{
		Name:          name,
		SchemaVersion: version,
		Schema:        simpleSchema(name+" v"+version, fields),
		Normalize: func(item map[string]any) map[string]any {
			ensureKeys(item, names...)
			return item
		},
		MissingFields: missing,
	}
}

func simpleSchema(title string, fields []simpleField) json.RawMessage {
	properties := make(map[string]any, len(fields))
	required := make([]string, 0, len(fields))
	for _, field := range fields {
		property := map[string]any{"type": []string{field.Type, "null"}}
		if field.Type == "array" && field.ItemType != "" {
			property["items"] = map[string]any{"type": field.ItemType}
		}
		properties[field.Name] = property
		if field.Required {
			required = append(required, field.Name)
		}
	}
	document := map[string]any{
		"$schema":              "http://json-schema.org/draft-07/schema#",
		"title":                title,
		"type":                 "object",
		"additionalProperties": false,
		"required":             required,
		"properties":           properties,
	}
	data, _ := json.Marshal(document)
	return data
}

func wechatLeaderDefinition() Definition {
	return simpleDefinition(DatasetWechatLeader, "1.0.0", []simpleField{
		{Name: "id", Type: "string", Required: true},
		{Name: "platform_id", Type: "string", Required: true},
		{Name: "platform", Type: "string", Required: true},
		{Name: "entity", Type: "string", Required: true},
		{Name: "title", Type: "string", Required: true},
		{Name: "period", Type: "string", Required: true},
		{Name: "period_start", Type: "string", Required: true},
		{Name: "period_end", Type: "string", Required: true},
		{Name: "ds_gmv", Type: "number", Required: true},
		{Name: "ds_sales", Type: "number", Required: true},
		{Name: "ds_agency", Type: "number", Required: true},
		{Name: "ds_product", Type: "number", Required: true},
		{Name: "ds_merchant", Type: "number", Required: true},
		{Name: "ds_order", Type: "number", Required: true},
		{Name: "add_merchants", Type: "number", Required: true},
		{Name: "add_products", Type: "number", Required: true},
		{Name: "pfison", Type: "number", Required: true},
		{Name: "cover_charge", Type: "number", Required: true},
		{Name: "source_url", Type: "string", Required: true},
	}, nil)
}

func wechatLeaderProductDefinition() Definition {
	return simpleDefinition(DatasetWechatLeaderProduct, "1.0.0", []simpleField{
		{Name: "id", Type: "string", Required: true},
		{Name: "platform_id", Type: "string", Required: true},
		{Name: "platform", Type: "string", Required: true},
		{Name: "entity", Type: "string", Required: true},
		{Name: "title", Type: "string", Required: true},
		{Name: "image_url", Type: "string"},
		{Name: "price", Type: "number"},
		{Name: "leader_id", Type: "string", Required: true},
		{Name: "merchant_id", Type: "string", Required: true},
		{Name: "merchant_name", Type: "string", Required: true},
		{Name: "merchant_logo", Type: "string"},
		{Name: "head_supplier_id", Type: "string"},
		{Name: "head_supplier_name", Type: "string"},
		{Name: "head_supplier_item_link", Type: "string"},
		{Name: "sales_text", Type: "string", Required: true},
		{Name: "sales_volume", Type: "number", Required: true},
		{Name: "promotion_time", Type: "string", Required: true},
		{Name: "commission_mode", Type: "string", Required: true},
		{Name: "commission_rate", Type: "string", Required: true},
		{Name: "public_commission_rate", Type: "string"},
		{Name: "commission_type", Type: "string", Required: true},
		{Name: "commission_amount", Type: "number", Required: true},
		{Name: "commission_tag", Type: "string", Required: true},
		{Name: "service_fee_rate", Type: "string", Required: true},
		{Name: "estimated_service_fee", Type: "number", Required: true},
		{Name: "monthly_sales", Type: "string", Required: true},
		{Name: "finder_count", Type: "integer", Required: true},
		{Name: "is_brand_good_product", Type: "integer", Required: true},
		{Name: "is_hot_brand_product", Type: "integer", Required: true},
		{Name: "tags", Type: "array", ItemType: "string"},
		{Name: "source_url", Type: "string", Required: true},
	}, nil)
}

func wechatMerchantDefinition() Definition {
	return simpleDefinition(DatasetWechatMerchant, "1.0.0", []simpleField{
		{Name: "id", Type: "string", Required: true},
		{Name: "platform_id", Type: "string", Required: true},
		{Name: "platform", Type: "string", Required: true},
		{Name: "entity", Type: "string", Required: true},
		{Name: "title", Type: "string", Required: true},
		{Name: "logo", Type: "string", Required: true},
		{Name: "experience_score", Type: "string", Required: true},
		{Name: "sales_volume", Type: "number", Required: true},
		{Name: "duration", Type: "integer"},
		{Name: "duration_text", Type: "string"},
		{Name: "is_brand", Type: "integer", Required: true},
		{Name: "product_count", Type: "integer", Required: true},
		{Name: "single_sales_volume", Type: "integer", Required: true},
		{Name: "single_evaluation", Type: "integer", Required: true},
		{Name: "goods_pages_scanned", Type: "integer", Required: true},
		{Name: "goods_pages_total", Type: "integer", Required: true},
		{Name: "source_urls", Type: "array", ItemType: "string"},
		{Name: "source_url", Type: "string", Required: true},
	}, func(item map[string]any) []string {
		if item["duration"] == nil && item["duration_text"] == nil {
			return []string{"duration|duration_text"}
		}
		return nil
	})
}
