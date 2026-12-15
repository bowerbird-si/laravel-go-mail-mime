package mailmime_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

type fixtureFile struct {
	Schema int           `json:"schema"`
	Cases  []fixtureCase `json:"cases"`
}

type fixtureCase struct {
	ID       string          `json:"id"`
	Ability  string          `json:"ability"`
	Input    json.RawMessage `json:"input"`
	Expected json.RawMessage `json:"expected"`
}

func loadFixtureFile(t *testing.T, name string) fixtureFile {
	t.Helper()
	path := filepath.Join("testdata", "conformance", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var f fixtureFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	return f
}

func TestConformanceHeaders(t *testing.T) {
	f := loadFixtureFile(t, "headers.json")
	if len(f.Cases) == 0 {
		t.Fatal("headers.json has no cases")
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var inp struct {
				Op          string   `json:"op"`
				Inputs      []string `json:"inputs"`
				Name        string   `json:"name"`
				Value       string   `json:"value"`
				AsType      string   `json:"as_type"`
				CheckEmails []string `json:"check_emails"`
				CheckParams []string `json:"check_params"`
			}
			if err := json.Unmarshal(c.Input, &inp); err != nil {
				t.Fatalf("[%s] unmarshal input: %v", c.ID, err)
			}

			if inp.Op == "normalize_name" {
				var exp struct {
					Normalized map[string]string `json:"normalized"`
				}
				if err := json.Unmarshal(c.Expected, &exp); err != nil {
					t.Fatalf("[%s] unmarshal expected: %v", c.ID, err)
				}
				for _, in := range inp.Inputs {
					got := mailmime.NormalizeHeaderName(in)
					if want := exp.Normalized[in]; got != want {
						t.Errorf("[%s] NormalizeHeaderName(%q) = %q, want %q", c.ID, in, got, want)
					}
				}
				return
			}

			var h mailmime.Header
			if inp.AsType != "" {
				h = mailmime.ParseHeaderAs(inp.Name, inp.Value, kindFromPHPClass(t, inp.AsType))
			} else {
				h = mailmime.ParseHeader(inp.Name, inp.Value)
			}

			var exp struct {
				Class        string   `json:"class"`
				Name         string   `json:"name"`
				RawValue     string   `json:"raw_value"`
				Value        *string  `json:"value"`
				DecodedValue string   `json:"decoded_value"`
				Comments     []string `json:"comments"`
				String       string   `json:"string"`
				HasErrors    bool     `json:"has_errors"`
				Email        *string  `json:"email"`
				PersonName   *string  `json:"person_name"`
				Addresses    []struct {
					Email string `json:"email"`
					Name  string `json:"name"`
				} `json:"addresses"`
				Groups []struct {
					Name      string `json:"name"`
					Addresses []struct {
						Email string `json:"email"`
						Name  string `json:"name"`
					} `json:"addresses"`
				} `json:"groups"`
				HasAddress    map[string]bool `json:"has_address"`
				Timestamp     *int64          `json:"timestamp"`
				ISO8601UTC    *string         `json:"iso8601_utc"`
				OffsetSeconds *int            `json:"offset_seconds"`
				ID            *string         `json:"id"`
				IDs           []string        `json:"ids"`
				Params        json.RawMessage `json:"params"`
				FromName      *string         `json:"from_name"`
				FromHostname  *string         `json:"from_hostname"`
				FromAddress   *string         `json:"from_address"`
				ByName        *string         `json:"by_name"`
				ByHostname    *string         `json:"by_hostname"`
				ByAddress     *string         `json:"by_address"`
				Via           *string         `json:"via"`
				With          *string         `json:"with"`
				For           *string         `json:"for"`
			}
			if err := json.Unmarshal(c.Expected, &exp); err != nil {
				t.Fatalf("[%s] unmarshal expected: %v", c.ID, err)
			}

			if gotClass := phpClassOfHeader(h); gotClass != exp.Class {
				t.Errorf("[%s] class = %q, want %q", c.ID, gotClass, exp.Class)
			}
			if h.Name() != exp.Name {
				t.Errorf("[%s] Name() = %q, want %q", c.ID, h.Name(), exp.Name)
			}
			if h.RawValue() != exp.RawValue {
				t.Errorf("[%s] RawValue() = %q, want %q", c.ID, h.RawValue(), exp.RawValue)
			}
			if exp.Value == nil {
				if h.HasValue() && h.Value() != "" {
					t.Errorf("[%s] Value() = %q (hasValue=%v), want null", c.ID, h.Value(), h.HasValue())
				}
			} else if h.Value() != *exp.Value {
				t.Errorf("[%s] Value() = %q, want %q", c.ID, h.Value(), *exp.Value)
			}
			if h.DecodedValue() != exp.DecodedValue {
				t.Errorf("[%s] DecodedValue() = %q, want %q", c.ID, h.DecodedValue(), exp.DecodedValue)
			}
			gotComments := h.Comments()
			if gotComments == nil {
				gotComments = []string{}
			}
			wantComments := exp.Comments
			if wantComments == nil {
				wantComments = []string{}
			}
			if !reflect.DeepEqual(gotComments, wantComments) {
				t.Errorf("[%s] Comments() = %#v, want %#v", c.ID, gotComments, wantComments)
			}
			if h.String() != exp.String {
				t.Errorf("[%s] String() = %q, want %q", c.ID, h.String(), exp.String)
			}

			switch hdr := h.(type) {
			case *mailmime.AddressHeader:
				if exp.Email == nil {
					if hdr.Email() != "" {
						t.Errorf("[%s] Email() = %q, want empty", c.ID, hdr.Email())
					}
				} else if hdr.Email() != *exp.Email {
					t.Errorf("[%s] Email() = %q, want %q", c.ID, hdr.Email(), *exp.Email)
				}
				if exp.PersonName == nil {
					if hdr.PersonName() != "" {
						t.Errorf("[%s] PersonName() = %q, want empty", c.ID, hdr.PersonName())
					}
				} else if hdr.PersonName() != *exp.PersonName {
					t.Errorf("[%s] PersonName() = %q, want %q", c.ID, hdr.PersonName(), *exp.PersonName)
				}
				addrs := hdr.Addresses()
				if len(addrs) != len(exp.Addresses) {
					t.Errorf("[%s] len(Addresses) = %d, want %d (%+v)", c.ID, len(addrs), len(exp.Addresses), addrs)
				} else {
					for i, a := range addrs {
						if a.Email != exp.Addresses[i].Email || a.Name != exp.Addresses[i].Name {
							t.Errorf("[%s] Addresses[%d] = %+v, want %+v", c.ID, i, a, exp.Addresses[i])
						}
					}
				}
				grps := hdr.Groups()
				if len(grps) != len(exp.Groups) {
					t.Errorf("[%s] len(Groups) = %d, want %d (%+v)", c.ID, len(grps), len(exp.Groups), grps)
				} else {
					for i, g := range grps {
						if g.Name != exp.Groups[i].Name || len(g.Addresses) != len(exp.Groups[i].Addresses) {
							t.Errorf("[%s] Groups[%d] = %+v, want %+v", c.ID, i, g, exp.Groups[i])
							continue
						}
						for j, a := range g.Addresses {
							if a.Email != exp.Groups[i].Addresses[j].Email || a.Name != exp.Groups[i].Addresses[j].Name {
								t.Errorf("[%s] Groups[%d].Addresses[%d] = %+v, want %+v", c.ID, i, j, a, exp.Groups[i].Addresses[j])
							}
						}
					}
				}
				for email, want := range exp.HasAddress {
					if got := hdr.HasAddress(email); got != want {
						t.Errorf("[%s] HasAddress(%q) = %v, want %v", c.ID, email, got, want)
					}
				}

			case *mailmime.DateHeader:
				dt := hdr.DateTime()
				if exp.Timestamp == nil {
					if dt != nil {
						t.Errorf("[%s] DateTime() = %v, want nil", c.ID, dt)
					}
				} else {
					if dt == nil {
						t.Fatalf("[%s] DateTime() = nil, want ts=%d", c.ID, *exp.Timestamp)
					}
					if dt.Unix() != *exp.Timestamp {
						t.Errorf("[%s] DateTime().Unix() = %d, want %d", c.ID, dt.Unix(), *exp.Timestamp)
					}
					if exp.ISO8601UTC != nil {
						gotISO := dt.UTC().Format("2006-01-02T15:04:05-07:00")
						if gotISO != *exp.ISO8601UTC {
							t.Errorf("[%s] ISO8601UTC = %q, want %q", c.ID, gotISO, *exp.ISO8601UTC)
						}
					}
					if exp.OffsetSeconds != nil {
						_, off := dt.Zone()
						if off != *exp.OffsetSeconds {
							t.Errorf("[%s] offset = %d, want %d", c.ID, off, *exp.OffsetSeconds)
						}
					}
				}

			case *mailmime.IDHeader:
				if exp.ID == nil {
					if hdr.ID() != "" {
						t.Errorf("[%s] ID() = %q, want empty", c.ID, hdr.ID())
					}
				} else if hdr.ID() != *exp.ID {
					t.Errorf("[%s] ID() = %q, want %q", c.ID, hdr.ID(), *exp.ID)
				}
				gotIDs := hdr.IDs()
				if gotIDs == nil {
					gotIDs = []string{}
				}
				wantIDs := exp.IDs
				if wantIDs == nil {
					wantIDs = []string{}
				}
				if !reflect.DeepEqual(gotIDs, wantIDs) {
					t.Errorf("[%s] IDs() = %#v, want %#v", c.ID, gotIDs, wantIDs)
				}

			case *mailmime.ReceivedHeader:
				checkOptStr := func(field, got string, want *string) {
					if want == nil {
						if got != "" {
							t.Errorf("[%s] %s = %q, want empty", c.ID, field, got)
						}
					} else if got != *want {
						t.Errorf("[%s] %s = %q, want %q", c.ID, field, got, *want)
					}
				}
				checkOptStr("FromName", hdr.FromName(), exp.FromName)
				checkOptStr("FromHostname", hdr.FromHostname(), exp.FromHostname)
				checkOptStr("FromAddress", hdr.FromAddress(), exp.FromAddress)
				checkOptStr("ByName", hdr.ByName(), exp.ByName)
				checkOptStr("ByHostname", hdr.ByHostname(), exp.ByHostname)
				checkOptStr("ByAddress", hdr.ByAddress(), exp.ByAddress)
				checkOptStr("via", hdr.ValueFor("via"), exp.Via)
				checkOptStr("with", hdr.ValueFor("with"), exp.With)
				checkOptStr("id", hdr.ValueFor("id"), exp.ID)
				checkOptStr("for", hdr.ValueFor("for"), exp.For)
				dt := hdr.DateTime()
				if exp.Timestamp == nil {
					if dt != nil {
						t.Errorf("[%s] DateTime() = %v, want nil", c.ID, dt)
					}
				} else {
					if dt == nil {
						t.Fatalf("[%s] DateTime() = nil, want ts=%d", c.ID, *exp.Timestamp)
					}
					if dt.Unix() != *exp.Timestamp {
						t.Errorf("[%s] DateTime().Unix() = %d, want %d", c.ID, dt.Unix(), *exp.Timestamp)
					}
					if exp.ISO8601UTC != nil {
						gotISO := dt.UTC().Format("2006-01-02T15:04:05-07:00")
						if gotISO != *exp.ISO8601UTC {
							t.Errorf("[%s] ISO8601UTC = %q, want %q", c.ID, gotISO, *exp.ISO8601UTC)
						}
					}
				}

			case *mailmime.ParameterHeader:
				var params map[string]struct {
					Has   bool    `json:"has"`
					Value *string `json:"value"`
				}
				if len(exp.Params) > 0 && exp.Params[0] == '{' {
					if err := json.Unmarshal(exp.Params, &params); err != nil {
						t.Fatalf("[%s] unmarshal params: %v", c.ID, err)
					}
					for k, want := range params {
						if gotHas := hdr.HasParameter(k); gotHas != want.Has {
							t.Errorf("[%s] HasParameter(%q) = %v, want %v", c.ID, k, gotHas, want.Has)
						}
						gotVal := hdr.ValueFor(k)
						if want.Value == nil {
							if gotVal != "" {
								t.Errorf("[%s] ValueFor(%q) = %q, want empty", c.ID, k, gotVal)
							}
						} else if gotVal != *want.Value {
							t.Errorf("[%s] ValueFor(%q) = %q, want %q", c.ID, k, gotVal, *want.Value)
						}
					}
				}
			}
		})
	}
}

