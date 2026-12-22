// Package mailbox synchronizes bill attachments from IMAP mailboxes.
package mailbox

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-sasl"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func init() {
	imap.CharsetReader = charset.Reader
}

const (
	defaultMaxMessages      = 200
	defaultMaxAttachmentLen = 8 << 20
)

// AccountConfig is the decrypted configuration used for one IMAP sync.
type AccountConfig struct {
	Email       string
	Host        string
	Port        int
	TLS         bool
	Username    string
	AuthType    string // "password" (default) or "xoauth2"
	Password    string
	AccessToken string
	Folders     []string
	SinceDays   int
	State       map[string]domain.MailFolderState
	Full        bool
}

// xoauth2Client implements the XOAUTH2 SASL mechanism used by Gmail and
// Outlook IMAP.
type xoauth2Client struct {
	username string
	token    string
}

var _ sasl.Client = (*xoauth2Client)(nil)

func (a *xoauth2Client) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + a.username + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2Client) Next(challenge []byte) ([]byte, error) {
	// Servers send a base64-encoded error challenge when the token is
	// rejected; an empty response lets the server finish with NO.
	return []byte{}, nil
}

// Attachment is a CSV/TSV bill extracted from an email.
type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
	SHA256      string
	SizeBytes   int
}

// Message is one email with at least one supported bill attachment.
type Message struct {
	Folder          string
	UID             uint32
	MessageID       string
	Subject         string
	Sender          string
	ReceivedAt      time.Time
	AttachmentCount int
	Attachments     []Attachment
}

// FetchResult is the outcome of syncing one mailbox account.
type FetchResult struct {
	Messages []Message
	State    map[string]domain.MailFolderState
	Scanned  int
	Skipped  int
	Errors   []string
}

// Fetcher abstracts IMAP access so tests can use a deterministic fake.
type Fetcher interface {
	Fetch(ctx context.Context, cfg AccountConfig) (FetchResult, error)
}

// IMAPFetcher fetches messages over IMAP using implicit TLS or STARTTLS.
type IMAPFetcher struct {
	MaxMessages        int
	MaxAttachmentBytes int64
	Timeout            time.Duration
}

func NewIMAPFetcher() *IMAPFetcher {
	return &IMAPFetcher{MaxMessages: defaultMaxMessages, MaxAttachmentBytes: defaultMaxAttachmentLen, Timeout: 30 * time.Second}
}

func (f *IMAPFetcher) maxMessages() int {
	if f.MaxMessages <= 0 {
		return defaultMaxMessages
	}
	return f.MaxMessages
}

func (f *IMAPFetcher) maxAttachmentBytes() int64 {
	if f.MaxAttachmentBytes <= 0 {
		return defaultMaxAttachmentLen
	}
	return f.MaxAttachmentBytes
}

func (f *IMAPFetcher) timeout() time.Duration {
	if f.Timeout <= 0 {
		return 30 * time.Second
	}
	return f.Timeout
}

