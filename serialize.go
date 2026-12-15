// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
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

// BytesBounded serializes this part into a byte slice while enforcing maxBytes
// during serialization (including child buffers), returning
// [ErrDecodedSizeLimit] as soon as output would exceed maxBytes.
func (p *Part) BytesBounded(maxBytes int64) ([]byte, error) {
	if p == nil {
		return nil, nil
	}
	if maxBytes <= 0 {
		return p.Bytes()
	}
	var buf bytes.Buffer
	bw := &boundedBytesWriter{buf: &buf, remaining: maxBytes}
	if _, err := p.writeToBounded(bw, &bw.remaining); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type boundedBytesWriter struct {
	buf       *bytes.Buffer
	remaining int64
}

func (w *boundedBytesWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, ErrDecodedSizeLimit
	}
	n, err := w.buf.Write(p)
	w.remaining -= int64(n)
	return n, err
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
	return p.writeToBounded(w, nil)
}

func (p *Part) writeToBounded(w io.Writer, budget *int64) (int64, error) {
	if p == nil {
		return 0, nil
	}
	if !p.modified && p.rawPartBytes != nil {
		if budget != nil && int64(len(p.rawPartBytes)) > *budget {
			return 0, ErrDecodedSizeLimit
		}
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
		if budget != nil && int64(len(encoded)) > *budget {
			return total, ErrDecodedSizeLimit
		}
	}

	// Prepare children and verify multipart boundary validity and non-collision.
	boundary := ""
	effectiveBoundary := ""
	var childBlobs [][]byte
	if len(p.children) > 0 {
		boundary = p.HeaderParameter(HeaderContentType, "boundary")
		effectiveBoundary = boundary
		needsBoundary := boundary != "" || p.IsMultiPart()
		if needsBoundary {
			childBlobs = make([][]byte, len(p.children))
			var childBudget int64
			if budget != nil {
				childBudget = *budget - int64(len(encoded))
				if childBudget < 0 {
					return total, ErrDecodedSizeLimit
				}
			}
			for i, ch := range p.children {
				var blob []byte
				var err error
				if budget != nil {
					blob, err = ch.BytesBounded(childBudget)
					if err == nil {
						childBudget -= int64(len(blob))
					}
				} else {
					blob, err = ch.Bytes()
				}
				if err != nil {
					return total, err
				}
				childBlobs[i] = blob
			}
			if !isValidMimeBoundary(effectiveBoundary) || boundaryCollides(effectiveBoundary, encoded, childBlobs) {
				const maxBoundaryAttempts = 64
				found := false
				for attempt := 0; attempt < maxBoundaryAttempts; attempt++ {
					cand := generateUniqueBoundary(p.ContentType())
					if isValidMimeBoundary(cand) && !boundaryCollides(cand, encoded, childBlobs) {
						effectiveBoundary = cand
						found = true
						break
					}
				}
				if !found {
					return total, fmt.Errorf("%w: unable to generate collision-free MIME boundary", ErrInvalidHeader)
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

	// 3. Children (with MIME boundaries if a multipart boundary is active).
	if len(p.children) > 0 {
		if effectiveBoundary == "" {
			prevEndsWithLF := !p.hasContent || (len(encoded) > 0 && encoded[len(encoded)-1] == '\n')
			for i, ch := range p.children {
				if (i > 0 || p.hasContent) && !prevEndsWithLF {
					if err := writeStr("\r\n"); err != nil {
						return total, err
					}
				}
				var cb []byte
				var err error
				if budget != nil {
					cb, err = ch.BytesBounded(*budget)
				} else {
					cb, err = ch.Bytes()
				}
				if err != nil {
					return total, err
				}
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

// hasBoundaryLine reports whether blob contains a line beginning with marker
// ("--" + boundary) at byte 0 or immediately after a CR/LF line break, per
// RFC 2046 section 5.1.1.
func hasBoundaryLine(blob, marker []byte) bool {
	for off := 0; off < len(blob); {
		idx := bytes.Index(blob[off:], marker)
		if idx < 0 {
			return false
		}
		abs := off + idx
		if abs == 0 || blob[abs-1] == '\n' || blob[abs-1] == '\r' {
			return true
		}
		off = abs + 1
	}
	return false
}

func boundaryCollides(boundary string, preamble []byte, children [][]byte) bool {
	marker := []byte("--" + boundary)
	if len(preamble) > 0 && hasBoundaryLine(preamble, marker) {
		return true
	}
	for _, ch := range children {
		if hasBoundaryLine(ch, marker) {
			return true
		}
	}
	return false
}

// replaceBoundaryInContentType replaces every top-level (unquoted, uncommented)
// boundary parameter in a Content-Type header value with a single quoted
// boundary parameter, without touching `; boundary=` inside quoted strings or
// comments.
func replaceBoundaryInContentType(raw, newBoundary string) string {
	// Split raw into top-level ';' segments respecting quotes and comments.
	var segments []string
	start := 0
	inQuote := false
	commentDepth := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' && (inQuote || commentDepth > 0) && i+1 < len(raw) {
			i++
			continue
		}
		if commentDepth == 0 && c == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			if c == '(' {
				commentDepth++
				continue
			}
			if c == ')' && commentDepth > 0 {
				commentDepth--
				continue
			}
			if commentDepth == 0 && c == ';' {
				segments = append(segments, raw[start:i])
				start = i + 1
			}
		}
	}
	segments = append(segments, raw[start:])

	var kept []string
	replaced := false
	for idx, seg := range segments {
		if idx == 0 {
			kept = append(kept, seg)
			continue
		}
		if eq := strings.IndexByte(seg, '='); eq >= 0 {
			pname := strings.TrimSpace(seg[:eq])
			if asciiEqualFold(pname, "boundary") {
				if !replaced {
					kept = append(kept, ` boundary="`+newBoundary+`"`)
					replaced = true
				}
				continue
			}
		}
		kept = append(kept, seg)
	}
	if !replaced {
		kept = append(kept, "\r\n\tboundary=\""+newBoundary+"\"")
	}
	return strings.Join(kept, ";")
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
