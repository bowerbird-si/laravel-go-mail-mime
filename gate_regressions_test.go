package mailmime_test

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func TestTrailingBackslashParameterTermination(t *testing.T) {
	cases := []string{
		`text/plain; foo\`,
		`text/plain; foo=bar\`,
		`multipart/mixed; boundary=abc\`,
		`text/plain; \`,
		`attachment; filename="ok"; trailing\`,
	}
	for _, raw := range cases {
		h := mailmime.ParseHeader("Content-Type", raw)
		if h == nil {
			t.Fatalf("ParseHeader(%q) returned nil", raw)
		}
		msg, err := mailmime.ParseString("MIME-Version: 1.0\r\nContent-Type: " + raw + "\r\n\r\nbody")
		if err != nil {
			t.Fatalf("ParseString(%q): %v", raw, err)
		}
		if msg.ContentType() == "" {
			t.Fatalf("ParseString(%q): empty content type", raw)
		}
	}
}

func TestHeaderLinearTimeScaling(t *testing.T) {
	// Malformed repeated "=?" prefixes must not cause quadratic rescanning.
	badWords := strings.Repeat("=?utf-8?q?", 4000)
	start := time.Now()
	_ = mailmime.ParseHeader("Subject", badWords)
	_ = mailmime.ParseHeader("Content-Type", "text/plain; name="+badWords)
	_ = mailmime.ParseHeader("From", badWords+" <alice@example.test>")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("malformed encoded-word headers took %v (possible quadratic scan)", elapsed)
	}

	// Deeply nested colon groups must not recurse or blow up quadratically.
	nested := strings.Repeat("g:", 1000) + " alice@example.test;"
	start = time.Now()
	h := mailmime.ParseHeader("To", nested)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("nested address groups took %v", elapsed)
	}
	if h == nil {
		t.Fatal("expected non-nil AddressHeader")
	}
}

func TestUUEncodedBudgetsAndShortLineValidation(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("Subject: Many UU\r\n\r\nBody text\r\n")
	for i := 0; i < 50; i++ {
		raw.WriteString("begin 644 file.bin\r\n#0V%T\r\n`\r\nend\r\n")
	}
	p := mailmime.NewParser(mailmime.WithMaxPartCount(3))
	msg, err := p.ParseString(raw.String())
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if got := msg.AttachmentCount(); got > 3 {
		t.Fatalf("AttachmentCount() = %d, want <= 3", got)
	}
	if !msg.IsIncomplete() {
		t.Fatal("expected IsIncomplete() = true after hitting MaxPartCount")
	}

	// Forged 1-byte UU lines claiming length 45 ('M') must not expand to 45 zero bytes each.
	forged := "Subject: Forged UU\r\n\r\nbegin 644 zero.bin\r\n" + strings.Repeat("M\r\n", 200) + "end\r\n"
	msg2, err := mailmime.ParseString(forged)
	if err != nil {
		t.Fatalf("ParseString forged UU: %v", err)
	}
	att := msg2.AttachmentPart(0)
	if att == nil {
		t.Fatal("expected UU attachment")
	}
	bin, err := att.BinaryContent()
	if err != nil {
		t.Fatalf("BinaryContent: %v", err)
	}
	if len(bin) != 0 {
		t.Fatalf("forged short UU lines produced %d bytes, want 0", len(bin))
	}
}