func kindFromPHPClass(t *testing.T, cls string) mailmime.HeaderKind {
	t.Helper()
	switch cls {
	case "AddressHeader":
		return mailmime.HeaderKindAddress
	case "DateHeader":
		return mailmime.HeaderKindDate
	case "ParameterHeader":
		return mailmime.HeaderKindParameter
	case "SubjectHeader":
		return mailmime.HeaderKindSubject
	case "IdHeader":
		return mailmime.HeaderKindID
	case "ReceivedHeader":
		return mailmime.HeaderKindReceived
	case "GenericHeader":
		return mailmime.HeaderKindGeneric
	default:
		t.Fatalf("unknown PHP header class %q", cls)
		return mailmime.HeaderKindGeneric
	}
}

func phpClassOfHeader(h mailmime.Header) string {
	switch h.Kind() {
	case mailmime.HeaderKindAddress:
		return "AddressHeader"
	case mailmime.HeaderKindDate:
		return "DateHeader"
	case mailmime.HeaderKindParameter:
		return "ParameterHeader"
	case mailmime.HeaderKindSubject:
		return "SubjectHeader"
	case mailmime.HeaderKindID:
		return "IdHeader"
	case mailmime.HeaderKindReceived:
		return "ReceivedHeader"
	default:
		return "GenericHeader"
	}
}

