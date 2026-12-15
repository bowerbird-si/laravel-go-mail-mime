// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"io"
	"strings"
)

// Message represents a parsed or newly constructed RFC 5322 / MIME email
// message (PHP equivalent: ZBateson\MailMimeParser\Message / IMessage).
//
// It embeds [*Part], so all header, content, and part-tree methods are directly
// available on a [*Message].
type Message struct {
	*Part
}

// NewMessage creates a new empty email message ready for headers, text/HTML
// content, and attachments (PHP equivalent: new Message()).
func NewMessage() *Message {
	return &Message{
		Part: &Part{
			isRoot:   true,
			limits:   DefaultLimits(),
			modified: true,
		},
	}
}

// Parse parses an email message from r using [DefaultLimits]
// (PHP equivalent: Message::from($handle, false)).
func Parse(r io.Reader) (*Message, error) {
	return NewParser().Parse(r)
}

// ParseBytes parses an email message from raw bytes using [DefaultLimits].
func ParseBytes(raw []byte) (*Message, error) {
	return NewParser().ParseBytes(raw)
}

// ParseString parses an email message from string s using [DefaultLimits]
// (PHP equivalent: Message::from($string, false)).
func ParseString(s string) (*Message, error) {
	return NewParser().ParseString(s)
}

// ParseFile opens and parses an email file at path using [DefaultLimits].
func ParseFile(path string) (*Message, error) {
	return NewParser().ParseFile(path)
}

// Subject returns the decoded Subject header value, or empty string if absent
// (PHP equivalent: IMessage::getSubject).
func (m *Message) Subject() string {
	if m == nil || m.Part == nil {
		return ""
	}
	return m.HeaderValue(HeaderSubject)
}

// MessageID returns the Message-ID header value (angle brackets stripped), or
// empty string if absent (PHP equivalent: IMessage::getMessageId).
func (m *Message) MessageID() string {
	if m == nil || m.Part == nil {
		return ""
	}
	return m.HeaderValue(HeaderMessageID)
}

// TextPart returns the inline text/plain part at optional 0-based index
// (default 0), or nil if none exists (PHP equivalent: IMessage::getTextPart).
func (m *Message) TextPart(index ...int) *Part {
	if m == nil || m.Part == nil {
		return nil
	}
	idx := 0
	if len(index) > 0 {
		idx = index[0]
	}
	return m.Part.Part(idx, FilterInlineContentType("text/plain"))
}

// TextPartCount returns the number of inline text/plain parts
// (PHP equivalent: IMessage::getTextPartCount).
func (m *Message) TextPartCount() int {
	if m == nil || m.Part == nil {
		return 0
	}
	return m.Part.PartCount(FilterInlineContentType("text/plain"))
}

// HTMLPart returns the inline text/html part at optional 0-based index
// (default 0), or nil if none exists (PHP equivalent: IMessage::getHtmlPart).
func (m *Message) HTMLPart(index ...int) *Part {
	if m == nil || m.Part == nil {
		return nil
	}
	idx := 0
	if len(index) > 0 {
		idx = index[0]
	}
	return m.Part.Part(idx, FilterInlineContentType("text/html"))
}

// HTMLPartCount returns the number of inline text/html parts
// (PHP equivalent: IMessage::getHtmlPartCount).
func (m *Message) HTMLPartCount() int {
	if m == nil || m.Part == nil {
		return 0
	}
	return m.Part.PartCount(FilterInlineContentType("text/html"))
}

// TextContent returns the UTF-8 decoded content of the inline text/plain part
// at optional 0-based index (default 0), or ("", ErrNoContent) if absent
// (PHP equivalent: IMessage::getTextContent).
func (m *Message) TextContent(index ...int) (string, error) {
	return m.TextContentWithCharset(DefaultCharset, index...)
}

// TextContentWithCharset returns the decoded content of the inline text/plain
// part converted to charset.
func (m *Message) TextContentWithCharset(charset string, index ...int) (string, error) {
	part := m.TextPart(index...)
	if part == nil {
		return "", ErrNoContent
	}
	return part.ContentWithCharset(charset)
}

// TextReader returns an [io.Reader] for the inline text/plain part's decoded
// content (PHP equivalent: IMessage::getTextStream).
func (m *Message) TextReader(index ...int) (io.Reader, error) {
	part := m.TextPart(index...)
	if part == nil {
		return nil, ErrNoContent
	}
	return part.ContentReader(DefaultCharset)
}

// HTMLContent returns the UTF-8 decoded content of the inline text/html part
// at optional 0-based index (default 0), or ("", ErrNoContent) if absent
// (PHP equivalent: IMessage::getHtmlContent).
func (m *Message) HTMLContent(index ...int) (string, error) {
	return m.HTMLContentWithCharset(DefaultCharset, index...)
}

// HTMLContentWithCharset returns the decoded content of the inline text/html
// part converted to charset.
func (m *Message) HTMLContentWithCharset(charset string, index ...int) (string, error) {
	part := m.HTMLPart(index...)
	if part == nil {
		return "", ErrNoContent
	}
	return part.ContentWithCharset(charset)
}

// HTMLReader returns an [io.Reader] for the inline text/html part's decoded
// content (PHP equivalent: IMessage::getHtmlStream).
func (m *Message) HTMLReader(index ...int) (io.Reader, error) {
	part := m.HTMLPart(index...)
	if part == nil {
		return nil, ErrNoContent
	}
	return part.ContentReader(DefaultCharset)
}

// AttachmentPart returns the attachment part at 0-based index, or nil
// (PHP equivalent: IMessage::getAttachmentPart).
func (m *Message) AttachmentPart(index int) *Part {
	if m == nil || m.Part == nil {
		return nil
	}
	return m.Part.Part(index, FilterAttachment())
}

// AllAttachmentParts returns all attachment parts in the message
// (PHP equivalent: IMessage::getAllAttachmentParts).
func (m *Message) AllAttachmentParts() []*Part {
	if m == nil || m.Part == nil {
		return nil
	}
	return m.Part.AllParts(FilterAttachment())
}

// AttachmentCount returns the number of attachment parts in the message
// (PHP equivalent: IMessage::getAttachmentCount).
func (m *Message) AttachmentCount() int {
	return len(m.AllAttachmentParts())
}

// SignaturePart returns the signature part (second child) of a multipart/signed
// message, or nil (PHP equivalent: IMessage::getSignaturePart).
func (m *Message) SignaturePart() *Part {
	if m == nil || m.Part == nil {
		return nil
	}
	if strings.EqualFold(m.ContentType(), "multipart/signed") {
		return m.Child(1, nil)
	}
	return nil
}

// SignedMessageBytes returns the raw bytes of the first child of a signed
// message without newline normalization (PHP equivalent: IMessage::getSignedMessageStream).
func (m *Message) SignedMessageBytes() ([]byte, error) {
	if m == nil || m.Part == nil {
		return nil, ErrPartNotFound
	}
	child := m.Child(0, nil)
	if child == nil {
		return nil, ErrPartNotFound
	}
	return child.Bytes()
}

// SignedMessageString returns the serialized first child of a signed message
// with all line endings normalized to CRLF for signature calculation or
// verification (PHP equivalent: IMessage::getSignedMessageAsString).
func (m *Message) SignedMessageString() (string, error) {
	b, err := m.SignedMessageBytes()
	if err != nil {
		return "", err
	}
	return normalizeCRLF(string(b)), nil
}

func normalizeCRLF(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			b.WriteString("\r\n")
		} else if s[i] == '\n' {
			b.WriteString("\r\n")
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
