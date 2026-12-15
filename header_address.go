// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"slices"
	"strings"
)

// Address represents a single email address and optional display name
// (PHP equivalent: ZBateson\MailMimeParser\Header\Part\AddressPart).
type Address struct {
	// Name is the decoded display name, or empty if absent.
	Name string
	// Email is the email address (angle brackets stripped).
	Email string
}

// String formats the address as "Name <email>" or "email".
func (a Address) String() string {
	if a.Name != "" {
		return a.Name + " <" + a.Email + ">"
	}
	return a.Email
}

// AddressGroup represents a named RFC 5322 address group ("Group: a@b, c@d;")
// (PHP equivalent: ZBateson\MailMimeParser\Header\Part\AddressGroupPart).
type AddressGroup struct {
	// Name is the decoded group name.
	Name string
	// Addresses contains the member addresses of this group.
	Addresses []Address
}

// AddressHeader represents an address list header such as From, To, Cc, Bcc, or
// Reply-To (PHP equivalent: ZBateson\MailMimeParser\Header\AddressHeader).
type AddressHeader struct {
	baseHeader
	addresses []Address
	groups    []AddressGroup
	items     []addressItem // preserves exact order of standalone addresses and groups
}

type addressItem struct {
	isGroup bool
	addr    Address
	group   AddressGroup
}

// Kind returns [HeaderKindAddress].
func (h *AddressHeader) Kind() HeaderKind { return HeaderKindAddress }

// Addresses returns all addresses in the header, including those inside groups
// (PHP equivalent: AddressHeader::getAddresses).
func (h *AddressHeader) Addresses() []Address {
	return slices.Clone(h.addresses)
}

// Groups returns all address groups in the header
// (PHP equivalent: AddressHeader::getGroups).
func (h *AddressHeader) Groups() []AddressGroup {
	out := make([]AddressGroup, len(h.groups))
	for i, g := range h.groups {
		out[i] = AddressGroup{
			Name:      g.Name,
			Addresses: slices.Clone(g.Addresses),
		}
	}
	return out
}

// HasAddress reports whether any address in the header matches email
// case-insensitively (PHP equivalent: AddressHeader::hasAddress).
func (h *AddressHeader) HasAddress(email string) bool {
	for _, a := range h.addresses {
		if strings.EqualFold(a.Email, email) {
			return true
		}
	}
	return false
}

// Email returns the first email address in the header, or empty string
// (PHP equivalent: AddressHeader::getEmail).
func (h *AddressHeader) Email() string {
	if len(h.addresses) == 0 {
		return ""
	}
	return h.addresses[0].Email
}

// PersonName returns the display name of the first address, or empty string
// (PHP equivalent: AddressHeader::getPersonName).
func (h *AddressHeader) PersonName() string {
	if len(h.addresses) == 0 {
		return ""
	}
	return h.addresses[0].Name
}

// DecodedValue returns the full decoded address list matching
// AddressHeader::getDecodedValue.
func (h *AddressHeader) DecodedValue() string {
	parts := make([]string, 0, len(h.items))
	for _, it := range h.items {
		if it.isGroup {
			addrs := make([]string, len(it.group.Addresses))
			for i, a := range it.group.Addresses {
				addrs[i] = a.String()
			}
			parts = append(parts, it.group.Name+": "+strings.Join(addrs, ", ")+";")
		} else {
			parts = append(parts, it.addr.String())
		}
	}
	return strings.Join(parts, ", ")
}

func parseAddressHeader(name, value string, lim Limits, budget *headerBudget) *AddressHeader {
	h := &AddressHeader{baseHeader: baseHeader{name: name, rawValue: value}}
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

	pos := 0
	var all []HeaderPart
	var comments []string
	items := parseAddressList(value, &pos, false, ctx, &comments)
	for _, it := range items {
		if it.isGroup {
			h.groups = append(h.groups, it.group)
			h.addresses = append(h.addresses, it.group.Addresses...)
			h.items = append(h.items, it)
			all = append(all, HeaderPart{Name: it.group.Name, Value: it.group.Name})
		} else {
			h.addresses = append(h.addresses, it.addr)
			h.items = append(h.items, it)
			all = append(all, HeaderPart{Name: it.addr.Name, Value: it.addr.Email})
			if it.addr.Email == "" {
				h.errs.addError("Header::"+name, "Address doesn't contain an email address", LevelError, ErrInvalidHeader)
			}
		}
	}
	for _, c := range comments {
		all = append(all, HeaderPart{Comment: c, IsComment: true})
	}
	h.setPartsFromAll(all, nil)
	return h
}

func parseAddressList(s string, pos *int, stopOnSemi bool, ctx *headerScanContext, comments *[]string) []addressItem {
	var items []addressItem
	for *pos < len(s) {
		if stopOnSemi && s[*pos] == ';' {
			*pos++
			break
		}
		if s[*pos] == ',' {
			*pos++
			continue
		}
		if s[*pos] == ';' && !stopOnSemi {
			*pos++
			continue
		}
		item, ok := parseSingleAddressOrGroup(s, pos, stopOnSemi, ctx, comments)
		if ok {
			items = append(items, item)
		}
	}
	return items
}

