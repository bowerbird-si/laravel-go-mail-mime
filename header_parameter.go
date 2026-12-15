// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Parameter represents a single parsed name/value parameter from a
// [ParameterHeader] (PHP equivalent: ParameterPart / SplitParameterPart).
type Parameter struct {
	// Name is the parameter name (RFC 2231 suffix stripped).
	Name string
	// Value is the decoded parameter value (RFC 2047 and RFC 2231 decoded).
	Value string
	// Charset is the RFC 2231 charset if specified.
	Charset string
	// Language is the RFC 2231 / RFC 1766 language tag if specified.
	Language string
}

// ParameterHeader represents a header with an optional main value and
// semicolon-separated parameters such as Content-Type and Content-Disposition
// (PHP equivalent: ZBateson\MailMimeParser\Header\ParameterHeader).
type ParameterHeader struct {
	baseHeader
	parameters map[string]Parameter
	paramOrder []string
}

// Kind returns [HeaderKindParameter].
func (h *ParameterHeader) Kind() HeaderKind { return HeaderKindParameter }

// HasParameter reports whether parameter name exists (case-insensitive)
// (PHP equivalent: ParameterHeader::hasParameter).
func (h *ParameterHeader) HasParameter(name string) bool {
	_, ok := h.parameters[strings.ToLower(name)]
	return ok
}

// ValueFor returns the value of parameter name, or defaultValue if not set
// (PHP equivalent: ParameterHeader::getValueFor).
func (h *ParameterHeader) ValueFor(name string, defaultValue ...string) string {
	if p, ok := h.parameters[strings.ToLower(name)]; ok {
		return p.Value
	}
	if len(defaultValue) > 0 {
		return defaultValue[0]
	}
	return ""
}

// Parameter returns the full [Parameter] struct for name, and whether it existed.
func (h *ParameterHeader) Parameter(name string) (Parameter, bool) {
	p, ok := h.parameters[strings.ToLower(name)]
	return p, ok
}

// Parameters returns all parsed parameters in their original order.
func (h *ParameterHeader) Parameters() []Parameter {
	out := make([]Parameter, 0, len(h.paramOrder))
	for _, k := range h.paramOrder {
		out = append(out, h.parameters[k])
	}
	return out
}

// DecodedValue returns the reconstructed header value with decoded parameters,
// matching ParameterHeader::getDecodedValue.
func (h *ParameterHeader) DecodedValue() string {
	var b strings.Builder
	b.WriteString(h.Value())
	for _, k := range h.paramOrder {
		p := h.parameters[k]
		if p.Name != "" {
			b.WriteString("; ")
			b.WriteString(p.Name)
			b.WriteByte('=')
			b.WriteString(p.Value)
		}
	}
	return b.String()
}

var (
	reRFC2231Name  = regexp.MustCompile(`^\s*([^*]+)\*(\d*)(\*)?$`)
	reRFC2231Value = regexp.MustCompile(`^([^']*)'([^']*)'(.*)$`)
)

type rawParamPiece struct {
	name     string
	rawValue string
	index    int
	hasIndex bool
	encoded  bool
	charset  string
	language string
	order    int
}

