package lexer

import (
	"strings"
	"unicode"

	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/token"
)

type Lexer struct {
	src  []rune
	pos  int
	line int
	last token.Type // decides whether a newline is a ';'
	errs *errs.Collector
}

// autoSemicolon: the tokens after which a newline (or the end of input) ends the statement, like in Go.
var autoSemicolon = map[token.Type]bool{
	token.IDENT: true, token.INT: true, token.STRING: true, token.CHAR: true, token.TRUE: true, token.FALSE: true,
	token.RPAREN: true, token.RBRACK: true, token.RBRACE: true,
	token.BREAK: true, token.CONTINUE: true, token.RETURN: true,
	token.BLANK: true,
}

// NewlineText is the Text of an inserted ';', so error messages can say "newline" instead of "';'".
const NewlineText = "\n"

func New(src string, errors *errs.Collector) *Lexer {
	return &Lexer{src: []rune(src), line: 1, errs: errors}
}

// Next returns the next token; after the end of input, EOF again and again.
// An inserted ';' has Text NewlineText and the line of the token before it.
func (l *Lexer) Next() token.Token {
	for {
		line := l.line
		newline := l.skipSpaceAndComments()
		if (newline || l.atEnd()) && autoSemicolon[l.last] {
			l.last = token.SEMICOLON
			return token.Token{Type: token.SEMICOLON, Text: NewlineText, Line: line}
		}
		if tok, ok := l.read(); ok {
			l.last = tok.Type
			return tok
		}
	}
}

// read reads one token; ok is false if it found an invalid character instead, reported and skipped.
func (l *Lexer) read() (tok token.Token, ok bool) {
	if l.atEnd() {
		return l.tok(token.EOF, ""), true
	}
	r := l.peek(0)
	switch {
	case isDigit(r):
		return l.readNumber(), true
	case isLetter(r):
		return l.readIdent(), true
	case r == '"':
		return l.readString(), true
	case r == '\'':
		return l.readChar(), true
	default:
		return l.readOperator()
	}
}

func (l *Lexer) peek(off int) rune {
	if l.pos+off >= len(l.src) {
		return 0
	}
	return l.src[l.pos+off]
}

func (l *Lexer) advance() rune {
	r := l.src[l.pos]
	l.pos++
	if r == '\n' {
		l.line++
	}
	return r
}

func (l *Lexer) atEnd() bool { return l.pos >= len(l.src) }

// endOfLine: a literal can't go on past here.
func (l *Lexer) endOfLine() bool { return l.atEnd() || l.peek(0) == '\n' }

func (l *Lexer) tok(t token.Type, text string) token.Token {
	return token.Token{Type: t, Text: text, Line: l.line}
}

func (l *Lexer) skipSpaceAndComments() (newline bool) {
	for !l.atEnd() {
		r := l.peek(0)
		switch {
		case r == '\n':
			newline = true
			l.advance()
		case r == ' ' || r == '\t' || r == '\r':
			l.advance()
		case r == '/' && l.peek(1) == '/':
			for !l.endOfLine() {
				l.advance()
			}
		default:
			return newline
		}
	}
	return newline
}

func isDigit(r rune) bool  { return r >= '0' && r <= '9' }
func isLetter(r rune) bool { return r == '_' || unicode.IsLetter(r) }

// readNumber reads a run of digits; the parser checks the range.
func (l *Lexer) readNumber() token.Token {
	start := l.pos
	for isDigit(l.peek(0)) {
		l.advance()
	}
	return l.tok(token.INT, string(l.src[start:l.pos]))
}

func (l *Lexer) readIdent() token.Token {
	start := l.pos
	for r := l.peek(0); isLetter(r) || isDigit(r); r = l.peek(0) {
		l.advance()
	}
	text := string(l.src[start:l.pos])
	if t := token.Type(text); token.Keywords[t] {
		return l.tok(t, text)
	}
	return l.tok(token.IDENT, text)
}

// readOperator takes the longest operator that matches: "..." before "..", ":=" before ":".
func (l *Lexer) readOperator() (token.Token, bool) {
	for n := 3; n >= 1; n-- {
		if l.pos+n > len(l.src) {
			continue
		}
		t := token.Type(l.src[l.pos : l.pos+n])
		if token.Operators[t] {
			for range n {
				l.advance()
			}
			return l.tok(t, string(t)), true
		}
	}
	l.errs.Add(l.line, "invalid character %q", l.peek(0))
	l.advance()
	return token.Token{}, false
}

// escape reads the character after a backslash; quote is the literal's own quote.
// An unknown escape is reported and reads as nothing (ok = false).
func (l *Lexer) escape(quote rune, line int) (r rune, ok bool) {
	switch e := l.advance(); e {
	case 'n':
		return '\n', true
	case 't':
		return '\t', true
	case '\\', quote:
		return e, true
	default:
		l.errs.Add(line, "unknown escape sequence \\%c", e)
		return 0, false
	}
}

// readString: a newline or the end of input before the closing quote is an error; the string ends there.
func (l *Lexer) readString() token.Token {
	line := l.line
	l.advance() // opening quote
	var sb strings.Builder
	for {
		if l.endOfLine() {
			l.errs.Add(line, "string literal not terminated")
			break
		}
		r := l.advance()
		if r == '"' {
			break
		}
		if r == '\\' {
			if l.endOfLine() {
				continue // reported as not terminated on the next round
			}
			var ok bool
			if r, ok = l.escape('"', line); !ok {
				continue
			}
		}
		sb.WriteRune(r)
	}
	return token.Token{Type: token.STRING, Text: sb.String(), Line: line}
}

// readChar reads exactly one character between single quotes. A broken literal is reported;
// the token still comes out, holding what was read.
func (l *Lexer) readChar() token.Token {
	line := l.line
	l.advance() // opening quote
	r := l.charBody(line)
	if l.endOfLine() {
		l.errs.Add(line, "character literal not terminated")
	} else {
		l.advance() // closing quote
	}
	return token.Token{Type: token.CHAR, Text: string(r), Line: line}
}

// charBody reads the character itself and skips anything after it up to the closing quote.
func (l *Lexer) charBody(line int) rune {
	if l.endOfLine() {
		return 0 // readChar reports it
	}
	if l.peek(0) == '\'' {
		l.errs.Add(line, "empty character literal")
		return 0
	}
	r := l.advance()
	if r == '\\' && !l.endOfLine() {
		r, _ = l.escape('\'', line)
	}
	if !l.endOfLine() && l.peek(0) != '\'' {
		l.errs.Add(line, "more than one character in character literal")
		for !l.endOfLine() && l.peek(0) != '\'' {
			l.advance()
		}
	}
	return r
}
