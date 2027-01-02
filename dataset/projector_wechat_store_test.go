// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/projector_wechat_store_test
// +----------------------------------------------------------------------
package dataset

import (
	"context"
	"testing"
)

func TestProjectWechatLeaders(t *testing.T) {
	raw := []byte(`{
	  "source":"rpa","data_type":"leaders","source_url":"https://store.weixin.qq.com/ec-agency/data/home",
	  "captured_at":"2026-12-30T19:09:45Z","workflow_version":"0.1.2","page_count":1,"period":"近30天",
	  "period_start":"2026-11-30","period_end":"2026-12-29",
	  "records":[{"addMerchants":8,"addProducts":64,"coverCharge":33186.81,"dsAgency":5,"dsGMV":162389.24,
	    "dsMerchant":13,"dsOrder":12523,"dsProduct":44,"dsSales":24,"pfison":1933,
	    "title":"子芳优选","uid":"wx48b1226cee7d64cb"}]
	}`)
	env, err := ProjectWorkflow("wechat.leaders.crawl", []byte(`{"account_id":"acc-1"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 1 || env.Datasets[0].Name != DatasetWechatLeader {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	item := env.Datasets[0].Items[0]
	if item["id"] != "wechat:leader:wx48b1226cee7d64cb" || item["ds_gmv"] != 162389.24 {
		t.Fatalf("item = %#v", item)
	}
	if !env.Datasets[0].Coverage.Complete {
		t.Fatalf("coverage = %#v", env.Datasets[0].Coverage)
	}
}

func TestProjectWechatLeaderProducts(t *testing.T) {
	raw := []byte(`{
	  "source":"rpa","data_type":"leader_products","source_url":"https://store.weixin.qq.com/ec-agency/goods/pool/target-goods",
	  "captured_at":"2026-12-30T19:35:17Z","workflow_version":"0.3.0","visible_count":1,"total_count":1,"truncated":false,
	  "records":[{"commissionAmount":0,"commissionMode":"机构自行分配佣金","commissionRate":"50%",
	    "commissionTag":"机构自行分配佣金","commissionType":"2","estimatedServiceFee":5.44,"finderCount":16,
	    "headSupplierId":"wx48b1226cee7d64cb","headSupplierItemLink":"weixinstorehs/27163302106931",
	    "headSupplierName":"子芳优选","imageUrl":"https://example.test/image","isBrandGoodProduct":0,
	    "isHotBrandProduct":0,"leaderId":"wx48b1226cee7d64cb","merchantId":"wx08255d5ca3a1690a",
	    "merchantLogo":"https://example.test/logo","merchantName":"承运网络","monthlySales":"252","price":9.9,
	    "promotionTime":"永久","publicCommissionRate":"50%","salesText":"已售卖 4558","salesVolume":4558,
	    "serviceFeeRate":"55%","tags":["包邮","先用后付"],"title":"花椒除螨喷雾清理环境衣物床品","uid":"10000076493302"}]
	}`)
	env, err := ProjectWorkflow("wechat.leader_products.crawl", []byte(`{"account_id":"acc-1"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 1 || env.Datasets[0].Name != DatasetWechatLeaderProduct {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	item := env.Datasets[0].Items[0]
	if item["id"] != "wechat:leader_product:10000076493302" || item["merchant_id"] != "wx08255d5ca3a1690a" {
		t.Fatalf("item = %#v", item)
	}
	if !env.Datasets[0].Coverage.Complete {
		t.Fatalf("coverage = %#v", env.Datasets[0].Coverage)
	}
}

func TestProjectWechatMerchants(t *testing.T) {
	raw := []byte(`{
	  "source":"rpa","data_type":"merchants","source_url":"https://store.weixin.qq.com/shop/setting/profile",
	  "source_urls":["https://store.weixin.qq.com/shop/home","https://store.weixin.qq.com/shop/setting/profile"],
	  "captured_at":"2026-12-30T17:18:19Z","workflow_version":"0.3.0","page_count":4,
	  "records":[{"duration":134,"experienceScore":"4.56","goodsPagesScanned":17,"goodsPagesTotal":17,
	    "isBrand":0,"logo":"https://example.test/logo","productCount":816,"salesVolume":103000,
	    "singleEvaluation":970,"singleSalesVolume":2253,"title":"哆哆发好物甄选","uid":"wx052a502bf26ec2dd"}]
	}`)
	env, err := ProjectWorkflow("wechat.merchants.crawl", []byte(`{"account_id":"acc-1"}`), raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Datasets) != 1 || env.Datasets[0].Name != DatasetWechatMerchant {
		t.Fatalf("datasets = %#v", env.Datasets)
	}
	item := env.Datasets[0].Items[0]
	if item["id"] != "wechat:merchant:wx052a502bf26ec2dd" || item["duration"] != float64(134) {
		t.Fatalf("item = %#v", item)
	}
	if !env.Datasets[0].Coverage.Complete {
		t.Fatalf("coverage = %#v", env.Datasets[0].Coverage)
	}
	store, err := OpenFileStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(context.Background(), env); err != nil {
		t.Fatalf("merchant with []string source_urls rejected: %v", err)
	}
}
