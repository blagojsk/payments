package jsonx

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/blagojsk/payments/golang/payments"
)

// Parse reads one JSON document as nil, string, bool, [payments.Decimal], *[Object] or []any.
//
// Anything after the top-level value is refused: a body that parses as a number followed by rubbish is not a
// body this adapter should act on half of. The text is expected to be UTF-8; bytes outside strings that are not
// valid JSON are refused, and bytes inside strings are passed through as they are.
//
// The error, when there is one, is a *[SyntaxError] naming the byte offset.
func Parse(text string) (any, error) {
	p := &parser{src: text}
	value, err := p.readValue()
	if err != nil {
		return nil, err
	}
	p.skipWhitespace()
	if !p.atEnd() {
		return nil, p.error("unexpected trailing content after the top-level value")
	}
	return value, nil
}

// ParseObject is [Parse], insisting the top-level value is an object, which every Bankart response and
// callback is. A document that is valid JSON but not an object is a *[SyntaxError] at offset 0.
func ParseObject(text string) (*Object, error) {
	value, err := Parse(text)
	if err != nil {
		return nil, err
	}
	object, ok := value.(*Object)
	if !ok {
		return nil, &SyntaxError{Message: "expected a JSON object at the top level at offset 0", Offset: 0}
	}
	return object, nil
}

// parser is recursive descent over one document, depth-capped and refusing anything it cannot read.
type parser struct {
	src   string
	pos   int
	depth int
}

func (p *parser) atEnd() bool { return p.pos >= len(p.src) }

func (p *parser) readValue() (any, error) {
	p.skipWhitespace()
	if p.atEnd() {
		return nil, p.error("unexpected end of input where a value was expected")
	}
	switch p.src[p.pos] {
	case '{':
		return p.readObject()
	case '[':
		return p.readArray()
	case '"':
		return p.readString()
	case 't':
		return p.readLiteral("true", true)
	case 'f':
		return p.readLiteral("false", false)
	case 'n':
		return p.readLiteral("null", nil)
	default:
		return p.readNumber()
	}
}

func (p *parser) readObject() (any, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	p.pos++
	out := NewObject()
	p.skipWhitespace()
	if !p.atEnd() && p.src[p.pos] == '}' {
		p.pos++
		p.depth--
		return out, nil
	}
	for {
		p.skipWhitespace()
		if p.atEnd() || p.src[p.pos] != '"' {
			return nil, p.error("expected a quoted object key")
		}
		key, err := p.readString()
		if err != nil {
			return nil, err
		}
		p.skipWhitespace()
		if p.atEnd() || p.src[p.pos] != ':' {
			return nil, p.error("expected ':' after an object key")
		}
		p.pos++
		value, err := p.readValue()
		if err != nil {
			return nil, err
		}
		// A duplicate key overwrites: RFC 8259 leaves the behaviour undefined, and last-wins is what every
		// mainstream parser does, so it is what a gateway would have been tested against.
		out.Set(key, value)
		p.skipWhitespace()
		if p.atEnd() {
			return nil, p.error("unterminated object")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			p.depth--
			return out, nil
		default:
			return nil, p.error("expected ',' or '}' in an object")
		}
	}
}

func (p *parser) readArray() (any, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	p.pos++
	out := []any{}
	p.skipWhitespace()
	if !p.atEnd() && p.src[p.pos] == ']' {
		p.pos++
		p.depth--
		return out, nil
	}
	for {
		value, err := p.readValue()
		if err != nil {
			return nil, err
		}
		out = append(out, value)
		p.skipWhitespace()
		if p.atEnd() {
			return nil, p.error("unterminated array")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			p.depth--
			return out, nil
		default:
			return nil, p.error("expected ',' or ']' in an array")
		}
	}
}

// readString reads a quoted string; the opening quote is at p.pos.
func (p *parser) readString() (string, error) {
	p.pos++
	var out strings.Builder
	for {
		if p.atEnd() {
			return "", p.error("unterminated string")
		}
		c := p.src[p.pos]
		p.pos++
		switch {
		case c == '"':
			return out.String(), nil
		case c == '\\':
			if err := p.readEscape(&out); err != nil {
				return "", err
			}
		case c < 0x20:
			return "", p.errorAt(p.pos-1, fmt.Sprintf("unescaped control character U+%04X in a string", c))
		default:
			out.WriteByte(c)
		}
	}
}

