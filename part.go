// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// RawHeader stores an unparsed header name and raw value pair in order.
type RawHeader struct {
	Name  string
	Value string
}

// PartFilter matches parts when querying or removing parts in a message tree
// (PHP equivalent: ZBateson\MailMimeParser\Message\PartFilter).
type PartFilter func(*Part) bool

// Part represents a single MIME part, non-MIME part, or UUEncoded attachment
// within an email message (PHP equivalent: IMessagePart / IMultiPart / IMimePart / IUUEncodedPart).
//
// A parsed [Message] and its [Part] tree are designed for single-goroutine
// ownership: header parsing populates a lazy cache and content reads may record
// diagnostics. Callers sharing a message across goroutines must synchronize
// access externally.
type Part struct {
	parent   *Part
	children []*Part
	isRoot   bool
	isUU     bool

	headers []headerEntry
	budget  *headerBudget
	limits  Limits
	errs    errorBag

	// Raw message slice backing this part when unmodified.
	rawPartBytes        []byte
	modified            bool
	headerLineTruncated bool

	// Content backing: either raw bytes from the original stream (needs transfer-encoding decode),
	// re-encoded binary bytes (reencodeOnly = true, already transfer-decoded in part's charset),
	// or user-attached decoded content (ignoreTransferEncoding = true).
	hasContent             bool
	rawContentBytes        []byte
	ignoreTransferEncoding bool
	reencodeOnly           bool
	charsetOverride        string

	// UUEncoded metadata (used when isUU is true).
	uuMode     int
	uuFilename string
}

// Limits returns a copy of the resource [Limits] governing this part.
func (p *Part) Limits() Limits {
	if p == nil {
		return DefaultLimits()
	}
	return p.limits
}

type headerEntry struct {
	name   string
	raw    string
	norm   string
	parsed Header
}

// NewPart creates a new empty MIME part ready for headers, content, and children.
func NewPart() *Part {
	return &Part{
		limits:   DefaultLimits(),
		modified: true,
	}
}

// NewUUEncodedPart creates a new non-MIME UUEncoded attachment part
// (PHP equivalent: UUEncodedPart::__construct).
func NewUUEncodedPart(mode int, filename string) *Part {
	if mode <= 0 {
		mode = 666
	}
	return &Part{
		isUU:       true,
		uuMode:     mode,
		uuFilename: stripControlChars(filename),
		limits:     DefaultLimits(),
		modified:   true,
	}
}

// markModified marks this part and all ancestors as modified so serialization
// regenerates them instead of reusing original raw bytes.
func (p *Part) markModified() {
	for cur := p; cur != nil; cur = cur.parent {
		cur.modified = true
	}
}

// Parent returns this part's parent part, or nil for the root message
// (PHP equivalent: IMessagePart::getParent).
func (p *Part) Parent() *Part {
	if p == nil {
		return nil
	}
	return p.parent
}

// IsMIME reports whether this part is a MIME part (PHP equivalent: IMessagePart::isMime).
// A root message is MIME when it declares a Content-Type or MIME-Version header;
// child MIME parts return true; UUEncoded parts return false.
func (p *Part) IsMIME() bool {
	if p == nil || p.isUU {
		return false
	}
	if p.isRoot {
		return p.hasHeader(HeaderContentType) || p.hasHeader(HeaderMIMEVersion)
	}
	return true
}

// IsUUEncoded reports whether this part is a non-MIME UUEncoded attachment.
func (p *Part) IsUUEncoded() bool {
	return p != nil && p.isUU
}

// IsMultiPart reports whether this part's Content-Type begins with "multipart/"
// (PHP equivalent: IMimePart::isMultiPart).
func (p *Part) IsMultiPart() bool {
	if p == nil || p.isUU {
		return false
	}
	return strings.HasPrefix(p.ContentType(), "multipart/")
}

// IsSignaturePart reports whether this part is the second child of a
// multipart/signed root message (PHP equivalent: IMimePart::isSignaturePart).
func (p *Part) IsSignaturePart() bool {
	if p == nil || p.parent == nil || !p.parent.isRoot {
		return false
	}
	if strings.EqualFold(p.parent.ContentType(), "multipart/signed") && len(p.parent.children) > 1 {
		return p.parent.children[1] == p
	}
	return false
}

// HasContent reports whether this part has a body/content section
// (PHP equivalent: IMessagePart::hasContent).
func (p *Part) HasContent() bool {
	return p != nil && p.hasContent
}

// IsTextPart reports whether this part has a character set (declared or fallback)
// (PHP equivalent: IMessagePart::isTextPart).
func (p *Part) IsTextPart() bool {
	if p == nil || p.isUU {
		return false
	}
	return p.Charset() != ""
}

