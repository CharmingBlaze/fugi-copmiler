package driver

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/codegen"
	"github.com/fuji/compiler/internal/lexer"
	"github.com/fuji/compiler/internal/parser"
	"github.com/fuji/compiler/internal/token"
	"github.com/fuji/compiler/internal/vm"
)

// ErrOut is the sink for compiler and runtime diagnostics.
var ErrOut io.Writer = os.Stderr

// InterpretResult is the outcome of compiling and running a script.
type InterpretResult int

const (
	OK InterpretResult = iota
	CompileError
	RuntimeError
)

// Interpret lexes, parses, compiles, and runs source on vm.
func Interpret(source string, v *vm.VM, debug bool) InterpretResult {
	vm.Debug = debug
	toks := lexer.New(source).ScanTokens()
	for _, t := range toks {
		if t.Type == token.ERROR {
			fmt.Fprintf(ErrOut, "[Line %d] Error: %s\n", t.Line, t.Lexeme)
			return CompileError
		}
	}
	if debug {
		fmt.Println("=== TOKENS ===")
		for _, t := range toks {
			fmt.Println(t)
		}
		fmt.Println()
	}
	p := parser.New(toks)
	stmts, perrs := p.Parse()
	if len(perrs) > 0 {
		for _, e := range perrs {
			fmt.Fprintln(ErrOut, e)
		}
		return CompileError
	}
	if debug {
		fmt.Printf("=== AST (%d stmts) ===\n\n", len(stmts))
	}
	flat, err := expandIncludes(".", stmts, map[string]bool{})
	if err != nil {
		fmt.Fprintln(ErrOut, err)
		return CompileError
	}
	c := codegen.NewCompiler(codegen.TYPE_SCRIPT)
	fn, cerrs := c.Compile(flat)
	if len(cerrs) > 0 {
		for _, e := range cerrs {
			fmt.Fprintln(ErrOut, e)
		}
		return CompileError
	}
	if debug {
		fmt.Println("=== BYTECODE ===")
		fn.Chunk.Disassemble("script")
		fmt.Println()
	}
	switch v.Run(fn) {
	case vm.OK:
		return OK
	default:
		return RuntimeError
	}
}

func expandIncludes(baseFile string, stmts []ast.Stmt, seen map[string]bool) ([]ast.Stmt, error) {
	var out []ast.Stmt
	dir := filepath.Dir(baseFile)
	if dir == "" {
		dir = "."
	}
	for _, s := range stmts {
		inc, ok := s.(ast.IncludeStmt)
		if !ok {
			out = append(out, s)
			continue
		}
		raw := inc.Path.Literal.(string)
		p := filepath.Clean(filepath.Join(dir, raw))
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("include %q: %w", raw, err)
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		src, err := os.ReadFile(abs)
		if err != nil {
			return nil, fmt.Errorf("include %q: %w", raw, err)
		}
		toks := lexer.New(string(src)).ScanTokens()
		for _, t := range toks {
			if t.Type == token.ERROR {
				return nil, fmt.Errorf("%s: %s", abs, t.Lexeme)
			}
		}
		pa := parser.New(toks)
		inner, errs := pa.Parse()
		if len(errs) > 0 {
			return nil, fmt.Errorf("%s: %s", abs, strings.Join(errs, "; "))
		}
		expanded, err := expandIncludes(abs, inner, seen)
		if err != nil {
			return nil, err
		}
		out = append(out, expanded...)
	}
	return out, nil
}

// RunOptions configures how RunFile builds the VM and runs a .fuji script.
type RunOptions struct {
	Debug       bool
	AllowFileIO bool
	// SandboxRoot, when non-empty, restricts file builtins to paths under this directory (see vm.requireFileSandbox).
	SandboxRoot string
}

// RunFile reads path and interprets it (includes resolved relative to file dir).
func RunFile(path string, opts RunOptions) InterpretResult {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(ErrOut, "Error reading file: %v\n", err)
		return CompileError
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	v := vm.New()
	v.AllowFileIO = opts.AllowFileIO
	v.SandboxRoot = opts.SandboxRoot
	toks := lexer.New(string(src)).ScanTokens()
	for _, t := range toks {
		if t.Type == token.ERROR {
			fmt.Fprintf(ErrOut, "[Line %d] Error: %s\n", t.Line, t.Lexeme)
			return CompileError
		}
	}
	p := parser.New(toks)
	stmts, perrs := p.Parse()
	if len(perrs) > 0 {
		for _, e := range perrs {
			fmt.Fprintln(ErrOut, e)
		}
		return CompileError
	}
	flat, err := expandIncludes(abs, stmts, map[string]bool{})
	if err != nil {
		fmt.Fprintln(ErrOut, err)
		return CompileError
	}
	c := codegen.NewCompiler(codegen.TYPE_SCRIPT)
	fn, cerrs := c.Compile(flat)
	if len(cerrs) > 0 {
		for _, e := range cerrs {
			fmt.Fprintln(ErrOut, e)
		}
		return CompileError
	}
	if opts.Debug {
		fn.Chunk.Disassemble("script")
	}
	switch v.Run(fn) {
	case vm.OK:
		return OK
	default:
		return RuntimeError
	}
}