func TestNestedMultipartHeaderEditPreservesTree(t *testing.T) {
	raw := strings.Join([]string{
		`MIME-Version: 1.0`,
		`Subject: Original`,
		`Content-Type: multipart/mixed; boundary="outer"`,
		``,
		`--outer`,
		`Content-Type: multipart/alternative; boundary="inner"`,
		``,
		`--inner`,
		`Content-Type: text/plain; charset=utf-8`,
		``,
		`Plain body`,
		`--inner`,
		`Content-Type: text/html; charset=utf-8`,
		``,
		`<p>HTML body</p>`,
		`--inner--`,
		`--outer`,
		`Content-Type: application/octet-stream`,
		`Content-Disposition: attachment; filename="doc.bin"`,
		`Content-Transfer-Encoding: base64`,
		``,
		`aGVsbG8=`,
		`--outer--`,
		``,
	}, "\r\n")

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	if msg.ChildCount(nil) != 2 {
		t.Fatalf("initial ChildCount = %d, want 2", msg.ChildCount(nil))
	}
	altWire, err := msg.Child(0, nil).Bytes()
	if err != nil {
		t.Fatalf("Child(0).Bytes: %v", err)
	}
	if bytes.Contains(altWire, []byte("--outer")) {
		t.Fatalf("nested multipart raw bytes leaked outer boundary:\n%q", string(altWire))
	}

	msg.SetRawHeader("Subject", "Updated")
	out, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes(): %v", err)
	}
	reparsed, err := mailmime.ParseBytes(out)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if reparsed.ChildCount(nil) != 2 {
		t.Fatalf("reparsed ChildCount = %d, want 2\nwire:\n%s", reparsed.ChildCount(nil), string(out))
	}
	if reparsed.Subject() != "Updated" {
		t.Fatalf("Subject = %q, want Updated", reparsed.Subject())
	}
	if reparsed.AttachmentCount() != 1 {
		t.Fatalf("AttachmentCount = %d, want 1", reparsed.AttachmentCount())
	}
	got, err := reparsed.AttachmentPart(0).BinaryContent()
	if err != nil || string(got) != "hello" {
		t.Fatalf("attachment bytes = (%q, %v), want hello", string(got), err)
	}
}

func TestSetAsMultipartSignedPreserves8bitAttachmentBytes(t *testing.T) {
	raw := strings.Join([]string{
		`MIME-Version: 1.0`,
		`Content-Type: multipart/mixed; boundary="mix"`,
		``,
		`--mix`,
		`Content-Type: text/plain; charset=utf-8`,
		``,
		`Body`,
		`--mix`,
		`Content-Type: application/octet-stream`,
		`Content-Disposition: attachment; filename="raw.bin"`,
		`Content-Transfer-Encoding: 8bit`,
		``,
		`hello`,
		`--mix--`,
		``,
	}, "\r\n")

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	msg.SetAsMultipartSigned("sha256", "application/pkcs7-signature")

	// Before serialization, attachment BinaryContent must still be "hello".
	att := msg.AttachmentPart(0)
	if att == nil {
		t.Fatal("missing attachment after SetAsMultipartSigned")
	}
	if !strings.EqualFold(att.ContentTransferEncoding(), "base64") {
		t.Fatalf("CTE = %q, want base64", att.ContentTransferEncoding())
	}
	before, err := att.BinaryContent()
	if err != nil || string(before) != "hello" {
		t.Fatalf("before serialize BinaryContent = (%x, %v), want %x", before, err, []byte("hello"))
	}

	wire, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	reparsed, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	after, err := reparsed.AttachmentPart(0).BinaryContent()
	if err != nil || string(after) != "hello" {
		t.Fatalf("after reparse BinaryContent = (%x, %v), want %x", after, err, []byte("hello"))
	}
}

func TestEditPreservesBodyAndPropagatesDecodedSizeLimit(t *testing.T) {
	p := mailmime.NewParser(mailmime.WithMaxDecodedBytes(4))
	msg, err := p.ParseString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nSubject: Short limit\r\n\r\nhello")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	msg.AddAttachmentPart([]byte("ok"), "application/octet-stream", mailmime.AttachmentOptions{Filename: "a.bin"})
	wire, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes after adding attachment: %v", err)
	}
	// Original 5-byte body must not have been silently discarded during tree move.
	full, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("reparse with default limits: %v", err)
	}
	txt, err := full.TextContent()
	if err != nil || txt != "hello" {
		t.Fatalf("moved text body = (%q, %v), want hello", txt, err)
	}

	// Explicitly setting a 5-byte body under MaxDecodedBytes=4 must fail serialization.
	msg2, err := p.ParseString("Subject: Strict encode\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString msg2: %v", err)
	}
	msg2.SetTextPart("hello", "utf-8")
	if _, err := msg2.Bytes(); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("Bytes() err = %v, want ErrDecodedSizeLimit", err)
	}
}