func parseParameterHeader(name, value string, lim Limits, budget *headerBudget) *ParameterHeader {
	h := &ParameterHeader{
		baseHeader: baseHeader{name: name, rawValue: value},
		parameters: make(map[string]Parameter),
	}
	h.validateBasic()
	if value == "" {
		return h
	}
	ctx := &headerScanContext{
		maxTokens:       lim.MaxHeaderTokenCount,
		maxCommentDepth: lim.MaxCommentDepth,
		budget:          budget,
		errs:            &h.errs,
		headerName:      name,
	}

	var all []HeaderPart
	var comments []string
	var entries []paramEntry

	pos := 0
	for pos < len(value) {
		if !ctx.consumeToken() {
			rem := strings.TrimSpace(value[pos:])
			if rem != "" {
				entries = append(entries, paramEntry{isValueOnly: true, mainValue: rem})
			}
			break
		}
		// Skip empty semicolons or leading whitespace.
		for pos < len(value) && (value[pos] == ';' || value[pos] == ' ' || value[pos] == '\t' || value[pos] == '\r' || value[pos] == '\n') {
			pos++
		}
		if pos >= len(value) {
			break
		}
		entry, ok := scanParameterSegment(value, &pos, ctx, &comments)
		if ok {
			entries = append(entries, entry)
		}
	}

	// Group RFC 2231 split parameter pieces under their lowercase base name,
	// preserving insertion order of first occurrence (matching ParameterConsumerService::processParts).
	type slot struct {
		isSplit bool
		nameKey string
		single  paramEntry
		splits  []rawParamPiece
	}
	var slots []slot
	splitSlotIdx := make(map[string]int)

	for i, e := range entries {
		if e.isValueOnly {
			slots = append(slots, slot{single: e})
			continue
		}
		rawName := e.paramName
		rawVal := e.paramValue
		p := rawParamPiece{
			name:     rawName,
			rawValue: rawVal,
			order:    i,
		}
		if m := reRFC2231Name.FindStringSubmatch(rawName); m != nil {
			p.name = strings.TrimSpace(m[1])
			if m[2] != "" {
				if idx, err := strconv.Atoi(m[2]); err == nil {
					p.index = idx
					p.hasIndex = true
				}
			}
			p.encoded = (m[2] == "") || (m[3] != "")
		}
		if p.encoded {
			if m := reRFC2231Value.FindStringSubmatch(p.rawValue); m != nil {
				if m[1] != "" {
					p.charset = m[1]
				}
				if m[2] != "" {
					p.language = m[2]
				}
				p.rawValue = m[3]
			}
		}
		if p.hasIndex {
			key := strings.ToLower(p.name)
			if idx, exists := splitSlotIdx[key]; exists {
				slots[idx].splits = append(slots[idx].splits, p)
			} else {
				splitSlotIdx[key] = len(slots)
				slots = append(slots, slot{
					isSplit: true,
					nameKey: key,
					splits:  []rawParamPiece{p},
				})
			}
		} else {
			val := p.rawValue
			if p.encoded {
				val = decodeRFC2231Value(p.rawValue, p.charset, &h.errs, name)
			}
			slots = append(slots, slot{
				single: paramEntry{
					paramName:  p.name,
					paramValue: val,
					charset:    p.charset,
					language:   p.language,
				},
			})
		}
	}

	// Materialize final parts & parameter map.
	for _, sl := range slots {
		if sl.isSplit {
			param := assembleSplitParameter(sl.splits, &h.errs, name)
			key := strings.ToLower(param.Name)
			if _, exists := h.parameters[key]; !exists {
				h.paramOrder = append(h.paramOrder, key)
			}
			h.parameters[key] = param
			all = append(all, HeaderPart{Name: param.Name, Value: param.Value})
		} else if sl.single.isValueOnly {
			all = append(all, HeaderPart{Value: sl.single.mainValue})
		} else {
			param := Parameter{
				Name:     sl.single.paramName,
				Value:    sl.single.paramValue,
				Charset:  sl.single.charset,
				Language: sl.single.language,
			}
			key := strings.ToLower(param.Name)
			if _, exists := h.parameters[key]; !exists {
				h.paramOrder = append(h.paramOrder, key)
			}
			h.parameters[key] = param
			all = append(all, HeaderPart{Name: param.Name, Value: param.Value})
		}
	}
	for _, c := range comments {
		all = append(all, HeaderPart{Comment: c, IsComment: true})
	}
	h.setPartsFromAll(all, nil)
	return h
}

type paramEntry struct {
	isValueOnly bool
	mainValue   string
	paramName   string
	paramValue  string
	charset     string
	language    string
}

