package mailmime_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func TestMessageBuildEditAndRoundTrip(t *testing.T) {
	msg := mailmime.NewMessage()
	msg.SetRawHeader(mailmime.HeaderFrom, "Sender <sender@example.com>")
	msg.SetRawHeader(mailmime.HeaderTo, "Recipient <recipient@example.test>")
	msg.SetRawHeader(mailmime.HeaderSubject, "Edited Message")

	msg.SetTextPart("Hello plain café!")
	msg.SetHTMLPart("<p>Hello HTML café!</p>")
	msg.AddAttachmentPart([]byte("binary-payload-123"), "application/octet-stream", mailmime.AttachmentOptions{
		Filename: "data.bin",
	})

	wire, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}

	reparsed, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if reparsed.Subject() != "Edited Message" {
		t.Fatalf("Subject = %q", reparsed.Subject())
	}
	if txt, err := reparsed.TextContent(); err != nil || txt != "Hello plain café!" {
		t.Fatalf("TextContent = %q, err=%v", txt, err)
	}
	if html, err := reparsed.HTMLContent(); err != nil || html != "<p>Hello HTML café!</p>\r\n" {
		t.Fatalf("HTMLContent = %q, err=%v", html, err)
	}
	if reparsed.AttachmentCount() != 1 {
		t.Fatalf("AttachmentCount = %d", reparsed.AttachmentCount())
	}
	att := reparsed.AttachmentPart(0)
	if att.Filename() != "data.bin" {
		t.Fatalf("att filename = %q", att.Filename())
	}
	if data, err := att.BinaryContent(); err != nil || string(data) != "binary-payload-123" {
		t.Fatalf("att binary = %q, err=%v", string(data), err)
	}

	// Remove HTML part and attachment, re-serialize and re-parse.
	reparsed.RemoveAllHTMLParts()
	reparsed.RemoveAttachmentPart(0)

	wire2, err := reparsed.Bytes()
	if err != nil {
		t.Fatalf("Bytes2: %v", err)
	}
	reparsed2, err := mailmime.ParseBytes(wire2)
	if err != nil {
		t.Fatalf("ParseBytes2: %v", err)
	}
	if reparsed2.HTMLPartCount() != 0 || reparsed2.AttachmentCount() != 0 {
		t.Fatalf("after removal: html=%d att=%d", reparsed2.HTMLPartCount(), reparsed2.AttachmentCount())
	}
	if txt, err := reparsed2.TextContent(); err != nil || txt != "Hello plain café!" {
		t.Fatalf("after removal TextContent = %q, err=%v", txt, err)
	}
}

func TestMultipartSignedHelpers(t *testing.T) {
	msg := mailmime.NewMessage()
	msg.SetRawHeader(mailmime.HeaderFrom, "signer@example.com")
	msg.SetRawHeader(mailmime.HeaderContentType, "text/plain; charset=utf-8")
	msg.SetRawHeader(mailmime.HeaderContentTransferEncoding, "8bit")
	msg.SetContentString("Signed body line 1\nLine 2")

	msg.SetAsMultipartSigned("pgp-sha256", "application/pgp-signature")
	msg.SetSignature("-----BEGIN PGP SIGNATURE-----\nFAKE\n-----END PGP SIGNATURE-----")

	if msg.ContentType() != "multipart/signed" {
		t.Fatalf("ContentType = %q", msg.ContentType())
	}
	signedStr, err := msg.SignedMessageString()
	if err != nil {
		t.Fatalf("SignedMessageString: %v", err)
	}
	if !strings.Contains(signedStr, "quoted-printable") {
		t.Fatalf("expected 8bit text part to become quoted-printable, got:\n%s", signedStr)
	}
	// Ensure normalized CRLF (no bare LF).
	if strings.Contains(strings.ReplaceAll(signedStr, "\r\n", ""), "\n") {
		t.Fatalf("expected all newlines normalized to CRLF")
	}

	sig := msg.SignaturePart()
	if sig == nil || !sig.IsSignaturePart() {
		t.Fatalf("SignaturePart invalid")
	}
	if msg.AttachmentCount() != 0 {
		t.Fatalf("signature part must not be counted as attachment, got %d", msg.AttachmentCount())
	}
	sigBody, err := sig.Content()
	if err != nil || !strings.Contains(sigBody, "BEGIN PGP SIGNATURE") {
		t.Fatalf("sig content = %q, err=%v", sigBody, err)
	}
}

func TestAddAttachmentFromFileAndSaveToFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(inPath, []byte("file-attachment-body"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	msg := mailmime.NewMessage()
	msg.SetTextPart("See attached.")
	if _, err := msg.AddAttachmentPartFromFile(inPath, "text/plain"); err != nil {
		t.Fatalf("AddAttachmentPartFromFile: %v", err)
	}

	emlPath := filepath.Join(dir, "out.eml")
	if err := msg.SaveToFile(emlPath); err != nil {
		t.Fatalf("SaveToFile: %v", err)
	}
	loaded, err := mailmime.ParseFile(emlPath)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if loaded.AttachmentCount() != 1 {
		t.Fatalf("AttachmentCount = %d", loaded.AttachmentCount())
	}
	attOut := filepath.Join(dir, "extracted.txt")
	if err := loaded.AttachmentPart(0).SaveContentToFile(attOut); err != nil {
		t.Fatalf("SaveContentToFile: %v", err)
	}
	got, err := os.ReadFile(attOut)
	if err != nil || string(got) != "file-attachment-body" {
		t.Fatalf("extracted = %q, err=%v", string(got), err)
	}
}
