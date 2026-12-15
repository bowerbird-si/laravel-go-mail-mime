# Troubleshooting

Diagnose and fix common parsing, charset, size-limit, and attachment storage errors.

## `Parse` returns `ErrInputTooLarge`

- **Cause:** The raw email stream exceeded `Limits.MaxInputBytes` (default 50 MiB).
- **Fix:** Raise the cap explicitly with `mailmime.WithMaxInputBytes(n)` or `MAIL_MIME_MAX_INPUT_BYTES` only if your application intentionally processes larger messages, or reject the incoming HTTP request with HTTP 413.

## `TextContent`, `HTMLContent`, or `BinaryContent` returns `ErrDecodedSizeLimit`

- **Cause:** Decoding a part's `base64`, `quoted-printable`, or `x-uuencode` payload or converting its charset expanded beyond `Limits.MaxDecodedBytes` (default 25 MiB).
- **Fix:** Treat unexpectedly large decoded payloads as untrusted expansion bombs, or raise `MaxDecodedBytes` (`MAIL_MIME_MAX_DECODED_BYTES`) for legitimate large attachments.

## Text contains garbled non-ASCII characters

- **Cause:** Per RFC 2045 and PHP's `defaultFallbackCharset`, `text/plain` and `text/html` parts that omit a `charset` parameter default to `ISO-8859-1`. Many modern senders emit UTF-8 without declaring `charset=UTF-8`.
- **Fix:** Configure `mailmime.WithDefaultFallbackCharset("UTF-8")` (or `MAIL_MIME_FALLBACK_CHARSET=UTF-8`), or override a single part with `part.SetCharsetOverride("UTF-8")`.

## `Content` returns `ErrUnsupportedCharset`

- **Cause:** `StrictCharset` is enabled (`WithStrictCharset(true)` or `MAIL_MIME_STRICT_CHARSET=true`) and the part declares an unrecognised charset.
- **Fix:** Read raw transfer-decoded bytes with `part.BinaryContent()`, set a known override with `part.SetCharsetOverride(...)`, or leave `StrictCharset` disabled to fall back to raw bytes while inspecting `part.Errors()`.

## Structural limit reached without `Parse` returning an error

- **Cause:** By default, `MaxPartDepth`, `MaxPartCount`, `MaxHeaderCount`, `MaxHeaderBytes`, and token limits stop further parsing and record a `ParseError` in `msg.AllErrors()` (matching PHP's forgiving `ErrorBag`).
- **Fix:** Inspect `msg.HasAnyErrors()` / `msg.AllErrors()` after parsing, or pass `mailmime.WithStrictLimits(true)` (`MAIL_MIME_STRICT_LIMITS=true`) to make `Parse` return the limit sentinel directly.

## `StoreAttachment` or `StorePart` returns `fs.ErrInvalid`

- **Cause:** The target directory or destination path contained a leading `/`, a `\`, a NUL byte, or a `.` / `..` segment.
- **Fix:** Pass a clean relative storage prefix such as `"inbound/messages"` and let `StoreAttachment` or `StoreAttachments` derive the sanitised basename automatically.

## Edited `quoted-printable` HTML or text part ends with `\r\n`

- **Cause:** Matching `zbateson/stream-decorators`'s `QuotedPrintableStream`, encoding a non-empty quoted-printable stream terminates the final line with `\r\n`.
- **Fix:** Expect trailing CRLF when re-parsing newly encoded quoted-printable parts, or trim trailing line endings if your application compares normalised text.
