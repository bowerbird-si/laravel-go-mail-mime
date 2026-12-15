// Ported from zbateson/mb-wrapper v3.0.1 (BSD-2-Clause) and
// zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// NormalizeCharset strips conversion modifiers (e.g. "//IGNORE"), uppercases,
// and removes all non-alphanumeric characters, matching MbWrapper::getNormalizedCharset.
func NormalizeCharset(cs string) string {
	if idx := strings.Index(cs, "//"); idx >= 0 {
		cs = cs[:idx]
	}
	var b strings.Builder
	b.Grow(len(cs))
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// charsetAliasMap maps normalized charset names (matching zbateson/mb-wrapper's
// MB_ALIASES and ICONV_ALIASES) to canonical names handled by lookupCharset.
var charsetAliasMap = map[string]string{
	// UTF & ASCII
	"UTF8":          "UTF-8",
	"CESU8":         "UTF-8",
	"UTF8MB4":       "UTF-8",
	"UTF7":          "UTF-7",
	"UNICODE11UTF7": "UTF-7",
	"UTF16":         "UTF-16",
	"UTF16BE":       "UTF-16BE",
	"UTF16LE":       "UTF-16LE",
	"UCS2":          "UTF-16BE",
	"UCS2BE":        "UTF-16BE",
	"UCS2LE":        "UTF-16LE",
	"UTF32":         "UTF-32BE",
	"UTF32BE":       "UTF-32BE",
	"UTF32LE":       "UTF-32LE",
	"ASCII":         "ASCII",
	"US":            "ASCII",
	"USASCII":       "ASCII",
	"ANSIX341968":   "ASCII",
	"ANSIX341986":   "ASCII",
	"CP367":         "ASCII",
	"CSASCII":       "ASCII",
	"IBM367":        "ASCII",
	"ISO646IRV1991": "ASCII",
	"ISO646US":      "ASCII",
	"ISOIR6":        "ASCII",
	"646":           "ASCII",
	"7BIT":          "ASCII",

	// ISO-8859 family
	"ISO8859":            "ISO-8859-1",
	"8859":               "ISO-8859-1",
	"ISO88591":           "ISO-8859-1",
	"ISO885911987":       "ISO-8859-1",
	"ISOIR100":           "ISO-8859-1",
	"CP819":              "ISO-8859-1",
	"IBM819":             "ISO-8859-1",
	"CSISOLATIN1":        "ISO-8859-1",
	"LATIN":              "ISO-8859-1",
	"LATIN1":             "ISO-8859-1",
	"L1":                 "ISO-8859-1",
	"ISO88592":           "ISO-8859-2",
	"ISO885921987":       "ISO-8859-2",
	"ISOIR101":           "ISO-8859-2",
	"CSISOLATIN2":        "ISO-8859-2",
	"LATIN2":             "ISO-8859-2",
	"L2":                 "ISO-8859-2",
	"ISO88593":           "ISO-8859-3",
	"ISO885931988":       "ISO-8859-3",
	"ISOIR109":           "ISO-8859-3",
	"CSISOLATIN3":        "ISO-8859-3",
	"LATIN3":             "ISO-8859-3",
	"L3":                 "ISO-8859-3",
	"ISO88594":           "ISO-8859-4",
	"ISO885941988":       "ISO-8859-4",
	"ISOIR110":           "ISO-8859-4",
	"CSISOLATIN4":        "ISO-8859-4",
	"LATIN4":             "ISO-8859-4",
	"L4":                 "ISO-8859-4",
	"ISO88595":           "ISO-8859-5",
	"ISO885951988":       "ISO-8859-5",
	"ISOIR144":           "ISO-8859-5",
	"CSISOLATINCYRILLIC": "ISO-8859-5",
	"CYRILLIC":           "ISO-8859-5",
	"ISO88596":           "ISO-8859-6",
	"ISO885961987":       "ISO-8859-6",
	"ISOIR127":           "ISO-8859-6",
	"CSISOLATINARABIC":   "ISO-8859-6",
	"ARABIC":             "ISO-8859-6",
	"ASMO708":            "ISO-8859-6",
	"ECMA114":            "ISO-8859-6",
	"ISO88597":           "ISO-8859-7",
	"ISO885971987":       "ISO-8859-7",
	"ISOIR126":           "ISO-8859-7",
	"CSISOLATINGREEK":    "ISO-8859-7",
	"ECMA118":            "ISO-8859-7",
	"ELOT928":            "ISO-8859-7",
	"GREEK":              "ISO-8859-7",
	"GREEK8":             "ISO-8859-7",
	"ISO88598":           "ISO-8859-8",
	"ISO885981988":       "ISO-8859-8",
	"ISO88598I":          "ISO-8859-8",
	"ISOIR138":           "ISO-8859-8",
	"CSISOLATINHEBREW":   "ISO-8859-8",
	"HEBREW":             "ISO-8859-8",
	"ISO88599":           "ISO-8859-9",
	"ISO885991989":       "ISO-8859-9",
	"ISOIR148":           "ISO-8859-9",
	"CSISOLATIN5":        "ISO-8859-9",
	"LATIN5":             "ISO-8859-9",
	"L5":                 "ISO-8859-9",
	"ISO885910":          "ISO-8859-10",
	"ISO8859101992":      "ISO-8859-10",
	"ISOIR157":           "ISO-8859-10",
	"CSISOLATIN6":        "ISO-8859-10",
	"LATIN6":             "ISO-8859-10",
	"L6":                 "ISO-8859-10",
	"ISO885911":          "WINDOWS-874",
	"ISO8859112001":      "WINDOWS-874",
	"THAI":               "WINDOWS-874",
	"TIS620":             "WINDOWS-874",
	"TIS6200":            "WINDOWS-874",
	"TIS62025290":        "WINDOWS-874",
	"TIS62025291":        "WINDOWS-874",
	"ISOIR166":           "WINDOWS-874",
	"ISO885913":          "ISO-8859-13",
	"ISO885914":          "ISO-8859-14",
	"ISO8859141998":      "ISO-8859-14",
	"ISOIR199":           "ISO-8859-14",
	"ISOCELTIC":          "ISO-8859-14",
	"LATIN8":             "ISO-8859-14",
	"L8":                 "ISO-8859-14",
	"ISO885915":          "ISO-8859-15",
	"LATIN9":             "ISO-8859-15",
	"ISO885916":          "ISO-8859-16",
	"ISO8859162001":      "ISO-8859-16",
	"ISOIR226":           "ISO-8859-16",
	"LATIN10":            "ISO-8859-16",
	"L10":                "ISO-8859-16",

	// Windows / Codepages
	"WINDOWS874":          "WINDOWS-874",
	"CP874":               "WINDOWS-874",
	"222":                 "WINDOWS-874",
	"WINDOWS1250":         "WINDOWS-1250",
	"CP1250":              "WINDOWS-1250",
	"1250":                "WINDOWS-1250",
	"238":                 "WINDOWS-1250",
	"WINDOWS1251":         "WINDOWS-1251",
	"CP1251":              "WINDOWS-1251",
	"1251":                "WINDOWS-1251",
	"204":                 "WINDOWS-1251",
	"WINDOWS1252":         "WINDOWS-1252",
	"CP1252":              "WINDOWS-1252",
	"1252":                "WINDOWS-1252",
	"0":                   "WINDOWS-1252",
	"WE8MSWIN1252":        "WINDOWS-1252",
	"WINDOWS1253":         "WINDOWS-1253",
	"CP1253":              "WINDOWS-1253",
	"1253":                "WINDOWS-1253",
	"161":                 "WINDOWS-1253",
	"WINDOWS1254":         "WINDOWS-1254",
	"CP1254":              "WINDOWS-1254",
	"1254":                "WINDOWS-1254",
	"162":                 "WINDOWS-1254",
	"WINDOWS1255":         "WINDOWS-1255",
	"CP1255":              "WINDOWS-1255",
	"1255":                "WINDOWS-1255",
	"177":                 "WINDOWS-1255",
	"WINDOWS1256":         "WINDOWS-1256",
	"CP1256":              "WINDOWS-1256",
	"1256":                "WINDOWS-1256",
	"178":                 "WINDOWS-1256",
	"WINDOWS1257":         "WINDOWS-1257",
	"CP1257":              "WINDOWS-1257",
	"1257":                "WINDOWS-1257",
	"186":                 "WINDOWS-1257",
	"WINDOWS1258":         "WINDOWS-1258",
	"CP1258":              "WINDOWS-1258",
	"1258":                "WINDOWS-1258",
	"CP437":               "CP437",
	"IBM437":              "CP437",
	"437":                 "CP437",
	"CSPC8CODEPAGE437":    "CP437",
	"CP850":               "CP850",
	"IBM850":              "CP850",
	"850":                 "CP850",
	"CSPC850MULTILINGUAL": "CP850",
	"CP852":               "CP852",
	"IBM852":              "CP852",
	"CP855":               "CP855",
	"CP858":               "CP858",
	"CP860":               "CP860",
	"IBM860":              "CP860",
	"860":                 "CP860",
	"CSIBM860":            "CP860",
	"CP862":               "CP862",
	"IBM862":              "CP862",
	"862":                 "CP862",
	"CSPC862LATINHEBREW":  "CP862",
	"CP863":               "CP863",
	"IBM863":              "CP863",
	"863":                 "CP863",
	"CSIBM863":            "CP863",
	"CP865":               "CP865",
	"IBM865":              "CP865",
	"865":                 "CP865",
	"CSIBM865":            "CP865",
	"CP866":               "CP866",
	"IBM866":              "CP866",
	"866":                 "CP866",
	"CSIBM866":            "CP866",
	"CP037":               "CP037",
	"IBM037":              "CP037",
	"IBM039":              "CP037",
	"037":                 "CP037",
	"CSIBM037":            "CP037",
	"CP1047":              "CP1047",
	"CP1140":              "CP1140",
	"IBM1140":             "CP1140",
	"1140":                "CP1140",

	// KOI8 & Mac
	"KOI8R":       "KOI8-R",
	"CSKOI8R":     "KOI8-R",
	"KOI8U":       "KOI8-U",
	"MACINTOSH":   "MACINTOSH",
	"MAC":         "MACINTOSH",
	"MACROMAN":    "MACINTOSH",
	"MACCYRILLIC": "MACCYRILLIC",

	// Japanese
	"SHIFTJIS":      "SHIFT_JIS",
	"SHIFTJIS2004":  "SHIFT_JIS",
	"SJIS":          "SHIFT_JIS",
	"SJIS2004":      "SHIFT_JIS",
	"CSSHIFTJIS":    "SHIFT_JIS",
	"CP932":         "SHIFT_JIS",
	"MS932":         "SHIFT_JIS",
	"MSKANJI":       "SHIFT_JIS",
	"932":           "SHIFT_JIS",
	"128":           "SHIFT_JIS",
	"EUCJP":         "EUC-JP",
	"UJIS":          "EUC-JP",
	"ISO2022JP":     "ISO-2022-JP",
	"CSISO2022JP":   "ISO-2022-JP",
	"ISO2022JP2004": "ISO-2022-JP",
	"ISO2022JP2":    "ISO-2022-JP",

	// Korean
	"EUCKR":       "EUC-KR",
	"KOREAN":      "EUC-KR",
	"KSC5601":     "EUC-KR",
	"KSC56011987": "EUC-KR",
	"KSX1001":     "EUC-KR",
	"CP949":       "EUC-KR",
	"MS949":       "EUC-KR",
	"UHC":         "EUC-KR",
	"949":         "EUC-KR",
	"129":         "EUC-KR",

	// Chinese
	"GB18030":         "GB18030",
	"GB180302000":     "GB18030",
	"GB2312":          "GB18030",
	"GB231280":        "GB18030",
	"GB23121980":      "GB18030",
	"CSISO58GB231280": "GB18030",
	"ISOIR58":         "GB18030",
	"EUCCN":           "GB18030",
	"EUCGB2312CN":     "GB18030",
	"CHINESE":         "GB18030",
	"134":             "GB18030",
	"GBK":             "GBK",
	"CP936":           "GBK",
	"MS936":           "GBK",
	"936":             "GBK",
	"HZ":              "HZ-GB2312",
	"HZGB":            "HZ-GB2312",
	"HZGB2312":        "HZ-GB2312",
	"BIG5":            "BIG5",
	"BIG5TW":          "BIG5",
	"CSBIG5":          "BIG5",
	"BIG5HKSCS":       "BIG5",
	"HKSCS":           "BIG5",
	"CP950":           "BIG5",
	"MS950":           "BIG5",
	"950":             "BIG5",
	"136":             "BIG5",
}

func resolveCanonicalCharset(cs string) (string, bool) {
	norm := NormalizeCharset(cs)
	if norm == "" {
		return "", false
	}
	canon, ok := charsetAliasMap[norm]
	return canon, ok
}

func lookupXTextEncoding(canon string) encoding.Encoding {
	switch canon {
	case "ISO-8859-1":
		return charmap.ISO8859_1
	case "ISO-8859-2":
		return charmap.ISO8859_2
	case "ISO-8859-3":
		return charmap.ISO8859_3
	case "ISO-8859-4":
		return charmap.ISO8859_4
	case "ISO-8859-5":
		return charmap.ISO8859_5
	case "ISO-8859-6":
		return charmap.ISO8859_6
	case "ISO-8859-7":
		return charmap.ISO8859_7
	case "ISO-8859-8":
		return charmap.ISO8859_8
	case "ISO-8859-9":
		return charmap.ISO8859_9
	case "ISO-8859-10":
		return charmap.ISO8859_10
	case "ISO-8859-13":
		return charmap.ISO8859_13
	case "ISO-8859-14":
		return charmap.ISO8859_14
	case "ISO-8859-15":
		return charmap.ISO8859_15
	case "ISO-8859-16":
		return charmap.ISO8859_16
	case "WINDOWS-874":
		return charmap.Windows874
	case "WINDOWS-1250":
		return charmap.Windows1250
	case "WINDOWS-1251":
		return charmap.Windows1251
	case "WINDOWS-1252":
		return charmap.Windows1252
	case "WINDOWS-1253":
		return charmap.Windows1253
	case "WINDOWS-1254":
		return charmap.Windows1254
	case "WINDOWS-1255":
		return charmap.Windows1255
	case "WINDOWS-1256":
		return charmap.Windows1256
	case "WINDOWS-1257":
		return charmap.Windows1257
	case "WINDOWS-1258":
		return charmap.Windows1258
	case "CP437":
		return charmap.CodePage437
	case "CP850":
		return charmap.CodePage850
	case "CP852":
		return charmap.CodePage852
	case "CP855":
		return charmap.CodePage855
	case "CP858":
		return charmap.CodePage858
	case "CP860":
		return charmap.CodePage860
	case "CP862":
		return charmap.CodePage862
	case "CP863":
		return charmap.CodePage863
	case "CP865":
		return charmap.CodePage865
	case "CP866":
		return charmap.CodePage866
	case "CP037":
		return charmap.CodePage037
	case "CP1047":
		return charmap.CodePage1047
	case "CP1140":
		return charmap.CodePage1140
	case "KOI8-R":
		return charmap.KOI8R
	case "KOI8-U":
		return charmap.KOI8U
	case "MACINTOSH":
		return charmap.Macintosh
	case "MACCYRILLIC":
		return charmap.MacintoshCyrillic
	case "SHIFT_JIS":
		return japanese.ShiftJIS
	case "EUC-JP":
		return japanese.EUCJP
	case "ISO-2022-JP":
		return japanese.ISO2022JP
	case "EUC-KR":
		return korean.EUCKR
	case "GB18030":
		return simplifiedchinese.GB18030
	case "GBK":
		return simplifiedchinese.GBK
	case "HZ-GB2312":
		return simplifiedchinese.HZGB2312
	case "BIG5":
		return traditionalchinese.Big5
	case "UTF-16":
		return unicode.UTF16(unicode.BigEndian, unicode.UseBOM)
	case "UTF-16BE":
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	case "UTF-16LE":
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	default:
		return nil
	}
}

// IsSupportedCharset reports whether cs is recognized by the charset converter.
func IsSupportedCharset(cs string) bool {
	canon, ok := resolveCanonicalCharset(cs)
	if !ok {
		return false
	}
	switch canon {
	case "UTF-8", "ASCII", "UTF-7", "UTF-32BE", "UTF-32LE":
		return true
	default:
		return lookupXTextEncoding(canon) != nil
	}
}

// ConvertCharset converts data from fromCharset into toCharset, bounding output
// to maxBytes (if maxBytes > 0). Returns ErrUnsupportedCharset if either charset
// is unknown, or ErrDecodedSizeLimit if the converted output exceeds maxBytes.
func ConvertCharset(data []byte, fromCharset, toCharset string, maxBytes int64) ([]byte, error) {
	fromCanon, ok := resolveCanonicalCharset(fromCharset)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedCharset, fromCharset)
	}
	toCanon, ok := resolveCanonicalCharset(toCharset)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedCharset, toCharset)
	}
	if len(data) == 0 {
		return nil, nil
	}
	if fromCanon == toCanon && (fromCanon == "UTF-8" || fromCanon == "ASCII") {
		if maxBytes > 0 && int64(len(data)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		if fromCanon == "UTF-8" {
			return sanitizeUTF8(data, maxBytes)
		}
		out := make([]byte, len(data))
		copy(out, data)
		return out, nil
	}

	// Step 1: decode fromCharset -> UTF-8.
	utf8Bytes, err := decodeToUTF8(data, fromCanon, maxBytes)
	if err != nil {
		return nil, err
	}
	if toCanon == "UTF-8" {
		return utf8Bytes, nil
	}
	// Step 2: encode UTF-8 -> toCharset.
	return encodeFromUTF8(utf8Bytes, toCanon, maxBytes)
}

