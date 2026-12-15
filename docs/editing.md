# Editing messages

Build new MIME emails or modify existing parsed messages by updating headers, text and HTML bodies, attachments, child parts, and multipart/signed envelopes.

## Unmodified byte preservation

When a message is parsed from raw bytes and has not been modified, `msg.Bytes()`, `msg.WriteTo(w)`, and `msg.SaveToFile(path)` write the original raw bytes unchanged. Signed messages and non-standard wire formatting stay intact until you mutate the message or one of its parts.

## Setting text and HTML parts

`SetTextPart` and `SetHTMLPart` create or update the inline `text/plain` and `text/html` parts, promoting the message to `multipart/alternative` (or wrapping existing inline siblings in `multipart/related`) automatically:

```go
msg := mailmime.NewMessage()
msg.SetRawHeader(mailmime.HeaderSubject, "Updated Notice")
msg.SetRawHeader(mailmime.HeaderMessageID, "<notice-001@localhost>")

msg.SetTextPart("Plain text body")
msg.SetHTMLPart("<p>HTML body</p>")
wire, err := msg.Bytes()
```

Use `RemoveTextPart(index)`, `RemoveAllTextParts(moveRelated)`, `RemoveHTMLPart(index)`, and `RemoveAllHTMLParts(moveRelated)` to delete content parts. When a `multipart/alternative` drops to a single remaining child, the container collapses automatically.

## Managing attachments and child parts

- `msg.AddAttachmentPart(data, mimeType, mailmime.AttachmentOptions{Filename: "report.pdf"})` promotes a MIME message to `multipart/mixed` if needed and attaches `data` (base64 by default), or appends a UUEncoded part for non-MIME messages.
- `msg.AddAttachmentPartFromFile(path, mimeType, opts...)` reads bounded bytes from disk and defaults `Filename` to the file's basename.
- `msg.RemoveAttachmentPart(index)` removes the attachment at the 0-based index.
- `part.AddChild(child, position...)`, `part.RemovePart(target)`, `part.RemoveAllParts(filter)`, `part.SetContent(data)`, and `part.DetachContent()` manipulate arbitrary MIME trees directly.

## Editing headers

- `part.SetRawHeader(name, value, offset...)` replaces the header at `offset` (default 0) or appends a new one.
- `part.AddRawHeader(name, value)` appends a header without overwriting existing ones of the same name.
- `part.RemoveHeader(name)` deletes all headers matching `name`; `part.RemoveSingleHeader(name, offset...)` deletes one occurrence.

## Multipart/signed envelopes

`msg.SetAsMultipartSigned(micalg, protocol)` moves the message's body and children into the first child part, rewrites any `8bit` transfer encodings to `quoted-printable` (for `text/plain` and `text/html`) or `base64`, sets `Content-Type: multipart/signed`, and creates a signature child part. Read the canonical CRLF-normalised body to sign with `msg.SignedMessageString()`, then install the signature with `msg.SetSignature(sigBody)`.
