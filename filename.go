package mailmime

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxSafeFilenameBytes = 255

// SanitizeFilename turns an untrusted attachment filename into a single safe
// basename suitable for local filesystems and object storage.
//
// It removes NUL bytes, ASCII and Unicode control characters, path separators
// ('/' and '\'), Windows drive prefixes, and relative path segments ('.' and
// '..'), taking only the final path component. If nothing safe remains, it
// returns an empty string.
func SanitizeFilename(name string) string {
	if name == "" {
		return ""
	}

	// Reject/strip NUL and control characters first so embedded control bytes
	// cannot hide path separators or confuse downstream code.
	var cleaned strings.Builder
	cleaned.Grow(len(name))
	for _, r := range name {
		if r == 0 || r == 0x7f || r < 0x20 || unicode.IsControl(r) {
			continue
		}
		// Replace backslashes with forward slashes so Windows paths split too.
		if r == '\\' {
			cleaned.WriteByte('/')
			continue
		}
		cleaned.WriteRune(r)
	}

	s := cleaned.String()

	// Strip Windows drive prefix such as "C:" when present at the start.
	if len(s) >= 2 && isASCIIAlpha(s[0]) && s[1] == ':' {
		s = s[2:]
	}

	// Keep only the last non-empty path component.
	parts := strings.Split(s, "/")
	base := ""
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		if candidate != "" && candidate != "." && candidate != ".." {
			base = candidate
			break
		}
	}
	if base == "" {
		return ""
	}

	// Prevent hidden dotfiles, trailing dots/spaces (problematic on Windows),
	// and embedded path-traversal sequences like "..".
	base = strings.TrimLeft(base, ". ")
	base = strings.TrimRight(base, ". ")
	if base == "" || base == "." || base == ".." {
		return ""
	}

	// Replace colons, Windows-invalid filename characters, and strip bidi overrides.
	var out strings.Builder
	out.Grow(len(base))
	for _, r := range base {
		switch {
		case r == ':' || r == '/' || r == '\\' || r == 0 ||
			r == '<' || r == '>' || r == '"' || r == '|' || r == '?' || r == '*':
			out.WriteByte('_')
		case isBidiControl(r):
			continue
		default:
			out.WriteRune(r)
		}
	}
	res := strings.Trim(out.String(), ". ")
	if res == "" || res == "." || res == ".." {
		return ""
	}
	if isWindowsReservedName(res) {
		res = "_" + res
	}

	// Truncate to maxSafeFilenameBytes on a valid UTF-8 rune boundary while
	// preserving a short extension when possible.
	if len(res) > maxSafeFilenameBytes {
		res = truncateFilenameUTF8(res, maxSafeFilenameBytes)
	}
	return res
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}

func isWindowsReservedName(name string) bool {
	stem := name
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	switch strings.ToUpper(stem) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"COM¹", "COM²", "COM³",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
		"LPT¹", "LPT²", "LPT³":
		return true
	default:
		return false
	}
}

func truncateFilenameUTF8(name string, maxBytes int) string {
	if len(name) <= maxBytes {
		return name
	}
	ext := ""
	if dot := strings.LastIndexByte(name, '.'); dot > 0 && len(name)-dot <= 32 {
		ext = name[dot:]
		name = name[:dot]
	}
	budget := maxBytes - len(ext)
	if budget <= 0 {
		budget = maxBytes
		ext = ""
	}
	end := 0
	for i, r := range name {
		w := utf8.RuneLen(r)
		if i+w > budget {
			break
		}
		end = i + w
	}
	return strings.TrimRight(name[:end], ". ") + ext
}

// stripControlChars replaces ASCII control characters with a single space,
// matching zbateson/mail-mime-parser's AbstractHelper::stripControlChars.
func stripControlChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inCtrl := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			if !inCtrl {
				b.WriteByte(' ')
				inCtrl = true
			}
			continue
		}
		inCtrl = false
		b.WriteByte(c)
	}
	return b.String()
}
