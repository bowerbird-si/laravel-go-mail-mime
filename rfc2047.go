// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"regexp"
	"strings"
)

var (
	// Matches an RFC 2047 encoded-word token (=?charset[*lang]?Q|B?payload?=).
	reMimeWordExact = regexp.MustCompile(`^=\?([A-Za-z0-9\-_]+)(?:\*([A-Za-z0-9\-_]+))?\?([QBqb])\?([^?]*)\?=$`)
	reMimeWordFind  = regexp.MustCompile(`=\?[^?=]+\?[QBqb]\?[^?]+\?=`)
)

// matchMimeWordAt checks whether s[pos:] begins with an RFC 2047 encoded word
// matching `=\?[^?=]+\?[QBqb]\?[^?]+\?=`. Scanning stops at the first `?` in
// each field so repeated checks across a header are strictly O(n) in total.
func matchMimeWordAt(s string, pos int) (int, bool) {
	n := len(s)
	if pos+6 >= n || s[pos] != '=' || s[pos+1] != '?' {
		return 0, false
	}
	i := pos + 2
	for i < n && s[i] != '?' && s[i] != '=' {
		i++
	}
	if i == pos+2 || i+4 >= n || s[i] != '?' {
		return 0, false
	}
	enc := s[i+1]
	if enc != 'Q' && enc != 'q' && enc != 'B' && enc != 'b' {
		return 0, false
	}
	if s[i+2] != '?' {
		return 0, false
	}
	j := i + 3
	for j < n && s[j] != '?' {
		j++
	}
	if j == i+3 || j+1 >= n || s[j] != '?' || s[j+1] != '=' {
		return 0, false
	}
	return j + 2, true
}

// mimeTokenDecoded holds the result of decoding a single RFC 2047 encoded word.
type mimeTokenDecoded struct {
	raw      string
	value    string
	charset  string
	language string
	isMime   bool
	err      error
}

// decodeMimeToken decodes a single token that may be an RFC 2047 encoded word.
// Matches ZBateson\MailMimeParser\Header\Part\MimeToken.
func decodeMimeToken(raw string) mimeTokenDecoded {
	noCRLF := strings.NewReplacer("\r", "", "\n", "").Replace(raw)
	if m := reMimeWordExact.FindStringSubmatch(noCRLF); m != nil {
		charset := m[1]
		lang := m[2]
		enc := strings.ToUpper(m[3])
		payload := m[4]

		var decodedBytes []byte
		if enc == "Q" {
			// RFC 2047 Q-encoding: '_' represents 0x20.
			qPayload := strings.ReplaceAll(payload, "_", "=20")
			decodedBytes, _ = decodeQuotedPrintableForgiving([]byte(qPayload), 0)
		} else {
			decodedBytes, _ = decodeBase64Forgiving([]byte(payload), 0)
		}
		str, err := decodeHeaderBytes(string(decodedBytes), charset, true)
		str = strings.NewReplacer("\r", "", "\n", "").Replace(str)
		return mimeTokenDecoded{
			raw:      raw,
			value:    str,
			charset:  charset,
			language: lang,
			isMime:   true,
			err:      err,
		}
	}
	str, err := decodeHeaderBytes(noCRLF, "", false)
	str = strings.NewReplacer("\r", "", "\n", "").Replace(str)
	return mimeTokenDecoded{
		raw:    raw,
		value:  str,
		isMime: false,
		err:    err,
	}
}

// decodeMimeWordsInString decodes all RFC 2047 encoded words in s, collapsing
// whitespace between two adjacent encoded words per RFC 2047 section 6.2.
func decodeMimeWordsInString(s string) (string, []error) {
	if s == "" {
		return "", nil
	}
	locs := reMimeWordFind.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		out, err := decodeHeaderBytes(unfoldSpaces(s, false), "", false)
		if err != nil {
			return out, []error{err}
		}
		return out, nil
	}

	var b strings.Builder
	var errs []error
	pos := 0
	prevWasMime := false
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		if start > pos {
			between := s[pos:start]
			// RFC 2047: ignore linear whitespace between adjacent encoded words.
			if !(prevWasMime && isAllWhitespace(between)) {
				dec, err := decodeHeaderBytes(unfoldSpaces(between, false), "", false)
				if err != nil {
					errs = append(errs, err)
				}
				b.WriteString(dec)
			}
		}
		tok := decodeMimeToken(s[start:end])
		if tok.err != nil {
			errs = append(errs, tok.err)
		}
		b.WriteString(tok.value)
		pos = end
		prevWasMime = true
	}
	if pos < len(s) {
		dec, err := decodeHeaderBytes(unfoldSpaces(s[pos:], false), "", false)
		if err != nil {
			errs = append(errs, err)
		}
		b.WriteString(dec)
	}
	return b.String(), errs
}

