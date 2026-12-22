package mailbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestCipherRoundTrip(t *testing.T) {
	c, err := NewCipher([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := c.Encrypt("app-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == "app-password-123" || !strings.HasPrefix(encrypted, "v1:") {
		t.Fatalf("unexpected ciphertext %q", encrypted)
	}
	plain, err := c.Decrypt(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "app-password-123" {
		t.Fatalf("decrypted = %q", plain)
	}
	other, _ := NewCipher([]byte("other-secret"))
	if _, err := other.Decrypt(encrypted); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}
}

func TestLoadOrCreateKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mail.key")
	first, err := LoadOrCreateKey("", path)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 {
		t.Fatalf("key len = %d", len(first))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %o", info.Mode().Perm())
	}
	second, err := LoadOrCreateKey("", path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("key file was not reused")
	}
	explicit, err := LoadOrCreateKey("explicit-secret", path)
	if err != nil {
		t.Fatal(err)
	}
	if string(explicit) != "explicit-secret" {
		t.Fatalf("explicit key = %q", explicit)
	}
}

func TestParseMessageExtractsCSVAttachments(t *testing.T) {
	csvBody := "date,amount,description\n2026-03-01,12.50,lunch\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(csvBody))
	raw := strings.Join([]string{
		"From: Bank Bill <bills@example.com>",
		"To: me@example.com",
		"Subject: Monthly statement",
		"Message-ID: <m1@example.com>",
		"Date: Mon, 02 Jan 2006 15:04:05 -0700",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="b1"`,
		"",
		"--b1",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Your bill is attached.",
		"--b1",
		`Content-Type: text/csv; name="bill.csv"`,
		`Content-Disposition: attachment; filename="bill.csv"`,
		"Content-Transfer-Encoding: base64",
		"",
		b64,
		"--b1",
		`Content-Type: application/pdf; name="statement.pdf"`,
		`Content-Disposition: attachment; filename="statement.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("%PDF-1.4")),
		"--b1--",
		"",
	}, "\r\n")
	msg, err := ParseMessage(strings.NewReader(raw), "INBOX", 42, time.Time{}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Subject != "Monthly statement" || msg.MessageID != "m1@example.com" || !strings.Contains(msg.Sender, "bills@example.com") {
		t.Fatalf("unexpected metadata: %+v", msg)
	}
	if msg.AttachmentCount != 2 || len(msg.Attachments) != 1 {
		t.Fatalf("attachment count=%d csv=%d", msg.AttachmentCount, len(msg.Attachments))
	}
	att := msg.Attachments[0]
	if att.Filename != "bill.csv" || string(att.Data) != csvBody || att.SizeBytes != len(csvBody) {
		t.Fatalf("unexpected attachment: %+v", att)
	}
	sum := sha256.Sum256([]byte(csvBody))
	if att.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 = %s", att.SHA256)
	}
}

func TestParseMessageDecodesGB18030CSV(t *testing.T) {
	utf8CSV := "日期,金额,说明\n2026-03-01,12.50,午餐\n"
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(utf8CSV))
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Join([]string{
		"From: Bank <bank@example.com>",
		"Subject: Bill",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="b1"`,
		"",
		"--b1",
		`Content-Type: text/csv; name="gbk.csv"`,
		`Content-Disposition: attachment; filename="gbk.csv"`,
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString(gbk),
		"--b1--",
		"",
	}, "\r\n")
	msg, err := ParseMessage(strings.NewReader(raw), "INBOX", 7, time.Time{}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.Attachments) != 1 || string(msg.Attachments[0].Data) != utf8CSV {
		t.Fatalf("unexpected decoded attachment: %+v", msg.Attachments)
	}
}

func TestXOAuth2ClientPayload(t *testing.T) {
	client := &xoauth2Client{username: "bills@example.com", token: "access-token"}
	mech, ir, err := client.Start()
	if err != nil {
		t.Fatal(err)
	}
	if mech != "XOAUTH2" {
		t.Fatalf("mechanism = %q, want XOAUTH2", mech)
	}
	want := "user=bills@example.com\x01auth=Bearer access-token\x01\x01"
	if string(ir) != want {
		t.Fatalf("initial response = %q, want %q", string(ir), want)
	}
	reply, err := client.Next([]byte("error challenge"))
	if err != nil {
		t.Fatalf("Next error: %v", err)
	}
	if len(reply) != 0 {
		t.Fatalf("Next response = %q, want empty", string(reply))
	}
}