type expectedPart struct {
	IsMIME                  bool    `json:"is_mime"`
	IsMultiPart             bool    `json:"is_multipart"`
	IsTextPart              bool    `json:"is_text_part"`
	IsSignaturePart         bool    `json:"is_signature_part"`
	HasContent              bool    `json:"has_content"`
	ContentType             string  `json:"content_type"`
	Charset                 *string `json:"charset"`
	ContentDisposition      *string `json:"content_disposition"`
	ContentTransferEncoding *string `json:"content_transfer_encoding"`
	ContentID               *string `json:"content_id"`
	Filename                *string `json:"filename"`
	ContentUTF8             *string `json:"content_utf8"`
	BinaryBase64            *string `json:"binary_base64"`
	ChildCount              int     `json:"child_count"`
	UnixFileMode            *int    `json:"unix_file_mode"`
}

type expectedMessage struct {
	IsMIME        bool       `json:"is_mime"`
	IsMultiPart   bool       `json:"is_multipart"`
	ContentType   string     `json:"content_type"`
	Charset       *string    `json:"charset"`
	Subject       *string    `json:"subject"`
	MessageID     *string    `json:"message_id"`
	RawHeaders    [][]string `json:"raw_headers"`
	PartCount     int        `json:"part_count"`
	ChildCount    int        `json:"child_count"`
	TextPartCount int        `json:"text_part_count"`
	TextParts     []struct {
		Content     *string `json:"content"`
		Charset     *string `json:"charset"`
		ContentType string  `json:"content_type"`
	} `json:"text_parts"`
	HTMLPartCount int `json:"html_part_count"`
	HTMLParts     []struct {
		Content     *string `json:"content"`
		Charset     *string `json:"charset"`
		ContentType string  `json:"content_type"`
	} `json:"html_parts"`
	AttachmentCount int            `json:"attachment_count"`
	Attachments     []expectedPart `json:"attachments"`
	AllParts        []expectedPart `json:"all_parts"`
	HasSignature    bool           `json:"has_signature_part"`
	SignatureBody   *string        `json:"signature_content"`
	SignedMsgStr    *string        `json:"signed_message_string"`
	HasErrors       bool           `json:"has_errors"`
	HasAnyErrors    bool           `json:"has_any_errors"`
	LookupCIDResult *expectedPart  `json:"lookup_cid_result"`
	FilterCounts    map[string]int `json:"filter_counts"`
}

