package token

import "fmt"

// Type is a lexical token class.
type Type int

const (
	EOF Type = iota
	ERROR

	NUMBER
	STRING
	IDENTIFIER
	TRUE
	FALSE
	NULL

	LET
	FUNC
	IF
	ELSE
	FOR
	WHILE
	SWITCH
	CASE
	DEFAULT
	BREAK
	CONTINUE
	RETURN
	THIS
	OF

	PLUS
	MINUS
	STAR
	SLASH
	PERCENT
	BANG
	EQUAL
	EQUAL_EQUAL
	BANG_EQUAL
	LESS
	LESS_EQUAL
	GREATER
	GREATER_EQUAL
	AMPERSAND_AMPERSAND
	PIPE_PIPE
	PLUS_PLUS
	MINUS_MINUS
	PLUS_EQUAL
	MINUS_EQUAL
	STAR_EQUAL
	SLASH_EQUAL
	PERCENT_EQUAL

	LEFT_PAREN
	RIGHT_PAREN
	LEFT_BRACE
	RIGHT_BRACE
	LEFT_BRACKET
	RIGHT_BRACKET
	COMMA
	DOT
	SEMICOLON
	COLON
	HASH
)

// Tok is a single lexeme with source position.
type Tok struct {
	Type    Type
	Lexeme  string
	Literal any
	Line    int
	Column  int
}

func (t Tok) String() string {
	return fmt.Sprintf("Tok{%v, '%s', line=%d, col=%d}", t.Type, t.Lexeme, t.Line, t.Column)
}

// Keywords maps identifier spellings to keyword token types.
var Keywords = map[string]Type{
	"let":      LET,
	"func":     FUNC,
	"if":       IF,
	"else":     ELSE,
	"for":      FOR,
	"while":    WHILE,
	"switch":   SWITCH,
	"case":     CASE,
	"default":  DEFAULT,
	"break":    BREAK,
	"continue": CONTINUE,
	"return":   RETURN,
	"true":     TRUE,
	"false":    FALSE,
	"null":     NULL,
	"this":     THIS,
	"of":       OF,
}
