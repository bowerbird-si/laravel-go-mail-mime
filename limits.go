// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

// DefaultCharset is the default target charset for decoded text content and
// headers (PHP equivalent: MailMimeParser::DEFAULT_CHARSET).
const DefaultCharset = "UTF-8"

// Default parser resource limits. Most match zbateson/mail-mime-parser v4.0.9
// di_config.php defaults; input and decoded size caps additionally bound
// untrusted email memory usage.
const (
	DefaultFallbackCharset        = "ISO-8859-1"
	DefaultMaxPartDepth           = 256
	DefaultMaxPartCount           = 1000
	DefaultMaxHeaderCount         = 1000
	DefaultMaxHeaderBytes         = 1 << 20 // 1 MiB per part
	DefaultMaxMessageHeaderCount  = 50000
	DefaultMaxMessageHeaderBytes  = 8 << 20 // 8 MiB per message
	DefaultMaxHeaderLineBytes     = 4095    // matches MessageParserService::readLine (4096 - 1)
	DefaultMaxHeaderTokenCount    = 20000
	DefaultMaxMessageHeaderTokens = 250000
	DefaultMaxCommentDepth        = 32
	DefaultMaxInputBytes          = 50 << 20 // 50 MiB total input stream cap
	DefaultMaxDecodedBytes        = 25 << 20 // 25 MiB decoded content cap per read
)

// Limits controls resource bounds and fallback behaviour for a [Parser].
type Limits struct {
	// MaxPartDepth bounds MIME multipart nesting depth.
	MaxPartDepth int
	// MaxPartCount bounds total MIME and UUEncoded parts per message.
	MaxPartCount int
	// MaxHeaderCount bounds headers parsed on a single part.
	MaxHeaderCount int
	// MaxHeaderBytes bounds raw header bytes parsed on a single part.
	MaxHeaderBytes int
	// MaxMessageHeaderCount bounds headers parsed across the entire message.
	MaxMessageHeaderCount int
	// MaxMessageHeaderBytes bounds raw header bytes parsed across the entire message.
	MaxMessageHeaderBytes int
	// MaxHeaderLineBytes bounds the length of a single raw header line kept before truncation.
	MaxHeaderLineBytes int
	// MaxHeaderTokenCount bounds tokens parsed in a single header value.
	MaxHeaderTokenCount int
	// MaxMessageHeaderTokenCount bounds tokens parsed across all headers of a message.
	MaxMessageHeaderTokenCount int
	// MaxCommentDepth bounds nested parenthesized RFC 5322 comments in headers.
	MaxCommentDepth int
	// MaxInputBytes bounds total raw message bytes accepted from an io.Reader or byte slice.
	MaxInputBytes int64
	// MaxDecodedBytes bounds decoded bytes produced when reading part content or converting charsets.
	MaxDecodedBytes int64
	// DefaultFallbackCharset is used for text/plain and text/html parts that omit a charset parameter.
	DefaultFallbackCharset string
	// StrictCharset causes unsupported charsets during content reads to return ErrUnsupportedCharset
	// instead of falling back to raw bytes with a recorded error.
	StrictCharset bool
	// StrictLimits causes limit breaches (depth, part count, header count/bytes) to return an error
	// directly from Parse rather than stopping and recording a ParseError on the message.
	StrictLimits bool
}

// DefaultLimits returns a [Limits] populated with the default bounds.
func DefaultLimits() Limits {
	return Limits{
		MaxPartDepth:               DefaultMaxPartDepth,
		MaxPartCount:               DefaultMaxPartCount,
		MaxHeaderCount:             DefaultMaxHeaderCount,
		MaxHeaderBytes:             DefaultMaxHeaderBytes,
		MaxMessageHeaderCount:      DefaultMaxMessageHeaderCount,
		MaxMessageHeaderBytes:      DefaultMaxMessageHeaderBytes,
		MaxHeaderLineBytes:         DefaultMaxHeaderLineBytes,
		MaxHeaderTokenCount:        DefaultMaxHeaderTokenCount,
		MaxMessageHeaderTokenCount: DefaultMaxMessageHeaderTokens,
		MaxCommentDepth:            DefaultMaxCommentDepth,
		MaxInputBytes:              DefaultMaxInputBytes,
		MaxDecodedBytes:            DefaultMaxDecodedBytes,
		DefaultFallbackCharset:     DefaultFallbackCharset,
		StrictCharset:              false,
		StrictLimits:               false,
	}
}

func (l Limits) normalized() Limits {
	d := DefaultLimits()
	if l.MaxPartDepth <= 0 {
		l.MaxPartDepth = d.MaxPartDepth
	}
	if l.MaxPartCount <= 0 {
		l.MaxPartCount = d.MaxPartCount
	}
	if l.MaxHeaderCount <= 0 {
		l.MaxHeaderCount = d.MaxHeaderCount
	}
	if l.MaxHeaderBytes <= 0 {
		l.MaxHeaderBytes = d.MaxHeaderBytes
	}
	if l.MaxMessageHeaderCount <= 0 {
		l.MaxMessageHeaderCount = d.MaxMessageHeaderCount
	}
	if l.MaxMessageHeaderBytes <= 0 {
		l.MaxMessageHeaderBytes = d.MaxMessageHeaderBytes
	}
	if l.MaxHeaderLineBytes <= 0 {
		l.MaxHeaderLineBytes = d.MaxHeaderLineBytes
	}
	if l.MaxHeaderTokenCount <= 0 {
		l.MaxHeaderTokenCount = d.MaxHeaderTokenCount
	}
	if l.MaxMessageHeaderTokenCount <= 0 {
		l.MaxMessageHeaderTokenCount = d.MaxMessageHeaderTokenCount
	}
	if l.MaxCommentDepth <= 0 {
		l.MaxCommentDepth = d.MaxCommentDepth
	}
	if l.MaxInputBytes <= 0 {
		l.MaxInputBytes = d.MaxInputBytes
	}
	if l.MaxDecodedBytes <= 0 {
		l.MaxDecodedBytes = d.MaxDecodedBytes
	}
	if l.DefaultFallbackCharset == "" {
		l.DefaultFallbackCharset = d.DefaultFallbackCharset
	}
	return l
}