// ContentType returns the lowercase MIME type from Content-Type, defaulting to
// "text/plain" (or "application/octet-stream" for UUEncoded parts)
// (PHP equivalent: IMessagePart::getContentType).
func (p *Part) ContentType() string {
	if p == nil {
		return "text/plain"
	}
	if p.isUU {
		return "application/octet-stream"
	}
	return p.ContentTypeOr("text/plain")
}

// ContentTypeOr returns the lowercase MIME type from Content-Type, or def if unset.
func (p *Part) ContentTypeOr(def string) string {
	if p == nil {
		return strings.ToLower(def)
	}
	if p.isUU {
		return "application/octet-stream"
	}
	return strings.ToLower(p.HeaderValue(HeaderContentType, def))
}

// Charset returns the uppercase charset of this part, or empty string if none
// applies. For text/plain and text/html parts without a charset (or with
// charset=binary), it returns the configured DefaultFallbackCharset ("ISO-8859-1"
// by default) (PHP equivalent: IMessagePart::getCharset).
func (p *Part) Charset() string {
	if p == nil || p.isUU {
		return ""
	}
	cs := p.HeaderParameter(HeaderContentType, "charset")
	if cs == "" || strings.EqualFold(cs, "binary") {
		ct := p.ContentType()
		if ct == "text/plain" || ct == "text/html" {
			fb := p.limits.DefaultFallbackCharset
			if fb == "" {
				fb = DefaultFallbackCharset
			}
			return fb
		}
		return ""
	}
	return strings.ToUpper(cs)
}

// SetCharsetOverride overrides the source charset used when reading this part's
// content (PHP equivalent: IMessagePart::setCharsetOverride).
func (p *Part) SetCharsetOverride(charset string, onlyIfNoCharset ...bool) *Part {
	if p == nil {
		return nil
	}
	if len(onlyIfNoCharset) > 0 && onlyIfNoCharset[0] && p.Charset() != "" {
		return p
	}
	p.charsetOverride = charset
	return p
}

// ContentDisposition returns "inline" or "attachment" from Content-Disposition,
// defaulting to "inline" for MIME parts and "attachment" for UUEncoded parts
// (PHP equivalent: IMessagePart::getContentDisposition).
func (p *Part) ContentDisposition() string {
	if p == nil {
		return "inline"
	}
	if p.isUU {
		return "attachment"
	}
	return p.ContentDispositionOr("inline")
}

// ContentDispositionOr returns "inline" or "attachment" from Content-Disposition,
// or def if absent or not one of those two values.
func (p *Part) ContentDispositionOr(def string) string {
	if p == nil {
		return def
	}
	if p.isUU {
		return "attachment"
	}
	v := p.HeaderValue(HeaderContentDisposition)
	if v == "" {
		return def
	}
	v = strings.ToLower(v)
	if v != "inline" && v != "attachment" {
		return def
	}
	return v
}

// ContentTransferEncoding returns the normalized lowercase transfer encoding,
// defaulting to "7bit" for MIME parts and "x-uuencode" for UUEncoded parts
// (PHP equivalent: IMessagePart::getContentTransferEncoding).
func (p *Part) ContentTransferEncoding() string {
	if p == nil {
		return "7bit"
	}
	if p.isUU {
		return "x-uuencode"
	}
	return p.ContentTransferEncodingOr("7bit")
}

// ContentTransferEncodingOr returns the normalized transfer encoding, or def if unset.
func (p *Part) ContentTransferEncodingOr(def string) string {
	if p == nil {
		return NormalizeTransferEncoding(def)
	}
	if p.isUU {
		return "x-uuencode"
	}
	return NormalizeTransferEncoding(p.HeaderValue(HeaderContentTransferEncoding, def))
}

// ContentID returns the Content-ID header value (angle brackets stripped), or
// empty string if absent (PHP equivalent: IMessagePart::getContentId).
func (p *Part) ContentID() string {
	if p == nil || p.isUU {
		return ""
	}
	return p.HeaderValue(HeaderContentID)
}

// Filename returns the part's declared filename from Content-Disposition
// "filename", falling back to Content-Type "name" (or the UUEncoded begin line
// filename). Call [Part.SafeFilename] or [SanitizeFilename] before using the
// filename on a filesystem or object store (PHP equivalent: IMessagePart::getFilename).
func (p *Part) Filename() string {
	if p == nil {
		return ""
	}
	if p.isUU {
		return p.uuFilename
	}
	if fn := p.HeaderParameter(HeaderContentDisposition, "filename"); fn != "" {
		return fn
	}
	return p.HeaderParameter(HeaderContentType, "name")
}

// SafeFilename returns [SanitizeFilename] applied to [Part.Filename].
func (p *Part) SafeFilename() string {
	return SanitizeFilename(p.Filename())
}

