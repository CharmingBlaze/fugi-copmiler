# Fuji Compiler — Repository layout

The codebase is split by **compiler pipeline phase** (frontend → middle-end → runtime). Each package is small enough to navigate without “god files.”

## Entry

- `cmd/fuji/main.go` — CLI (`fuji`, `fuji --debug file.fuji`, REPL).

## Pipeline (`internal/`)

| Package | Role |
|---------|------|
| `internal/token` | Token types and keyword table |
| `internal/lexer` | Scanning (including `0x` hex literals, `//` and `/* */` comments) |
| `internal/ast` | Syntax tree node types |
| `internal/parser` | Recursive-descent parse (tokens → AST) |
| `internal/driver` | Orchestration: lexer → parser → `#include` expansion → codegen → VM |
| `internal/bytecode` | Opcodes + `Chunk` (bytecode buffer, constant pool with interning) |
| `internal/rt` | Runtime values (`*Function`, `*Closure`, `*Array`, `*Object`, `Native`, helpers) |
| `internal/codegen` | AST → bytecode (scoping, jumps, `for`-`of`, methods, short-circuit `&&` / `||`) |
| `internal/vm` | Stack VM, dispatch loop, natives (`print`, `keys`, `len`, …) |

## Data flow

1. **Source → tokens** — `lexer.Lex`
2. **Tokens → AST** — `parser.Parser`
3. **AST flattening** — `driver.expandIncludes` (dedupe by absolute path)
4. **AST → bytecode** — `codegen.Compiler` on `*rt.Function` with embedded `*bytecode.Chunk`
5. **Bytecode → result** — `vm.VM.Run`

## Build

- `Makefile` — `make build` runs `go build -o fuji ./cmd/fuji`
- `go.mod` — module `github.com/fuji/compiler`

## Docs & examples

- `README.md`, `REFERENCE.md`, `INTERNALS.md`, `GETTING_STARTED.md`, `SUMMARY.md`
- `examples/*.fuji` — programs used for manual regression