func (f *IMAPFetcher) Fetch(ctx context.Context, cfg AccountConfig) (FetchResult, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return FetchResult{}, errors.New("IMAP host is required")
	}
	if strings.TrimSpace(cfg.Email) == "" && strings.TrimSpace(cfg.Username) == "" {
		return FetchResult{}, errors.New("mailbox email or username is required")
	}
	authType := strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if authType == "" {
		authType = "password"
	}
	switch authType {
	case "password":
		if cfg.Password == "" {
			return FetchResult{}, errors.New("mailbox password is required")
		}
	case "xoauth2":
		if cfg.AccessToken == "" {
			return FetchResult{}, errors.New("mailbox OAuth access token is required")
		}
	default:
		return FetchResult{}, fmt.Errorf("unsupported mailbox auth type %q", cfg.AuthType)
	}
	port := cfg.Port
	if port <= 0 {
		port = 993
	}
	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		username = strings.TrimSpace(cfg.Email)
	}
	addr := net.JoinHostPort(strings.TrimSpace(cfg.Host), strconv.Itoa(port))
	tlsConfig := &tls.Config{ServerName: strings.TrimSpace(cfg.Host), MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: f.timeout()}
	var c *client.Client
	var err error
	if cfg.TLS {
		c, err = client.DialWithDialerTLS(dialer, addr, tlsConfig)
	} else {
		c, err = client.DialWithDialer(dialer, addr)
		if err == nil {
			err = c.StartTLS(tlsConfig)
		}
	}
	if err != nil {
		return FetchResult{}, fmt.Errorf("连接 IMAP 服务器失败: %w", err)
	}
	defer func() { _ = c.Logout() }()
	c.Timeout = f.timeout()
	if authType == "xoauth2" {
		if err := c.Authenticate(&xoauth2Client{username: username, token: cfg.AccessToken}); err != nil {
			return FetchResult{}, fmt.Errorf("IMAP XOAUTH2 登录失败: %w", err)
		}
	} else if err := c.Login(username, cfg.Password); err != nil {
		return FetchResult{}, fmt.Errorf("IMAP 登录失败: %w", err)
	}
	folders := cfg.Folders
	if len(folders) == 0 {
		folders = []string{"INBOX"}
	}
	sinceDays := cfg.SinceDays
	if sinceDays <= 0 {
		sinceDays = 30
	}
	stateIn := cfg.State
	if stateIn == nil {
		stateIn = map[string]domain.MailFolderState{}
	}
	result := FetchResult{State: map[string]domain.MailFolderState{}}
	for _, folder := range folders {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		folder = strings.TrimSpace(folder)
		if folder == "" {
			continue
		}
		mbox, err := c.Select(folder, true)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 选择文件夹失败: %v", folder, err))
			continue
		}
		state := stateIn[folder]
		reset := cfg.Full || (state.UIDValidity != 0 && mbox.UidValidity != 0 && state.UIDValidity != mbox.UidValidity)
		if reset {
			state = domain.MailFolderState{UIDValidity: mbox.UidValidity}
		}
		if state.UIDValidity == 0 {
			state.UIDValidity = mbox.UidValidity
		}
		now := time.Now().UTC()
		criteria := imap.NewSearchCriteria()
		if cfg.Full || state.LastUID == 0 {
			criteria.Since = now.AddDate(0, 0, -sinceDays)
		} else {
			since := state.LastSyncAt
			if since.IsZero() {
				since = now.AddDate(0, 0, -sinceDays)
			} else {
				// Overlap by two days to tolerate clock skew and late delivery.
				since = since.Add(-48 * time.Hour)
			}
			criteria.Since = since
			criteria.Uid = new(imap.SeqSet)
			criteria.Uid.AddRange(state.LastUID+1, 0)
		}
		uids, err := c.UidSearch(criteria)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 搜索邮件失败: %v", folder, err))
			continue
		}
		sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
		uids = uniqueUIDs(uids)
		if state.LastUID > 0 {
			filtered := uids[:0]
			for _, uid := range uids {
				if uid > state.LastUID {
					filtered = append(filtered, uid)
				}
			}
			uids = filtered
		}
		if max := f.maxMessages(); len(uids) > max {
			uids = uids[:max]
		}
		if len(uids) == 0 {
			state.LastSyncAt = now
			result.State[folder] = state
			continue
		}
		seqSet := new(imap.SeqSet)
		for _, uid := range uids {
			seqSet.AddNum(uid)
		}
		section := &imap.BodySectionName{Peek: true}
		items := []imap.FetchItem{imap.FetchUid, imap.FetchEnvelope, imap.FetchInternalDate, section.FetchItem()}
		messages := make(chan *imap.Message, 8)
		done := make(chan error, 1)
		go func() { done <- c.UidFetch(seqSet, items, messages) }()
		highest := state.LastUID
		for raw := range messages {
			result.Scanned++
			uid := raw.Uid
			if uid == 0 && raw.Envelope != nil {
				uid = raw.SeqNum
			}
			if uid > highest {
				highest = uid
			}
			body := raw.GetBody(section)
			if body == nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: UID %d 没有返回正文", folder, uid))
				continue
			}
			received := raw.InternalDate
			if received.IsZero() && raw.Envelope != nil {
				received = raw.Envelope.Date
			}
			parsed, err := ParseMessage(body, folder, uid, received, f.maxAttachmentBytes())
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: UID %d 解析失败: %v", folder, uid, err))
				continue
			}
			if len(parsed.Attachments) == 0 {
				result.Skipped++
				continue
			}
			result.Messages = append(result.Messages, parsed)
		}
		if err := <-done; err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 拉取邮件失败: %v", folder, err))
			continue
		}
		state.LastUID = highest
		state.LastSyncAt = now
		result.State[folder] = state
	}
	return result, nil
}

