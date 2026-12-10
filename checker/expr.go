package checker

import (
	"strings"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/op"
	"github.com/supanygga/goya/types"
)

// checkExpr computes the type of e and records it in Info.Types. Always go through here, never expr
// directly: that's what guarantees the interpreter finds every type. The result may be nil (a call with
// no result) or a *types.Builtin; use value where a value is needed.
func (c *checker) checkExpr(e ast.Expr) types.Type {
	t := c.expr(e)
	c.info.Types[e] = t
	return t
}

// value is checkExpr for places that need an actual value: operands, initialisers, arguments.
func (c *checker) value(e ast.Expr) types.Type {
	t := c.checkExpr(e)
	switch t.(type) {
	case nil:
		c.error(e.Lineno(), "function call (no value) used as value")
		return types.Invalid
	case *types.Builtin:
		c.error(e.Lineno(), "%s must be called", t)
		return types.Invalid
	}
	return t
}

// operand is value for an operand of an operator or an index: a rune is promoted to int, like in C.
// It returns the promoted type, and the type as written for error messages.
func (c *checker) operand(e ast.Expr) (t, written types.Type) {
	written = c.value(e)
	if written == types.Rune {
		c.info.Convert[e] = types.Int
		return types.Int, written
	}
	return written, written
}

// expectType checks e for a place that stores a value of type want: every store goes through here.
// The type must be identical, or both int / rune — then the conversion is recorded, like in C.
// what names the place for the message: "assignment", "argument", ….
func (c *checker) expectType(e ast.Expr, want types.Type, what string) {
	got := c.value(e)
	switch {
	case bad(got) || bad(want):
	case types.Identical(got, want):
	case types.IsInteger(got) && types.IsInteger(want):
		c.info.Convert[e] = want
	default:
		c.error(e.Lineno(), "cannot use value of type %s as %s value in %s", got, want, what)
	}
}

func (c *checker) expr(e ast.Expr) types.Type {
	switch e := e.(type) {
	case *ast.IntLit:
		return types.Int
	case *ast.StringLit:
		return types.String
	case *ast.BoolLit:
		return types.Bool
	case *ast.CharLit:
		return types.Rune
	case *ast.Ident:
		sc, t := c.scope.find(e.Name)
		if sc == nil {
			c.error(e.Line, "undefined: %s", e.Name)
			return types.Invalid
		}
		return t
	case *ast.UnaryExpr:
		return c.unary(e)
	case *ast.BinaryExpr:
		return c.binary(e)
	case *ast.LogicalExpr:
		l, r := c.value(e.Left), c.value(e.Right)
		if !bad(l) && !bad(r) && (!types.Identical(l, types.Bool) || !types.Identical(r, types.Bool)) {
			c.error(e.Line, "invalid operation: operator %s not defined on %s and %s", e.Op, l, r)
		}
		return types.Bool // whatever the operands
	case *ast.IndexExpr:
		return c.indexExpr(e)
	case *ast.SliceExpr:
		t := c.sequence(e.X, "slice")
		if e.Low != nil {
			c.index(e.Low, e.Line)
		}
		if e.High != nil {
			c.index(e.High, e.Line)
		}
		return t
	case *ast.SliceLit:
		return c.sliceLit(e)
	case *ast.ConstructExpr:
		return c.construct(e)
	case *ast.CallExpr:
		return c.call(e)
	case *ast.FuncLit:
		ft := c.signature(e.Sig)
		c.checkFunc(e.Sig, ft, e.Body) // inside the current scope: closures see enclosing variables
		return ft
	}
	panic("checker bug: unknown expression")
}

func (c *checker) unary(e *ast.UnaryExpr) types.Type {
	t, written := c.operand(e.Operand)
	want := types.Int
	if e.Op == op.Not {
		want = types.Bool
	}
	switch {
	case bad(t):
		return types.Invalid
	case !types.Identical(t, want):
		c.error(e.Line, "invalid operation: operator %s not defined on %s", e.Op, written)
		return types.Invalid
	}
	return t
}

func (c *checker) binary(e *ast.BinaryExpr) types.Type {
	l, lw := c.operand(e.Left)
	r, rw := c.operand(e.Right)
	switch {
	case bad(l) || bad(r):
		return types.Invalid
	case !types.Identical(l, r):
		c.error(e.Line, "invalid operation: mismatched types %s and %s", lw, rw)
		return types.Invalid
	}
	if t, ok := binaryResult(e.Op, l); ok {
		return t
	}
	c.error(e.Line, "invalid operation: operator %s not defined on %s", e.Op, lw)
	return types.Invalid
}

// binaryResult: which operators work on which operand type, and what they produce.
func binaryResult(o op.Op, t types.Type) (types.Type, bool) {
	switch o {
	case op.Add:
		return t, t == types.Int || t == types.String
	case op.Sub, op.Mul, op.Div, op.Mod:
		return t, t == types.Int
	case op.Eq, op.Ne:
		_, basic := t.(types.Basic) // functions and slices are not comparable
		return types.Bool, basic
	case op.Lt, op.Le, op.Gt, op.Ge:
		return types.Bool, t == types.Int || t == types.String
	}
	return nil, false
}

