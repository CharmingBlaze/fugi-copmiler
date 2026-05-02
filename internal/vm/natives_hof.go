package vm

import (
	"fmt"

	"github.com/fuji/compiler/internal/rt"
)

func (vm *VM) registerArrayHOFNatives() {
	vm.globals["array_map"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayMap(args)
	})
	vm.globals["array_filter"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayFilter(args)
	})
	vm.globals["array_forEach"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayForEach(args)
	})
	vm.globals["array_find"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayFind(args)
	})
	vm.globals["array_some"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArraySome(args)
	})
	vm.globals["array_every"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayEvery(args)
	})
	vm.globals["array_reduce"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		return vm.nativeArrayReduce(args)
	})
}

func hofArgsFor(arity int, elem rt.Value, idx int, arr *rt.Array) ([]rt.Value, error) {
	switch arity {
	case 0:
		return nil, nil
	case 1:
		return []rt.Value{elem}, nil
	case 2:
		return []rt.Value{elem, float64(idx)}, nil
	case 3:
		return []rt.Value{elem, float64(idx), arr}, nil
	default:
		return nil, fmt.Errorf("callback arity must be 0–3 (value; value,index; value,index,array)")
	}
}

func (vm *VM) nativeArrayMap(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_map(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	out := make([]rt.Value, 0, len(arr.Elements))
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_map: callback failed")
		}
		out = append(out, v)
	}
	return &rt.Array{Elements: out}, nil
}

func (vm *VM) nativeArrayFilter(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_filter(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	out := make([]rt.Value, 0)
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_filter: callback failed")
		}
		if rt.IsTruthy(v) {
			out = append(out, el)
		}
	}
	return &rt.Array{Elements: out}, nil
}

func (vm *VM) nativeArrayForEach(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_forEach(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		if _, ok := vm.invokeClosure(fn, callArgs); !ok {
			return nil, fmt.Errorf("array_forEach: callback failed")
		}
	}
	return nil, nil
}

func (vm *VM) nativeArrayFind(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_find(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_find: callback failed")
		}
		if rt.IsTruthy(v) {
			return el, nil
		}
	}
	return nil, nil
}

func (vm *VM) nativeArraySome(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_some(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_some: callback failed")
		}
		if rt.IsTruthy(v) {
			return true, nil
		}
	}
	return false, nil
}

func (vm *VM) nativeArrayEvery(args []rt.Value) (rt.Value, error) {
	if len(args) != 2 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_every(array, fn)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	for i, el := range arr.Elements {
		callArgs, err := hofArgsFor(fn.Function.Arity, el, i, arr)
		if err != nil {
			return nil, err
		}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_every: callback failed")
		}
		if !rt.IsTruthy(v) {
			return false, nil
		}
	}
	return true, nil
}

func (vm *VM) nativeArrayReduce(args []rt.Value) (rt.Value, error) {
	if len(args) != 3 || rt.KindOf(args[0]) != rt.ValArray || rt.KindOf(args[1]) != rt.ValClosure {
		return nil, fmt.Errorf("array_reduce(array, fn, initial)")
	}
	arr := args[0].(*rt.Array)
	fn := args[1].(*rt.Closure)
	if fn.Function.Arity != 2 {
		return nil, fmt.Errorf("array_reduce: fn must have arity 2 (accumulator, element)")
	}
	acc := args[2]
	for _, el := range arr.Elements {
		callArgs := []rt.Value{acc, el}
		v, ok := vm.invokeClosure(fn, callArgs)
		if !ok {
			return nil, fmt.Errorf("array_reduce: callback failed")
		}
		acc = v
	}
	return acc, nil
}
