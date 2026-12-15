// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ---------------------------------------------------------------------------
// Part content and tree mutation methods
// ---------------------------------------------------------------------------

// SetContent sets the part's content from raw bytes (in contentCharset,
// defaulting to UTF-8). Subsequent reads assume the content is already decoded
// (PHP equivalent: IMessagePart::setContent).
func (p *Part) SetContent(data []byte, contentCharset ...string) *Part {
	if p == nil {
		return nil
	}
	cs := DefaultCharset
	if len(contentCharset) > 0 && contentCharset[0] != "" {
		cs = contentCharset[0]
	}
	curCS := p.charsetOverride
	if curCS == "" {
		curCS = p.Charset()
	}
	if curCS != "" && !strings.EqualFold(cs, curCS) {
		p.charsetOverride = cs
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	p.rawContentBytes = cp
	p.hasContent = true
	p.ignoreTransferEncoding = true
	p.reencodeOnly = false
	p.markModified()
	return p
}

// SetContentString sets the part's content from string s.
func (p *Part) SetContentString(s string, contentCharset ...string) *Part {
	return p.SetContent([]byte(s), contentCharset...)
}

// SetContentReader reads up to MaxDecodedBytes from r and sets it as this
// part's content (PHP equivalent: IMessagePart::attachContentStream).
func (p *Part) SetContentReader(r io.Reader, contentCharset ...string) error {
	if p == nil {
		return ErrPartNotFound
	}
	maxBytes := p.limits.MaxDecodedBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecodedBytes
	}
	data, err := readAllBounded(r, maxBytes)
	if err != nil {
		return err
	}
	p.SetContent(data, contentCharset...)
	return nil
}

// DetachContent removes this part's content body
// (PHP equivalent: IMessagePart::detachContentStream).
func (p *Part) DetachContent() *Part {
	if p == nil {
		return nil
	}
	p.hasContent = false
	p.rawContentBytes = nil
	p.ignoreTransferEncoding = false
	p.reencodeOnly = false
	p.markModified()
	return p
}

// AddChild registers child as a child of this part, optionally at 0-based
// position (appending if omitted or out of range)
// (PHP equivalent: IMultiPart::addChild).
func (p *Part) AddChild(child *Part, position ...int) *Part {
	if p == nil || child == nil || child == p {
		return p
	}
	// Prevent cycles: do not attach an ancestor as a descendant.
	for anc := p; anc != nil; anc = anc.parent {
		if anc == child {
			return p
		}
	}
	if child.parent != nil && child.parent != p {
		child.parent.RemovePart(child)
	}
	child.parent = p
	if child.limits.MaxDecodedBytes == 0 {
		child.limits = p.limits
	}
	if len(position) > 0 && position[0] >= 0 && position[0] <= len(p.children) {
		p.children = slices.Insert(p.children, position[0], child)
	} else {
		p.children = append(p.children, child)
	}
	p.markModified()
	return p
}

// RemovePart removes target from its parent (even if target is a deeper
// descendant of p) (PHP equivalent: IMultiPart::removePart).
func (p *Part) RemovePart(target *Part) *Part {
	if p == nil || target == nil {
		return p
	}
	parent := target.parent
	if parent != nil && parent != p {
		parent.RemovePart(target)
		return p
	}
	for i, ch := range p.children {
		if ch == target {
			p.children = slices.Delete(p.children, i, i+1)
			target.parent = nil
			p.markModified()
			return p
		}
	}
	return p
}

// RemoveAllParts removes all descendant parts matching filter (or all
// descendants when filter is nil) and returns the count removed. Never removes
// p itself (PHP equivalent: IMultiPart::removeAllParts).
func (p *Part) RemoveAllParts(filter PartFilter) int {
	if p == nil {
		return 0
	}
	parts := p.AllParts(filter)
	removed := 0
	for _, part := range parts {
		if part == p {
			continue
		}
		if part.parent != nil {
			part.parent.RemovePart(part)
			removed++
		}
	}
	return removed
}

