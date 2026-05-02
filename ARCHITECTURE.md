# Fuji — Architecture memo for programmers

This document orients another engineer to **what Fuji is**, **how the implementation is laid out**, and **where to change things**. It complements **`INTERNALS.md`** (opcode-level detail) and **`fuji language.md`** / **`REFERENCE.md`** (language surface).

For **performance, memory, profiling, correctness hardening, and sandboxing ideas**, see **`memory.md`** (compiler-engineer roadmap).

---

## What you are looking at

**Fuji** is a small, JavaScript-like scripting language compiled to a **custom stack bytecode** and executed by a **tree-walking bytecode interpreter** written in Go. There is no LLVM/JVM/WASM backend: the product of compilation is an in-memory **`rt.Function`** (chunk + metadata) that the VM runs directly.

Typical use cases: teaching compilers, small tools, games or prototypes where a single binary (`fuji`) is enough.

---

## Repository layout (mental map)

| Path | Role |
|------|------|
| `cmd/fuji/` | CLI: run a `.fuji` file, `--debug` disassembly, or REPL (reuses one VM or resets on runtime error). |
| `internal/driver/` | **Orchestration**: lex → parse → `#include` expansion → compile → `vm.Run`. Shared by CLI and tests. |
| `internal/lexer/` | Scanner: source → `[]token.Token`. |
| `internal/token/` | Token types and lexemes. |
| `internal/parser/` | Recursive-descent parser → `[]ast.Stmt`. |
| `internal/ast/` | AST node definitions. |
| `internal/codegen/` | Single compiler: AST → bytecode (`bytecode.Chunk` inside `rt.Function`). |
| `internal/bytecode/` | Opcode enum, chunk, disassembler. |
| `internal/rt/` | Runtime types: `Value`, `Function`, `Closure`, `Array`, `Object`, `Native` function type. |
| `internal/vm/` | VM: frames, stack, opcode dispatch (`execstep.go`), natives, `invoke.go` for nested closure calls from natives. |
| `examples/` | Sample programs (e.g. test suite). |

Module import path (from `go.mod`): **`github.com/fuji/compiler/...`**.

---

## End-to-end pipeline

```mermaid
flowchart LR
  subgraph front [Frontend]
    SRC[".fuji source"]
    LEX["lexer"]
    PAR["parser"]
    AST["AST stmts"]
    SRC --> LEX --> PAR --> AST
  end
  subgraph mid [Middle]
    INC["#include expand"]
    CG["codegen"]
    FN["rt.Function + Chunk"]
    AST --> INC --> CG --> FN
  end
  subgraph back [Backend]
    VM["VM execStep"]
    OUT["stdout / errors"]
    FN --> VM --> OUT
  end
```

1. **Lex** (`lexer.New(src).ScanTokens()`) — character stream to tokens; lexer errors become `token.ERROR` tokens (driver checks and reports).
2. **Parse** (`parser.New(toks).Parse()`) — flat list of statements; no separate AST package for “program root” beyond `[]ast.Stmt`.
3. **Includes** (`driver.expandIncludes`) — `#include "rel.fuji"` pulls other files, parses them, dedupes by absolute path, splices statements **before** codegen. All symbols share one global scope.
4. **Compile** (`codegen.NewCompiler(TYPE_SCRIPT).Compile(stmts)`) — one top-level `Function` (often nameless “script”) whose chunk holds constants + bytecode.
5. **Run** (`vm.New(); vm.Run(fn)`) — wrap script in a `Closure`, `call` it, then loop `execStep()` until halt or runtime error.

`driver.Interpret` (tests / REPL line) and `driver.RunFile(path, driver.RunOptions{...})` (CLI file) both follow this sequence; only the source string, VM lifetime, and file-I/O / sandbox options differ.

---

## Execution model (VM)

- **Stack machine**: operands and locals live on an array-backed stack (`internal/vm/stack.go` plus fields on `VM`).
- **Call frames**: each `call` pushes a `frame` (closure, instruction pointer, slot base). **`OP_CALL`** / **`OP_RETURN`** grow and shrink the frame list.
- **Globals**: name → `rt.Value` map on the VM (Fuji `let` at top level is compiled as globals for scripts).
- **Closures**: `rt.Closure` + upvalues (`rt.Upvalue`): classic closure model (see **`INTERNALS.md`**).
- **Natives**: Go functions matching `rt.Native` — `func(args []Value) (Value, error)`. Invoked from **`callValue`** when the callee is a `Native`; they do not get their own bytecode frame.
- **Interpreter shape**: **`execStep()`** runs **one opcode** and returns `execContinue` / `execHalt` / `execError`. **`run()`** loops until halt (normal end of script) or error. This split allows **`invokeClosure`** to run user callbacks from inside native code (array `array_*` HOFs) and allows **`flushPendingCallbacks()`** to drain timer closures **before** each opcode on the **same goroutine** as the main interpreter (see `internal/vm/invoke.go`, `natives_timers.go`).

Security note: builtins include **file I/O** by default (`AllowFileIO` on `*vm.VM`, default **true**). The CLI flag **`--no-file-io`** runs scripts with **`AllowFileIO == false`**, which makes **`readFile` / `writeFile` / `appendFile` / `fileExists` / `deleteFile`** fail at call time. When file I/O is allowed, optional **`SandboxRoot`** on the VM (CLI: **`fuji --sandbox-dir=DIR`**) rejects paths that resolve outside **`DIR`** (via `filepath.Abs` / `filepath.Rel`). **`--no-file-io`** and **`--sandbox-dir`** are mutually exclusive. See **`memory.md`** for a fuller capability model.

