package vm

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/fuji/compiler/internal/bytecode"
	"github.com/fuji/compiler/internal/rt"
)

// stackOverflowPanic is recovered in (*VM).Run so the operand stack never overruns silently.
type stackOverflowPanic struct{}

func (vm *VM) readByte() byte {
	fr := &vm.frames[vm.frameCount-1]
	b := fr.closure.Function.Chunk.Code[fr.ip]
	fr.ip++
	return b
}

func (vm *VM) readShort() uint16 {
	fr := &vm.frames[vm.frameCount-1]
	h := uint16(fr.closure.Function.Chunk.Code[fr.ip])
	l := uint16(fr.closure.Function.Chunk.Code[fr.ip+1])
	fr.ip += 2
	return (h << 8) | l
}

func (vm *VM) readConstant() rt.Value {
	return vm.frames[vm.frameCount-1].closure.Function.Chunk.Constants[vm.readByte()]
}

func (vm *VM) push(v rt.Value) {
	if vm.stackTop >= len(vm.stack) {
		vm.runtimeError("Stack overflow (operand stack)")
		panic(stackOverflowPanic{})
	}
	vm.stack[vm.stackTop] = v
	vm.stackTop++
}

func (vm *VM) pop() rt.Value {
	vm.stackTop--
	return vm.stack[vm.stackTop]
}

func (vm *VM) peek(dist int) rt.Value {
	return vm.stack[vm.stackTop-1-dist]
}

func stackAddr(vm *VM, slot int) uintptr {
	return uintptr(unsafe.Pointer(&vm.stack[slot]))
}

func (vm *VM) captureUpvalue(local int) *rt.Upvalue {
	var prev *rt.Upvalue
	uv := vm.openUpvalues
	for uv != nil && stackAddr(vm, local) < uintptr(unsafe.Pointer(uv.Location)) {
		prev = uv
		uv = uv.Next
	}
	if uv != nil && uv.Location == &vm.stack[local] {
		return uv
	}
	created := &rt.Upvalue{
		Location: &vm.stack[local],
		Next:     uv,
	}
	if prev == nil {
		vm.openUpvalues = created
	} else {
		prev.Next = created
	}
	return created
}

func (vm *VM) closeUpvalues(last int) {
	if last < 0 {
		return
	}
	lastAddr := stackAddr(vm, last)
	for vm.openUpvalues != nil && uintptr(unsafe.Pointer(vm.openUpvalues.Location)) >= lastAddr {
		uv := vm.openUpvalues
		uv.Closed = *uv.Location
		uv.Location = &uv.Closed
		vm.openUpvalues = uv.Next
	}
}

func (vm *VM) binaryNum(op func(a, b float64) rt.Value) bool {
	if rt.KindOf(vm.peek(0)) != rt.ValNumber || rt.KindOf(vm.peek(1)) != rt.ValNumber {
		vm.runtimeError("Operands must be numbers")
		return false
	}
	b := vm.pop().(float64)
	a := vm.pop().(float64)
	vm.push(op(a, b))
	return true
}

func (vm *VM) runtimeError(format string, args ...interface{}) {
	w := ErrOut
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, "Runtime error: "+format+"\n", args...)
	for i := vm.frameCount - 1; i >= 0; i-- {
		fn := vm.frames[i].closure.Function
		ip := vm.frames[i].ip - 1
		w := ErrOut
		if w == nil {
			w = os.Stderr
		}
		if ip >= 0 && ip < len(fn.Chunk.Lines) {
			fmt.Fprintf(w, "[line %d] in ", fn.Chunk.Lines[ip])
		} else {
			fmt.Fprintf(w, "[line ?] in ")
		}
		if fn.Name == "" {
			fmt.Fprintln(w, "script")
		} else {
			fmt.Fprintf(w, "%s()\n", fn.Name)
		}
	}
}

func (vm *VM) call(cl *rt.Closure, argCount int) bool {
	if argCount != cl.Function.Arity {
		vm.runtimeError("Expected %d arguments but got %d", cl.Function.Arity, argCount)
		return false
	}
	if vm.frameCount == framesMax {
		vm.runtimeError("Stack overflow")
		return false
	}
	fr := &vm.frames[vm.frameCount]
	vm.frameCount++
	fr.closure = cl
	fr.ip = 0
	slots := vm.stackTop - argCount - 1
	if cl.Function.Method {
		slots = vm.stackTop - argCount - 2
	}
	fr.slots = slots
	return true
}

func (vm *VM) callValue(callee rt.Value, argCount int) bool {
	switch fn := callee.(type) {
	case *rt.Closure:
		return vm.call(fn, argCount)
	case rt.Native:
		var args []rt.Value
		if argCount <= len(vm.nativeArgBuf) {
			args = vm.nativeArgBuf[:argCount]
		} else {
			args = make([]rt.Value, argCount)
		}
		for i := argCount - 1; i >= 0; i-- {
			args[i] = vm.pop()
		}
		vm.pop()
		res, err := fn(args)
		if err != nil {
			vm.runtimeError("%s", err.Error())
			return false
		}
		vm.push(res)
		return true
	default:
		vm.runtimeError("Can only call functions")
		return false
	}
}

func disasmInstr(ch *bytecode.Chunk, ip int) {
	if Debug {
		ch.DisassembleInstruction(ip)
	}
}
