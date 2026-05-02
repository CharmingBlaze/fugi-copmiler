package vm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/fuji/compiler/internal/rt"
)

func (vm *VM) registerIOJSONTraceNatives() {
	vm.globals["readFile"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if !vm.AllowFileIO {
			return nil, fmt.Errorf("readFile is disabled for this VM")
		}
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("readFile(path) requires a string path")
		}
		p := args[0].(string)
		if err := vm.requireFileSandbox(p); err != nil {
			return nil, err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	})
	vm.globals["writeFile"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if !vm.AllowFileIO {
			return nil, fmt.Errorf("writeFile is disabled for this VM")
		}
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("writeFile(path, text) requires two strings")
		}
		p := args[0].(string)
		if err := vm.requireFileSandbox(p); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, []byte(args[1].(string)), 0o644); err != nil {
			return nil, err
		}
		return nil, nil
	})
	vm.globals["appendFile"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if !vm.AllowFileIO {
			return nil, fmt.Errorf("appendFile is disabled for this VM")
		}
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("appendFile(path, text) requires two strings")
		}
		p := args[0].(string)
		if err := vm.requireFileSandbox(p); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		if _, err := f.WriteString(args[1].(string)); err != nil {
			return nil, err
		}
		return nil, nil
	})
	vm.globals["fileExists"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if !vm.AllowFileIO {
			return nil, fmt.Errorf("fileExists is disabled for this VM")
		}
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("fileExists(path) requires a string")
		}
		p := args[0].(string)
		if err := vm.requireFileSandbox(p); err != nil {
			return nil, err
		}
		_, err := os.Stat(p)
		if err == nil {
			return true, nil
		}
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	})
	vm.globals["deleteFile"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if !vm.AllowFileIO {
			return nil, fmt.Errorf("deleteFile is disabled for this VM")
		}
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("deleteFile(path) requires a string")
		}
		p := args[0].(string)
		if err := vm.requireFileSandbox(p); err != nil {
			return nil, err
		}
		if err := os.Remove(p); err != nil {
			return nil, err
		}
		return nil, nil
	})

	vm.globals["parseJSON"] = rt.Native(nativeParseJSON)
	vm.globals["stringifyJSON"] = rt.Native(nativeStringifyJSON)
	vm.globals["toJSON"] = rt.Native(nativeStringifyJSON)

	vm.globals["trace"] = rt.Native(nativeTrace)
	vm.globals["wait"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("wait(seconds) requires a number")
		}
		sec := args[0].(float64)
		if sec < 0 {
			return nil, fmt.Errorf("wait: seconds must be >= 0")
		}
		time.Sleep(time.Duration(sec * float64(time.Second)))
		return nil, nil
	})
}

func nativeParseJSON(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
		return nil, fmt.Errorf("parseJSON(str) requires a string")
	}
	s := args[0].(string)
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var v interface{}
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("parseJSON: trailing data after first value")
	}
	return goJSONToValue(v)
}

func goJSONToValue(v interface{}) (rt.Value, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case bool:
		return x, nil
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return nil, err
		}
		return f, nil
	case float64:
		return x, nil
	case string:
		return x, nil
	case []interface{}:
		els := make([]rt.Value, len(x))
		for i, e := range x {
			ev, err := goJSONToValue(e)
			if err != nil {
				return nil, err
			}
			els[i] = ev
		}
		return &rt.Array{Elements: els}, nil
	case map[string]interface{}:
		o := rt.NewObject()
		for k, val := range x {
			fv, err := goJSONToValue(val)
			if err != nil {
				return nil, err
			}
			o.Fields[k] = fv
		}
		return o, nil
	default:
		return nil, fmt.Errorf("parseJSON: unsupported type %T", v)
	}
}

func nativeStringifyJSON(args []rt.Value) (rt.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("stringifyJSON(value) takes one argument")
	}
	v, err := valueToGoJSON(args[0])
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func valueToGoJSON(v rt.Value) (interface{}, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case bool:
		return x, nil
	case float64:
		return x, nil
	case string:
		return x, nil
	case *rt.Array:
		out := make([]interface{}, len(x.Elements))
		for i, e := range x.Elements {
			ev, err := valueToGoJSON(e)
			if err != nil {
				return nil, err
			}
			out[i] = ev
		}
		return out, nil
	case *rt.Object:
		keys := make([]string, 0, len(x.Fields))
		for k := range x.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		m := make(map[string]interface{}, len(keys))
		for _, k := range keys {
			ev, err := valueToGoJSON(x.Fields[k])
			if err != nil {
				return nil, err
			}
			m[k] = ev
		}
		return m, nil
	default:
		return nil, fmt.Errorf("stringifyJSON: unsupported value %s", rt.TypeName(v))
	}
}

func nativeTrace(args []rt.Value) (rt.Value, error) {
	for i, a := range args {
		if i > 0 {
			fmt.Print(" ")
		}
		fmt.Print(rt.String(a))
	}
	fmt.Println()
	return nil, nil
}
