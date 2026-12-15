package mailmime_test

import (
	"testing"
	"time"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

func TestAddressHeaderListsGroupsAndMimeWords(t *testing.T) {
	raw := `=?UTF-8?Q?J=C3=B6hn_Doe?= <john@example.com>, "Jane, Jr." <jane@example.test> (work), Team: alpha@example.org, "Bob" <bob@example.net>;`
	h := mailmime.ParseHeader(mailmime.HeaderTo, raw)
	ah, ok := h.(*mailmime.AddressHeader)
	if !ok {
		t.Fatalf("expected *AddressHeader, got %T", h)
	}
	if ah.Email() != "john@example.com" {
		t.Fatalf("Email() = %q, want john@example.com", ah.Email())
	}
	if ah.PersonName() != "Jöhn Doe" {
		t.Fatalf("PersonName() = %q, want Jöhn Doe", ah.PersonName())
	}
	if !ah.HasAddress("JANE@EXAMPLE.TEST") {
		t.Fatalf("expected HasAddress to match case-insensitively")
	}
	addrs := ah.Addresses()
	if len(addrs) != 4 {
		t.Fatalf("len(Addresses) = %d, want 4 (%+v)", len(addrs), addrs)
	}
	if addrs[1].Name != "Jane, Jr." || addrs[1].Email != "jane@example.test" {
		t.Fatalf("addr[1] = %+v", addrs[1])
	}
	groups := ah.Groups()
	if len(groups) != 1 || groups[0].Name != "Team" || len(groups[0].Addresses) != 2 {
		t.Fatalf("Groups() = %+v", groups)
	}
	if got := ah.Comments(); len(got) != 1 || got[0] != "work" {
		t.Fatalf("Comments() = %v", got)
	}
	wantDecoded := "Jöhn Doe <john@example.com>, Jane, Jr. <jane@example.test>, Team: alpha@example.org, Bob <bob@example.net>;"
	if got := ah.DecodedValue(); got != wantDecoded {
		t.Fatalf("DecodedValue() = %q, want %q", got, wantDecoded)
	}
}

func TestDateHeaderFormats(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want int64 // unix timestamp
	}{
		{"rfc5322", "Thu, 13 Mar 2014 15:02:47 +0000", time.Date(2014, 3, 13, 15, 2, 47, 0, time.UTC).Unix()},
		{"missing-plus", "Thu, 13 Mar 2014 15:02:47 0000", time.Date(2014, 3, 13, 15, 2, 47, 0, time.UTC).Unix()},
		{"ut-zone", "Thu, 13 Mar 2014 15:02:47 UT", time.Date(2014, 3, 13, 15, 2, 47, 0, time.UTC).Unix()},
		{"non-english-weekday", "Fr, 14 Mar 2014 10:00:00 +0100", time.Date(2014, 3, 14, 9, 0, 0, 0, time.UTC).Unix()},
		{"comment-trailing", "Thu, 13 Mar 2014 15:02:47 -0500 (EST)", time.Date(2014, 3, 13, 20, 2, 47, 0, time.UTC).Unix()},
		{"obsolete-est", "13 Mar 2014 15:02:47 EST", time.Date(2014, 3, 13, 20, 2, 47, 0, time.UTC).Unix()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := mailmime.ParseHeader(mailmime.HeaderDate, tc.raw)
			dh, ok := h.(*mailmime.DateHeader)
			if !ok {
				t.Fatalf("expected *DateHeader, got %T", h)
			}
			dt := dh.DateTime()
			if dt == nil {
				t.Fatalf("DateTime() = nil for %q (errors: %v)", tc.raw, dh.Errors())
			}
			if dt.Unix() != tc.want {
				t.Fatalf("Unix() = %d (%v), want %d", dt.Unix(), dt, tc.want)
			}
		})
	}

	bad := mailmime.ParseHeader(mailmime.HeaderDate, "not-a-date").(*mailmime.DateHeader)
	if bad.DateTime() != nil {
		t.Fatalf("expected nil DateTime for invalid date")
	}
	if len(bad.Errors()) == 0 {
		t.Fatalf("expected recorded error for invalid date")
	}
}

func TestParameterHeaderRFC2231AndRFC2047(t *testing.T) {
	raw := `attachment; filename*1*="world%20%C3%A9.txt"; filename*0*=UTF-8'en'hello%20`
	h := mailmime.ParseHeader(mailmime.HeaderContentDisposition, raw)
	ph, ok := h.(*mailmime.ParameterHeader)
	if !ok {
		t.Fatalf("expected *ParameterHeader, got %T", h)
	}
	if ph.Value() != "attachment" {
		t.Fatalf("Value() = %q, want attachment", ph.Value())
	}
	if got := ph.ValueFor("filename"); got != "hello world é.txt" {
		t.Fatalf("filename = %q, want %q", got, "hello world é.txt")
	}
	p, ok := ph.Parameter("filename")
	if !ok || p.Charset != "UTF-8" || p.Language != "en" {
		t.Fatalf("Parameter = %+v, ok=%v", p, ok)
	}

	// RFC 2047 encoded filename inside quotes.
	raw2 := `attachment; filename="=?UTF-8?B?cmVwb3J0LTIwMjYucGRm?="`
	ph2 := mailmime.ParseHeader(mailmime.HeaderContentDisposition, raw2).(*mailmime.ParameterHeader)
	if got := ph2.ValueFor("filename"); got != "report-2026.pdf" {
		t.Fatalf("RFC 2047 filename = %q, want report-2026.pdf", got)
	}

	// Single RFC 2231 parameter without continuation index.
	raw3 := `attachment; filename*=ISO-8859-1''%A3%20rates.pdf`
	ph3 := mailmime.ParseHeader(mailmime.HeaderContentDisposition, raw3).(*mailmime.ParameterHeader)
	if got := ph3.ValueFor("filename"); got != "£ rates.pdf" {
		t.Fatalf("ISO-8859-1 filename = %q, want %q", got, "£ rates.pdf")
	}
}

