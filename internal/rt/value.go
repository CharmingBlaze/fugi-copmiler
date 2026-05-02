package rt

import (
	"fmt"
	"strings"

	"github.com/fuji/compiler/internal/bytecode"
)

// Value is a dynamic runtime value.
type Value any

// ValueKind classifies a Value without a vtable on interface{}.
type ValueKind int

const (
	ValNull ValueKind = iota
	ValBool
	ValNumber
	ValString
	ValArray
	ValObject
	ValFunction
	ValClosure
	ValNative
)

type Native func(args []Value) (Value, error)

type Array struct{ Elements []Value }

type Object struct{ Fields map[string]Value }

type Function struct {
	Arity       int
	Chunk       *bytecode.Chunk
	Name        string
	NumUpvalues int
	// Method is true when the function is an object literal method (slot 0 is this).
	Method bool
}

func (f *Function) UpvalueCount() int { return f.NumUpvalues }

type Closure struct {
	Function *Function
	Upvalues []*Upvalue
}

type Upvalue struct {
	Location *Value
	Closed   Value
	Next     *Upvalue
}

func NewFunction() *Function {
	return &Function{Arity: 0, Chunk: bytecode.NewChunk(), NumUpvalues: 0}
}

func NewClosure(fn *Function) *Closure {
	return &Closure{
		Function: fn,
		Upvalues: make([]*Upvalue, fn.NumUpvalues),
	}
}

func NewArray() *Array {
	return &Array{Elements: make([]Value, 0)}
}

func NewObject() *Object {
	return &Object{Fields: make(map[string]Value)}
}

func KindOf(v Value) ValueKind {
	if v == nil {
		return ValNull
	}
	switch v.(type) {
	case bool:
		return ValBool
	case float64:
		return ValNumber
	case string:
		return ValString
	case *Array:
		return ValArray
	case *Object:
		return ValObject
	case *Function:
		return ValFunction
	case *Closure:
		return ValClosure
	case Native:
		return ValNative
	default:
		return ValNull
	}
}

func IsTruthy(v Value) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	default:
		return true
	}
}

func Equal(a, b Value) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	ka, kb := KindOf(a), KindOf(b)
	if ka != kb {
		return false
	}
	switch ka {
	case ValBool:
		return a.(bool) == b.(bool)
	case ValNumber:
		return a.(float64) == b.(float64)
	case ValString:
		return a.(string) == b.(string)
	default:
		return a == b
	}
}

func TypeName(v Value) string {
	switch KindOf(v) {
	case ValNull:
		return "null"
	case ValBool:
		return "bool"
	case ValNumber:
		return "number"
	case ValString:
		return "string"
	case ValArray:
		return "array"
	case ValObject:
		return "object"
	case ValFunction, ValClosure, ValNative:
		return "function"
	default:
		return "unknown"
	}
}

func String(v Value) string {
	if v == nil {
		return "null"
	}
	switch x := v.(type) {
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return fmt.Sprintf("%g", x)
	case string:
		return x
	case *Array:
		parts := make([]string, len(x.Elements))
		for i, e := range x.Elements {
			parts[i] = String(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Object:
		pairs := make([]string, 0, len(x.Fields))
		for k, val := range x.Fields {
			pairs = append(pairs, fmt.Sprintf("%s: %s", k, String(val)))
		}
		return "{" + strings.Join(pairs, ", ") + "}"
	case *Function:
		if x.Name == "" {
			return "<function>"
		}
		return fmt.Sprintf("<function %s>", x.Name)
	case *Closure:
		if x.Function.Name == "" {
			return "<closure>"
		}
		return fmt.Sprintf("<closure %s>", x.Function.Name)
	case Native:
		return "<native function>"
	default:
		return fmt.Sprintf("%v", v)
	}
}
