// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"regexp"
	"strings"
	"time"
)

// ReceivedDomain holds the parsed EHLO name, parenthesized hostname, and
// address of the FROM or BY clause of a [ReceivedHeader]
// (PHP equivalent: ZBateson\MailMimeParser\Header\Part\ReceivedDomainPart).
type ReceivedDomain struct {
	// Name is the self-identified EHLO/HELO name outside parentheses.
	Name string
	// Hostname is the hostname inside the parenthesized tcp-info block.
	Hostname string
	// Address is the IP address inside square brackets in the parenthesized block (brackets stripped).
	Address string
	// Value is the combined value of the clause.
	Value string
}

// ReceivedHeader represents an RFC 5321/5322 Received trace header
// (PHP equivalent: ZBateson\MailMimeParser\Header\ReceivedHeader).
type ReceivedHeader struct {
	baseHeader
	params     map[string]string
	paramOrder []string
	from       *ReceivedDomain
	by         *ReceivedDomain
	date       *time.Time
}

// Kind returns [HeaderKindReceived].
func (h *ReceivedHeader) Kind() HeaderKind { return HeaderKindReceived }

// Value returns the raw header value, matching ReceivedHeader::getValue.
func (h *ReceivedHeader) Value() string {
	return h.rawValue
}

// DecodedValue returns the reconstructed value matching PHP's
// ReceivedHeader (inherited from ParameterHeader::getDecodedValue).
func (h *ReceivedHeader) DecodedValue() string {
	var b strings.Builder
	b.WriteString(h.rawValue)
	for _, k := range h.paramOrder {
		b.WriteString("; ")
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(h.params[k])
	}
	return b.String()
}

// HasValue reports whether the raw value is non-empty.
func (h *ReceivedHeader) HasValue() bool {
	return h.rawValue != ""
}

// HasParameter reports whether the Received header contains a clause named name
// ("from", "by", "via", "with", "id", "for") case-insensitively.
func (h *ReceivedHeader) HasParameter(name string) bool {
	_, ok := h.params[strings.ToLower(name)]
	return ok
}

// ValueFor returns the parsed value for a Received clause ("from", "by", "via",
// "with", "id", "for"), or defaultValue if absent.
func (h *ReceivedHeader) ValueFor(name string, defaultValue ...string) string {
	if v, ok := h.params[strings.ToLower(name)]; ok {
		return v
	}
	if len(defaultValue) > 0 {
		return defaultValue[0]
	}
	return ""
}

// FromName returns the EHLO name from the FROM clause (PHP: getFromName).
func (h *ReceivedHeader) FromName() string {
	if h.from == nil {
		return ""
	}
	return h.from.Name
}

// FromHostname returns the hostname from the FROM clause (PHP: getFromHostname).
func (h *ReceivedHeader) FromHostname() string {
	if h.from == nil {
		return ""
	}
	return h.from.Hostname
}

// FromAddress returns the IP address from the FROM clause (PHP: getFromAddress).
func (h *ReceivedHeader) FromAddress() string {
	if h.from == nil {
		return ""
	}
	return h.from.Address
}

// ByName returns the name from the BY clause (PHP: getByName).
func (h *ReceivedHeader) ByName() string {
	if h.by == nil {
		return ""
	}
	return h.by.Name
}

// ByHostname returns the hostname from the BY clause (PHP: getByHostname).
func (h *ReceivedHeader) ByHostname() string {
	if h.by == nil {
		return ""
	}
	return h.by.Hostname
}

// ByAddress returns the IP address from the BY clause (PHP: getByAddress).
func (h *ReceivedHeader) ByAddress() string {
	if h.by == nil {
		return ""
	}
	return h.by.Address
}

// DateTime returns the timestamp after the semicolon in the Received header, or
// nil if absent or unparseable (PHP: ReceivedHeader::getDateTime).
func (h *ReceivedHeader) DateTime() *time.Time {
	if h.date == nil {
		return nil
	}
	t := *h.date
	return &t
}

var (
	// Matches ReceivedDomainPart's parenthesized hostname/address pattern.
	reReceivedDomainComment = regexp.MustCompile(`(?i)^(?:\[(?:IPv[64])?([a-f\d.:]+)\])?\s*(?:helo=)?([a-z0-9\-]+[a-z0-9\-.]+)?\s*(?:\[(?:IPv[64])?([a-f\d.:]+)\])?$`)
	reReceivedKeyword       = regexp.MustCompile(`(?i)^(from|by|via|with|id|for)$`)
)