func scanParameterSegment(s string, pos *int, ctx *headerScanContext, comments *[]string) (paramEntry, bool) {
	var namePieces []headerPartPiece
	hasEquals := false

	for *pos < len(s) {
		if ctx != nil && !ctx.consumeToken() {
			rem := strings.TrimSpace(s[*pos:])
			*pos = len(s)
			if rem != "" {
				namePieces = append(namePieces, headerPartPiece{value: rem, raw: rem})
			}
			break
		}
		ch := s[*pos]
		if ch == ';' {
			*pos++
			break
		}
		if ch == '=' {
			// Ensure it is not an RFC 2047 encoded word "=?" in the value-only position.
			if end, ok := matchMimeWordAt(s, *pos); ok {
				raw := s[*pos:end]
				tok := decodeMimeToken(raw)
				if tok.err != nil && ctx != nil && ctx.errs != nil {
					ctx.errs.addError("Header::"+ctx.headerName, tok.err.Error(), LevelError, tok.err)
				}
				namePieces = append(namePieces, headerPartPiece{
					value:                 tok.value,
					raw:                   raw,
					isMime:                true,
					canIgnoreSpacesBefore: true,
					canIgnoreSpacesAfter:  true,
				})
				*pos = end
				continue
			}
			*pos++
			hasEquals = true
			break
		}
		if ch == '(' {
			c, next := scanComment(s, *pos, ctx)
			*comments = append(*comments, c)
			namePieces = append(namePieces, headerPartPiece{isComment: true, comment: c})
			*pos = next
			continue
		}
		if ch == '"' {
			q, next := scanQuotedString(s, *pos, true, ctx)
			namePieces = append(namePieces, headerPartPiece{value: q, raw: s[*pos:next], isQuoted: true})
			*pos = next
			continue
		}
		if ch == '\\' {
			if *pos+1 < len(s) {
				namePieces = append(namePieces, headerPartPiece{value: string(s[*pos+1]), raw: s[*pos : *pos+2]})
				*pos += 2
			} else {
				namePieces = append(namePieces, headerPartPiece{value: `\`, raw: `\`})
				*pos++
			}
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			start := *pos
			for *pos < len(s) && (s[*pos] == ' ' || s[*pos] == '\t' || s[*pos] == '\r' || s[*pos] == '\n') {
				*pos++
			}
			namePieces = append(namePieces, headerPartPiece{
				value:                 " ",
				raw:                   s[start:*pos],
				isSpace:               true,
				canIgnoreSpacesBefore: true,
				canIgnoreSpacesAfter:  true,
			})
			continue
		}
		start := *pos
		for *pos < len(s) {
			c := s[*pos]
			if c == ';' || c == '=' || c == '(' || c == '"' || c == '\\' ||
				c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			*pos++
		}
		if *pos == start {
			*pos++
		}
		rawTok := s[start:*pos]
		dec, _ := decodeHeaderBytes(rawTok, "", false)
		namePieces = append(namePieces, headerPartPiece{value: dec, raw: rawTok})
	}

	left := strings.TrimSpace(filterAndJoinPieces(namePieces))
	if !hasEquals {
		if left == "" {
			return paramEntry{}, false
		}
		return paramEntry{isValueOnly: true, mainValue: left}, true
	}

	// Check if this is a split parameter (name*N) whose unencoded segments may split
	// a single RFC 2047 word across pieces; keep raw MIME words for split unencoded pieces
	// so SplitParameterPart can join and decode them (matching SplitParameterPart::combineAdjacentUnencodedParts).
	isSplit := false
	isEncoded := false
	if m := reRFC2231Name.FindStringSubmatch(left); m != nil {
		isSplit = m[2] != ""
		isEncoded = m[2] == "" || m[3] != ""
	}
	decodeMimeInVal := !(isSplit && !isEncoded)

	var valPieces []headerPartPiece
	for *pos < len(s) {
		if ctx != nil && !ctx.consumeToken() {
			rem := strings.TrimSpace(s[*pos:])
			*pos = len(s)
			if rem != "" {
				valPieces = append(valPieces, headerPartPiece{value: rem, raw: rem})
			}
			break
		}
		ch := s[*pos]
		if ch == ';' {
			*pos++
			break
		}
		if ch == '(' {
			c, next := scanComment(s, *pos, ctx)
			*comments = append(*comments, c)
			valPieces = append(valPieces, headerPartPiece{isComment: true, comment: c})
			*pos = next
			continue
		}
		if ch == '"' {
			q, next := scanQuotedString(s, *pos, decodeMimeInVal, ctx)
			valPieces = append(valPieces, headerPartPiece{value: q, raw: s[*pos:next], isQuoted: true})
			*pos = next
			continue
		}
		if decodeMimeInVal {
			if end, ok := matchMimeWordAt(s, *pos); ok {
				raw := s[*pos:end]
				tok := decodeMimeToken(raw)
				if tok.err != nil && ctx != nil && ctx.errs != nil {
					ctx.errs.addError("Header::"+ctx.headerName, tok.err.Error(), LevelError, tok.err)
				}
				valPieces = append(valPieces, headerPartPiece{
					value:                 tok.value,
					raw:                   raw,
					isMime:                true,
					canIgnoreSpacesBefore: true,
					canIgnoreSpacesAfter:  true,
				})
				*pos = end
				continue
			}
		}
		if ch == '\\' {
			if *pos+1 < len(s) {
				valPieces = append(valPieces, headerPartPiece{value: string(s[*pos+1]), raw: s[*pos : *pos+2]})
				*pos += 2
			} else {
				valPieces = append(valPieces, headerPartPiece{value: `\`, raw: `\`})
				*pos++
			}
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			start := *pos
			for *pos < len(s) && (s[*pos] == ' ' || s[*pos] == '\t' || s[*pos] == '\r' || s[*pos] == '\n') {
				*pos++
			}
			valPieces = append(valPieces, headerPartPiece{
				value:                 " ",
				raw:                   s[start:*pos],
				isSpace:               true,
				canIgnoreSpacesBefore: true,
				canIgnoreSpacesAfter:  true,
			})
			continue
		}
		start := *pos
		for *pos < len(s) {
			c := s[*pos]
			if c == ';' || c == '(' || c == '"' || c == '\\' ||
				c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			if decodeMimeInVal && c == '=' && *pos > start {
				if _, ok := matchMimeWordAt(s, *pos); ok {
					break
				}
			}
			*pos++
		}
		if *pos == start {
			*pos++
		}
		rawTok := s[start:*pos]
		dec := rawTok
		if decodeMimeInVal {
			dec, _ = decodeHeaderBytes(rawTok, "", false)
		}
		valPieces = append(valPieces, headerPartPiece{value: dec, raw: rawTok})
	}

	val := filterAndJoinPieces(valPieces)
	return paramEntry{
		paramName:  left,
		paramValue: val,
	}, true
}

func assembleSplitParameter(pieces []rawParamPiece, errs *errorBag, headerName string) Parameter {
	sorted := slices.Clone(pieces)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].index < sorted[j].index
	})
	first := sorted[0]
	charset := first.charset
	language := first.language

	var b strings.Builder
	var unencodedRun strings.Builder
	var encodedRun strings.Builder
	encodedCS := ""
	flushUnencoded := func() {
		if unencodedRun.Len() == 0 {
			return
		}
		dec, mimeErrs := decodeMimeWordsInString(unencodedRun.String())
		for _, err := range mimeErrs {
			errs.addError("Header::"+headerName, err.Error(), LevelError, err)
		}
		b.WriteString(dec)
		unencodedRun.Reset()
	}
	flushEncoded := func() {
		if encodedRun.Len() == 0 {
			return
		}
		dec, err := decodeHeaderBytes(encodedRun.String(), encodedCS, encodedCS != "")
		if err != nil && errs != nil {
			errs.addError("Header::"+headerName, err.Error(), LevelError, err)
		}
		b.WriteString(strings.NewReplacer("\r", "", "\n", "").Replace(dec))
		encodedRun.Reset()
		encodedCS = ""
	}

	for _, p := range sorted {
		if !p.encoded {
			flushEncoded()
			unencodedRun.WriteString(p.rawValue)
			continue
		}
		flushUnencoded()
		cs := p.charset
		if cs == "" {
			cs = charset
		}
		if encodedRun.Len() > 0 && !strings.EqualFold(encodedCS, cs) {
			flushEncoded()
		}
		encodedCS = cs
		encodedRun.WriteString(rawURLDecodeForgiving(p.rawValue))
	}
	flushEncoded()
	flushUnencoded()

	return Parameter{
		Name:     first.name,
		Value:    b.String(),
		Charset:  charset,
		Language: language,
	}
}

func decodeRFC2231Value(raw, charset string, errs *errorBag, headerName string) string {
	// Percent-decode forgivingly (matching PHP rawurldecode: invalid %xx stays literal).
	pct := rawURLDecodeForgiving(raw)
	dec, err := decodeHeaderBytes(pct, charset, charset != "")
	if err != nil && errs != nil {
		errs.addError("Header::"+headerName, err.Error(), LevelError, err)
	}
	return strings.NewReplacer("\r", "", "\n", "").Replace(dec)
}

func rawURLDecodeForgiving(s string) string {
	if !strings.ContainsRune(s, '%') {
		return s
	}
	if unescaped, err := url.PathUnescape(s); err == nil {
		return unescaped
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := fromHex(s[i+1]); ok1 {
				if lo, ok2 := fromHex(s[i+2]); ok2 {
					b.WriteByte((hi << 4) | lo)
					i += 3
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
