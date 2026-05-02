# Fuji Compiler Internals

Deep dive into how the Fuji compiler works.

**See also:** **[`memory.md`](memory.md)** — performance, memory, and optimization roadmap (pooling, value representation, peephole opts, profiling, sandboxing). **[`ARCHITECTURE.md`](ARCHITECTURE.md)** — high-level repo map and pipeline.

## Compilation Pipeline

### 1. Lexical Analysis (Lexer)

**Input**: Raw source code string
**Output**: Array of tokens

The lexer scans the source code character by character:

```go
// Example: "let x = 42;"
Tokens:
  TOKEN_LET      "let"
  TOKEN_IDENTIFIER "x"
  TOKEN_EQUAL    "="
  TOKEN_NUMBER   "42"     (Literal: 42.0)
  TOKEN_SEMICOLON ";"
  TOKEN_EOF      ""
```

**Key Functions**:
- `scanToken()`: Identifies next token
- `advance()`: Consumes next character
- `match()`: Checks for expected character
- `string()`: Handles string literals with escapes
- `number()`: Parses numeric literals

### 2. Parsing (Parser)

**Input**: Token array
**Output**: Abstract Syntax Tree (AST)

Recursive descent parser using precedence climbing:

```go
// Example: "let x = 10 + 20;"
AST:
  VarStmt {
    Name: "x"
    Initializer: BinaryExpr {
      Left: LiteralExpr{10}
      Operator: TOKEN_PLUS
      Right: LiteralExpr{20}
    }
  }
```

**Precedence Table**:
```
assignment     (lowest)
logicalOr      ||
logicalAnd     &&
equality       == !=
comparison     < <= > >=
addition       + -
multiplication * / %
unary          ! - ++ --
postfix        ++ --
call           () . []
primary        (highest)
```

### 3. Compilation (Compiler)

**Input**: AST
**Output**: Bytecode chunk

The compiler walks the AST and emits bytecode:

```go
// Example: "x = 10 + 20"
Bytecode:
  OP_CONSTANT  0    // Load 10
  OP_CONSTANT  1    // Load 20
  OP_ADD            // Add them
  OP_SET_GLOBAL 2   // Store in 'x'
```

**Key Concepts**:

- **Local Variables**: Stored in stack slots (fast access)
- **Global Variables**: Stored in hash map (flexible but slower)
- **Upvalues**: Captured variables in closures
- **Constants**: Stored in constant pool, referenced by index
- **Compound assignment** on `arr[i]` duplicates the object and index with **`OP_DUP2`** before **`OP_GET_INDEX`**, then applies the binary op (e.g. **`OP_ADD`**) and **`OP_SET_INDEX`**.
- **`break` patching**: each loop, `for`-`of`, and `switch` pushes a slice of pending **`OP_JUMP`** offsets; every `break` appends one, and the slice is patched when the scope ends (so multiple `break`s in one construct are valid).

### 4. Execution (VM)

**Input**: Bytecode chunk
**Output**: Program result

Built-in functions are registered from `internal/vm/natives.go`, `internal/vm/natives_extra.go`, and companion files **`natives_timers.go`**, **`natives_hof.go`**, **`natives_iojson.go`** (timers, array HOF, file I/O, JSON, `trace`, `wait`).

The interpreter loop lives in **`execStep()`** (`internal/vm/execstep.go`): one opcode per call, returning **continue / halt / error**. **`run()`** spins on **`execStep()`** until halt or error. **`flushPendingCallbacks()`** runs at the start of each **`execStep()`**, draining closures queued by **`setTimeout` / `setInterval`** goroutines so timer callbacks always execute on the same goroutine as the VM. **`invokeClosure`** (`internal/vm/invoke.go`) pushes a closure, **`call()`**s it, then runs **`execStep()`** in a nested loop until the frame stack is back to the previous depth—used by array HOF natives and by the callback drainer.

Stack-based virtual machine:

```go
// Executing: OP_CONSTANT 0, OP_CONSTANT 1, OP_ADD
Stack before ADD:
  [10, 20]

After ADD:
  [30]
```

**Useful stack ops**: **`OP_DUP`** copies the TOS; **`OP_DUP2`** copies the two values under TOS (used for compound index assignment). **`OP_LEN`** loads array or string length without a native call when the compiler recognizes `receiver.length()`.

## Closure Implementation

Closures are the most complex feature. Here's how they work:

### Problem

```javascript
func makeCounter() {
    let count = 0;
    return func() {
        count += 1;  // 'count' must persist!
        return count;
    };
}
```

### Solution: Upvalues

1. **Compile time**: Track which variables are captured
2. **Runtime**: Create upvalue objects pointing to stack slots
3. **After return**: Copy stack values to heap (closure)

```go
// Upvalue structure
type Upvalue struct {
    Location *Value  // Points to stack slot
    Closed   Value   // Heap copy after function returns
    Next     *Upvalue // Linked list for GC
}
```

**Bytecode**:
```
OP_CLOSURE  0      // Create closure
  1 0              // Upvalue 0: local slot 0 (count)
```

## Object Model

### Arrays

Runtime arrays live in `internal/rt` as `Array` (conceptually):

```go
type Array struct {
    Elements []Value
}

// Access: array[index]
OP_GET_INDEX:
  index = pop()
  array = pop()
  push(array.Elements[index])
```

