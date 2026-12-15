// Ported from zbateson/stream-decorators v3.0.2 (BSD-2-Clause) and
// zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"encoding/base64"
	"strings"
)

// NormalizeTransferEncoding normalizes Content-Transfer-Encoding names to
// lowercase, translating uuencode aliases ("x-uue", "uue", "uuencode") to
// "x-uuencode" just like MimePart::getContentTransferEncoding.
func NormalizeTransferEncoding(enc string) string {
	enc = strings.ToLower(strings.TrimSpace(enc))
	switch enc {
	case "x-uue", "uue", "uuencode":
		return "x-uuencode"
	default:
		return enc
	}
}

// decodeTransferEncoding decodes raw bytes according to encoding, bounding the
// decoded byte count to maxBytes (if maxBytes > 0).
func decodeTransferEncoding(raw []byte, encoding string, maxBytes int64) ([]byte, error) {
	switch NormalizeTransferEncoding(encoding) {
	case "base64":
		return decodeBase64Forgiving(raw, maxBytes)
	case "quoted-printable":
		return decodeQuotedPrintableForgiving(raw, maxBytes)
	case "x-uuencode":
		return decodeUUEncoded(raw, maxBytes)
	default:
		// 7bit, 8bit, binary, or unrecognized transfer-encoding: pass through.
		if maxBytes > 0 && int64(len(raw)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		out := make([]byte, len(raw))
		copy(out, raw)
		return out, nil
	}
}

// encodeTransferEncoding encodes binary/text bytes using the requested
// Content-Transfer-Encoding for serialization.
func encodeTransferEncoding(data []byte, encoding string, filename string, mode int) []byte {
	switch NormalizeTransferEncoding(encoding) {
	case "base64":
		return encodeBase64MIME(data)
	case "quoted-printable":
		return encodeQuotedPrintableMIME(data)
	case "x-uuencode":
		return encodeUUEncoded(data, filename, mode)
	default:
		out := make([]byte, len(data))
		copy(out, data)
		return out
	}
}

// decodeBase64Forgiving strips non-base64 bytes (whitespace, garbage) just like
// zbateson/stream-decorators' PregReplaceFilterStream + Base64Stream and decodes
// while enforcing maxBytes on the decoded output.
func decodeBase64Forgiving(raw []byte, maxBytes int64) ([]byte, error) {
	var out bytes.Buffer
	var quad [4]byte
	qLen := 0

	flushQuad := func(n int) error {
		if n < 2 {
			return nil
		}
		// Pad short trailing quantum with '=' so standard decoder accepts it.
		for k := n; k < 4; k++ {
			quad[k] = '='
		}
		var dst [3]byte
		written, err := base64.StdEncoding.Decode(dst[:], quad[:])
		if err != nil {
			// Try raw decoding of valid prefix before '='.
			valid := 0
			for valid < n && quad[valid] != '=' {
				valid++
			}
			if valid >= 2 {
				written, _ = base64.RawStdEncoding.Decode(dst[:], quad[:valid])
			} else {
				written = 0
			}
		}
		if written > 0 {
			if maxBytes > 0 && int64(out.Len()+written) > maxBytes {
				return ErrDecodedSizeLimit
			}
			out.Write(dst[:written])
		}
		return nil
	}

	for _, b := range raw {
		if isBase64Byte(b) {
			quad[qLen] = b
			qLen++
			if qLen == 4 {
				if err := flushQuad(4); err != nil {
					return nil, err
				}
				qLen = 0
				// If padding appeared in the middle, reset and continue (forgiving like PHP base64_decode).
			}
		}
	}
	if qLen > 0 {
		if err := flushQuad(qLen); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

func isBase64Byte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '+' || b == '/' || b == '='
}

// encodeBase64MIME encodes data as RFC 2045 base64 wrapped at 76 columns with CRLF.
func encodeBase64MIME(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	var out bytes.Buffer
	out.Grow(len(encoded) + (len(encoded)/76+1)*2)
	for i := 0; i < len(encoded); i += 76 {
		end := min(i+76, len(encoded))
		out.WriteString(encoded[i:end])
		out.WriteString("\r\n")
	}
	return out.Bytes()
}

// boundedGrowHint returns a safe initial buffer pre-allocation cap so an
// untrusted large input cannot trigger a huge upfront allocation when maxBytes
// is small.
func boundedGrowHint(inputLen int, maxBytes int64) int {
	const maxInitialAlloc = 64 * 1024
	hint := inputLen
	if maxBytes > 0 && int64(hint) > maxBytes {
		if maxBytes > int64(maxInitialAlloc) {
			hint = maxInitialAlloc
		} else {
			hint = int(maxBytes)
		}
	}
	if hint > maxInitialAlloc {
		hint = maxInitialAlloc
	}
	if hint < 0 {
		return 0
	}
	return hint
}

// decodeQuotedPrintableForgiving matches PHP's quoted_printable_decode +
// zbateson/stream-decorators' QuotedPrintableStream:
// - `=\r\n` and `=\n` (and `=` followed by horizontal whitespace then EOL) are soft line breaks;
// - `=XX` with two hex digits decodes to that byte;
// - any other `=` is preserved literally as `=`.
func decodeQuotedPrintableForgiving(raw []byte, maxBytes int64) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(boundedGrowHint(len(raw), maxBytes))
	for i := 0; i < len(raw); {
		b := raw[i]
		if b != '=' {
			if maxBytes > 0 && int64(out.Len()+1) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
			out.WriteByte(b)
			i++
			continue
		}
		// Look ahead after '='.
		if i+2 < len(raw) {
			if hi, ok1 := fromHex(raw[i+1]); ok1 {
				if lo, ok2 := fromHex(raw[i+2]); ok2 {
					if maxBytes > 0 && int64(out.Len()+1) > maxBytes {
						return nil, ErrDecodedSizeLimit
					}
					out.WriteByte((hi << 4) | lo)
					i += 3
					continue
				}
			}
		}
		// Soft line break: '=' followed by optional spaces/tabs then CR?LF or CR.
		j := i + 1
		for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t') {
			j++
		}
		if j < len(raw) && raw[j] == '\r' {
			if j+1 < len(raw) && raw[j+1] == '\n' {
				i = j + 2
				continue
			}
			i = j + 1
			continue
		}
		if j < len(raw) && raw[j] == '\n' {
			i = j + 1
			continue
		}
		// Invalid '=' sequence: keep literal '='.
		if maxBytes > 0 && int64(out.Len()+1) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		out.WriteByte('=')
		i++
	}
	return out.Bytes(), nil
}

