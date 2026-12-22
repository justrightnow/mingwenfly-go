// Package importer normalizes arbitrary bill CSV files into the canonical
// transaction fields used by the import workbench.
package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

// Fields are the canonical columns accepted by the import workbench.
var Fields = []string{
	"date", "type", "source_account", "destination_account", "amount", "currency",
	"description", "category", "budget", "notes", "external_id", "cleared", "reconciled", "tags",
}

// RequiredFields must be mapped before a row can be imported.
var RequiredFields = []string{"date", "source_account", "destination_account", "amount"}

// FieldLabels are user-facing labels for the mapping UI and API metadata.
var FieldLabels = map[string]string{
	"date":                "日期",
	"type":                "类型",
	"source_account":      "付款/转出账户",
	"destination_account": "收款/支出账户",
	"amount":              "金额",
	"currency":            "币种",
	"description":         "描述/商户",
	"category":            "分类",
	"budget":              "预算",
	"notes":               "备注",
	"external_id":         "外部流水号",
	"cleared":             "已清账",
	"reconciled":          "已对账",
	"tags":                "标签",
}

var fieldPreferences = map[string][]string{
	"date": {
		"date", "交易时间", "交易日期", "记账日期", "入账日期", "date_transaction",
		"transaction_date", "tx_date", "日期", "时间",
	},
	"type": {
		"type", "transaction_type", "收/支", "收支", "交易方向", "类型", "支出/收入",
	},
	"source_account": {
		"source_account", "source_id", "from_account", "from_account_id", "account_from",
		"source", "付款方式", "收/付款方式", "支付方式", "付款账户", "转出账户", "来源账户",
	},
	"destination_account": {
		"destination_account", "target_account", "target_id", "to_account", "to_account_id",
		"account_to", "destination", "target", "收款账户", "转入账户", "对方账户", "目标账户",
	},
	"amount": {
		"amount", "amount_numeric", "amount_num", "金额", "金额(元)", "金额（元）",
		"交易金额", "人民币金额", "发生额",
	},
	"currency": {
		"currency", "currency_code", "币种", "货币", "币别",
	},
	"description": {
		"description", "交易摘要", "摘要", "商品说明", "商品", "交易对方", "商户名称",
		"交易说明", "merchant", "payee",
	},
	"category": {
		"category", "category_id", "category_name", "交易分类", "分类", "类别", "交易类型",
	},
	"budget": {
		"budget", "budget_id", "budget_name", "预算",
	},
	"notes": {
		"notes", "note", "备注", "说明",
	},
	"external_id": {
		"external_id", "externalid", "交易订单号", "交易单号", "商户单号", "订单号",
		"交易流水号", "流水号", "外部id",
	},
	"cleared": {
		"cleared", "交易状态", "当前状态", "状态", "status",
	},
	"reconciled": {
		"reconciled", "对账状态",
	},
	"tags": {
		"tags", "tag", "tag_names", "标签",
	},
}

// NormalizeHeader canonicalizes a CSV header for matching.
func NormalizeHeader(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	s = strings.ReplaceAll(s, "（", "(")
	s = strings.ReplaceAll(s, "）", ")")
	return s
}

// SuggestMapping guesses canonical -> source header names from common bill
// headers (Firefly III, Alipay, WeChat, bank exports).
func SuggestMapping(headers []string) map[string]string {
	out := map[string]string{}
	used := make([]bool, len(headers))
	norm := make([]string, len(headers))
	for i, h := range headers {
		norm[i] = NormalizeHeader(h)
	}
	for _, field := range Fields {
		for _, pref := range fieldPreferences[field] {
			want := NormalizeHeader(pref)
			found := false
			for i, h := range headers {
				if used[i] || norm[i] != want {
					continue
				}
				out[field] = h
				used[i] = true
				found = true
				break
			}
			if found {
				break
			}
		}
	}
	return out
}

// ParsedRow is one normalized bill row.
type ParsedRow struct {
	Date               string    `json:"date"`
	Type               string    `json:"type"`
	SourceAccount      string    `json:"source_account"`
	DestinationAccount string    `json:"destination_account"`
	Amount             string    `json:"amount"`
	Currency           string    `json:"currency"`
	Description        string    `json:"description"`
	Category           string    `json:"category"`
	Budget             string    `json:"budget"`
	Notes              string    `json:"notes"`
	ExternalID         string    `json:"external_id"`
	Cleared            bool      `json:"cleared"`
	Reconciled         bool      `json:"reconciled"`
	Tags               []string  `json:"tags,omitempty"`
	DateValue          time.Time `json:"-"`
}