func TestUUNewlineFramingAndTrailingLiteralCR(t *testing.T) {
	// 1. Adding UU attachment to plain body without trailing newline.
	msg, err := mailmime.ParseString("Subject: Plain\r\n\r\nhello")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	uu := mailmime.NewUUEncodedPart(644, "note.txt")
	uu.SetContentString("payload")
	msg.AddChild(uu)
	wire, err := msg.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	reparsed, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("reparse UU: %v", err)
	}
	if reparsed.AttachmentCount() != 1 {
		t.Fatalf("AttachmentCount = %d, want 1\nwire:\n%q", reparsed.AttachmentCount(), string(wire))
	}
	got, err := reparsed.AttachmentPart(0).BinaryContent()
	if err != nil || string(got) != "payload" {
		t.Fatalf("UU payload = (%q, %v), want payload", string(got), err)
	}

	// 2. Binary MIME part ending in literal '\r' before "\r\n--boundary".
	binRaw := "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: binary\r\n\r\n" +
		"abc\r\r\n--b--\r\n"
	msgBin, err := mailmime.ParseString(binRaw)
	if err != nil {
		t.Fatalf("ParseString binRaw: %v", err)
	}
	binPart := msgBin.Child(0, nil)
	if binPart == nil {
		t.Fatal("missing child part")
	}
	gotBin, err := binPart.BinaryContent()
	if err != nil {
		t.Fatalf("BinaryContent: %v", err)
	}
	wantBin := []byte("abc\r")
	if !bytes.Equal(gotBin, wantBin) {
		t.Fatalf("BinaryContent = %x, want %x", gotBin, wantBin)
	}
}

func TestHeaderTokenAccountingAndStrictMode(t *testing.T) {
	// Budget of 3 tokens must allow "one two" ("one", " ", "two" = 3 tokens) without error.
	p := mailmime.NewParser(mailmime.WithMaxMessageHeaderTokenCount(3))
	msg, err := p.ParseString("X-Example: one two\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	h := msg.Header("X-Example")
	if h == nil || h.Value() != "one two" {
		t.Fatalf("Header = %v", h)
	}
	if len(h.Errors()) > 0 {
		t.Fatalf("unexpected errors for 3 tokens within budget 3: %+v", h.Errors())
	}

	// StrictLimits must surface header token exhaustion directly from Parse.
	strict := mailmime.NewParser(
		mailmime.WithMaxHeaderTokenCount(2),
		mailmime.WithStrictLimits(true),
	)
	_, err = strict.ParseString("Subject: one two three\r\n\r\nhi")
	if !errors.Is(err, mailmime.ErrMaxHeaderTokensExceeded) {
		t.Fatalf("StrictLimits ParseString err = %v, want ErrMaxHeaderTokensExceeded", err)
	}
}

func TestValidateForForwardingAndExactHeaders(t *testing.T) {
	// Clean complete message passes ValidateForForwarding.
	clean, err := mailmime.ParseString("MIME-Version: 1.0\r\nContent-Type: text/plain\r\n\r\nok")
	if err != nil {
		t.Fatalf("ParseString clean: %v", err)
	}
	if err := clean.ValidateForForwarding(); err != nil {
		t.Fatalf("ValidateForForwarding clean = %v, want nil", err)
	}

	// Duplicate Content-Type triggers ErrAmbiguousHeaders.
	dup, err := mailmime.ParseString("MIME-Version: 1.0\r\nContent-Type: text/plain\r\nContent-Type: text/html\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString dup: %v", err)
	}
	if err := dup.ValidateForForwarding(); !errors.Is(err, mailmime.ErrAmbiguousHeaders) {
		t.Fatalf("ValidateForForwarding dup = %v, want ErrAmbiguousHeaders", err)
	}

	// Punctuation-mangled Content_Type triggers ErrAmbiguousHeaders and is NOT matched by ExactHeader.
	mangled, err := mailmime.ParseString("MIME-Version: 1.0\r\nContent_Type: text/html\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString mangled: %v", err)
	}
	if mangled.ExactHeader("Content-Type") != nil {
		t.Fatal("ExactHeader matched punctuation-mangled Content_Type")
	}
	if len(mangled.ExactHeaders("Content_Type")) != 1 {
		t.Fatal("ExactHeaders did not match exact wire name Content_Type")
	}
	if err := mangled.ValidateForForwarding(); !errors.Is(err, mailmime.ErrAmbiguousHeaders) {
		t.Fatalf("ValidateForForwarding mangled = %v, want ErrAmbiguousHeaders", err)
	}

	// Incomplete parse triggers ErrIncompleteParse.
	p := mailmime.NewParser(mailmime.WithMaxHeaderCount(1))
	inc, err := p.ParseString("Subject: A\r\nFrom: alice@example.test\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString inc: %v", err)
	}
	if !inc.IsIncomplete() {
		t.Fatal("expected IsIncomplete() = true")
	}
	if err := inc.ValidateForForwarding(); !errors.Is(err, mailmime.ErrIncompleteParse) {
		t.Fatalf("ValidateForForwarding inc = %v, want ErrIncompleteParse", err)
	}
}

