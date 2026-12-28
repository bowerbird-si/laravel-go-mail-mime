# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-mail-mime v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-mail-mime@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-mail-mime v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-mail-mime v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-mail-mime@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-mail-mime v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-15

### Added

- Framework-free `mailmime` core package porting `zbateson/mail-mime-parser` v4.0.9 (together with `zbateson/mb-wrapper` v3.0.1 and `zbateson/stream-decorators` v3.0.2, licensed `MIT AND BSD-2-Clause`):
  - RFC 5322 / 2822 header parsing (`AddressHeader` including address groups, `DateHeader`, `ParameterHeader`, `SubjectHeader`, `IDHeader`, `ReceivedHeader`, `GenericHeader`), RFC 2047 encoded words, and RFC 2231 parameter continuations and charsets.
  - MIME multipart trees (`multipart/mixed`, `multipart/alternative`, `multipart/related`, `multipart/signed`), Content-ID lookup, `PartFilter` queries, and non-MIME UUEncoded attachment parsing.
  - Transfer encoding decoders/encoders (`base64`, `quoted-printable`, `x-uuencode`, `7bit`/`8bit`/`binary`) and pure-Go charset conversion across ISO-8859, Windows-125x, CJK, KOI8, and UTF encodings.
  - Message editing and re-serialisation (`SetTextPart`, `SetHTMLPart`, `AddAttachmentPart`, `AddAttachmentPartFromFile`, `Remove*`, `SetAsMultipartSigned`, `SetSignature`, exact byte preservation for unmodified parts, collision-safe boundary regeneration, and `SetHeaderChecked`/`AddHeaderChecked`).
  - Untrusted-input resource limits (`MaxInputBytes`, `MaxDecodedBytes`, `MaxPartDepth`, `MaxPartCount`, header counts/bytes/lines/tokens, `MaxCommentDepth`, `StrictLimits`, `StrictCharset`), `SanitizeFilename` / `Part.SafeFilename()`, and `ValidateForForwarding()` / `ExactHeader()`.
  - Verified against 88 shared PHP-generated conformance fixtures (`parity.toml` level `full`: 39 covered, 2 diverged, 0 planned) plus Go fuzz targets.
- Laravel for Go v0.3.0 adapter (`laravelmailmime`) with `Package` registration, `MAIL_MIME_*` configuration, `ParseRequest`, `ParseHTTPRequest`, `ParseUpload`, `ParseStored`, `StorePart`, `StoreAttachment`, and `StoreAttachments`.
- Package documentation (`docs/`) and security threat model (`design/threat-model.md`).
