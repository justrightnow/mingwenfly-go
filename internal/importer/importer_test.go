package importer

import "testing"

func TestParseChineseHeadersAndDefaults(t *testing.T) {
	input := "交易时间,收/支,交易分类,交易对方,商品说明,金额,交易状态,交易订单号\n" +
		"2026-03-01 12:30:00,支出,餐饮,美团,午餐,\"¥1,200.50\",交易成功,ALI001\n" +
		"2026/03/02,收入,退款,商家,退款,10元,退款成功,ALI002\n" +
		"2026-03-03,不计收支,转账,自己,提现,100,交易成功,ALI003\n"
	res, err := ParseWithOptions([]byte(input), Options{
		Mapping: map[string]string{"source_account": ""},
		TypeDefaults: map[string]map[string]string{
			"withdrawal": {"source_account": "支付宝", "destination_account": "日常支出"},
			"deposit":    {"source_account": "支付宝", "destination_account": "其他收入"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.MissingFields) != 0 {
		t.Fatalf("missing fields: %v", res.MissingFields)
	}
	if res.Mapping["date"] != "交易时间" || res.Mapping["type"] != "收/支" || res.Mapping["category"] != "交易分类" ||
		res.Mapping["description"] != "商品说明" || res.Mapping["amount"] != "金额" || res.Mapping["cleared"] != "交易状态" ||
		res.Mapping["external_id"] != "交易订单号" {
		t.Fatalf("unexpected mapping: %+v", res.Mapping)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(res.Rows))
	}
	first := res.Rows[0]
	if len(first.Errors) != 0 {
		t.Fatalf("first row errors: %v", first.Errors)
	}
	if first.Parsed.Date != "2026-03-01" || first.Parsed.Type != "withdrawal" || first.Parsed.Amount != "1200.5" ||
		first.Parsed.SourceAccount != "支付宝" || first.Parsed.DestinationAccount != "日常支出" || !first.Parsed.Cleared {
		t.Fatalf("first row: %+v", first.Parsed)
	}
	second := res.Rows[1]
	if len(second.Errors) != 0 || second.Parsed.Type != "deposit" || second.Parsed.Date != "2026-03-02" ||
		second.Parsed.Amount != "10" || second.Parsed.DestinationAccount != "其他收入" {
		t.Fatalf("second row: %+v errors=%v", second.Parsed, second.Errors)
	}
	if !res.Rows[2].Skip {
		t.Fatalf("expected third row to be skipped: %+v", res.Rows[2])
	}
}

func TestParseAmountAndDateVariants(t *testing.T) {
	for _, raw := range []string{"¥1,234.56", "￥ 1 234.56 元", "(12.30)", "CNY 12.30"} {
		amount, err := ParseAmount(raw)
		if err != nil {
			t.Fatalf("ParseAmount(%q): %v", raw, err)
		}
		if !amount.IsPositive() {
			t.Fatalf("ParseAmount(%q) = %s, want positive", raw, amount)
		}
	}
	for _, raw := range []string{"2026-03-01", "2026/03/01", "2026-03-01 12:30:00", "2026-03-01T12:30:00+08:00"} {
		if _, err := ParseDate(raw); err != nil {
			t.Fatalf("ParseDate(%q): %v", raw, err)
		}
	}
	if _, err := ParseAmount("abc"); err == nil {
		t.Fatal("expected invalid amount error")
	}
	if _, err := ParseDate("not-a-date"); err == nil {
		t.Fatal("expected invalid date error")
	}
}
