// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
)

// Bytes serializes this part (headers, content, and children) into RFC 5322 /
// MIME bytes. If the part was parsed and has not been modified, the original
// raw bytes are returned verbatim so signed messages remain intact
// (PHP equivalent: IMessagePart::getStream / __toString).
//
// Security gateways that inspect a message and forward its untouched bytes
// should call [Part.ValidateForForwarding] first to ensure parsing was complete
// and structural headers are unambiguous.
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

	// Prepare body content before emitting headers so errors fail cleanly and
	// multipart boundary collision checks can inspect the final body bytes.
	var encoded []byte
	if p.hasContent {
		var err error
		encoded, err = p.serializedContentBytes()
		if err != nil {
			return total, err
		}
	}

	// Prepare children and verify multipart boundary validity and non-collision.
	boundary := ""
	effectiveBoundary := ""
	var childBlobs [][]byte
	if len(p.children) > 0 {
		boundary = p.HeaderParameter(HeaderContentType, "boundary")
		effectiveBoundary = boundary
		if boundary != "" {
			childBlobs = make([][]byte, len(p.children))
			for i, ch := range p.children {
				blob, err := ch.Bytes()
				if err != nil {
					return total, err
				}
				childBlobs[i] = blob
			}
			if !isValidMimeBoundary(effectiveBoundary) || boundaryCollides(effectiveBoundary, encoded, childBlobs) {
				for {
					cand := generateUniqueBoundary(p.ContentType())
					if isValidMimeBoundary(cand) && !boundaryCollides(cand, encoded, childBlobs) {
						effectiveBoundary = cand
						break
					}
				}
			}
		}
	}

	// 1. Headers + blank line separator.
	replacedBoundary := false
	for _, h := range p.headers {
		rawVal := h.raw
		if effectiveBoundary != boundary && !replacedBoundary && h.norm == "contenttype" {
			rawVal = replaceBoundaryInContentType(rawVal, effectiveBoundary)
			replacedBoundary = true
		}
		if err := writeStr(h.name + ": " + rawVal + "\r\n"); err != nil {
			return total, err
		}
	}
	if err := writeStr("\r\n"); err != nil {
		return total, err
	}

	// 2. Content (if present).
	if p.hasContent {
		if err := write(encoded); err != nil {
			return total, err
		}
	}

	// 3. Children (with MIME boundaries if a boundary parameter is declared).
	if len(p.children) > 0 {
		if effectiveBoundary == "" {
			prevEndsWithLF := !p.hasContent || (len(encoded) > 0 && encoded[len(encoded)-1] == '\n')
			for i, ch := range p.children {
				if (i > 0 || p.hasContent) && !prevEndsWithLF {
					if err := writeStr("\r\n"); err != nil {
						return total, err
					}
				}
				var childBuf bytes.Buffer
				if _, err := ch.WriteTo(&childBuf); err != nil {
					return total, err
				}
				cb := childBuf.Bytes()
				if err := write(cb); err != nil {
					return total, err
				}
				prevEndsWithLF = len(cb) == 0 || cb[len(cb)-1] == '\n'
			}
		} else {
			for i, blob := range childBlobs {
				if i != 0 || p.hasContent {
					if err := writeStr("\r\n"); err != nil {
						return total, err
					}
				}
				if err := writeStr("--" + effectiveBoundary + "\r\n"); err != nil {
					return total, err
				}
				if err := write(blob); err != nil {
					return total, err
				}
			}
			if err := writeStr("\r\n--" + effectiveBoundary + "--\r\n"); err != nil {
				return total, err
			}
		}
	}

	return total, nil
}

// isValidMimeBoundary validates a MIME boundary per RFC 2046 section 5.1.1:
// 1..70 characters from bchars, not ending with a space.
func isValidMimeBoundary(b string) bool {
	if len(b) == 0 || len(b) > 70 {
		return false
	}
	if b[len(b)-1] == ' ' {
		return false
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		isAlphaNum := (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if isAlphaNum {
			continue
		}
		switch c {
		case '\'', '(', ')', '+', '_', ',', '-', '.', '/', ':', '=', '?', ' ':
			continue
		default:
			return false
		}
	}
	return true
}

func boundaryCollides(boundary string, preamble []byte, children [][]byte) bool {
	marker := []byte("--" + boundary)
	if len(preamble) > 0 && bytes.Contains(preamble, marker) {
		return true
	}
	for _, ch := range children {
		if bytes.Contains(ch, marker) {
			return true
		}
	}
	return false
}

var reBoundaryParam = regexp.MustCompile(`(?i)(;\s*boundary\s*=\s*)(?:"[^"]*"|[^;\s]+)`)

func replaceBoundaryInContentType(raw, newBoundary string) string {
	if reBoundaryParam.MatchString(raw) {
		return reBoundaryParam.ReplaceAllString(raw, `${1}"`+newBoundary+`"`)
	}
	return raw + ";\r\n\tboundary=\"" + newBoundary + "\""
}

func (p *Part) serializedContentBytes() ([]byte, error) {
	maxBytes := p.limits.MaxDecodedBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDecodedBytes
	}
	if p.reencodeOnly {
		if int64(len(p.rawContentBytes)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		return encodeTransferEncoding(p.rawContentBytes, p.ContentTransferEncoding(), p.Filename(), p.uuMode), nil
	}
	if !p.ignoreTransferEncoding {
		// Parsed raw content still encoded on wire.
		return p.rawContentBytes, nil
	}
	// Content was set/replaced by caller: convert from UTF-8 (or override) into target charset, then transfer-encode.
	data, err := p.contentBytes(DefaultCharset)
	if err != nil {
		if errors.Is(err, ErrDecodedSizeLimit) || p.limits.StrictCharset {
			return nil, err
		}
		if int64(len(p.rawContentBytes)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		data = p.rawContentBytes
	}
	targetCS := p.Charset()
	if targetCS != "" && !strings.EqualFold(targetCS, DefaultCharset) {
		converted, convErr := ConvertCharset(data, DefaultCharset, targetCS, maxBytes)
		if convErr == nil {
			data = converted
		} else if errors.Is(convErr, ErrDecodedSizeLimit) || p.limits.StrictCharset {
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
