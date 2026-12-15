package laravelmailmime

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"go.laravel.com/config"

	mailmime "github.com/bowerbird-si/laravel-go-mail-mime"
)

// Config holds the Laravel for Go MIME parser settings. [New] reads them from
// MAIL_MIME_* environment variables first, then applies any configure callbacks
// in order.
type Config struct {
	// MaxPartDepth bounds MIME multipart nesting depth (MAIL_MIME_MAX_PART_DEPTH).
	MaxPartDepth int
	// MaxPartCount bounds total MIME and UUEncoded parts per message (MAIL_MIME_MAX_PART_COUNT).
	MaxPartCount int
	// MaxHeaderCount bounds headers per part (MAIL_MIME_MAX_HEADER_COUNT).
	MaxHeaderCount int
	// MaxHeaderBytes bounds raw header bytes per part (MAIL_MIME_MAX_HEADER_BYTES).
	MaxHeaderBytes int
	// MaxMessageHeaderCount bounds total headers across a message (MAIL_MIME_MAX_MESSAGE_HEADER_COUNT).
	MaxMessageHeaderCount int
	// MaxMessageHeaderBytes bounds total raw header bytes across a message (MAIL_MIME_MAX_MESSAGE_HEADER_BYTES).
	MaxMessageHeaderBytes int
	// MaxHeaderLineBytes bounds single raw header line length kept before truncation (MAIL_MIME_MAX_HEADER_LINE_BYTES).
	MaxHeaderLineBytes int
	// MaxHeaderTokenCount bounds parsed tokens per header value (MAIL_MIME_MAX_HEADER_TOKEN_COUNT).
	MaxHeaderTokenCount int
	// MaxMessageHeaderTokenCount bounds parsed tokens across all headers of a message (MAIL_MIME_MAX_MESSAGE_HEADER_TOKEN_COUNT).
	MaxMessageHeaderTokenCount int
	// MaxCommentDepth bounds nested RFC 5322 comments in headers (MAIL_MIME_MAX_COMMENT_DEPTH).
	MaxCommentDepth int
	// MaxInputBytes bounds total raw email bytes read from HTTP requests, uploads, or storage (MAIL_MIME_MAX_INPUT_BYTES).
	MaxInputBytes int64
	// MaxDecodedBytes bounds decoded bytes per part read or stored (MAIL_MIME_MAX_DECODED_BYTES).
	MaxDecodedBytes int64
	// DefaultFallbackCharset is used for text/plain and text/html parts that omit charset (MAIL_MIME_FALLBACK_CHARSET).
	DefaultFallbackCharset string
	// StrictCharset returns ErrUnsupportedCharset when a part's charset is unknown (MAIL_MIME_STRICT_CHARSET).
	StrictCharset bool
	// StrictLimits returns an error from Parse when structural limits are exceeded (MAIL_MIME_STRICT_LIMITS).
	StrictLimits bool
	// Disk names the default storage disk used by ParseStored and StorePart/StoreAttachment.
	// Empty uses the application's default storage disk (MAIL_MIME_DISK).
	Disk string
}

// DefaultConfig returns a [Config] populated with [mailmime.DefaultLimits].
func DefaultConfig() Config {
	l := mailmime.DefaultLimits()
	return Config{
		MaxPartDepth:               l.MaxPartDepth,
		MaxPartCount:               l.MaxPartCount,
		MaxHeaderCount:             l.MaxHeaderCount,
		MaxHeaderBytes:             l.MaxHeaderBytes,
		MaxMessageHeaderCount:      l.MaxMessageHeaderCount,
		MaxMessageHeaderBytes:      l.MaxMessageHeaderBytes,
		MaxHeaderLineBytes:         l.MaxHeaderLineBytes,
		MaxHeaderTokenCount:        l.MaxHeaderTokenCount,
		MaxMessageHeaderTokenCount: l.MaxMessageHeaderTokenCount,
		MaxCommentDepth:            l.MaxCommentDepth,
		MaxInputBytes:              l.MaxInputBytes,
		MaxDecodedBytes:            l.MaxDecodedBytes,
		DefaultFallbackCharset:     l.DefaultFallbackCharset,
		StrictCharset:              l.StrictCharset,
		StrictLimits:               l.StrictLimits,
	}
}

// ToLimits converts c to a core [mailmime.Limits].
func (c Config) ToLimits() mailmime.Limits {
	return mailmime.Limits{
		MaxPartDepth:               c.MaxPartDepth,
		MaxPartCount:               c.MaxPartCount,
		MaxHeaderCount:             c.MaxHeaderCount,
		MaxHeaderBytes:             c.MaxHeaderBytes,
		MaxMessageHeaderCount:      c.MaxMessageHeaderCount,
		MaxMessageHeaderBytes:      c.MaxMessageHeaderBytes,
		MaxHeaderLineBytes:         c.MaxHeaderLineBytes,
		MaxHeaderTokenCount:        c.MaxHeaderTokenCount,
		MaxMessageHeaderTokenCount: c.MaxMessageHeaderTokenCount,
		MaxCommentDepth:            c.MaxCommentDepth,
		MaxInputBytes:              c.MaxInputBytes,
		MaxDecodedBytes:            c.MaxDecodedBytes,
		DefaultFallbackCharset:     c.DefaultFallbackCharset,
		StrictCharset:              c.StrictCharset,
		StrictLimits:               c.StrictLimits,
	}
}