// SetFilename sets the filename on a UUEncoded part (control characters are
// replaced with spaces) (PHP equivalent: IUUEncodedPart::setFilename).
func (p *Part) SetFilename(filename string) *Part {
	if p == nil {
		return nil
	}
	p.uuFilename = stripControlChars(filename)
	p.markModified()
	return p
}

// UnixFileMode returns the Unix file mode from a UUEncoded begin line, or 0
// if not set (PHP equivalent: IUUEncodedPart::getUnixFileMode).
func (p *Part) UnixFileMode() int {
	if p == nil || !p.isUU {
		return 0
	}
	return p.uuMode
}

// SetUnixFileMode sets the Unix file mode on a UUEncoded part
// (PHP equivalent: IUUEncodedPart::setUnixFileMode).
func (p *Part) SetUnixFileMode(mode int) *Part {
	if p == nil {
		return nil
	}
	p.uuMode = mode
	p.markModified()
	return p
}

// ---------------------------------------------------------------------------
// Header accessors and mutators
// ---------------------------------------------------------------------------

func (p *Part) hasHeader(name string) bool {
	norm := NormalizeHeaderName(name)
	for _, e := range p.headers {
		if e.norm == norm {
			return true
		}
	}
	return false
}

// Header returns the parsed [Header] matching name (case-insensitive, hyphens
// ignored) at optional 0-based offset, or nil if not found
// (PHP equivalent: IMimePart::getHeader).
func (p *Part) Header(name string, offset ...int) Header {
	if p == nil || p.isUU {
		return nil
	}
	off := 0
	if len(offset) > 0 {
		off = offset[0]
	}
	if off < 0 {
		return nil
	}
	norm := NormalizeHeaderName(name)
	seen := 0
	for i := range p.headers {
		if p.headers[i].norm == norm {
			if seen == off {
				if p.headers[i].parsed == nil {
					p.headers[i].parsed = parseHeaderWithLimits(
						p.headers[i].name,
						p.headers[i].raw,
						HeaderKindForName(p.headers[i].name),
						p.limits,
						p.budget,
					)
				}
				return p.headers[i].parsed
			}
			seen++
		}
	}
	return nil
}

// HeaderAs parses and returns the header matching name using an explicit
// [HeaderKind] (PHP equivalent: IMimePart::getHeaderAs).
func (p *Part) HeaderAs(name string, kind HeaderKind, offset ...int) Header {
	if p == nil || p.isUU {
		return nil
	}
	off := 0
	if len(offset) > 0 {
		off = offset[0]
	}
	if off < 0 {
		return nil
	}
	norm := NormalizeHeaderName(name)
	seen := 0
	for i := range p.headers {
		if p.headers[i].norm == norm {
			if seen == off {
				return parseHeaderWithLimits(p.headers[i].name, p.headers[i].raw, kind, p.limits, p.budget)
			}
			seen++
		}
	}
	return nil
}

// AddressHeader returns the header named name parsed as an [*AddressHeader], or nil.
func (p *Part) AddressHeader(name string, offset ...int) *AddressHeader {
	h := p.Header(name, offset...)
	if ah, ok := h.(*AddressHeader); ok {
		return ah
	}
	if h != nil {
		if ah, ok := p.HeaderAs(name, HeaderKindAddress, offset...).(*AddressHeader); ok {
			return ah
		}
	}
	return nil
}

// DateHeader returns the header named name parsed as a [*DateHeader], or nil.
func (p *Part) DateHeader(name string, offset ...int) *DateHeader {
	h := p.Header(name, offset...)
	if dh, ok := h.(*DateHeader); ok {
		return dh
	}
	if h != nil {
		if dh, ok := p.HeaderAs(name, HeaderKindDate, offset...).(*DateHeader); ok {
			return dh
		}
	}
	return nil
}

// ParameterHeader returns the header named name parsed as a [*ParameterHeader], or nil.
func (p *Part) ParameterHeader(name string, offset ...int) *ParameterHeader {
	h := p.Header(name, offset...)
	if ph, ok := h.(*ParameterHeader); ok {
		return ph
	}
	if h != nil {
		if ph, ok := p.HeaderAs(name, HeaderKindParameter, offset...).(*ParameterHeader); ok {
			return ph
		}
	}
	return nil
}

// IDHeader returns the header named name parsed as an [*IDHeader], or nil.
func (p *Part) IDHeader(name string, offset ...int) *IDHeader {
	h := p.Header(name, offset...)
	if ih, ok := h.(*IDHeader); ok {
		return ih
	}
	if h != nil {
		if ih, ok := p.HeaderAs(name, HeaderKindID, offset...).(*IDHeader); ok {
			return ih
		}
	}
	return nil
}

