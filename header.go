// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"slices"
	"strings"
)

// HeaderKind identifies the parsed header category (matching PHP HeaderFactory).
type HeaderKind int

const (
	// HeaderKindGeneric is the fallback for unmapped and custom headers (GenericHeader).
	HeaderKindGeneric HeaderKind = iota
	// HeaderKindAddress represents address-list headers such as From, To, Cc (AddressHeader).
	HeaderKindAddress
	// HeaderKindDate represents date headers such as Date, Resent-Date (DateHeader).
	HeaderKindDate
	// HeaderKindParameter represents parameterized headers such as Content-Type (ParameterHeader).
	HeaderKindParameter
	// HeaderKindSubject represents the Subject header (SubjectHeader).
	HeaderKindSubject
	// HeaderKindID represents identifier headers such as Message-ID, Content-ID (IdHeader).
	HeaderKindID
	// HeaderKindReceived represents Received trace headers (ReceivedHeader).
	HeaderKindReceived
)

// HeaderKindForName returns the [HeaderKind] that zbateson/mail-mime-parser's
// HeaderFactory uses for a header with the given name.
func HeaderKindForName(name string) HeaderKind {
	switch NormalizeHeaderName(name) {
	case "from", "to", "cc", "bcc", "sender", "replyto",
		"resentfrom", "resentto", "resentcc", "resentbcc", "resentreplyto",
		"returnpath", "deliveredto":
		return HeaderKindAddress
	case "date", "resentdate", "deliverydate", "expires", "expirydate", "replyby":
		return HeaderKindDate
	case "contenttype", "contentdisposition", "receivedspf",
		"authenticationresults", "dkimsignature", "autocrypt":
		return HeaderKindParameter
	case "subject":
		return HeaderKindSubject
	case "messageid", "contentid", "inreplyto", "references":
		return HeaderKindID
	case "received":
		return HeaderKindReceived
	default:
		return HeaderKindGeneric
	}
}

// HeaderPart represents a single parsed element of a header value
// (PHP equivalent: ZBateson\MailMimeParser\Header\IHeaderPart).
type HeaderPart struct {
	// Value is the decoded string value of this part.
	Value string
	// Comment is non-empty when IsComment is true.
	Comment string
	// IsComment reports whether this part is an RFC 5322 parenthesized comment.
	IsComment bool
	// Name is set for named parts (Parameter, Address, AddressGroup, ReceivedPart).
	Name string
}

// Header is the interface implemented by every parsed MIME email header
// (PHP equivalent: ZBateson\MailMimeParser\Header\IHeader).
type Header interface {
	// Name returns the header's original name (e.g. "Content-Type").
	Name() string
	// RawValue returns the original raw header value.
	RawValue() string
	// Value returns the primary parsed value of the header (first non-comment part),
	// or empty string if the header has no value parts.
	Value() string
	// HasValue reports whether the header parsed at least one non-comment value part.
	HasValue() bool
	// DecodedValue returns the full decoded and unfolded header value excluding comments.
	DecodedValue() string
	// Parts returns the parsed non-comment parts of the header.
	Parts() []HeaderPart
	// AllParts returns all parsed parts including comments.
	AllParts() []HeaderPart
	// Comments returns the decoded comment strings found in the header.
	Comments() []string
	// Kind returns the HeaderKind of this header.
	Kind() HeaderKind
	// Errors returns diagnostics recorded while parsing this header at or above minLevel.
	Errors(minLevel ...ErrorLevel) []ParseError
	// String returns "<Name>: <RawValue>".
	String() string
}

type baseHeader struct {
	name     string
	rawValue string
	parts    []HeaderPart
	allParts []HeaderPart
	comments []string
	errs     errorBag
}

func (h *baseHeader) Name() string     { return h.name }
func (h *baseHeader) RawValue() string { return h.rawValue }
func (h *baseHeader) String() string   { return h.name + ": " + h.rawValue }

func (h *baseHeader) HasValue() bool {
	return len(h.parts) > 0
}

