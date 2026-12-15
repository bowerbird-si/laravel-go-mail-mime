package mailmime_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func FuzzParse(f *testing.F) {
	f.Add([]byte("From: a@example.com\r\nSubject: Hi\r\n\r\nBody"))
	f.Add([]byte("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nhi\r\n--b--\r\n"))
	f.Add([]byte("Subject: UU\r\n\r\ntext\r\nbegin 644 f.txt\r\n#0V%T\r\n`\r\nend\r\n"))
	f.Add([]byte("Content-Type: text/plain; charset=ISO-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n=E9=\r\n"))
	f.Add([]byte("MIME-Version: 1.0\r\nContent-Type: text/plain; foo\\\r\n\r\nbody"))
	f.Add([]byte("MIME-Version: 1.0\r\nContent-Type: text/plain; foo=bar\\\r\n\r\nbody"))

	parser := mailmime.NewParser(
		mailmime.WithMaxPartDepth(16),
		mailmime.WithMaxPartCount(64),
		mailmime.WithMaxHeaderCount(64),
		mailmime.WithMaxHeaderBytes(16384),
		mailmime.WithMaxInputBytes(65536),
		mailmime.WithMaxDecodedBytes(65536),
	)

	f.Fuzz(func(t *testing.T, data []byte) {
		msg, err := parser.ParseBytes(data)
		if err != nil || msg == nil {
			return
		}
		_ = msg.Subject()
		_ = msg.MessageID()
		_, _ = msg.TextContent()
		_, _ = msg.HTMLContent()
		for _, h := range msg.AllHeaders() {
			_ = h.Value()
			_ = h.DecodedValue()
		}
		for _, att := range msg.AllAttachmentParts() {
			_ = att.SafeFilename()
			_, _ = att.BinaryContent()
		}
		_ = msg.ValidateForForwarding()
		_, _ = msg.Bytes()
		// Exercise modified re-serialization path as well as untouched raw bytes.
		_ = msg.SetHeaderChecked("X-Fuzz", "ok")
		_, _ = msg.Bytes()
	})
}

func FuzzParseHeader(f *testing.F) {
	f.Add("From", `=?UTF-8?Q?A=C3=A9?= <a@example.com>, Group: b@example.test;`)
	f.Add("Content-Disposition", `attachment; filename*0*=UTF-8''a%20; filename*1*=b.txt`)
	f.Add("Date", `Thu, 13 Mar 2014 15:02:47 +0000 (UTC)`)
	f.Add("Received", `from a (b.example [192.0.2.1]) by c; Thu, 13 Mar 2014 15:02:47 +0000`)
	f.Add("References", `<1@example.com> (c) <2@example.test>`)
	f.Add("Subject", `=?ISO-8859-1?B?Y2Fm6Q==?=`)
	f.Add("Content-Type", `text/plain; foo\`)
	f.Add("Content-Type", `text/plain; foo=bar\`)

	f.Fuzz(func(t *testing.T, name, value string) {
		if len(name) > 256 || len(value) > 8192 {
			return
		}
		h := mailmime.ParseHeader(name, value)
		_ = h.Value()
		_ = h.DecodedValue()
		_ = h.Comments()
	})
}

func FuzzSanitizeFilename(f *testing.F) {
	f.Add("../../etc/passwd")
	f.Add("a\x00b/c\\d.txt")
	f.Add("normal.pdf")
	f.Add("C:\\dir\\..\\file.exe")

	f.Fuzz(func(t *testing.T, name string) {
		if len(name) > 4096 {
			return
		}
		got := mailmime.SanitizeFilename(name)
		if strings.ContainsAny(got, "/\\\x00<>:\"|?*") {
			t.Fatalf("SanitizeFilename(%q) leaked unsafe char: %q", name, got)
		}
		if got == "." || got == ".." {
			t.Fatalf("SanitizeFilename(%q) returned traversal segment: %q", name, got)
		}
		if len(got) > 255 {
			t.Fatalf("SanitizeFilename(%q) exceeded 255 bytes: %d", name, len(got))
		}
		if !utf8.ValidString(got) {
			t.Fatalf("SanitizeFilename(%q) produced invalid UTF-8: %q", name, got)
		}
	})
}
