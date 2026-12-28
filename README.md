# laravel-go-mail-mime

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-mail-mime/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-mail-mime/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-mail-mime) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-mail-mime/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2088%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-2-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--2--Clause-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`zbateson/mail-mime-parser`](https://github.com/zbateson/mail-mime-parser): MIME email parser and message editor.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** alpha (`v0.1.0`).

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-mail-mime
```

```go
package mailmime_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-mail-mime"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	raw := "From: Alice <alice@example.com>\r\n" +
		"Subject: =?UTF-8?Q?Caf=C3=A9_report?=\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Hello from mailmime."

	msg, err := mailmime.ParseString(raw)
	if err != nil {
		panic(err)
	}
	text, err := msg.TextContent()
	if err != nil {
		panic(err)
	}
	fmt.Println(msg.HeaderValue(mailmime.HeaderFrom))
	fmt.Println(msg.Subject())
	fmt.Println(text)
	// Output:
	// alice@example.com
	// Café report
	// Hello from mailmime.
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [zbateson/mail-mime-parser](https://github.com/zbateson/mail-mime-parser) 4.0.9 (commit `19fe2c11fd25`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 41 | 39 | 2 | 0 | 88 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-mail-mime/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **Bounded in-memory buffering (`parser.parse_stream`):** `Parser.Parse` accepts any `io.Reader` and `ParseFile` opens a file, but Go reads raw input into a bounded in-memory buffer (`MaxInputBytes`, default 50 MiB) and materialises decoded part content up to `MaxDecodedBytes` (default 25 MiB) rather than holding an open seekable file stream and decoding lazily on demand.
- **PHP-DI container overrides and Composer plugin discovery (`parser.di_plugins`):** Go configures `Parser` instances through functional options (`WithLimits`, `WithDefaultFallbackCharset`, `WithStrictCharset`, `WithStrictLimits`) and registers defaults with Laravel for Go via `laravelmailmime.New(...)` instead of PHP-DI and Composer plugin auto-discovery.
- **Filename sanitisation helper:** `Part.Filename()` preserves PHP's `getFilename()` output for parity, while `Part.SafeFilename()` and `SanitizeFilename()` strip path separators, NUL bytes, control characters, bidi overrides, Windows-invalid characters, reserved device names, and traversal segments before writing attachments to disk or object storage.
- **Security inspection and checked header edits:** `Part.ValidateForForwarding()`, `Part.IsIncomplete()`, `Part.HasAmbiguousStructuralHeaders()`, `Part.ExactHeader()`, `Part.SetHeaderChecked()`, and `Part.AddHeaderChecked()` let security-sensitive callers verify complete, unambiguous parses before forwarding raw wire bytes and reject header injection on edits.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-mail-mime/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-mail-mime` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
40 tests · 88 PHP fixtures · 3 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-mail-mime`](https://github.com/bowerbird-si/laravel-rust-mail-mime): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Translated from and based on [zbateson/mail-mime-parser](https://github.com/zbateson/mail-mime-parser), [zbateson/mb-wrapper](https://github.com/zbateson/mb-wrapper), and [zbateson/stream-decorators](https://github.com/zbateson/stream-decorators) (all BSD-2-Clause). Original Go code and the Laravel for Go adapter are licensed under MIT; translated parser and helper logic carries the upstream BSD-2-Clause terms — see [NOTICE](NOTICE) and [LICENSES/BSD-2-Clause.txt](LICENSES/BSD-2-Clause.txt).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-2-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
