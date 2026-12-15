// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by the parser, decoder, and message editor.
// Use [errors.Is] to match them.
var (
	// ErrInputTooLarge is returned when the raw message input exceeds MaxInputBytes.
	ErrInputTooLarge = errors.New("mailmime: input exceeds maximum allowed size")

	// ErrDecodedSizeLimit is returned when decoding or converting a part's content
	// exceeds MaxDecodedBytes.
	ErrDecodedSizeLimit = errors.New("mailmime: decoded content exceeds maximum allowed size")

	// ErrMaxDepthExceeded is recorded (or returned in strict mode) when MIME
	// multipart nesting exceeds MaxPartDepth.
	ErrMaxDepthExceeded = errors.New("mailmime: maximum MIME part nesting depth exceeded")

	// ErrMaxPartsExceeded is recorded (or returned in strict mode) when the total
	// number of parts in a message exceeds MaxPartCount.
	ErrMaxPartsExceeded = errors.New("mailmime: maximum message part count exceeded")

	// ErrMaxHeadersExceeded is recorded (or returned in strict mode) when header
	// count exceeds MaxHeaderCount or MaxMessageHeaderCount.
	ErrMaxHeadersExceeded = errors.New("mailmime: maximum header count exceeded")

	// ErrMaxHeaderSizeExceeded is recorded (or returned in strict mode) when header
	// bytes exceed MaxHeaderBytes or MaxMessageHeaderBytes.
	ErrMaxHeaderSizeExceeded = errors.New("mailmime: maximum header size exceeded")

	// ErrMaxHeaderTokensExceeded is recorded when a header's tokenized length
	// exceeds MaxHeaderTokenCount or MaxMessageHeaderTokenCount.
	ErrMaxHeaderTokensExceeded = errors.New("mailmime: maximum header token count exceeded")

	// ErrUnsupportedCharset is returned or recorded when a charset cannot be
	// converted.
	ErrUnsupportedCharset = errors.New("mailmime: unsupported character set")

	// ErrInvalidHeader is recorded or returned when a header line is malformed or
	// contains invalid control characters.
	ErrInvalidHeader = errors.New("mailmime: invalid header")

	// ErrInvalidFilename is returned when an attachment or output file path is
	// empty or contains invalid characters such as NUL.
	ErrInvalidFilename = errors.New("mailmime: invalid filename")

	// ErrNoContent is returned when an operation requires part content that is not
	// present.
	ErrNoContent = errors.New("mailmime: part has no content")

	// ErrPartNotFound is returned when a referenced part or attachment index does
	// not exist.
	ErrPartNotFound = errors.New("mailmime: part not found")

	// ErrIncompleteParse is returned by [Part.ValidateForForwarding] when the
	// message hit a resource limit during parsing and its raw wire bytes may
	// contain unparsed headers or parts.
	ErrIncompleteParse = errors.New("mailmime: message parse was incomplete due to resource limits")

	// ErrAmbiguousHeaders is returned by [Part.ValidateForForwarding] when a part
	// contains duplicate or punctuation-mangled structural MIME headers
	// (Content-Type, Content-Transfer-Encoding, Content-Disposition, MIME-Version).
	ErrAmbiguousHeaders = errors.New("mailmime: ambiguous or duplicate structural MIME headers")
)

// ErrorLevel mirrors PHP PSR-3 log levels used by zbateson/mail-mime-parser's
// ErrorBag (IErrorBag). Higher numeric values indicate more severe diagnostics.
type ErrorLevel int

const (
	// LevelDebug corresponds to Psr\Log\LogLevel::DEBUG.
	LevelDebug ErrorLevel = iota
	// LevelInfo corresponds to Psr\Log\LogLevel::INFO.
	LevelInfo
	// LevelNotice corresponds to Psr\Log\LogLevel::NOTICE.
	LevelNotice
	// LevelWarning corresponds to Psr\Log\LogLevel::WARNING.
	LevelWarning
	// LevelError corresponds to Psr\Log\LogLevel::ERROR.
	LevelError
	// LevelCritical corresponds to Psr\Log\LogLevel::CRITICAL.
	LevelCritical
)

// String returns the PSR-3 lowercase level name.
func (l ErrorLevel) String() string {
	switch l {
	case LevelDebug:
		return "debug"
	case LevelInfo:
		return "info"
	case LevelNotice:
		return "notice"
	case LevelWarning:
		return "warning"
	case LevelError:
		return "error"
	case LevelCritical:
		return "critical"
	default:
		return "error"
	}
}

// ParseError represents a non-fatal diagnostic recorded while parsing a header
// or message part (PHP equivalent: ZBateson\MailMimeParser\Error).
type ParseError struct {
	// Message describes what went wrong.
	Message string
	// Level is the severity of this diagnostic.
	Level ErrorLevel
	// Context names the part or header where the diagnostic occurred.
	Context string
	// Err is the underlying sentinel or wrapped error, if any.
	Err error
}

// Error implements the error interface.
func (e ParseError) Error() string {
	if e.Context != "" {
		return fmt.Sprintf("%s: %s", e.Context, e.Message)
	}
	return e.Message
}

// Unwrap allows errors.Is and errors.As to inspect the underlying error.
func (e ParseError) Unwrap() error {
	return e.Err
}

// errorBag stores non-fatal diagnostics on a header or message part.
type errorBag struct {
	errs []ParseError
}

func (b *errorBag) addError(context, message string, level ErrorLevel, err error) {
	b.errs = append(b.errs, ParseError{
		Message: message,
		Level:   level,
		Context: context,
		Err:     err,
	})
}

func (b *errorBag) errorsAt(minLevel ErrorLevel) []ParseError {
	if len(b.errs) == 0 {
		return nil
	}
	out := make([]ParseError, 0, len(b.errs))
	for _, e := range b.errs {
		if e.Level >= minLevel {
			out = append(out, e)
		}
	}
	return out
}
