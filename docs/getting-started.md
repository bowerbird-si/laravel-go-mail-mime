# Getting started

Install `laravel-go-mail-mime`, parse a raw email message with the framework-free core package, and wire the Laravel for Go adapter into an application.

## Prerequisites

- Go 1.27 or newer
- Laravel for Go `v0.3.0` (only when importing `laravelmailmime`)

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-mail-mime
```

## Parse your first email

The root package `mailmime` has no Laravel dependency. Pass a string, byte slice, `io.Reader`, or file path to parse an RFC 5322 or MIME message:

```go
package mailmime_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-mail-mime"
)

func Example() {
	raw := "Subject: =?UTF-8?Q?Caf=C3=A9_report?=\r\n" +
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
	fmt.Println(msg.Subject())
	fmt.Println(text)
	// Output:
	// Café report
	// Hello from mailmime.
}
```

## Register the Laravel for Go adapter

Register `laravelmailmime.New()` in `laravel.Options.Packages`. The package reads `MAIL_MIME_*` environment variables first and then applies any configure callbacks:

```go
package main

import (
	laravel "go.laravel.com"

	"github.com/bowerbird-si/laravel-go-mail-mime/laravelmailmime"
)

func options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			laravelmailmime.New(func(cfg *laravelmailmime.Config) {
				cfg.MaxInputBytes = 10 << 20
				cfg.MaxDecodedBytes = 5 << 20
				cfg.DefaultFallbackCharset = "UTF-8"
			}),
		},
	}
}
```

Once registered, handlers and jobs call `laravelmailmime.ParseRequest(r)`, `laravelmailmime.ParseUpload(r, upload)`, `laravelmailmime.ParseStored(ctx, path)`, and `laravelmailmime.StoreAttachments(ctx, msg, dir)`.

## Next

- Learn about typed headers, multipart queries, and charsets in [Headers and parts](headers-and-parts.md).
- See full handler and storage examples in the [Cookbook](cookbook.md).
- Tune resource bounds in [Configuration](configuration.md) and review [Security](security.md).
