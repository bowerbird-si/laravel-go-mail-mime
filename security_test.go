package mailmime_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func TestSecurityLimitsEnforced(t *testing.T) {
	t.Run("max input bytes", func(t *testing.T) {
		p := mailmime.NewParser(mailmime.WithMaxInputBytes(64))
		_, err := p.ParseString("Subject: test\r\n\r\n" + strings.Repeat("A", 100))
		if !errors.Is(err, mailmime.ErrInputTooLarge) {
			t.Fatalf("err = %v, want ErrInputTooLarge", err)
		}
	})

	t.Run("max nesting depth", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b0\"\r\n\r\n")
		for i := 0; i < 10; i++ {
			fmt.Fprintf(&b, "--b%d\r\nContent-Type: multipart/mixed; boundary=\"b%d\"\r\n\r\n", i, i+1)
		}
		b.WriteString("--b10\r\nContent-Type: text/plain\r\n\r\ndeep\r\n--b10--\r\n")

		p := mailmime.NewParser(mailmime.WithMaxPartDepth(4))
		msg, err := p.ParseString(b.String())
		if err != nil {
			t.Fatalf("non-strict ParseString returned err: %v", err)
		}
		foundDepthErr := false
		for _, pe := range msg.AllErrors() {
			if errors.Is(pe, mailmime.ErrMaxDepthExceeded) {
				foundDepthErr = true
			}
		}
		if !foundDepthErr {
			t.Fatalf("expected ErrMaxDepthExceeded in AllErrors, got %v", msg.AllErrors())
		}

		strictP := mailmime.NewParser(mailmime.WithMaxPartDepth(4), mailmime.WithStrictLimits(true))
		if _, err := strictP.ParseString(b.String()); !errors.Is(err, mailmime.ErrMaxDepthExceeded) {
			t.Fatalf("strict ParseString err = %v, want ErrMaxDepthExceeded", err)
		}
	})

	t.Run("max part count", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n")
		for i := 0; i < 20; i++ {
			fmt.Fprintf(&b, "--b\r\nContent-Type: text/plain\r\n\r\npart %d\r\n", i)
		}
		b.WriteString("--b--\r\n")

		p := mailmime.NewParser(mailmime.WithMaxPartCount(5), mailmime.WithStrictLimits(true))
		msg, err := p.ParseString(b.String())
		if !errors.Is(err, mailmime.ErrMaxPartsExceeded) {
			t.Fatalf("err = %v, want ErrMaxPartsExceeded", err)
		}
		if msg.ChildCount(nil) > 5 {
			t.Fatalf("ChildCount = %d, want <= 5", msg.ChildCount(nil))
		}
	})

	t.Run("max header count and size", func(t *testing.T) {
		var b strings.Builder
		for i := 0; i < 15; i++ {
			fmt.Fprintf(&b, "X-H-%d: value\r\n", i)
		}
		b.WriteString("\r\nbody")

		p := mailmime.NewParser(mailmime.WithMaxHeaderCount(5), mailmime.WithStrictLimits(true))
		if _, err := p.ParseString(b.String()); !errors.Is(err, mailmime.ErrMaxHeadersExceeded) {
			t.Fatalf("err = %v, want ErrMaxHeadersExceeded", err)
		}

		p2 := mailmime.NewParser(mailmime.WithMaxHeaderBytes(64), mailmime.WithStrictLimits(true))
		if _, err := p2.ParseString(b.String()); !errors.Is(err, mailmime.ErrMaxHeaderSizeExceeded) {
			t.Fatalf("err = %v, want ErrMaxHeaderSizeExceeded", err)
		}
	})

	t.Run("max decoded bytes for base64 and qp", func(t *testing.T) {
		payload := strings.Repeat("Z", 500)
		raw := "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
			base64.StdEncoding.EncodeToString([]byte(payload))
		p := mailmime.NewParser(mailmime.WithMaxDecodedBytes(100))
		msg, err := p.ParseString(raw)
		if err != nil {
			t.Fatalf("ParseString: %v", err)
		}
		if _, err := msg.TextContent(); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
			t.Fatalf("TextContent err = %v, want ErrDecodedSizeLimit", err)
		}

		// Charset expansion (1 byte ISO-8859-1 0xE9 -> 2 bytes UTF-8).
		rawISO := "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=ISO-8859-1\r\n\r\n" + strings.Repeat("\xe9", 60)
		msgISO, err := p.ParseString(rawISO)
		if err != nil {
			t.Fatalf("ParseString ISO: %v", err)
		}
		if _, err := msgISO.TextContent(); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
			t.Fatalf("ISO expansion err = %v, want ErrDecodedSizeLimit", err)
		}
	})

	t.Run("comment nesting depth bounded", func(t *testing.T) {
		deep := strings.Repeat("(", 200) + "secret" + strings.Repeat(")", 200)
		h := mailmime.ParseHeader("X-Test", "before "+deep+" after")
		if h.Value() != "before after" {
			t.Fatalf("Value = %q, want %q", h.Value(), "before after")
		}
	})

	t.Run("strict unsupported charset", func(t *testing.T) {
		raw := "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=X-NO-SUCH-CHARSET\r\n\r\nhello"
		strict := mailmime.NewParser(mailmime.WithStrictCharset(true))
		msg, err := strict.ParseString(raw)
		if err != nil {
			t.Fatalf("ParseString: %v", err)
		}
		if _, err := msg.TextContent(); !errors.Is(err, mailmime.ErrUnsupportedCharset) {
			t.Fatalf("err = %v, want ErrUnsupportedCharset", err)
		}

		lenient := mailmime.NewParser(mailmime.WithStrictCharset(false))
		msg2, _ := lenient.ParseString(raw)
		got, err := msg2.TextContent()
		if err != nil || got != "hello" {
			t.Fatalf("lenient = %q, err=%v", got, err)
		}
		if !msg2.HasErrors() {
			t.Fatalf("expected recorded error on unsupported charset")
		}
	})
}

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"report.pdf", "report.pdf"},
		{"../../etc/passwd", "passwd"},
		{`C:\Windows\System32\evil.exe`, "evil.exe"},
		{"foo\x00bar.txt", "foobar.txt"},
		{"hello\r\nworld\x1f.txt", "helloworld.txt"},
		{"...", ""},
		{"/./../", ""},
		{".hidden.txt", "hidden.txt"},
		{"trailing. .", "trailing"},
		{"dir/sub/résumé.pdf", "résumé.pdf"},
		{"safe\u202Egpj.exe", "safegpj.exe"},
	}
	for _, tc := range cases {
		if got := mailmime.SanitizeFilename(tc.in); got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// Long UTF-8 filename truncation preserves validity and byte limit.
	longName := strings.Repeat("é", 200) + ".pdf"
	san := mailmime.SanitizeFilename(longName)
	if len(san) > 255 || !strings.HasSuffix(san, ".pdf") {
		t.Fatalf("truncated len=%d suffix=%q", len(san), san[len(san)-4:])
	}
}
