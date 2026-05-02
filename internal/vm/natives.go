package vm

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/fuji/compiler/internal/rt"
)

func (vm *VM) defineNatives() {
	vm.define("print", nativePrint)
	vm.define("type", nativeType)
	vm.define("number", nativeNumber)
	vm.define("string", nativeString)
	vm.define("abs", nativeAbs)
	vm.define("sqrt", nativeSqrt)
	vm.define("len", nativeLen)
	vm.define("keys", nativeKeys)
	vm.define("__fujiForOfElem", nativeForOfElem)
	vm.define("time", nativeTime)
	vm.define("sleep", nativeSleep)
	vm.define("push", nativePush)
	vm.define("pop", nativePop)
	vm.registerExtendedStdlib()
}

func (vm *VM) define(name string, fn rt.Native) {
	vm.globals[name] = fn
}

func nativePrint(args []rt.Value) (rt.Value, error) {
	for i, a := range args {
		if i > 0 {
			fmt.Print(" ")
		}
		fmt.Print(rt.String(a))
	}
	fmt.Println()
	return nil, nil
}

func nativeType(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("type() takes exactly 1 argument")
	}
	return rt.TypeName(args[0]), nil
}

func nativeNumber(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("number() takes exactly 1 argument")
	}
	switch v := args[0].(type) {
	case float64:
		return v, nil
	case string:
		var n float64
		_, err := fmt.Sscanf(v, "%f", &n)
		if err != nil {
			return 0.0, nil
		}
		return n, nil
	case bool:
		if v {
			return 1.0, nil
		}
		return 0.0, nil
	default:
		return 0.0, nil
	}
}

func nativeString(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("string() takes exactly 1 argument")
	}
	return rt.String(args[0]), nil
}

func nativeAbs(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
		return nil, fmt.Errorf("abs() requires a number")
	}
	return math.Abs(args[0].(float64)), nil
}

func nativeSqrt(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
		return nil, fmt.Errorf("sqrt() requires a number")
	}
	return math.Sqrt(args[0].(float64)), nil
}

func nativeLen(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("len() takes exactly 1 argument")
	}
	switch v := args[0].(type) {
	case string:
		return float64(len(v)), nil
	case *rt.Array:
		return float64(len(v.Elements)), nil
	default:
		return nil, fmt.Errorf("len() requires a string or array")
	}
}

func nativeKeys(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("keys() takes exactly 1 argument")
	}
	switch v := args[0].(type) {
	case *rt.Object:
		ks := make([]string, 0, len(v.Fields))
		for k := range v.Fields {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		out := make([]rt.Value, len(ks))
		for i, k := range ks {
			out[i] = k
		}
		return &rt.Array{Elements: out}, nil
	case *rt.Array:
		out := make([]rt.Value, len(v.Elements))
		for i := range v.Elements {
			out[i] = float64(i)
		}
		return &rt.Array{Elements: out}, nil
	case string:
		out := make([]rt.Value, len(v))
		for i := range v {
			out[i] = float64(i)
		}
		return &rt.Array{Elements: out}, nil
	default:
		return nil, fmt.Errorf("keys() requires object, array, or string")
	}
}

func nativeForOfElem(args []rt.Value) (rt.Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("__fujiForOfElem expects 3 arguments")
	}
	it := args[0]
	ks, ok := args[1].(*rt.Array)
	if !ok {
		return nil, fmt.Errorf("__fujiForOfElem: keys must be array")
	}
	i := int(args[2].(float64))
	if i < 0 || i >= len(ks.Elements) {
		return nil, fmt.Errorf("__fujiForOfElem: index out of range")
	}
	key := ks.Elements[i]
	switch t := it.(type) {
	case *rt.Object:
		return key, nil
	case *rt.Array:
		idx := int(key.(float64))
		if idx < 0 || idx >= len(t.Elements) {
			return nil, fmt.Errorf("for-of index out of range")
		}
		return t.Elements[idx], nil
	case string:
		idx := int(key.(float64))
		if idx < 0 || idx >= len(t) {
			return nil, fmt.Errorf("for-of string index out of range")
		}
		return string(t[idx]), nil
	default:
		return nil, fmt.Errorf("__fujiForOfElem: unsupported iterable")
	}
}

func nativeTime(args []rt.Value) (rt.Value, error) {
	if len(args) != 0 {
		return nil, fmt.Errorf("time() takes no arguments")
	}
	return float64(time.Now().Unix()), nil
}

func nativeSleep(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
		return nil, fmt.Errorf("sleep() requires a number (ms)")
	}
	ms := int64(args[0].(float64))
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return nil, nil
}

func nativePush(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray {
		return nil, fmt.Errorf("push(array, item)")
	}
	a := args[0].(*rt.Array)
	a.Elements = append(a.Elements, args[1])
	return nil, nil
}

func nativePop(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 || rt.KindOf(args[0]) != rt.ValArray {
		return nil, fmt.Errorf("pop(array)")
	}
	a := args[0].(*rt.Array)
	if len(a.Elements) == 0 {
		return nil, fmt.Errorf("pop from empty array")
	}
	last := a.Elements[len(a.Elements)-1]
	a.Elements = a.Elements[:len(a.Elements)-1]
	return last, nil
}
