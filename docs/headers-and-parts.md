# Headers and parts

Read typed RFC 5322 headers, decode RFC 2047 and RFC 2231 values, traverse nested multipart trees, and decode transfer encodings and character sets.

## Typed headers

Header lookups are case-insensitive and ignore hyphens (`Content-Type`, `content-type`, and `ContentType` match the same header). `Part.Header` returns the concrete header type matching the header name:

| Header names | Go type | Key methods |
| --- | --- | --- |
| `From`, `To`, `Cc`, `Bcc`, `Sender`, `Reply-To`, `Resent-*`, `Return-Path`, `Delivered-To` | `*AddressHeader` | `Addresses()`, `Groups()`, `Email()`, `PersonName()`, `HasAddress(email)` |
| `Date`, `Resent-Date`, `Delivery-Date`, `Expires`, `Expiry-Date`, `Reply-By` | `*DateHeader` | `DateTime()` |
| `Content-Type`, `Content-Disposition`, `Received-SPF`, `Authentication-Results`, `DKIM-Signature`, `Autocrypt` | `*ParameterHeader` | `Value()`, `HasParameter(name)`, `ValueFor(name)`, `Parameter(name)` |
| `Message-ID`, `Content-ID`, `In-Reply-To`, `References` | `*IDHeader` | `ID()`, `IDs()` |
| `Received` | `*ReceivedHeader` | `FromName()`, `FromHostname()`, `FromAddress()`, `ByName()`, `ByHostname()`, `ByAddress()`, `ValueFor(clause)`, `DateTime()` |
| `Subject` | `*SubjectHeader` | `Value()` (preserves quotes, parentheses, and backslashes) |
| All other headers | `*GenericHeader` | `Value()`, `DecodedValue()`, `Comments()`, `Parts()` |

Use `Part.HeaderAs(name, kind)` or `ParseHeaderAs(name, value, kind)` to parse a custom header such as `X-Scheduled-At` as a date, address, or parameter header:

```go
h := mailmime.ParseHeaderAs("X-Scheduled-At", "Tue, 15 Dec 2026 10:30:00 +0000", mailmime.HeaderKindDate)
dt := h.(*mailmime.DateHeader).DateTime()
fmt.Println(dt.UTC().Format(time.RFC3339))
```

### RFC 2047 encoded words and RFC 2231 parameters

`AddressHeader`, `ParameterHeader`, `SubjectHeader`, `GenericHeader`, and `IDHeader` decode RFC 2047 `=?charset?Q?...?=` and `=?charset?B?...?=` words automatically, collapsing linear whitespace between adjacent encoded words.

`ParameterHeader` reassembles RFC 2231 continuations (`filename*0`, `filename*1`) and percent-encoded charset/language parameters (`filename*=UTF-8'en'caf%C3%A9.pdf`):

```go
h := mailmime.ParseHeader(
	mailmime.HeaderContentDisposition,
	`attachment; filename*0*=UTF-8''r%C3%A9sum%C3%A9-; filename*1*=2026.txt`,
).(*mailmime.ParameterHeader)
fmt.Println(h.ValueFor("filename")) // résumé-2026.txt
```

## Querying message parts

`Message` embeds `*Part` and exposes shortcuts for common parts:

- `msg.TextContent(index...)` and `msg.HTMLContent(index...)` return UTF-8 decoded inline text/plain and text/html bodies (or `ErrNoContent` if absent).
- `msg.AllAttachmentParts()`, `msg.AttachmentPart(i)`, and `msg.AttachmentCount()` return non-inline attachments and inline non-text parts while excluding signature parts and children inside attached multiparts.
- `msg.PartByContentID(cid)` looks up inline resources referenced by `<img src="cid:...">` (angle brackets optional).
- `msg.AllParts(filter)` and `msg.PartCount(filter)` search the tree in self-first pre-order using built-in filters: `FilterAttachment()`, `FilterContentType(ct)`, `FilterInlineContentType(ct)`, `FilterDisposition(disp, includeMultipart, includeSigned)`, and `FilterHeaderValue(name, val)`.

## Transfer encodings and charsets

- `part.BinaryContent()` decodes `base64`, `quoted-printable`, `x-uuencode` (including `uue`, `x-uue`, `uuencode`), and passes through `7bit`, `8bit`, and `binary` without charset conversion.
- `part.Content()` and `part.ContentWithCharset(cs)` apply transfer-encoding decoding followed by pure-Go charset conversion via `golang.org/x/text/encoding` and `MbWrapper` charset aliases (`ISO-8859-1..16`, `Windows-1250..1258`, `Shift_JIS`/`CP932`, `EUC-JP`, `ISO-2022-JP`, `EUC-KR`, `GB18030`/`GBK`, `Big5`, `KOI8-R`/`KOI8-U`, `UTF-7`, `UTF-16`, `UTF-32`).
- Call `part.SetCharsetOverride("UTF-8")` when a sender declares the wrong charset on a part.