func TestConformanceMessages(t *testing.T) {
	f := loadFixtureFile(t, "messages.json")
	if len(f.Cases) == 0 {
		t.Fatal("messages.json has no cases")
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var inp struct {
				Raw             string         `json:"raw"`
				RawBase64       string         `json:"raw_base64"`
				FallbackCharset string         `json:"fallback_charset"`
				CharsetOverride string         `json:"charset_override"`
				LookupCID       string         `json:"lookup_cid"`
				Limits          map[string]int `json:"limits"`
			}
			if err := json.Unmarshal(c.Input, &inp); err != nil {
				t.Fatalf("[%s] unmarshal input: %v", c.ID, err)
			}
			var rawBytes []byte
			if inp.RawBase64 != "" {
				var err error
				rawBytes, err = base64.StdEncoding.DecodeString(inp.RawBase64)
				if err != nil {
					t.Fatalf("[%s] decode raw_base64: %v", c.ID, err)
				}
			} else {
				rawBytes = []byte(inp.Raw)
			}

			var opts []mailmime.Option
			if inp.FallbackCharset != "" {
				opts = append(opts, mailmime.WithDefaultFallbackCharset(inp.FallbackCharset))
			}
			if v, ok := inp.Limits["maxMimePartDepth"]; ok {
				opts = append(opts, mailmime.WithMaxPartDepth(v))
			}
			if v, ok := inp.Limits["maxMessagePartCount"]; ok {
				opts = append(opts, mailmime.WithMaxPartCount(v))
			}
			if v, ok := inp.Limits["maxHeaderCount"]; ok {
				opts = append(opts, mailmime.WithMaxHeaderCount(v))
			}
			if v, ok := inp.Limits["maxHeaderSizeBytes"]; ok {
				opts = append(opts, mailmime.WithMaxHeaderBytes(v))
			}

			parser := mailmime.NewParser(opts...)
			msg, err := parser.Parse(bytes.NewReader(rawBytes))
			if err != nil {
				t.Fatalf("[%s] Parse: %v", c.ID, err)
			}

			if inp.CharsetOverride != "" {
				if tp := msg.TextPart(); tp != nil {
					tp.SetCharsetOverride(inp.CharsetOverride)
				} else {
					msg.SetCharsetOverride(inp.CharsetOverride)
				}
			}

			var exp expectedMessage
			if err := json.Unmarshal(c.Expected, &exp); err != nil {
				t.Fatalf("[%s] unmarshal expected: %v", c.ID, err)
			}

			assertMessageMatches(t, c.ID, msg, exp, inp.LookupCID, false)
		})
	}
}

