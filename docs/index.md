# laravel-go-mail-mime

Go port of [`zbateson/mail-mime-parser`](https://github.com/zbateson/mail-mime-parser): streaming MIME email parser and message editor for Go and Laravel for Go.

It parses RFC 5322 and MIME messages, decodes RFC 2047 encoded words and RFC 2231 parameters, traverses multipart and UUEncoded part trees, edits and re-serialises messages, and ships a framework-free core package (`mailmime`) alongside a Laravel for Go adapter (`laravelmailmime`).

| If you want to... | Read |
| --- | --- |
| Install the module and parse your first email | [Getting started](getting-started.md) |
| Work with headers, multipart trees, filters, encodings, and charsets | [Headers and parts](headers-and-parts.md) |
| Build, edit, sign, and re-serialise MIME messages | [Editing messages](editing.md) |
| Configure resource limits, charsets, and Laravel for Go settings | [Configuration](configuration.md) |
| Follow end-to-end recipes for webhooks, stored mail, and attachments | [Cookbook](cookbook.md) |
| Map PHP `zbateson/mail-mime-parser` calls and differences to Go | [Migrating from PHP](migrating-from-php.md) |
| Diagnose size limits, charset errors, or malformed input issues | [Troubleshooting](troubleshooting.md) |
| Review trust boundaries, resource bounds, and filename safety | [Security](security.md) |

See the [README](../README.md#differences-from-php) for the summary of deliberate differences from the PHP package.

Community package, not affiliated with Laravel.
