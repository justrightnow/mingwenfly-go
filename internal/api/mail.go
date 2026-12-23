package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/service"
)

type mailAccountRequest = service.MailAccountRequest
type mailSyncResult = service.MailSyncResult
type mailAttachmentOptions = service.MailAttachmentOptions

func (s *Server) mailCipher() (*mailbox.Cipher, error) {
	return s.svc.Cipher()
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
	account, err := s.svc.Mail.ApplyAccountInput(domain.MailAccount{}, in, true)
	if err != nil {
		writeServiceErr(w, err)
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
	updated, err := s.svc.Mail.ApplyAccountInput(current, in, false)
	if err != nil {
		writeServiceErr(w, err)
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
	result, err := s.svc.Mail.SyncAccountNow(r.Context(), account, full)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "mail.synced", "mail_account", account.ID,
		fmt.Sprintf("%d stored, %d imported, %d errors", result.StoredMessages, result.ImportedAttachments, len(result.Errors)))
	writeJSON(w, http.StatusOK, result)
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
	account, err := s.store.GetMailAccount(ctx, att.AccountID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("加载邮箱配置失败: %w", err))
		return
	}
	opts, err := decodeMailAttachmentOptions(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.svc.Mail.PreviewAttachment(ctx, account, att, opts)
	if err != nil {
		writeServiceErr(w, err)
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
	account, err := s.store.GetMailAccount(ctx, att.AccountID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("加载邮箱配置失败: %w", err))
		return
	}
	opts, err := decodeMailAttachmentOptions(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	batch, err := s.svc.Mail.ImportAttachmentData(ctx, account, att, opts)
	if err != nil {
		att.Status = "error"
		att.Error = err.Error()
		_ = s.store.UpdateMailAttachment(ctx, att)
		writeServiceErr(w, err)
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
	s.svc.StartMailSync(ctx, interval)
}

func (s *Server) syncAllMailAccounts(ctx context.Context) {
	s.svc.SyncAllMailAccounts(ctx)
}