func (p *parser) readEscape(out *strings.Builder) error {
	if p.atEnd() {
		return p.error("unterminated escape sequence")
	}
	at := p.pos
	c := p.src[p.pos]
	p.pos++
	switch c {
	case '"':
		out.WriteByte('"')
	case '\\':
		out.WriteByte('\\')
	case '/':
		out.WriteByte('/')
	case 'b':
		out.WriteByte('\b')
	case 'f':
		out.WriteByte('\f')
	case 'n':
		out.WriteByte('\n')
	case 'r':
		out.WriteByte('\r')
	case 't':
		out.WriteByte('\t')
	case 'u':
		r, err := p.readHexQuad()
		if err != nil {
			return err
		}
		out.WriteRune(p.assembleSurrogate(r))
	default:
		bad, _ := utf8.DecodeRuneInString(p.src[at:])
		return p.errorAt(at, "invalid escape \\"+string(bad))
	}
	return nil
}

// assembleSurrogate turns the UTF-16 code unit just read into a rune. A high surrogate followed by a \u escape
// of a low surrogate reassembles into the one code point the pair stands for. Java appends UTF-16 code units
// and lets the pair assemble in its buffer; Go strings are UTF-8, so the pair is joined here. A lone surrogate
// has no UTF-8 form and becomes U+FFFD.
func (p *parser) assembleSurrogate(r rune) rune {
	switch {
	case r >= 0xD800 && r < 0xDC00:
		if strings.HasPrefix(p.src[p.pos:], `\u`) {
			if low, ok := hexQuad(p.src, p.pos+2); ok && low >= 0xDC00 && low < 0xE000 {
				p.pos += 6
				return 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
			}
		}
		return utf8.RuneError
	case r >= 0xDC00 && r < 0xE000:
		return utf8.RuneError
	default:
		return r
	}
}

func (p *parser) readHexQuad() (rune, error) {
	if p.pos+4 > len(p.src) {
		return 0, p.error("truncated \\u escape")
	}
	var value rune
	for i := 0; i < 4; i++ {
		digit := hexDigit(p.src[p.pos+i])
		if digit < 0 {
			return 0, p.errorAt(p.pos+i, "invalid hex digit in a \\u escape")
		}
		value = value*16 + rune(digit)
	}
	p.pos += 4
	return value, nil
}

// hexQuad reads four hex digits at src[at:] without reporting why it failed.
func hexQuad(src string, at int) (rune, bool) {
	if at+4 > len(src) {
		return 0, false
	}
	var value rune
	for i := 0; i < 4; i++ {
		digit := hexDigit(src[at+i])
		if digit < 0 {
			return 0, false
		}
		value = value*16 + rune(digit)
	}
	return value, true
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	default:
		return -1
	}
}

func (p *parser) readNumber() (any, error) {
	start := p.pos
	if !p.atEnd() && p.src[p.pos] == '-' {
		p.pos++
	}
	if p.atEnd() || !isDigit(p.src[p.pos]) {
		return nil, p.error("expected a number")
	}
	if p.src[p.pos] == '0' {
		p.pos++
		if !p.atEnd() && isDigit(p.src[p.pos]) {
			return nil, p.error("a leading zero is not a valid number")
		}
	} else {
		for !p.atEnd() && isDigit(p.src[p.pos]) {
			p.pos++
		}
	}
	if !p.atEnd() && p.src[p.pos] == '.' {
		p.pos++
		if err := p.requireDigits("expected a digit after the decimal point"); err != nil {
			return nil, err
		}
	}
	if !p.atEnd() && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		p.pos++
		if !p.atEnd() && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		if err := p.requireDigits("expected a digit in the exponent"); err != nil {
			return nil, err
		}
	}
	d, err := payments.ParseDecimal(p.src[start:p.pos])
	if err != nil {
		// The grammar above is valid, so the only way here is an exponent too large for a decimal's scale.
		return nil, p.errorAt(start, "number out of range")
	}
	return d, nil
}

func (p *parser) requireDigits(message string) error {
	from := p.pos
	for !p.atEnd() && isDigit(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == from {
		return p.error(message)
	}
	return nil
}

func (p *parser) readLiteral(literal string, value any) (any, error) {
	if !strings.HasPrefix(p.src[p.pos:], literal) {
		return nil, p.error("expected " + literal)
	}
	p.pos += len(literal)
	return value, nil
}

func (p *parser) enter() error {
	p.depth++
	if p.depth > MaxDepth {
		return p.error(fmt.Sprintf("nesting deeper than %d levels", MaxDepth))
	}
	return nil
}

// skipWhitespace skips JSON's four whitespace characters and nothing else.
func (p *parser) skipWhitespace() {
	for !p.atEnd() {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (p *parser) error(message string) *SyntaxError { return p.errorAt(p.pos, message) }

func (p *parser) errorAt(at int, message string) *SyntaxError {
	return &SyntaxError{Message: fmt.Sprintf("%s at offset %d", message, at), Offset: at}
}