// ---------------------------------------------------------------------------
// Message editing methods (MultipartHelper, GenericHelper, PrivacyHelper)
// ---------------------------------------------------------------------------

// SetTextPart sets or creates the inline text/plain part of the message with
// UTF-8 content, declaring contentTypeCharset (default "UTF-8") in the part's
// Content-Type header (PHP equivalent: IMessage::setTextPart).
func (m *Message) SetTextPart(content string, contentTypeCharset ...string) *Message {
	cs := DefaultCharset
	if len(contentTypeCharset) > 0 && contentTypeCharset[0] != "" {
		cs = contentTypeCharset[0]
	}
	m.setContentPartForMimeType("text/plain", []byte(content), cs)
	return m
}

// SetHTMLPart sets or creates the inline text/html part of the message with
// UTF-8 content, declaring contentTypeCharset (default "UTF-8") in the part's
// Content-Type header (PHP equivalent: IMessage::setHtmlPart).
func (m *Message) SetHTMLPart(content string, contentTypeCharset ...string) *Message {
	cs := DefaultCharset
	if len(contentTypeCharset) > 0 && contentTypeCharset[0] != "" {
		cs = contentTypeCharset[0]
	}
	m.setContentPartForMimeType("text/html", []byte(content), cs)
	return m
}

// RemoveTextPart removes the inline text/plain part at optional 0-based index
// (default 0) (PHP equivalent: IMessage::removeTextPart).
func (m *Message) RemoveTextPart(index ...int) *Message {
	idx := 0
	if len(index) > 0 {
		idx = index[0]
	}
	m.removePartByMimeType("text/plain", idx)
	return m
}

// RemoveAllTextParts removes all inline text/plain parts. When
// moveRelatedPartsBelowMessage is true (default), non-text siblings inside a
// multipart/related alternative are preserved below the root message
// (PHP equivalent: IMessage::removeAllTextParts).
func (m *Message) RemoveAllTextParts(moveRelatedPartsBelowMessage ...bool) *Message {
	keep := true
	if len(moveRelatedPartsBelowMessage) > 0 {
		keep = moveRelatedPartsBelowMessage[0]
	}
	m.removeAllContentPartsByMimeType("text/plain", keep)
	return m
}

// RemoveHTMLPart removes the inline text/html part at optional 0-based index
// (default 0) (PHP equivalent: IMessage::removeHtmlPart).
func (m *Message) RemoveHTMLPart(index ...int) *Message {
	idx := 0
	if len(index) > 0 {
		idx = index[0]
	}
	m.removePartByMimeType("text/html", idx)
	return m
}

// RemoveAllHTMLParts removes all inline text/html parts. When
// moveRelatedPartsBelowMessage is true (default), non-HTML siblings inside a
// multipart/related alternative are preserved below the root message
// (PHP equivalent: IMessage::removeAllHtmlParts).
func (m *Message) RemoveAllHTMLParts(moveRelatedPartsBelowMessage ...bool) *Message {
	keep := true
	if len(moveRelatedPartsBelowMessage) > 0 {
		keep = moveRelatedPartsBelowMessage[0]
	}
	m.removeAllContentPartsByMimeType("text/html", keep)
	return m
}

// AttachmentOptions configures an attachment added with [Message.AddAttachmentPart].
type AttachmentOptions struct {
	// Filename is the declared attachment filename (auto-generated if empty).
	Filename string
	// Disposition is "attachment" (default) or "inline".
	Disposition string
	// Encoding is the Content-Transfer-Encoding ("base64" by default for MIME messages).
	Encoding string
}