func TestIDHeaderSingleAndMultiple(t *testing.T) {
	h := mailmime.ParseHeader(mailmime.HeaderReferences, "<id1@example.com> (first) <id2@example.test> bare-id")
	ih, ok := h.(*mailmime.IDHeader)
	if !ok {
		t.Fatalf("expected *IDHeader, got %T", h)
	}
	if ih.ID() != "id1@example.com" {
		t.Fatalf("ID() = %q, want id1@example.com", ih.ID())
	}
	ids := ih.IDs()
	if len(ids) != 3 || ids[0] != "id1@example.com" || ids[1] != "id2@example.test" || ids[2] != "bare-id" {
		t.Fatalf("IDs() = %v", ids)
	}
	if cmts := ih.Comments(); len(cmts) != 1 || cmts[0] != "first" {
		t.Fatalf("Comments() = %v", cmts)
	}
}

func TestReceivedHeaderParsing(t *testing.T) {
	raw := `from mail.sender.example (sender-host.example [192.0.2.10]) by mx.receiver.example (mx-host.example [198.51.100.5]) with ESMTPS id abc123 for <user@example.com>; Thu, 13 Mar 2014 15:02:47 +0000`
	h := mailmime.ParseHeader(mailmime.HeaderReceived, raw)
	rh, ok := h.(*mailmime.ReceivedHeader)
	if !ok {
		t.Fatalf("expected *ReceivedHeader, got %T", h)
	}
	if rh.FromName() != "mail.sender.example" {
		t.Fatalf("FromName = %q", rh.FromName())
	}
	if rh.FromHostname() != "sender-host.example" {
		t.Fatalf("FromHostname = %q", rh.FromHostname())
	}
	if rh.FromAddress() != "192.0.2.10" {
		t.Fatalf("FromAddress = %q", rh.FromAddress())
	}
	if rh.ByName() != "mx.receiver.example" || rh.ByHostname() != "mx-host.example" || rh.ByAddress() != "198.51.100.5" {
		t.Fatalf("By = (%q, %q, %q)", rh.ByName(), rh.ByHostname(), rh.ByAddress())
	}
	if rh.ValueFor("with") != "ESMTPS" || rh.ValueFor("id") != "abc123" || rh.ValueFor("for") != "<user@example.com>" {
		t.Fatalf("clauses: with=%q id=%q for=%q", rh.ValueFor("with"), rh.ValueFor("id"), rh.ValueFor("for"))
	}
	if rh.DateTime() == nil || rh.DateTime().Year() != 2014 {
		t.Fatalf("DateTime = %v", rh.DateTime())
	}
}

func TestSubjectAndGenericHeaders(t *testing.T) {
	// Subject preserves quotes, parens, and backslashes while decoding RFC 2047.
	subj := mailmime.ParseHeader(mailmime.HeaderSubject, `=?UTF-8?Q?Hello_=E2=9C=93?=  =?UTF-8?B?V29ybGQ=?= (keep) "quoted" \path`)
	if got := subj.Value(); got != `Hello ✓World (keep) "quoted" \path` {
		t.Fatalf("Subject = %q", got)
	}

	// Generic header strips comments and unquotes strings.
	gen := mailmime.ParseHeader("X-Custom", `"Hello" (ignored comment) =?ISO-8859-1?Q?caf=E9?=`)
	if got := gen.Value(); got != "Hello café" {
		t.Fatalf("Generic = %q", got)
	}
	if cmts := gen.Comments(); len(cmts) != 1 || cmts[0] != "ignored comment" {
		t.Fatalf("Generic comments = %v", cmts)
	}

	// ParseHeaderLine & ParseHeaderAs.
	lineHdr := mailmime.ParseHeaderLine("X-My-Date: Thu, 13 Mar 2014 15:02:47 +0000")
	if lineHdr.Name() != "X-My-Date" {
		t.Fatalf("Name = %q", lineHdr.Name())
	}
	asDate := mailmime.ParseHeaderAs("X-My-Date", lineHdr.RawValue(), mailmime.HeaderKindDate).(*mailmime.DateHeader)
	if asDate.DateTime() == nil {
		t.Fatalf("ParseHeaderAs Date failed")
	}
}
