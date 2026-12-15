# Cookbook

End-to-end recipes for inbound email webhooks, parsing stored `.eml` files from Laravel storage, rewriting messages, and handling legacy encodings.

## Inbound email webhook to Laravel storage

**Goal:** Accept a raw `message/rfc822` webhook body, reject oversized payloads with HTTP 413, and save every attachment to Laravel storage with sanitised, collision-safe filenames.

**Setup:** Register `laravelmailmime.New()` in `laravel.Options.Packages` and mount a POST route.

```go
route.Post("/inbound", func(r *web.Request) *web.Response {
	msg, err := laravelmailmime.ParseRequest(r)
	if err != nil {
		if errors.Is(err, mailmime.ErrInputTooLarge) {
			return web.Text("message too large").WithStatus(http.StatusRequestEntityTooLarge)
		}
		return web.Text(err.Error()).WithStatus(http.StatusBadRequest)
	}
	stored, err := laravelmailmime.StoreAttachments(r, msg, "inbound/42")
	if err != nil {
		return web.Text(err.Error()).WithStatus(http.StatusInternalServerError)
	}
	return web.JSON(map[string]any{
		"subject": msg.Subject(),
		"files":   stored,
	})
})
```

**How it works and pitfalls:** `ParseRequest` bounds body reads to `MaxInputBytes` so a hostile webhook cannot exhaust memory. `StoreAttachments` derives basenames with `Part.SafeFilename()`, strips traversal segments (`../../etc/invoice.pdf` becomes `invoice.pdf`), and appends `-2`, `-3`, etc. within a single call when two attachments share the same sanitised name (staying within 255 UTF-8 bytes). Because storage writes overwrite existing objects at the same key, always pass a fresh per-message directory (such as `inbound/<message-id>`) rather than reusing one directory across messages.

## Parse a stored `.eml` file and extract one attachment

**Goal:** Read a raw email already saved on a Laravel storage disk (local or S3) and extract a single attachment to a per-message storage directory without writing temporary files onto local disk.

```go
msg, err := laravelmailmime.ParseStored(ctx, "raw/msg-1.eml")
if err != nil {
	return err
}
if msg.AttachmentCount() == 0 {
	return nil
}
info, err := laravelmailmime.StoreAttachment(ctx, msg.AttachmentPart(0), "extracted/msg-1")
if err != nil {
	return err
}
fmt.Printf("saved %s (%d bytes, %s)\n", info.Path, info.Size, info.ContentType)
```

**How it works and pitfalls:** `ParseStored` opens `disk.ReadStream(ctx, path)` and always closes it before returning. Pass a specific disk with `ParseStoredOn(ctx, disk, path)` and `StoreAttachmentOn(ctx, disk, part, dir)` when working across multiple configured disks.

## Parse an uploaded `.eml` file from a form

**Goal:** Validate a multipart form upload and inspect the email inside the uploaded file.

```go
type emlUploadForm struct {
	Email *web.Upload `json:"email"`
}

func (f *emlUploadForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required))
}

route.Post("/upload", func(r *web.Request) *web.Response {
	form, err := r.Validate[emlUploadForm]()
	if err != nil {
		return web.Fail(err)
	}
	msg, err := laravelmailmime.ParseUpload(r, form.Email)
	if err != nil {
		return web.Text(err.Error()).WithStatus(http.StatusBadRequest)
	}
	return web.JSON(map[string]any{
		"subject":     msg.Subject(),
		"attachments": msg.AttachmentCount(),
	})
})
```

## Rewrite a parsed message and strip HTML

**Goal:** Load a parsed `multipart/alternative` message, drop the HTML alternative while keeping attachments, add a custom header, and serialise back to RFC 5322 bytes.

```go
msg, err := mailmime.ParseBytes(rawEmail)
if err != nil {
	return nil, err
}
msg.RemoveAllHTMLParts(true)
msg.SetRawHeader("X-Processed", "plain-only")
return msg.Bytes()
```

**How it works and pitfalls:** Passing `true` to `RemoveAllHTMLParts` moves non-HTML inline siblings (such as related images) under the message instead of discarding them. If no mutations are made, `msg.Bytes()` returns the original parsed bytes verbatim.

## Override a misdeclared charset on legacy mail

**Goal:** Decode a message whose sender declared `charset=ASCII` or omitted `charset` when the bytes are actually `ISO-8859-1` or `UTF-8`.

```go
parser := mailmime.NewParser(mailmime.WithDefaultFallbackCharset("UTF-8"))
msg, err := parser.ParseString(raw)
if err != nil {
	return "", err
}
if part := msg.TextPart(); part != nil {
	part.SetCharsetOverride("ISO-8859-1")
}
return msg.TextContent()
```
