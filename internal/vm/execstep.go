package vm

import (
	"fmt"
	"math"

	"github.com/fuji/compiler/internal/bytecode"
	"github.com/fuji/compiler/internal/rt"
)

const (
	execContinue = iota
	execHalt
	execError
)

func (vm *VM) execStep() int {
	vm.flushPendingCallbacks()
	if vm.frameCount == 0 {
		return execHalt
	}
	fr := &vm.frames[vm.frameCount-1]
	if Debug {
		fmt.Print("          ")
		for i := 0; i < vm.stackTop; i++ {
			fmt.Printf("[ %s ]", rt.String(vm.stack[i]))
		}
		fmt.Println()
		fr.closure.Function.Chunk.DisassembleInstruction(fr.ip)
	}
	op := bytecode.Op(vm.readByte())
	switch op {
	case bytecode.OP_CONSTANT:
		vm.push(vm.readConstant())
	case bytecode.OP_NULL:
		vm.push(nil)
	case bytecode.OP_TRUE:
		vm.push(true)
	case bytecode.OP_FALSE:
		vm.push(false)
	case bytecode.OP_POP:
		vm.pop()
	case bytecode.OP_DUP:
		vm.push(vm.peek(0))
	case bytecode.OP_DUP2:
		vm.push(vm.peek(1))
		vm.push(vm.peek(0))
	case bytecode.OP_GET_LOCAL:
		slot := vm.readByte()
		vm.push(vm.stack[fr.slots+int(slot)])
	case bytecode.OP_SET_LOCAL:
		slot := vm.readByte()
		vm.stack[fr.slots+int(slot)] = vm.peek(0)
	case bytecode.OP_GET_GLOBAL:
		name := vm.readConstant().(string)
		v, ok := vm.globals[name]
		if !ok {
			vm.runtimeError("Undefined variable '%s'", name)
			return execError
		}
		vm.push(v)
	case bytecode.OP_DEFINE_GLOBAL:
		name := vm.readConstant().(string)
		vm.globals[name] = vm.peek(0)
		vm.pop()
	case bytecode.OP_SET_GLOBAL:
		name := vm.readConstant().(string)
		if _, ok := vm.globals[name]; !ok {
			vm.runtimeError("Undefined variable '%s'", name)
			return execError
		}
		vm.globals[name] = vm.peek(0)
	case bytecode.OP_GET_UPVALUE:
		slot := vm.readByte()
		vm.push(*fr.closure.Upvalues[slot].Location)
	case bytecode.OP_SET_UPVALUE:
		slot := vm.readByte()
		*fr.closure.Upvalues[slot].Location = vm.peek(0)
	case bytecode.OP_GET_PROPERTY:
		name := vm.readConstant().(string)
		switch obj := vm.peek(0).(type) {
		case *rt.Object:
			v, ok := obj.Fields[name]
			if !ok {
				vm.runtimeError("Undefined property '%s'", name)
				return execError
			}
			vm.pop()
			vm.push(v)
		case *rt.Array:
			if name != "length" {
				vm.runtimeError("Undefined property '%s' on array", name)
				return execError
			}
			vm.pop()
			vm.push(float64(len(obj.Elements)))
		case string:
			if name != "length" {
				vm.runtimeError("Undefined property '%s' on string", name)
				return execError
			}
			vm.pop()
			vm.push(float64(len(obj)))
		default:
			vm.runtimeError("Only objects, arrays, and strings support property access")
			return execError
		}
	case bytecode.OP_SET_PROPERTY:
		if rt.KindOf(vm.peek(1)) != rt.ValObject {
			vm.runtimeError("Only objects have settable properties")
			return execError
		}
		obj := vm.peek(1).(*rt.Object)
		name := vm.readConstant().(string)
		val := vm.peek(0)
		obj.Fields[name] = val
		vm.pop()
		vm.pop()
		vm.push(val)
	case bytecode.OP_GET_INDEX:
		idx := vm.pop()
		obj := vm.pop()
		switch o := obj.(type) {
		case *rt.Array:
			i := int(idx.(float64))
			if i < 0 || i >= len(o.Elements) {
				vm.runtimeError("Array index out of bounds")
				return execError
			}
			vm.push(o.Elements[i])
		case *rt.Object:
			k := idx.(string)
			v, ok := o.Fields[k]
			if !ok {
				vm.push(nil)
			} else {
				vm.push(v)
			}
		case string:
			i := int(idx.(float64))
			if i < 0 || i >= len(o) {
				vm.runtimeError("String index out of bounds")
				return execError
			}
			vm.push(string(o[i]))
		default:
			vm.runtimeError("Can only index arrays, objects, and strings")
			return execError
		}
	case bytecode.OP_SET_INDEX:
		val := vm.pop()
		idx := vm.pop()
		obj := vm.pop()
		switch o := obj.(type) {
		case *rt.Array:
			i := int(idx.(float64))
			if i < 0 || i >= len(o.Elements) {
				vm.runtimeError("Array index out of bounds")
				return execError
			}
			o.Elements[i] = val
			vm.push(val)
		case *rt.Object:
			o.Fields[idx.(string)] = val
			vm.push(val)
		default:
			vm.runtimeError("Can only index-assign arrays and objects")
			return execError
		}
	case bytecode.OP_LEN:
		v := vm.pop()
		switch x := v.(type) {
		case *rt.Array:
			vm.push(float64(len(x.Elements)))
		case string:
			vm.push(float64(len(x)))
		default:
			vm.runtimeError("len opcode expects array or string")
			return execError
		}
	case bytecode.OP_EQUAL:
		b := vm.pop()
		a := vm.pop()
		vm.push(rt.Equal(a, b))
	case bytecode.OP_NOT_EQUAL:
		b := vm.pop()
		a := vm.pop()
		vm.push(!rt.Equal(a, b))
	case bytecode.OP_GREATER:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a > b }) {
			return execError
		}
	case bytecode.OP_GREATER_EQUAL:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a >= b }) {
			return execError
		}
	case bytecode.OP_LESS:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a < b }) {
			return execError
		}
	case bytecode.OP_LESS_EQUAL:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a <= b }) {
			return execError
		}
	case bytecode.OP_ADD:
		b := vm.peek(0)
		a := vm.peek(1)
		if rt.KindOf(a) == rt.ValString && rt.KindOf(b) == rt.ValString {
			vm.pop()
			vm.pop()
			vm.push(a.(string) + b.(string))
		} else if rt.KindOf(a) == rt.ValNumber && rt.KindOf(b) == rt.ValNumber {
			vm.pop()
			vm.pop()
			vm.push(a.(float64) + b.(float64))
		} else {
			vm.runtimeError("Operands must be two numbers or two strings")
			return execError
		}
	case bytecode.OP_SUBTRACT:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a - b }) {
			return execError
		}
	case bytecode.OP_MULTIPLY:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a * b }) {
			return execError
		}
	case bytecode.OP_DIVIDE:
		if !vm.binaryNum(func(a, b float64) rt.Value { return a / b }) {
			return execError
		}
	case bytecode.OP_MODULO:
		if !vm.binaryNum(func(a, b float64) rt.Value { return math.Mod(a, b) }) {
			return execError
		}
	case bytecode.OP_NOT:
		vm.push(!rt.IsTruthy(vm.pop()))
	case bytecode.OP_NEGATE:
		if rt.KindOf(vm.peek(0)) != rt.ValNumber {
			vm.runtimeError("Operand must be a number")
			return execError
		}
		vm.push(-vm.pop().(float64))
	case bytecode.OP_INCREMENT:
		if rt.KindOf(vm.peek(0)) != rt.ValNumber {
			vm.runtimeError("Operand must be a number")
			return execError
		}
		vm.push(vm.pop().(float64) + 1)
	case bytecode.OP_DECREMENT:
		if rt.KindOf(vm.peek(0)) != rt.ValNumber {
			vm.runtimeError("Operand must be a number")
			return execError
		}
		vm.push(vm.pop().(float64) - 1)
	case bytecode.OP_JUMP:
		fr.ip += int(vm.readShort())
	case bytecode.OP_JUMP_IF_FALSE:
		off := int(vm.readShort())
		if !rt.IsTruthy(vm.peek(0)) {
			fr.ip += off
		}
	case bytecode.OP_JUMP_IF_TRUE:
		off := int(vm.readShort())
		if rt.IsTruthy(vm.peek(0)) {
			fr.ip += off
		}
	case bytecode.OP_LOOP:
		fr.ip -= int(vm.readShort())
	case bytecode.OP_CALL:
		n := int(vm.readByte())
		if !vm.callValue(vm.peek(n), n) {
			return execError
		}
		fr = &vm.frames[vm.frameCount-1]
	case bytecode.OP_CLOSURE:
		fn := vm.readConstant().(*rt.Function)
		cl := rt.NewClosure(fn)
		vm.push(cl)
		for i := 0; i < cl.Function.NumUpvalues; i++ {
			isLocal := vm.readByte()
			index := vm.readByte()
			if isLocal == 1 {
				cl.Upvalues[i] = vm.captureUpvalue(fr.slots + int(index))
			} else {
				cl.Upvalues[i] = fr.closure.Upvalues[index]
			}
		}
	case bytecode.OP_CLOSE_UPVALUE:
		if vm.stackTop > 0 {
			vm.closeUpvalues(vm.stackTop - 1)
		}
		if vm.stackTop > 0 {
			vm.pop()
		}
	case bytecode.OP_RETURN:
		res := vm.pop()
		vm.closeUpvalues(fr.slots)
		vm.frameCount--
		if vm.frameCount == 0 {
			if vm.stackTop > 0 {
				vm.pop()
			}
			vm.stackTop = 0
			return execHalt
		}
		vm.stackTop = fr.slots
		vm.push(res)
		fr = &vm.frames[vm.frameCount-1]
	case bytecode.OP_BUILD_ARRAY:
		n := int(vm.readByte())
		arr := rt.NewArray()
		arr.Elements = make([]rt.Value, n)
		for i := n - 1; i >= 0; i-- {
			arr.Elements[i] = vm.pop()
		}
		vm.push(arr)
	case bytecode.OP_BUILD_OBJECT:
		n := int(vm.readByte())
		o := rt.NewObject()
		for i := 0; i < n; i++ {
			val := vm.pop()
			key := vm.pop().(string)
			o.Fields[key] = val
		}
		vm.push(o)
	case bytecode.OP_THIS:
		vm.push(vm.stack[fr.slots])
	default:
		vm.runtimeError("Unknown opcode %d", op)
		return execError
	}
	return execContinue
}
