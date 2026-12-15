# Security

Review the trust boundaries, enforced parser bounds, filename sanitisation guarantees, and application responsibilities when handling untrusted email input.

Email messages are untrusted input from remote senders. `laravel-go-mail-mime` enforces defensive bounds by default and performs no outbound network requests. See the full [threat model](../design/threat-model.md) and [security policy](../SECURITY.md) for vulnerability reporting.

## Limits enforced by the package

- **Input size (`MaxInputBytes`, default 50 MiB):** `Parser.Parse` reads at most `MaxInputBytes` bytes into an owned in-memory buffer and returns `ErrInputTooLarge` if any additional byte exists.
- **Decoded expansion (`MaxDecodedBytes`, default 25 MiB):** `base64`, `quoted-printable`, `x-uuencode`, UTF-7, and charset conversions enforce `MaxDecodedBytes` per operation and return `ErrDecodedSizeLimit` on overflow. `Content()`, `SaveContent()`, and `StorePart` materialise decoded bytes in memory within that ceiling, and `StoreAttachments` enforces `MaxDecodedBytes` across the aggregate batch.
- **Multipart nesting and part count (`MaxPartDepth` 256, `MaxPartCount` 1000):** stops creating child parts (MIME and UUEncoded) as limits are reached and records `ErrMaxDepthExceeded` or `ErrMaxPartsExceeded` (or fails `Parse` directly when `StrictLimits` is true).
- **Header budgets (`MaxHeaderCount` 1000, `MaxHeaderBytes` 1 MiB, `MaxMessageHeaderCount` 50000, `MaxMessageHeaderBytes` 8 MiB, `MaxHeaderLineBytes` 4095):** discards excess headers cleanly through the end of the header block so they cannot be smuggled into the body.
- **Comment and token limits (`MaxCommentDepth` 32, `MaxHeaderTokenCount` 20000, `MaxMessageHeaderTokenCount` 250000):** prevents stack overflow or CPU exhaustion on deeply nested RFC 5322 comments, nested address groups, and pathological header values. Under `StrictLimits`, header token exhaustion surfaces directly from `Parse`.
- **No external references:** `message/external-body`, `Content-Base`, `Content-Location`, and links inside HTML parts are never fetched.

## Inspecting, forwarding, and editing safely

- **Forwarding raw bytes:** Untouched parts serialise their original wire bytes verbatim so DKIM and S/MIME signatures remain intact. Before forwarding a message you inspected for policy or malware, call `msg.ValidateForForwarding()` to confirm the parse was complete (`!msg.IsIncomplete()`) and contains no duplicate or punctuation-mangled structural headers (`!msg.HasAmbiguousStructuralHeaders()`). Use `ExactHeader()` / `ExactHeaders()` when you need exact ASCII case-insensitive wire-name lookup.
- **Editing headers from untrusted metadata:** `SetRawHeader()` and `AddRawHeader()` are trusted-wire PHP-parity APIs. When populating headers from untrusted strings, use `SetHeaderChecked()` or `AddHeaderChecked()`, which validate RFC 5322 field names and reject NUL and illegal CR/LF line breaks.
- **Multipart boundary safety:** When serialising an edited multipart container, `WriteTo` / `Bytes` validates the boundary and automatically regenerates a collision-free boundary if any child or preamble contains `--<boundary>`.
- **Single-goroutine ownership:** A parsed `*Message` populates lazy header caches on demand. Synchronise externally if sharing a parsed message across goroutines.

## Attachment filename sanitisation

`part.Filename()` returns the decoded header filename from `Content-Disposition` or `Content-Type` for PHP parity. Never pass `part.Filename()` directly to `os.Create`, `filepath.Join`, or a storage disk.

Use `part.SafeFilename()` or `mailmime.SanitizeFilename(name)` instead:

- strips NUL bytes, ASCII and Unicode control characters, and bidi override characters;
- splits on both `/` and `\` and strips Windows drive prefixes (`C:`), keeping only the last safe component;
- replaces Windows-invalid characters (`<`, `>`, `:`, `"`, `|`, `?`, `*`) and prefixes Windows reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1`-`COM9`, `LPT1`-`LPT9`);
- removes `.`, `..`, leading dots, and trailing dots or spaces;
- caps output length to 255 valid UTF-8 bytes while preserving short extensions.

`laravelmailmime.StoreAttachment` and `StoreAttachments` always use `SafeFilename()` and reject traversal paths in the destination directory. `StoreAttachments` deduplicates colliding basenames within a single call (`file-2.pdf`, staying within 255 UTF-8 bytes) and enforces an aggregate decoded-byte ceiling. Storage writes overwrite any pre-existing object at the same key, so always pass a fresh application-generated directory per message (for example, `inbound/<message-uuid>`) when sharing a disk across messages.

## What your application must still do

- **Sanitise HTML bodies** before rendering `msg.HTMLContent()` in a browser to prevent cross-site scripting (XSS).
- **Scan attachments for malware** (for example with [laravel-go-clamav](https://oss.bowerbird.si/go-clamav/)) before serving or processing untrusted files.
- **Do not trust sender MIME types:** sniff decoded attachment bytes and serve user downloads with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Verify signatures cryptographically:** `SignedMessageString()` and `SignaturePart()` extract the canonical bytes and signature payload for `multipart/signed` messages, but you must pass them to an OpenPGP or S/MIME verifier.
