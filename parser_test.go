package mailmime_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func TestParseMultipartMixedAlternativeRelated(t *testing.T) {
	raw := strings.Join([]string{
		"From: Alice <alice@example.com>",
		"To: Bob <bob@example.test>",
		"Subject: =?UTF-8?Q?Monthly_Report_=E2=80=94_Dec?=",
		"Message-ID: <msg-001@example.com>",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="outer"`,
		"",
		"Preamble ignored by MIME readers.",
		"--outer",
		`Content-Type: multipart/alternative; boundary="alt"`,
		"",
		"--alt",
		"Content-Type: text/plain; charset=ISO-8859-1",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"Caf=E9 report=",
		" ready.",
		"--alt",
		`Content-Type: multipart/related; boundary="rel"`,
		"",
		"--rel",
		"Content-Type: text/html; charset=UTF-8",
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("<p>Café <img src=\"cid:logo1\"></p>")),
		"--rel",
		"Content-Type: image/png; name=\"logo.png\"",
		"Content-ID: <logo1>",
		"Content-Disposition: inline; filename=\"logo.png\"",
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("PNGDATA")),
		"--rel--",
		"--alt--",
		"--outer",
		`Content-Type: application/pdf; name="invoice.pdf"`,
		`Content-Disposition: attachment; filename*=UTF-8''invoice%20%231.pdf`,
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte("%PDF-1.7")),
		"--outer--",
		"",
	}, "\r\n")

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if !msg.IsMIME() || !msg.IsMultiPart() {
		t.Fatalf("expected MIME multipart message")
	}
	if msg.Subject() != "Monthly Report — Dec" {
		t.Fatalf("Subject = %q", msg.Subject())
	}
	if msg.MessageID() != "msg-001@example.com" {
		t.Fatalf("MessageID = %q", msg.MessageID())
	}
	if got, err := msg.TextContent(); err != nil || got != "Café report ready." {
		t.Fatalf("TextContent = %q, err=%v", got, err)
	}
	if got, err := msg.HTMLContent(); err != nil || got != `<p>Café <img src="cid:logo1"></p>` {
		t.Fatalf("HTMLContent = %q, err=%v", got, err)
	}
	if msg.TextPartCount() != 1 || msg.HTMLPartCount() != 1 {
		t.Fatalf("counts: text=%d html=%d", msg.TextPartCount(), msg.HTMLPartCount())
	}

	// Inline image is reachable by Content-ID and also listed as attachment (matching PHP PartFilter).
	logo := msg.PartByContentID("<logo1>")
	if logo == nil {
		t.Fatalf("PartByContentID(logo1) = nil")
	}
	if logo.Filename() != "logo.png" {
		t.Fatalf("logo filename = %q", logo.Filename())
	}
	if b, err := logo.BinaryContent(); err != nil || string(b) != "PNGDATA" {
		t.Fatalf("logo binary = %q, err=%v", string(b), err)
	}

	if msg.AttachmentCount() != 2 {
		t.Fatalf("AttachmentCount = %d, want 2", msg.AttachmentCount())
	}
	pdf := msg.AttachmentPart(1)
	if pdf == nil || pdf.Filename() != "invoice #1.pdf" {
		t.Fatalf("pdf = %v, filename=%q", pdf, pdf.Filename())
	}
	if b, err := pdf.BinaryContent(); err != nil || string(b) != "%PDF-1.7" {
		t.Fatalf("pdf binary = %q, err=%v", string(b), err)
	}

	// Unmodified message preserves raw bytes verbatim.
	serialized, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if string(serialized) != raw {
		t.Fatalf("unmodified Bytes() differed from raw input")
	}
}

func TestParseNonMimeUUEncoded(t *testing.T) {
	raw := strings.Join([]string{
		"From: sender@example.com",
		"Subject: Legacy mail",
		"",
		"Hello from plain text.",
		"begin 644 greet.txt",
		",2&5L;&\\@5U]O<FQD",
		"`",
		"end",
		"",
	}, "\r\n")

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if msg.IsMIME() {
		t.Fatalf("expected non-MIME message")
	}
	txt, err := msg.TextContent()
	if err != nil || !strings.Contains(txt, "Hello from plain text.") {
		t.Fatalf("TextContent = %q, err=%v", txt, err)
	}
	if msg.AttachmentCount() != 1 {
		t.Fatalf("AttachmentCount = %d, want 1", msg.AttachmentCount())
	}
	att := msg.AttachmentPart(0)
	if !att.IsUUEncoded() || att.Filename() != "greet.txt" || att.UnixFileMode() != 644 {
		t.Fatalf("UU part = isUU:%v fn:%q mode:%d", att.IsUUEncoded(), att.Filename(), att.UnixFileMode())
	}
	if att.ContentType() != "application/octet-stream" || att.ContentTransferEncoding() != "x-uuencode" {
		t.Fatalf("UU metadata ct=%q cte=%q", att.ContentType(), att.ContentTransferEncoding())
	}
	decoded, err := att.BinaryContent()
	if err != nil {
		t.Fatalf("BinaryContent: %v", err)
	}
	if string(decoded) != "Hello W_orld" {
		t.Fatalf("UU decoded = %q, want %q", string(decoded), "Hello W_orld")
	}
}

func TestCharsetsAndTransferEncodings(t *testing.T) {
	// Windows-1252 euro sign (0x80) and smart quotes.
	win1252 := []byte{0x80, 0x20, 0x31, 0x30}
	out, err := mailmime.ConvertCharset(win1252, "cp1252", "UTF-8", 1024)
	if err != nil || string(out) != "€ 10" {
		t.Fatalf("cp1252 -> UTF-8 = %q, err=%v", string(out), err)
	}

	// UTF-7 decoding.
	utf7, err := mailmime.ConvertCharset([]byte("Hi +ZeVnLIqe-!"), "UTF-7", "UTF-8", 1024)
	if err != nil || string(utf7) != "Hi 日本語!" {
		t.Fatalf("UTF-7 -> UTF-8 = %q, err=%v", string(utf7), err)
	}

	// Shift-JIS round-trip.
	sjis, err := mailmime.ConvertCharset([]byte("日本語"), "UTF-8", "shift_jis", 1024)
	if err != nil {
		t.Fatalf("UTF-8 -> Shift-JIS: %v", err)
	}
	back, err := mailmime.ConvertCharset(sjis, "cp932", "UTF-8", 1024)
	if err != nil || string(back) != "日本語" {
		t.Fatalf("Shift-JIS -> UTF-8 = %q, err=%v", string(back), err)
	}

	// Charset override on part.
	raw := "Content-Type: text/plain; charset=ASCII\r\n\r\n" + string([]byte{0xE9})
	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	msg.SetCharsetOverride("ISO-8859-1")
	if got, err := msg.TextContent(); err != nil || got != "é" {
		t.Fatalf("charset override = %q, err=%v", got, err)
	}

	// SaveContent writes binary bytes.
	var buf bytes.Buffer
	if err := msg.SaveContent(&buf); err != nil {
		t.Fatalf("SaveContent: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), []byte{0xE9}) {
		t.Fatalf("SaveContent = %x", buf.Bytes())
	}
}
