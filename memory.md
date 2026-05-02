Compiler Engineer Briefing: Fuji Performance & Memory Optimization Roadmap

**Nav:** High-level layout and pipeline → **[`ARCHITECTURE.md`](ARCHITECTURE.md)**. Opcode-level VM/compiler behavior → **[`INTERNALS.md`](INTERNALS.md)**. This **`memory.md`** file is the **roadmap** for speed, allocations, correctness audits, tooling, and security hardening (some code sketches are illustrative—verify against `internal/vm`, `internal/rt`, and `internal/codegen` before implementing).

---

Executive Summary for the Programming Team
We have a working, production-ready compiler (Fuji) that evolved from a clean educational implementation (Kuji). Now it's time to make it fast, memory-efficient, and bulletproof. This document outlines concrete improvements across memory management, performance, correctness, and developer experience.

Current State Assessment
✅ What's Working Well

Clean bytecode VM architecture
Proper closure implementation with upvalues
Split execution model (execStep) enables nested calls
Good standard library coverage
Solid module organization

⚠️ What Needs Work

Memory: No pooling, lots of allocations per opcode
Performance: 15-20x slower than native Go (can be 5-10x)
Correctness: Edge cases in type coercion, error paths
Debugging: Limited tooling beyond --debug
Security: File I/O unrestricted, no sandbox


PART 1: Memory Management Overhaul
Problem: Death by a Thousand Allocations
Current bottleneck (from profiling typical Fuji code):
go// Every operation allocates!
func (vm *VM) execStep() execResult {
    switch opcode {
    case OP_ADD:
        b := vm.pop()    // Interface allocation
        a := vm.pop()    // Interface allocation
        result := a + b  // Boxing to interface{}
        vm.push(result)  // Another allocation
    }
}
Impact: Simple loop for (let i = 0; i < 10000; i += 1) triggers 40,000+ allocations.

Solution 1: Value Representation Change
Current (Naive)
go// internal/rt/value.go
type Value interface{}  // Every value boxes to interface{}

// Problems:
// - Interface conversion on every operation
// - GC pressure from short-lived boxes
// - No way to stack-allocate primitives
Proposed: Tagged Union (NaN-boxing)
go// internal/rt/value.go
type Value uint64

const (
    TAG_NUMBER  = 0x0000  // IEEE 754 double
    TAG_NULL    = 0x7FF8
    TAG_TRUE    = 0x7FF9
    TAG_FALSE   = 0x7FFA
    TAG_POINTER = 0x7FFB  // Heap pointer for strings/objects
)

// Encoding:
// Numbers: use raw IEEE 754 bits (no tag needed)
// Others: use NaN space for tags + payload

func MakeNumber(f float64) Value {
    return Value(math.Float64bits(f))
}

func MakeBool(b bool) Value {
    if b { return Value(TAG_TRUE << 48) }
    return Value(TAG_FALSE << 48)
}

func (v Value) IsNumber() bool {
    return (v >> 48) != TAG_NULL && (v >> 48) < TAG_NULL
}

func (v Value) AsNumber() float64 {
    return math.Float64frombits(uint64(v))
}
Benefits:

Values fit in registers (no heap allocation)
Fast type checking (bit masking vs type switch)
Cache-friendly (8 bytes vs 16 bytes per value)

Tradeoff:

More complex code
Strings/objects still need pointers
Platform-specific (assumes 64-bit, IEEE 754)

When to do this: After basic optimizations, when profiling shows value boxing is the bottleneck.

Solution 2: Stack Pre-allocation
Current Problem
gotype VM struct {
    stack    []Value  // Grows dynamically
    stackTop int
}

func (vm *VM) push(v Value) {
    vm.stack = append(vm.stack, v)  // May reallocate!
}
Fixed Version
gotype VM struct {
    stack    [STACK_MAX]Value  // Fixed array
    stackTop int
}

const STACK_MAX = 256 * 64  // 256 frames × 64 slots

func (vm *VM) push(v Value) {
    if vm.stackTop >= STACK_MAX {
        panic("stack overflow")
    }
    vm.stack[vm.stackTop] = v
    vm.stackTop++
}
Impact: Eliminates all stack growth allocations.

Solution 3: Object Pooling
Current Problem
go// Every array/object allocation hits the heap
arr := &rt.Array{Elements: make([]Value, 0, 8)}
Object Pool Pattern
go// internal/vm/pools.go
var arrayPool = sync.Pool{
    New: func() interface{} {
        return &rt.Array{
            Elements: make([]Value, 0, 8),
        }
    },
}