// decodeMimeWordsLiteral decodes all RFC 2047 encoded words in s while
// preserving whitespace between non-encoded segments (used by MimeEncodedHeader
// like IdHeader).
func decodeMimeWordsLiteral(s string) (string, []error) {
	if s == "" {
		return "", nil
	}
	locs := reMimeWordFind.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		out, err := decodeHeaderBytes(s, "", false)
		if err != nil {
			return out, []error{err}
		}
		return out, nil
	}
	var b strings.Builder
	var errs []error
	pos := 0
	for _, loc := range locs {
		if loc[0] > pos {
			b.WriteString(s[pos:loc[0]])
		}
		tok := decodeMimeToken(s[loc[0]:loc[1]])
		if tok.err != nil {
			errs = append(errs, tok.err)
		}
		b.WriteString(tok.value)
		pos = loc[1]
	}
	if pos < len(s) {
		b.WriteString(s[pos:])
	}
	return b.String(), errs
}

func isAllWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n', '\f', '\v':
		default:
			return false
		}
	}
	return true
}

// unfoldSpaces matches PHP's Token and SubjectToken whitespace unfolding:
// newlines followed by whitespace collapse to the first whitespace char;
// bare newlines become a single space.
func unfoldSpaces(s string, subjectMode bool) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\r' || s[i] == '\n' {
			for i < len(s) && (s[i] == '\r' || s[i] == '\n') {
				i++
			}
			if i < len(s) && (s[i] == ' ' || s[i] == '\t') {
				firstWS := s[i]
				b.WriteByte(firstWS)
				i++
				if subjectMode {
					for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
						i++
					}
				}
			} else {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// headerPartPiece is an internal token used by ContainerPart space-filtering logic.
type headerPartPiece struct {
	value                 string
	raw                   string
	isSpace               bool
	canIgnoreSpacesBefore bool
	canIgnoreSpacesAfter  bool
	isComment             bool
	isQuoted              bool
	isMime                bool
	comment               string
	charset               string
	language              string
}

// filterAndJoinPieces mirrors PHP's ContainerPart::filterIgnoredSpaces + implode.
func filterAndJoinPieces(pieces []headerPartPiece) string {
	if len(pieces) == 0 {
		return ""
	}
	sentinel := headerPartPiece{
		isSpace:               true,
		canIgnoreSpacesBefore: true,
		canIgnoreSpacesAfter:  true,
	}
	filtered := make([]headerPartPiece, 0, len(pieces)+1)
	filtered = append(filtered, sentinel)

	for i := 0; i < len(pieces); i++ {
		p := pieces[i]
		if p.isComment {
			continue
		}
		var next headerPartPiece
		isLast := true
		for j := i + 1; j < len(pieces); j++ {
			if !pieces[j].isComment {
				next = pieces[j]
				isLast = false
				break
			}
		}
		if isLast {
			next = sentinel
		}
		last := filtered[len(filtered)-1]
		if p.isSpace && isLast {
			if last.isSpace && len(filtered) > 1 {
				filtered = filtered[:len(filtered)-1]
			}
			continue
		}
		if p.isSpace && (last.isSpace || (last.canIgnoreSpacesAfter && next.canIgnoreSpacesBefore)) {
			continue
		}
		filtered = append(filtered, p)
	}
	var b strings.Builder
	for _, p := range filtered[1:] {
		b.WriteString(p.value)
	}
	return b.String()
}

// headerScanContext carries per-header token and comment nesting limits.
type headerScanContext struct {
	maxTokens       int
	maxCommentDepth int
	tokensUsed      int
	truncated       bool
	budget          *headerBudget
	errs            *errorBag
	headerName      string
}

func (c *headerScanContext) consumeToken() bool {
	limit := c.maxTokens
	if limit <= 0 {
		limit = DefaultMaxHeaderTokenCount
	}
	if c.tokensUsed >= limit || (c.budget != nil && c.budget.remainingTokens <= 0) {
		if !c.truncated {
			c.truncated = true
			if c.errs != nil {
				c.errs.addError(
					"Header::"+c.headerName,
					"Header value token limit reached, the remainder was not parsed",
					LevelError,
					ErrMaxHeaderTokensExceeded,
				)
			}
		}
		return false
	}
	c.tokensUsed++
	c.budget.consumeTokens(1)
	return true
}

// scanComment consumes a parenthesized RFC 5322 comment starting at s[pos] == '('.
// Returns the decoded comment text (without outer parens) and the index after ')'.
// Comments nested deeper than maxCommentDepth are consumed and discarded cleanly.
func scanComment(s string, pos int, ctx *headerScanContext) (string, int) {
	if pos >= len(s) || s[pos] != '(' {
		return "", pos
	}
	maxDepth := DefaultMaxCommentDepth
	if ctx != nil && ctx.maxCommentDepth > 0 {
		maxDepth = ctx.maxCommentDepth
	}
	depth := 1
	pos++
	var raw strings.Builder
	inQuote := false
	for pos < len(s) && depth > 0 {
		ch := s[pos]
		if ch == '\\' && pos+1 < len(s) {
			if depth <= maxDepth {
				if s[pos+1] == '\r' && pos+2 < len(s) && s[pos+2] == '\n' {
					raw.WriteString("\r\n")
					pos += 3
					continue
				}
				raw.WriteByte(s[pos+1])
			}
			pos += 2
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			if depth <= maxDepth {
				raw.WriteByte(ch)
			}
			pos++
			continue
		}
		if !inQuote {
			if ch == '(' {
				depth++
				if depth <= maxDepth {
					raw.WriteByte(ch)
				}
				pos++
				continue
			}
			if ch == ')' {
				depth--
				if depth > 0 && depth < maxDepth {
					raw.WriteByte(ch)
				}
				pos++
				continue
			}
		}
		if depth <= maxDepth {
			raw.WriteByte(ch)
		}
		pos++
	}
	decoded, errs := decodeMimeWordsInString(raw.String())
	if ctx != nil && ctx.errs != nil {
		for _, err := range errs {
			ctx.errs.addError("Header::"+ctx.headerName, err.Error(), LevelError, err)
		}
	}
	return strings.TrimSpace(decoded), pos
}

// scanQuotedString consumes a double-quoted string starting at s[pos] == '"'.
// Returns the unquoted (and optionally MIME-decoded) value and index after closing '"'.
func scanQuotedString(s string, pos int, decodeMime bool, ctx *headerScanContext) (string, int) {
	if pos >= len(s) || s[pos] != '"' {
		return "", pos
	}
	pos++
	var raw strings.Builder
	for pos < len(s) {
		ch := s[pos]
		if ch == '\\' && pos+1 < len(s) {
			if s[pos+1] == '\r' && pos+2 < len(s) && s[pos+2] == '\n' {
				raw.WriteString("\r\n")
				pos += 3
				continue
			}
			raw.WriteByte(s[pos+1])
			pos += 2
			continue
		}
		if ch == '"' {
			pos++
			break
		}
		raw.WriteByte(ch)
		pos++
	}
	val := raw.String()
	if decodeMime {
		decoded, errs := decodeMimeWordsInString(val)
		if ctx != nil && ctx.errs != nil {
			for _, err := range errs {
				ctx.errs.addError("Header::"+ctx.headerName, err.Error(), LevelError, err)
			}
		}
		return decoded, pos
	}
	decoded, err := decodeHeaderBytes(unfoldSpaces(val, false), "", false)
	if err != nil && ctx != nil && ctx.errs != nil {
		ctx.errs.addError("Header::"+ctx.headerName, err.Error(), LevelError, err)
	}
	return decoded, pos
}
