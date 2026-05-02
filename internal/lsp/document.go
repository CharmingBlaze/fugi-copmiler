package lsp

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/lexer"
	"github.com/fuji/compiler/internal/parser"
	"github.com/fuji/compiler/internal/token"
	"go.lsp.dev/protocol"
)

type document struct {
	URI     protocol.DocumentURI
	Version int32
	Text    string

	Tokens []token.Tok
	Stmts  []ast.Stmt

	defs map[string][]protocol.Location
}

func newDocument(uri protocol.DocumentURI, version int32, text string) *document {
	return &document{URI: uri, Version: version, Text: text, defs: make(map[string][]protocol.Location)}
}

// reparse runs the Fuji lexer and parser, rebuilds definition index, returns diagnostics.
func (d *document) reparse() []protocol.Diagnostic {
	d.Tokens = lexer.New(d.Text).ScanTokens()
	d.Stmts = nil
	d.defs = make(map[string][]protocol.Location)

	var diags []protocol.Diagnostic
	for _, t := range d.Tokens {
		if t.Type == token.ERROR {
			diags = append(diags, tokenDiagnostic(t, t.Lexeme, protocol.DiagnosticSeverityError))
		}
	}
	if len(diags) > 0 {
		return diags
	}

	p := parser.New(d.Tokens)
	perrs := []string{}
	d.Stmts, perrs = p.Parse()
	for _, e := range perrs {
		if diag, ok := parseParseError(e); ok {
			diags = append(diags, diag)
		}
	}
	if len(diags) == 0 {
		buildDefs(d.URI, d.Stmts, d.defs)
	}
	return diags
}

var parseErrorRE = regexp.MustCompile(`^\[Line (\d+), Col (\d+)\] Error at '([^']*)': (.*)$`)

func parseParseError(msg string) (protocol.Diagnostic, bool) {
	m := parseErrorRE.FindStringSubmatch(msg)
	if m == nil {
		return protocol.Diagnostic{}, false
	}
	line, _ := strconv.Atoi(m[1])
	col, _ := strconv.Atoi(m[2])
	if line < 1 {
		line = 1
	}
	if col < 1 {
		col = 1
	}
	lexeme := m[3]
	return protocol.Diagnostic{
		Range: protocol.Range{
			Start: protocol.Position{Line: uint32(line - 1), Character: uint32(col - 1)},
			End:   protocol.Position{Line: uint32(line - 1), Character: uint32(col - 1 + len(lexeme))},
		},
		Severity: protocol.DiagnosticSeverityError,
		Source:   "fuji",
		Message:  m[4],
	}, true
}

func tokenDiagnostic(t token.Tok, message string, sev protocol.DiagnosticSeverity) protocol.Diagnostic {
	return protocol.Diagnostic{
		Range: protocol.Range{
			Start: tokStart(t),
			End:   tokEnd(t),
		},
		Severity: sev,
		Source:   "fuji",
		Message:  message,
	}
}

func tokStart(t token.Tok) protocol.Position {
	line, col := t.Line, t.Column
	if line < 1 {
		line = 1
	}
	if col < 1 {
		col = 1
	}
	return protocol.Position{Line: uint32(line - 1), Character: uint32(col - 1)}
}

func tokEnd(t token.Tok) protocol.Position {
	start := tokStart(t)
	w := len(t.Lexeme)
	if w < 1 {
		w = 1
	}
	return protocol.Position{Line: start.Line, Character: start.Character + uint32(w)}
}