func fromHex(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

const hexUpper = "0123456789ABCDEF"

// encodeQuotedPrintableMIME encodes data into RFC 2045 quoted-printable wrapped at 76 columns.
func encodeQuotedPrintableMIME(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	var out bytes.Buffer
	out.Grow(len(data) + len(data)/16)
	lineLen := 0

	writeSoftBreak := func() {
		out.WriteString("=\r\n")
		lineLen = 0
	}

	for i := 0; i < len(data); i++ {
		b := data[i]
		if b == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			out.WriteString("\r\n")
			lineLen = 0
			i++
			continue
		}
		if b == '\n' {
			out.WriteString("\r\n")
			lineLen = 0
			continue
		}
		isTrailingWS := (b == ' ' || b == '\t') && (i+1 == len(data) || data[i+1] == '\r' || data[i+1] == '\n')
		needsEncode := isTrailingWS || b == '=' || b < 0x20 || b > 0x7e
		if b == '\t' && !isTrailingWS {
			needsEncode = false
		}
		if needsEncode {
			if lineLen+3 > 75 {
				writeSoftBreak()
			}
			out.WriteByte('=')
			out.WriteByte(hexUpper[b>>4])
			out.WriteByte(hexUpper[b&0x0f])
			lineLen += 3
		} else {
			if lineLen+1 > 75 {
				writeSoftBreak()
			}
			out.WriteByte(b)
			lineLen++
		}
	}
	if lineLen > 0 {
		out.WriteString("\r\n")
	}
	return out.Bytes()
}

