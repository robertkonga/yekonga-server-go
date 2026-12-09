package helper

// Package jsmin is a small, dependency-free JavaScript minifier.
//
// It removes comments and whitespace without changing what the code does.
// It does not rename variables or rewrite expressions; for that, use a full
// minifier such as esbuild or github.com/tdewolff/minify.

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Minify returns src with comments and unnecessary whitespace removed.
//
// Strings, template literals and regular expressions are copied unchanged.
// Line breaks that automatic semicolon insertion may depend on are kept as
// "\n", so code written without semicolons still works. A leading "#!" line
// is kept. Minify returns an error for an unterminated string, template
// literal, regular expression or comment.
func Minify(src string) (string, error) {
	m := &minifier{src: src}
	m.out.Grow(len(src) / 2)

	if strings.HasPrefix(src, "#!") {
		end := strings.IndexAny(src, "\r\n\u2028\u2029")
		if end < 0 {
			return src, nil
		}
		m.out.WriteString(src[:end])
		m.out.WriteByte('\n')
		m.pos = end
	}

	for {
		if err := m.skipBlank(); err != nil {
			return "", err
		}
		if m.pos >= len(m.src) {
			return m.out.String(), nil
		}
		t, err := m.next()
		if err != nil {
			return "", err
		}
		m.emit(t)
	}
}

type kind uint8

const (
	word     kind = iota // identifier, keyword or #private name
	number               // numeric literal
	str                  // string literal
	template             // whole template literal, or the piece before, between or after ${...}
	regex                // regular expression literal
	punct                // operator or punctuation
)

type token struct {
	kind kind
	text string
}

type minifier struct {
	src     string
	pos     int
	out     strings.Builder
	prev    token
	started bool   // prev holds a token
	newline bool   // a line break was skipped since prev
	braces  []bool // open braces; true for one opened by "${" in a template
}

// skipBlank skips whitespace and comments, noting whether they held a line break.
func (m *minifier) skipBlank() error {
	for m.pos < len(m.src) {
		c := m.src[m.pos]
		switch {
		case c == '\n' || c == '\r':
			m.newline = true
			m.pos++
		case c == ' ' || c == '\t' || c == '\v' || c == '\f':
			m.pos++
		case c == '/' && m.at(m.pos+1) == '/':
			end := strings.IndexAny(m.src[m.pos:], "\r\n\u2028\u2029")
			if end < 0 {
				m.pos = len(m.src)
			} else {
				m.pos += end
			}
		case c == '/' && m.at(m.pos+1) == '*':
			end := strings.Index(m.src[m.pos+2:], "*/")
			if end < 0 {
				return m.errorAt(m.pos, "unterminated comment")
			}
			if strings.ContainsAny(m.src[m.pos+2:m.pos+2+end], "\r\n\u2028\u2029") {
				m.newline = true
			}
			m.pos += end + 4
		case c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(m.src[m.pos:])
			if !isBlankRune(r) {
				return nil
			}
			if r == '\u2028' || r == '\u2029' {
				m.newline = true
			}
			m.pos += size
		default:
			return nil
		}
	}
	return nil
}

func (m *minifier) next() (token, error) {
	c := m.src[m.pos]
	switch {
	case c == '"' || c == '\'':
		return m.scanString(c)
	case c == '`':
		return m.scanTemplate()
	case c == '}' && len(m.braces) > 0 && m.braces[len(m.braces)-1]:
		// End of a ${...} substitution: the template literal continues.
		m.braces = m.braces[:len(m.braces)-1]
		return m.scanTemplate()
	case isDigit(c) || c == '.' && isDigit(m.at(m.pos+1)):
		return m.scanNumber(), nil
	case c == '/' && m.regexAllowed():
		return m.scanRegex()
	case isWordByte(c):
		return m.scanWord(), nil
	default:
		return m.scanPunct(), nil
	}
}

func (m *minifier) scanString(quote byte) (token, error) {
	start := m.pos
	for i := start + 1; i < len(m.src); i++ {
		switch m.src[i] {
		case '\\':
			i++
			if m.at(i) == '\r' && m.at(i+1) == '\n' {
				i++
			}
		case quote:
			m.pos = i + 1
			return token{str, m.src[start:m.pos]}, nil
		case '\n', '\r':
			return token{}, m.errorAt(start, "unterminated string")
		}
	}
	return token{}, m.errorAt(start, "unterminated string")
}

// scanTemplate scans from a backtick, or from the "}" closing a substitution,
// up to and including the closing backtick or the next "${".
func (m *minifier) scanTemplate() (token, error) {
	start := m.pos
	for i := start + 1; i < len(m.src); i++ {
		switch m.src[i] {
		case '\\':
			i++
		case '`':
			m.pos = i + 1
			return token{template, m.src[start:m.pos]}, nil
		case '$':
			if m.at(i+1) == '{' {
				m.braces = append(m.braces, true)
				m.pos = i + 2
				return token{template, m.src[start:m.pos]}, nil
			}
		}
	}
	return token{}, m.errorAt(start, "unterminated template literal")
}

func (m *minifier) scanNumber() token {
	start := m.pos
	hex := m.src[start] == '0' && m.at(start+1)|0x20 == 'x'
	for m.pos < len(m.src) {
		c := m.src[m.pos]
		if !isIdentASCII(c) && c != '.' {
			break
		}
		m.pos++
		if !hex && (c == 'e' || c == 'E') && (m.at(m.pos) == '+' || m.at(m.pos) == '-') {
			m.pos++ // exponent sign, as in 1e-7
		}
	}
	return token{number, m.src[start:m.pos]}
}

