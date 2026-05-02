package lsp

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/token"
	"go.lsp.dev/protocol"
)

// Server is the Fuji language server (LSP) backed by this compiler's lexer/parser.
type Server struct {
	nop
	client protocol.Client
	mu     sync.RWMutex
	docs   map[protocol.DocumentURI]*document
}

// NewServer returns an LSP server; set Client before the connection starts handling requests.
func NewServer() *Server {
	return &Server{docs: make(map[protocol.DocumentURI]*document)}
}

// SetClient wires the JSON-RPC client used for publishDiagnostics (call from main after ClientDispatcher).
func (s *Server) SetClient(c protocol.Client) { s.client = c }

func (s *Server) Initialize(ctx context.Context, params *protocol.InitializeParams) (*protocol.InitializeResult, error) {
	return &protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			TextDocumentSync: protocol.TextDocumentSyncOptions{
				OpenClose: true,
				Change:    protocol.TextDocumentSyncKindFull,
				Save:      &protocol.SaveOptions{IncludeText: false},
			},
			CompletionProvider: &protocol.CompletionOptions{
				TriggerCharacters: []string{".", "(", " "},
			},
			HoverProvider:              true,
			DefinitionProvider:         true,
			DocumentSymbolProvider:     true,
			ReferencesProvider:         false,
			DocumentFormattingProvider: false,
		},
		ServerInfo: &protocol.ServerInfo{
			Name:    "fuji-lsp",
			Version: "0.1.0",
		},
	}, nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.docs = make(map[protocol.DocumentURI]*document)
	s.mu.Unlock()
	return nil
}

func (s *Server) Exit(ctx context.Context) error {
	os.Exit(0)
	return nil
}

func (s *Server) DidOpen(ctx context.Context, params *protocol.DidOpenTextDocumentParams) error {
	uri := params.TextDocument.URI
	doc := newDocument(uri, params.TextDocument.Version, params.TextDocument.Text)
	s.mu.Lock()
	s.docs[uri] = doc
	s.mu.Unlock()
	s.publish(ctx, doc)
	return nil
}

func (s *Server) DidChange(ctx context.Context, params *protocol.DidChangeTextDocumentParams) error {
	s.mu.Lock()
	doc, ok := s.docs[params.TextDocument.URI]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("unknown document %s", params.TextDocument.URI)
	}
	doc.Version = params.TextDocument.Version
	if len(params.ContentChanges) > 0 {
		// full sync
		doc.Text = params.ContentChanges[0].Text
	}
	s.mu.Unlock()
	s.publish(ctx, doc)
	return nil
}

func (s *Server) DidClose(ctx context.Context, params *protocol.DidCloseTextDocumentParams) error {
	s.mu.Lock()
	delete(s.docs, params.TextDocument.URI)
	s.mu.Unlock()
	return nil
}

func (s *Server) publish(ctx context.Context, doc *document) {
	diags := doc.reparse()
	if s.client == nil {
		return
	}
	_ = s.client.PublishDiagnostics(ctx, &protocol.PublishDiagnosticsParams{
		URI:         doc.URI,
		Version:     uint32(doc.Version),
		Diagnostics: diags,
	})
}

func (s *Server) Completion(ctx context.Context, params *protocol.CompletionParams) (*protocol.CompletionList, error) {
	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()
	if !ok {
		return &protocol.CompletionList{}, nil
	}
	items := keywordCompletionItems()
	seen := map[string]struct{}{}
	for _, it := range items {
		seen[it.Label] = struct{}{}
	}
	for name := range doc.defs {
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		kind := protocol.CompletionItemKindVariable
		items = append(items, protocol.CompletionItem{
			Label:  name,
			Kind:   kind,
			Detail: "symbol",
		})
	}
	return &protocol.CompletionList{IsIncomplete: false, Items: items}, nil
}

func (s *Server) Hover(ctx context.Context, params *protocol.HoverParams) (*protocol.Hover, error) {
	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()
	if !ok || doc.Stmts == nil {
		return nil, nil
	}
	pos := params.Position
	name, _, _, ok := identifierAt(doc.Text, pos.Line, pos.Character)
	if !ok {
		return nil, nil
	}
	if _, isKw := token.Keywords[name]; isKw {
		return &protocol.Hover{
			Contents: protocol.MarkupContent{
				Kind:  protocol.Markdown,
				Value: fmt.Sprintf("`%s` (keyword)", name),
			},
		}, nil
	}
	if locs, ok := doc.defs[name]; ok && len(locs) > 0 {
		return &protocol.Hover{
			Contents: protocol.MarkupContent{
				Kind:  protocol.Markdown,
				Value: fmt.Sprintf("**%s** — defined in this file", name),
			},
			Range: &protocol.Range{
				Start: protocol.Position{Line: pos.Line, Character: pos.Character},
				End:   protocol.Position{Line: pos.Line, Character: pos.Character + uint32(len(name))},
			},
		}, nil
	}
	return &protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.Markdown,
			Value: fmt.Sprintf("`%s`", name),
		},
	}, nil
}

func (s *Server) Definition(ctx context.Context, params *protocol.DefinitionParams) ([]protocol.Location, error) {
	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()
	if !ok || doc.Stmts == nil {
		return nil, nil
	}
	pos := params.Position
	name, _, _, ok := identifierAt(doc.Text, pos.Line, pos.Character)
	if !ok {
		return nil, nil
	}
	if _, isKw := token.Keywords[name]; isKw {
		return nil, nil
	}
	if locs, ok := doc.defs[name]; ok && len(locs) > 0 {
		return []protocol.Location{locs[0]}, nil
	}
	return nil, nil
}

func (s *Server) DocumentSymbol(ctx context.Context, params *protocol.DocumentSymbolParams) ([]interface{}, error) {
	s.mu.RLock()
	doc, ok := s.docs[params.TextDocument.URI]
	s.mu.RUnlock()
	if !ok || doc.Stmts == nil {
		return nil, nil
	}
	var out []interface{}
	for _, st := range doc.Stmts {
		switch x := st.(type) {
		case ast.FunctionStmt:
			nameRng := protocol.Range{Start: tokStart(x.Name), End: tokEnd(x.Name)}
			ds := protocol.DocumentSymbol{
				Name:           x.Name.Lexeme,
				Kind:           protocol.SymbolKindFunction,
				Range:          nameRng,
				SelectionRange: nameRng,
			}
			out = append(out, ds)
		case ast.VarStmt:
			rng := protocol.Range{Start: tokStart(x.Name), End: tokEnd(x.Name)}
			ds := protocol.DocumentSymbol{
				Name:           x.Name.Lexeme,
				Kind:           protocol.SymbolKindVariable,
				Range:          rng,
				SelectionRange: rng,
			}
			out = append(out, ds)
		}
	}
	return out, nil
}