func (h *baseHeader) Value() string {
	if len(h.parts) == 0 {
		return ""
	}
	return h.parts[0].Value
}

func (h *baseHeader) DecodedValue() string {
	var b strings.Builder
	for _, p := range h.parts {
		b.WriteString(p.Value)
	}
	return b.String()
}

func (h *baseHeader) Parts() []HeaderPart    { return slices.Clone(h.parts) }
func (h *baseHeader) AllParts() []HeaderPart { return slices.Clone(h.allParts) }
func (h *baseHeader) Comments() []string     { return slices.Clone(h.comments) }

func (h *baseHeader) Errors(minLevel ...ErrorLevel) []ParseError {
	lvl := LevelError
	if len(minLevel) > 0 {
		lvl = minLevel[0]
	}
	return h.errs.errorsAt(lvl)
}

func (h *baseHeader) validateBasic() {
	if strings.TrimSpace(h.name) == "" {
		h.errs.addError("Header::"+h.name, "Header doesn't have a name", LevelError, ErrInvalidHeader)
	}
	if strings.TrimSpace(h.rawValue) == "" {
		h.errs.addError("Header::"+h.name, "Header doesn't have a value", LevelNotice, nil)
	}
}

func (h *baseHeader) setPartsFromAll(all []HeaderPart, extraComments []string) {
	h.allParts = all
	h.parts = nil
	h.comments = nil
	for _, p := range all {
		if p.IsComment {
			h.comments = append(h.comments, p.Comment)
		} else {
			h.parts = append(h.parts, p)
		}
	}
	if len(extraComments) > 0 {
		h.comments = append(h.comments, extraComments...)
	}
}

// ParseHeader parses a header name and raw value using the header type mapped
// by [HeaderKindForName] (PHP equivalent: AbstractHeader::from($name, $value)).
func ParseHeader(name, value string) Header {
	return parseHeaderWithLimits(name, value, HeaderKindForName(name), DefaultLimits(), nil)
}

// ParseHeaderLine splits a raw "Name: Value" header line on the first colon and
// parses it (PHP equivalent: AbstractHeader::from($line)).
func ParseHeaderLine(line string) Header {
	if idx := strings.IndexByte(line, ':'); idx >= 0 {
		return ParseHeader(line[:idx], strings.TrimSpace(line[idx+1:]))
	}
	return ParseHeader("", strings.TrimSpace(line))
}

// ParseHeaderAs parses a header name and raw value using an explicit [HeaderKind]
// (PHP equivalent: IMimePart::getHeaderAs / HeaderFactory::newInstanceOf).
func ParseHeaderAs(name, value string, kind HeaderKind) Header {
	return parseHeaderWithLimits(name, value, kind, DefaultLimits(), nil)
}

func parseHeaderWithLimits(name, value string, kind HeaderKind, lim Limits, budget *headerBudget) Header {
	lim = lim.normalized()
	switch kind {
	case HeaderKindAddress:
		return parseAddressHeader(name, value, lim, budget)
	case HeaderKindDate:
		return parseDateHeader(name, value, lim, budget)
	case HeaderKindParameter:
		return parseParameterHeader(name, value, lim, budget)
	case HeaderKindSubject:
		return parseSubjectHeader(name, value, lim, budget)
	case HeaderKindID:
		return parseIDHeader(name, value, lim, budget)
	case HeaderKindReceived:
		return parseReceivedHeader(name, value, lim, budget)
	default:
		return parseGenericHeader(name, value, lim, budget)
	}
}

// GenericHeader represents a general unstructured/semi-structured header that
// supports RFC 2047 encoded words, quoted strings, and RFC 5322 comments
// (PHP equivalent: ZBateson\MailMimeParser\Header\GenericHeader).
type GenericHeader struct {
	baseHeader
}

// Kind returns [HeaderKindGeneric].
func (h *GenericHeader) Kind() HeaderKind { return HeaderKindGeneric }