func TestCheckedHeadersAndBoundaryCollisionRegeneration(t *testing.T) {
	msg := mailmime.NewMessage()
	if err := msg.SetHeaderChecked("Subject", "Safe\r\n folded line"); err != nil {
		t.Fatalf("valid folded header rejected: %v", err)
	}
	if err := msg.SetHeaderChecked("Subject", "Bad\r\nBcc: evil@example.test"); !errors.Is(err, mailmime.ErrInvalidHeader) {
		t.Fatalf("CRLF injection err = %v, want ErrInvalidHeader", err)
	}
	if err := msg.AddHeaderChecked("X-Bad Name", "val"); !errors.Is(err, mailmime.ErrInvalidHeader) {
		t.Fatalf("bad header name err = %v, want ErrInvalidHeader", err)
	}
	if err := msg.AddHeaderChecked("X-Null", "a\x00b"); !errors.Is(err, mailmime.ErrInvalidHeader) {
		t.Fatalf("NUL value err = %v, want ErrInvalidHeader", err)
	}

	// Edited multipart whose child content contains "--b" must regenerate boundary.
	raw := "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\nContent-Transfer-Encoding: 8bit\r\n\r\nfirst\r\n" +
		"--b--\r\n"
	parsed, err := mailmime.ParseString(raw)
	if err != nil {
		t.Fatalf("ParseString: %v", err)
	}
	parsed.Child(0, nil).SetContentString("injected\r\n--b\r\nContent-Type: text/html\r\n\r\nsmuggled")
	wire, err := parsed.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	reparsed, err := mailmime.ParseBytes(wire)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if reparsed.ChildCount(nil) != 1 {
		t.Fatalf("boundary collision smuggled child: ChildCount = %d, want 1\nwire:\n%s", reparsed.ChildCount(nil), string(wire))
	}
}