// Row is one parsed CSV row with row-level errors and skip state.
type Row struct {
	RowNumber  int               `json:"row_number"`
	Raw        map[string]string `json:"raw,omitempty"`
	Parsed     ParsedRow         `json:"parsed"`
	Errors     []string          `json:"errors,omitempty"`
	Skip       bool              `json:"skip,omitempty"`
	SkipReason string            `json:"skip_reason,omitempty"`
}

// Result is the parsed CSV document.
type Result struct {
	Headers          []string          `json:"headers"`
	SuggestedMapping map[string]string `json:"suggested_mapping"`
	Mapping          map[string]string `json:"mapping"`
	MissingFields    []string          `json:"missing_fields,omitempty"`
	Rows             []Row             `json:"rows"`
	TotalRows        int               `json:"total_rows"`
}

// Options controls mapping and fallback values for a parse.
type Options struct {
	Mapping      map[string]string
	Defaults     map[string]string
	TypeDefaults map[string]map[string]string
}

// Parse reads CSV bytes using a mapping only.
func Parse(data []byte, mapping map[string]string) (Result, error) {
	return ParseWithOptions(data, Options{Mapping: mapping})
}

// ParseWithOptions reads CSV bytes using an explicit canonical -> header
// mapping plus optional constant fallbacks. When Mapping is nil, SuggestMapping
// is used. A partial mapping is merged over the suggestion; an explicitly empty
// value clears a field. TypeDefaults is keyed by normalized transaction type
// (withdrawal/deposit/transfer/...) and applied before Defaults.
func ParseWithOptions(data []byte, opts Options) (Result, error) {
	mapping := opts.Mapping
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	cr.LazyQuotes = true
	records, err := cr.ReadAll()
	if err != nil {
		return Result{}, err
	}
	if len(records) == 0 {
		return Result{}, fmt.Errorf("CSV 文件为空")
	}
	headers := make([]string, len(records[0]))
	for i, h := range records[0] {
		headers[i] = strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))
	}
	suggested := SuggestMapping(headers)
	active := make(map[string]string, len(suggested))
	for k, v := range suggested {
		active[k] = v
	}
	if mapping != nil {
		for _, field := range Fields {
			if value, ok := mapping[field]; ok {
				if strings.TrimSpace(value) == "" {
					delete(active, field)
				} else {
					active[field] = value
				}
			}
		}
	}
	headerIndex := map[string]int{}
	normIndex := map[string]int{}
	for i, h := range headers {
		if _, exists := headerIndex[h]; !exists {
			headerIndex[h] = i
		}
		n := NormalizeHeader(h)
		if _, exists := normIndex[n]; !exists {
			normIndex[n] = i
		}
	}
	indexFor := func(field string) int {
		header := strings.TrimSpace(active[field])
		if header == "" {
			return -1
		}
		if i, ok := headerIndex[header]; ok {
			return i
		}
		if i, ok := normIndex[NormalizeHeader(header)]; ok {
			return i
		}
		return -1
	}
	missing := make([]string, 0)
	hasFallback := func(field string) bool {
		if strings.TrimSpace(opts.Defaults[field]) != "" {
			return true
		}
		for _, td := range opts.TypeDefaults {
			if strings.TrimSpace(td[field]) != "" {
				return true
			}
		}
		return false
	}
	for _, field := range RequiredFields {
		if indexFor(field) < 0 && !hasFallback(field) {
			missing = append(missing, field)
		}
	}
	res := Result{
		Headers: headers, SuggestedMapping: suggested, Mapping: active,
		MissingFields: missing, Rows: make([]Row, 0, max(0, len(records)-1)),
	}
	for i, record := range records[1:] {
		if len(record) == 0 || strings.TrimSpace(strings.Join(record, "")) == "" {
			continue
		}
		line := i + 2
		raw := make(map[string]string, len(headers))
		for j, h := range headers {
			if j < len(record) {
				raw[h] = strings.TrimSpace(record[j])
			} else {
				raw[h] = ""
			}
		}
		get := func(field string) string {
			idx := indexFor(field)
			if idx < 0 || idx >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[idx])
		}
		row := Row{RowNumber: line, Raw: raw}
		row.Parsed.Date = get("date")
		row.Parsed.Type = get("type")
		row.Parsed.SourceAccount = get("source_account")
		row.Parsed.DestinationAccount = get("destination_account")
		row.Parsed.Amount = get("amount")
		row.Parsed.Currency = strings.ToUpper(get("currency"))
		row.Parsed.Description = get("description")
		row.Parsed.Category = get("category")
		row.Parsed.Budget = get("budget")
		row.Parsed.Notes = get("notes")
		row.Parsed.ExternalID = get("external_id")
		row.Parsed.Cleared = ParseBool(get("cleared"))
		row.Parsed.Reconciled = ParseBool(get("reconciled"))
		row.Parsed.Tags = SplitTags(get("tags"))

		rawType := row.Parsed.Type
		typ, skip, err := NormalizeType(rawType)
		if err != nil {
			row.Errors = append(row.Errors, err.Error())
		} else if skip {
			row.Skip = true
			row.SkipReason = fmt.Sprintf("跳过非收支类型 %q", strings.TrimSpace(rawType))
			row.Parsed.Type = ""
		} else {
			row.Parsed.Type = string(typ)
		}
		if !row.Skip {
			applyRowDefaults(&row.Parsed, row.Parsed.Type, opts)
		}

		if row.Parsed.Date == "" {
			row.Errors = append(row.Errors, "日期不能为空")
		} else if parsedDate, err := ParseDate(row.Parsed.Date); err != nil {
			row.Errors = append(row.Errors, err.Error())
		} else {
			row.Parsed.DateValue = parsedDate
			row.Parsed.Date = parsedDate.UTC().Format("2006-01-02")
		}

		if row.Parsed.SourceAccount == "" {
			row.Errors = append(row.Errors, "付款/转出账户不能为空")
		}
		if row.Parsed.DestinationAccount == "" {
			row.Errors = append(row.Errors, "收款/支出账户不能为空")
		}
		if row.Parsed.SourceAccount != "" && row.Parsed.SourceAccount == row.Parsed.DestinationAccount {
			row.Errors = append(row.Errors, "付款账户和收款账户不能相同")
		}

		if row.Parsed.Amount == "" {
			row.Errors = append(row.Errors, "金额不能为空")
		} else if amount, err := ParseAmount(row.Parsed.Amount); err != nil {
			row.Errors = append(row.Errors, err.Error())
		} else {
			row.Parsed.Amount = amount.String()
		}

		if row.Parsed.Currency == "" {
			row.Parsed.Currency = "CNY"
		}
		res.Rows = append(res.Rows, row)
	}
	res.TotalRows = len(res.Rows)
	return res, nil
}