// ReceivedHeader returns the header named name (typically "Received") parsed as
// a [*ReceivedHeader], or nil.
func (p *Part) ReceivedHeader(offset ...int) *ReceivedHeader {
	h := p.Header(HeaderReceived, offset...)
	if rh, ok := h.(*ReceivedHeader); ok {
		return rh
	}
	return nil
}

// AllHeaders returns every parsed [Header] on this part in order
// (PHP equivalent: IMimePart::getAllHeaders).
func (p *Part) AllHeaders() []Header {
	if p == nil || p.isUU {
		return nil
	}
	out := make([]Header, len(p.headers))
	for i := range p.headers {
		if p.headers[i].parsed == nil {
			p.headers[i].parsed = parseHeaderWithLimits(
				p.headers[i].name,
				p.headers[i].raw,
				HeaderKindForName(p.headers[i].name),
				p.limits,
				p.budget,
			)
		}
		out[i] = p.headers[i].parsed
	}
	return out
}

// AllHeadersByName returns all parsed headers matching name in order
// (PHP equivalent: IMimePart::getAllHeadersByName).
func (p *Part) AllHeadersByName(name string) []Header {
	if p == nil || p.isUU {
		return nil
	}
	norm := NormalizeHeaderName(name)
	var out []Header
	for i := range p.headers {
		if p.headers[i].norm == norm {
			if p.headers[i].parsed == nil {
				p.headers[i].parsed = parseHeaderWithLimits(
					p.headers[i].name,
					p.headers[i].raw,
					HeaderKindForName(p.headers[i].name),
					p.limits,
					p.budget,
				)
			}
			out = append(out, p.headers[i].parsed)
		}
	}
	return out
}

// RawHeaders returns all raw header name/value pairs in order
// (PHP equivalent: IMimePart::getRawHeaders).
func (p *Part) RawHeaders() []RawHeader {
	if p == nil || p.isUU {
		return nil
	}
	out := make([]RawHeader, len(p.headers))
	for i, e := range p.headers {
		out[i] = RawHeader{Name: e.name, Value: e.raw}
	}
	return out
}

// HeaderValue returns the primary parsed string value of header name, or
// defaultValue if absent or empty (PHP equivalent: IMimePart::getHeaderValue).
func (p *Part) HeaderValue(name string, defaultValue ...string) string {
	def := ""
	if len(defaultValue) > 0 {
		def = defaultValue[0]
	}
	h := p.Header(name)
	if h != nil {
		if v := h.Value(); v != "" {
			return v
		}
	}
	return def
}

// HeaderParameter returns parameter param of parameterized header name, or
// defaultValue if absent (PHP equivalent: IMimePart::getHeaderParameter).
func (p *Part) HeaderParameter(header, param string, defaultValue ...string) string {
	def := ""
	if len(defaultValue) > 0 {
		def = defaultValue[0]
	}
	h := p.Header(header)
	if ph, ok := h.(*ParameterHeader); ok {
		return ph.ValueFor(param, def)
	}
	if rh, ok := h.(*ReceivedHeader); ok {
		return rh.ValueFor(param, def)
	}
	return def
}

// SetRawHeader sets or overwrites the header with name at optional 0-based
// offset (default 0). If no header exists at that offset, a new one is appended
// (PHP equivalent: IMimePart::setRawHeader).
//
// This is a trusted-wire PHP-parity API: it writes name and value verbatim when
// re-serializing. When populating headers from untrusted input, use
// [Part.SetHeaderChecked] instead.
func (p *Part) SetRawHeader(name, value string, offset ...int) *Part {
	if p == nil {
		return nil
	}
	off := 0
	if len(offset) > 0 {
		off = offset[0]
	}
	norm := NormalizeHeaderName(name)
	seen := 0
	for i := range p.headers {
		if p.headers[i].norm == norm {
			if seen == off {
				p.headers[i] = headerEntry{name: name, raw: value, norm: norm}
				p.markModified()
				return p
			}
			seen++
		}
	}
	p.headers = append(p.headers, headerEntry{name: name, raw: value, norm: norm})
	p.markModified()
	return p
}

// AddRawHeader appends a new header with name and raw value regardless of
// existing headers with the same name (PHP equivalent: IMimePart::addRawHeader).
//
// This is a trusted-wire PHP-parity API. When adding headers from untrusted
// input, use [Part.AddHeaderChecked] instead.
func (p *Part) AddRawHeader(name, value string) *Part {
	if p == nil {
		return nil
	}
	p.headers = append(p.headers, headerEntry{
		name: name,
		raw:  value,
		norm: NormalizeHeaderName(name),
	})
	p.markModified()
	return p
}

