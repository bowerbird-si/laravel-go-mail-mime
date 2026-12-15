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
| Input memory exhaustion | Multi-gigabyte HTTP request body or stored email file | `Parser.Parse` reads at most `MaxInputBytes` (default 50 MiB) using an overflow-safe bounded read and excess-byte probe, returning `ErrInputTooLarge`. `Parse` buffers the raw input in memory and `ParseBytes` takes an owned copy. |
| Multipart nesting bomb / stack overflow | Hundreds or thousands of nested `multipart/*` boundaries | Stops creating children at `MaxPartDepth` (default 256), recording `ErrMaxDepthExceeded` (or returning it immediately when `StrictLimits` is true). |
| Part count flood | Thousands of sibling MIME or UUEncoded parts | Stops creating MIME or UUEncoded parts at `MaxPartCount` (default 1000) as parts are discovered, recording `ErrMaxPartsExceeded`. |
| Header count, byte, or line flood | Millions of headers, giant folded headers, or megabyte single lines | `parseHeaders` enforces per-part `MaxHeaderCount` (1000), `MaxHeaderBytes` (1 MiB), `MaxHeaderLineBytes` (4095), and message-wide `MaxMessageHeaderCount` (50000) and `MaxMessageHeaderBytes` (8 MiB), discarding excess headers cleanly up to the blank line so they are not mistaken for body content. |
| Header parser CPU / stack amplification | Deeply nested RFC 5322 comments `((((...))))`, nested address groups, trailing escapes, or repeated malformed `=?` prefixes | `scanComment` bounds comment nesting to `MaxCommentDepth` (default 32) iteratively; address groups disallow nesting (depth 1); RFC 2047 scanning uses a linear prefix matcher (`matchMimeWordAt`); every scanner loop advances monotonically and charges `MaxHeaderTokenCount` (20000) and message-wide `MaxMessageHeaderTokenCount` (250000) independently. |
| Transfer-encoding and charset expansion bomb | Crafted base64, quoted-printable, uuencode (including forged short lines), UTF-7, or single-byte-to-UTF-8 payloads | `decodeTransferEncoding` and `ConvertCharset` cap initial allocations, decode base64/UTF-7/x-text streams incrementally in bounded chunks, validate UUEncoded line data lengths, and return `ErrDecodedSizeLimit` at `MaxDecodedBytes` (default 25 MiB). `Content()`, `SaveContent()`, and `StorePart` materialise decoded part bytes within that per-part ceiling; `StoreAttachments` also enforces `MaxDecodedBytes` as an aggregate batch cap. |
| Inspection vs forwarding ambiguity | Duplicate or punctuation-mangled structural headers (`Content_Type`), or forwarding untouched bytes after a limit breach | Untouched `Bytes()` / `WriteTo()` returns raw wire bytes verbatim for signature preservation. Callers that inspect and forward raw bytes should call `ValidateForForwarding()` (checking `IsIncomplete()` and `HasAmbiguousStructuralHeaders()`) and may use `ExactHeader()` / `ExactHeaders()` for strict wire-name lookup. |
| Path traversal, device names, and storage overwrite via attachment filename | `filename="../../etc/cron.d/job"`, `C:\Windows\CON.txt`, NUL/CRLF, bidi overrides, Windows-invalid characters, or colliding basenames | `Part.Filename()` returns the decoded header filename for PHP parity; `Part.SafeFilename()` and `SanitizeFilename()` strip NUL, controls, bidi overrides, Windows drive prefixes, slashes/backslashes, and `.`/`..`, replace Windows-invalid characters, prefix Windows reserved device names, and truncate to `<= 255` UTF-8 bytes. `StoreAttachments` deduplicates basenames within one call while preserving the 255-byte ceiling; callers sharing a disk across messages must pass a fresh per-message directory because storage puts overwrite existing keys. |
| Header injection and boundary smuggling on edited messages | Untrusted metadata copied into headers or edited child content containing `--<boundary>` | `SetHeaderChecked()` / `AddHeaderChecked()` / `ValidateHeader()` validate RFC 5322 field names and reject NUL and bare CR/LF (allowing only legal continuation folds); `SetRawHeader()` / `AddRawHeader()` remain trusted-wire PHP-parity APIs. Modified multipart serialisation validates RFC 2046 boundaries and automatically regenerates a collision-free boundary if any child or preamble contains `--<boundary>`. |
| SSRF / external resource fetching | `message/external-body`, `Content-Base`, `Content-Location`, or HTML `<img src="http://...">` | Zero network clients or URL fetchers exist in the package; external references are returned as inert strings only. |
| Charset confusion / DoS on unknown charsets | Declared `charset=X-BOGUS` or crafted multibyte streams | Unknown charsets return `ErrUnsupportedCharset` in strict mode or record an error and return raw bytes in default mode; `golang.org/x/text/encoding` handles multibyte decoding in pure Go without CGo. |

## Verification

- Unit tests in `security_test.go` and `gate_regressions_test.go` exercise resource limits, trailing-backslash termination, linear header scaling, UU line validation, exact forwarding validation, checked headers, boundary collision regeneration, UTF-7 chunk bounds, `math.MaxInt64` reader bounds, and `SanitizeFilename` edge cases.
- Adapter tests in `laravelmailmime/mailmime_test.go` verify bounded HTTP body parsing, traversal rejection in `StoreAttachment`/`StorePart`, duplicate 255-byte filename deduplication, aggregate batch decoded-byte budgets, and multipart entity export.
- Go native fuzz targets in `fuzz_test.go` (`FuzzParse` including edited re-serialization, `FuzzParseHeader`, `FuzzSanitizeFilename`) run with tight limits against committed seeds in `testdata/fuzz/`.

## Residual application responsibilities

- **Single-goroutine ownership:** A parsed `*Message` and its `*Part` tree populate lazy header caches and diagnostics on demand; callers sharing one parsed message across goroutines must synchronise access externally.
- **Per-message storage directories:** `laravelmailmime.StoreAttachment` and `StoreAttachments` overwrite existing objects at the target key; pass a unique application-generated directory per message (such as a UUID) on shared disks.
- **HTML sanitisation:** `HTMLContent()` returns decoded HTML verbatim; applications must sanitise HTML before rendering it in a browser.
- **Malware scanning:** scan decoded attachments (for example with ClamAV) before serving or processing untrusted files.
- **Content-Type verification:** declared MIME types come from the sender; sniff decoded bytes and serve downloads with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Cryptographic signature verification:** `multipart/signed` helpers expose the canonical CRLF-normalised signed body and signature part, but do not perform PGP or S/MIME cryptographic verification themselves.