func applyRowDefaults(row *ParsedRow, typ string, opts Options) {
	setIfEmpty := func(dst *string, value string) {
		if strings.TrimSpace(*dst) == "" {
			*dst = strings.TrimSpace(value)
		}
	}
	if td, ok := opts.TypeDefaults[typ]; ok {
		setIfEmpty(&row.SourceAccount, td["source_account"])
		setIfEmpty(&row.DestinationAccount, td["destination_account"])
		setIfEmpty(&row.Currency, td["currency"])
		setIfEmpty(&row.Category, td["category"])
		setIfEmpty(&row.Budget, td["budget"])
		setIfEmpty(&row.Notes, td["notes"])
		setIfEmpty(&row.Description, td["description"])
	}
	if opts.Defaults != nil {
		setIfEmpty(&row.SourceAccount, opts.Defaults["source_account"])
		setIfEmpty(&row.DestinationAccount, opts.Defaults["destination_account"])
		setIfEmpty(&row.Currency, opts.Defaults["currency"])
		setIfEmpty(&row.Category, opts.Defaults["category"])
		setIfEmpty(&row.Budget, opts.Defaults["budget"])
		setIfEmpty(&row.Notes, opts.Defaults["notes"])
		setIfEmpty(&row.Description, opts.Defaults["description"])
	}
	if row.Currency != "" {
		row.Currency = strings.ToUpper(row.Currency)
	}
}