func TestConformanceEditing(t *testing.T) {
	f := loadFixtureFile(t, "editing.json")
	if len(f.Cases) == 0 {
		t.Fatal("editing.json has no cases")
	}

	for _, c := range f.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var inp struct {
				Raw                  string `json:"raw"`
				AssertExactRoundtrip bool   `json:"assert_exact_roundtrip"`
				Operations           []struct {
					Op          string `json:"op"`
					Name        string `json:"name"`
					Value       string `json:"value"`
					Offset      int    `json:"offset"`
					Content     string `json:"content"`
					Charset     string `json:"charset"`
					MoveRelated *bool  `json:"move_related"`
					Index       int    `json:"index"`
					MimeType    string `json:"mime_type"`
					Filename    string `json:"filename"`
					Disposition string `json:"disposition"`
					Encoding    string `json:"encoding"`
					Micalg      string `json:"micalg"`
					Protocol    string `json:"protocol"`
					Body        string `json:"body"`
					Position    *int   `json:"position"`
				} `json:"operations"`
			}
			if err := json.Unmarshal(c.Input, &inp); err != nil {
				t.Fatalf("[%s] unmarshal input: %v", c.ID, err)
			}

			msg, err := mailmime.ParseString(inp.Raw)
			if err != nil {
				t.Fatalf("[%s] ParseString: %v", c.ID, err)
			}

			for _, op := range inp.Operations {
				switch op.Op {
				case "set_raw_header":
					msg.SetRawHeader(op.Name, op.Value, op.Offset)
				case "add_raw_header":
					msg.AddRawHeader(op.Name, op.Value)
				case "remove_header":
					msg.RemoveHeader(op.Name)
				case "remove_single_header":
					msg.RemoveSingleHeader(op.Name, op.Offset)
				case "set_text_part":
					msg.SetTextPart(op.Content, op.Charset)
				case "set_html_part":
					msg.SetHTMLPart(op.Content, op.Charset)
				case "remove_text_part":
					msg.RemoveTextPart(op.Index)
				case "remove_all_text_parts":
					mr := true
					if op.MoveRelated != nil {
						mr = *op.MoveRelated
					}
					msg.RemoveAllTextParts(mr)
				case "remove_all_html_parts":
					mr := true
					if op.MoveRelated != nil {
						mr = *op.MoveRelated
					}
					msg.RemoveAllHTMLParts(mr)
				case "add_attachment":
					msg.AddAttachmentPart([]byte(op.Content), op.MimeType, mailmime.AttachmentOptions{
						Filename:    op.Filename,
						Disposition: op.Disposition,
						Encoding:    op.Encoding,
					})
				case "remove_attachment":
					msg.RemoveAttachmentPart(op.Index)
				case "set_content":
					msg.SetContentString(op.Content)
				case "detach_content":
					msg.DetachContent()
				case "set_as_multipart_signed":
					msg.SetAsMultipartSigned(op.Micalg, op.Protocol)
				case "set_signature":
					msg.SetSignature(op.Body)
				case "remove_child_at":
					if ch := msg.Child(op.Index, nil); ch != nil {
						msg.RemovePart(ch)
					}
				case "add_child_text":
					child := mailmime.NewPart()
					child.SetRawHeader(mailmime.HeaderContentType, "text/plain; charset=UTF-8")
					child.SetContentString(op.Content)
					if op.Position != nil {
						msg.AddChild(child, *op.Position)
					} else {
						msg.AddChild(child)
					}
				case "remove_all_parts_by_mime":
					msg.RemoveAllParts(mailmime.FilterContentType(op.MimeType))
				default:
					t.Fatalf("[%s] unknown op %q", c.ID, op.Op)
				}
			}

			var exp struct {
				Reparsed              expectedMessage `json:"reparsed"`
				ExactSerializedBase64 string          `json:"exact_serialized_base64"`
			}
			if err := json.Unmarshal(c.Expected, &exp); err != nil {
				t.Fatalf("[%s] unmarshal expected: %v", c.ID, err)
			}

			wire, err := msg.Bytes()
			if err != nil {
				t.Fatalf("[%s] Bytes(): %v", c.ID, err)
			}
			if inp.AssertExactRoundtrip && exp.ExactSerializedBase64 != "" {
				wantWire, _ := base64.StdEncoding.DecodeString(exp.ExactSerializedBase64)
				if !bytes.Equal(wire, wantWire) {
					t.Errorf("[%s] exact roundtrip mismatch:\ngot:  %q\nwant: %q", c.ID, string(wire), string(wantWire))
				}
			}

			reparsed, err := mailmime.ParseBytes(wire)
			if err != nil {
				t.Fatalf("[%s] reparse: %v", c.ID, err)
			}
			assertMessageMatches(t, c.ID, reparsed, exp.Reparsed, "", true)
		})
	}
}

