package interp

import (
	"fmt"
	"slices"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/op"
	"github.com/supanygga/goya/types"
)

// eval computes an expression, then applies the implicit conversion the checker recorded for it, if any.
func (in *Interp) eval(e ast.Expr, env *Env) any {
	v := in.evalExpr(e, env)
	if t, ok := in.info.Convert[e]; ok {
		v = convert(v, t)
	}
	return v
}

// evalExpr computes an expression's own value. Use eval, which also applies conversions.
func (in *Interp) evalExpr(e ast.Expr, env *Env) any {
	switch e := e.(type) {
	case *ast.IntLit:
		return e.Value
	case *ast.StringLit:
		return []rune(e.Value)
	case *ast.BoolLit:
		return e.Value
	case *ast.CharLit:
		return e.Value
	case *ast.Ident:
		v, ok := env.Get(e.Name)
		if !ok {
			panic("interpreter bug: undefined " + e.Name)
		}
		return v
	case *ast.UnaryExpr:
		v := in.eval(e.Operand, env)
		if e.Op == op.Neg {
			return -v.(int64)
		}
		return !v.(bool)
	case *ast.BinaryExpr:
		l := in.eval(e.Left, env)
		r := in.eval(e.Right, env)
		return binary(e.Op, in.typeOf(e.Left), l, r, e.Line)
	case *ast.LogicalExpr:
		l := in.eval(e.Left, env).(bool)
		if e.Op == op.And && !l || e.Op == op.Or && l {
			return l
		}
		return in.eval(e.Right, env).(bool)
	case *ast.IndexExpr:
		x := in.eval(e.X, env)
		i := in.eval(e.Index, env).(int64)
		return element(x, step{i, e.Line})
	case *ast.SliceExpr:
		return in.sliceExpr(e, env)
	case *ast.SliceLit:
		return in.sliceLit(e, env)
	case *ast.ConstructExpr:
		return construct(in.typeOf(e), in.evalAll(e.Args, env), e.Line)
	case *ast.CallExpr:
		fn := in.eval(e.Func, env)
		return in.call(fn, in.evalAll(e.Args, env), e.Line)
	case *ast.FuncLit:
		return newFunction("func literal", e.Sig, e.Body, env) // env is the closure
	}
	panic(fmt.Sprintf("interpreter bug: unknown expression %T", e))
}

func (in *Interp) evalAll(es []ast.Expr, env *Env) []any {
	vs := make([]any, len(es))
	for i, e := range es {
		vs[i] = in.eval(e, env)
	}
	return vs
}

func (in *Interp) sliceExpr(e *ast.SliceExpr, env *Env) any {
	x := in.eval(e.X, env)
	n := int64(length(x))
	low, high := int64(0), n
	if e.Low != nil {
		low = in.eval(e.Low, env).(int64)
	}
	if e.High != nil {
		high = in.eval(e.High, env).(int64)
	}
	if low < 0 || low > high || high > n {
		fail(e.Line, "runtime error: slice bounds out of range [%d:%d] with length %d", low, high, n)
	}
	// Sharing the backing array is safe: nothing is ever changed in place.
	switch x := x.(type) {
	case []rune:
		return x[low:high]
	case []any:
		return x[low:high]
	}
	panic(fmt.Sprintf("interpreter bug: slice of %T", x))
}

func (in *Interp) sliceLit(e *ast.SliceLit, env *Env) any {
	s := []any{} // always a new slice
	for _, el := range e.Elems {
		v := in.eval(el.X, env)
		if el.Spread {
			s = append(s, v.([]any)...)
		} else {
			s = append(s, v)
		}
	}
	return s
}

// construct builds T(n): n zero elements, or T(n, x): n copies of x.
func construct(t types.Type, args []any, line int) any {
	n := args[0].(int64)
	if n < 0 {
		fail(line, "runtime error: negative length %d in %s(...)", n, t)
	}
	if t == types.String {
		s := make([]rune, n)
		if len(args) == 2 {
			for i := range s {
				s[i] = args[1].(int32)
			}
		}
		return s
	}
	fill := zeroValue(t.(*types.Slice).Elem)
	if len(args) == 2 {
		fill = args[1]
	}
	s := make([]any, n)
	for i := range s {
		s[i] = fill // sharing one value is safe: nothing is ever changed in place
	}
	return s
}

// binary performs an arithmetic or comparison operator on two values of type t.
func binary(o op.Op, t types.Type, l, r any, line int) any {
	switch t {
	case types.Int:
		return intOp(o, l.(int64), r.(int64), line)
	case types.String:
		return stringOp(o, l.([]rune), r.([]rune))
	case types.Bool:
		switch o {
		case op.Eq:
			return l.(bool) == r.(bool)
		case op.Ne:
			return l.(bool) != r.(bool)
		}
	}
	panic(fmt.Sprintf("interpreter bug: operator %s on %s", o, t))
}

func intOp(o op.Op, a, b int64, line int) any {
	switch o {
	case op.Add:
		return a + b
	case op.Sub:
		return a - b
	case op.Mul:
		return a * b
	case op.Div, op.Mod:
		if b == 0 {
			fail(line, "runtime error: integer divide by zero")
		}
		if o == op.Div {
			return a / b // truncates toward zero, as we want
		}
		return a % b
	}
	return compare(o, a, b)
}

func stringOp(o op.Op, a, b []rune) any {
	if o == op.Add {
		return slices.Concat(a, b) // always a new slice
	}
	return compare(o, slices.Compare(a, b), 0) // rune by rune: the same order as Go's UTF-8 bytes
}

func compare[T int | int64](o op.Op, a, b T) bool {
	switch o {
	case op.Eq:
		return a == b
	case op.Ne:
		return a != b
	case op.Lt:
		return a < b
	case op.Le:
		return a <= b
	case op.Gt:
		return a > b
	case op.Ge:
		return a >= b
	}
	panic(fmt.Sprintf("interpreter bug: comparison %s", o))
}