func decodeToUTF8(data []byte, canon string, maxBytes int64) ([]byte, error) {
	switch canon {
	case "UTF-8":
		return sanitizeUTF8(data, maxBytes)
	case "ASCII":
		if maxBytes > 0 && int64(len(data)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		// Match PHP mb_convert_encoding(data, 'UTF-8', 'ASCII'): bytes >= 0x80 become '?'.
		out := make([]byte, len(data))
		for i, b := range data {
			if b < 0x80 {
				out[i] = b
			} else {
				out[i] = '?'
			}
		}
		return out, nil
	case "UTF-7":
		return decodeUTF7(data, maxBytes)
	case "UTF-32BE":
		return decodeUTF32(data, true, maxBytes)
	case "UTF-32LE":
		return decodeUTF32(data, false, maxBytes)
	default:
		enc := lookupXTextEncoding(canon)
		if enc == nil {
			return nil, fmt.Errorf("%w: %s", ErrUnsupportedCharset, canon)
		}
		return transformBounded(bytes.NewReader(data), enc.NewDecoder(), maxBytes)
	}
}

func encodeFromUTF8(data []byte, canon string, maxBytes int64) ([]byte, error) {
	switch canon {
	case "UTF-8":
		if maxBytes > 0 && int64(len(data)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		out := make([]byte, len(data))
		copy(out, data)
		return out, nil
	case "ASCII":
		var buf bytes.Buffer
		for _, r := range string(data) {
			if r < 0x80 {
				buf.WriteByte(byte(r))
			} else {
				buf.WriteByte('?')
			}
			if maxBytes > 0 && int64(buf.Len()) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
		}
		return buf.Bytes(), nil
	case "UTF-32BE":
		return encodeUTF32(data, true, maxBytes)
	case "UTF-32LE":
		return encodeUTF32(data, false, maxBytes)
	case "UTF-7":
		return encodeUTF7(data, maxBytes)
	default:
		enc := lookupXTextEncoding(canon)
		if enc == nil {
			return nil, fmt.Errorf("%w: %s", ErrUnsupportedCharset, canon)
		}
		return transformBounded(bytes.NewReader(data), encoding.ReplaceUnsupported(enc.NewEncoder()), maxBytes)
	}
}

func transformBounded(r io.Reader, t transform.Transformer, maxBytes int64) ([]byte, error) {
	tr := transform.NewReader(r, t)
	return readAllBounded(tr, maxBytes)
}

func readAllBounded(r io.Reader, maxBytes int64) ([]byte, error) {
	return readAllBoundedWithErr(r, maxBytes, ErrDecodedSizeLimit)
}

func readAllBoundedWithErr(r io.Reader, maxBytes int64, limitErr error) ([]byte, error) {
	if maxBytes <= 0 {
		return io.ReadAll(r)
	}
	lr := io.LimitReader(r, maxBytes)
	data, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	// Probe for an excess byte only when the reader actually produced maxBytes.
	// Retry legal (0, nil) reads per the io.Reader contract.
	if int64(len(data)) == maxBytes {
		var extra [1]byte
		const maxZeroReads = 100
		for retries := 0; retries < maxZeroReads; retries++ {
			n, readErr := r.Read(extra[:])
			if n > 0 {
				return nil, limitErr
			}
			if readErr == io.EOF {
				return data, nil
			}
			if readErr != nil {
				return nil, readErr
			}
		}
		return nil, io.ErrNoProgress
	}
	return data, nil
}

func sanitizeUTF8(data []byte, maxBytes int64) ([]byte, error) {
	if utf8.Valid(data) {
		if maxBytes > 0 && int64(len(data)) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		out := make([]byte, len(data))
		copy(out, data)
		return out, nil
	}
	var b bytes.Buffer
	b.Grow(boundedGrowHint(len(data), maxBytes))
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteRune('?')
		} else {
			b.Write(data[i : i+size])
		}
		if maxBytes > 0 && int64(b.Len()) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
		i += size
	}
	return b.Bytes(), nil
}

