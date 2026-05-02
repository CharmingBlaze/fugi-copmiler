package lexer

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/fuji/compiler/internal/token"
)

// Lex holds scanner state for one source unit.
type Lex struct {
	source  string
	tokens  []token.Tok
	start   int
	current int
	line    int
	column  int
}

func New(source string) *Lex {
	return &Lex{source: source, tokens: make([]token.Tok, 0), line: 1, column: 1}
}

func (l *Lex) ScanTokens() []token.Tok {
	for !l.isAtEnd() {
		l.start = l.current
		l.scanToken()
	}
	l.tokens = append(l.tokens, token.Tok{Type: token.EOF, Line: l.line, Column: l.column})
	return l.tokens
}

func (l *Lex) scanToken() {
	c := l.advance()
	switch c {
	case '(':
		l.addTok(token.LEFT_PAREN)
	case ')':
		l.addTok(token.RIGHT_PAREN)
	case '{':
		l.addTok(token.LEFT_BRACE)
	case '}':
		l.addTok(token.RIGHT_BRACE)
	case '[':
		l.addTok(token.LEFT_BRACKET)
	case ']':
		l.addTok(token.RIGHT_BRACKET)
	case ',':
		l.addTok(token.COMMA)
	case '.':
		l.addTok(token.DOT)
	case ';':
		l.addTok(token.SEMICOLON)
	case ':':
		l.addTok(token.COLON)
	case '%':
		if l.match('=') {
			l.addTok(token.PERCENT_EQUAL)
		} else {
			l.addTok(token.PERCENT)
		}
	case '#':
		l.addTok(token.HASH)
	case '+':
		if l.match('+') {
			l.addTok(token.PLUS_PLUS)
		} else if l.match('=') {
			l.addTok(token.PLUS_EQUAL)
		} else {
			l.addTok(token.PLUS)
		}
	case '-':
		if l.match('-') {
			l.addTok(token.MINUS_MINUS)
		} else if l.match('=') {
			l.addTok(token.MINUS_EQUAL)
		} else {
			l.addTok(token.MINUS)
		}
	case '*':
		if l.match('=') {
			l.addTok(token.STAR_EQUAL)
		} else {
			l.addTok(token.STAR)
		}
	case '/':
		if l.match('/') {
			for l.peek() != '\n' && !l.isAtEnd() {
				l.advance()
			}
		} else if l.match('*') {
			for !l.isAtEnd() {
				if l.peek() == '*' && l.peekNext() == '/' {
					l.advance()
					l.advance()
					break
				}
				if l.peek() == '\n' {
					l.line++
					l.column = 0
				}
				l.advance()
			}
		} else if l.match('=') {
			l.addTok(token.SLASH_EQUAL)
		} else {
			l.addTok(token.SLASH)
		}
	case '!':
		if l.match('=') {
			l.addTok(token.BANG_EQUAL)
		} else {
			l.addTok(token.BANG)
		}
	case '=':
		if l.match('=') {
			l.addTok(token.EQUAL_EQUAL)
		} else {
			l.addTok(token.EQUAL)
		}
	case '<':
		if l.match('=') {
			l.addTok(token.LESS_EQUAL)
		} else {
			l.addTok(token.LESS)
		}
	case '>':
		if l.match('=') {
			l.addTok(token.GREATER_EQUAL)
		} else {
			l.addTok(token.GREATER)
		}
	case '&':
		if l.match('&') {
			l.addTok(token.AMPERSAND_AMPERSAND)
		}
	case '|':
		if l.match('|') {
			l.addTok(token.PIPE_PIPE)
		}
	case ' ', '\r', '\t':
	case '\n':
		l.line++
		l.column = 0
	case '"':
		l.string()
	default:
		if l.isDigit(c) {
			l.number(c)
		} else if l.isAlpha(c) {
			l.identifier()
		} else {
			l.addErrTok("Unexpected character")
		}
	}
}

func (l *Lex) string() {
	startLine := l.line
	var b strings.Builder
	for l.peek() != '"' && !l.isAtEnd() {
		if l.peek() == '\n' {
			l.line++
			l.column = 0
		}
		if l.peek() == '\\' {
			l.advance()
			if !l.isAtEnd() {
				switch esc := l.advance(); esc {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				case 'r':
					b.WriteByte('\r')
				case '\\':
					b.WriteByte('\\')
				case '"':
					b.WriteByte('"')
				default:
					b.WriteRune(esc)
				}
			}
		} else {
			b.WriteRune(l.advance())
		}
	}
	if l.isAtEnd() {
		l.line = startLine
		l.addErrTok("Unterminated string")
		return
	}
	l.advance()
	l.addTokLit(token.STRING, b.String())
}

func (l *Lex) number(first rune) {
	// Hex: 0x / 0X (IEEE double via ParseUint then float64)
	if first == '0' && (l.peek() == 'x' || l.peek() == 'X') {
		l.advance()
		if !l.isHexDigit(l.peek()) {
			l.addErrTok("Expected hex digits after 0x")
			return
		}
		for l.isHexDigit(l.peek()) {
			l.advance()
		}
		s := l.source[l.start:l.current]
		u, err := strconv.ParseUint(s, 0, 64)
		if err != nil {
			l.addErrTok("Invalid hex literal")
			return
		}
		l.addTokLit(token.NUMBER, float64(u))
		return
	}
	for l.isDigit(l.peek()) {
		l.advance()
	}
	if l.peek() == '.' && l.isDigit(l.peekNext()) {
		l.advance()
		for l.isDigit(l.peek()) {
			l.advance()
		}
	}
	v, err := strconv.ParseFloat(l.source[l.start:l.current], 64)
	if err != nil {
		l.addErrTok("Invalid number")
		return
	}
	l.addTokLit(token.NUMBER, v)
}

func (l *Lex) identifier() {
	for l.isAlphaNumeric(l.peek()) {
		l.advance()
	}
	text := l.source[l.start:l.current]
	if tt, ok := token.Keywords[text]; ok {
		l.addTok(tt)
	} else {
		l.addTok(token.IDENTIFIER)
	}
}

func (l *Lex) advance() rune {
	c := rune(l.source[l.current])
	l.current++
	l.column++
	return c
}

func (l *Lex) match(expected rune) bool {
	if l.isAtEnd() || rune(l.source[l.current]) != expected {
		return false
	}
	l.current++
	l.column++
	return true
}

func (l *Lex) peek() rune {
	if l.isAtEnd() {
		return 0
	}
	return rune(l.source[l.current])
}

func (l *Lex) peekNext() rune {
	if l.current+1 >= len(l.source) {
		return 0
	}
	return rune(l.source[l.current+1])
}

func (l *Lex) isAtEnd() bool { return l.current >= len(l.source) }

func (l *Lex) isDigit(c rune) bool { return c >= '0' && c <= '9' }

func (l *Lex) isHexDigit(c rune) bool {
	return l.isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func (l *Lex) isAlpha(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func (l *Lex) isAlphaNumeric(c rune) bool {
	return l.isAlpha(c) || l.isDigit(c) || unicode.IsLetter(c)
}

func (l *Lex) addTok(t token.Type) { l.addTokLit(t, nil) }

func (l *Lex) addTokLit(t token.Type, lit any) {
	text := l.source[l.start:l.current]
	l.tokens = append(l.tokens, token.Tok{
		Type: t, Lexeme: text, Literal: lit, Line: l.line,
		Column: l.column - (l.current - l.start),
	})
}

func (l *Lex) addErrTok(msg string) {
	l.tokens = append(l.tokens, token.Tok{Type: token.ERROR, Lexeme: msg, Line: l.line, Column: l.column})
}
