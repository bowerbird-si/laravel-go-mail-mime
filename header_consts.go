// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import "strings"

// Standard RFC 5322, RFC 4021, and RFC 3834 header name constants
// (PHP equivalent: ZBateson\MailMimeParser\Header\HeaderConsts).
const (
	HeaderReturnPath              = "Return-Path"
	HeaderReceived                = "Received"
	HeaderResentDate              = "Resent-Date"
	HeaderResentFrom              = "Resent-From"
	HeaderResentSender            = "Resent-Sender"
	HeaderResentTo                = "Resent-To"
	HeaderResentCc                = "Resent-Cc"
	HeaderResentBcc               = "Resent-Bcc"
	HeaderResentMessageID         = "Resent-Message-ID"
	HeaderOrigDate                = "Date"
	HeaderDate                    = "Date"
	HeaderFrom                    = "From"
	HeaderSender                  = "Sender"
	HeaderReplyTo                 = "Reply-To"
	HeaderTo                      = "To"
	HeaderCc                      = "Cc"
	HeaderBcc                     = "Bcc"
	HeaderMessageID               = "Message-ID"
	HeaderInReplyTo               = "In-Reply-To"
	HeaderReferences              = "References"
	HeaderSubject                 = "Subject"
	HeaderComments                = "Comments"
	HeaderKeywords                = "Keywords"
	HeaderMIMEVersion             = "MIME-Version"
	HeaderContentType             = "Content-Type"
	HeaderContentTransferEncoding = "Content-Transfer-Encoding"
	HeaderContentID               = "Content-ID"
	HeaderContentDescription      = "Content-Description"
	HeaderContentDisposition      = "Content-Disposition"
	HeaderContentLanguage         = "Content-Language"
	HeaderContentBase             = "Content-Base"
	HeaderContentLocation         = "Content-Location"
	HeaderContentFeatures         = "Content-features"
	HeaderContentAlternative      = "Content-Alternative"
	HeaderContentMD5              = "Content-MD5"
	HeaderContentDuration         = "Content-Duration"
	HeaderAutoSubmitted           = "Auto-Submitted"
)

// NormalizeHeaderName returns the header name lowercased with all non-ASCII
// alphanumeric characters stripped, matching HeaderFactory::getNormalizedHeaderName
// ("Content-Type", "content-type", and "ContentType" all normalize to "contenttype").
func NormalizeHeaderName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		}
	}
	return b.String()
}
