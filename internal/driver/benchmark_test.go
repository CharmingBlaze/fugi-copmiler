package driver

import (
	"io"
	"testing"

	"github.com/fuji/compiler/internal/vm"
)

func BenchmarkInterpretFib20(b *testing.B) {
	ErrOut = io.Discard
	src := `
func fib(n) {
	if (n <= 1) return n;
	return fib(n - 1) + fib(n - 2);
}
fib(20);
`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := vm.New()
		if Interpret(src, v, false) != OK {
			b.Fatal("runtime error")
		}
	}
}
