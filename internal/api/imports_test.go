package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func multipartImportRequest(t *testing.T, h http.Handler, path, filename string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestImportWorkbenchPreviewCommitAndRollback(t *testing.T) {
	s, st := newTestServer(t)
	ctx := context.Background()
	alipay, err := st.CreateAccount(ctx, domain.Account{Name: "支付宝", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	expense, err := st.CreateAccount(ctx, domain.Account{Name: "日常支出", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	revenue, err := st.CreateAccount(ctx, domain.Account{Name: "其他收入", Type: domain.AccountRevenue, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	csvBody := strings.Join([]string{
		"交易时间,收/支,交易分类,交易对方,商品说明,收/付款方式,金额,交易状态,交易订单号,备注",
		"2026-03-01 12:30:00,支出,餐饮,美团,午餐,余额宝,¥32.50,交易成功,ALI001,午餐备注",
		"2026-03-02 09:00:00,收入,退款,商家,退款,余额宝,￥10.00,退款成功,ALI002,",
		"2026-03-03 10:00:00,不计收支,转账,自己,提现,余额宝,100.00,交易成功,ALI003,",
	}, "\n")
	fields := map[string]string{
		"mapping":       `{"source_account":""}`,
		"type_defaults": `{"withdrawal":{"source_account":"支付宝","destination_account":"日常支出"},"deposit":{"source_account":"支付宝","destination_account":"其他收入"}}`,
	}
	preview := multipartImportRequest(t, s.Router(), "/api/v1/imports/preview", "alipay.csv", []byte(csvBody), fields)
	if preview.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	var pv importPreviewResponse
	if err := json.Unmarshal(preview.Body.Bytes(), &pv); err != nil {
		t.Fatal(err)
	}
	if pv.TotalRows != 3 || pv.Summary.OK != 2 || pv.Summary.Skipped != 1 || pv.Summary.Errors != 0 {
		t.Fatalf("preview summary: %+v rows=%+v", pv.Summary, pv.Rows)
	}
	if pv.MissingFields != nil {
		t.Fatalf("unexpected missing fields: %v", pv.MissingFields)
	}
	if pv.Rows[0].Parsed.Type != "withdrawal" || pv.Rows[0].Parsed.Date != "2026-03-01" || pv.Rows[0].Parsed.Amount != "32.5" ||
		pv.Rows[0].Parsed.SourceAccount != "支付宝" || pv.Rows[0].Parsed.DestinationAccount != "日常支出" || !pv.Rows[0].Parsed.Cleared {
		t.Fatalf("unexpected first preview row: %+v", pv.Rows[0])
	}
	if pv.Rows[1].Parsed.Type != "deposit" || pv.Rows[1].Parsed.DestinationAccount != "其他收入" {
		t.Fatalf("unexpected deposit row: %+v", pv.Rows[1])
	}
	if pv.Rows[2].Status != "skip" {
		t.Fatalf("expected skip row: %+v", pv.Rows[2])
	}

	commit := multipartImportRequest(t, s.Router(), "/api/v1/imports", "alipay.csv", []byte(csvBody), fields)
	if commit.Code != http.StatusCreated {
		t.Fatalf("commit: %d %s", commit.Code, commit.Body.String())
	}
	var batch domain.ImportBatch
	if err := json.Unmarshal(commit.Body.Bytes(), &batch); err != nil {
		t.Fatal(err)
	}
	if batch.ImportedTransactions != 2 || batch.ImportedJournalLines != 4 || batch.SkippedRows != 1 || batch.ErrorCount != 0 {
		t.Fatalf("unexpected batch: %+v", batch)
	}
	if batch.Status != "completed" {
		t.Fatalf("status = %q", batch.Status)
	}
	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/imports/"+batch.ID, nil)
	detailW := httptest.NewRecorder()
	s.Router().ServeHTTP(detailW, detailReq)
	if detailW.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", detailW.Code, detailW.Body.String())
	}
	var detail domain.ImportBatch
	if err := json.Unmarshal(detailW.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Rows) != 3 || detail.Rows[0].Status != "imported" || detail.Rows[1].Status != "imported" || detail.Rows[2].Status != "skipped" {
		t.Fatalf("detail rows: %+v", detail.Rows)
	}
	if detail.Rows[0].TransactionGroupID == "" {
		t.Fatalf("missing transaction group id: %+v", detail.Rows[0])
	}

	accounts, err := st.ListAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	balances := map[string]string{}
	for _, a := range accounts {
		balances[a.ID] = a.Balance
	}
	if balances[alipay.ID] != "-22.50" || balances[expense.ID] != "32.50" || balances[revenue.ID] != "-10.00" {
		t.Fatalf("unexpected balances: alipay=%s expense=%s revenue=%s", balances[alipay.ID], balances[expense.ID], balances[revenue.ID])
	}

	// Re-importing the same file must skip the two already imported rows.
	again := multipartImportRequest(t, s.Router(), "/api/v1/imports", "alipay.csv", []byte(csvBody), fields)
	if again.Code != http.StatusCreated {
		t.Fatalf("re-import: %d %s", again.Code, again.Body.String())
	}
	var second domain.ImportBatch
	if err := json.Unmarshal(again.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if second.ImportedTransactions != 0 || second.SkippedDuplicates != 2 || second.SkippedRows != 1 {
		t.Fatalf("unexpected second batch: %+v", second)
	}

	// Rolling back the first batch restores balances and marks its groups deleted.
	rollbackReq := httptest.NewRequest(http.MethodPost, "/api/v1/imports/"+batch.ID+"/rollback", nil)
	rollbackW := httptest.NewRecorder()
	s.Router().ServeHTTP(rollbackW, rollbackReq)
	if rollbackW.Code != http.StatusOK {
		t.Fatalf("rollback: %d %s", rollbackW.Code, rollbackW.Body.String())
	}
	var rolled domain.ImportBatch
	if err := json.Unmarshal(rollbackW.Body.Bytes(), &rolled); err != nil {
		t.Fatal(err)
	}
	if rolled.Status != "rolled_back" {
		t.Fatalf("rolled status = %q", rolled.Status)
	}
	accounts, _ = st.ListAccounts(ctx)
	for _, a := range accounts {
		if a.Balance != "0.00" {
			t.Fatalf("balance after rollback %s = %s, want 0.00", a.Name, a.Balance)
		}
	}
	txs, err := st.ListTransactions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 0 {
		t.Fatalf("active transactions after rollback = %d, want 0", len(txs))
	}
}

func TestImportWorkbenchSuspectedCrossChannelDuplicate(t *testing.T) {
	s, st := newTestServer(t)
	ctx := context.Background()
	alipay, _ := st.CreateAccount(ctx, domain.Account{Name: "支付宝", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	card, _ := st.CreateAccount(ctx, domain.Account{Name: "信用卡", Type: domain.AccountCreditCard, Currency: "CNY", IncludeNetWorth: true, Active: true})
	expense, _ := st.CreateAccount(ctx, domain.Account{Name: "日常支出", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	// Existing credit-card purchase on 2026-03-05 for 88.00.
	_, err := s.svc.Transactions.CreateTransaction(ctx, createTransactionRequest{
		Type: domain.TxWithdrawal, SourceID: card.ID, TargetID: expense.ID, Amount: "88.00",
		Currency: "CNY", Description: "晚餐", Date: "2026-03-05T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	csvBody := strings.Join([]string{
		"date,type,source_account,destination_account,amount,currency,description,external_id,cleared",
		"2026-03-05,withdrawal,支付宝,日常支出,88.00,CNY,美团晚餐,ALI-88,true",
	}, "\n")
	preview := multipartImportRequest(t, s.Router(), "/api/v1/imports/preview", "alipay.csv", []byte(csvBody), nil)
	if preview.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	var pv importPreviewResponse
	if err := json.Unmarshal(preview.Body.Bytes(), &pv); err != nil {
		t.Fatal(err)
	}
	if pv.Summary.SuspectedDuplicates != 1 || len(pv.Rows) != 1 || pv.Rows[0].Status != "suspected_duplicate" {
		t.Fatalf("expected suspected duplicate: %+v rows=%+v", pv.Summary, pv.Rows)
	}
	if pv.Rows[0].MatchedGroupID == "" {
		t.Fatalf("missing matched group id: %+v", pv.Rows[0])
	}

	// Default import keeps the suspected row but records provenance.
	commit := multipartImportRequest(t, s.Router(), "/api/v1/imports", "alipay.csv", []byte(csvBody), nil)
	if commit.Code != http.StatusCreated {
		t.Fatalf("commit: %d %s", commit.Code, commit.Body.String())
	}
	var batch domain.ImportBatch
	if err := json.Unmarshal(commit.Body.Bytes(), &batch); err != nil {
		t.Fatal(err)
	}
	if batch.ImportedTransactions != 1 || batch.SkippedSuspected != 0 {
		t.Fatalf("unexpected batch: %+v", batch)
	}

	// A second batch with skip_suspected avoids the duplicate altogether.
	secondCSV := strings.Replace(strings.Replace(csvBody, "ALI-88", "ALI-88B", 1), "美团晚餐", "美团晚餐B", 1)
	commit2 := multipartImportRequest(t, s.Router(), "/api/v1/imports", "alipay2.csv", []byte(secondCSV), map[string]string{"skip_suspected": "true"})
	if commit2.Code != http.StatusCreated {
		t.Fatalf("commit2: %d %s", commit2.Code, commit2.Body.String())
	}
	var batch2 domain.ImportBatch
	if err := json.Unmarshal(commit2.Body.Bytes(), &batch2); err != nil {
		t.Fatal(err)
	}
	if batch2.ImportedTransactions != 0 || batch2.SkippedSuspected != 1 {
		t.Fatalf("unexpected second batch: %+v", batch2)
	}
	// Ensure the first import changed balances once, not twice.
	accounts, _ := st.ListAccounts(ctx)
	for _, a := range accounts {
		switch a.ID {
		case alipay.ID:
			if a.Balance != "-88.00" {
				t.Fatalf("alipay balance = %s, want -88.00", a.Balance)
			}
		case card.ID:
			if a.Balance != "-88.00" {
				t.Fatalf("card balance = %s, want -88.00", a.Balance)
			}
		}
	}
}