func buildDefs(uri protocol.DocumentURI, stmts []ast.Stmt, defs map[string][]protocol.Location) {
	var walk func([]ast.Stmt)
	walk = func(stmts []ast.Stmt) {
		for _, s := range stmts {
			switch st := s.(type) {
			case ast.FunctionStmt:
				loc := protocol.Location{URI: uri, Range: protocol.Range{Start: tokStart(st.Name), End: tokEnd(st.Name)}}
				defs[st.Name.Lexeme] = append(defs[st.Name.Lexeme], loc)
				walk(st.Body)
			case ast.VarStmt:
				loc := protocol.Location{URI: uri, Range: protocol.Range{Start: tokStart(st.Name), End: tokEnd(st.Name)}}
				defs[st.Name.Lexeme] = append(defs[st.Name.Lexeme], loc)
				if st.Initializer != nil {
					walkExpr(st.Initializer, walk)
				}
			case ast.BlockStmt:
				walk(st.Statements)
			case ast.IfStmt:
				walkExpr(st.Condition, walk)
				if st.ThenBranch != nil {
					walk([]ast.Stmt{st.ThenBranch})
				}
				if st.ElseBranch != nil {
					walk([]ast.Stmt{st.ElseBranch})
				}
			case ast.WhileStmt:
				walkExpr(st.Condition, walk)
				if st.Body != nil {
					walk([]ast.Stmt{st.Body})
				}
			case ast.ForStmt:
				if st.Initializer != nil {
					walk([]ast.Stmt{st.Initializer})
				}
				walkExpr(st.Condition, walk)
				walkExpr(st.Increment, walk)
				if st.Body != nil {
					walk([]ast.Stmt{st.Body})
				}
			case ast.ForOfStmt:
				if st.Index != nil {
					loc := protocol.Location{URI: uri, Range: protocol.Range{Start: tokStart(*st.Index), End: tokEnd(*st.Index)}}
					defs[st.Index.Lexeme] = append(defs[st.Index.Lexeme], loc)
				}
				loc := protocol.Location{URI: uri, Range: protocol.Range{Start: tokStart(st.Value), End: tokEnd(st.Value)}}
				defs[st.Value.Lexeme] = append(defs[st.Value.Lexeme], loc)
				walkExpr(st.Iterable, walk)
				if st.Body != nil {
					walk([]ast.Stmt{st.Body})
				}
			case ast.SwitchStmt:
				walkExpr(st.Expression, walk)
				for _, c := range st.Cases {
					if !c.IsDefault && c.Value != nil {
						walkExpr(c.Value, walk)
					}
					walk(c.Statements)
				}
			case ast.ExprStmt:
				walkExpr(st.Expression, walk)
			case ast.ReturnStmt:
				walkExpr(st.Value, walk)
			case ast.BreakStmt, ast.ContinueStmt, ast.IncludeStmt:
			default:
			}
		}
	}
	walk(stmts)
}

func walkExpr(e ast.Expr, walk func([]ast.Stmt)) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case ast.FunctionExpr:
		walk(x.Body)
	case ast.BinaryExpr:
		walkExpr(x.Left, walk)
		walkExpr(x.Right, walk)
	case ast.UnaryExpr:
		walkExpr(x.Right, walk)
	case ast.AssignExpr:
		walkExpr(x.Name, walk)
		walkExpr(x.Value, walk)
	case ast.CallExpr:
		walkExpr(x.Callee, walk)
		for _, a := range x.Args {
			walkExpr(a, walk)
		}
	case ast.GetExpr:
		walkExpr(x.Object, walk)
	case ast.SetExpr:
		walkExpr(x.Object, walk)
		walkExpr(x.Value, walk)
	case ast.IndexExpr:
		walkExpr(x.Object, walk)
		walkExpr(x.Index, walk)
	case ast.IndexSetExpr:
		walkExpr(x.Object, walk)
		walkExpr(x.Index, walk)
		walkExpr(x.Value, walk)
	case ast.ArrayExpr:
		for _, el := range x.Elements {
			walkExpr(el, walk)
		}
	case ast.ObjectExpr:
		for _, p := range x.Properties {
			walkExpr(p.Value, walk)
		}
	case ast.IdentifierExpr, ast.LiteralExpr, ast.ThisExpr, ast.PostfixExpr, ast.PrefixExpr:
	default:
	}
}

func keywordCompletionItems() []protocol.CompletionItem {
	words := make([]string, 0, len(token.Keywords))
	for w := range token.Keywords {
		words = append(words, w)
	}
	sort.Strings(words)
	out := make([]protocol.CompletionItem, 0, len(words))
	for _, w := range words {
		out = append(out, protocol.CompletionItem{
			Label: w,
			Kind:  protocol.CompletionItemKindKeyword,
		})
	}
	return out
}

func identifierAt(text string, line, char uint32) (name string, start protocol.Position, end protocol.Position, ok bool) {
	lines := strings.Split(text, "\n")
	if int(line) >= len(lines) {
		return "", protocol.Position{}, protocol.Position{}, false
	}
	ln := lines[line]
	if int(char) > len(ln) {
		char = uint32(len(ln))
	}
	i := int(char)
	for i > 0 && isIdent(ln[i-1]) {
		i--
	}
	j := int(char)
	for j < len(ln) && isIdent(ln[j]) {
		j++
	}
	if i >= j {
		return "", protocol.Position{}, protocol.Position{}, false
	}
	name = ln[i:j]
	return name, protocol.Position{Line: line, Character: uint32(i)}, protocol.Position{Line: line, Character: uint32(j)}, true
}

func isIdent(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}
