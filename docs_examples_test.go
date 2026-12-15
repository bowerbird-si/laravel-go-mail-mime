package mailmime_test

import (
	"strings"
	"testing"
	"time"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

// TestDocsExamples verifies code snippets from docs/getting-started.md,
// docs/headers-and-parts.md, docs/editing.md, docs/cookbook.md, and docs/home.toml.
func TestDocsExamples(t *testing.T) {
	// docs/getting-started.md
	raw := "Subject: =?UTF-8?Q?Caf=C3=A9_report?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Hello from mailmime."
	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	text, err := msg.TextContent()
	if err != nil || msg.Subject() != "Café report" || text != "Hello from mailmime." {
		t.Fatalf("getting-started mismatch: subj=%q text=%q err=%v", msg.Subject(), text, err)
	}

	// docs/headers-and-parts.md: ParseHeaderAs + RFC 2231
	hDate := mailmime.ParseHeaderAs("X-Scheduled-At", "Tue, 15 Dec 2026 10:30:00 +0000", mailmime.HeaderKindDate)
	dt := hDate.(*mailmime.DateHeader).DateTime()
	if dt == nil || dt.UTC().Format(time.RFC3339) != "2026-12-15T10:30:00Z" {
		t.Fatalf("ParseHeaderAs Date: %v", dt)
	}
	hParam := mailmime.ParseHeader(
		mailmime.HeaderContentDisposition,
		`attachment; filename*0*=UTF-8''r%C3%A9sum%C3%A9-; filename*1*=2026.txt`,
	).(*mailmime.ParameterHeader)
	if got := hParam.ValueFor("filename"); got != "résumé-2026.txt" {
		t.Fatalf("RFC 2231 filename = %q", got)
	}

	// docs/editing.md & docs/home.toml: build and serialise
	built := mailmime.NewMessage()
	built.SetRawHeader(mailmime.HeaderSubject, "Monthly Statement")
	built.SetTextPart("Your statement is attached.")
	built.SetHTMLPart("<p>Your statement is attached.</p>")
	built.AddAttachmentPart([]byte("%PDF-1.7"), "application/pdf", mailmime.AttachmentOptions{
		Filename: "statement.pdf",
	})
	wire, err := built.Bytes()
	if err != nil || len(wire) == 0 {
		t.Fatalf("Bytes: err=%v len=%d", err, len(wire))
	}

	// docs/cookbook.md: strip HTML & override charset
	reparsed, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	reparsed.RemoveAllHTMLParts(true)
	reparsed.SetRawHeader("X-Processed", "plain-only")
	outWire, err := reparsed.Bytes()
	if err != nil || !strings.Contains(string(outWire), "X-Processed: plain-only") {
		t.Fatalf("strip HTML recipe failed: err=%v", err)
	}

	parser := mailmime.NewParser(mailmime.WithDefaultFallbackCharset("UTF-8"))
	legacy, err := parser.ParseString("Content-Type: text/plain; charset=ASCII\r\n\r\n" + string([]byte{0xE9}))
	if err != nil {
		t.Fatalf("legacy ParseString: %v", err)
	}
	if part := legacy.TextPart(); part != nil {
		part.SetCharsetOverride("ISO-8859-1")
	}
	if got, err := legacy.TextContent(); err != nil || got != "é" {
		t.Fatalf("charset override recipe = %q, err=%v", got, err)
	}
}