func assertMessageMatches(t *testing.T, id string, msg *mailmime.Message, exp expectedMessage, lookupCID string, isEdited bool) {
	t.Helper()
	if msg.IsMIME() != exp.IsMIME {
		t.Errorf("[%s] IsMIME() = %v, want %v", id, msg.IsMIME(), exp.IsMIME)
	}
	if msg.IsMultiPart() != exp.IsMultiPart {
		t.Errorf("[%s] IsMultiPart() = %v, want %v", id, msg.IsMultiPart(), exp.IsMultiPart)
	}
	if msg.ContentType() != exp.ContentType {
		t.Errorf("[%s] ContentType() = %q, want %q", id, msg.ContentType(), exp.ContentType)
	}
	assertOptStr(t, id, "Charset", msg.Charset(), exp.Charset)
	assertOptStr(t, id, "Subject", msg.Subject(), exp.Subject)
	assertOptStr(t, id, "MessageID", msg.MessageID(), exp.MessageID)

	gotHdrs := msg.RawHeaders()
	if len(gotHdrs) != len(exp.RawHeaders) {
		t.Errorf("[%s] len(RawHeaders) = %d, want %d (got=%+v want=%+v)", id, len(gotHdrs), len(exp.RawHeaders), gotHdrs, exp.RawHeaders)
	} else {
		for i, rh := range gotHdrs {
			wantName, wantVal := exp.RawHeaders[i][0], exp.RawHeaders[i][1]
			if !isEdited {
				if rh.Name != wantName || rh.Value != wantVal {
					t.Errorf("[%s] RawHeaders[%d] = (%q, %q), want (%q, %q)", id, i, rh.Name, rh.Value, wantName, wantVal)
				}
				continue
			}
			// For edited messages, generated MIME boundaries are random, so compare
			// header names verbatim and strip boundary="..." values when comparing Content-Type.
			if !strings.EqualFold(rh.Name, wantName) {
				t.Errorf("[%s] RawHeaders[%d].Name = %q, want %q", id, i, rh.Name, wantName)
				continue
			}
			gotCmp, wantCmp := rh.Value, wantVal
			if mailmime.NormalizeHeaderName(rh.Name) == "contenttype" {
				gotCmp = normalizeRandomBoundary(gotCmp)
				wantCmp = normalizeRandomBoundary(wantCmp)
			}
			if gotCmp != wantCmp {
				t.Errorf("[%s] RawHeaders[%d] (%s) = %q, want %q", id, i, rh.Name, gotCmp, wantCmp)
			}
		}
	}

	if msg.PartCount(nil) != exp.PartCount {
		t.Errorf("[%s] PartCount() = %d, want %d", id, msg.PartCount(nil), exp.PartCount)
	}
	if msg.ChildCount(nil) != exp.ChildCount {
		t.Errorf("[%s] ChildCount() = %d, want %d", id, msg.ChildCount(nil), exp.ChildCount)
	}
	if msg.TextPartCount() != exp.TextPartCount {
		t.Errorf("[%s] TextPartCount() = %d, want %d", id, msg.TextPartCount(), exp.TextPartCount)
	}
	for i, wantTP := range exp.TextParts {
		got, err := msg.TextContent(i)
		if wantTP.Content == nil {
			if err == nil && got != "" {
				t.Errorf("[%s] TextContent(%d) = %q, want nil", id, i, got)
			}
		} else if err != nil || got != *wantTP.Content {
			t.Errorf("[%s] TextContent(%d) = (%q, %v), want %q", id, i, got, err, *wantTP.Content)
		}
	}
	if msg.HTMLPartCount() != exp.HTMLPartCount {
		t.Errorf("[%s] HTMLPartCount() = %d, want %d", id, msg.HTMLPartCount(), exp.HTMLPartCount)
	}
	for i, wantHP := range exp.HTMLParts {
		got, err := msg.HTMLContent(i)
		if wantHP.Content == nil {
			if err == nil && got != "" {
				t.Errorf("[%s] HTMLContent(%d) = %q, want nil", id, i, got)
			}
		} else if err != nil || got != *wantHP.Content {
			t.Errorf("[%s] HTMLContent(%d) = (%q, %v), want %q", id, i, got, err, *wantHP.Content)
		}
	}

	if msg.AttachmentCount() != exp.AttachmentCount {
		t.Errorf("[%s] AttachmentCount() = %d, want %d", id, msg.AttachmentCount(), exp.AttachmentCount)
	}
	atts := msg.AllAttachmentParts()
	if len(atts) == len(exp.Attachments) {
		for i, att := range atts {
			assertPartMatches(t, id, "attachment", i, att, exp.Attachments[i], isEdited)
		}
	}

	allParts := msg.AllParts(nil)
	if len(allParts) == len(exp.AllParts) {
		for i, part := range allParts {
			assertPartMatches(t, id, "part", i, part, exp.AllParts[i], isEdited)
		}
	}

	sig := msg.SignaturePart()
	if (sig != nil) != exp.HasSignature {
		t.Errorf("[%s] HasSignaturePart = %v, want %v", id, sig != nil, exp.HasSignature)
	}
	if exp.SignatureBody != nil && sig != nil {
		got, err := sig.Content()
		if err != nil || got != *exp.SignatureBody {
			t.Errorf("[%s] SignatureContent = (%q, %v), want %q", id, got, err, *exp.SignatureBody)
		}
	}
	if !isEdited && exp.SignedMsgStr != nil {
		got, err := msg.SignedMessageString()
		if err != nil || got != *exp.SignedMsgStr {
			t.Errorf("[%s] SignedMessageString = (%q, %v), want %q", id, got, err, *exp.SignedMsgStr)
		}
	}

	if exp.HasErrors && !msg.HasErrors() {
		t.Errorf("[%s] HasErrors() = false, want true", id)
	}
	if exp.HasAnyErrors && !msg.HasAnyErrors() {
		t.Errorf("[%s] HasAnyErrors() = false, want true", id)
	}

	if lookupCID != "" {
		found := msg.PartByContentID(lookupCID)
		if exp.LookupCIDResult == nil {
			if found != nil {
				t.Errorf("[%s] PartByContentID(%q) != nil, want nil", id, lookupCID)
			}
		} else {
			if found == nil {
				t.Errorf("[%s] PartByContentID(%q) = nil, want part", id, lookupCID)
			} else {
				assertPartMatches(t, id, "lookup_cid", 0, found, *exp.LookupCIDResult, isEdited)
			}
		}
	}

	if len(exp.FilterCounts) > 0 {
		checks := map[string]int{
			"from_content_type_plain":        msg.PartCount(mailmime.FilterContentType("text/plain")),
			"from_inline_content_type_plain": msg.PartCount(mailmime.FilterInlineContentType("text/plain")),
			"from_disposition_inline":        msg.PartCount(mailmime.FilterDisposition("inline", false, false)),
			"from_disposition_attachment":    msg.PartCount(mailmime.FilterDisposition("attachment", false, false)),
			"from_header_x_category_primary": msg.PartCount(mailmime.FilterHeaderValue("X-Category", "primary")),
			"from_attachment_filter":         msg.PartCount(mailmime.FilterAttachment()),
			"by_mime_type_plain":             msg.CountOfPartsByMimeType("text/plain"),
			"by_mime_type_html":              msg.CountOfPartsByMimeType("text/html"),
		}
		for k, want := range exp.FilterCounts {
			if got, ok := checks[k]; ok && got != want {
				t.Errorf("[%s] filter_counts[%q] = %d, want %d", id, k, got, want)
			}
		}
	}
}

