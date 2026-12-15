# Migrating from PHP

Map `zbateson/mail-mime-parser` v4.0.9 classes, methods, and options to `laravel-go-mail-mime` and review every deliberate difference from PHP.

## Before and after

PHP (`zbateson/mail-mime-parser`):

```php
use ZBateson\MailMimeParser\MailMimeParser;
use ZBateson\MailMimeParser\Header\HeaderConsts;

$parser = new MailMimeParser();
$message = $parser->parse($raw, false);

$from = $message->getHeaderValue(HeaderConsts::FROM);
$subject = $message->getSubject();
$text = $message->getTextContent();
$att = $message->getAttachmentPart(0);
$att->saveContent('out.bin');
```

Go (`laravel-go-mail-mime`):

```go
parser := mailmime.NewParser()
msg, err := parser.ParseString(raw)
if err != nil {
	return err
}

from := msg.HeaderValue(mailmime.HeaderFrom)
subject := msg.Subject()
text, err := msg.TextContent()
att := msg.AttachmentPart(0)
err = att.SaveContentToFile("out.bin")
```

## API mapping

| PHP (`zbateson/mail-mime-parser` 4.0.9) | Go (`mailmime`) |
| --- | --- |
| `new MailMimeParser()` / `Message::from($s, false)` | `mailmime.NewParser()` / `mailmime.ParseString(s)` |
| `$parser->parse($handle, false)` | `parser.Parse(r)` / `mailmime.Parse(r)` |
| `HeaderConsts::FROM`, `HeaderConsts::CONTENT_TYPE` | `mailmime.HeaderFrom`, `mailmime.HeaderContentType` |
| `$msg->getHeader($name, $offset)` | `msg.Header(name, offset...)` |
| `$msg->getHeaderAs($name, AddressHeader::class)` | `msg.HeaderAs(name, mailmime.HeaderKindAddress)` |
| `$msg->getHeaderValue($name, $default)` | `msg.HeaderValue(name, default...)` |
| `$msg->getHeaderParameter($hdr, $param, $default)` | `msg.HeaderParameter(hdr, param, default...)` |
| `$msg->getAllHeaders()` / `getRawHeaders()` | `msg.AllHeaders()` / `msg.RawHeaders()` |
| `$msg->setRawHeader()` / `addRawHeader()` / `removeHeader()` | `msg.SetRawHeader()` / `AddRawHeader()` / `RemoveHeader()` |
| `$msg->getSubject()` / `getMessageId()` | `msg.Subject()` / `msg.MessageID()` |
| `$msg->getTextContent()` / `getHtmlContent()` | `msg.TextContent()` / `msg.HTMLContent()` |
| `$msg->getTextStream()` / `getHtmlStream()` | `msg.TextReader()` / `msg.HTMLReader()` |
| `$msg->getAllAttachmentParts()` / `getAttachmentPart($i)` | `msg.AllAttachmentParts()` / `msg.AttachmentPart(i)` |
| `$part->getBinaryContentStream()` / `saveContent($dst)` | `part.BinaryContentReader()` / `part.SaveContent(w)` |
| `$part->getFilename()` | `part.Filename()` (raw) / `part.SafeFilename()` (sanitised) |
| `$part->setCharsetOverride($cs, $onlyIfNone)` | `part.SetCharsetOverride(cs, onlyIfNone...)` |
| `$part->getPartByContentId($cid)` | `part.PartByContentID(cid)` |
| `PartFilter::fromAttachmentFilter()` / `fromContentType()` | `mailmime.FilterAttachment()` / `mailmime.FilterContentType()` |
| `$msg->setTextPart()` / `setHtmlPart()` | `msg.SetTextPart()` / `msg.SetHTMLPart()` |
| `$msg->removeAllTextParts()` / `removeAllHtmlParts()` | `msg.RemoveAllTextParts()` / `msg.RemoveAllHTMLParts()` |
| `$msg->addAttachmentPart()` / `removeAttachmentPart()` | `msg.AddAttachmentPart()` / `msg.RemoveAttachmentPart()` |
| `$msg->setAsMultipartSigned()` / `setSignature()` | `msg.SetAsMultipartSigned()` / `msg.SetSignature()` |
| `$msg->getSignedMessageAsString()` | `msg.SignedMessageString()` |
| `(string) $msg` / `$msg->save($dst)` | `msg.String()` / `msg.Bytes()` / `msg.Save(w)` |
| `$msg->getAllErrors()` / `hasAnyErrors()` | `msg.AllErrors()` / `msg.HasAnyErrors()` |

## Deliberate differences from PHP

1. **Bounded in-memory buffering (`parser.parse_stream`):** PHP keeps an open seekable stream handle and decodes part bodies lazily on read. Go's `Parser.Parse(r)` accepts any `io.Reader` and `ParseFile(path)` opens a file, but buffers raw input up to `MaxInputBytes` (default 50 MiB) and materialises decoded part content up to `MaxDecodedBytes` (default 25 MiB) in memory, returning `ErrInputTooLarge` or `ErrDecodedSizeLimit` on overflow.
2. **PHP-DI and Composer plugin discovery (`parser.di_plugins`):** PHP configures `MailMimeParser` via a PHP-DI container and auto-discovers S/MIME or GPG Composer plugins. Go replaces this with explicit `Parser` options (`WithLimits`, `WithDefaultFallbackCharset`, `WithStrictCharset`, `WithStrictLimits`) and Laravel for Go package registration (`laravelmailmime.New(...)`).
3. **Filename sanitisation:** `part.Filename()` returns the parsed header filename for parity with PHP's `getFilename()`, while `part.SafeFilename()` and `mailmime.SanitizeFilename()` provide a safe single basename used automatically by `laravelmailmime.StoreAttachment` and `StoreAttachments`.
4. **Security inspection and checked header edits:** `ValidateForForwarding()`, `IsIncomplete()`, `HasAmbiguousStructuralHeaders()`, `ExactHeader()`, `SetHeaderChecked()`, and `AddHeaderChecked()` let security-sensitive applications verify complete, unambiguous parses before forwarding raw wire bytes and prevent header injection when editing from untrusted input.
5. **Go error returns instead of nullable strings:** `TextContent()`, `HTMLContent()`, `Content()`, and `BinaryContent()` return `(value, error)` with `ErrNoContent` when a part has no body, allowing callers to distinguish missing content from decoded-size or charset errors.