// Validate checks every field of c and rejects non-positive limits or unknown
// fallback charsets so application startup fails closed.
func (c Config) Validate() error {
	if c.MaxPartDepth <= 0 {
		return errors.New("max_part_depth must be positive")
	}
	if c.MaxPartCount <= 0 {
		return errors.New("max_part_count must be positive")
	}
	if c.MaxHeaderCount <= 0 {
		return errors.New("max_header_count must be positive")
	}
	if c.MaxHeaderBytes <= 0 {
		return errors.New("max_header_bytes must be positive")
	}
	if c.MaxMessageHeaderCount <= 0 {
		return errors.New("max_message_header_count must be positive")
	}
	if c.MaxMessageHeaderBytes <= 0 {
		return errors.New("max_message_header_bytes must be positive")
	}
	if c.MaxHeaderLineBytes <= 0 {
		return errors.New("max_header_line_bytes must be positive")
	}
	if c.MaxHeaderTokenCount <= 0 {
		return errors.New("max_header_token_count must be positive")
	}
	if c.MaxMessageHeaderTokenCount <= 0 {
		return errors.New("max_message_header_token_count must be positive")
	}
	if c.MaxCommentDepth <= 0 {
		return errors.New("max_comment_depth must be positive")
	}
	if c.MaxInputBytes <= 0 {
		return errors.New("max_input_bytes must be positive")
	}
	if c.MaxDecodedBytes <= 0 {
		return errors.New("max_decoded_bytes must be positive")
	}
	if !mailmime.IsSupportedCharset(c.DefaultFallbackCharset) {
		return fmt.Errorf("%w: %s", mailmime.ErrUnsupportedCharset, c.DefaultFallbackCharset)
	}
	return nil
}

// String formats configuration fields for diagnostics.
func (c Config) String() string {
	return fmt.Sprintf(
		"laravelmailmime.Config{MaxPartDepth:%d, MaxPartCount:%d, MaxHeaderCount:%d, MaxHeaderBytes:%d, MaxInputBytes:%d, MaxDecodedBytes:%d, DefaultFallbackCharset:%q, StrictCharset:%t, StrictLimits:%t, Disk:%q}",
		c.MaxPartDepth, c.MaxPartCount, c.MaxHeaderCount, c.MaxHeaderBytes,
		c.MaxInputBytes, c.MaxDecodedBytes, c.DefaultFallbackCharset,
		c.StrictCharset, c.StrictLimits, c.Disk,
	)
}

// GoString formats configuration fields.
func (c Config) GoString() string { return c.String() }

// LogValue formats configuration fields for log/slog.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

func (c *Config) readFrom(env *config.Env) {
	if env == nil {
		return
	}
	c.MaxPartDepth = env.Int("MAIL_MIME_MAX_PART_DEPTH", c.MaxPartDepth)
	c.MaxPartCount = env.Int("MAIL_MIME_MAX_PART_COUNT", c.MaxPartCount)
	c.MaxHeaderCount = env.Int("MAIL_MIME_MAX_HEADER_COUNT", c.MaxHeaderCount)
	c.MaxHeaderBytes = env.Int("MAIL_MIME_MAX_HEADER_BYTES", c.MaxHeaderBytes)
	c.MaxMessageHeaderCount = env.Int("MAIL_MIME_MAX_MESSAGE_HEADER_COUNT", c.MaxMessageHeaderCount)
	c.MaxMessageHeaderBytes = env.Int("MAIL_MIME_MAX_MESSAGE_HEADER_BYTES", c.MaxMessageHeaderBytes)
	c.MaxHeaderLineBytes = env.Int("MAIL_MIME_MAX_HEADER_LINE_BYTES", c.MaxHeaderLineBytes)
	c.MaxHeaderTokenCount = env.Int("MAIL_MIME_MAX_HEADER_TOKEN_COUNT", c.MaxHeaderTokenCount)
	c.MaxMessageHeaderTokenCount = env.Int("MAIL_MIME_MAX_MESSAGE_HEADER_TOKEN_COUNT", c.MaxMessageHeaderTokenCount)
	c.MaxCommentDepth = env.Int("MAIL_MIME_MAX_COMMENT_DEPTH", c.MaxCommentDepth)
	c.MaxInputBytes = env.Value("MAIL_MIME_MAX_INPUT_BYTES", c.MaxInputBytes, parsePositiveInt64)
	c.MaxDecodedBytes = env.Value("MAIL_MIME_MAX_DECODED_BYTES", c.MaxDecodedBytes, parsePositiveInt64)
	c.DefaultFallbackCharset = env.String("MAIL_MIME_FALLBACK_CHARSET", c.DefaultFallbackCharset)
	c.StrictCharset = env.Value("MAIL_MIME_STRICT_CHARSET", c.StrictCharset, parseEnvBool)
	c.StrictLimits = env.Value("MAIL_MIME_STRICT_LIMITS", c.StrictLimits, parseEnvBool)
	c.Disk = env.String("MAIL_MIME_DISK", c.Disk)
}

func parsePositiveInt64(raw string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0, errors.New("must be a positive byte count")
	}
	return v, nil
}

func parseEnvBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, errors.New("must be a boolean ('true'/'false'/'1'/'0'/'yes'/'no'/'on'/'off')")
	}
}