func assertPartMatches(t *testing.T, id, kind string, idx int, p *mailmime.Part, exp expectedPart, isEdited bool) {
	t.Helper()
	if p.IsMIME() != exp.IsMIME {
		t.Errorf("[%s] %s[%d].IsMIME = %v, want %v", id, kind, idx, p.IsMIME(), exp.IsMIME)
	}
	if p.IsMultiPart() != exp.IsMultiPart {
		t.Errorf("[%s] %s[%d].IsMultiPart = %v, want %v", id, kind, idx, p.IsMultiPart(), exp.IsMultiPart)
	}
	if p.IsTextPart() != exp.IsTextPart {
		t.Errorf("[%s] %s[%d].IsTextPart = %v, want %v", id, kind, idx, p.IsTextPart(), exp.IsTextPart)
	}
	if p.IsSignaturePart() != exp.IsSignaturePart {
		t.Errorf("[%s] %s[%d].IsSignaturePart = %v, want %v", id, kind, idx, p.IsSignaturePart(), exp.IsSignaturePart)
	}
	if p.HasContent() != exp.HasContent {
		t.Errorf("[%s] %s[%d].HasContent = %v, want %v", id, kind, idx, p.HasContent(), exp.HasContent)
	}
	if p.ContentType() != exp.ContentType {
		t.Errorf("[%s] %s[%d].ContentType = %q, want %q", id, kind, idx, p.ContentType(), exp.ContentType)
	}
	assertOptStr(t, id, kind+".Charset", p.Charset(), exp.Charset)
	assertOptStr(t, id, kind+".ContentDisposition", p.ContentDisposition(), exp.ContentDisposition)
	assertOptStr(t, id, kind+".ContentTransferEncoding", p.ContentTransferEncoding(), exp.ContentTransferEncoding)
	assertOptStr(t, id, kind+".ContentID", p.ContentID(), exp.ContentID)
	assertOptStr(t, id, kind+".Filename", p.Filename(), exp.Filename)
	if p.ChildCount(nil) != exp.ChildCount {
		t.Errorf("[%s] %s[%d].ChildCount = %d, want %d", id, kind, idx, p.ChildCount(nil), exp.ChildCount)
	}
	if exp.UnixFileMode != nil && p.UnixFileMode() != *exp.UnixFileMode {
		t.Errorf("[%s] %s[%d].UnixFileMode = %d, want %d", id, kind, idx, p.UnixFileMode(), *exp.UnixFileMode)
	}
	if exp.ContentUTF8 != nil && p.HasContent() {
		got, err := p.Content()
		if err != nil {
			t.Errorf("[%s] %s[%d].Content() err: %v", id, kind, idx, err)
		} else if !isEdited && got != *exp.ContentUTF8 {
			t.Errorf("[%s] %s[%d].Content() = %q, want %q", id, kind, idx, got, *exp.ContentUTF8)
		} else if isEdited && strings.TrimRight(got, "\r\n") != strings.TrimRight(*exp.ContentUTF8, "\r\n") {
			t.Errorf("[%s] %s[%d].Content() = %q, want %q", id, kind, idx, got, *exp.ContentUTF8)
		}
	}
	if exp.BinaryBase64 != nil && p.HasContent() {
		wantBin, _ := base64.StdEncoding.DecodeString(*exp.BinaryBase64)
		gotBin, err := p.BinaryContent()
		if err != nil {
			t.Errorf("[%s] %s[%d].BinaryContent() err: %v", id, kind, idx, err)
		} else if !bytes.Equal(gotBin, wantBin) {
			t.Errorf("[%s] %s[%d].BinaryContent() = %q, want %q", id, kind, idx, string(gotBin), string(wantBin))
		}
	}
}

func normalizeRandomBoundary(ct string) string {
	ph := mailmime.ParseHeaderAs("Content-Type", ct, mailmime.HeaderKindParameter).(*mailmime.ParameterHeader)
	val := strings.ToLower(ph.Value())
	if cs := ph.ValueFor("charset"); cs != "" {
		val += "; charset=" + strings.ToLower(cs)
	}
	if ph.HasParameter("boundary") {
		val += "; boundary=<generated>"
	}
	if proto := ph.ValueFor("protocol"); proto != "" {
		val += "; protocol=" + strings.ToLower(proto)
	}
	if micalg := ph.ValueFor("micalg"); micalg != "" {
		val += "; micalg=" + strings.ToLower(micalg)
	}
	return val
}

func assertOptStr(t *testing.T, id, field, got string, want *string) {
	t.Helper()
	if want == nil {
		if got != "" {
			t.Errorf("[%s] %s = %q, want null/empty", id, field, got)
		}
		return
	}
	if got != *want {
		t.Errorf("[%s] %s = %q, want %q", id, field, got, *want)
	}
}