---

## Performance and memory (where to look next)

Today’s VM already uses a **fixed-capacity operand stack** (`stackMax` slots) and **preallocated frame slots** (`framesMax`); `push`/`pop` are index-based, not `append` per value. Remaining GC pressure comes mainly from **`rt.Value` as `interface{}`**, **heap `Array` / `Object` / `Closure`**, **`make([]rt.Value, argCount)` in native calls**, and similar patterns—see the audit and phased plan in **`memory.md`**.

---

## Codegen highlights (where language features live)

Most language semantics are encoded in **`internal/codegen/compiler.go`**:

- Locals vs globals, functions, `return`, control flow (`if`, `while`, `for`, `switch`).
- **`break` / `continue`**: jump patching via scoped stacks (loops + `switch`).
- **Sugar**: e.g. `arr.push(x)` → global `push`; `arr.map(fn)` → global `array_map` (avoids clashing with math global `map`).
- **Compound assignment** (`+=`, …) on indices/properties: `OP_DUP2` patterns (documented in **`INTERNALS.md`**).

Opcodes are defined in **`internal/bytecode/opcode.go`**; execution cases mirror them in **`internal/vm/execstep.go`**.

---

## Standard library (stdlib) wiring

Natives are registered in **`vm.New()` → `defineNatives()`**:

- **`natives.go`** — core: `print`, `type`, `len`, `push`/`pop`, `time`, `sleep`, etc.
- **`natives_extra.go`** — `registerExtendedStdlib()`: math, strings, random, `format`, `assert`, type predicates, … and it calls the smaller registrars below.
- **`natives_timers.go`** — `setTimeout` / `setInterval` / `clear*`.
- **`natives_hof.go`** — `array_map`, `array_filter`, … (use **`invokeClosure`**).
- **`natives_iojson.go`** — files, JSON, `trace`, `wait`.

Adding a builtin: implement a `rt.Native` (or a closure over `*VM`), then `vm.globals["name"] = ...` in the appropriate registrar.

---

## Tests and debugging

- **`go test ./...`** — lexer unit tests; **`internal/driver/driver_test.go`** integration tests (compile + run snippets).
- **`fuji --debug path.fuji`** — prints tokens/AST/bytecode per driver flags in `Interpret` / `RunFile` paths.
- **`fuji --profile path.fuji`** — writes **`cpu.prof`** (Go CPU profile) in the process working directory; inspect with `go tool pprof cpu.prof`. Combine flags: `fuji --debug --profile script.fuji`.
- **`fuji --memprofile path.fuji`** — after the run, forces **`runtime.GC()`** and writes a Go **heap** profile to **`mem.prof`**; inspect with `go tool pprof mem.prof`.
- **`go test ./internal/driver/... -bench=. -benchmem`** — benchmark compile+run loops (see `benchmark_test.go`).

---

## Language server (LSP)

- **Binary:** `cmd/fuji-lsp` — JSON-RPC over stdio (`go.lsp.dev/jsonrpc2` + `go.lsp.dev/protocol`).
- **Core:** `internal/lsp` — `Server` embeds generated no-op `protocol.Server` handlers (`nop.go`) and overrides **`Initialize`**, **`DidOpen` / `DidChange` / `DidClose`**, **`Completion`**, **`Hover`**, **`Definition`**, **`DocumentSymbol`** (`server.go`).
- **Diagnostics + index:** each open/change runs the Fuji **lexer** and **parser** on the buffer (`document.go` → **`reparse`**). Lexer errors and parse errors become LSP diagnostics; on a clean parse, **`buildDefs`** records **`let` / `function` / `for`-of** names for completion, hover, and definition.
- **Tests:** `go test ./internal/lsp/...` — capability wiring, diagnostics, completion, and hover smoke checks.

**Fuji Studio (Atom fork):** the sibling repo **`Fuji IDE`** bundles **`ide-fuji`** + **`language-fuji`** so the editor runs **`fuji-lsp`** and wires LSP completion for `*.fuji`. See that repo’s **`FUJI_LSP.md`** and **`packages/ide-fuji/README.md`**.

---

## Further reading (on purpose)

| Doc | Audience |
|-----|----------|
| **`fuji language.md`** | Language syntax and stdlib behavior (authoritative for users). |
| **`REFERENCE.md`** | Short cheat sheet. |
| **`INTERNALS.md`** | Closures, opcodes, patching details — **next read after this file** if you hack the VM or codegen. |
| **`fuji extra.md`** | Design notes and backlog ideas; not all sections match shipped behavior—cross-check §11 / `REFERENCE.md`. |
| **`memory.md`** | Performance & memory roadmap: pooling, NaN-boxing options, codegen opts (constant fold, peephole), profiling, security/sandbox sketch, phased priorities. |

---

## One-sentence pitch to a teammate

*“Fuji is a JS-ish scripting language: Go lexer/parser → AST → stack bytecode in `rt.Function` → a small Go VM with globals, closures, and a growing stdlib; `cmd/fuji` and `internal/driver` tie it together.”*
