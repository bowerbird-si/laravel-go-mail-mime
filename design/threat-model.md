# Threat model: `laravel-go-mail-mime`

This document describes the trust boundaries, attacker capabilities, mitigations,
and residual application responsibilities for `github.com/bowerbird-si/laravel-go-mail-mime`
and its Laravel for Go adapter (`laravelmailmime`).

## Scope and assets

- **Core package (`mailmime`):** parses untrusted RFC 5322 / MIME and non-MIME
  UUEncoded email byte streams, decodes headers (RFC 2047, RFC 2231), decodes
  transfer encodings (base64, quoted-printable, uuencode), converts character
  sets, edits message trees, and serialises messages.
- **Laravel for Go adapter (`laravelmailmime`):** reads raw emails from HTTP
  request bodies, multipart file uploads, and Laravel `storage.Disk` files, and
  writes decoded parts or attachments back to `storage.Disk`.
- **Assets protected:** process memory and CPU availability, filesystem and
  object-storage path integrity, header framing integrity on re-serialised
  messages, and network isolation (no outbound requests).

## Trust boundaries

1. **Raw email input (`io.Reader`, `[]byte`, HTTP body, upload, stored `.eml`):**
   fully attacker-controlled bytes. May contain arbitrary binary data, malformed
   headers, deeply nested boundaries, forged filenames, or invalid character
   encodings.
2. **Attachment metadata (`filename`, `name`, `Content-Type`, `Content-ID`):**
   attacker-controlled strings. Must never be treated as trusted filesystem
   paths, storage keys, or safe MIME types for browser rendering.
3. **Storage paths (`dir`, `destPath` passed to `laravelmailmime`):**
   caller-supplied relative prefixes combined with sanitised attachment
   basenames; still validated against traversal (`..`), leading slashes,
   backslashes, and NUL bytes.

## Threats and mitigations

| Threat | Attack vector | Mitigation in code |
| --- | --- | --- |
| Input memory exhaustion | Multi-gigabyte HTTP request body or stored email file | `Parser.Parse` wraps `r` in `io.LimitReader(r, MaxInputBytes+1)` (default 50 MiB) and returns `ErrInputTooLarge`. |
| Multipart nesting bomb / stack overflow | Hundreds or thousands of nested `multipart/*` boundaries | `MimeParserService` equivalent stops creating children at `MaxPartDepth` (default 256), recording `ErrMaxDepthExceeded` (or returning it when `StrictLimits` is true). |
| Part count flood | Thousands of sibling MIME or UUEncoded parts | Stops creating parts at `MaxPartCount` (default 1000), recording `ErrMaxPartsExceeded`. |
| Header count, byte, or line flood | Millions of headers, giant folded headers, or megabyte single lines | `parseHeaders` enforces per-part `MaxHeaderCount` (1000), `MaxHeaderBytes` (1 MiB), `MaxHeaderLineBytes` (4095), and message-wide `MaxMessageHeaderCount` (50000) and `MaxMessageHeaderBytes` (8 MiB), discarding excess headers cleanly up to the blank line so they are not mistaken for body content. |
| Header parser CPU / stack amplification | Deeply nested RFC 5322 comments `((((...))))` or huge token lists in `Address`/`Parameter`/`Received` headers | `scanComment` bounds comment nesting to `MaxCommentDepth` (default 32) without recursion; `headerScanContext` caps tokens at `MaxHeaderTokenCount` (20000) and message-wide `MaxMessageHeaderTokenCount` (250000). |
| Transfer-encoding and charset expansion bomb | Crafted base64, quoted-printable, uuencode, or single-byte-to-UTF-8 payloads expanding past memory budgets | `decodeTransferEncoding` and `ConvertCharset` enforce `MaxDecodedBytes` (default 25 MiB) incrementally and return `ErrDecodedSizeLimit` before buffering unbounded output. |
| Path traversal and control-char injection via attachment filename | `filename="../../etc/cron.d/job"`, `C:\Windows\evil.exe`, embedded NUL or CRLF, bidi override characters, duplicate attachment names | `Part.SafeFilename()` and `SanitizeFilename()` strip NUL, control chars, bidi overrides, Windows drive prefixes, slashes, backslashes, and `.`/`..`, returning a single UTF-8 basename <= 255 bytes. `StoreAttachments` deduplicates colliding basenames (`name-2.ext`) and validates storage directories/paths. |
| Header injection on edited messages | Caller passes CR/LF or quotes in `mimeType`, `charset`, `filename`, `micalg`, or `protocol` | `sanitizeHeaderToken` and `sanitizeHeaderParamValue` strip ASCII control chars and escape quotes/backslashes before writing headers. |
| SSRF / external resource fetching | `message/external-body`, `Content-Base`, `Content-Location`, or HTML `<img src="http://...">` | Zero network clients or URL fetchers exist in the package; external references are returned as inert strings only. |
| Charset confusion / DoS on unknown charsets | Declared `charset=X-BOGUS` or crafted multibyte streams | Unknown charsets return `ErrUnsupportedCharset` in strict mode or record an error and return raw bytes in default mode; `golang.org/x/text/encoding` handles multibyte decoding in pure Go without CGo. |

## Verification

- Unit tests in `security_test.go` exercise every resource limit (`MaxInputBytes`,
  `MaxPartDepth`, `MaxPartCount`, `MaxHeaderCount`, `MaxHeaderBytes`,
  `MaxDecodedBytes` for base64 and charset expansion, `MaxCommentDepth`,
  `StrictCharset`, `StrictLimits`) and `SanitizeFilename` edge cases.
- Adapter tests in `laravelmailmime/mailmime_test.go` verify bounded HTTP body
  parsing, traversal rejection in `StoreAttachment`/`StorePart`, and duplicate
  filename deduplication in `StoreAttachments`.
- Go native fuzz targets in `fuzz_test.go` (`FuzzParse`, `FuzzParseHeader`,
  `FuzzSanitizeFilename`) run with tight limits and check no panics, no
  unbounded allocations, and strict filename invariants.

## Residual application responsibilities

- **HTML sanitisation:** `HTMLContent()` returns decoded HTML verbatim; applications
  must sanitise HTML before rendering it in a browser.
- **Malware scanning:** scan decoded attachments (for example with ClamAV) before
  serving or processing untrusted files.
- **Content-Type verification:** declared MIME types come from the sender; sniff
  decoded bytes and serve downloads with `Content-Disposition: attachment` and
  `X-Content-Type-Options: nosniff`.
- **Cryptographic signature verification:** `multipart/signed` helpers expose the
  canonical CRLF-normalised signed body and signature part, but do not perform
  PGP or S/MIME cryptographic verification themselves.
