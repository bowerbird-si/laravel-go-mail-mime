// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
)

// DateHeader represents a Date, Resent-Date, Delivery-Date, Expires,
// Expiry-Date, or Reply-By header (PHP equivalent:
// ZBateson\MailMimeParser\Header\DateHeader).
type DateHeader struct {
	baseHeader
	date *time.Time
}

// Kind returns [HeaderKindDate].
func (h *DateHeader) Kind() HeaderKind { return HeaderKindDate }

// DateTime returns the parsed [time.Time] pointer, or nil if the header could
// not be parsed (PHP equivalent: DateHeader::getDateTime / getDateTimeImmutable).
func (h *DateHeader) DateTime() *time.Time {
	if h.date == nil {
		return nil
	}
	t := *h.date
	return &t
}

var (
	reMissingPlusTZ  = regexp.MustCompile(` ([0-9]{4})$`)
	reTrailingUT     = regexp.MustCompile(`UT$`)
	reLeadingWeekday = regexp.MustCompile(`^\p{L}+,\s*`)
	reExtraSpaces    = regexp.MustCompile(`\s+`)
	reTwoDigitYear   = regexp.MustCompile(`^(\d{1,2}\s+[A-Za-z]{3,9}\s+)(\d{2})(\s+\d{1,2}:\d{2})`)
)

func parseDateHeader(name, value string, lim Limits, budget *headerBudget) *DateHeader {
	h := &DateHeader{baseHeader: baseHeader{name: name, rawValue: value}}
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
	pieces, comments := scanGenericTokens(value, true, true, ctx)
	dateStr := strings.TrimSpace(filterAndJoinPieces(pieces))
	var all []HeaderPart
	if dateStr != "" {
		all = append(all, HeaderPart{Value: dateStr})
	}
	for _, c := range comments {
		all = append(all, HeaderPart{Comment: c, IsComment: true})
	}
	h.setPartsFromAll(all, nil)
	if dateStr != "" {
		if t, ok := parseEmailDate(dateStr); ok {
			h.date = &t
		} else {
			h.errs.addError("Header::"+name, `Unable to parse date from header: "`+dateStr+`"`, LevelError, ErrInvalidHeader)
		}
	}
	return h
}

// parseEmailDate parses RFC 5322, RFC 2822, RFC 822, and common non-compliant
// mail date formats matching DatePart::__construct.
func parseEmailDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	s = reExtraSpaces.ReplaceAllString(s, " ")

	// Missing "+" in timezone definition, e.g. "Thu, 13 Mar 2014 15:02:47 0000".
	if reMissingPlusTZ.MatchString(s) {
		s = reMissingPlusTZ.ReplaceAllString(s, " +$1")
	} else if reTrailingUT.MatchString(s) {
		s += "C"
	}

	// Strip leading weekday (handles non-English or wrong weekdays cleanly).
	s = reLeadingWeekday.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)

	// Expand 2-digit years matching PHP DateTime (00-69 -> 2000-2069, 70-99 -> 1970-1999).
	s = reTwoDigitYear.ReplaceAllStringFunc(s, func(match string) string {
		m := reTwoDigitYear.FindStringSubmatch(match)
		if len(m) != 4 {
			return match
		}
		yy := (int(m[2][0]-'0') * 10) + int(m[2][1]-'0')
		century := "19"
		if yy <= 69 {
			century = "20"
		}
		return m[1] + century + m[2] + m[3]
	})

	// Normalize obsolete RFC 2822 zone names (EST, PST, GMT, etc.) to explicit
	// numeric offsets BEFORE mail.ParseDate / time.Parse so Go never fabricates
	// a +0000 offset for unknown abbreviations.
	norm := replaceObsoleteTZ(s)
	if t, err := mail.ParseDate(norm); err == nil {
		return t, true
	}
	if norm != s {
		if t, err := mail.ParseDate(s); err == nil {
			return t, true
		}
	}

	// Try explicit RFC / email / ISO / ctime layouts with optional timezone.
	layouts := []string{
		"2 Jan 2006 15:04:05 -0700",
		"2 Jan 2006 15:04:05 MST",
		"2 Jan 2006 15:04:05 -07:00",
		"2 Jan 2006 15:04 -0700",
		"2 Jan 2006 15:04 MST",
		"2 Jan 2006 15:04:05",
		"2 Jan 2006 15:04",
		"2 Jan 06 15:04:05 -0700",
		"2 Jan 06 15:04:05 MST",
		"2 Jan 06 15:04 -0700",
		"2 Jan 06 15:04 MST",
		"2 Jan 06 15:04:05",
		"2 January 2006 15:04:05 -0700",
		"2 January 2006 15:04:05 MST",
		"2 January 2006 15:04:05",
		"Jan 2 15:04:05 2006 -0700",
		"Jan 2 15:04:05 2006 MST",
		"Jan 2 15:04:05 2006",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 MST",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}

	for _, candidate := range []string{norm, s} {
		for _, layout := range layouts {
			if t, err := time.Parse(layout, candidate); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

var obsoleteTZOffsets = map[string]string{
	"GMT":  "+0000",
	"UTC":  "+0000",
	"UT":   "+0000",
	"Z":    "+0000",
	"EST":  "-0500",
	"EDT":  "-0400",
	"CST":  "-0600",
	"CDT":  "-0500",
	"MST":  "-0700",
	"MDT":  "-0600",
	"PST":  "-0800",
	"PDT":  "-0700",
	"CET":  "+0100",
	"CEST": "+0200",
	"EET":  "+0200",
	"EEST": "+0300",
	"WET":  "+0000",
	"WEST": "+0100",
	"BST":  "+0100",
	"JST":  "+0900",
}

func replaceObsoleteTZ(s string) string {
	idx := strings.LastIndexByte(s, ' ')
	if idx < 0 {
		return s
	}
	tz := strings.ToUpper(s[idx+1:])
	if off, ok := obsoleteTZOffsets[tz]; ok {
		return s[:idx+1] + off
	}
	return s
}