func (c *checker) indexExpr(e *ast.IndexExpr) types.Type {
	t := c.sequence(e.X, "index")
	c.index(e.Index, e.Line)
	switch t := t.(type) {
	case *types.Slice:
		return t.Elem
	case types.Basic: // a string
		return types.Rune
	}
	return types.Invalid
}

// sequence checks x in x[i] or x[i:j]: a string or a slice, otherwise Invalid.
func (c *checker) sequence(x ast.Expr, what string) types.Type {
	t := c.value(x)
	if _, ok := t.(*types.Slice); ok || t == types.String || bad(t) {
		return t
	}
	c.error(x.Lineno(), "invalid operation: cannot %s %s (only a string or a slice can)", what, t)
	return types.Invalid
}

// index checks an index or a slice bound: int, or a rune (promoted).
func (c *checker) index(e ast.Expr, line int) {
	if t, _ := c.operand(e); !bad(t) && t != types.Int {
		c.error(line, "invalid index: type %s, must be int or rune", t)
	}
}

func (c *checker) sliceLit(e *ast.SliceLit) types.Type {
	t := c.resolveType(e.Type).(*types.Slice)
	for _, el := range e.Elems {
		if !el.Spread {
			c.expectType(el.X, t.Elem, t.String()+" literal")
			continue
		}
		if got := c.value(el.X); !bad(got) && !bad(t) && !types.Identical(got, t) {
			c.error(el.X.Lineno(), "cannot spread value of type %s in %s literal", got, t)
		}
	}
	return t
}

// construct checks a type called like a function: T(n) gives n zero elements, T(n, x) n copies of x.
func (c *checker) construct(e *ast.ConstructExpr) types.Type {
	t := c.resolveType(e.Type)
	elem := types.Type(types.Rune)
	if s, ok := t.(*types.Slice); ok {
		elem = s.Elem
	} else if t != types.String {
		panic("checker bug: the parser makes constructors only for string and slices")
	}
	if len(e.Args) != 1 && len(e.Args) != 2 {
		c.error(e.Line, "wrong number of arguments in %s(...): have %d, want (n) or (n, x)", t, len(e.Args))
		return t
	}
	c.expectType(e.Args[0], types.Int, "length of "+t.String()+"(...)")
	if len(e.Args) == 2 {
		c.expectType(e.Args[1], elem, "fill of "+t.String()+"(n, x)")
	}
	return t
}

func (c *checker) call(e *ast.CallExpr) types.Type {
	switch ft := c.checkExpr(e.Func).(type) {
	case *types.Builtin:
		return c.builtinCall(ft.Name, e)
	case *types.Func:
		c.args(e, ft, "call", "argument")
		return ft.Result
	default:
		if !bad(ft) {
			c.error(e.Line, "invalid operation: cannot call non-function of type %v", ft)
		}
		return types.Invalid
	}
}

// args checks a call's arguments against ft's parameters. callee and what name them in the messages.
func (c *checker) args(e *ast.CallExpr, ft *types.Func, callee, what string) {
	if len(e.Args) != len(ft.Params) {
		c.error(e.Line, "wrong number of arguments in %s: have %d, want %d", callee, len(e.Args), len(ft.Params))
		return
	}
	for i, a := range e.Args {
		c.expectType(a, ft.Params[i], what)
	}
}

func (c *checker) builtinCall(name string, e *ast.CallExpr) types.Type {
	if ft, ok := fixed[name]; ok {
		c.args(e, ft, "call to "+name, "argument to "+name)
		return ft.Result
	}
	if name == "len" {
		c.lenCall(e)
		return types.Int
	}
	return c.printCall(name, e)
}

func (c *checker) lenCall(e *ast.CallExpr) {
	if len(e.Args) != 1 {
		c.error(e.Line, "wrong number of arguments in call to len: have %d, want 1", len(e.Args))
		return
	}
	t := c.value(e.Args[0])
	if _, ok := t.(*types.Slice); !ok && t != types.String && !bad(t) {
		c.error(e.Line, "invalid argument: len of %s (want a string or a slice)", t)
	}
}

// printCall: the print family takes any values; printf and sprintf need a string format first, which
// itself is assumed valid. The s-versions return a string, the others nothing.
func (c *checker) printCall(name string, e *ast.CallExpr) types.Type {
	var result types.Type
	if strings.HasPrefix(name, "s") {
		result = types.String
	}
	args := e.Args
	if name == "printf" || name == "sprintf" {
		if len(args) == 0 {
			c.error(e.Line, "%s needs a format string", name)
			return result
		}
		c.expectType(args[0], types.String, "format of "+name)
		args = args[1:]
	}
	for _, a := range args {
		c.value(a)
	}
	return result
}
