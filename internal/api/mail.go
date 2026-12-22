package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

type mailAccountRequest struct {
	Name         string                       `json:"name"`
	Email        string                       `json:"email"`
	IMAPHost     string                       `json:"imap_host"`
	IMAPPort     int                          `json:"imap_port"`
	IMAPTLS      *bool                        `json:"imap_tls"`
	Username     string                       `json:"username"`
	Password     string                       `json:"password"`
	Folders      []string                     `json:"folders"`
	SinceDays    int                          `json:"since_days"`
	Enabled      *bool                        `json:"enabled"`
	AutoImport   *bool                        `json:"auto_import"`
	Mapping      map[string]string            `json:"mapping"`
	Defaults     map[string]string            `json:"defaults"`
	TypeDefaults map[string]map[string]string `json:"type_defaults"`
}

type mailSyncResult struct {
	AccountID           string    `json:"account_id"`
	Folders             []string  `json:"folders"`
	ScannedMessages     int       `json:"scanned_messages"`
	StoredMessages      int       `json:"stored_messages"`
	SkippedMessages     int       `json:"skipped_messages"`
	StagedAttachments   int       `json:"staged_attachments"`
	ImportedAttachments int       `json:"imported_attachments"`
	ImportBatches       []string  `json:"import_batches,omitempty"`
	Errors              []string  `json:"errors,omitempty"`
	LastSyncAt          time.Time `json:"last_sync_at"`
}

type mailAttachmentOptions struct {
	Mapping         map[string]string            `json:"mapping"`
	Defaults        map[string]string            `json:"defaults"`
	TypeDefaults    map[string]map[string]string `json:"type_defaults"`
	SkipRows        []int                        `json:"skip_rows"`
	SkipSuspected   bool                         `json:"skip_suspected"`
	AllowDuplicates bool                         `json:"allow_duplicates"`
	Limit           int                          `json:"limit"`
}

func (s *Server) mailCipher() (*mailbox.Cipher, error) {
	if len(s.mailKey) == 0 {
		return nil, errors.New("邮箱加密密钥未配置，请设置 MAIL_SECRET_KEY 或 MAIL_KEY_FILE")
	}
	return mailbox.NewCipher(s.mailKey)
}

func normalizeMailFolders(folders []string) []string {
	out := make([]string, 0, len(folders))
	seen := map[string]bool{}
	for _, f := range folders {
		f = strings.TrimSpace(f)
		if f == "" || seen[strings.ToLower(f)] {
			continue
		}
		seen[strings.ToLower(f)] = true
		out = append(out, f)
	}
	if len(out) == 0 {
		out = append(out, "INBOX")
	}
	return out
}

func (s *Server) applyMailAccountInput(base domain.MailAccount, in mailAccountRequest, create bool) (domain.MailAccount, error) {
	out := base
	if out.Provider == "" {
		out.Provider = "password"
	}
	if strings.TrimSpace(in.Name) != "" {
		out.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.Email) != "" {
		out.Email = strings.TrimSpace(in.Email)
	}
	if strings.TrimSpace(in.IMAPHost) != "" {
		out.IMAPHost = strings.TrimSpace(in.IMAPHost)
	}
	if in.IMAPPort != 0 {
		if in.IMAPPort < 1 || in.IMAPPort > 65535 {
			return out, errors.New("imap_port 必须在 1 到 65535 之间")
		}
		out.IMAPPort = in.IMAPPort
	}
	if in.IMAPTLS != nil {
		out.IMAPTLS = *in.IMAPTLS
	} else if create {
		out.IMAPTLS = true
	}
	if strings.TrimSpace(in.Username) != "" {
		out.Username = strings.TrimSpace(in.Username)
	}
	if in.Folders != nil {
		out.Folders = normalizeMailFolders(in.Folders)
	} else if create {
		out.Folders = []string{"INBOX"}
	}
	if in.SinceDays < 0 {
		return out, errors.New("since_days 不能为负数")
	}
	if in.SinceDays > 0 {
		if in.SinceDays > 3650 {
			in.SinceDays = 3650
		}
		out.SinceDays = in.SinceDays
	} else if create {
		out.SinceDays = 30
	}
	if in.Enabled != nil {
		out.Enabled = *in.Enabled
	} else if create {
		out.Enabled = true
	}
	if in.AutoImport != nil {
		out.AutoImport = *in.AutoImport
	}
	if in.Mapping != nil {
		out.Mapping = in.Mapping
	}
	if in.Defaults != nil {
		out.Defaults = in.Defaults
	}
	if in.TypeDefaults != nil {
		out.TypeDefaults = in.TypeDefaults
	}
	if strings.TrimSpace(in.Password) != "" {
		if isMailOAuthProvider(out.Provider) {
			return out, errors.New("OAuth 邮箱不支持设置密码，请使用 Gmail/Outlook 授权")
		}
		cipher, err := s.mailCipher()
		if err != nil {
			return out, err
		}
		encrypted, err := cipher.Encrypt(in.Password)
		if err != nil {
			return out, err
		}
		out.PasswordCipher = encrypted
		out.HasPassword = true
	}
	if create {
		if out.Email == "" || out.IMAPHost == "" {
			return out, errors.New("email 和 imap_host 必填")
		}
		if out.PasswordCipher == "" && !isMailOAuthProvider(out.Provider) {
			return out, errors.New("password 必填（建议使用邮箱应用专用密码）")
		}
	}
	if out.Username == "" && out.Email != "" {
		out.Username = out.Email
	}
	if out.Name == "" {
		out.Name = out.Email
	}
	if out.IMAPPort == 0 {
		out.IMAPPort = 993
	}
	if out.SinceDays == 0 {
		out.SinceDays = 30
	}
	if len(out.Folders) == 0 {
		out.Folders = []string{"INBOX"}
	}
	out.HasPassword = out.PasswordCipher != ""
	out.HasOAuth = out.OAuthRefreshCipher != "" || out.OAuthAccessCipher != ""
	return out, nil
}

