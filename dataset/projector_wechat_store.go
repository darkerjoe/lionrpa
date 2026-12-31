// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/projector_wechat_store
// +----------------------------------------------------------------------
package dataset

import (
	"encoding/json"
	"time"
)

type wechatStoreOutput struct {
	SourceURL       string           `json:"source_url"`
	SourceURLs      []string         `json:"source_urls"`
	CapturedAt      time.Time        `json:"captured_at"`
	WorkflowVersion string           `json:"workflow_version"`
	Truncated       bool             `json:"truncated"`
	TotalCount      int              `json:"total_count"`
	Period          string           `json:"period"`
	PeriodStart     string           `json:"period_start"`
	PeriodEnd       string           `json:"period_end"`
	Records         []map[string]any `json:"records"`
}

func projectWechatLeaders(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out wechatStoreOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "wechat.leaders.crawl"
	env.Source.WorkflowVersion = out.WorkflowVersion
	env.Source.Platform = "wechat"
	env.Source.Mode = "store_agency"
	env.Source.SourceURL = out.SourceURL
	items := make([]map[string]any, 0, len(out.Records))
	for _, record := range out.Records {
		uid, _ := record["uid"].(string)
		if uid == "" {
			continue
		}
		items = append(items, map[string]any{
			"id": CanonicalID("wechat", "leader", uid), "platform_id": uid,
			"platform": "wechat", "entity": "leader", "title": record["title"],
			"period": out.Period, "period_start": out.PeriodStart, "period_end": out.PeriodEnd,
			"ds_gmv": record["dsGMV"], "ds_sales": record["dsSales"], "ds_agency": record["dsAgency"],
			"ds_product": record["dsProduct"], "ds_merchant": record["dsMerchant"], "ds_order": record["dsOrder"],
			"add_merchants": record["addMerchants"], "add_products": record["addProducts"],
			"pfison": record["pfison"], "cover_charge": record["coverCharge"],
			"source_url": out.SourceURL,
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetWechatLeader], items, intPtr(1), false))
	return env, nil
}

func projectWechatLeaderProducts(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out wechatStoreOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "wechat.leader_products.crawl"
	env.Source.WorkflowVersion = out.WorkflowVersion
	env.Source.Platform = "wechat"
	env.Source.Mode = "store_agency"
	env.Source.SourceURL = out.SourceURL
	items := make([]map[string]any, 0, len(out.Records))
	for _, record := range out.Records {
		uid, _ := record["uid"].(string)
		if uid == "" {
			continue
		}
		items = append(items, map[string]any{
			"id": CanonicalID("wechat", "leader_product", uid), "platform_id": uid,
			"platform": "wechat", "entity": "leader_product", "title": record["title"],
			"image_url": record["imageUrl"], "price": record["price"],
			"leader_id": record["leaderId"], "merchant_id": record["merchantId"],
			"merchant_name": record["merchantName"], "merchant_logo": record["merchantLogo"],
			"head_supplier_id": record["headSupplierId"], "head_supplier_name": record["headSupplierName"],
			"head_supplier_item_link": record["headSupplierItemLink"], "sales_text": record["salesText"],
			"sales_volume": record["salesVolume"], "promotion_time": record["promotionTime"],
			"commission_mode": record["commissionMode"], "commission_rate": record["commissionRate"],
			"public_commission_rate": record["publicCommissionRate"], "commission_type": record["commissionType"],
			"commission_amount": record["commissionAmount"], "commission_tag": record["commissionTag"],
			"service_fee_rate": record["serviceFeeRate"], "estimated_service_fee": record["estimatedServiceFee"],
			"monthly_sales": record["monthlySales"], "finder_count": record["finderCount"],
			"is_brand_good_product": record["isBrandGoodProduct"],
			"is_hot_brand_product":  record["isHotBrandProduct"], "tags": record["tags"],
			"source_url": out.SourceURL,
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetWechatLeaderProduct], items, intPtr(out.TotalCount), out.Truncated))
	return env, nil
}

func projectWechatMerchants(raw json.RawMessage, env Envelope, defs map[string]Definition) (Envelope, error) {
	var out wechatStoreOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return Envelope{}, err
	}
	env.CollectedAt = out.CapturedAt
	env.Source.Workflow = "wechat.merchants.crawl"
	env.Source.WorkflowVersion = out.WorkflowVersion
	env.Source.Platform = "wechat"
	env.Source.Mode = "store_merchant"
	env.Source.SourceURL = out.SourceURL
	items := make([]map[string]any, 0, len(out.Records))
	for _, record := range out.Records {
		uid, _ := record["uid"].(string)
		if uid == "" {
			continue
		}
		items = append(items, map[string]any{
			"id": CanonicalID("wechat", "merchant", uid), "platform_id": uid,
			"platform": "wechat", "entity": "merchant", "title": record["title"],
			"logo": record["logo"], "experience_score": record["experienceScore"],
			"sales_volume": record["salesVolume"], "duration": record["duration"],
			"duration_text": record["durationText"], "is_brand": record["isBrand"],
			"product_count": record["productCount"], "single_sales_volume": record["singleSalesVolume"],
			"single_evaluation": record["singleEvaluation"], "goods_pages_scanned": record["goodsPagesScanned"],
			"goods_pages_total": record["goodsPagesTotal"], "source_urls": out.SourceURLs,
			"source_url": out.SourceURL,
		})
	}
	env.Datasets = append(env.Datasets, makeDataset(defs[DatasetWechatMerchant], items, intPtr(1), false))
	return env, nil
}
