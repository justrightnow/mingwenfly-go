package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
)

type fakeMailFetcher struct {
	cfg    mailbox.AccountConfig
	result mailbox.FetchResult
	err    error
	calls  int
}

func (f *fakeMailFetcher) Fetch(_ context.Context, cfg mailbox.AccountConfig) (mailbox.FetchResult, error) {
	f.calls++
	f.cfg = cfg
	return f.result, f.err
}

func mailTestCSV() string {
	return strings.Join([]string{
		"交易时间,收/支,交易分类,交易对方,商品说明,收/付款方式,金额,交易状态,交易订单号,备注",
		"2026-03-01 12:30:00,支出,餐饮,美团,午餐,余额宝,¥32.50,交易成功,MAIL001,邮箱导入",
		"2026-03-02 09:00:00,收入,退款,商家,退款,余额宝,￥10.00,退款成功,MAIL002,",
		"2026-03-03 10:00:00,不计收支,转账,自己,提现,余额宝,100.00,交易成功,MAIL003,",
	}, "\n")
}

func mailTestAttachment(filename string, body []byte) mailbox.Attachment {
	sum := sha256.Sum256(body)
	return mailbox.Attachment{
		Filename: filename, ContentType: "text/csv", Data: body,
		SHA256: hex.EncodeToString(sum[:]), SizeBytes: len(body),
	}
}

