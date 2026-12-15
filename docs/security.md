# Security

Review the trust boundaries, enforced parser bounds, filename sanitisation guarantees, and application responsibilities when handling untrusted email input.

Email messages are untrusted input from remote senders. `laravel-go-mail-mime` enforces defensive bounds by default and performs no outbound network requests. See the full [threat model](../design/threat-model.md) and [security policy](../SECURITY.md) for vulnerability reporting.

## Limits enforced by the package

- **Input size (`MaxInputBytes`, default 50 MiB):** `Parser.Parse` wraps `io.Reader` in a bounded reader and returns `ErrInputTooLarge` before reading unbounded streams.
- **Decoded expansion (`MaxDecodedBytes`, default 25 MiB):** `base64`, `quoted-printable`, `x-uuencode`, and charset conversion enforce the decoded byte ceiling incrementally and return `ErrDecodedSizeLimit` on overflow.
- **Multipart nesting and part count (`MaxPartDepth` 256, `MaxPartCount` 1000):** stops creating child parts when reached and records `ErrMaxDepthExceeded` or `ErrMaxPartsExceeded` (or fails `Parse` directly when `StrictLimits` is true).
- **Header budgets (`MaxHeaderCount` 1000, `MaxHeaderBytes` 1 MiB, `MaxMessageHeaderCount` 50000, `MaxMessageHeaderBytes` 8 MiB, `MaxHeaderLineBytes` 4095):** discards excess headers cleanly through the end of the header block so they cannot be smuggled into the body.
- **Comment and token limits (`MaxCommentDepth` 32, `MaxHeaderTokenCount` 20000, `MaxMessageHeaderTokenCount` 250000):** prevents stack overflow or CPU exhaustion on deeply nested RFC 5322 comments and pathological header values.
- **No external references:** `message/external-body`, `Content-Base`, `Content-Location`, and links inside HTML parts are never fetched.

## Attachment filename sanitisation

`part.Filename()` returns the raw parsed filename from `Content-Disposition` or `Content-Type` for PHP parity. Never pass `part.Filename()` directly to `os.Create`, `filepath.Join`, or a storage disk.

Use `part.SafeFilename()` or `mailmime.SanitizeFilename(name)` instead:

- strips NUL bytes, ASCII and Unicode control characters, and bidi override characters;
- splits on both `/` and `\` and strips Windows drive prefixes (`C:`), keeping only the last safe component;
- removes `.`, `..`, leading dots, and trailing dots or spaces;
- caps output length to 255 valid UTF-8 bytes while preserving short extensions.

`laravelmailmime.StoreAttachment` and `StoreAttachments` always use `SafeFilename()`, reject traversal paths in the destination directory, and append numeric suffixes (`file-2.pdf`) when multiple attachments collide on the same sanitised name.

## What your application must still do

- **Sanitise HTML bodies** before rendering `msg.HTMLContent()` in a browser to prevent cross-site scripting (XSS).
- **Scan attachments for malware** (for example with [laravel-go-clamav](https://oss.bowerbird.si/go-clamav/)) before serving or processing untrusted files.
- **Do not trust sender MIME types:** sniff decoded attachment bytes and serve user downloads with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Verify signatures cryptographically:** `SignedMessageString()` and `SignaturePart()` extract the canonical bytes and signature payload for `multipart/signed` messages, but you must pass them to an OpenPGP or S/MIME verifier.