// ValidateHeader validates an RFC 5322 header field name and raw value against
// header injection: field names must consist of visible US-ASCII characters
// (0x21..0x7E) excluding ':', and values must not contain NUL bytes or bare CR/LF
// line breaks (only legal RFC 5322 header folding: CRLF followed by SP or HTAB).
func ValidateHeader(name, value string) error {
	if name == "" {
		return fmt.Errorf("%w: empty header name", ErrInvalidHeader)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x21 || c > 0x7e || c == ':' {
			return fmt.Errorf("%w: illegal character in header name %q", ErrInvalidHeader, name)
		}
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == 0 {
			return fmt.Errorf("%w: NUL byte in header value", ErrInvalidHeader)
		}
		if c == '\r' {
			// Must be followed by \n and then SP or HTAB (RFC 5322 folding).
			if i+2 >= len(value) || value[i+1] != '\n' || (value[i+2] != ' ' && value[i+2] != '\t') {
				return fmt.Errorf("%w: illegal line break in header value", ErrInvalidHeader)
			}
			i++ // skip '\n'; loop increments past it
			continue
		}
		if c == '\n' {
			return fmt.Errorf("%w: bare LF in header value", ErrInvalidHeader)
		}
	}
	return nil
}

// SetHeaderChecked validates name and value with [ValidateHeader] before
// setting the header at optional 0-based offset.
func (p *Part) SetHeaderChecked(name, value string, offset ...int) error {
	if p == nil {
		return ErrPartNotFound
	}
	if err := ValidateHeader(name, value); err != nil {
		return err
	}
	p.SetRawHeader(name, value, offset...)
	return nil
}

// AddHeaderChecked validates name and value with [ValidateHeader] before
// appending the header.
func (p *Part) AddHeaderChecked(name, value string) error {
	if p == nil {
		return ErrPartNotFound
	}
	if err := ValidateHeader(name, value); err != nil {
		return err
	}
	p.AddRawHeader(name, value)
	return nil
}

func (p *Part) parseEntry(i int) Header {
	if p.headers[i].parsed == nil {
		p.headers[i].parsed = parseHeaderWithLimits(
			p.headers[i].name,
			p.headers[i].raw,
			HeaderKindForName(p.headers[i].name),
			p.limits,
			p.budget,
		)
	}
	return p.headers[i].parsed
}

// asciiEqualFold reports whether a and b are equal under strict ASCII
// case-folding (A-Z <-> a-z only; no Unicode case-folding such as 'ſ' or 'K').
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca == cb {
			continue
		}
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// ExactHeaders returns all parsed headers whose wire field name matches name
// using exact ASCII case-insensitive comparison (without stripping punctuation
// such as hyphens or underscores).
func (p *Part) ExactHeaders(name string) []Header {
	if p == nil || p.isUU {
		return nil
	}
	var out []Header
	for i := range p.headers {
		if asciiEqualFold(p.headers[i].name, name) {
			out = append(out, p.parseEntry(i))
		}
	}
	return out
}

// ExactHeader returns the first header whose wire field name matches name using
// exact ASCII case-insensitive comparison, or nil if none exists.
func (p *Part) ExactHeader(name string) Header {
	if p == nil || p.isUU {
		return nil
	}
	for i := range p.headers {
		if asciiEqualFold(p.headers[i].name, name) {
			return p.parseEntry(i)
		}
	}
	return nil
}

// IsIncomplete reports whether this part or any descendant hit a resource limit
// during parsing (depth, part count, header count, header size, physical header
// line length truncation, or header tokens). Pending lazy headers are evaluated
// before certifying completeness. Untouched raw wire bytes of an incomplete
// message may contain unparsed headers or parts.
func (p *Part) IsIncomplete() bool {
	if p == nil {
		return false
	}
	for _, part := range p.AllParts(nil) {
		if part.headerLineTruncated {
			return true
		}
		// Evaluate lazy headers so token-limit errors are never missed.
		_ = part.AllHeaders()
	}
	for _, pe := range p.AllErrors(LevelError) {
		switch pe.Err {
		case ErrMaxDepthExceeded,
			ErrMaxPartsExceeded,
			ErrMaxHeadersExceeded,
			ErrMaxHeaderSizeExceeded,
			ErrMaxHeaderTokensExceeded:
			return true
		}
	}
	return false
}

var structuralHeaderCanonical = map[string]string{
	"contenttype":             HeaderContentType,
	"contenttransferencoding": HeaderContentTransferEncoding,
	"contentdisposition":      HeaderContentDisposition,
	"mimeversion":             HeaderMIMEVersion,
}