// NormalizeType maps bill type labels (English, Firefly III and Chinese
// statements) to a transaction type. skip=true marks non-income/non-expense
// rows such as Alipay "不计收支".
func NormalizeType(raw string) (domain.TransactionType, bool, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "", "withdrawal", "expense", "debit", "withdraw", "支出", "付款", "消费", "转出", "借", "借方":
		return domain.TxWithdrawal, false, nil
	case "deposit", "revenue", "income", "credit", "收入", "收款", "退款", "转入", "贷", "贷方":
		return domain.TxDeposit, false, nil
	case "transfer", "转账", "还款", "提现", "充值", "内部转账", "划转":
		return domain.TxTransfer, false, nil
	case "opening_balance", "opening", "opening balance", "期初余额", "期初":
		return domain.TxOpening, false, nil
	case "reconciliation", "reconcile", "对账", "余额调整":
		return domain.TxReconciliation, false, nil
	case "不计收支", "中性交易", "不计入收支", "其他", "skip":
		return "", true, nil
	default:
		return "", false, fmt.Errorf("无法识别的交易类型 %q", strings.TrimSpace(raw))
	}
}

// ParseBool recognizes common English and Chinese success/flag labels.
func ParseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "y", "cleared", "reconciled", "是", "成功", "交易成功", "支付成功",
		"已完成", "已入账", "已结算", "已支付", "入账", "正常", "退款成功", "已退款":
		return true
	default:
		return false
	}
}

// ParseDate accepts the date shapes commonly exported by banks and payment
// apps and returns a UTC time.
func ParseDate(raw string) (time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, fmt.Errorf("日期不能为空")
	}
	layouts := []string{
		time.RFC3339, "2006-01-02", "2006-01-02 15:04:05", "2006-01-02 15:04",
		"2006/01/02", "2006/01/02 15:04:05", "2006/01/02 15:04",
		"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-1-2", "2006/1/2", "20060102",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析日期 %q（支持 YYYY-MM-DD、YYYY/MM/DD、YYYY-MM-DD HH:MM:SS 或 RFC3339）", raw)
}

// ParseAmount strips common currency symbols/commas, supports parentheses for
// negatives, and returns a positive decimal.
func ParseAmount(raw string) (decimal.Decimal, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return decimal.Zero, fmt.Errorf("金额不能为空")
	}
	negativeParens := false
	if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
		negativeParens = true
		value = strings.TrimSuffix(strings.TrimPrefix(value, "("), ")")
	}
	replacer := strings.NewReplacer(
		",", "", "，", "", " ", "", " ", "",
		"¥", "", "￥", "", "$", "", "€", "", "£", "", "元", "",
		"CNY", "", "RMB", "", "USD", "", "cny", "", "rmb", "", "usd", "",
	)
	value = replacer.Replace(value)
	value = strings.TrimSpace(value)
	if negativeParens && !strings.HasPrefix(value, "-") {
		value = "-" + value
	}
	if value == "" || value == "+" || value == "-" {
		return decimal.Zero, fmt.Errorf("金额 %q 无效", raw)
	}
	amount, err := decimal.NewFromString(value)
	if err != nil {
		return decimal.Zero, fmt.Errorf("金额 %q 无效: %w", raw, err)
	}
	amount = amount.Abs()
	if !amount.IsPositive() {
		return decimal.Zero, fmt.Errorf("金额必须大于 0")
	}
	return amount, nil
}

// SplitTags splits tag lists on common separators and removes duplicates.
func SplitTags(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '|' || r == '，' || r == '；' || r == '、'
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || seen[strings.ToLower(part)] {
			continue
		}
		seen[strings.ToLower(part)] = true
		out = append(out, part)
	}
	return out
}

// Fingerprint mirrors the exact duplicate key used by the CSV import API.
func Fingerprint(typ domain.TransactionType, sourceID, targetID, amount, currency string, date time.Time, description string) string {
	dec, err := decimal.NewFromString(amount)
	if err != nil {
		dec = decimal.Zero
	}
	return strings.Join([]string{
		string(typ), sourceID, targetID, dec.StringFixed(2), strings.ToUpper(currency),
		date.UTC().Format("2006-01-02"), strings.TrimSpace(description),
	}, "|")
}
