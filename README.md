# laravel-go-mail-mime

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-mail-mime/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-mail-mime/actions/workflows/ci.yml) [![status: pre-release](https://img.shields.io/badge/status-pre--release-orange?style=flat)](#status-and-licence) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://github.com/bowerbird-si/laravel-go-mail-mime/blob/main/docs/index.md) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2088%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-2-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--2--Clause-blue?style=flat)](#status-and-licence)
<!-- /kit:badges -->

Go port of [`zbateson/mail-mime-parser`](https://github.com/zbateson/mail-mime-parser): streaming MIME email parser and message editor.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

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
| full | 41 | 40 | 1 | 0 | 88 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-mail-mime/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **PHP-DI container overrides and Composer plugin discovery (`parser.di_plugins`):** Go configures `Parser` instances through functional options (`WithLimits`, `WithDefaultFallbackCharset`, `WithStrictCharset`, `WithStrictLimits`) and registers defaults with Laravel for Go via `laravelmailmime.New(...)` instead of PHP-DI and Composer plugin auto-discovery.
- **Additional input and decoded-size bounds:** `Parser` caps raw input reads (`MaxInputBytes`, default 50 MiB) and decoded part reads (`MaxDecodedBytes`, default 25 MiB) to bound memory use on untrusted messages.
- **Filename sanitisation helper:** `Part.Filename()` preserves PHP's `getFilename()` output for parity, while `Part.SafeFilename()` and `SanitizeFilename()` strip path separators, NUL bytes, control characters, and traversal segments before writing attachments to disk or object storage.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-mail-mime/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-mail-mime` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
26 tests · 88 PHP fixtures · 3 fuzz targets (counted by `kit readme`)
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

Based on [zbateson/mail-mime-parser](https://github.com/zbateson/mail-mime-parser), [zbateson/mb-wrapper](https://github.com/zbateson/mb-wrapper), and [zbateson/stream-decorators](https://github.com/zbateson/stream-decorators). Their BSD-2-Clause licence notices are in [NOTICE](NOTICE) and [LICENSES/BSD-2-Clause.txt](LICENSES/BSD-2-Clause.txt).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-2-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
