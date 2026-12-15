// Ported from zbateson/mail-mime-parser v4.0.9 (BSD-2-Clause).

package mailmime

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Parser parses RFC 5322 / MIME and non-MIME UUEncoded email messages with
// configurable resource bounds (PHP equivalent: ZBateson\MailMimeParser\MailMimeParser).
type Parser struct {
	limits Limits
}

// NewParser constructs a [Parser] with the given options.
func NewParser(opts ...Option) *Parser {
	lim := DefaultLimits()
	for _, opt := range opts {
		if opt != nil {
			opt(&lim)
		}
	}
	return &Parser{limits: lim.normalized()}
}

// Limits returns a copy of the parser's active [Limits].
func (p *Parser) Limits() Limits {
	return p.limits
}

// Parse reads a raw RFC 5322 / MIME email from r (bounded by MaxInputBytes)
// and parses it into a [*Message] (PHP equivalent: MailMimeParser::parse).
func (p *Parser) Parse(r io.Reader) (*Message, error) {
	if r == nil {
		return p.ParseBytes(nil)
	}
	maxIn := p.limits.MaxInputBytes
	if maxIn <= 0 {
		maxIn = DefaultMaxInputBytes
	}
	lr := io.LimitReader(r, maxIn)
	raw, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	var extra [1]byte
	n, readErr := r.Read(extra[:])
	if n > 0 {
		return nil, ErrInputTooLarge
	}
	if readErr != nil && readErr != io.EOF {
		return nil, readErr
	}
	return p.ParseBytes(raw)
}

// ParseString parses a raw email from string s.
func (p *Parser) ParseString(s string) (*Message, error) {
	return p.ParseBytes([]byte(s))
}

