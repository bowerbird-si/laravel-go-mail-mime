// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// Bytes serializes this part (headers, content, and children) into RFC 5322 /
// MIME bytes. If the part was parsed and has not been modified, the original
// raw bytes are returned verbatim so signed messages remain intact
// (PHP equivalent: IMessagePart::getStream / __toString).
func (p *Part) Bytes() ([]byte, error) {
	if p == nil {
		return nil, nil
	}
	var buf bytes.Buffer
	if _, err := p.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// String serializes this part to a string (PHP equivalent: IMessagePart::__toString).
func (p *Part) String() string {
	b, err := p.Bytes()
	if err != nil {
		return ""
	}
	return string(b)
}

// WriteTo writes the serialized representation of this part to w, implementing
// [io.WriterTo].
func (p *Part) WriteTo(w io.Writer) (int64, error) {
	if p == nil {
		return 0, nil
	}
	if !p.modified && p.rawPartBytes != nil {
		n, err := w.Write(p.rawPartBytes)
		return int64(n), err
	}

	var total int64
	write := func(b []byte) error {
		if len(b) == 0 {
			return nil
		}
		n, err := w.Write(b)
		total += int64(n)
		return err
	}
	writeStr := func(s string) error {
		return write([]byte(s))
	}

	// UUEncoded part has no MIME headers; it serializes directly as begin..end.
	if p.isUU {
		if p.hasContent {
			raw, err := p.BinaryContent()
			if err != nil {
				return total, err
			}
			encoded := encodeUUEncoded(raw, p.uuFilename, p.uuMode)
			if err := write(encoded); err != nil {
				return total, err
			}
		}
		return total, nil
	}

	// 1. Headers + blank line separator.
	for _, h := range p.headers {
		if err := writeStr(h.name + ": " + h.raw + "\r\n"); err != nil {
			return total, err
		}
	}
	if err := writeStr("\r\n"); err != nil {
		return total, err
	}

	// 2. Content (if present).
	if p.hasContent {
		encoded, err := p.serializedContentBytes()
		if err != nil {
			return total, err
		}
		if err := write(encoded); err != nil {
			return total, err
		}
	}

	// 3. Children (with MIME boundaries if a boundary parameter is declared).
	if len(p.children) > 0 {
		boundary := p.HeaderParameter(HeaderContentType, "boundary")
		if boundary == "" {
			for _, ch := range p.children {
				n, err := ch.WriteTo(w)
				total += n
				if err != nil {
					return total, err
				}
			}
		} else {
			for i, ch := range p.children {
				if i != 0 || p.hasContent {
					if err := writeStr("\r\n"); err != nil {
						return total, err
					}
				}
				if err := writeStr("--" + boundary + "\r\n"); err != nil {
					return total, err
				}
				n, err := ch.WriteTo(w)
				total += n
				if err != nil {
					return total, err
				}
			}
			if err := writeStr("\r\n--" + boundary + "--\r\n"); err != nil {
				return total, err
			}
		}
	}

	return total, nil
}

func (p *Part) serializedContentBytes() ([]byte, error) {
	if !p.ignoreTransferEncoding {
		// Parsed raw content still encoded on wire.
		return p.rawContentBytes, nil
	}
	// Content was set/replaced by caller: convert from UTF-8 (or override) into target charset, then transfer-encode.
	data, err := p.contentBytes(DefaultCharset)
	if err != nil {
		data = p.rawContentBytes
	}
	targetCS := p.Charset()
	if targetCS != "" && !strings.EqualFold(targetCS, DefaultCharset) {
		if converted, convErr := ConvertCharset(data, DefaultCharset, targetCS, p.limits.MaxDecodedBytes); convErr == nil {
			data = converted
		} else if p.limits.StrictCharset {
			return nil, convErr
		}
	}
	return encodeTransferEncoding(data, p.ContentTransferEncoding(), p.Filename(), p.uuMode), nil
}

// Save writes the serialized part (or entire message) to w
// (PHP equivalent: IMessagePart::save($stream)).
func (p *Part) Save(w io.Writer) error {
	_, err := p.WriteTo(w)
	return err
}

// SaveToFile writes the serialized part (or entire message) to path
// (PHP equivalent: IMessagePart::save($filePath)).
func (p *Part) SaveToFile(path string) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return ErrInvalidFilename
	}
	b, err := p.Bytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
