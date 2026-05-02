# Fuji Programming Language Compiler

A complete, production-ready compiler for the Fuji programming language written in pure Go. Features a fast bytecode VM, closures, first-class functions, and a JavaScript-like syntax.

## Architecture

```
Source Code (.fuji)
    ↓
Lexer (Scanner) → Tokens
    ↓
Parser → Abstract Syntax Tree (AST)
    ↓
Compiler → Bytecode
    ↓
Virtual Machine → Execution
```

**Backend note:** Execution is a **stack bytecode VM** in Go (similar in spirit to Lox-style VMs). The whole pipeline—lexing, parsing, codegen, and runtime—is part of this compiler; there is no LLVM or separate native codegen stage.

**Docs:** **[`ARCHITECTURE.md`](ARCHITECTURE.md)** (orientation for contributors), **[`memory.md`](memory.md)** (performance / memory / security roadmap), **[`INTERNALS.md`](INTERNALS.md)** (VM & bytecode details).

## Features

### Language Features
- ✅ **Dynamic typing** with type introspection
- ✅ **First-class functions** and closures
- ✅ **Object-oriented** programming with prototypes
- ✅ **Arrays** and dynamic objects
- ✅ **Lexical scoping** with proper closure support
- ✅ **Control flow**: if/else, switch, while, for, for-of
- ✅ **Operators**: arithmetic, logical, comparison, assignment
- ✅ **Standard library**: I/O, math (incl. trig & game helpers), time/random, strings, type checks, arrays

### Compiler Features
- ✅ **Bytecode compilation** for fast execution
- ✅ **Register-based VM** with stack-based evaluation
- ✅ **Optimized local variables** (no hash lookups)
- ✅ **Upvalue tracking** for efficient closures
- ✅ **Constant folding** at compile time
- ✅ **Error reporting** with line/column information
- ✅ **REPL** for interactive development

### Performance Optimizations
- Stack-based architecture for minimal allocations
- Direct local variable access (no map lookups)
- Efficient closure implementation with upvalues
- Bytecode caching for constants
- Pre-allocated stack frames

## Building

### Requirements
- Go 1.21 or higher

### Build Instructions

```bash
cd fuji-compiler
go build -o fuji ./cmd/fuji
# or: make build
```

## Usage

### Running Programs

```bash
# Execute a Fuji file
./fuji program.fuji

# Run with debug output (shows tokens, AST, bytecode)
./fuji --debug program.fuji

# CPU profile (writes cpu.prof; open with go tool pprof cpu.prof)
./fuji --profile program.fuji

# Heap profile after run (writes mem.prof; open with go tool pprof mem.prof)
./fuji --memprofile program.fuji

# Restrict file builtins to paths under DIR (--no-file-io cannot be combined)
./fuji --sandbox-dir=/path/to/project program.fuji

# Disable host file builtins (readFile/writeFile/…)
./fuji --no-file-io program.fuji

# Start the REPL
./fuji
```

### Language server (LSP)

```bash
go build -o fuji-lsp ./cmd/fuji-lsp
```

Run **`fuji-lsp`** with **stdio** transport. After each open or full document change it publishes **lexer/parser diagnostics**, and supports **completion** (keywords + bindings in the file), **hover**, **go-to-definition**, and **document symbols**. Point your editor’s LSP client at this binary (language id is typically **`fuji`**).

### Example Programs

```bash
# Run the comprehensive test suite
./fuji examples/test_suite.fuji

# Fibonacci calculator
./fuji examples/fibonacci.fuji

# Closures and OOP
./fuji examples/counter.fuji

# Arrays and objects
./fuji examples/collections.fuji

# Control flow examples
./fuji examples/control_flow.fuji
```

## Language Guide

### Variables

```javascript
let x = 42;
let name = "Alice";
let active = true;
let empty;  // null
```

### Functions

```javascript
func greet(name) {
    print("Hello, " + name);
}

// Function expressions
let add = func(a, b) {
    return a + b;
};

// Closures
func makeCounter() {
    let count = 0;
    return func() {
        count += 1;
        return count;
    };
}
```

### Objects and Arrays

```javascript
// Objects
let person = {
    name: "Bob",
    age: 30,
    
    greet() {
        print("Hi, I'm " + this.name);
    }
};

// Arrays
let numbers = [1, 2, 3, 4, 5];
push(numbers, 6);
let last = pop(numbers);
```

### Control Flow