// ParseFile opens path and parses the email message inside it.
func (p *Parser) ParseFile(path string) (*Message, error) {
	if path == "" || strings.ContainsRune(path, 0) {
		return nil, ErrInvalidFilename
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return p.Parse(f)
}

// ParseBytes parses a raw email message from raw bytes.
func (p *Parser) ParseBytes(raw []byte) (*Message, error) {
	maxIn := p.limits.MaxInputBytes
	if maxIn <= 0 {
		maxIn = DefaultMaxInputBytes
	}
	if int64(len(raw)) > maxIn {
		return nil, ErrInputTooLarge
	}
	// Make an owned copy so callers mutating raw later cannot corrupt the Message.
	buf := make([]byte, len(raw))
	copy(buf, raw)

	state := &parseState{
		data:           buf,
		pos:            0,
		limits:         p.limits,
		budget:         newHeaderBudget(p.limits.MaxMessageHeaderTokenCount, p.limits.MaxMessageHeaderCount, p.limits.MaxMessageHeaderBytes),
		liveBoundaries: make(map[string]int),
		partCount:      0,
		lastLineEndLen: 0,
	}

	root := &Part{
		isRoot:       true,
		budget:       state.budget,
		limits:       p.limits,
		rawPartBytes: buf,
		modified:     false,
	}
	state.parseHeaders(root)

	if root.IsMIME() {
		node := &mimeNode{
			part:         root,
			contentStart: -1,
			contentEnd:   -1,
			partStart:    0,
			partEnd:      len(buf),
			depth:        1,
		}
		state.registerBoundary(node)
		state.parseMimePart(node)
		state.releaseBoundary(node)
	} else {
		state.parseNonMimeMessage(root)
	}

	msg := &Message{Part: root}
	if p.limits.StrictLimits {
		// Eagerly parse all headers in strict mode so header token budget
		// exhaustion surfaces from Parse rather than only on later access.
		for _, part := range msg.AllParts(nil) {
			_ = part.AllHeaders()
		}
		for _, pe := range msg.AllErrors(LevelError) {
			if pe.Err == ErrMaxDepthExceeded ||
				pe.Err == ErrMaxPartsExceeded ||
				pe.Err == ErrMaxHeadersExceeded ||
				pe.Err == ErrMaxHeaderSizeExceeded ||
				pe.Err == ErrMaxHeaderTokensExceeded {
				return msg, pe.Err
			}
		}
	}
	return msg, nil
}

type parseState struct {
	data           []byte
	pos            int
	limits         Limits
	budget         *headerBudget
	liveBoundaries map[string]int
	partCount      int
	lastLineEndLen int
	eof            bool
}

// readLine reads a line from state.data up to \n (or EOF), returning at most
// maxKeep bytes (matching MessageParserService::readLine's 4096-byte cap) while
// advancing state.pos past the entire line. Returns (line, rawLen, ok).
func (s *parseState) readLine(maxKeep int) ([]byte, int, bool) {
	if s.pos >= len(s.data) {
		return nil, 0, false
	}
	start := s.pos
	nl := bytes.IndexByte(s.data[start:], '\n')
	var end int
	if nl >= 0 {
		end = start + nl + 1
	} else {
		end = len(s.data)
	}
	s.pos = end
	fullLen := end - start
	if maxKeep > 0 && fullLen > maxKeep {
		return s.data[start : start+maxKeep], fullLen, true
	}
	return s.data[start:end], fullLen, true
}

// readBoundaryLine matches MimeParserService::readBoundaryLine (2048-byte cap).
// Lines longer than 2047 bytes are discarded (returned empty) so they never match boundaries.
func (s *parseState) readBoundaryLine() (string, bool) {
	if s.pos >= len(s.data) {
		return "", false
	}
	start := s.pos
	nl := bytes.IndexByte(s.data[start:], '\n')
	var end int
	if nl >= 0 {
		end = start + nl + 1
	} else {
		end = len(s.data)
	}
	s.pos = end
	line := s.data[start:end]
	endLen := 0
	if bytes.HasSuffix(line, []byte("\r\n")) {
		endLen = 2
	} else if bytes.HasSuffix(line, []byte("\n")) || bytes.HasSuffix(line, []byte("\r")) {
		endLen = 1
	}
	trimmed := line[:len(line)-endLen]
	s.lastLineEndLen = endLen
	if len(line) > 2047 {
		return "", true
	}
	return string(trimmed), true
}

// parseHeaders reads RFC 5322 headers up to the first blank line, honoring per-part
// and message-wide HeaderBudget limits (matching HeaderParserService::parse).
func (s *parseState) parseHeaders(part *Part) {
	var cur strings.Builder
	count := 0
	startPos := s.pos
	discarding := false
	lineCap := s.limits.MaxHeaderLineBytes
	if lineCap <= 0 {
		lineCap = DefaultMaxHeaderLineBytes
	}

	flush := func(offset int) {
		if cur.Len() == 0 {
			return
		}
		h := cur.String()
		cur.Reset()
		count++
		s.budget.consumeHeaders(1)
		if idx := strings.IndexByte(h, ':'); idx >= 0 {
			name := h[:idx]
			val := strings.TrimSpace(h[idx+1:])
			part.headers = append(part.headers, headerEntry{
				name: name,
				raw:  val,
				norm: NormalizeHeaderName(name),
			})
		} else {
			part.errs.addError("Part", fmt.Sprintf("Invalid header found at offset: %d", offset), LevelError, ErrInvalidHeader)
		}
	}

	for {
		offset := s.pos
		lineBytes, consumed, ok := s.readLine(lineCap)
		if !ok {
			flush(offset)
			break
		}
		s.budget.consumeBytes(consumed)

		trimmedBytes := bytes.TrimRight(lineBytes, "\r\n")
		ended := len(trimmedBytes) == 0

		if !discarding && bytes.IndexByte(trimmedBytes, '\r') >= 0 {
			part.errs.addError("Part", fmt.Sprintf("Header line with a CR not followed by LF at offset: %d", offset), LevelError, ErrInvalidHeader)
		}

		isFold := !ended && len(lineBytes) > 0 && (lineBytes[0] == ' ' || lineBytes[0] == '\t')
		if ended || !isFold {
			flush(offset)
		}
		if ended {
			break
		}
		if discarding {
			continue
		}
		if isFold && cur.Len() > 0 {
			cur.WriteString("\r\n")
		}
		cur.Write(trimmedBytes)

		totalBytes := s.pos - startPos
		if count >= s.limits.MaxHeaderCount {
			part.errs.addError("Part", "Header count or total size limit reached while parsing headers", LevelError, ErrMaxHeadersExceeded)
			discarding = true
			cur.Reset()
		} else if totalBytes >= s.limits.MaxHeaderBytes {
			part.errs.addError("Part", "Header count or total size limit reached while parsing headers", LevelError, ErrMaxHeaderSizeExceeded)
			discarding = true
			cur.Reset()
		} else if s.budget.remainingHdrs == 0 {
			part.errs.addError("Part", fmt.Sprintf("Message header count limit of %d reached while parsing headers", s.budget.maxHeaders), LevelError, ErrMaxHeadersExceeded)
			discarding = true
			cur.Reset()
		} else if s.budget.remainingBytes == 0 {
			part.errs.addError("Part", fmt.Sprintf("Message header size limit of %d bytes reached while parsing headers", s.budget.maxBytes), LevelError, ErrMaxHeaderSizeExceeded)
			discarding = true
			cur.Reset()
		}
	}
}

type mimeNode struct {
	parent              *mimeNode
	part                *Part
	boundary            string
	ownBoundaries       []string
	endBoundaryFound    bool
	parentBoundaryFound bool
	partStart           int
	partEnd             int
	contentStart        int
	contentEnd          int
	depth               int
}

func (s *parseState) registerBoundary(n *mimeNode) {
	b := n.part.HeaderParameter(HeaderContentType, "boundary")
	if b == "" {
		return
	}
	n.boundary = b
	n.ownBoundaries = []string{"--" + b, "--" + b + "--"}
	for _, line := range n.ownBoundaries {
		s.liveBoundaries[line]++
	}
}

func (s *parseState) releaseBoundary(n *mimeNode) {
	if len(n.ownBoundaries) == 0 {
		return
	}
	for _, line := range n.ownBoundaries {
		if s.liveBoundaries[line] > 1 {
			s.liveBoundaries[line]--
		} else {
			delete(s.liveBoundaries, line)
		}
	}
	n.ownBoundaries = nil
}

// matchBoundary checks whether line matches n's or any ancestor's live boundary,
// with outer boundaries taking precedence (matching ParserMimePartProxy::setEndBoundaryFound).
func (s *parseState) matchBoundary(n *mimeNode, line string) bool {
	if len(s.liveBoundaries) == 0 {
		return false
	}
	candidate := line
	if _, ok := s.liveBoundaries[candidate]; !ok {
		candidate = strings.TrimRight(line, " \t")
		if _, ok := s.liveBoundaries[candidate]; !ok {
			return false
		}
	}
	var chain []*mimeNode
	for cur := n; cur != nil; cur = cur.parent {
		chain = append(chain, cur)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		owner := chain[i]
		for bIdx, bLine := range owner.ownBoundaries {
			if bLine != candidate {
				continue
			}
			for j := 0; j < i; j++ {
				chain[j].parentBoundaryFound = true
				s.releaseBoundary(chain[j])
			}
			if bIdx == 1 {
				owner.endBoundaryFound = true
				owner.partEnd = s.pos
				s.releaseBoundary(owner)
			}
			return true
		}
	}
	return false
}

func (s *parseState) setEof(n *mimeNode) {
	s.eof = true
	for cur := n; cur != nil; cur = cur.parent {
		cur.parentBoundaryFound = true
		s.releaseBoundary(cur)
	}
}

func (s *parseState) setPartEnd(n *mimeNode, endPos int) {
	for cur := n; cur != nil; cur = cur.parent {
		cur.partEnd = endPos
	}
}

func (s *parseState) parseMimePart(n *mimeNode) {
	// Parse this part's content up to the first boundary (own or ancestor) or EOF.
	n.contentStart = s.pos
	for s.pos < len(s.data) {
		endPos := s.pos - s.lastLineEndLen
		line, ok := s.readBoundaryLine()
		if !ok {
			break
		}
		if strings.HasPrefix(line, "--") && s.matchBoundary(n, line) {
			if endPos < n.contentStart {
				n.contentEnd = n.contentStart
			} else {
				n.contentEnd = endPos
			}
			s.setPartEnd(n, endPos)
			goto afterContent
		}
	}
	// Reached EOF without boundary.
	n.contentEnd = s.pos
	s.setPartEnd(n, s.pos)
	if !n.endBoundaryFound && !n.parentBoundaryFound {
		if n.boundary != "" || (n.parent != nil && n.parent.boundary != "") {
			n.part.errs.addError("Part", "End boundary for part not found", LevelWarning, nil)
		}
	}
	s.setEof(n)

afterContent:
	if n.contentEnd > n.contentStart {
		n.part.hasContent = true
		n.part.rawContentBytes = s.data[n.contentStart:n.contentEnd]
	}

	// Parse child parts while parent boundary has not closed us and not at EOF.
	for !n.parentBoundaryFound && !s.eof && s.pos < len(s.data) {
		if n.endBoundaryFound {
			// Discard hidden epilogue content past our closing boundary until parent's boundary or EOF.
			epilogue := &mimeNode{
				parent:       n,
				part:         &Part{limits: s.limits, budget: s.budget},
				partStart:    s.pos,
				contentStart: s.pos,
				depth:        n.depth + 1,
			}
			for s.pos < len(s.data) {
				endPos := s.pos - s.lastLineEndLen
				line, ok := s.readBoundaryLine()
				if !ok {
					break
				}
				if strings.HasPrefix(line, "--") && s.matchBoundary(epilogue, line) {
					s.setPartEnd(n, endPos)
					break
				}
			}
			if s.pos >= len(s.data) {
				s.setPartEnd(n, s.pos)
				s.setEof(n)
			}
			break
		}

		if n.depth >= s.limits.MaxPartDepth {
			n.part.errs.addError("Part", fmt.Sprintf("Maximum MIME part nesting depth of %d reached", s.limits.MaxPartDepth), LevelError, ErrMaxDepthExceeded)
			break
		}
		if s.partCount >= s.limits.MaxPartCount {
			n.part.errs.addError("Part", fmt.Sprintf("Maximum message part count of %d reached", s.limits.MaxPartCount), LevelError, ErrMaxPartsExceeded)
			break
		}

		childStart := s.pos
		childPart := &Part{
			parent: n.part,
			budget: s.budget,
			limits: s.limits,
		}
		s.parseHeaders(childPart)
		childNode := &mimeNode{
			parent:    n,
			part:      childPart,
			partStart: childStart,
			partEnd:   s.pos,
			depth:     n.depth + 1,
		}
		s.partCount++
		n.part.children = append(n.part.children, childPart)
		s.registerBoundary(childNode)
		s.parseMimePart(childNode)
		s.releaseBoundary(childNode)
	}

	if n.parent == nil {
		n.part.rawPartBytes = s.data
	} else if n.partEnd >= n.partStart && n.partEnd <= len(s.data) {
		n.part.rawPartBytes = s.data[n.partStart:n.partEnd]
	}
}

var reUUBeginLine = regexp.MustCompile(`^begin ([0-7]{3}) (.*)$`)

// parseNonMimeMessage parses a plain-text non-MIME message and any embedded
// UUEncoded attachments (matching NonMimeParserService), enforcing MaxPartCount
// as attachments are discovered so untrusted inputs cannot allocate unbounded
// descriptor slices before limits fire.
func (s *parseState) parseNonMimeMessage(root *Part) {
	bodyStart := s.pos
	bodyEnd := bodyStart

	var curChild *Part
	var curStart int
	var curEnd int
	finalizeUU := func() {
		if curChild == nil {
			return
		}
		if curEnd > curStart {
			curChild.hasContent = true
			curChild.rawPartBytes = s.data[curStart:curEnd]
			curChild.rawContentBytes = s.data[curStart:curEnd]
		}
		curChild = nil
	}

	for s.pos < len(s.data) {
		lineStart := s.pos
		lineBytes, _, ok := s.readLine(s.limits.MaxHeaderLineBytes)
		if !ok {
			break
		}
		trimmed := strings.TrimSpace(string(lineBytes))
		if m := reUUBeginLine.FindStringSubmatch(trimmed); m != nil {
			if curChild != nil {
				curEnd = lineStart
				finalizeUU()
			} else {
				bodyEnd = lineStart
			}
			if s.partCount >= s.limits.MaxPartCount {
				root.errs.addError("Part", fmt.Sprintf("Maximum message part count of %d reached", s.limits.MaxPartCount), LevelError, ErrMaxPartsExceeded)
				break
			}
			s.partCount++
			mode, _ := strconv.Atoi(m[1])
			curStart = lineStart
			curEnd = s.pos
			curChild = &Part{
				parent:     root,
				isUU:       true,
				uuMode:     mode,
				uuFilename: m[2],
				limits:     s.limits,
				budget:     s.budget,
			}
			root.children = append(root.children, curChild)
			continue
		}
		if curChild != nil {
			curEnd = s.pos
		} else {
			bodyEnd = s.pos
		}
	}
	finalizeUU()

	if bodyEnd > bodyStart {
		root.hasContent = true
		root.rawContentBytes = s.data[bodyStart:bodyEnd]
	}
}