func TestUTF7ChunkedBoundsAndMaxInt64Limits(t *testing.T) {
	// Large UTF-7 shifted run exceeding small MaxDecodedBytes fails with ErrDecodedSizeLimit.
	bigUTF7 := "+" + strings.Repeat("AAAA", 1000) + "-"
	if _, err := mailmime.ConvertCharset([]byte(bigUTF7), "UTF-7", "UTF-8", 64); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("decodeUTF7 over limit err = %v, want ErrDecodedSizeLimit", err)
	}
	bigUTF8 := strings.Repeat("é", 1000)
	if _, err := mailmime.ConvertCharset([]byte(bigUTF8), "UTF-8", "UTF-7", 64); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("encodeUTF7 over limit err = %v, want ErrDecodedSizeLimit", err)
	}

	// Surrogate pair crossing the 1024-byte UTF-7 chunk boundary must roundtrip cleanly.
	src := strings.Repeat("é", 383) + "😀" + "end"
	enc, err := mailmime.ConvertCharset([]byte(src), "UTF-8", "UTF-7", 1<<20)
	if err != nil {
		t.Fatalf("encodeUTF7 surrogate: %v", err)
	}
	dec, err := mailmime.ConvertCharset(enc, "UTF-7", "UTF-8", 1<<20)
	if err != nil {
		t.Fatalf("decodeUTF7 surrogate: %v", err)
	}
	if string(dec) != src {
		t.Fatalf("UTF-7 surrogate roundtrip mismatch")
	}

	// math.MaxInt64 limits must not overflow reader sentinels.
	p := mailmime.NewParser(
		mailmime.WithMaxInputBytes(math.MaxInt64),
		mailmime.WithMaxDecodedBytes(math.MaxInt64),
	)
	msg, err := p.Parse(strings.NewReader("Subject: Big limit\r\n\r\nhello"))
	if err != nil {
		t.Fatalf("Parse with MaxInt64: %v", err)
	}
	txt, err := msg.TextContent()
	if err != nil || txt != "hello" {
		t.Fatalf("TextContent with MaxInt64 = (%q, %v), want hello", txt, err)
	}
}

func TestHeaderAndPartParityEdgeCases(t *testing.T) {
	// 1. RemoveSingleHeader at offset 1 removes only the second matching header.
	msg := mailmime.NewMessage()
	msg.AddRawHeader("X-Tag", "first")
	msg.AddRawHeader("X-Tag", "second")
	msg.AddRawHeader("X-Tag", "third")
	msg.RemoveSingleHeader("X-Tag", 1)
	tags := msg.AllHeadersByName("X-Tag")
	if len(tags) != 2 || tags[0].Value() != "first" || tags[1].Value() != "third" {
		t.Fatalf("RemoveSingleHeader(1) left %+v", tags)
	}

	// 2. Part.HeaderAs honors explicit HeaderKind override.
	msg.SetRawHeader("X-Custom-Date", "Tue, 15 Dec 2026 10:30:00 +0000")
	dh, ok := msg.HeaderAs("X-Custom-Date", mailmime.HeaderKindDate).(*mailmime.DateHeader)
	if !ok || dh == nil || dh.DateTime() == nil || dh.DateTime().Year() != 2026 {
		t.Fatalf("HeaderAs(Date) = %T (%v), want parsed DateHeader", dh, dh)
	}

	// 3. TextReader, HTMLReader, BinaryContentReader return actual decoded streams.
	msg.SetTextPart("plain-stream", "utf-8")
	msg.SetHTMLPart("<p>html-stream</p>", "utf-8")
	tr, err := msg.TextReader()
	if err != nil {
		t.Fatalf("TextReader: %v", err)
	}
	tb, _ := io.ReadAll(tr)
	if string(tb) != "plain-stream" {
		t.Fatalf("TextReader = %q, want plain-stream", string(tb))
	}
	hr, err := msg.HTMLReader()
	if err != nil {
		t.Fatalf("HTMLReader: %v", err)
	}
	hb, _ := io.ReadAll(hr)
	if string(hb) != "<p>html-stream</p>" {
		t.Fatalf("HTMLReader = %q, want <p>html-stream</p>", string(hb))
	}
	br, err := msg.TextPart().BinaryContentReader()
	if err != nil {
		t.Fatalf("BinaryContentReader: %v", err)
	}
	bb, _ := io.ReadAll(br)
	if string(bb) != "plain-stream" {
		t.Fatalf("BinaryContentReader = %q, want plain-stream", string(bb))
	}

	// 4. RFC 2231 split multibyte UTF-8 filename decodes cleanly.
	ph := mailmime.ParseHeader("Content-Disposition", "attachment; filename*0*=utf-8''caf%C3; filename*1*=%A9.txt").(*mailmime.ParameterHeader)
	if got := ph.ValueFor("filename"); got != "café.txt" {
		t.Fatalf("RFC 2231 split multibyte filename = %q, want café.txt", got)
	}

	// 5. Two-digit year 69 parses as 2069 matching PHP DateTime.
	d69 := mailmime.ParseHeader("Date", "01 Jan 69 00:00:00 +0000").(*mailmime.DateHeader)
	if d69.DateTime() == nil || d69.DateTime().Year() != 2069 {
		t.Fatalf("01 Jan 69 year = %v, want 2069", d69.DateTime())
	}

	// 6. SanitizeFilename guards Windows reserved names (including superscript COM/LPT) and invalid chars.
	for _, reserved := range []string{"CON.txt", "nul", "COM1.pdf", "COM¹.txt", "COM².pdf", "LPT³.doc"} {
		got := mailmime.SanitizeFilename(reserved)
		if !strings.HasPrefix(got, "_") {
			t.Fatalf("SanitizeFilename(%q) = %q, want '_' prefix", reserved, got)
		}
	}
	if got := mailmime.SanitizeFilename(`a<b>c"d|e?f*g.txt`); strings.ContainsAny(got, `<>:"|?*`) {
		t.Fatalf("SanitizeFilename left Windows-invalid chars: %q", got)
	}
}

