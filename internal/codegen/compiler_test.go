package codegen

import (
	"testing"

	"github.com/fuji/compiler/internal/lexer"
	"github.com/fuji/compiler/internal/parser"
)

func floatConstants(consts []any) map[float64]bool {
	m := make(map[float64]bool)
	for _, v := range consts {
		if f, ok := v.(float64); ok {
			m[f] = true
		}
	}
	return m
}

func TestConstantFoldBinaryNumeric(t *testing.T) {
	src := `let x = 2 + 3;`
	toks := lexer.New(src).ScanTokens()
	p := parser.New(toks)
	stmts, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	c := NewCompiler(TYPE_SCRIPT)
	fn, cerrs := c.Compile(stmts)
	if len(cerrs) > 0 {
		t.Fatal(cerrs)
	}
	nums := floatConstants(fn.Chunk.Constants)
	if !nums[5] {
		t.Fatalf("expected folded 5 in constant pool, got %#v", fn.Chunk.Constants)
	}
	if nums[2] || nums[3] {
		t.Fatalf("did not expect literal 2 and 3 in pool when folded: %#v", fn.Chunk.Constants)
	}
}

func TestConstantFoldUnaryMinusLiteral(t *testing.T) {
	src := `let n = -42;`
	toks := lexer.New(src).ScanTokens()
	p := parser.New(toks)
	stmts, errs := p.Parse()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	c := NewCompiler(TYPE_SCRIPT)
	fn, cerrs := c.Compile(stmts)
	if len(cerrs) > 0 {
		t.Fatal(cerrs)
	}
	nums := floatConstants(fn.Chunk.Constants)
	if !nums[-42] {
		t.Fatalf("expected -42 in constant pool, got %#v", fn.Chunk.Constants)
	}
	if nums[42] {
		t.Fatalf("did not expect +42 when unary minus should fold: %#v", fn.Chunk.Constants)
	}
}