// HasAmbiguousStructuralHeaders reports whether this part or any descendant
// contains duplicate or punctuation-mangled structural MIME headers
// (Content-Type, Content-Transfer-Encoding, Content-Disposition, MIME-Version).
func (p *Part) HasAmbiguousStructuralHeaders() bool {
	if p == nil {
		return false
	}
	for _, part := range p.AllParts(nil) {
		seen := make(map[string]int, 4)
		for _, e := range part.headers {
			canonical, ok := structuralHeaderCanonical[e.norm]
			if !ok {
				continue
			}
			// Reject punctuation-mangled structural names such as Content_Type or Content--Type
			// using strict ASCII case comparison.
			if !asciiEqualFold(e.name, canonical) {
				return true
			}
			seen[e.norm]++
			if seen[e.norm] > 1 {
				return true
			}
		}
	}
	return false
}

// ValidateForForwarding checks whether this message or part tree was parsed
// completely and unambiguously so that forwarding its original wire bytes
// matches the inspected MIME structure. It returns [ErrIncompleteParse] if any
// parse limit was hit or [ErrAmbiguousHeaders] if duplicate or mangled
// structural headers are present.
func (p *Part) ValidateForForwarding() error {
	if p == nil {
		return nil
	}
	if p.IsIncomplete() {
		return ErrIncompleteParse
	}
	if p.HasAmbiguousStructuralHeaders() {
		return ErrAmbiguousHeaders
	}
	return nil
}

// RemoveHeader removes all headers matching name
// (PHP equivalent: IMimePart::removeHeader).
func (p *Part) RemoveHeader(name string) *Part {
	if p == nil {
		return nil
	}
	norm := NormalizeHeaderName(name)
	kept := p.headers[:0]
	removed := false
	for _, e := range p.headers {
		if e.norm == norm {
			removed = true
			continue
		}
		kept = append(kept, e)
	}
	if removed {
		p.headers = kept
		p.markModified()
	}
	return p
}

// RemoveSingleHeader removes the single header matching name at optional
// 0-based offset (default 0) (PHP equivalent: IMimePart::removeSingleHeader).
func (p *Part) RemoveSingleHeader(name string, offset ...int) *Part {
	if p == nil {
		return nil
	}
	off := 0
	if len(offset) > 0 {
		off = offset[0]
	}
	norm := NormalizeHeaderName(name)
	seen := 0
	for i := range p.headers {
		if p.headers[i].norm == norm {
			if seen == off {
				p.headers = slices.Delete(p.headers, i, i+1)
				p.markModified()
				return p
			}
			seen++
		}
	}
	return p
}

// ---------------------------------------------------------------------------
// Content reading & decoding
// ---------------------------------------------------------------------------

// BinaryContent decodes this part's Content-Transfer-Encoding without charset
// conversion and enforces MaxDecodedBytes
// (PHP equivalent: IMessagePart::getBinaryContentStream).
func (p *Part) BinaryContent() ([]byte, error) {
	if p == nil || !p.hasContent {
		return nil, ErrNoContent
	}
	maxBytes := p.limits.MaxDecodedBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecodedBytes
	}
	if p.ignoreTransferEncoding || p.reencodeOnly {
		if int64(len(p.rawContentBytes)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		out := make([]byte, len(p.rawContentBytes))
		copy(out, p.rawContentBytes)
		return out, nil
	}
	return decodeTransferEncoding(p.rawContentBytes, p.ContentTransferEncoding(), maxBytes)
}

// BinaryContentReader returns an [io.Reader] over this part's transfer-decoded
// binary content without charset conversion.
func (p *Part) BinaryContentReader() (io.Reader, error) {
	b, err := p.BinaryContent()
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}

// Content decodes this part's transfer encoding and converts text content to
// UTF-8 (PHP equivalent: IMessagePart::getContent()).
func (p *Part) Content() (string, error) {
	return p.ContentWithCharset(DefaultCharset)
}

// ContentWithCharset decodes this part's transfer encoding and converts text
// content to targetCharset (PHP equivalent: IMessagePart::getContent($charset)).
func (p *Part) ContentWithCharset(targetCharset string) (string, error) {
	b, err := p.contentBytes(targetCharset)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ContentReader returns an [io.Reader] over this part's decoded and
// charset-converted content (PHP equivalent: IMessagePart::getContentStream).
func (p *Part) ContentReader(targetCharset ...string) (io.Reader, error) {
	cs := DefaultCharset
	if len(targetCharset) > 0 && targetCharset[0] != "" {
		cs = targetCharset[0]
	}
	b, err := p.contentBytes(cs)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}

func (p *Part) contentBytes(targetCharset string) ([]byte, error) {
	decoded, err := p.BinaryContent()
	if err != nil {
		return nil, err
	}
	srcCharset := p.charsetOverride
	if srcCharset == "" {
		srcCharset = p.Charset()
	}
	if srcCharset == "" || targetCharset == "" {
		return decoded, nil
	}
	maxBytes := p.limits.MaxDecodedBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecodedBytes
	}
	converted, err := ConvertCharset(decoded, srcCharset, targetCharset, maxBytes)
	if err != nil {
		if p.limits.StrictCharset || err == ErrDecodedSizeLimit {
			return nil, err
		}
		p.errs.addError("Part", fmt.Sprintf("Unsupported character set found: %s", srcCharset), LevelError, err)
		return decoded, nil
	}
	return converted, nil
}