func (s *Server) listMailAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.store.ListMailAccounts(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

func (s *Server) createMailAccount(w http.ResponseWriter, r *http.Request) {
	var in mailAccountRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	account, err := s.applyMailAccountInput(domain.MailAccount{}, in, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	created, err := s.store.CreateMailAccount(r.Context(), account)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r, "mail.account_created", "mail_account", created.ID, created.Email+" @ "+created.IMAPHost)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateMailAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	current, err := s.store.GetMailAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail account not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	var in mailAccountRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.applyMailAccountInput(current, in, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if updated.Email == "" || updated.IMAPHost == "" {
		writeErr(w, http.StatusBadRequest, errors.New("email 和 imap_host 必填"))
		return
	}
	if err := s.store.UpdateMailAccount(r.Context(), updated); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated.HasPassword = updated.PasswordCipher != ""
	updated.HasOAuth = updated.OAuthRefreshCipher != "" || updated.OAuthAccessCipher != ""
	s.audit(r, "mail.account_updated", "mail_account", updated.ID, updated.Email+" @ "+updated.IMAPHost)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteMailAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteMailAccount(r.Context(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail account not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	s.audit(r, "mail.account_deleted", "mail_account", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) syncMailAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	account, err := s.store.GetMailAccount(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail account not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	full := parseFormBool(r.URL.Query().Get("full"))
	result, err := s.syncMailAccountNow(r.Context(), account, full)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	s.audit(r, "mail.synced", "mail_account", account.ID,
		fmt.Sprintf("%d stored, %d imported, %d errors", result.StoredMessages, result.ImportedAttachments, len(result.Errors)))
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) syncMailAccountNow(ctx context.Context, account domain.MailAccount, full bool) (mailSyncResult, error) {
	s.mailSyncMu.Lock()
	defer s.mailSyncMu.Unlock()
	ctx = store.WithOwner(ctx, account.OwnerID)
	result := mailSyncResult{AccountID: account.ID, Folders: account.Folders}
	now := time.Now().UTC()
	result.LastSyncAt = now
	cipher, err := s.mailCipher()
	if err != nil {
		_ = s.store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
		return result, err
	}
	authType := "password"
	password := ""
	accessToken := ""
	if isMailOAuthProvider(account.Provider) {
		accessToken, err = s.mailOAuthAccessToken(ctx, &account)
		if err != nil {
			_ = s.store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
			return result, err
		}
		authType = "xoauth2"
	} else {
		password, err = cipher.Decrypt(account.PasswordCipher)
		if err != nil {
			err = fmt.Errorf("解密邮箱密码失败: %w", err)
			_ = s.store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
			return result, err
		}
	}
	if s.mailFetcher == nil {
		return result, errors.New("邮件同步客户端未初始化")
	}
	fetched, err := s.mailFetcher.Fetch(ctx, mailbox.AccountConfig{
		Email: account.Email, Host: account.IMAPHost, Port: account.IMAPPort, TLS: account.IMAPTLS,
		Username: account.Username, AuthType: authType, Password: password, AccessToken: accessToken,
		Folders: account.Folders, SinceDays: account.SinceDays,
		State: account.SyncState, Full: full,
	})
	if err != nil {
		_ = s.store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
		return result, err
	}
	state := make(map[string]domain.MailFolderState, len(account.SyncState)+len(fetched.State))
	for k, v := range account.SyncState {
		state[k] = v
	}
	for k, v := range fetched.State {
		state[k] = v
	}
	result.ScannedMessages = fetched.Scanned
	result.SkippedMessages = fetched.Skipped
	result.Errors = append(result.Errors, fetched.Errors...)
	for _, fm := range fetched.Messages {
		exists, err := s.store.MailMessageExists(ctx, account.ID, fm.Folder, fm.UID, fm.MessageID)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("检查邮件重复失败: %v", err))
			continue
		}
		if exists {
			result.SkippedMessages++
			continue
		}
		msg := domain.MailMessage{
			AccountID: account.ID, Folder: fm.Folder, UID: fm.UID, MessageID: fm.MessageID,
			Subject: fm.Subject, Sender: fm.Sender, ReceivedAt: fm.ReceivedAt,
			AttachmentCount: fm.AttachmentCount, CSVCount: len(fm.Attachments), Status: "synced",
		}
		if msg.AttachmentCount < len(fm.Attachments) {
			msg.AttachmentCount = len(fm.Attachments)
		}
		for _, a := range fm.Attachments {
			msg.Attachments = append(msg.Attachments, domain.MailAttachment{
				AccountID: account.ID, Filename: a.Filename, ContentType: a.ContentType,
				SizeBytes: a.SizeBytes, SHA256: a.SHA256, Content: string(a.Data), Status: "staged",
			})
		}
		saved, err := s.store.SaveMailMessage(ctx, msg)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("保存邮件失败: %v", err))
			continue
		}
		result.StoredMessages++
		result.StagedAttachments += len(saved.Attachments)
		if account.AutoImport {
			for i := range saved.Attachments {
				att := &saved.Attachments[i]
				batch, importErr := s.importMailAttachmentData(ctx, account, *att, mailAttachmentOptions{
					Mapping: account.Mapping, Defaults: account.Defaults, TypeDefaults: account.TypeDefaults,
				})
				if importErr != nil {
					att.Status = "error"
					att.Error = importErr.Error()
					result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", att.Filename, importErr))
				} else {
					att.ImportBatchID = batch.ID
					result.ImportBatches = append(result.ImportBatches, batch.ID)
					if batch.ErrorCount > 0 && batch.ImportedTransactions == 0 && batch.SkippedDuplicates == 0 {
						att.Status = "error"
						att.Error = fmt.Sprintf("导入 0 笔，%d 行错误", batch.ErrorCount)
						result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", att.Filename, att.Error))
					} else {
						att.Status = "imported"
						att.Error = ""
						result.ImportedAttachments++
					}
				}
				if err := s.store.UpdateMailAttachment(ctx, *att); err != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("更新附件状态失败: %v", err))
				}
			}
		}
	}
	lastError := strings.Join(result.Errors, "; ")
	if len(lastError) > 2000 {
		lastError = lastError[:2000]
	}
	if err := s.store.UpdateMailAccountSync(ctx, account.ID, state, now, lastError); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Server) importMailAttachmentData(ctx context.Context, account domain.MailAccount, att domain.MailAttachment, opts mailAttachmentOptions) (domain.ImportBatch, error) {
	if strings.TrimSpace(att.Content) == "" {
		return domain.ImportBatch{}, errors.New("附件内容为空")
	}
	mapping := opts.Mapping
	if mapping == nil {
		mapping = account.Mapping
	}
	defaults := opts.Defaults
	if defaults == nil {
		defaults = account.Defaults
	}
	typeDefaults := opts.TypeDefaults
	if typeDefaults == nil {
		typeDefaults = account.TypeDefaults
	}
	skipRows := map[int]bool{}
	for _, row := range opts.SkipRows {
		skipRows[row] = true
	}
	return s.commitImportData(ctx, importUpload{
		Filename: att.Filename, Data: []byte(att.Content),
		Mapping: mapping, Defaults: defaults, TypeDefaults: typeDefaults,
	}, importCommitOptions{
		SkipRows: skipRows, SkipSuspected: opts.SkipSuspected, AllowDuplicates: opts.AllowDuplicates,
		Source: "mail",
		Summary: map[string]any{
			"mail_account_id": account.ID, "mail_attachment_id": att.ID, "mail_message_id": att.MailMessageID,
		},
	})
}