func (vm *VM) newArray() *rt.Array {
    arr := arrayPool.Get().(*rt.Array)
    arr.Elements = arr.Elements[:0]  // Reset
    return arr
}

func (vm *VM) freeArray(arr *rt.Array) {
    if cap(arr.Elements) <= 64 {  // Don't pool huge arrays
        arrayPool.Put(arr)
    }
}
Apply to:

Arrays
Objects (map pooling)
Closures
String builders

Careful: Need proper GC integration (don't pool if still referenced).

Solution 4: String Interning
Current Problem
go// Every string literal creates a new Go string
vm.globals["myVariable"] = "hello"
vm.globals["myVariable"] = "hello"  // Different allocation!
Interning Table
gotype VM struct {
    strings map[string]string  // Canonical strings
}

func (vm *VM) intern(s string) string {
    if canonical, ok := vm.strings[s]; ok {
        return canonical
    }
    vm.strings[s] = s
    return s
}

// In codegen
func (c *Compiler) identifierConstant(name string) byte {
    interned := vm.intern(name)  // Share memory
    return c.makeConstant(interned)
}
Impact: Identifier comparisons become pointer equality checks.

PART 2: Performance Optimizations
Optimization 1: Constant Folding
Current
javascriptlet x = 2 + 3;  // Compiles to: OP_CONSTANT 2, OP_CONSTANT 3, OP_ADD
With Constant Folding
go// internal/codegen/compiler.go
func (c *Compiler) compileBinaryExpr(expr BinaryExpr) {
    // Check if both operands are literals
    leftLit, leftOk := expr.Left.(LiteralExpr)
    rightLit, rightOk := expr.Right.(LiteralExpr)
    
    if leftOk && rightOk {
        // Fold at compile time!
        result := evaluateConstant(leftLit, expr.Operator, rightLit)
        c.emitConstant(result)
        return
    }
    
    // Normal path
    c.compileExpr(expr.Left)
    c.compileExpr(expr.Right)
    c.emitByte(opForBinary(expr.Operator))
}
Impact: Eliminates runtime computation for constant expressions.

Optimization 2: Inline Caching for Property Access
Current Problem
javascriptfor (let i = 0; i < 1000; i++) {
    obj.property;  // Hash lookup EVERY iteration
}
Inline Cache Pattern
gotype PropertyCache struct {
    key      string
    offset   int     // Last known field offset
    hitCount int
}

// In VM
case OP_GET_PROPERTY_CACHED:
    cacheIdx := vm.readByte()
    cache := &vm.propertyCaches[cacheIdx]
    
    obj := vm.peek(0).(*rt.Object)
    
    // Fast path: cache hit
    if cache.hitCount > 0 && obj.Fields[cache.offset].Key == cache.key {
        vm.pop()
        vm.push(obj.Fields[cache.offset].Value)
        cache.hitCount++
        break
    }
    
    // Slow path: lookup + update cache
    for i, field := range obj.Fields {
        if field.Key == cache.key {
            cache.offset = i
            cache.hitCount = 1
            vm.pop()
            vm.push(field.Value)
            break
        }
    }
Impact: Hot property accesses become array indexing instead of map lookup.

Optimization 3: Peephole Optimization
Pattern Recognition in Bytecode
go// internal/codegen/optimizer.go
func (c *Compiler) optimizeChunk() {
    code := c.function.Chunk.Code
    
    for i := 0; i < len(code)-2; i++ {
        // Pattern: CONSTANT x, POP → nothing
        if code[i] == OP_CONSTANT && code[i+2] == OP_POP {
            // Remove both instructions
            code = append(code[:i], code[i+3:]...)
            i--
            continue
        }
        
        // Pattern: GET_LOCAL x, SET_LOCAL x → DUP
        if code[i] == OP_GET_LOCAL && code[i+2] == OP_SET_LOCAL {
            if code[i+1] == code[i+3] {  // Same slot
                code[i] = OP_DUP
                code = append(code[:i+1], code[i+4:]...)
            }
        }
    }
}
Common patterns to optimize:

Load-store to same location → DUP
Constant followed by POP → eliminate
Jump to next instruction → eliminate
Double negation → eliminate


Optimization 4: Register Allocation (Advanced)
Current: Stack Machine
OP_CONSTANT 10
OP_CONSTANT 20
OP_ADD
OP_SET_LOCAL 0
With Register VM
OP_LOAD_CONST R0, 10
OP_LOAD_CONST R1, 20
OP_ADD R0, R0, R1
Benefit: Fewer stack manipulations, better CPU cache usage.
Tradeoff: Much more complex codegen (needs liveness analysis, register allocation algorithm).
Recommendation: Don't do this yet. Stack machine is fine for scripting. Only consider if you need 10x+ speedup.

PART 3: Correctness & Robustness
Issue 1: Type Coercion Edge Cases
Current Bugs (Likely)
javascript"5" + 3      // Should be "53" or 8?
true + 1     // Should be 2 or error?
null == 0    // Should be false or true?
Proper Type Coercion Rules
go// internal/vm/coerce.go
func coerceToNumber(v Value) (float64, error) {
    switch val := v.(type) {
    case float64:
        return val, nil
    case string:
        f, err := strconv.ParseFloat(val, 64)
        if err != nil {
            return 0, fmt.Errorf("cannot convert '%s' to number", val)
        }
        return f, nil
    case bool:
        if val { return 1, nil }
        return 0, nil
    case nil:
        return 0, nil
    default:
        return 0, fmt.Errorf("cannot convert %T to number", v)
    }
}

// Use consistently in all arithmetic ops
case OP_ADD:
    right := vm.pop()
    left := vm.pop()
    
    // String concatenation takes precedence
    if isString(left) || isString(right) {
        vm.push(toString(left) + toString(right))
        break
    }
    
    // Otherwise numeric addition
    l, err := coerceToNumber(left)
    if err != nil { return vm.runtimeError(err) }
    r, err := coerceToNumber(right)
    if err != nil { return vm.runtimeError(err) }
    
    vm.push(l + r)
Test thoroughly:
javascript// Add to test suite
assert("5" + 3 == "53")
assert(5 + "3" == "53")
assert(true + 1 == 2)
assert(false + 1 == 1)
assert(null + 1 == 1)

Issue 2: Stack Overflow Detection
Current: Implicit Panic
javascriptfunc recursive() {
    recursive();  // Eventually crashes Go runtime
}
Proper Detection
goconst MAX_FRAMES = 256

func (vm *VM) call(closure *rt.Closure, argCount int) error {
    if vm.frameCount >= MAX_FRAMES {
        return vm.runtimeError("Stack overflow (max %d frames)", MAX_FRAMES)
    }
    // ... rest of call logic
}

Issue 3: Memory Leak Detection
Upvalue Leak Pattern
go// This can leak if upvalues aren't closed properly
func makeCounter() {
    let huge = [1000000 elements];  // Large array
    return func() {
        // If we capture 'huge' but never use it...
        return 42;
    };
}
Debug Tool
go// internal/vm/debug.go
func (vm *VM) DumpUpvalues() {
    open := 0
    closed := 0
    
    for upval := vm.openUpvalues; upval != nil; upval = upval.Next {
        if upval.Closed == nil {
            open++
        } else {
            closed++
        }
    }
    
    fmt.Printf("Upvalues: %d open, %d closed\n", open, closed)
}
Add to REPL:
javascriptfuji> :gc       // Force GC and show stats
fuji> :upvalues // Show upvalue state
fuji> :stack    // Show stack contents

PART 4: Developer Experience
Tool 1: Profiler Integration
go// internal/vm/profiler.go
type Profiler struct {
    samples map[string]int64  // function -> time spent (ns)
    enabled bool
}

func (vm *VM) profiledCall(closure *rt.Closure, argCount int) error {
    if !vm.profiler.enabled {
        return vm.call(closure, argCount)
    }
    
    start := time.Now()
    err := vm.call(closure, argCount)
    elapsed := time.Since(start)
    
    funcName := closure.Function.Name
    if funcName == "" {
        funcName = "<anonymous>"
    }
    
    vm.profiler.samples[funcName] += elapsed.Nanoseconds()
    return err
}

// CLI flag: fuji --profile script.fuji
// Outputs:
// Function          Time      %
// fibonacci         850ms    85%
// helper            120ms    12%
// <script>           30ms     3%

Tool 2: Memory Profiler
gotype MemoryStats struct {
    allocations   int64
    bytesAllocated int64
    gcRuns        int64
}

func (vm *VM) TrackAllocation(size int) {
    vm.memStats.allocations++
    vm.memStats.bytesAllocated += int64(size)
}

// In array creation:
func (vm *VM) newArray(capacity int) *rt.Array {
    size := int(unsafe.Sizeof(rt.Array{})) + capacity*8
    vm.TrackAllocation(size)
    return &rt.Array{Elements: make([]Value, 0, capacity)}
}
Output:
Memory Report:
  Allocations: 15,432
  Total bytes: 2.4 MB
  GC runs:     12
  Peak stack:  45 values

Tool 3: Bytecode Optimizer Visualizer
go// Show before/after optimization
fuji --optimize --show-opt script.fuji

Before optimization (25 instructions):
  0000  OP_CONSTANT   0  (10)
  0002  OP_CONSTANT   1  (20)
  0004  OP_ADD
  0005  OP_POP              ← Dead code
  0006  OP_CONSTANT   2  (5)
  ...

After optimization (18 instructions):
  0000  OP_CONSTANT   0  (30)   ← Folded 10+20
  0002  OP_CONSTANT   1  (5)
  ...

Removed: 7 instructions (28% reduction)

PART 5: Security Hardening

**Shipped (minimal):** `*vm.VM` exposes **`AllowFileIO`** (default `true` in `vm.New`). When `false`, **`readFile` / `writeFile` / `appendFile` / `fileExists` / `deleteFile`** return an error from the native (runtime error in the VM). CLI: **`fuji --no-file-io script.fuji`** sets **`RunOptions.AllowFileIO = false`** for **`driver.RunFile`**. When **`AllowFileIO`** is true, optional **`SandboxRoot`** (CLI **`fuji --sandbox-dir=DIR`**) rejects paths that resolve outside **`DIR`**. **`--no-file-io`** and **`--sandbox-dir`** cannot be combined. JSON / `trace` / `wait` are unaffected.

Issue: Unrestricted File Access
Current Danger
javascript// Any Fuji script can do:
read_file("/etc/shadow")
write_file("/tmp/malicious", evil_code)
Solution: Capability-Based Security
go// internal/vm/capabilities.go
type Capabilities struct {
    AllowFileRead   bool
    AllowFileWrite  bool
    AllowedPaths    []string
    AllowNetwork    bool
    AllowExec       bool
}

func (vm *VM) SetCapabilities(caps Capabilities) {
    vm.capabilities = caps
}

// In file I/O natives:
func nativeReadFile(vm *VM) rt.Native {
    return func(args []Value) (Value, error) {
        path := args[0].(string)
        
        // Check capability
        if !vm.capabilities.AllowFileRead {
            return nil, fmt.Errorf("file read not permitted")
        }
        
        // Check path whitelist
        if !vm.isPathAllowed(path) {
            return nil, fmt.Errorf("path not in allowed list")
        }
        
        // Proceed...
    }
}
CLI Usage:
bash# Sandboxed mode
fuji --sandbox script.fuji

# Allow only specific paths
fuji --allow-read=/tmp --allow-write=/tmp/output script.fuji

# Full trust
fuji --trust script.fuji

PART 6: Implementation Priority

### Shipped in this repo (Phase 1 starter set)

These items from the Phase 1 list are **already implemented or partially covered**:

- **Operand stack bounds** — `push` checks capacity and stops with a clear runtime error (recovered in `(*VM).Run`); operand slots are preallocated (`make([]rt.Value, stackMax)`), same idea as fixed stack arrays in the roadmap.
- **Constant pool dedup** — `bytecode.Chunk.AddConstant` merges identical constants (including strings), so repeated identifiers/literals share pool entries.
- **Constant folding** — `internal/codegen/fold.go`: numeric `+ - * / %`, comparisons on literals, string `+` string, and unary `-` on numeric literals.
- **CPU profiling** — `fuji --profile script.fuji` writes **`cpu.prof`** in the current directory (Go `runtime/pprof`); use `go tool pprof cpu.prof`.
- **Heap profiling** — `fuji --memprofile script.fuji` runs the script then writes **`mem.prof`** (`runtime.GC` + `pprof.WriteHeapProfile`); use `go tool pprof mem.prof`.
- **Benchmark hook** — `go test ./internal/driver/... -bench=BenchmarkInterpretFib20 -benchmem` for a Fibonacci compile+run loop.

Still open from Phase 1: richer coercion tests/spec, opcode-level profiler, REPL `:stack` helpers, etc.

Phase 1: Low-Hanging Fruit (1 week) — remaining / stretch

- Pre-allocate stack — **done** (see above); further wins need value representation / pooling (Phase 2–3).
- String interning — **partial** via constant pool dedup; cross-chunk / runtime interning not done.
- Add type coercion tests + fix bugs — **not done** (define Fuji rules, then test).
- Stack overflow detection — **operand stack done**; frame limit was already enforced (`framesMax`).
- Basic profiling — **CPU trace done**; **heap snapshot (`mem.prof`) done** via **`fuji --memprofile`**; function-level samples not done.

Expected impact: modest until Phase 2; measure with `-bench` and `cpu.prof`.

Phase 2: Medium Optimizations (2-3 weeks)

- **Constant folding (extended)** — `false && expr` and `true || expr` now fold at compile time (no right-hand side emitted); numeric/string/unary folds remain in `internal/codegen/fold.go`.
- **Peephole pass** — `(*bytecode.Chunk).PeepholeOptimize()` removes `CONSTANT`+`POP` and `NULL`/`TRUE`/`FALSE`+`POP`, rewrites `JUMP` / `JUMP_IF_*` / `LOOP` offsets; runs recursively on nested `*Function` constants after every successful compile (`internal/bytecode/peephole.go`).
- Object pooling for arrays/objects — not done
- Inline caching for properties — not done
- Memory profiler — **heap snapshot** via `fuji --memprofile` → `mem.prof`; continuous allocation tracing not done

### Phase 2 — LSP integration (Week 3–4)

Shipped in **`cmd/fuji-lsp`** and **`internal/lsp`**:

- **Build language server** — stdio JSON-RPC (`go.lsp.dev/jsonrpc2`, `go.lsp.dev/protocol`); entrypoint **`fuji-lsp`**.
- **Diagnostics** — **`textDocument/didOpen`** / **`didChange`** (full sync) re-lex and re-parse; lexer **`ERROR`** tokens and parser messages become **`textDocument/publishDiagnostics`** (when a client is connected).
- **Completion** — **`textDocument/completion`** returns sorted Fuji **keywords** plus **locals** indexed from **`let`**, **`function`**, and **`for`-`of`** bindings in the open file.

Also implemented: **hover**, **go-to-definition**, **document symbols** (outline). Regression coverage: **`go test ./internal/lsp/...`**.

Expected impact: incremental until pooling / caching land; measure with benchmarks and `cpu.prof`.

Phase 3: Advanced (1-2 months)

✅ NaN-boxing value representation
✅ Full inline caching
✅ Loop unrolling optimization
✅ JIT compilation (hot path only)
✅ Capability-based security

Expected impact: 10-15x speedup, production-ready

Phase 4: Production Hardening (ongoing)

✅ Comprehensive test suite (1000+ tests)
✅ Fuzzing for parser/VM
✅ Benchmark suite
✅ Documentation for all stdlib
✅ LSP server for IDE integration


Immediate Action Items
For You (Compiler Engineer)
Week 1: Profiling Baseline
bash# 1. Add profiling to VM
# 2. Create benchmark suite
# 3. Profile current performance
go test -bench=. -cpuprofile=cpu.prof
go tool pprof cpu.prof
Week 2: Quick Wins
go// Fix these in order:
1. Stack pre-allocation (vm.go)
2. String interning (compiler.go)
3. Type coercion (execstep.go)
4. Stack overflow (vm.go)
Week 3: Measure Impact
bash# Re-run benchmarks
# Compare before/after
# Document improvements

For the Team (Stakeholders)
Decision Points
1. Performance Target

 Educational (current 15-20x slowdown is OK)
 Production scripting (need 5-10x)
 High-performance (need JIT, 2-5x)

2. Memory Budget

 Unlimited (current approach)
 Limited (need pooling + NaN-boxing)
 Embedded (need careful allocation)

3. Security Model

 Trusted scripts only (current)
 Sandboxed (need capabilities)
 Multi-tenant (need full isolation)


Measuring Success
Benchmarks to Track
go// internal/vm/benchmark_test.go
func BenchmarkFibonacci(b *testing.B) {
    source := `
        func fib(n) {
            if (n <= 1) return n;
            return fib(n-1) + fib(n-2);
        }
        fib(20);
    `
    
    for i := 0; i < b.N; i++ {
        driver.Interpret(source, driver.CompileOptions{})
    }
}

func BenchmarkArrayOps(b *testing.B) { /* ... */ }
func BenchmarkObjectAccess(b *testing.B) { /* ... */ }
func BenchmarkClosures(b *testing.B) { /* ... */ }
Target metrics (vs current):

Fibonacci: 5x faster
Array ops: 3x faster
Object access: 10x faster (with inline caching)
Memory: 50% reduction


The Bottom Line
Current State

✅ Working correctly
⚠️ Allocates too much
⚠️ 15-20x slower than native
⚠️ No security model
⚠️ Limited tooling

After Phase 1 (1 week)

✅ Working correctly
✅ 3x faster
✅ Stack overflow protection
✅ Basic profiling
⚠️ Still insecure

After Phase 2 (1 month)

✅ Working correctly
✅ 5-7x faster
✅ 50% less memory
✅ Good tooling
⚠️ Still insecure

After Phase 3 (3 months)

✅ Production-ready
✅ 10-15x faster
✅ Minimal allocations
✅ Sandboxing support
✅ Great developer experience


Start with Phase 1. Measure everything. Don't optimize blindly.
Need help with any specific optimization? Let me know! 🚀