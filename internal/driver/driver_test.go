package driver

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/fuji/compiler/internal/vm"
)

func TestInterpretCompoundAssign(t *testing.T) {
	ErrOut = io.Discard
	v := vm.New()
	if got := Interpret("let x = 17; x %= 5;", v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}

func TestInterpretSwitchBreak(t *testing.T) {
	ErrOut = io.Discard
	src := `
let day = 2;
switch (day) {
    case 1:
        break;
    case 2:
        break;
    default:
        break;
}
`
	v := vm.New()
	if got := Interpret(src, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}

func TestInterpretCompileError(t *testing.T) {
	ErrOut = io.Discard
	v := vm.New()
	if got := Interpret("let x = ;", v, false); got != CompileError {
		t.Fatalf("got %v want CompileError", got)
	}
}

func TestInterpretExtendedStdlib(t *testing.T) {
	ErrOut = io.Discard
	v := vm.New()
	src := `
randomSeed(42);
let a = randomInt(100);
randomSeed(42);
let b = randomInt(100);
let ok = (a == b) && (clamp(15, 0, 10) == 10) && (distance(0, 0, 3, 4) == 5);
let s = format("v={}", 7);
let parts = split("a,b", ",");
	let ok2 = (len(parts) == 2) && (indexOf("hi", "i") == 1);
`
	if got := Interpret(src, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}

func TestNoFileIOBlocksHostFiles(t *testing.T) {
	ErrOut = io.Discard
	v := vm.New()
	v.AllowFileIO = false
	if got := Interpret(`readFile("x");`, v, false); got != RuntimeError {
		t.Fatalf("expected RuntimeError, got %v", got)
	}
}

func TestSandboxRootAllowsWritesInsideRoot(t *testing.T) {
	ErrOut = io.Discard
	dir := t.TempDir()
	inner := filepath.Join(dir, "in.txt")
	pq := strconv.Quote(inner)
	v := vm.New()
	v.SandboxRoot = dir
	src := fmt.Sprintf(`writeFile(%s, "ok"); assert(readFile(%s) == "ok", "read");`, pq, pq)
	if got := Interpret(src, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}

func TestSandboxRootBlocksPathOutsideRoot(t *testing.T) {
	ErrOut = io.Discard
	dir := t.TempDir()
	outside := filepath.Join(dir, "..", "fuji_sandbox_escape_test.txt")
	pq := strconv.Quote(outside)
	v := vm.New()
	v.SandboxRoot = dir
	if got := Interpret(fmt.Sprintf(`writeFile(%s, "x");`, pq), v, false); got != RuntimeError {
		t.Fatalf("expected RuntimeError for path outside sandbox, got %v", got)
	}
}

func TestRunFilePassesSandboxRoot(t *testing.T) {
	ErrOut = io.Discard
	dir := t.TempDir()
	script := filepath.Join(dir, "s.fuji")
	inner := filepath.Join(dir, "in.txt")
	outside := filepath.Join(dir, "..", "fuji_runfile_sandbox.txt")

	if err := os.WriteFile(script, []byte(fmt.Sprintf(`writeFile(%s, "hi");`, strconv.Quote(inner))), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := RunFile(script, RunOptions{AllowFileIO: true, SandboxRoot: dir}); got != OK {
		t.Fatalf("write inside sandbox: got %v", got)
	}

	if err := os.WriteFile(script, []byte(fmt.Sprintf(`writeFile(%s, "x");`, strconv.Quote(outside))), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := RunFile(script, RunOptions{AllowFileIO: true, SandboxRoot: dir}); got != RuntimeError {
		t.Fatalf("write outside sandbox: got %v want RuntimeError", got)
	}
}

func TestCompileShortCircuitLiterals(t *testing.T) {
	ErrOut = io.Discard
	v := vm.New()
	if got := Interpret(`let a = false && (1 / 0); assert(a == false, "and short");`, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
	v = vm.New()
	if got := Interpret(`let b = true || (1 / 0); assert(b == true, "or short");`, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}

func TestInterpretBacklogNatives(t *testing.T) {
	ErrOut = io.Discard
	dir := t.TempDir()
	p := filepath.Join(dir, "t.txt")
	pq := strconv.Quote(p)
	v := vm.New()
	src := fmt.Sprintf(`
let doubled = [1, 2, 3].map(func(x) { return x * 2; });
let ok1 = (len(doubled) == 3) && (doubled[2] == 6);
let zipped = array_map([10, 20], func(x, i) { return x + i; });
let ok2 = (zipped[0] == 10) && (zipped[1] == 21);
let r = [1, 2, 3].reduce(func(a, x) { return a + x; }, 0);
let o = parseJSON("{\"a\":1}");
let j = stringifyJSON(o);
let hits = 0;
setTimeout(func() { hits = hits + 1; }, 0);
sleep(50);
assert(ok1 && ok2 && (r == 6) && (j == "{\"a\":1}") && (hits == 1), "hof json timer");
writeFile(%s, "xy");
assert(readFile(%s) == "xy", "readfile");
assert(fileExists(%s), "exists");
`, pq, pq, pq)
	if got := Interpret(src, v, false); got != OK {
		t.Fatalf("got %v", got)
	}
}
