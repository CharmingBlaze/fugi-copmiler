package codegen

import (
	"math"

	"github.com/fuji/compiler/internal/ast"
	"github.com/fuji/compiler/internal/rt"
	"github.com/fuji/compiler/internal/token"
)

func literalValue(e ast.Expr) (rt.Value, bool) {
	lit, ok := e.(ast.LiteralExpr)
	if !ok {
		return nil, false
	}
	return lit.Value, true
}

func literalFloat(e ast.Expr) (float64, bool) {
	v, ok := literalValue(e)
	if !ok {
		return 0, false
	}
	f, ok := v.(float64)
	return f, ok
}

func literalBool(e ast.Expr) (bool, bool) {
	v, ok := literalValue(e)
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func literalString(e ast.Expr) (string, bool) {
	v, ok := literalValue(e)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// tryFoldBinary evaluates compile-time constant subexpressions (numeric and string + string).
func (c *Compiler) tryFoldBinary(ex ast.BinaryExpr) (rt.Value, bool) {
	switch ex.Operator.Type {
	case token.PLUS:
		if sa, ok := literalString(ex.Left); ok {
			if sb, ok2 := literalString(ex.Right); ok2 {
				return sa + sb, true
			}
		}
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la + lb, true
		}
	case token.MINUS:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la - lb, true
		}
	case token.STAR:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la * lb, true
		}
	case token.SLASH:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 && lb != 0 {
			return la / lb, true
		}
	case token.PERCENT:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 && lb != 0 {
			return math.Mod(la, lb), true
		}
	case token.EQUAL_EQUAL:
		va, ok1 := literalValue(ex.Left)
		vb, ok2 := literalValue(ex.Right)
		if ok1 && ok2 {
			return rt.Equal(va, vb), true
		}
	case token.BANG_EQUAL:
		va, ok1 := literalValue(ex.Left)
		vb, ok2 := literalValue(ex.Right)
		if ok1 && ok2 {
			return !rt.Equal(va, vb), true
		}
	case token.GREATER:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la > lb, true
		}
	case token.GREATER_EQUAL:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la >= lb, true
		}
	case token.LESS:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la < lb, true
		}
	case token.LESS_EQUAL:
		la, ok1 := literalFloat(ex.Left)
		lb, ok2 := literalFloat(ex.Right)
		if ok1 && ok2 {
			return la <= lb, true
		}
	default:
	}
	return nil, false
}