func parseGenericHeader(name, value string, lim Limits, budget *headerBudget) *GenericHeader {
	h := &GenericHeader{baseHeader: baseHeader{name: name, rawValue: value}}
	h.validateBasic()
	if value == "" {
		return h
	}
	ctx := &headerScanContext{
		maxTokens:       lim.MaxHeaderTokenCount,
		maxCommentDepth: lim.MaxCommentDepth,
		budget:          budget,
		errs:            &h.errs,
		headerName:      name,
	}
	pieces, allComments := scanGenericTokens(value, true, true, ctx)
	joined := filterAndJoinPieces(pieces)
	var all []HeaderPart
	if joined != "" || len(allComments) == 0 {
		all = append(all, HeaderPart{Value: joined})
	}
	for _, c := range allComments {
		all = append(all, HeaderPart{Comment: c, IsComment: true})
	}
	h.setPartsFromAll(all, nil)
	return h
}

// scanGenericTokens scans a header value supporting RFC 2047 encoded words,
// comments, quoted strings, and backslash escapes, returning pieces and comments.
func scanGenericTokens(s string, parseComments, parseQuotes bool, ctx *headerScanContext) ([]headerPartPiece, []string) {
	var pieces []headerPartPiece
	var comments []string
	for pos := 0; pos < len(s); {
		if ctx != nil && !ctx.consumeToken() {
			rem, _ := decodeHeaderBytes(s[pos:], "", false)
			pieces = append(pieces, headerPartPiece{value: rem, raw: s[pos:]})
			break
		}
		// Check for RFC 2047 encoded word.
		if s[pos] == '=' && pos+1 < len(s) && s[pos+1] == '?' {
			if loc := reMimeWordFind.FindStringIndex(s[pos:]); loc != nil && loc[0] == 0 {
				raw := s[pos : pos+loc[1]]
				tok := decodeMimeToken(raw)
				if tok.err != nil && ctx != nil && ctx.errs != nil {
					ctx.errs.addError("Header::"+ctx.headerName, tok.err.Error(), LevelError, tok.err)
				}
				pieces = append(pieces, headerPartPiece{
					value:                 tok.value,
					raw:                   raw,
					isMime:                true,
					canIgnoreSpacesBefore: true,
					canIgnoreSpacesAfter:  true,
					charset:               tok.charset,
					language:              tok.language,
				})
				pos += loc[1]
				continue
			}
		}
		ch := s[pos]
		if ch == '\\' && pos+1 < len(s) {
			if s[pos+1] == '\r' && pos+2 < len(s) && s[pos+2] == '\n' {
				pieces = append(pieces, headerPartPiece{value: "\r\n", raw: "\\\r\n"})
				pos += 3
				continue
			}
			lit := string(s[pos+1])
			pieces = append(pieces, headerPartPiece{value: lit, raw: s[pos : pos+2]})
			pos += 2
			continue
		}
		if parseComments && ch == '(' {
			c, next := scanComment(s, pos, ctx)
			comments = append(comments, c)
			pieces = append(pieces, headerPartPiece{isComment: true, comment: c})
			pos = next
			continue
		}
		if parseQuotes && ch == '"' {
			q, next := scanQuotedString(s, pos, true, ctx)
			pieces = append(pieces, headerPartPiece{value: q, raw: s[pos:next], isQuoted: true})
			pos = next
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			start := pos
			for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t' || s[pos] == '\r' || s[pos] == '\n') {
				pos++
			}
			rawWS := s[start:pos]
			unfolded := unfoldSpaces(rawWS, false)
			if isAllWhitespace(unfolded) {
				unfolded = " "
			}
			pieces = append(pieces, headerPartPiece{
				value:                 unfolded,
				raw:                   rawWS,
				isSpace:               true,
				canIgnoreSpacesBefore: true,
				canIgnoreSpacesAfter:  true,
			})
			continue
		}
		// Regular word token up to next delimiter.
		start := pos
		for pos < len(s) {
			c := s[pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\\' {
				break
			}
			if parseComments && (c == '(' || c == ')') {
				break
			}
			if parseQuotes && c == '"' {
				break
			}
			if c == '=' && pos > start && pos+1 < len(s) && s[pos+1] == '?' {
				if loc := reMimeWordFind.FindStringIndex(s[pos:]); loc != nil && loc[0] == 0 {
					break
				}
			}
			pos++
		}
		if pos == start {
			// Unmatched ')' or similar single char.
			pos++
		}
		rawTok := s[start:pos]
		dec, err := decodeHeaderBytes(rawTok, "", false)
		if err != nil && ctx != nil && ctx.errs != nil {
			ctx.errs.addError("Header::"+ctx.headerName, err.Error(), LevelError, err)
		}
		pieces = append(pieces, headerPartPiece{value: dec, raw: rawTok})
	}
	return pieces, comments
}