func (s *Server) listMailMessages(w http.ResponseWriter, r *http.Request) {
	accountID := strings.TrimSpace(r.URL.Query().Get("account_id"))
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	messages, err := s.store.ListMailMessages(r.Context(), accountID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, messages)
}

func (s *Server) getMailMessage(w http.ResponseWriter, r *http.Request) {
	msg, err := s.store.GetMailMessage(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail message not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func decodeMailAttachmentOptions(r *http.Request) (mailAttachmentOptions, error) {
	var opts mailAttachmentOptions
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&opts)
	if errors.Is(err, io.EOF) {
		return opts, nil
	}
	return opts, err
}

func (s *Server) loadMailAttachmentAccount(ctx context.Context, att domain.MailAttachment) (domain.MailAccount, error) {
	return s.store.GetMailAccount(ctx, att.AccountID)
}

func (s *Server) previewMailAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	att, err := s.store.GetMailAttachment(ctx, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail attachment not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	account, err := s.loadMailAttachmentAccount(ctx, att)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("加载邮箱配置失败: %w", err))
		return
	}
	opts, err := decodeMailAttachmentOptions(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	mapping := opts.Mapping
	if mapping == nil {
		mapping = account.Mapping
	}
	defaults := opts.Defaults
	if defaults == nil {
		defaults = account.Defaults
	}
	typeDefaults := opts.TypeDefaults
	if typeDefaults == nil {
		typeDefaults = account.TypeDefaults
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 500
	}
	out, err := s.previewImportData(ctx, importUpload{
		Filename: att.Filename, Data: []byte(att.Content),
		Mapping: mapping, Defaults: defaults, TypeDefaults: typeDefaults,
	}, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) importMailAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	att, err := s.store.GetMailAttachment(ctx, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("mail attachment not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	if att.Status == "imported" && att.ImportBatchID != "" {
		if batch, err := s.store.GetImportBatch(ctx, att.ImportBatchID); err == nil && (batch.Status == "completed" || batch.Status == "completed_with_errors") {
			writeJSON(w, http.StatusOK, batch)
			return
		}
	}
	account, err := s.loadMailAttachmentAccount(ctx, att)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("加载邮箱配置失败: %w", err))
		return
	}
	opts, err := decodeMailAttachmentOptions(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	batch, err := s.importMailAttachmentData(ctx, account, att, opts)
	if err != nil {
		att.Status = "error"
		att.Error = err.Error()
		_ = s.store.UpdateMailAttachment(ctx, att)
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	att.ImportBatchID = batch.ID
	if batch.ErrorCount > 0 && batch.ImportedTransactions == 0 && batch.SkippedDuplicates == 0 {
		att.Status = "error"
		att.Error = fmt.Sprintf("导入 0 笔，%d 行错误", batch.ErrorCount)
	} else {
		att.Status = "imported"
		att.Error = ""
	}
	if err := s.store.UpdateMailAttachment(ctx, att); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "imports.completed", "import_batch", batch.ID,
		fmt.Sprintf("mail attachment %s: %d imported, %d errors", att.Filename, batch.ImportedTransactions, batch.ErrorCount))
	writeJSON(w, http.StatusCreated, batch)
}

// StartMailSync runs an initial sync and then syncs enabled mailboxes on interval.
func (s *Server) StartMailSync(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		s.syncAllMailAccounts(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.syncAllMailAccounts(ctx)
			}
		}
	}()
}

func (s *Server) syncAllMailAccounts(ctx context.Context) {
	accounts, err := s.store.ListAllMailAccounts(ctx)
	if err != nil {
		log.Printf("mail sync: list accounts: %v", err)
		return
	}
	for _, account := range accounts {
		if !account.Enabled {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		result, err := s.syncMailAccountNow(ctx, account, false)
		if err != nil {
			log.Printf("mail sync %s (%s): %v", account.Name, account.Email, err)
			continue
		}
		if len(result.Errors) > 0 {
			log.Printf("mail sync %s (%s): %d stored, %d errors", account.Name, account.Email, result.StoredMessages, len(result.Errors))
		}
	}
}
