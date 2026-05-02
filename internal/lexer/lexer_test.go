package lexer

import (
	"testing"

	"github.com/fuji/compiler/internal/token"
)

func TestCompoundOperators(t *testing.T) {
	toks := New(`a+=1 b-=2 c*=3 d/=4 e%=5`).ScanTokens()
	want := []token.Type{
		token.IDENTIFIER, token.PLUS_EQUAL, token.NUMBER,
		token.IDENTIFIER, token.MINUS_EQUAL, token.NUMBER,
		token.IDENTIFIER, token.STAR_EQUAL, token.NUMBER,
		token.IDENTIFIER, token.SLASH_EQUAL, token.NUMBER,
		token.IDENTIFIER, token.PERCENT_EQUAL, token.NUMBER,
		token.EOF,
	}
	if len(toks) != len(want) {
		t.Fatalf("got %d tokens, want %d: %#v", len(toks), len(want), toks)
	}
	for i := range want {
		if toks[i].Type != want[i] {
			t.Fatalf("tok[%d]: got %v want %v (lexeme %q)", i, toks[i].Type, want[i], toks[i].Lexeme)
		}
	}
}

func TestHexNumber(t *testing.T) {
	toks := New(`0xFF 0x10`).ScanTokens()
	if len(toks) < 3 {
		t.Fatalf("tokens: %#v", toks)
	}
	if toks[0].Type != token.NUMBER || toks[0].Literal != float64(255) {
		t.Fatalf("first literal: got %v %v", toks[0].Type, toks[0].Literal)
	}
	if toks[1].Type != token.NUMBER || toks[1].Literal != float64(16) {
		t.Fatalf("second literal: got %v %v", toks[1].Type, toks[1].Literal)
	}
}

func TestLogicalAndString(t *testing.T) {
	toks := New(`true && false "a"`).ScanTokens()
	if toks[0].Type != token.TRUE || toks[1].Type != token.AMPERSAND_AMPERSAND || toks[2].Type != token.FALSE {
		t.Fatalf("tokens: %#v", toks[:4])
	}
	if toks[3].Type != token.STRING || toks[3].Literal != "a" {
		t.Fatalf("string tok: %#v", toks[3])
	}
}