// AddAttachmentPart attaches raw data with mimeType and optional parameters
// (PHP equivalent: IMessage::addAttachmentPart).
func (m *Message) AddAttachmentPart(data []byte, mimeType string, opts ...AttachmentOptions) *Part {
	var opt AttachmentOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	disp := "attachment"
	if strings.EqualFold(opt.Disposition, "inline") {
		disp = "inline"
	}
	enc := opt.Encoding
	if enc == "" {
		enc = "base64"
	}
	filename := opt.Filename
	if filename == "" {
		filename = "file" + randomHex(8)
	}
	safeName := sanitizeHeaderParamValue(filename)
	safeMime := sanitizeHeaderToken(mimeType)
	safeEnc := sanitizeHeaderToken(enc)

	var part *Part
	if m.IsMIME() {
		part = NewPart()
		part.limits = m.limits
		part.SetRawHeader(HeaderContentTransferEncoding, safeEnc)
		if !strings.EqualFold(m.ContentType(), "multipart/mixed") {
			m.setMessageAsMixed()
		}
		part.SetRawHeader(HeaderContentType, fmt.Sprintf("%s;\r\n\tname=\"%s\"", safeMime, safeName))
		part.SetRawHeader(HeaderContentDisposition, fmt.Sprintf("%s;\r\n\tfilename=\"%s\"", disp, safeName))
	} else {
		part = NewUUEncodedPart(666, safeName)
		part.limits = m.limits
	}
	part.SetContent(data)
	m.AddChild(part)
	return part
}

// AddAttachmentPartFromReader reads bounded bytes from r and attaches them.
func (m *Message) AddAttachmentPartFromReader(r io.Reader, mimeType string, opts ...AttachmentOptions) (*Part, error) {
	maxBytes := m.limits.MaxDecodedBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecodedBytes
	}
	data, err := readAllBounded(r, maxBytes)
	if err != nil {
		return nil, err
	}
	return m.AddAttachmentPart(data, mimeType, opts...), nil
}