### Objects

Runtime objects are `rt.Object`:

```go
type Object struct {
    Fields map[string]Value
}

// Access: obj.property
OP_GET_PROPERTY:
  name = readConstant()
  obj = pop()
  push(obj.Fields[name])
```

### Methods and 'this'

```javascript
let obj = {
    value: 42,
    getValue() {
        return this.value;
    }
};
```

**Bytecode**:
```
OP_GET_GLOBAL "obj"     // Load obj
OP_GET_PROPERTY "getValue"  // Get method
OP_CALL 0               // Call with 0 args
  // Inside method:
  OP_THIS               // Load 'this' (slot 0)
  OP_GET_PROPERTY "value"
  OP_RETURN
```

## Control Flow

### If-Else

```javascript
if (x > 10) {
    print("big");
} else {
    print("small");
}
```

**Bytecode**:
```
0000  OP_GET_GLOBAL x
0002  OP_CONSTANT 10
0004  OP_GREATER
0005  OP_JUMP_IF_FALSE → 0012
0008  OP_POP
0009  (print "big")
0011  OP_JUMP → 0015
0012  OP_POP
0013  (print "small")
0015  ...
```

### Loops

**While Loop**:
```javascript
while (condition) {
    body();
}
```

**Bytecode**:
```
0000  (condition)
0005  OP_JUMP_IF_FALSE → 0012
0008  OP_POP
0009  (body)
0011  OP_LOOP → 0000
0012  OP_POP
```

**For-Of Loop**:
```javascript
for (let item of array) {
    print(item);
}
```

**Bytecode**:
```
0000  OP_GET_GLOBAL array
0002  OP_CONSTANT 0          // index = 0
0004  OP_GET_LOCAL 1         // index
0006  OP_GET_LOCAL 0         // array
0008  OP_GET_PROPERTY "length"
0010  OP_LESS
0011  OP_JUMP_IF_FALSE → 0025
0014  OP_POP
0015  OP_GET_LOCAL 0         // array[index]
0017  OP_GET_LOCAL 1
0019  OP_GET_INDEX
0020  (store in 'item')
0022  (body)
0024  (increment index)
0025  OP_LOOP → 0004
0027  ...
```

## Optimization Opportunities

### Current

- [x] Direct local variable access (no hash lookup)
- [x] Constant pool (no duplicate constants)
- [x] Upvalue caching (no duplicate upvalues)
- [x] Short-circuit evaluation (&&, ||)

### Future

- [ ] Constant folding (2 + 3 → 5 at compile time)
- [ ] Dead code elimination
- [ ] Inline caching for property access
- [ ] Type specialization for hot paths
- [ ] Register allocation
- [ ] JIT compilation to native code

## Memory Management

Fuji relies on Go's garbage collector:

- **Values**: Allocated on Go heap
- **Stack**: Pre-allocated, reused across calls
- **Closures**: Upvalues form linked lists for GC
- **Strings**: Interned in constant pool

No manual memory management needed!

## Error Reporting

### Compile-time

```
[Line 5, Col 10] Error at 'x': Expected ';' after statement
```

Tracked during:
- Lexing: Character position → token
- Parsing: Token → error message
- Compilation: AST node → bytecode location

### Runtime

```
Runtime error: Undefined variable 'foo'
[line 12] in bar()
[line 8] in baz()
[line 3] in script
```

Stack trace from call frames with line numbers from bytecode.

## Performance Tips

### Fast

```javascript
// Local variables (stack access)
func fast() {
    let x = 10;
    return x + 5;
}

// Avoid property lookups in loops
let x = obj.value;
for (let i = 0; i < 1000; i += 1) {
    x += 1;
}
```

### Slow

```javascript
// Global variables (hash lookup)
globalX = 10;
return globalX + 5;

// Property access in tight loop
for (let i = 0; i < 1000; i += 1) {
    obj.value += 1;  // Hash lookup every iteration
}
```

## Benchmarks

Typical performance (relative to native Go):

- Arithmetic: 15x slower
- Function calls: 20x slower
- Property access: 25x slower
- Array access: 18x slower

Still fast enough for:
- Scripting
- Configuration
- Prototyping
- Game logic
- Data processing (small datasets)

## Extending the Compiler

### Adding a Native Function

```go
// In vm_helpers.go
func nativeMyFunc(args []Value) (Value, error) {
    // Implementation
    return result, nil
}

// In defineNatives()
vm.defineNative("myFunc", nativeMyFunc)
```

### Adding an Operator

1. Add token type in `token.go`
2. Update lexer in `lexer.go`
3. Add case in parser's operator methods
4. Add OP_CODE in `chunk.go`
5. Emit in compiler's binary expr
6. Execute in VM's **`execStep()`** loop (see §4 Execution)

### Adding a Statement Type

1. Define AST node in `ast.go`
2. Add parser method in `parser.go`
3. Add compiler method in `compiler.go`
4. Handle in VM if needed

## Summary

The Fuji compiler is:
- **Simple**: ~3,500 lines of readable Go
- **Fast**: Single-pass compilation
- **Complete**: Full language implementation
- **Extensible**: Easy to add features
- **Educational**: Great for learning compilers

Perfect for understanding how programming languages work!