func uniqueUIDs(uids []uint32) []uint32 {
	out := uids[:0]
	var last uint32
	for _, uid := range uids {
		if uid == 0 || uid == last {
			continue
		}
		out = append(out, uid)
		last = uid
	}
	return out
}

// ParseMessage extracts metadata and CSV/TSV attachments from a raw RFC 5322 message.
func ParseMessage(r io.Reader, folder string, uid uint32, fallbackDate time.Time, maxAttachmentBytes int64) (Message, error) {
	if maxAttachmentBytes <= 0 {
		maxAttachmentBytes = defaultMaxAttachmentLen
	}
	mr, err := mail.CreateReader(r)
	if err != nil {
		return Message{}, err
	}
	msg := Message{Folder: folder, UID: uid}
	if subject, err := mr.Header.Subject(); err == nil {
		msg.Subject = subject
	}
	if from, err := mr.Header.AddressList("From"); err == nil {
		msg.Sender = formatAddresses(from)
	}
	if id, err := mr.Header.MessageID(); err == nil {
		msg.MessageID = strings.TrimSpace(id)
	}
	if date, err := mr.Header.Date(); err == nil && !date.IsZero() {
		msg.ReceivedAt = date.UTC()
	} else if !fallbackDate.IsZero() {
		msg.ReceivedAt = fallbackDate.UTC()
	} else {
		msg.ReceivedAt = time.Now().UTC()
	}
	attachmentIndex := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Message{}, err
		}
		filename, contentType, disposition := partInfo(part)
		isAttachment := false
		if _, ok := part.Header.(*mail.AttachmentHeader); ok {
			isAttachment = true
		} else if disposition == "attachment" || filename != "" {
			isAttachment = true
		}
		if isAttachment {
			msg.AttachmentCount++
		}
		if !isCSVAttachment(filename, contentType) {
			_, _ = io.Copy(io.Discard, io.LimitReader(part.Body, 1<<20))
			continue
		}
		attachmentIndex++
		data, err := io.ReadAll(io.LimitReader(part.Body, maxAttachmentBytes+1))
		if err != nil {
			return Message{}, err
		}
		if int64(len(data)) > maxAttachmentBytes {
			_, _ = io.Copy(io.Discard, part.Body)
			continue
		}
		text := decodeBillText(data)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if filename == "" {
			filename = fmt.Sprintf("attachment-%d.csv", attachmentIndex)
		}
		filename = filepath.Base(strings.TrimSpace(filename))
		raw := []byte(text)
		sum := sha256.Sum256(raw)
		msg.Attachments = append(msg.Attachments, Attachment{
			Filename: filename, ContentType: contentType, Data: raw,
			SHA256: hex.EncodeToString(sum[:]), SizeBytes: len(raw),
		})
	}
	return msg, nil
}

func partInfo(part *mail.Part) (filename, contentType, disposition string) {
	switch h := part.Header.(type) {
	case *mail.AttachmentHeader:
		filename, _ = h.Filename()
		ct, params, _ := h.ContentType()
		if filename == "" {
			filename = params["name"]
		}
		disp, dparams, _ := h.ContentDisposition()
		if filename == "" {
			filename = dparams["filename"]
		}
		return filename, ct, disp
	case *mail.InlineHeader:
		ct, params, _ := h.ContentType()
		disp, dparams, _ := h.ContentDisposition()
		filename = dparams["filename"]
		if filename == "" {
			filename = params["name"]
		}
		return filename, ct, disp
	}
	return "", "", ""
}

func isCSVAttachment(filename, contentType string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".csv" || ext == ".tsv" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(contentType))
	}
	switch mediaType {
	case "text/csv", "text/tab-separated-values", "application/csv", "text/comma-separated-values":
		return true
	default:
		return false
	}
}

func decodeBillText(data []byte) string {
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	if utf8.Valid(data) {
		return string(data)
	}
	if decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil && utf8.Valid(decoded) {
		return string(decoded)
	}
	return string(data)
}

func formatAddresses(addrs []*mail.Address) string {
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a == nil {
			continue
		}
		if a.Name != "" && a.Address != "" {
			parts = append(parts, fmt.Sprintf("%s <%s>", a.Name, a.Address))
		} else if a.Address != "" {
			parts = append(parts, a.Address)
		} else if a.Name != "" {
			parts = append(parts, a.Name)
		}
	}
	return strings.Join(parts, ", ")
}
