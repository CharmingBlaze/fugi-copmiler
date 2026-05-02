package lsp

import (
	"context"
	"testing"

	"go.lsp.dev/protocol"
)

func TestInitializeRegistersLSPFeatures(t *testing.T) {
	s := NewServer()
	res, err := s.Initialize(context.Background(), &protocol.InitializeParams{})
	if err != nil {
		t.Fatal(err)
	}
	if res.ServerInfo == nil || res.ServerInfo.Name != "fuji-lsp" {
		t.Fatalf("ServerInfo = %+v", res.ServerInfo)
	}
	cap := res.Capabilities
	if cap.CompletionProvider == nil {
		t.Fatal("expected CompletionProvider")
	}
	var sync *protocol.TextDocumentSyncOptions
	switch v := cap.TextDocumentSync.(type) {
	case *protocol.TextDocumentSyncOptions:
		sync = v
	case protocol.TextDocumentSyncOptions:
		cp := v
		sync = &cp
	default:
		t.Fatalf("TextDocumentSync type %T", cap.TextDocumentSync)
	}
	if !sync.OpenClose || sync.Change != protocol.TextDocumentSyncKindFull {
		t.Fatalf("TextDocumentSync = %+v", sync)
	}
	hover, ok := cap.HoverProvider.(bool)
	if !ok || !hover {
		t.Fatalf("HoverProvider = %v (%T)", cap.HoverProvider, cap.HoverProvider)
	}
	def, ok := cap.DefinitionProvider.(bool)
	if !ok || !def {
		t.Fatalf("DefinitionProvider = %v (%T)", cap.DefinitionProvider, cap.DefinitionProvider)
	}
	dsym, ok := cap.DocumentSymbolProvider.(bool)
	if !ok || !dsym {
		t.Fatalf("DocumentSymbolProvider = %v (%T)", cap.DocumentSymbolProvider, cap.DocumentSymbolProvider)
	}
}

func TestCompletionMergesKeywordsAndLocals(t *testing.T) {
	ctx := context.Background()
	s := NewServer()
	uri := protocol.DocumentURI("file:///t.fuji")
	if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        uri,
			LanguageID: "fuji",
			Version:    1,
			Text:       "let alpha = 1;\n",
		},
	}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Completion(ctx, &protocol.CompletionParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: uri},
			Position:     protocol.Position{Line: 0, Character: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var hasAlpha, hasLet bool
	for _, it := range list.Items {
		switch it.Label {
		case "alpha":
			hasAlpha = true
		case "let":
			hasLet = true
		}
	}
	if !hasAlpha {
		t.Fatal("completion missing user symbol alpha")
	}
	if !hasLet {
		t.Fatal("completion missing keyword let")
	}
}

func TestHoverOnDefinedIdentifier(t *testing.T) {
	ctx := context.Background()
	s := NewServer()
	uri := protocol.DocumentURI("file:///h.fuji")
	src := "let beta = 2;\n"
	if err := s.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        uri,
			LanguageID: "fuji",
			Version:    1,
			Text:       src,
		},
	}); err != nil {
		t.Fatal(err)
	}
	// Cursor on "beta" on line 0 (0-based line 0 = "let beta = 2;")
	h, err := s.Hover(ctx, &protocol.HoverParams{
		TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: uri},
			Position:     protocol.Position{Line: 0, Character: 6},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if h == nil || h.Contents.Value == "" {
		t.Fatal("expected hover contents")
	}
}