// regexAllowed reports whether a "/" here starts a regular expression
// rather than being a division operator, judging by the previous token.
func (m *minifier) regexAllowed() bool {
	if !m.started {
		return true
	}
	switch m.prev.kind {
	case number, str, regex:
		return false
	case template:
		return !strings.HasSuffix(m.prev.text, "`") // after "${" an expression starts
	case word:
		return regexKeywords[m.prev.text]
	default: // punct; "}" usually ends a block, after which a regex may start
		switch m.prev.text {
		case ")", "]", "++", "--":
			return false
		}
		return true
	}
}

var regexKeywords = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true,
}

func (m *minifier) scanRegex() (token, error) {
	start := m.pos
	inClass := false
	for i := start + 1; i < len(m.src); i++ {
		switch c := m.src[i]; {
		case c == '\\':
			i++
		case c == '\n' || c == '\r':
			return token{}, m.errorAt(start, "unterminated regular expression")
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			i++
			for i < len(m.src) && isIdentASCII(m.src[i]) {
				i++ // flags
			}
			m.pos = i
			return token{regex, m.src[start:i]}, nil
		}
	}
	return token{}, m.errorAt(start, "unterminated regular expression")
}

func (m *minifier) scanWord() token {
	start := m.pos
	if m.src[m.pos] == '#' {
		m.pos++
	}
	for m.pos < len(m.src) {
		c := m.src[m.pos]
		switch {
		case isIdentASCII(c):
			m.pos++
		case c == '\\': // \uXXXX or \u{X...}
			m.pos++
			if m.at(m.pos) == 'u' && m.at(m.pos+1) == '{' {
				if end := strings.IndexByte(m.src[m.pos:], '}'); end >= 0 {
					m.pos += end + 1
				}
			}
		case c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(m.src[m.pos:])
			if isBlankRune(r) {
				return token{word, m.src[start:m.pos]}
			}
			m.pos += size
		default:
			return token{word, m.src[start:m.pos]}
		}
	}
	return token{word, m.src[start:m.pos]}
}

// Longest first, so the first match is the longest.
var multiPunct = []string{
	">>>=", "...", "===", "!==", "**=", "<<=", ">>=", ">>>", "&&=", "||=", "??=",
	"=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<", ">>", "**",
}

func (m *minifier) scanPunct() token {
	rest := m.src[m.pos:]
	for _, p := range multiPunct {
		// "?." followed by a digit is "?" then a number, as in a?.5:1
		if strings.HasPrefix(rest, p) && !(p == "?." && isDigit(m.at(m.pos+2))) {
			m.pos += len(p)
			return token{punct, p}
		}
	}
	switch rest[0] {
	case '{':
		m.braces = append(m.braces, false)
	case '}':
		if len(m.braces) > 0 {
			m.braces = m.braces[:len(m.braces)-1]
		}
	}
	m.pos++
	return token{punct, rest[:1]}
}

func (m *minifier) emit(t token) {
	if m.started {
		switch {
		case m.newline && keepNewline(m.prev, t):
			m.out.WriteByte('\n')
		case needsSpace(m.prev, t):
			m.out.WriteByte(' ')
		}
	}
	m.out.WriteString(t.text)
	m.prev, m.started, m.newline = t, true, false
}

// keepNewline reports whether a line break between a and b in the source
// must stay because automatic semicolon insertion may depend on it.
func keepNewline(a, b token) bool {
	// return, throw, break, continue and yield end the statement at a line break.
	if a.kind == word && restrictedKeywords[a.text] && b.text != ";" && b.text != "}" {
		return true
	}
	return canEndStatement(a) && canStartStatement(b)
}

var restrictedKeywords = map[string]bool{
	"return": true, "throw": true, "break": true, "continue": true, "yield": true,
}

func canEndStatement(t token) bool {
	switch t.kind {
	case word, number, str, regex:
		return true
	case template:
		return strings.HasSuffix(t.text, "`")
	}
	switch t.text {
	case ")", "]", "}", "++", "--":
		return true
	}
	return false
}

func canStartStatement(t token) bool {
	switch t.kind {
	case word, number, str, regex:
		return true
	case template:
		return t.text[0] == '`'
	}
	switch t.text {
	case "(", "[", "{", "++", "--", "!", "~", "@":
		return true
	}
	return false
}

// needsSpace reports whether a and b would read differently if written
// with nothing between them.
func needsSpace(a, b token) bool {
	last, first := a.text[len(a.text)-1], b.text[0]
	switch {
	case isWordByte(last) && isWordByte(first): // var x, 1 in y
		return true
	case a.kind == regex && isWordByte(first): // /x/ in y, not flags "in"
		return true
	case a.kind == number && first == '.': // 1 .toString()
		return true
	case (last == '+' || last == '-') && first == last: // a + +b, a - --b
		return true
	case last == '/' && (first == '/' || first == '*'): // a / /re/, /re/ * 2
		return true
	case last == '<' && first == '!', last == '-' && first == '>': // <!-- and -->
		return true
	}
	return false
}

func (m *minifier) at(i int) byte {
	if i < len(m.src) {
		return m.src[i]
	}
	return 0
}

func (m *minifier) errorAt(pos int, msg string) error {
	line := 1 + strings.Count(m.src[:pos], "\n")
	col := pos - strings.LastIndexByte(m.src[:pos], '\n')
	return fmt.Errorf("jsmin: %s at line %d, column %d", msg, line, col)
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isIdentASCII(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || isDigit(c) || c == '$' || c == '_'
}

// isWordByte reports whether c can be part of an identifier, keyword or number.
func isWordByte(c byte) bool {
	return isIdentASCII(c) || c == '\\' || c == '#' || c >= utf8.RuneSelf
}

func isBlankRune(r rune) bool {
	return r == '\u2028' || r == '\u2029' || r == '\uFEFF' || unicode.Is(unicode.Zs, r)
}