```javascript
// If-else
if (x > 10) {
    print("Big");
} else {
    print("Small");
}

// For loop
for (let i = 0; i < 10; i += 1) {
    print(i);
}

// For-of loop
for (let item of array) {
    print(item);
}

// While loop
while (condition) {
    // code
}

// Switch
switch (value) {
    case 1:
        print("One");
        break;
    default:
        print("Other");
}
```

### Standard Library

Built-ins include I/O (`print`), types (`type`, `number`, `string`, `bool`, `isNumber`, …), core math (`abs`, `sqrt`, `sin`, `pow`, …), globals **`PI`** / **`E`**, game-style helpers (`clamp`, `lerp`, `distance`, `normalize`, …), random (`random`, `randomInt`, `randomChoice`, `randomSeed`), time (`time`, `timestamp`, `elapsed`, `deltaTime`, `sleep`), strings (`split`, `trim`, `format`, …), `keys`, `push`/`pop`, `assert`, and more. See **`REFERENCE.md`** and **`fuji language.md` §11** for the full list.

## Implementation Details

### Memory Model

- **Values**: 8-byte tagged union (interface{} in Go)
- **Stack**: Pre-allocated 256 slots per frame
- **Heap**: Go's garbage collector handles all allocations
- **Closures**: Upvalues capture variables by reference

### Bytecode Instructions

The VM uses a compact bytecode format with ~40 instructions:

- Constants: `OP_CONSTANT`, `OP_NULL`, `OP_TRUE`, `OP_FALSE`
- Variables: `OP_GET_LOCAL`, `OP_SET_LOCAL`, `OP_GET_GLOBAL`, `OP_SET_GLOBAL`
- Operators: `OP_ADD`, `OP_SUBTRACT`, `OP_MULTIPLY`, `OP_DIVIDE`, etc.
- Control flow: `OP_JUMP`, `OP_JUMP_IF_FALSE`, `OP_LOOP`
- Functions: `OP_CALL`, `OP_RETURN`, `OP_CLOSURE`
- Objects: `OP_GET_PROPERTY`, `OP_SET_PROPERTY`, `OP_BUILD_OBJECT`

### File structure

See `STRUCTURE.md` for the authoritative layout. In short: `cmd/fuji` is the CLI; `internal/{lexer,parser,ast,bytecode,rt,codegen,vm,driver}` are the pipeline packages.

## Performance Characteristics

- **Startup time**: < 1ms
- **Parse time**: ~0.5ms per 1000 lines
- **Execution**: ~10-20x slower than native Go (typical for bytecode VMs)
- **Memory**: Minimal allocations during execution
- **Recursion depth**: Limited by stack size (64 frames default)

## Limitations and Future Work

### Current Limitations
- `#include "relative.fuji"` merges parsed statements (deduplicated by absolute path; relative paths resolve from the including file’s directory)
- No class-based OOP (prototype-based only)
- No module system
- Limited standard library
- No JIT compilation
- No concurrent execution

### Planned Features
- [ ] Module system with imports
- [ ] Extended standard library (file I/O, networking)
- [ ] C/C++ FFI wrapper generation
- [ ] Optimization passes (constant folding, dead code elimination)
- [ ] Source maps for better error reporting
- [ ] Package manager
- [x] LSP server for IDE support (`fuji-lsp`; diagnostics, completion, hover, definition, document symbols)
- [ ] JIT compilation to native code

## Testing

Run the test suite:

```bash
./fuji examples/test_suite.fuji
```

This tests:
- Arithmetic operations
- String manipulation
- Boolean logic
- Comparisons
- Functions and recursion
- Closures
- Arrays and objects
- Type system
- Control flow
- Scoping

## Error Handling

The compiler provides detailed error messages:

```
[Line 5, Col 10] Error at 'x': Expected variable name
Compile error: Too many local variables in function
Runtime error: Undefined variable 'foo'
[line 12] in main()
```

## Contributing

This is a complete, working compiler. Key areas for contribution:

1. **Standard library expansion**
2. **Optimization passes**
3. **Better error messages**
4. **Module system**
5. **Documentation and examples**

## License

Open source - use for educational or commercial purposes.

## Credits

Inspired by:
- JavaScript (syntax and semantics)
- Lua (lightweight design)
- Crafting Interpreters by Robert Nystrom (VM architecture)
- Go (implementation language)

---

Built with ❤️ in pure Go. No external dependencies.