// SaveContent writes this part's transfer-decoded binary content to w without
// charset conversion (PHP equivalent: IMessagePart::saveContent($stream)).
func (p *Part) SaveContent(w io.Writer) error {
	b, err := p.BinaryContent()
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// SaveContentToFile writes this part's transfer-decoded binary content to path
// (PHP equivalent: IMessagePart::saveContent($filePath)). Rejects empty paths
// or paths containing NUL bytes.
func (p *Part) SaveContentToFile(path string) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return ErrInvalidFilename
	}
	b, err := p.BinaryContent()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// ---------------------------------------------------------------------------
// Tree traversal & PartFilters
// ---------------------------------------------------------------------------

func (p *Part) collectAll(out *[]*Part) {
	if p == nil {
		return
	}
	*out = append(*out, p)
	for _, ch := range p.children {
		ch.collectAll(out)
	}
}

// AllParts returns this part and all descendant parts in pre-order (self-first),
// optionally filtered by filter (PHP equivalent: IMultiPart::getAllParts).
func (p *Part) AllParts(filter PartFilter) []*Part {
	if p == nil {
		return nil
	}
	var all []*Part
	p.collectAll(&all)
	if filter == nil {
		return all
	}
	out := make([]*Part, 0, len(all))
	for _, item := range all {
		if filter(item) {
			out = append(out, item)
		}
	}
	return out
}

// Part returns the 0-based index-th part matching filter (or all parts if
// filter is nil) in self-first pre-order, or nil
// (PHP equivalent: IMultiPart::getPart).
func (p *Part) Part(index int, filter PartFilter) *Part {
	if index < 0 {
		return nil
	}
	parts := p.AllParts(filter)
	if index >= len(parts) {
		return nil
	}
	return parts[index]
}

// PartCount returns the count of parts matching filter (minimum 1 without
// filter) (PHP equivalent: IMultiPart::getPartCount).
func (p *Part) PartCount(filter PartFilter) int {
	return len(p.AllParts(filter))
}

// ChildParts returns direct children of this part, optionally filtered
// (PHP equivalent: IMultiPart::getChildParts).
func (p *Part) ChildParts(filter PartFilter) []*Part {
	if p == nil {
		return nil
	}
	if filter == nil {
		return slices.Clone(p.children)
	}
	var out []*Part
	for _, ch := range p.children {
		if filter(ch) {
			out = append(out, ch)
		}
	}
	return out
}

// Child returns the direct child at 0-based index matching filter, or nil
// (PHP equivalent: IMultiPart::getChild).
func (p *Part) Child(index int, filter PartFilter) *Part {
	if index < 0 {
		return nil
	}
	children := p.ChildParts(filter)
	if index >= len(children) {
		return nil
	}
	return children[index]
}

// ChildCount returns the count of direct children matching filter
// (PHP equivalent: IMultiPart::getChildCount).
func (p *Part) ChildCount(filter PartFilter) int {
	return len(p.ChildParts(filter))
}

// PartByMimeType returns the index-th part (default 0) with the given MIME type
// (PHP equivalent: IMultiPart::getPartByMimeType).
func (p *Part) PartByMimeType(mimeType string, index ...int) *Part {
	idx := 0
	if len(index) > 0 {
		idx = index[0]
	}
	return p.Part(idx, FilterContentType(mimeType))
}

// AllPartsByMimeType returns all parts matching mimeType
// (PHP equivalent: IMultiPart::getAllPartsByMimeType).
func (p *Part) AllPartsByMimeType(mimeType string) []*Part {
	return p.AllParts(FilterContentType(mimeType))
}

// CountOfPartsByMimeType returns the count of parts matching mimeType
// (PHP equivalent: IMultiPart::getCountOfPartsByMimeType).
func (p *Part) CountOfPartsByMimeType(mimeType string) int {
	return p.PartCount(FilterContentType(mimeType))
}

// PartByContentID returns the first part matching contentID (optional angle
// brackets stripped, case-insensitive) (PHP equivalent: IMultiPart::getPartByContentId).
func (p *Part) PartByContentID(contentID string) *Part {
	sanitized := strings.TrimSpace(contentID)
	sanitized = strings.TrimPrefix(sanitized, "<")
	sanitized = strings.TrimSuffix(sanitized, ">")
	sanitized = strings.TrimSpace(sanitized)
	return p.Part(0, func(part *Part) bool {
		cid := part.ContentID()
		return cid != "" && strings.EqualFold(cid, sanitized)
	})
}