func decodeUTF32(data []byte, bigEndian bool, maxBytes int64) ([]byte, error) {
	var b bytes.Buffer
	for i := 0; i+4 <= len(data); i += 4 {
		var r rune
		if bigEndian {
			r = rune(uint32(data[i])<<24 | uint32(data[i+1])<<16 | uint32(data[i+2])<<8 | uint32(data[i+3]))
		} else {
			r = rune(uint32(data[i+3])<<24 | uint32(data[i+2])<<16 | uint32(data[i+1])<<8 | uint32(data[i]))
		}
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		b.WriteRune(r)
		if maxBytes > 0 && int64(b.Len()) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
	}
	return b.Bytes(), nil
}

func encodeUTF32(data []byte, bigEndian bool, maxBytes int64) ([]byte, error) {
	var b bytes.Buffer
	for _, r := range string(data) {
		u := uint32(r)
		if bigEndian {
			b.Write([]byte{byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u)})
		} else {
			b.Write([]byte{byte(u), byte(u >> 8), byte(u >> 16), byte(u >> 24)})
		}
		if maxBytes > 0 && int64(b.Len()) > maxBytes {
			return nil, ErrDecodedSizeLimit
		}
	}
	return b.Bytes(), nil
}

// decodeUTF7 decodes RFC 2152 UTF-7 into UTF-8 using bounded fixed-size chunks
// so temporary allocations remain small regardless of shifted-run length.
func decodeUTF7(data []byte, maxBytes int64) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(boundedGrowHint(len(data), maxBytes))
	// Chunk size must be a multiple of 8 base64 chars (= 6 bytes = 3 UTF-16 code units)
	// so every non-final chunk decodes to an exact integer number of UTF-16 units.
	const b64ChunkSize = 1024 // 1024 = 128 * 8 -> 768 raw bytes = 384 UTF-16 units
	var rawBuf [768]byte
	var u16Buf [385]uint16

	for i := 0; i < len(data); {
		if data[i] != '+' {
			out.WriteByte(data[i])
			i++
			if maxBytes > 0 && int64(out.Len()) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
			continue
		}
		i++
		if i < len(data) && data[i] == '-' {
			out.WriteByte('+')
			i++
			if maxBytes > 0 && int64(out.Len()) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
			continue
		}
		start := i
		for i < len(data) && isUTF7Base64(data[i]) {
			i++
		}
		run := data[start:i]
		if i < len(data) && data[i] == '-' {
			i++
		}
		if len(run) == 0 {
			continue
		}
		// Validate base64 length modulo 4 (cannot have remainder 1 in valid RawStdEncoding).
		if len(run)%4 == 1 {
			continue
		}
		var carrySurrogate uint16
		hasCarry := false
		for off := 0; off < len(run); {
			end := off + b64ChunkSize
			if end > len(run) {
				end = len(run)
			}
			n, err := base64.RawStdEncoding.Decode(rawBuf[:], run[off:end])
			if err != nil {
				hasCarry = false
				break
			}
			off = end
			u16 := u16Buf[:0]
			if hasCarry {
				u16 = append(u16, carrySurrogate)
				hasCarry = false
			}
			for j := 0; j+1 < n; j += 2 {
				u16 = append(u16, uint16(rawBuf[j])<<8|uint16(rawBuf[j+1]))
			}
			// If more chunks follow and the last unit is an unpaired high surrogate,
			// carry it into the next chunk so surrogate pairs stay intact.
			if off < len(run) && len(u16) > 0 {
				last := u16[len(u16)-1]
				if last >= 0xD800 && last <= 0xDBFF {
					carrySurrogate = last
					hasCarry = true
					u16 = u16[:len(u16)-1]
				}
			}
			for _, r := range utf16.Decode(u16) {
				out.WriteRune(r)
				if maxBytes > 0 && int64(out.Len()) > maxBytes {
					return nil, ErrDecodedSizeLimit
				}
			}
		}
		if hasCarry {
			out.WriteRune(utf8.RuneError)
			if maxBytes > 0 && int64(out.Len()) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
		}
	}
	return out.Bytes(), nil
}

