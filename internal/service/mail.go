package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
)

// MailService owns mailbox configuration validation, sync and attachment import.
type MailService struct{ *Service }

// MailAccountRequest is the transport-neutral mailbox input.
type MailAccountRequest struct {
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

// MailSyncResult summarizes a mailbox sync.
type MailSyncResult struct {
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

// MailAttachmentOptions controls preview/import of a mail attachment.
type MailAttachmentOptions struct {
	Mapping         map[string]string            `json:"mapping"`
	Defaults        map[string]string            `json:"defaults"`
	TypeDefaults    map[string]map[string]string `json:"type_defaults"`
	SkipRows        []int                        `json:"skip_rows"`
	SkipSuspected   bool                         `json:"skip_suspected"`
	AllowDuplicates bool                         `json:"allow_duplicates"`
	Limit           int                          `json:"limit"`
}

func isMailOAuthProvider(provider string) bool {
	switch mailoauth.NormalizeProvider(provider) {
	case mailoauth.ProviderGmail, mailoauth.ProviderOutlook:
		return true
	default:
		return false
	}
}

// Cipher builds the mailbox encryption cipher.
func (s *Service) Cipher() (*mailbox.Cipher, error) {
	if len(s.MailKey) == 0 {
		return nil, errors.New("邮箱加密密钥未配置，请设置 MAIL_SECRET_KEY 或 MAIL_KEY_FILE")
	}
	return mailbox.NewCipher(s.MailKey)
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

// ApplyAccountInput validates and merges mailbox input into an existing account.
func (s MailService) ApplyAccountInput(base domain.MailAccount, in MailAccountRequest, create bool) (domain.MailAccount, error) {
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
			return out, Validation(errors.New("imap_port 必须在 1 到 65535 之间"))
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
		return out, Validation(errors.New("since_days 不能为负数"))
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
			return out, Validation(errors.New("OAuth 邮箱不支持设置密码，请使用 Gmail/Outlook 授权"))
		}
		cipher, err := s.Cipher()
		if err != nil {
			return out, Validation(err)
		}
		encrypted, err := cipher.Encrypt(in.Password)
		if err != nil {
			return out, Validation(err)
		}
		out.PasswordCipher = encrypted
		out.HasPassword = true
	}
	if create {
		if out.Email == "" || out.IMAPHost == "" {
			return out, Validation(errors.New("email 和 imap_host 必填"))
		}
		if out.PasswordCipher == "" && !isMailOAuthProvider(out.Provider) {
			return out, Validation(errors.New("password 必填（建议使用邮箱应用专用密码）"))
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

// SyncAccountNow fetches new messages and optionally imports CSV attachments.
func (s MailService) SyncAccountNow(ctx context.Context, account domain.MailAccount, full bool) (MailSyncResult, error) {
	return s.Service.ForOwner(account.OwnerID).Mail.syncAccountNow(ctx, account, full)
}

func (s MailService) syncAccountNow(ctx context.Context, account domain.MailAccount, full bool) (MailSyncResult, error) {
	s.mailSyncMu.Lock()
	defer s.mailSyncMu.Unlock()
	result := MailSyncResult{AccountID: account.ID, Folders: account.Folders}
	now := time.Now().UTC()
	result.LastSyncAt = now
	cipher, err := s.Cipher()
	if err != nil {
		_ = s.Store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
		return result, Upstream(err)
	}
	authType := "password"
	password := ""
	accessToken := ""
	if isMailOAuthProvider(account.Provider) {
		accessToken, err = s.MailOAuthAccessToken(ctx, &account)
		if err != nil {
			_ = s.Store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
			return result, Upstream(err)
		}
		authType = "xoauth2"
	} else {
		password, err = cipher.Decrypt(account.PasswordCipher)
		if err != nil {
			err = fmt.Errorf("解密邮箱密码失败: %w", err)
			_ = s.Store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
			return result, Upstream(err)
		}
	}
	if s.MailFetcher == nil {
		return result, Upstream(errors.New("邮件同步客户端未初始化"))
	}
	fetched, err := s.MailFetcher.Fetch(ctx, mailbox.AccountConfig{
		Email: account.Email, Host: account.IMAPHost, Port: account.IMAPPort, TLS: account.IMAPTLS,
		Username: account.Username, AuthType: authType, Password: password, AccessToken: accessToken,
		Folders: account.Folders, SinceDays: account.SinceDays,
		State: account.SyncState, Full: full,
	})
	if err != nil {
		_ = s.Store.UpdateMailAccountSync(ctx, account.ID, account.SyncState, now, err.Error())
		return result, Upstream(err)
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
		exists, err := s.Store.MailMessageExists(ctx, account.ID, fm.Folder, fm.UID, fm.MessageID)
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
		saved, err := s.Store.SaveMailMessage(ctx, msg)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("保存邮件失败: %v", err))
			continue
		}
		result.StoredMessages++
		result.StagedAttachments += len(saved.Attachments)
		if account.AutoImport {
			for i := range saved.Attachments {
				att := &saved.Attachments[i]
				batch, importErr := s.ImportAttachmentData(ctx, account, *att, MailAttachmentOptions{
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
				if err := s.Store.UpdateMailAttachment(ctx, *att); err != nil {
					result.Errors = append(result.Errors, fmt.Sprintf("更新附件状态失败: %v", err))
				}
			}
		}
	}
	lastError := strings.Join(result.Errors, "; ")
	if len(lastError) > 2000 {
		lastError = lastError[:2000]
	}
	if err := s.Store.UpdateMailAccountSync(ctx, account.ID, state, now, lastError); err != nil {
		return result, Internal(err)
	}
	return result, nil
}

// ImportAttachmentData imports a staged mail attachment through the workbench pipeline.
func (s MailService) ImportAttachmentData(ctx context.Context, account domain.MailAccount, att domain.MailAttachment, opts MailAttachmentOptions) (domain.ImportBatch, error) {
	if strings.TrimSpace(att.Content) == "" {
		return domain.ImportBatch{}, Validation(errors.New("附件内容为空"))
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
	return s.Imports.CommitImport(ctx, ImportUpload{
		Filename: att.Filename, Data: []byte(att.Content),
		Mapping: mapping, Defaults: defaults, TypeDefaults: typeDefaults,
	}, ImportCommitOptions{
		SkipRows: skipRows, SkipSuspected: opts.SkipSuspected, AllowDuplicates: opts.AllowDuplicates,
		Source: "mail",
		Summary: map[string]any{
			"mail_account_id": account.ID, "mail_attachment_id": att.ID, "mail_message_id": att.MailMessageID,
		},
	})
}

// PreviewAttachment previews a staged attachment with mailbox defaults.
func (s MailService) PreviewAttachment(ctx context.Context, account domain.MailAccount, att domain.MailAttachment, opts MailAttachmentOptions) (ImportPreviewResponse, error) {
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
	return s.Imports.PreviewImport(ctx, ImportUpload{
		Filename: att.Filename, Data: []byte(att.Content),
		Mapping: mapping, Defaults: defaults, TypeDefaults: typeDefaults,
	}, limit)
}

// StartMailSync runs an initial sync and then syncs enabled mailboxes on interval.
func (s *Service) StartMailSync(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		s.SyncAllMailAccounts(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.SyncAllMailAccounts(ctx)
			}
		}
	}()
}

// SyncAllMailAccounts syncs every enabled mailbox across owners.
func (s *Service) SyncAllMailAccounts(ctx context.Context) {
	accounts, err := s.Store.ListAllMailAccounts(ctx)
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
		result, err := s.Mail.SyncAccountNow(ctx, account, false)
		if err != nil {
			log.Printf("mail sync %s (%s): %v", account.Name, account.Email, err)
			continue
		}
		if len(result.Errors) > 0 {
			log.Printf("mail sync %s (%s): %d stored, %d errors", account.Name, account.Email, result.StoredMessages, len(result.Errors))
		}
	}
}

// ApplyStoredMailOAuthConfig overlays credentials saved through the API on top
// of the startup environment configuration.
func (s *Service) ApplyStoredMailOAuthConfig(ctx context.Context) {
	if s.MailOAuth == nil || s.Store == nil {
		return
	}
	configs, err := s.Store.ListMailOAuthConfigs(ctx)
	if err != nil || len(configs) == 0 {
		return
	}
	cipher, err := s.Cipher()
	if err != nil {
		return
	}
	for _, cfg := range configs {
		secret, err := cipher.Decrypt(cfg.ClientSecretCipher)
		if err != nil {
			continue
		}
		s.MailOAuth.UpdateProviderCredentials(cfg.Provider, cfg.ClientID, secret, cfg.RedirectURL)
	}
}

// MailOAuthAccessToken returns a valid OAuth access token, refreshing if needed.
func (s *Service) MailOAuthAccessToken(ctx context.Context, account *domain.MailAccount) (string, error) {
	s.ApplyStoredMailOAuthConfig(ctx)
	if s.MailOAuth == nil || !isMailOAuthProvider(account.Provider) {
		return "", errors.New("OAuth 邮箱客户端未初始化")
	}
	cipher, err := s.Cipher()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if account.OAuthAccessCipher != "" && account.OAuthExpiresAt != nil &&
		now.Before(account.OAuthExpiresAt.Add(-time.Minute)) {
		if access, err := cipher.Decrypt(account.OAuthAccessCipher); err == nil && strings.TrimSpace(access) != "" {
			return access, nil
		}
	}
	refresh, err := cipher.Decrypt(account.OAuthRefreshCipher)
	if err != nil || strings.TrimSpace(refresh) == "" {
		return "", errors.New("OAuth 授权已失效，请重新授权该邮箱")
	}
	token, err := s.MailOAuth.Refresh(ctx, account.Provider, refresh)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(token.RefreshToken) == "" {
		token.RefreshToken = refresh
	}
	accessCipher, err := cipher.Encrypt(token.AccessToken)
	if err != nil {
		return "", err
	}
	refreshCipher, err := cipher.Encrypt(token.RefreshToken)
	if err != nil {
		return "", err
	}
	expiresAt := token.ExpiresAt(now)
	scope := token.Scope
	if scope == "" {
		scope = account.OAuthScope
	}
	if err := s.Store.UpdateMailAccountOAuth(ctx, account.ID, accessCipher, refreshCipher, &expiresAt, scope); err != nil {
		return "", fmt.Errorf("保存刷新后的 OAuth 令牌失败: %w", err)
	}
	account.OAuthAccessCipher = accessCipher
	account.OAuthRefreshCipher = refreshCipher
	account.OAuthExpiresAt = &expiresAt
	account.OAuthScope = scope
	return token.AccessToken, nil
}