func parseReceivedHeader(name, value string, lim Limits, budget *headerBudget) *ReceivedHeader {
	h := &ReceivedHeader{
		baseHeader: baseHeader{name: name, rawValue: value},
		params:     make(map[string]string),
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

	// Tokenize respecting comments and semicolon date separator.
	type rtok struct {
		isComment bool
		isSemi    bool
		text      string
	}
	var toks []rtok
	var allComments []string

	for pos := 0; pos < len(value); {
		if !ctx.consumeToken() {
			break
		}
		ch := value[pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			pos++
			continue
		}
		if ch == '(' {
			c, next := scanComment(value, pos, ctx)
			toks = append(toks, rtok{isComment: true, text: c})
			allComments = append(allComments, c)
			pos = next
			continue
		}
		if ch == ';' {
			toks = append(toks, rtok{isSemi: true, text: ";"})
			pos++
			// Everything after ';' is the date (possibly with trailing comment).
			rest := value[pos:]
			pieces, dateComments := scanGenericTokens(rest, true, true, ctx)
			dateStr := strings.TrimSpace(filterAndJoinPieces(pieces))
			allComments = append(allComments, dateComments...)
			if dateStr != "" {
				if t, ok := parseEmailDate(dateStr); ok {
					h.date = &t
				} else {
					h.errs.addError("Header::"+name, `Unable to parse date from header: "`+dateStr+`"`, LevelError, ErrInvalidHeader)
				}
			}
			break
		}
		start := pos
		for pos < len(value) {
			c := value[pos]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '(' || c == ';' {
				break
			}
			pos++
		}
		toks = append(toks, rtok{text: value[start:pos]})
	}

	// Walk tokens grouping under Received clauses (from, by, via, with, id, for).
	var allParts []HeaderPart
	for i := 0; i < len(toks); {
		t := toks[i]
		if t.isSemi {
			break
		}
		if t.isComment {
			i++
			continue
		}
		if !reReceivedKeyword.MatchString(t.text) {
			i++
			continue
		}
		clause := strings.ToLower(t.text)
		i++
		var words []string
		var clauseComments []string
		for i < len(toks) {
			nt := toks[i]
			if nt.isSemi {
				break
			}
			if !nt.isComment && reReceivedKeyword.MatchString(nt.text) && strings.ToLower(nt.text) != "from" {
				// Per GenericReceivedConsumerService::isEndToken: stops on by|via|with|id|for|;
				break
			}
			if nt.isComment {
				clauseComments = append(clauseComments, nt.text)
			} else {
				words = append(words, nt.text)
			}
			i++
		}

		val := strings.TrimSpace(strings.Join(words, " "))
		if clause == "from" || clause == "by" {
			dom := &ReceivedDomain{
				Name:  val,
				Value: val,
			}
			if len(clauseComments) > 0 {
				cmt := clauseComments[0]
				if m := reReceivedDomainComment.FindStringSubmatch(cmt); m != nil {
					if val != "" {
						dom.Value = val + " (" + cmt + ")"
					} else {
						dom.Value = " (" + cmt + ")"
					}
					dom.Hostname = m[2]
					if m[1] != "" {
						dom.Address = m[1]
					} else if m[3] != "" {
						dom.Address = m[3]
					}
				}
			}
			if clause == "from" {
				h.from = dom
			} else {
				h.by = dom
			}
			if _, exists := h.params[clause]; !exists {
				h.paramOrder = append(h.paramOrder, clause)
			}
			h.params[clause] = dom.Value
			allParts = append(allParts, HeaderPart{Name: clause, Value: dom.Value})
		} else {
			if _, exists := h.params[clause]; !exists {
				h.paramOrder = append(h.paramOrder, clause)
			}
			h.params[clause] = val
			allParts = append(allParts, HeaderPart{Name: clause, Value: val})
		}
	}

	for _, c := range allComments {
		allParts = append(allParts, HeaderPart{Comment: c, IsComment: true})
	}
	h.setPartsFromAll(allParts, nil)
	return h
}
