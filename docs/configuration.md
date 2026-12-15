# Configuration

Configure parser resource limits, fallback charsets, strict error handling, and Laravel for Go environment variables for both the core package and adapter.

## Core parser options

Pass functional options to `mailmime.NewParser(...)` or supply a `mailmime.Limits` struct via `mailmime.WithLimits(limits)`:

| Option / `Limits` field | Default | Purpose |
| --- | --- | --- |
| `WithMaxPartDepth` / `MaxPartDepth` | `256` | Maximum MIME multipart nesting depth |
| `WithMaxPartCount` / `MaxPartCount` | `1000` | Maximum MIME and UUEncoded parts per message |
| `WithMaxHeaderCount` / `MaxHeaderCount` | `1000` | Maximum headers per individual part |
| `WithMaxHeaderBytes` / `MaxHeaderBytes` | `1048576` (1 MiB) | Maximum raw header bytes per part |
| `WithMaxMessageHeaderCount` / `MaxMessageHeaderCount` | `50000` | Maximum headers across the entire message |
| `WithMaxMessageHeaderBytes` / `MaxMessageHeaderBytes` | `8388608` (8 MiB) | Maximum raw header bytes across the message |
| `WithMaxHeaderLineBytes` / `MaxHeaderLineBytes` | `4095` | Maximum bytes retained from a single raw header line |
| `WithMaxHeaderTokenCount` / `MaxHeaderTokenCount` | `20000` | Maximum tokens parsed in one header value |
| `WithMaxMessageHeaderTokenCount` / `MaxMessageHeaderTokenCount` | `250000` | Maximum header tokens parsed across the message |
| `WithMaxCommentDepth` / `MaxCommentDepth` | `32` | Maximum nested RFC 5322 comment parentheses depth |
| `WithMaxInputBytes` / `MaxInputBytes` | `52428800` (50 MiB) | Maximum raw input bytes read by `Parse` |
| `WithMaxDecodedBytes` / `MaxDecodedBytes` | `26214400` (25 MiB) | Maximum decoded bytes returned per part read |
| `WithDefaultFallbackCharset` / `DefaultFallbackCharset` | `"ISO-8859-1"` | Fallback charset for `text/plain` and `text/html` parts without a charset |
| `WithStrictCharset` / `StrictCharset` | `false` | Return `ErrUnsupportedCharset` instead of falling back to raw bytes |
| `WithStrictLimits` / `StrictLimits` | `false` | Return structural limit errors directly from `Parse` instead of recording them in `AllErrors()` |

## Laravel for Go environment variables

`laravelmailmime.New()` reads these environment variables before running any configure callbacks, failing application startup on invalid values:

| Environment variable | `laravelmailmime.Config` field | Default |
| --- | --- | --- |
| `MAIL_MIME_MAX_PART_DEPTH` | `MaxPartDepth` | `256` |
| `MAIL_MIME_MAX_PART_COUNT` | `MaxPartCount` | `1000` |
| `MAIL_MIME_MAX_HEADER_COUNT` | `MaxHeaderCount` | `1000` |
| `MAIL_MIME_MAX_HEADER_BYTES` | `MaxHeaderBytes` | `1048576` |
| `MAIL_MIME_MAX_MESSAGE_HEADER_COUNT` | `MaxMessageHeaderCount` | `50000` |
| `MAIL_MIME_MAX_MESSAGE_HEADER_BYTES` | `MaxMessageHeaderBytes` | `8388608` |
| `MAIL_MIME_MAX_HEADER_LINE_BYTES` | `MaxHeaderLineBytes` | `4095` |
| `MAIL_MIME_MAX_HEADER_TOKEN_COUNT` | `MaxHeaderTokenCount` | `20000` |
| `MAIL_MIME_MAX_MESSAGE_HEADER_TOKEN_COUNT` | `MaxMessageHeaderTokenCount` | `250000` |
| `MAIL_MIME_MAX_COMMENT_DEPTH` | `MaxCommentDepth` | `32` |
| `MAIL_MIME_MAX_INPUT_BYTES` | `MaxInputBytes` | `52428800` |
| `MAIL_MIME_MAX_DECODED_BYTES` | `MaxDecodedBytes` | `26214400` |
| `MAIL_MIME_FALLBACK_CHARSET` | `DefaultFallbackCharset` | `"ISO-8859-1"` |
| `MAIL_MIME_STRICT_CHARSET` | `StrictCharset` | `false` |
| `MAIL_MIME_STRICT_LIMITS` | `StrictLimits` | `false` |
| `MAIL_MIME_DISK` | `Disk` | `""` (default disk) |

## Error sentinels

Match errors with `errors.Is`:

- `ErrInputTooLarge` — raw input exceeded `MaxInputBytes`
- `ErrDecodedSizeLimit` — decoded transfer encoding or charset output exceeded `MaxDecodedBytes`
- `ErrMaxDepthExceeded` — MIME nesting exceeded `MaxPartDepth`
- `ErrMaxPartsExceeded` — total part count exceeded `MaxPartCount`
- `ErrMaxHeadersExceeded` — per-part or message header count limit reached
- `ErrMaxHeaderSizeExceeded` — per-part or message header byte limit reached
- `ErrMaxHeaderTokensExceeded` — header token budget exhausted
- `ErrUnsupportedCharset` — unknown charset in `ConvertCharset`, strict content read, or config validation
- `ErrInvalidHeader` — malformed header line, bare CR, unparseable date, or empty address
- `ErrInvalidFilename` — empty path, NUL byte, or traversal path in file/storage helpers
- `ErrNoContent` — requested part has no body content
- `ErrPartNotFound` — nil part or missing child/attachment index