func parseSingleAddressOrGroup(s string, pos *int, inGroup bool, ctx *headerScanContext, comments *[]string) (addressItem, bool) {
	var namePieces []headerPartPiece
	var angleEmail string
	hasAngle := false
	hasAnyToken := false

	for *pos < len(s) {
		if ctx != nil && !ctx.consumeToken() {
			rem := strings.TrimSpace(s[*pos:])
			*pos = len(s)
			if rem != "" {
				namePieces = append(namePieces, headerPartPiece{value: rem, raw: rem})
				hasAnyToken = true
			}
			break
		}
		ch := s[*pos]
		if ch == ',' {
			*pos++
			break
		}
		if ch == ';' {
			if !inGroup {
				*pos++
			}
			break
		}
		if ch == ':' && !hasAngle {
			// Start of an address group!
			*pos++
			groupName := filterAndJoinPieces(namePieces)
			members := parseAddressList(s, pos, true, ctx, comments)
			var addrs []Address
			for _, m := range members {
				if m.isGroup {
					addrs = append(addrs, m.group.Addresses...)
				} else {
					addrs = append(addrs, m.addr)
				}
			}
			return addressItem{
				isGroup: true,
				group: AddressGroup{
					Name:      groupName,
					Addresses: addrs,
				},
			}, true
		}
		if ch == '<' {
			email, next := scanAngleEmail(s, *pos, ctx, comments)
			*pos = next
			angleEmail = email
			hasAngle = true
			hasAnyToken = true
			// Per AddressConsumerService::processParts, ignore anything after the angle addr until ',' or ';'.
			for *pos < len(s) && s[*pos] != ',' && s[*pos] != ';' {
				if s[*pos] == '(' {
					c, nextC := scanComment(s, *pos, ctx)
					*comments = append(*comments, c)
					*pos = nextC
				} else if s[*pos] == '"' {
					_, nextQ := scanQuotedString(s, *pos, false, ctx)
					*pos = nextQ
				} else if s[*pos] == '\\' && *pos+1 < len(s) {
					*pos += 2
				} else {
					*pos++
				}
			}
			continue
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
			namePieces = append(namePieces, headerPartPiece{
				value:    q,
				raw:      s[*pos:next],
				isQuoted: true,
			})
			*pos = next
			hasAnyToken = true
			continue
		}
		if ch == '=' && *pos+1 < len(s) && s[*pos+1] == '?' {
			if loc := reMimeWordFind.FindStringIndex(s[*pos:]); loc != nil && loc[0] == 0 {
				raw := s[*pos : *pos+loc[1]]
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
				*pos += loc[1]
				hasAnyToken = true
				continue
			}
		}
		if ch == '\\' && *pos+1 < len(s) {
			if s[*pos+1] == '\r' && *pos+2 < len(s) && s[*pos+2] == '\n' {
				namePieces = append(namePieces, headerPartPiece{value: "\r\n", raw: "\\\r\n"})
				*pos += 3
				hasAnyToken = true
				continue
			}
			lit := string(s[*pos+1])
			namePieces = append(namePieces, headerPartPiece{value: lit, raw: s[*pos : *pos+2]})
			*pos += 2
			hasAnyToken = true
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
			if c == ',' || c == ';' || c == ':' || c == '<' || c == '>' || c == '(' || c == '"' || c == '\\' ||
				c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			if c == '=' && *pos > start && *pos+1 < len(s) && s[*pos+1] == '?' {
				if loc := reMimeWordFind.FindStringIndex(s[*pos:]); loc != nil && loc[0] == 0 {
					break
				}
			}
			*pos++
		}
		if *pos == start {
			*pos++
			continue
		}
		rawTok := s[start:*pos]
		dec, err := decodeHeaderBytes(rawTok, "", false)
		if err != nil && ctx != nil && ctx.errs != nil {
			ctx.errs.addError("Header::"+ctx.headerName, err.Error(), LevelError, err)
		}
		namePieces = append(namePieces, headerPartPiece{value: dec, raw: rawTok})
		hasAnyToken = true
	}

	if !hasAnyToken && !hasAngle {
		return addressItem{}, false
	}
	if hasAngle {
		return addressItem{
			addr: Address{
				Name:  filterAndJoinPieces(namePieces),
				Email: angleEmail,
			},
		}, true
	}
	// Bare address (no angle brackets): email is assembled from raw tokens with whitespace removed
	// and quoted local-parts re-quoted, matching AddressPart::getValueFromParts.
	var emailBuf strings.Builder
	for _, p := range namePieces {
		if p.isComment || p.isSpace {
			continue
		}
		if p.isQuoted && p.value != "" {
			escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p.value)
			emailBuf.WriteByte('"')
			emailBuf.WriteString(escaped)
			emailBuf.WriteByte('"')
			continue
		}
		if p.isMime {
			emailBuf.WriteString(stripWhitespace(p.raw))
			continue
		}
		emailBuf.WriteString(stripWhitespace(p.value))
	}
	return addressItem{
		addr: Address{
			Name:  "",
			Email: emailBuf.String(),
		},
	}, true
}

func scanAngleEmail(s string, pos int, ctx *headerScanContext, comments *[]string) (string, int) {
	if pos >= len(s) || s[pos] != '<' {
		return "", pos
	}
	pos++
	var b strings.Builder
	for pos < len(s) && s[pos] != '>' {
		ch := s[pos]
		if ch == '(' {
			c, next := scanComment(s, pos, ctx)
			*comments = append(*comments, c)
			pos = next
			continue
		}
		if ch == '"' {
			q, next := scanQuotedString(s, pos, false, ctx)
			if q != "" {
				escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(q)
				b.WriteByte('"')
				b.WriteString(escaped)
				b.WriteByte('"')
			}
			pos = next
			continue
		}
		if ch == '\\' && pos+1 < len(s) {
			b.WriteByte(s[pos+1])
			pos += 2
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			pos++
			continue
		}
		b.WriteByte(ch)
		pos++
	}
	if pos < len(s) && s[pos] == '>' {
		pos++
	}
	return b.String(), pos
}

func stripWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n', '\f', '\v':
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
