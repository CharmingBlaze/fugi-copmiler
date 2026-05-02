package vm

import (
	"fmt"
	"math"
	mathrand "math/rand"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fuji/compiler/internal/rt"
)

// registerExtendedStdlib adds game/math/string helpers described in fuji extra.md (Tier 1 subset).
func (vm *VM) registerExtendedStdlib() {
	vm.globals["PI"] = math.Pi
	vm.globals["E"] = math.E

	vm.globals["timestamp"] = rt.Native(nativeTimestamp)
	vm.globals["elapsed"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("elapsed() takes no arguments")
		}
		return time.Since(vm.programStart).Seconds(), nil
	})
	vm.globals["deltaTime"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("deltaTime() takes no arguments")
		}
		now := time.Now()
		dt := now.Sub(vm.lastFrame).Seconds()
		vm.lastFrame = now
		return dt, nil
	})

	vm.globals["random"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		switch len(args) {
		case 0:
			return vm.rng.Float64(), nil
		case 1:
			if rt.KindOf(args[0]) != rt.ValNumber {
				return nil, fmt.Errorf("random(max) requires a number")
			}
			max := args[0].(float64)
			if max <= 0 {
				return nil, fmt.Errorf("random(max): max must be > 0")
			}
			return vm.rng.Float64() * max, nil
		case 2:
			if rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber {
				return nil, fmt.Errorf("random(min, max) requires numbers")
			}
			min := args[0].(float64)
			max := args[1].(float64)
			if max <= min {
				return nil, fmt.Errorf("random(min, max): max must be > min")
			}
			return min + vm.rng.Float64()*(max-min), nil
		default:
			return nil, fmt.Errorf("random() expects 0, 1, or 2 arguments")
		}
	})

	vm.globals["randomInt"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		switch len(args) {
		case 1:
			if rt.KindOf(args[0]) != rt.ValNumber {
				return nil, fmt.Errorf("randomInt(max) requires a number")
			}
			max := int(args[0].(float64))
			if max <= 0 {
				return nil, fmt.Errorf("randomInt(max): max must be > 0")
			}
			return float64(vm.rng.Intn(max)), nil
		case 2:
			if rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber {
				return nil, fmt.Errorf("randomInt(min, max) requires numbers")
			}
			min := int(args[0].(float64))
			max := int(args[1].(float64))
			if max <= min {
				return nil, fmt.Errorf("randomInt(min, max): max must be > min")
			}
			return float64(min + vm.rng.Intn(max-min)), nil
		default:
			return nil, fmt.Errorf("randomInt() expects 1 or 2 arguments")
		}
	})

	vm.globals["randomChoice"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValArray {
			return nil, fmt.Errorf("randomChoice(array)")
		}
		a := args[0].(*rt.Array)
		if len(a.Elements) == 0 {
			return nil, fmt.Errorf("randomChoice: empty array")
		}
		i := vm.rng.Intn(len(a.Elements))
		return a.Elements[i], nil
	})

	vm.globals["randomSeed"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("randomSeed(seed) requires a number")
		}
		seed := int64(args[0].(float64))
		vm.rng = randFromSeed(seed)
		return nil, nil
	})

	// --- trig & math ---
	for _, e := range []struct {
		name string
		fn   rt.Native
	}{
		{"sin", nativeUnaryMath(math.Sin)},
		{"cos", nativeUnaryMath(math.Cos)},
		{"tan", nativeUnaryMath(math.Tan)},
		{"asin", nativeUnaryMath(math.Asin)},
		{"acos", nativeUnaryMath(math.Acos)},
		{"atan", nativeUnaryMath(math.Atan)},
		{"exp", nativeUnaryMath(math.Exp)},
		{"log", nativeUnaryMath(math.Log)},
		{"log10", nativeUnaryMath(math.Log10)},
		{"floor", nativeUnaryMath(math.Floor)},
		{"ceil", nativeUnaryMath(math.Ceil)},
		{"round", nativeUnaryMath(math.Round)},
		{"trunc", nativeUnaryMath(math.Trunc)},
	} {
		vm.globals[e.name] = e.fn
	}
	vm.globals["pow"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("pow(base, exp) requires two numbers")
		}
		return math.Pow(args[0].(float64), args[1].(float64)), nil
	})
	vm.globals["atan2"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("atan2(y, x) requires two numbers")
		}
		return math.Atan2(args[0].(float64), args[1].(float64)), nil
	})
	vm.globals["sign"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("sign(x) requires a number")
		}
		x := args[0].(float64)
		if x > 0 {
			return 1.0, nil
		}
		if x < 0 {
			return -1.0, nil
		}
		return 0.0, nil
	})
	vm.globals["min"] = rt.Native(nativeMinMax(true))
	vm.globals["max"] = rt.Native(nativeMinMax(false))
	vm.globals["clamp"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 3 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber || rt.KindOf(args[2]) != rt.ValNumber {
			return nil, fmt.Errorf("clamp(val, min, max) requires three numbers")
		}
		v, lo, hi := args[0].(float64), args[1].(float64), args[2].(float64)
		if v < lo {
			return lo, nil
		}
		if v > hi {
			return hi, nil
		}
		return v, nil
	})
	vm.globals["lerp"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 3 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber || rt.KindOf(args[2]) != rt.ValNumber {
			return nil, fmt.Errorf("lerp(a, b, t) requires three numbers")
		}
		a, b, t := args[0].(float64), args[1].(float64), args[2].(float64)
		return a + (b-a)*t, nil
	})
	vm.globals["smoothstep"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 3 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber || rt.KindOf(args[2]) != rt.ValNumber {
			return nil, fmt.Errorf("smoothstep(edge0, edge1, x) requires three numbers")
		}
		edge0, edge1, x := args[0].(float64), args[1].(float64), args[2].(float64)
		t := (x - edge0) / (edge1 - edge0)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		return t * t * (3 - 2*t), nil
	})
	vm.globals["map"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 5 {
			return nil, fmt.Errorf("map(val, inMin, inMax, outMin, outMax) requires five numbers")
		}
		for i := 0; i < 5; i++ {
			if rt.KindOf(args[i]) != rt.ValNumber {
				return nil, fmt.Errorf("map(): all arguments must be numbers")
			}
		}
		val, inMin, inMax, outMin, outMax := args[0].(float64), args[1].(float64), args[2].(float64), args[3].(float64), args[4].(float64)
		if inMax == inMin {
			return outMin, nil
		}
		norm := (val - inMin) / (inMax - inMin)
		return outMin + norm*(outMax-outMin), nil
	})
	vm.globals["distance"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 4 {
			return nil, fmt.Errorf("distance(x1, y1, x2, y2) requires four numbers")
		}
		for i := 0; i < 4; i++ {
			if rt.KindOf(args[i]) != rt.ValNumber {
				return nil, fmt.Errorf("distance(): all arguments must be numbers")
			}
		}
		x1, y1, x2, y2 := args[0].(float64), args[1].(float64), args[2].(float64), args[3].(float64)
		dx, dy := x2-x1, y2-y1
		return math.Sqrt(dx*dx + dy*dy), nil
	})
	vm.globals["distanceSq"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 4 {
			return nil, fmt.Errorf("distanceSq(x1, y1, x2, y2) requires four numbers")
		}
		for i := 0; i < 4; i++ {
			if rt.KindOf(args[i]) != rt.ValNumber {
				return nil, fmt.Errorf("distanceSq(): all arguments must be numbers")
			}
		}
		x1, y1, x2, y2 := args[0].(float64), args[1].(float64), args[2].(float64), args[3].(float64)
		dx, dy := x2-x1, y2-y1
		return dx*dx + dy*dy, nil
	})
	vm.globals["angleBetween"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 4 {
			return nil, fmt.Errorf("angleBetween(x1, y1, x2, y2) requires four numbers")
		}
		for i := 0; i < 4; i++ {
			if rt.KindOf(args[i]) != rt.ValNumber {
				return nil, fmt.Errorf("angleBetween(): all arguments must be numbers")
			}
		}
		x1, y1, x2, y2 := args[0].(float64), args[1].(float64), args[2].(float64), args[3].(float64)
		return math.Atan2(y2-y1, x2-x1), nil
	})
	vm.globals["normalize"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValNumber || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("normalize(x, y) requires two numbers")
		}
		x, y := args[0].(float64), args[1].(float64)
		l := math.Hypot(x, y)
		o := rt.NewObject()
		if l == 0 {
			o.Fields["x"] = 0.0
			o.Fields["y"] = 0.0
			return o, nil
		}
		o.Fields["x"] = x / l
		o.Fields["y"] = y / l
		return o, nil
	})

	// --- strings ---
	vm.globals["split"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("split(str, sep) requires two strings")
		}
		s, sep := args[0].(string), args[1].(string)
		parts := strings.Split(s, sep)
		out := make([]rt.Value, len(parts))
		for i, p := range parts {
			out[i] = p
		}
		return &rt.Array{Elements: out}, nil
	})
	vm.globals["trim"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("trim(str) requires a string")
		}
		return strings.TrimSpace(args[0].(string)), nil
	})
	vm.globals["upper"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("upper(str) requires a string")
		}
		return strings.ToUpper(args[0].(string)), nil
	})
	vm.globals["lower"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValString {
			return nil, fmt.Errorf("lower(str) requires a string")
		}
		return strings.ToLower(args[0].(string)), nil
	})
	vm.globals["startsWith"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("startsWith(str, prefix) requires two strings")
		}
		return strings.HasPrefix(args[0].(string), args[1].(string)), nil
	})
	vm.globals["endsWith"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("endsWith(str, suffix) requires two strings")
		}
		return strings.HasSuffix(args[0].(string), args[1].(string)), nil
	})
	vm.globals["indexOf"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 2 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString {
			return nil, fmt.Errorf("indexOf(str, substr) requires two strings")
		}
		return float64(strings.Index(args[0].(string), args[1].(string))), nil
	})
	vm.globals["slice"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, fmt.Errorf("slice(str, start, end?) expects 2 or 3 arguments")
		}
		if rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValNumber {
			return nil, fmt.Errorf("slice(str, start, end?): str and start must be string and number")
		}
		s := args[0].(string)
		start := int(args[1].(float64))
		end := utf8.RuneCountInString(s)
		if len(args) == 3 {
			if rt.KindOf(args[2]) != rt.ValNumber {
				return nil, fmt.Errorf("slice: end must be a number")
			}
			end = int(args[2].(float64))
		}
		rs := []rune(s)
		if start < 0 {
			start = 0
		}
		if start > len(rs) {
			start = len(rs)
		}
		if end < start {
			end = start
		}
		if end > len(rs) {
			end = len(rs)
		}
		return string(rs[start:end]), nil
	})
	vm.globals["replace"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 3 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString || rt.KindOf(args[2]) != rt.ValString {
			return nil, fmt.Errorf("replace(str, old, new) requires three strings")
		}
		return strings.Replace(args[0].(string), args[1].(string), args[2].(string), 1), nil
	})
	vm.globals["replaceAll"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 3 || rt.KindOf(args[0]) != rt.ValString || rt.KindOf(args[1]) != rt.ValString || rt.KindOf(args[2]) != rt.ValString {
			return nil, fmt.Errorf("replaceAll(str, old, new) requires three strings")
		}
		return strings.ReplaceAll(args[0].(string), args[1].(string), args[2].(string)), nil
	})

	// --- type predicates & bool ---
	vm.globals["bool"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("bool(value) takes one argument")
		}
		return rt.IsTruthy(args[0]), nil
	})
	isPreds := []struct {
		name string
		k    rt.ValueKind
	}{
		{"isNumber", rt.ValNumber},
		{"isString", rt.ValString},
		{"isBool", rt.ValBool},
		{"isNull", rt.ValNull},
		{"isArray", rt.ValArray},
		{"isObject", rt.ValObject},
		{"isFunction", rt.ValFunction},
	}
	for _, e := range isPreds {
		name := e.name
		kind := e.k
		vm.globals[name] = rt.Native(func(args []rt.Value) (rt.Value, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("%s(value) takes one argument", name)
			}
			got := rt.KindOf(args[0])
			if kind == rt.ValFunction {
				return got == rt.ValFunction || got == rt.ValClosure || got == rt.ValNative, nil
			}
			return got == kind, nil
		})
	}

	vm.globals["format"] = rt.Native(nativeFormat)
	vm.globals["assert"] = rt.Native(func(args []rt.Value) (rt.Value, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("assert(condition, message?) expects 1 or 2 arguments")
		}
		if !rt.IsTruthy(args[0]) {
			msg := "assertion failed"
			if len(args) == 2 && rt.KindOf(args[1]) == rt.ValString {
				msg = args[1].(string)
			}
			return nil, fmt.Errorf("%s", msg)
		}
		return nil, nil
	})

	vm.registerTimerNatives()
	vm.registerArrayHOFNatives()
	vm.registerIOJSONTraceNatives()
}