// decodeUUEncoded decodes Unix uuencoded content (with or without begin/end
// wrapper lines), matching PHP's convert_uudecode + zbateson/stream-decorators'
// UUStream. It walks raw lines in place without splitting the entire input and
// validates encoded line length before emitting bytes.
func decodeUUEncoded(raw []byte, maxBytes int64) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(boundedGrowHint(len(raw), maxBytes))
	started := false
	for off := 0; off < len(raw); {
		nl := bytes.IndexByte(raw[off:], '\n')
		var line []byte
		if nl >= 0 {
			line = raw[off : off+nl]
			off += nl + 1
		} else {
			line = raw[off:]
			off = len(raw)
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		if !started && len(trimmed) >= 6 && strings.EqualFold(string(trimmed[:6]), "begin ") {
			started = true
			continue
		}
		if len(trimmed) == 3 && strings.EqualFold(string(trimmed), "end") {
			break
		}
		if len(line) == 1 && (line[0] == '`' || line[0] == ' ') {
			continue
		}
		started = true
		length := int((line[0] - 0x20) & 0x3f)
		if length == 0 {
			continue
		}
		// Never synthesize more bytes than the line's encoded characters can represent.
		availChars := len(line) - 1
		maxRepresentable := (availChars * 3) / 4
		if maxRepresentable < length {
			length = maxRepresentable
		}
		if length <= 0 {
			continue
		}
		if maxBytes > 0 && int64(out.Len()+length) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		pos := 1
		decoded := 0
		for decoded < length {
			var c [4]byte
			for k := 0; k < 4; k++ {
				if pos < len(line) {
					c[k] = (line[pos] - 0x20) & 0x3f
					pos++
				}
			}
			b0 := (c[0] << 2) | (c[1] >> 4)
			b1 := (c[1] << 4) | (c[2] >> 2)
			b2 := (c[2] << 6) | c[3]
			if decoded < length {
				out.WriteByte(b0)
				decoded++
			}
			if decoded < length {
				out.WriteByte(b1)
				decoded++
			}
			if decoded < length {
				out.WriteByte(b2)
				decoded++
			}
		}
	}
	return out.Bytes(), nil
}

// encodeUUEncoded encodes data in classic uuencode format wrapped with
// `begin <mode> <filename>` and `\r\n`\r\nend\r\n`, matching UUStream.
func encodeUUEncoded(data []byte, filename string, mode int) []byte {
	if filename == "" {
		filename = "null"
	}
	if mode <= 0 {
		mode = 666
	}
	var out bytes.Buffer
	out.WriteString("begin ")
	out.WriteString(formatOctalMode(mode))
	out.WriteByte(' ')
	out.WriteString(stripControlChars(filename))
	out.WriteString("\r\n")

	uuChar := func(v byte) byte {
		v &= 0x3f
		if v == 0 {
			return '`'
		}
		return v + 0x20
	}

	for i := 0; i < len(data); i += 45 {
		end := min(i+45, len(data))
		chunk := data[i:end]
		out.WriteByte(uuChar(byte(len(chunk))))
		for j := 0; j < len(chunk); j += 3 {
			var b0, b1, b2 byte
			b0 = chunk[j]
			if j+1 < len(chunk) {
				b1 = chunk[j+1]
			}
			if j+2 < len(chunk) {
				b2 = chunk[j+2]
			}
			out.WriteByte(uuChar(b0 >> 2))
			out.WriteByte(uuChar(((b0 << 4) & 0x30) | (b1 >> 4)))
			out.WriteByte(uuChar(((b1 << 2) & 0x3c) | (b2 >> 6)))
			out.WriteByte(uuChar(b2 & 0x3f))
		}
		out.WriteString("\r\n")
	}
	out.WriteString("`\r\nend\r\n")
	return out.Bytes()
}

func formatOctalMode(mode int) string {
	// PHP UUEncodedPart stores the octal digits directly as decimal int (e.g. 644 -> "644"),
	// matching NonMimeParserService::parseNextPart (`(int) $matches[1]`).
	if mode < 0 {
		mode = 666
	}
	s := ""
	n := mode
	for n > 0 {
		s = string(byte('0'+n%10)) + s
		n /= 10
	}
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}