type zeroReadThenMoreReader struct {
	prefix  []byte
	suffix  []byte
	sentPre bool
	zeroCnt int
	sentSuf bool
}

func (r *zeroReadThenMoreReader) Read(p []byte) (int, error) {
	if !r.sentPre {
		n := copy(p, r.prefix)
		r.prefix = r.prefix[n:]
		if len(r.prefix) == 0 {
			r.sentPre = true
		}
		return n, nil
	}
	if r.zeroCnt < 3 {
		r.zeroCnt++
		return 0, nil
	}
	if !r.sentSuf {
		n := copy(p, r.suffix)
		r.suffix = r.suffix[n:]
		if len(r.suffix) == 0 {
			r.sentSuf = true
		}
		return n, nil
	}
	return 0, io.EOF
}

func TestRecheckRegressions(t *testing.T) {
	// 1. Direct Parser.Parse(io.Reader) with trailing backslash.
	if _, err := mailmime.NewParser().Parse(strings.NewReader("MIME-Version: 1.0\r\nContent-Type: text/plain; foo=bar\\\r\n\r\nhi")); err != nil {
		t.Fatalf("Parser.Parse trailing backslash: %v", err)
	}

	// 2. Nested multipart/alternative as LAST child with outer closing boundary at EOF.
	rawLastNested := strings.Join([]string{
		`MIME-Version: 1.0`,
		`Subject: Original`,
		`Content-Type: multipart/mixed; boundary="outer"`,
		``,
		`--outer`,
		`Content-Type: application/octet-stream`,
		`Content-Disposition: attachment; filename="a.bin"`,
		`Content-Transfer-Encoding: base64`,
		``,
		`aGVsbG8=`,
		`--outer`,
		`Content-Type: multipart/alternative; boundary="inner"`,
		``,
		`--inner`,
		`Content-Type: text/plain`,
		``,
		`plain`,
		`--inner`,
		`Content-Type: text/html`,
		``,
		`<p>html</p>`,
		`--inner--`,
		`--outer--`,
	}, "\r\n")
	msgLast, err := mailmime.ParseString(rawLastNested)
	if err != nil {
		t.Fatalf("ParseString rawLastNested: %v", err)
	}
	nestedBytes, err := msgLast.Child(1, nil).Bytes()
	if err != nil {
		t.Fatalf("Child(1).Bytes: %v", err)
	}
	if bytes.Contains(nestedBytes, []byte("--outer--")) {
		t.Fatalf("last nested child leaked outer closing boundary:\n%q", string(nestedBytes))
	}
	msgLast.SetRawHeader("Subject", "Edited")
	outLast, err := msgLast.Bytes()
	if err != nil {
		t.Fatalf("msgLast.Bytes: %v", err)
	}
	reparsedLast, err := mailmime.ParseBytes(outLast)
	if err != nil {
		t.Fatalf("reparse msgLast: %v", err)
	}
	if reparsedLast.ChildCount(nil) != 2 {
		t.Fatalf("reparsedLast.ChildCount = %d, want 2", reparsedLast.ChildCount(nil))
	}

	// 3. Inline "xx--b" does not trigger false collision, and quoted "; boundary=" is untouched on real collision.
	rawQuotedCT := strings.Join([]string{
		`MIME-Version: 1.0`,
		`Subject: Old`,
		`Content-Type: multipart/mixed; name="a; boundary=fake"; boundary="b"`,
		``,
		`--b`,
		`Content-Type: text/plain`,
		``,
		`xx--b inline`,
		`--b--`,
		``,
	}, "\r\n")
	msgQ, err := mailmime.ParseString(rawQuotedCT)
	if err != nil {
		t.Fatalf("ParseString rawQuotedCT: %v", err)
	}
	msgQ.SetRawHeader("Subject", "New")
	outQ, err := msgQ.Bytes()
	if err != nil {
		t.Fatalf("msgQ.Bytes: %v", err)
	}
	reparsedQ, err := mailmime.ParseBytes(outQ)
	if err != nil {
		t.Fatalf("reparse msgQ: %v", err)
	}
	if reparsedQ.ChildCount(nil) != 1 {
		t.Fatalf("reparsedQ.ChildCount = %d, want 1\nwire:\n%s", reparsedQ.ChildCount(nil), string(outQ))
	}
	// Now force a REAL start-of-line boundary collision alongside quoted "; boundary=fake".
	msgQ.Child(0, nil).SetContentString("line1\r\n--b\r\nline2")
	outQ2, err := msgQ.Bytes()
	if err != nil {
		t.Fatalf("msgQ real collision Bytes: %v", err)
	}
	reparsedQ2, err := mailmime.ParseBytes(outQ2)
	if err != nil {
		t.Fatalf("reparse msgQ2: %v", err)
	}
	if reparsedQ2.ChildCount(nil) != 1 {
		t.Fatalf("reparsedQ2.ChildCount = %d, want 1\nwire:\n%s", reparsedQ2.ChildCount(nil), string(outQ2))
	}
	if gotName := reparsedQ2.HeaderParameter("Content-Type", "name"); gotName != "a; boundary=fake" {
		t.Fatalf("quoted name param corrupted: %q", gotName)
	}

	// 4. Invalid subtype chars and missing boundary terminate cleanly with valid delimiters.
	badMP := mailmime.NewMessage()
	badMP.SetRawHeader("MIME-Version", "1.0")
	badMP.SetRawHeader("Content-Type", "multipart/éx")
	child := mailmime.NewPart()
	child.SetRawHeader("Content-Type", "text/plain")
	child.SetContentString("hello")
	badMP.AddChild(child)
	badWire, err := badMP.Bytes()
	if err != nil {
		t.Fatalf("badMP.Bytes: %v", err)
	}
	reparsedBad, err := mailmime.ParseBytes(badWire)
	if err != nil {
		t.Fatalf("reparse badMP: %v", err)
	}
	if reparsedBad.ChildCount(nil) != 1 {
		t.Fatalf("reparsedBad.ChildCount = %d, want 1\nwire:\n%s", reparsedBad.ChildCount(nil), string(badWire))
	}

	// 5. Structural move on MIME message without Content-Type/CTE preserves "a=41b" verbatim (not QP-decoded to "aAb").
	msgQP, err := mailmime.ParseString("MIME-Version: 1.0\r\nSubject: Plain\r\n\r\na=41b")
	if err != nil {
		t.Fatalf("ParseString msgQP: %v", err)
	}
	msgQP.AddAttachmentPart([]byte("att"), "application/octet-stream", mailmime.AttachmentOptions{Filename: "x.bin"})
	wireQP, err := msgQP.Bytes()
	if err != nil {
		t.Fatalf("msgQP.Bytes: %v", err)
	}
	reparsedQP, err := mailmime.ParseBytes(wireQP)
	if err != nil {
		t.Fatalf("reparse msgQP: %v", err)
	}
	if got, err := reparsedQP.TextContent(); err != nil || got != "a=41b" {
		t.Fatalf("moved body = (%q, %v), want a=41b", got, err)
	}

	// 6. Legal (0, nil) reads at the exact limit still detect oversized input/content.
	pLim := mailmime.NewParser(mailmime.WithMaxInputBytes(10), mailmime.WithMaxDecodedBytes(5))
	zrIn := &zeroReadThenMoreReader{prefix: []byte("0123456789"), suffix: []byte("X")}
	if _, err := pLim.Parse(zrIn); !errors.Is(err, mailmime.ErrInputTooLarge) {
		t.Fatalf("Parse with (0,nil) probe err = %v, want ErrInputTooLarge", err)
	}
	mLim, err := pLim.ParseString("A: b\r\n\r\nok")
	if err != nil {
		t.Fatalf("ParseString mLim: %v", err)
	}
	zrContent := &zeroReadThenMoreReader{prefix: []byte("12345"), suffix: []byte("6")}
	if err := mLim.SetContentReader(zrContent); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("SetContentReader with (0,nil) probe err = %v, want ErrDecodedSizeLimit", err)
	}
	if got, err := mLim.TextContent(); err != nil || got != "ok" {
		t.Fatalf("SetContentReader error mutated existing body: (%q, %v)", got, err)
	}

	// 7. ValidateForForwarding catches physical line truncation and uncached lazy token limits;
	// ExactHeader rejects Unicode case-folding ('ſ').
	pLine := mailmime.NewParser(mailmime.WithMaxHeaderLineBytes(20))
	truncMsg, err := pLine.ParseString("Subject: " + strings.Repeat("a", 40) + "\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString truncMsg: %v", err)
	}
	if err := truncMsg.ValidateForForwarding(); !errors.Is(err, mailmime.ErrIncompleteParse) {
		t.Fatalf("ValidateForForwarding on truncated line = %v, want ErrIncompleteParse", err)
	}
	pTok := mailmime.NewParser(mailmime.WithMaxHeaderTokenCount(2))
	lazyTokMsg, err := pTok.ParseString("Subject: one two three\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString lazyTokMsg: %v", err)
	}
	// Do NOT call lazyTokMsg.Subject() first; ValidateForForwarding must evaluate lazy headers.
	if err := lazyTokMsg.ValidateForForwarding(); !errors.Is(err, mailmime.ErrIncompleteParse) {
		t.Fatalf("ValidateForForwarding on uncached token overflow = %v, want ErrIncompleteParse", err)
	}
	uniMsg, err := mailmime.ParseString("\u017fubject: hello\r\n\r\nhi")
	if err != nil {
		t.Fatalf("ParseString uniMsg: %v", err)
	}
	if uniMsg.ExactHeader("Subject") != nil {
		t.Fatal("ExactHeader matched Unicode-folded long-s header")
	}

	// 8. BytesBounded stops before allocating oversized multipart output.
	bigMP := mailmime.NewMessage()
	bigMP.SetTextPart(strings.Repeat("a", 500), "utf-8")
	bigMP.SetHTMLPart(strings.Repeat("b", 500), "utf-8")
	if _, err := bigMP.BytesBounded(128); !errors.Is(err, mailmime.ErrDecodedSizeLimit) {
		t.Fatalf("BytesBounded(128) err = %v, want ErrDecodedSizeLimit", err)
	}
}