func TestMailAccountSyncPreviewImportAndIdempotency(t *testing.T) {
	s, st := newTestServer(t)
	s.WithMailKey([]byte("test-mail-key"))
	alipay, err := st.CreateAccount(context.Background(), domain.Account{Name: "支付宝", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	expense, err := st.CreateAccount(context.Background(), domain.Account{Name: "日常支出", Type: domain.AccountExpense, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	revenue, err := st.CreateAccount(context.Background(), domain.Account{Name: "其他收入", Type: domain.AccountRevenue, Currency: "CNY", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	body := mailTestCSV()
	fake := &fakeMailFetcher{result: mailbox.FetchResult{
		Scanned: 2, Skipped: 1,
		State: map[string]domain.MailFolderState{"INBOX": {UIDValidity: 7, LastUID: 101, LastSyncAt: time.Now().UTC()}},
		Messages: []mailbox.Message{{
			Folder: "INBOX", UID: 101, MessageID: "m1@example.com", Subject: "支付宝账单",
			Sender: "支付宝 <alipay@example.com>", ReceivedAt: time.Date(2026, 3, 5, 8, 0, 0, 0, time.UTC),
			AttachmentCount: 1, Attachments: []mailbox.Attachment{mailTestAttachment("alipay.csv", []byte(body))},
		}},
	}}
	s.WithMailFetcher(fake)

	createBody := `{
		"name":"支付宝账单","email":"me@example.com","imap_host":"imap.example.com","imap_port":993,"imap_tls":true,
		"password":"app-password","folders":["INBOX"],"since_days":90,"auto_import":false,
		"mapping":{"source_account":""},
		"type_defaults":{"withdrawal":{"source_account":"支付宝","destination_account":"日常支出"},"deposit":{"source_account":"支付宝","destination_account":"其他收入"}}
	}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts", createBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("create account: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "app-password") || strings.Contains(w.Body.String(), "password_cipher") {
		t.Fatalf("password leaked in response: %s", w.Body.String())
	}
	var account domain.MailAccount
	if err := json.Unmarshal(w.Body.Bytes(), &account); err != nil {
		t.Fatal(err)
	}
	if !account.HasPassword || account.Email != "me@example.com" || account.IMAPPort != 993 || !account.IMAPTLS {
		t.Fatalf("unexpected account: %+v", account)
	}
	stored, err := st.GetMailAccount(context.Background(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PasswordCipher == "" || stored.PasswordCipher == "app-password" {
		t.Fatalf("password was not encrypted: %q", stored.PasswordCipher)
	}
	cipher, _ := mailbox.NewCipher([]byte("test-mail-key"))
	if plain, err := cipher.Decrypt(stored.PasswordCipher); err != nil || plain != "app-password" {
		t.Fatalf("decrypt stored password: %q %v", plain, err)
	}

	list := request(t, s.Router(), http.MethodGet, "/api/v1/mail/accounts", "")
	if list.Code != http.StatusOK {
		t.Fatalf("list accounts: %d %s", list.Code, list.Body.String())
	}
	if strings.Contains(list.Body.String(), "app-password") {
		t.Fatalf("password leaked in list: %s", list.Body.String())
	}

	syncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+account.ID+"/sync", "")
	if syncW.Code != http.StatusOK {
		t.Fatalf("sync: %d %s", syncW.Code, syncW.Body.String())
	}
	var syncRes mailSyncResult
	if err := json.Unmarshal(syncW.Body.Bytes(), &syncRes); err != nil {
		t.Fatal(err)
	}
	if syncRes.StoredMessages != 1 || syncRes.StagedAttachments != 1 || syncRes.ImportedAttachments != 0 || syncRes.ScannedMessages != 2 || syncRes.SkippedMessages != 1 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	if fake.cfg.Password != "app-password" || fake.cfg.Host != "imap.example.com" || fake.cfg.Port != 993 || !fake.cfg.TLS {
		t.Fatalf("fetcher config mismatch: %+v", fake.cfg)
	}
	if fake.cfg.Full || fake.cfg.SinceDays != 90 {
		t.Fatalf("unexpected fetch options: %+v", fake.cfg)
	}
	afterSync, err := st.GetMailAccount(context.Background(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterSync.LastSyncAt == nil || afterSync.SyncState["INBOX"].LastUID != 101 || afterSync.SyncState["INBOX"].UIDValidity != 7 {
		t.Fatalf("sync state not persisted: %+v", afterSync)
	}

	msgsW := request(t, s.Router(), http.MethodGet, "/api/v1/mail/messages", "")
	if msgsW.Code != http.StatusOK {
		t.Fatalf("list messages: %d %s", msgsW.Code, msgsW.Body.String())
	}
	var messages []domain.MailMessage
	if err := json.Unmarshal(msgsW.Body.Bytes(), &messages); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || len(messages[0].Attachments) != 1 || messages[0].Attachments[0].Status != "staged" {
		t.Fatalf("unexpected messages: %+v", messages)
	}
	attID := messages[0].Attachments[0].ID

	previewW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/attachments/"+attID+"/preview", `{}`)
	if previewW.Code != http.StatusOK {
		t.Fatalf("preview attachment: %d %s", previewW.Code, previewW.Body.String())
	}
	var preview importPreviewResponse
	if err := json.Unmarshal(previewW.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Filename != "alipay.csv" || preview.TotalRows != 3 || preview.Summary.OK != 2 || preview.Summary.Skipped != 1 || preview.Summary.Errors != 0 {
		t.Fatalf("unexpected preview: %+v rows=%+v", preview.Summary, preview.Rows)
	}

	importW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/attachments/"+attID+"/import", `{}`)
	if importW.Code != http.StatusCreated {
		t.Fatalf("import attachment: %d %s", importW.Code, importW.Body.String())
	}
	var batch domain.ImportBatch
	if err := json.Unmarshal(importW.Body.Bytes(), &batch); err != nil {
		t.Fatal(err)
	}
	if batch.Source != "mail" || batch.ImportedTransactions != 2 || batch.SkippedRows != 1 || batch.ErrorCount != 0 {
		t.Fatalf("unexpected batch: %+v", batch)
	}
	att, err := st.GetMailAttachment(context.Background(), attID)
	if err != nil {
		t.Fatal(err)
	}
	if att.Status != "imported" || att.ImportBatchID != batch.ID {
		t.Fatalf("attachment not marked imported: %+v", att)
	}
	accounts, err := st.ListAccounts(context.Background())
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

	// Importing the same attachment again is idempotent and returns the same batch.
	againW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/attachments/"+attID+"/import", `{}`)
	if againW.Code != http.StatusOK {
		t.Fatalf("re-import attachment: %d %s", againW.Code, againW.Body.String())
	}
	var again domain.ImportBatch
	if err := json.Unmarshal(againW.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.ID != batch.ID {
		t.Fatalf("re-import created a new batch: %s vs %s", again.ID, batch.ID)
	}

	// Rolling back the import batch makes the attachment staged again.
	rollbackW := request(t, s.Router(), http.MethodPost, "/api/v1/imports/"+batch.ID+"/rollback", "")
	if rollbackW.Code != http.StatusOK {
		t.Fatalf("rollback batch: %d %s", rollbackW.Code, rollbackW.Body.String())
	}
	rolledAtt, err := st.GetMailAttachment(context.Background(), attID)
	if err != nil {
		t.Fatal(err)
	}
	if rolledAtt.Status != "staged" || rolledAtt.ImportBatchID != "" {
		t.Fatalf("attachment not reset after rollback: %+v", rolledAtt)
	}
	reimportW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/attachments/"+attID+"/import", `{}`)
	if reimportW.Code != http.StatusCreated {
		t.Fatalf("re-import after rollback: %d %s", reimportW.Code, reimportW.Body.String())
	}

	// Syncing the same message UID again must not store a duplicate message.
	syncAgainW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+account.ID+"/sync", "")
	if syncAgainW.Code != http.StatusOK {
		t.Fatalf("second sync: %d %s", syncAgainW.Code, syncAgainW.Body.String())
	}
	var syncAgain mailSyncResult
	if err := json.Unmarshal(syncAgainW.Body.Bytes(), &syncAgain); err != nil {
		t.Fatal(err)
	}
	if syncAgain.StoredMessages != 0 || syncAgain.SkippedMessages != 2 {
		t.Fatalf("unexpected second sync: %+v", syncAgain)
	}

	delW := request(t, s.Router(), http.MethodDelete, "/api/v1/mail/accounts/"+account.ID, "")
	if delW.Code != http.StatusNoContent {
		t.Fatalf("delete account: %d %s", delW.Code, delW.Body.String())
	}
	remaining, err := st.ListMailMessages(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("messages not deleted: %+v", remaining)
	}
}

func TestMailAccountAutoImport(t *testing.T) {
	s, st := newTestServer(t)
	s.WithMailKey([]byte("auto-key"))
	alipay, err := st.CreateAccount(context.Background(), domain.Account{Name: "支付宝", Type: domain.AccountAsset, Currency: "CNY", IncludeNetWorth: true, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAccount(context.Background(), domain.Account{Name: "日常支出", Type: domain.AccountExpense, Currency: "CNY", Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAccount(context.Background(), domain.Account{Name: "其他收入", Type: domain.AccountRevenue, Currency: "CNY", Active: true}); err != nil {
		t.Fatal(err)
	}
	body := mailTestCSV()
	fake := &fakeMailFetcher{result: mailbox.FetchResult{
		Scanned: 1,
		State:   map[string]domain.MailFolderState{"INBOX": {UIDValidity: 1, LastUID: 5, LastSyncAt: time.Now().UTC()}},
		Messages: []mailbox.Message{{
			Folder: "INBOX", UID: 5, MessageID: "auto@example.com", Subject: "Auto bill",
			ReceivedAt: time.Now().UTC(), AttachmentCount: 1,
			Attachments: []mailbox.Attachment{mailTestAttachment("auto.csv", []byte(body))},
		}},
	}}
	s.WithMailFetcher(fake)
	createBody := `{
		"email":"auto@example.com","imap_host":"imap.example.com","password":"secret","auto_import":true,
		"mapping":{"source_account":""},
		"type_defaults":{"withdrawal":{"source_account":"支付宝","destination_account":"日常支出"},"deposit":{"source_account":"支付宝","destination_account":"其他收入"}}
	}`
	w := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts", createBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("create account: %d %s", w.Code, w.Body.String())
	}
	var account domain.MailAccount
	if err := json.Unmarshal(w.Body.Bytes(), &account); err != nil {
		t.Fatal(err)
	}
	syncW := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts/"+account.ID+"/sync", "")
	if syncW.Code != http.StatusOK {
		t.Fatalf("sync: %d %s", syncW.Code, syncW.Body.String())
	}
	var res mailSyncResult
	if err := json.Unmarshal(syncW.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.StoredMessages != 1 || res.StagedAttachments != 1 || res.ImportedAttachments != 1 || len(res.ImportBatches) != 1 {
		t.Fatalf("unexpected auto import result: %+v", res)
	}
	msgs, err := st.ListMailMessages(context.Background(), account.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || len(msgs[0].Attachments) != 1 || msgs[0].Attachments[0].Status != "imported" {
		t.Fatalf("unexpected auto imported message: %+v", msgs)
	}
	if msgs[0].Attachments[0].ImportBatchID == "" {
		t.Fatalf("missing import batch id: %+v", msgs[0].Attachments[0])
	}
	updated, err := st.GetAccount(context.Background(), alipay.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Balance != "-22.50" {
		t.Fatalf("alipay balance = %s", updated.Balance)
	}
}

func TestMailAccountRequiresEncryptionKey(t *testing.T) {
	s, _ := newTestServer(t)
	w := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts", `{"email":"a@example.com","imap_host":"imap.example.com","password":"secret"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "密钥") {
		t.Fatalf("unexpected error: %s", w.Body.String())
	}
}

func TestSyncAllMailAccountsSkipsDisabled(t *testing.T) {
	s, st := newTestServer(t)
	s.WithMailKey([]byte("bg-key"))
	fake := &fakeMailFetcher{}
	s.WithMailFetcher(fake)
	for i, enabled := range []bool{true, false} {
		body := `{"email":"` + []string{"enabled@example.com", "disabled@example.com"}[i] + `","imap_host":"imap.example.com","password":"secret","enabled":` + map[bool]string{true: "true", false: "false"}[enabled] + `}`
		w := request(t, s.Router(), http.MethodPost, "/api/v1/mail/accounts", body)
		if w.Code != http.StatusCreated {
			t.Fatalf("create account %d: %d %s", i, w.Code, w.Body.String())
		}
	}
	s.syncAllMailAccounts(context.Background())
	if fake.calls != 1 {
		t.Fatalf("fetcher calls = %d, want 1", fake.calls)
	}
	accounts, err := st.ListMailAccounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		if a.Enabled && a.LastSyncAt == nil {
			t.Fatalf("enabled account was not synced: %+v", a)
		}
		if !a.Enabled && a.LastSyncAt != nil {
			t.Fatalf("disabled account was synced: %+v", a)
		}
	}
}