func randFromSeed(seed int64) *mathrand.Rand {
	return mathrand.New(mathrand.NewSource(seed))
}

func nativeTimestamp(args []rt.Value) (rt.Value, error) {
	if len(args) != 0 {
		return nil, fmt.Errorf("timestamp() takes no arguments")
	}
	return float64(time.Now().Unix()), nil
}

func nativeUnaryMath(f func(float64) float64) rt.Native {
	return func(args []rt.Value) (rt.Value, error) {
		if len(args) != 1 || rt.KindOf(args[0]) != rt.ValNumber {
			return nil, fmt.Errorf("requires one number argument")
		}
		return f(args[0].(float64)), nil
	}
}

func nativeMinMax(isMin bool) rt.Native {
	return func(args []rt.Value) (rt.Value, error) {
		if len(args) == 0 {
			return nil, fmt.Errorf("min/max requires at least one argument")
		}
		best := args[0]
		if rt.KindOf(best) != rt.ValNumber {
			return nil, fmt.Errorf("min/max requires numbers")
		}
		b := best.(float64)
		for i := 1; i < len(args); i++ {
			if rt.KindOf(args[i]) != rt.ValNumber {
				return nil, fmt.Errorf("min/max requires numbers")
			}
			x := args[i].(float64)
			if isMin {
				if x < b {
					b = x
				}
			} else {
				if x > b {
					b = x
				}
			}
		}
		return b, nil
	}
}

func nativeFormat(args []rt.Value) (rt.Value, error) {
	if len(args) < 1 || rt.KindOf(args[0]) != rt.ValString {
		return nil, fmt.Errorf("format(template, ...values) requires a string template")
	}
	tpl := args[0].(string)
	vals := args[1:]
	parts := strings.Split(tpl, "{}")
	if len(parts) == 1 {
		return tpl, nil
	}
	if len(vals) != len(parts)-1 {
		return nil, fmt.Errorf("format: {} placeholders (%d) must match value count (%d)", len(parts)-1, len(vals))
	}
	var b strings.Builder
	for i := 0; i < len(parts)-1; i++ {
		b.WriteString(parts[i])
		b.WriteString(rt.String(vals[i]))
	}
	b.WriteString(parts[len(parts)-1])
	return b.String(), nil
}