// AddAttachmentPartFromFile reads filePath (bounded by MaxDecodedBytes) and
// attaches it, defaulting Filename to the file's basename
// (PHP equivalent: IMessage::addAttachmentPartFromFile).
func (m *Message) AddAttachmentPartFromFile(filePath, mimeType string, opts ...AttachmentOptions) (*Part, error) {
	if filePath == "" || strings.ContainsRune(filePath, 0) {
		return nil, ErrInvalidFilename
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var opt AttachmentOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Filename == "" {
		opt.Filename = filepath.Base(filePath)
	}
	return m.AddAttachmentPartFromReader(f, mimeType, opt)
}

// RemoveAttachmentPart removes the attachment at 0-based index
// (PHP equivalent: IMessage::removeAttachmentPart).
func (m *Message) RemoveAttachmentPart(index int) *Message {
	att := m.AttachmentPart(index)
	if att != nil {
		m.RemovePart(att)
	}
	return m
}

// SetAsMultipartSigned converts the message into a multipart/signed message
// with micalg and protocol, moves existing body/children under the first child,
// replaces 8bit encodings with quoted-printable/base64, and adds an empty
// signature part (PHP equivalent: IMessage::setAsMultipartSigned).
func (m *Message) SetAsMultipartSigned(micalg, protocol string) *Message {
	if !strings.EqualFold(m.ContentType(), "multipart/signed") {
		m.enforceMime()
		bodyPart := NewPart()
		bodyPart.limits = m.limits
		movePartContentAndChildren(m.Part, bodyPart)
		m.AddChild(bodyPart)
		boundary := generateUniqueBoundary("multipart/signed")
		safeMic := sanitizeHeaderParamValue(micalg)
		safeProto := sanitizeHeaderParamValue(protocol)
		m.SetRawHeader(
			HeaderContentType,
			fmt.Sprintf("multipart/signed;\r\n\tboundary=\"%s\";\r\n\tmicalg=\"%s\"; protocol=\"%s\"", boundary, safeMic, safeProto),
		)
	}
	m.overwrite8bitContentEncoding()
	m.SetSignature("Empty")
	return m
}

// SetSignature sets the body of the signature part of a multipart/signed
// message, creating the part if needed (PHP equivalent: IMessage::setSignature).
func (m *Message) SetSignature(body string) *Message {
	sigPart := m.SignaturePart()
	if sigPart == nil {
		sigPart = NewPart()
		sigPart.limits = m.limits
		m.AddChild(sigPart)
	}
	proto := m.HeaderParameter(HeaderContentType, "protocol")
	if proto != "" {
		sigPart.SetRawHeader(HeaderContentType, sanitizeHeaderToken(proto))
	}
	sigPart.SetContentString(body)
	return m
}

// ---------------------------------------------------------------------------
// Internal helpers matching MultipartHelper / GenericHelper / PrivacyHelper
// ---------------------------------------------------------------------------

func generateUniqueBoundary(mimeType string) string {
	var prefix strings.Builder
	lower := strings.ToLower(mimeType)
	if strings.HasPrefix(lower, "multipart/") {
		sub := lower[len("multipart/"):]
		for i := 0; i < len(sub) && prefix.Len() < 3; i++ {
			c := sub[i]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
				if c >= 'a' && c <= 'z' {
					c -= 'a' - 'A'
				}
				prefix.WriteByte(c)
			}
		}
	}
	if prefix.Len() > 0 {
		return "----=MMP-" + prefix.String() + "-" + randomHex(16)
	}
	return "----=MMP-" + randomHex(16)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sanitizeHeaderParamValue(s string) string {
	s = stripControlChars(s)
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

func sanitizeHeaderToken(s string) string {
	return strings.TrimSpace(stripControlChars(s))
}

func isMimeContentField(name string, except ...string) bool {
	if len(name) < len("content") || !strings.EqualFold(name[:len("content")], "content") {
		return false
	}
	norm := NormalizeHeaderName(name)
	if norm == "contentreturn" || norm == "contentidentifier" {
		return false
	}
	for _, ex := range except {
		if norm == ex {
			return false
		}
	}
	return true
}

func copyHeader(from, to *Part, name, def string) {
	h := from.Header(name)
	val := def
	if h != nil {
		val = h.RawValue()
	}
	if val != "" {
		to.SetRawHeader(name, stripControlChars(val))
	}
}

func removeContentHeadersAndContent(p *Part) {
	var toRemove []string
	for _, e := range p.headers {
		if isMimeContentField(e.name) {
			toRemove = append(toRemove, e.name)
		}
	}
	for _, name := range toRemove {
		p.RemoveHeader(name)
	}
	p.DetachContent()
}

func copyContentHeadersAndContent(from, to *Part, move bool) {
	copyHeader(from, to, HeaderContentType, "text/plain; charset=utf-8")
	if from.Header(HeaderContentType) == nil && from.ignoreTransferEncoding {
		copyHeader(from, to, HeaderContentTransferEncoding, "quoted-printable")
	} else {
		copyHeader(from, to, HeaderContentTransferEncoding, "")
	}
	for _, e := range from.headers {
		if isMimeContentField(e.name, "contenttype", "contenttransferencoding") {
			copyHeader(from, to, e.name, "")
		}
	}
	if from.HasContent() {
		// Preserve wire/content representation directly during structural tree
		// moves so editing never silently drops content if MaxDecodedBytes or
		// charset conversion would reject decoding.
		cp := make([]byte, len(from.rawContentBytes))
		copy(cp, from.rawContentBytes)
		to.rawContentBytes = cp
		to.hasContent = true
		to.ignoreTransferEncoding = from.ignoreTransferEncoding
		to.reencodeOnly = from.reencodeOnly
		to.charsetOverride = from.charsetOverride
		to.markModified()
	}
	if move {
		removeContentHeadersAndContent(from)
	}
}

func createNewContentPartFrom(p *Part) *Part {
	np := NewPart()
	np.limits = p.limits
	copyContentHeadersAndContent(p, np, true)
	return np
}

func movePartContentAndChildren(from, to *Part) {
	copyContentHeadersAndContent(from, to, true)
	children := slices.Clone(from.children)
	for _, ch := range children {
		from.RemovePart(ch)
		to.AddChild(ch)
	}
}

func (m *Message) setMimeHeaderBoundaryOnPart(p *Part, mimeType string) {
	safeMime := sanitizeHeaderToken(mimeType)
	p.SetRawHeader(
		HeaderContentType,
		fmt.Sprintf("%s;\r\n\tboundary=\"%s\"", safeMime, generateUniqueBoundary(safeMime)),
	)
}

func (m *Message) setMessageAsMixed() {
	if m.HasContent() {
		cp := createNewContentPartFrom(m.Part)
		m.AddChild(cp, 0)
	}
	m.setMimeHeaderBoundaryOnPart(m.Part, "multipart/mixed")
	for _, att := range m.AllAttachmentParts() {
		att.markModified()
	}
}

func (m *Message) setMessageAsAlternative() {
	if m.HasContent() {
		cp := createNewContentPartFrom(m.Part)
		m.AddChild(cp, 0)
	}
	m.setMimeHeaderBoundaryOnPart(m.Part, "multipart/alternative")
}

func (m *Message) enforceMime() {
	if !m.IsMIME() {
		if m.AttachmentCount() > 0 {
			m.setMessageAsMixed()
		} else {
			m.SetRawHeader(HeaderContentType, "text/plain;\r\n\tcharset=\"iso-8859-1\"")
		}
		m.SetRawHeader(HeaderMIMEVersion, "1.0")
	}
}

func (m *Message) createMultipartRelatedPartForInlineChildrenOf(parent *Part) *Part {
	rel := NewPart()
	rel.limits = m.limits
	m.setMimeHeaderBoundaryOnPart(rel, "multipart/related")
	inlineChildren := parent.ChildParts(FilterDisposition("inline", false, false))
	for _, ch := range inlineChildren {
		parent.RemovePart(ch)
		rel.AddChild(ch)
	}
	parent.AddChild(rel, 0)
	return rel
}

func (m *Message) findOtherContentPartFor(mimeType string) *Part {
	other := "text/plain"
	if mimeType == "text/plain" {
		other = "text/html"
	}
	altPart := m.Part.Part(0, FilterInlineContentType(other))
	if altPart != nil && altPart.Parent() != nil && altPart.Parent().IsMultiPart() {
		altParent := altPart.Parent()
		if altParent.ChildCount(FilterDisposition("inline", false, false)) != 1 {
			altPart = m.createMultipartRelatedPartForInlineChildrenOf(altParent)
		}
	}
	return altPart
}

func (m *Message) createAlternativeContentPart(contentPart *Part) *Part {
	altPart := NewPart()
	altPart.limits = m.limits
	m.setMimeHeaderBoundaryOnPart(altPart, "multipart/alternative")
	m.RemovePart(contentPart)
	m.AddChild(altPart, 0)
	altPart.AddChild(contentPart, 0)
	return altPart
}

func (m *Message) createContentPartForMimeType(mimeType, charset string) *Part {
	safeMime := sanitizeHeaderToken(mimeType)
	safeCS := sanitizeHeaderParamValue(charset)
	part := NewPart()
	part.limits = m.limits
	part.SetRawHeader(HeaderContentType, fmt.Sprintf("%s;\r\n\tcharset=\"%s\"", safeMime, safeCS))
	part.SetRawHeader(HeaderContentTransferEncoding, "quoted-printable")

	m.enforceMime()
	altPart := m.findOtherContentPartFor(safeMime)
	if altPart == m.Part {
		m.setMessageAsAlternative()
		m.AddChild(part)
	} else if altPart != nil {
		mimeAlt := m.createAlternativeContentPart(altPart)
		mimeAlt.AddChild(part, 1)
	} else {
		m.AddChild(part, 0)
	}
	return part
}

func (m *Message) setContentPartForMimeType(mimeType string, data []byte, charset string) {
	var part *Part
	if mimeType == "text/html" {
		part = m.HTMLPart()
	} else {
		part = m.TextPart()
	}
	if part == nil {
		part = m.createContentPartForMimeType(mimeType, charset)
	} else {
		ct := part.ContentType()
		safeCS := sanitizeHeaderParamValue(charset)
		if !part.isUU {
			part.SetRawHeader(HeaderContentType, fmt.Sprintf("%s;\r\n\tcharset=\"%s\"", ct, safeCS))
		}
	}
	part.SetContent(data, DefaultCharset)
}

func (m *Message) replacePart(target, replacement *Part) {
	var pos = -1
	if target.parent != nil {
		for i, ch := range target.parent.children {
			if ch == target {
				pos = i
				break
			}
		}
	}
	m.RemovePart(replacement)
	if target == m.Part {
		movePartContentAndChildren(replacement, m.Part)
		return
	}
	parent := target.parent
	if parent != nil {
		parent.RemovePart(target)
		if pos >= 0 {
			parent.AddChild(replacement, pos)
		} else {
			parent.AddChild(replacement)
		}
	}
}

func (m *Message) getContentPartContainerFromAlternative(mimeType string, altPart *Part) *Part {
	part := altPart.Part(0, FilterInlineContentType(mimeType))
	if part == nil {
		return nil
	}
	var cont *Part
	for part != nil && part != altPart {
		cont = part
		part = part.Parent()
	}
	if part != altPart {
		return nil
	}
	return cont
}

func (m *Message) moveAllNonMultiPartsToMessageExcept(from *Part, exceptMimeType string) {
	parts := from.AllParts(func(p *Part) bool {
		if !p.isUU && p.IsMultiPart() {
			return false
		}
		return !strings.EqualFold(p.ContentType(), exceptMimeType)
	})
	if !strings.EqualFold(m.ContentType(), "multipart/mixed") {
		m.setMessageAsMixed()
	}
	for _, p := range parts {
		from.RemovePart(p)
		m.AddChild(p)
	}
}

func (m *Message) removeAllContentPartsByMimeType(mimeType string, keepOtherContent bool) bool {
	alt := m.Part.Part(0, FilterInlineContentType("multipart/alternative"))
	if alt != nil {
		rmPart := m.getContentPartContainerFromAlternative(mimeType, alt)
		if rmPart == nil {
			return false
		}
		if keepOtherContent && rmPart.ChildCount(nil) > 0 {
			m.moveAllNonMultiPartsToMessageExcept(rmPart, mimeType)
			alt = m.Part.Part(0, FilterInlineContentType("multipart/alternative"))
		}
		m.RemovePart(rmPart)
		if alt != nil {
			if alt.ChildCount(nil) == 1 {
				m.replacePart(alt, alt.Child(0, nil))
			} else if alt.ChildCount(nil) == 0 {
				m.RemovePart(alt)
			}
		}
		for m.ChildCount(nil) == 1 {
			m.replacePart(m.Part, m.Child(0, nil))
		}
		return true
	}
	m.RemoveAllParts(FilterInlineContentType(mimeType))
	return true
}

func (m *Message) removePartByMimeType(mimeType string, index int) bool {
	parts := m.AllParts(FilterInlineContentType(mimeType))
	alt := m.Part.Part(0, FilterInlineContentType("multipart/alternative"))
	if index < 0 || index >= len(parts) {
		return false
	}
	if len(parts) == 1 {
		return m.removeAllContentPartsByMimeType(mimeType, true)
	}
	m.RemovePart(parts[index])
	if alt != nil && alt.ChildCount(nil) == 1 {
		m.replacePart(alt, alt.Child(0, nil))
	}
	return true
}

func (m *Message) overwrite8bitContentEncoding() {
	parts := m.AllParts(func(p *Part) bool {
		return strings.EqualFold(p.ContentTransferEncoding(), "8bit")
	})
	for _, part := range parts {
		if part.HasContent() && !part.ignoreTransferEncoding && !part.reencodeOnly {
			// Decode using the original 8bit transfer encoding (identity) before
			// changing the Content-Transfer-Encoding header so serialization
			// re-encodes the original bytes rather than emitting raw 8bit bytes
			// under a base64 or quoted-printable label.
			cp := make([]byte, len(part.rawContentBytes))
			copy(cp, part.rawContentBytes)
			part.rawContentBytes = cp
			part.reencodeOnly = true
		}
		ct := part.ContentType()
		if ct == "text/plain" || ct == "text/html" {
			part.SetRawHeader(HeaderContentTransferEncoding, "quoted-printable")
		} else {
			part.SetRawHeader(HeaderContentTransferEncoding, "base64")
		}
	}
}