// Errors returns non-fatal parse errors recorded directly on this part at or
// above minLevel (default LevelError) (PHP equivalent: IErrorBag::getErrors).
func (p *Part) Errors(minLevel ...ErrorLevel) []ParseError {
	if p == nil {
		return nil
	}
	lvl := LevelError
	if len(minLevel) > 0 {
		lvl = minLevel[0]
	}
	return p.errs.errorsAt(lvl)
}

// AllErrors returns all non-fatal parse errors from this part, its headers,
// and all descendant parts at or above minLevel (default LevelError)
// (PHP equivalent: IErrorBag::getAllErrors).
func (p *Part) AllErrors(minLevel ...ErrorLevel) []ParseError {
	if p == nil {
		return nil
	}
	lvl := LevelError
	if len(minLevel) > 0 {
		lvl = minLevel[0]
	}
	var out []ParseError
	out = append(out, p.errs.errorsAt(lvl)...)
	for i := range p.headers {
		if p.headers[i].parsed != nil {
			out = append(out, p.headers[i].parsed.Errors(lvl)...)
		}
	}
	for _, ch := range p.children {
		out = append(out, ch.AllErrors(lvl)...)
	}
	return out
}

// HasErrors reports whether this part has any errors at or above minLevel
// (PHP equivalent: IErrorBag::hasErrors).
func (p *Part) HasErrors(minLevel ...ErrorLevel) bool {
	return len(p.Errors(minLevel...)) > 0
}

// HasAnyErrors reports whether this part, its headers, or any descendants have
// errors at or above minLevel (PHP equivalent: IErrorBag::hasAnyErrors).
func (p *Part) HasAnyErrors(minLevel ...ErrorLevel) bool {
	return len(p.AllErrors(minLevel...)) > 0
}

// ---------------------------------------------------------------------------
// Built-in PartFilters (matching ZBateson\MailMimeParser\Message\PartFilter)
// ---------------------------------------------------------------------------

func isWithinAttachedMultipart(part *Part) bool {
	for parent := part.Parent(); parent != nil; parent = parent.Parent() {
		if parent.IsMultiPart() && strings.EqualFold(parent.ContentDisposition(), "attachment") {
			return true
		}
	}
	return false
}

// FilterAttachment matches attachment parts following zbateson/mail-mime-parser's
// PartFilter::fromAttachmentFilter rules.
func FilterAttachment() PartFilter {
	return func(part *Part) bool {
		if part == nil || isWithinAttachedMultipart(part) {
			return false
		}
		ct := part.ContentType()
		disp := part.ContentDisposition()
		if (ct == "text/plain" || ct == "text/html") && strings.EqualFold(disp, "inline") {
			return false
		}
		if part.isUU {
			return true
		}
		if part.IsMultiPart() {
			return strings.EqualFold(disp, "attachment")
		}
		return !part.IsSignaturePart()
	}
}

// FilterContentType matches parts whose ContentType equals mimeType
// case-insensitively (PHP equivalent: PartFilter::fromContentType).
func FilterContentType(mimeType string) PartFilter {
	return func(part *Part) bool {
		return part != nil && strings.EqualFold(part.ContentType(), mimeType)
	}
}

// FilterInlineContentType matches parts with mimeType whose disposition is not
// "attachment" and that are not nested under an attached multipart
// (PHP equivalent: PartFilter::fromInlineContentType).
func FilterInlineContentType(mimeType string) PartFilter {
	return func(part *Part) bool {
		if part == nil || isWithinAttachedMultipart(part) {
			return false
		}
		return strings.EqualFold(part.ContentType(), mimeType) &&
			!strings.EqualFold(part.ContentDisposition(), "attachment")
	}
}

// FilterDisposition matches parts with the given Content-Disposition
// (PHP equivalent: PartFilter::fromDisposition).
func FilterDisposition(disposition string, includeMultipart, includeSigned bool) PartFilter {
	return func(part *Part) bool {
		if part == nil {
			return false
		}
		if !part.isUU {
			if (!includeMultipart && part.IsMultiPart()) || (!includeSigned && part.IsSignaturePart()) {
				return false
			}
		}
		return strings.EqualFold(part.ContentDisposition(), disposition)
	}
}

// FilterHeaderValue matches MIME parts that have header name equal to value
// case-insensitively (PHP equivalent: PartFilter::fromHeaderValue).
func FilterHeaderValue(name, value string, excludeSignedParts ...bool) PartFilter {
	excludeSigned := true
	if len(excludeSignedParts) > 0 {
		excludeSigned = excludeSignedParts[0]
	}
	return func(part *Part) bool {
		if part == nil || part.isUU {
			return false
		}
		if excludeSigned && part.IsSignaturePart() {
			return false
		}
		return strings.EqualFold(part.HeaderValue(name), value)
	}
}