func encodeUTF7(data []byte, maxBytes int64) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(boundedGrowHint(len(data), maxBytes))
	var pending []uint16
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		encodedLen := base64.RawStdEncoding.EncodedLen(len(pending) * 2)
		if maxBytes > 0 && int64(out.Len())+2+int64(encodedLen) > maxBytes {
			return ErrDecodedSizeLimit
		}
		raw := make([]byte, len(pending)*2)
		for i, v := range pending {
			raw[2*i] = byte(v >> 8)
			raw[2*i+1] = byte(v)
		}
		out.WriteByte('+')
		out.WriteString(base64.RawStdEncoding.EncodeToString(raw))
		out.WriteByte('-')
		pending = pending[:0]
		return nil
	}
	for _, r := range string(data) {
		if r == '+' {
			if err := flush(); err != nil {
				return nil, err
			}
			if maxBytes > 0 && int64(out.Len()+2) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
			out.WriteString("+-")
		} else if r >= 0x20 && r <= 0x7e {
			if err := flush(); err != nil {
				return nil, err
			}
			if maxBytes > 0 && int64(out.Len()+1) > maxBytes {
				return nil, ErrDecodedSizeLimit
			}
			out.WriteByte(byte(r))
		} else {
			pending = utf16.AppendRune(pending, r)
			if maxBytes > 0 {
				projected := int64(out.Len()) + 2 + int64(base64.RawStdEncoding.EncodedLen(len(pending)*2))
				if projected > maxBytes {
					return nil, ErrDecodedSizeLimit
				}
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func isUTF7Base64(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '+' || b == '/'
}

// decodeHeaderBytes decodes a raw header byte string to UTF-8 matching PHP's
// HeaderPart::convertEncoding + Token::getValue: if fromCharset is specified
// and not UTF-8, converts from it (falling back to ISO-8859-1 on unsupported
// charset); if fromCharset is empty or UTF-8 and raw is not valid UTF-8,
// converts from ISO-8859-1 to UTF-8.
func decodeHeaderBytes(raw string, fromCharset string, force bool) (string, error) {
	if raw == "" {
		return "", nil
	}
	canon, known := resolveCanonicalCharset(fromCharset)
	if fromCharset != "" && (!known || canon != "UTF-8") {
		if force || !utf8.ValidString(raw) {
			out, err := ConvertCharset([]byte(raw), fromCharset, DefaultCharset, 0)
			if err != nil {
				fb, _ := ConvertCharset([]byte(raw), "ISO-8859-1", DefaultCharset, 0)
				return string(fb), err
			}
			return string(out), nil
		}
		return raw, nil
	}
	// UTF-8 or unspecified: valid UTF-8 passes through, invalid UTF-8 falls back
	// to ISO-8859-1 (matching Token::getValue calling convertEncoding($v, 'ISO-8859-1', false)).
	if utf8.ValidString(raw) {
		return raw, nil
	}
	fb, _ := ConvertCharset([]byte(raw), "ISO-8859-1", DefaultCharset, 0)
	return string(fb), nil
}
