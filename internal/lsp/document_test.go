package lsp

import (
	"testing"

	"go.lsp.dev/protocol"
)

func TestReparseLexerError(t *testing.T) {
	d := newDocument(protocol.DocumentURI("file:///x.fuji"), 1, "\"unclosed")
	diags := d.reparse()
	if len(diags) == 0 {
		t.Fatal("expected lexer diagnostic")
	}
	if diags[0].Source != "fuji" {
		t.Fatalf("Source = %q", diags[0].Source)
	}
	if diags[0].Severity != protocol.DiagnosticSeverityError {
		t.Fatalf("Severity = %v", diags[0].Severity)
	}
}

func TestReparseParserError(t *testing.T) {
	d := newDocument(protocol.DocumentURI("file:///x.fuji"), 1, "let x = ;\n")
	diags := d.reparse()
	if len(diags) == 0 {
		t.Fatal("expected parser diagnostic")
	}
	if diags[0].Message == "" {
		t.Fatal("empty message")
	}
}

func TestReparseIndexesLetBinding(t *testing.T) {
	d := newDocument(protocol.DocumentURI("file:///x.fuji"), 1, "let foo = 1;\n")
	diags := d.reparse()
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	if _, ok := d.defs["foo"]; !ok {
		t.Fatal("expected defs[\"foo\"]")
	}
}

func TestParseParseErrorMessage(t *testing.T) {
	msg := "[Line 2, Col 5] Error at 'bad': unexpected token"
	d, ok := parseParseError(msg)
	if !ok {
		t.Fatal("parseParseError returned false")
	}
	if d.Message != "unexpected token" {
		t.Fatalf("Message = %q", d.Message)
	}
	if d.Range.Start.Line != 1 || d.Range.Start.Character != 4 {
		t.Fatalf("Start = %+v", d.Range.Start)
	}
}