// SubjectHeader represents a Subject header: decodes RFC 2047 encoded words and
// unfolds folding whitespace without stripping comments, quotes, or backslash
// escapes (PHP equivalent: ZBateson\MailMimeParser\Header\SubjectHeader).
type SubjectHeader struct {
	baseHeader
}

// Kind returns [HeaderKindSubject].
func (h *SubjectHeader) Kind() HeaderKind { return HeaderKindSubject }

func parseSubjectHeader(name, value string, lim Limits, budget *headerBudget) *SubjectHeader {
	h := &SubjectHeader{baseHeader: baseHeader{name: name, rawValue: value}}
	h.validateBasic()
	if value == "" {
		return h
	}
	ctx := &headerScanContext{
		maxTokens:       lim.MaxHeaderTokenCount,
		maxCommentDepth: lim.MaxCommentDepth,
		budget:          budget,
		errs:            &h.errs,
		headerName:      name,
	}

	var pieces []headerPartPiece
	for pos := 0; pos < len(value); {
		if !ctx.consumeToken() {
			rem, _ := decodeHeaderBytes(value[pos:], "", false)
			pieces = append(pieces, headerPartPiece{value: rem, raw: value[pos:]})
			break
		}
		if value[pos] == '=' && pos+1 < len(value) && value[pos+1] == '?' {
			if loc := reMimeWordFind.FindStringIndex(value[pos:]); loc != nil && loc[0] == 0 {
				raw := value[pos : pos+loc[1]]
				tok := decodeMimeToken(raw)
				if tok.err != nil {
					h.errs.addError("Header::"+name, tok.err.Error(), LevelError, tok.err)
				}
				pieces = append(pieces, headerPartPiece{
					value:                 tok.value,
					raw:                   raw,
					isMime:                true,
					canIgnoreSpacesBefore: true,
					canIgnoreSpacesAfter:  true,
				})
				pos += loc[1]
				continue
			}
		}
		if value[pos] == ' ' || value[pos] == '\t' || value[pos] == '\r' || value[pos] == '\n' {
			start := pos
			for pos < len(value) && (value[pos] == ' ' || value[pos] == '\t' || value[pos] == '\r' || value[pos] == '\n') {
				pos++
			}
			rawWS := value[start:pos]
			unfolded := unfoldSpaces(rawWS, true)
			pieces = append(pieces, headerPartPiece{
				value:                 unfolded,
				raw:                   rawWS,
				isSpace:               true,
				canIgnoreSpacesBefore: true,
				canIgnoreSpacesAfter:  true,
			})
			continue
		}
		start := pos
		for pos < len(value) {
			c := value[pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			if c == '=' && pos > start && pos+1 < len(value) && value[pos+1] == '?' {
				if loc := reMimeWordFind.FindStringIndex(value[pos:]); loc != nil && loc[0] == 0 {
					break
				}
			}
			pos++
		}
		rawTok := value[start:pos]
		dec, err := decodeHeaderBytes(rawTok, "", false)
		if err != nil {
			h.errs.addError("Header::"+name, err.Error(), LevelError, err)
		}
		pieces = append(pieces, headerPartPiece{value: dec, raw: rawTok})
	}
	joined := filterAndJoinPieces(pieces)
	h.setPartsFromAll([]HeaderPart{{Value: joined}}, nil)
	return h
}

// IDHeader represents Message-ID, Content-ID, In-Reply-To, and References headers
// (PHP equivalent: ZBateson\MailMimeParser\Header\IdHeader).
type IDHeader struct {
	baseHeader
	ids []string
}

// Kind returns [HeaderKindID].
func (h *IDHeader) Kind() HeaderKind { return HeaderKindID }

// ID returns the first ID value, or empty string if none exist
// (PHP equivalent: IdHeader::getId).
func (h *IDHeader) ID() string {
	return h.Value()
}

// IDs returns all parsed IDs (PHP equivalent: IdHeader::getIds).
func (h *IDHeader) IDs() []string {
	return slices.Clone(h.ids)
}

func parseIDHeader(name, value string, lim Limits, budget *headerBudget) *IDHeader {
	h := &IDHeader{baseHeader: baseHeader{name: name, rawValue: value}}
	h.validateBasic()
	if value == "" {
		return h
	}
	// IdHeader extends MimeEncodedHeader: decode MIME words first.
	decoded, mimeErrs := decodeMimeWordsLiteral(value)
	for _, err := range mimeErrs {
		h.errs.addError("Header::"+name, err.Error(), LevelError, err)
	}
	ctx := &headerScanContext{
		maxTokens:       lim.MaxHeaderTokenCount,
		maxCommentDepth: lim.MaxCommentDepth,
		budget:          budget,
		errs:            &h.errs,
		headerName:      name,
	}

	var all []HeaderPart
	for pos := 0; pos < len(decoded); {
		if !ctx.consumeToken() {
			rem := strings.TrimSpace(decoded[pos:])
			if rem != "" {
				all = append(all, HeaderPart{Value: rem})
				h.ids = append(h.ids, rem)
			}
			break
		}
		ch := decoded[pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			pos++
			continue
		}
		if ch == '(' {
			c, next := scanComment(decoded, pos, ctx)
			all = append(all, HeaderPart{Comment: c, IsComment: true})
			pos = next
			continue
		}
		if ch == '<' {
			pos++
			var idBuf strings.Builder
			for pos < len(decoded) && decoded[pos] != '>' {
				c := decoded[pos]
				if c == '\\' && pos+1 < len(decoded) {
					idBuf.WriteByte(decoded[pos+1])
					pos += 2
					continue
				}
				if c == '"' {
					q, next := scanQuotedString(decoded, pos, false, ctx)
					idBuf.WriteString(q)
					pos = next
					continue
				}
				if c == '(' {
					cmt, next := scanComment(decoded, pos, ctx)
					all = append(all, HeaderPart{Comment: cmt, IsComment: true})
					pos = next
					continue
				}
				if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
					pos++
					continue
				}
				idBuf.WriteByte(c)
				pos++
			}
			if pos < len(decoded) && decoded[pos] == '>' {
				pos++
			}
			idVal := idBuf.String()
			if idVal != "" {
				all = append(all, HeaderPart{Value: idVal})
				h.ids = append(h.ids, idVal)
			}
			continue
		}
		if ch == '"' {
			q, next := scanQuotedString(decoded, pos, false, ctx)
			if q != "" {
				all = append(all, HeaderPart{Value: q})
				h.ids = append(h.ids, q)
			}
			pos = next
			continue
		}
		// Bare ID token (non-standard, accepted by IdBaseConsumerService).
		start := pos
		for pos < len(decoded) {
			c := decoded[pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '<' || c == '>' || c == '(' || c == '"' {
				break
			}
			pos++
		}
		if pos == start {
			pos++
			continue
		}
		tok := decoded[start:pos]
		all = append(all, HeaderPart{Value: tok})
		h.ids = append(h.ids, tok)
	}
	h.setPartsFromAll(all, nil)
	return h
}