// Option configures a [Parser].
type Option func(*Limits)

// WithLimits replaces all parser limits with l (zero fields fall back to defaults).
func WithLimits(l Limits) Option {
	return func(dst *Limits) {
		*dst = l.normalized()
	}
}

// WithMaxPartDepth sets the maximum MIME multipart nesting depth.
func WithMaxPartDepth(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxPartDepth = n
		}
	}
}

// WithMaxPartCount sets the maximum total number of parts per message.
func WithMaxPartCount(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxPartCount = n
		}
	}
}

// WithMaxHeaderCount sets the maximum number of headers per part.
func WithMaxHeaderCount(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxHeaderCount = n
		}
	}
}

// WithMaxHeaderBytes sets the maximum raw header bytes per part.
func WithMaxHeaderBytes(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxHeaderBytes = n
		}
	}
}

// WithMaxMessageHeaderCount sets the maximum headers across all parts of a message.
func WithMaxMessageHeaderCount(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxMessageHeaderCount = n
		}
	}
}

// WithMaxMessageHeaderBytes sets the maximum raw header bytes across all parts of a message.
func WithMaxMessageHeaderBytes(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxMessageHeaderBytes = n
		}
	}
}

// WithMaxHeaderLineBytes sets the maximum raw header line length kept before truncation.
func WithMaxHeaderLineBytes(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxHeaderLineBytes = n
		}
	}
}

// WithMaxHeaderTokenCount sets the maximum tokens parsed per header value.
func WithMaxHeaderTokenCount(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxHeaderTokenCount = n
		}
	}
}

// WithMaxMessageHeaderTokenCount sets the maximum tokens parsed across all headers of a message.
func WithMaxMessageHeaderTokenCount(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxMessageHeaderTokenCount = n
		}
	}
}

// WithMaxCommentDepth sets the maximum parenthesized comment nesting depth in headers.
func WithMaxCommentDepth(n int) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxCommentDepth = n
		}
	}
}

// WithMaxInputBytes sets the maximum total input bytes read by Parse.
func WithMaxInputBytes(n int64) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxInputBytes = n
		}
	}
}

// WithMaxDecodedBytes sets the maximum decoded bytes returned when reading a part's content.
func WithMaxDecodedBytes(n int64) Option {
	return func(l *Limits) {
		if n > 0 {
			l.MaxDecodedBytes = n
		}
	}
}

// WithDefaultFallbackCharset sets the fallback charset for text/plain and text/html parts
// that do not declare a charset parameter (default "ISO-8859-1").
func WithDefaultFallbackCharset(charset string) Option {
	return func(l *Limits) {
		if charset != "" {
			l.DefaultFallbackCharset = charset
		}
	}
}

// WithStrictCharset controls whether reading a part with an unsupported charset returns
// ErrUnsupportedCharset (true) or falls back to undecoded bytes while recording an error (false).
func WithStrictCharset(strict bool) Option {
	return func(l *Limits) {
		l.StrictCharset = strict
	}
}

// WithStrictLimits controls whether exceeding structural limits (depth, part count,
// header count/size) causes Parse to return an error directly instead of stopping
// and recording a ParseError on the message.
func WithStrictLimits(strict bool) Option {
	return func(l *Limits) {
		l.StrictLimits = strict
	}
}

// headerBudget tracks message-wide header counts, bytes, and tokens across all parts
// (PHP equivalent: ZBateson\MailMimeParser\Message\HeaderBudget).
type headerBudget struct {
	maxTokens       int
	remainingTokens int
	maxHeaders      int
	remainingHdrs   int
	maxBytes        int
	remainingBytes  int
}

func newHeaderBudget(maxTokens, maxHeaders, maxBytes int) *headerBudget {
	return &headerBudget{
		maxTokens:       maxTokens,
		remainingTokens: maxTokens,
		maxHeaders:      maxHeaders,
		remainingHdrs:   maxHeaders,
		maxBytes:        maxBytes,
		remainingBytes:  maxBytes,
	}
}

func (b *headerBudget) consumeBytes(n int) {
	if b == nil || n <= 0 {
		return
	}
	b.remainingBytes = max(0, b.remainingBytes-n)
}

func (b *headerBudget) consumeHeaders(n int) {
	if b == nil || n <= 0 {
		return
	}
	b.remainingHdrs = max(0, b.remainingHdrs-n)
}

func (b *headerBudget) consumeTokens(n int) {
	if b == nil || n <= 0 {
		return
	}
	b.remainingTokens = max(0, b.remainingTokens-n)
}
