package checker

import (
	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/types"
)

// Info is what the checker computes: a side table, so the AST stays "what was written".
type Info struct {
	Types map[ast.Expr]types.Type     // every expression's own type; nil for a call with no result
	Vars  map[*ast.VarStmt]types.Type // each `var`'s type, for its zero value

	// Convert holds the implicit int ↔ rune conversions, like C: the expression's value is converted
	// to this type before it's used. rune → int: an operand of an operator or an index;
	// int → rune: a value stored into a rune (var, =, s[i] =, argument, return).
	Convert map[ast.Expr]types.Type

	Funcs map[string]*types.Func // every top-level function's signature, for calling from Go
}

// Check type-checks prog. main is optional (Run requires it, not the checker), but if present it must be
// func(). The error, if any, is an errs.List of every type error found; the program must then not be run.
func Check(prog *ast.Program) (*Info, error) {
	c := &checker{
		info: &Info{
			Types:   map[ast.Expr]types.Type{},
			Vars:    map[*ast.VarStmt]types.Type{},
			Convert: map[ast.Expr]types.Type{},
			Funcs:   map[string]*types.Func{},
		},
		scope: universe(),
		errs:  &errs.Collector{},
	}
	c.checkProgram(prog)
	return c.info, c.errs.Err()
}

type checker struct {
	info   *Info
	errs   *errs.Collector
	scope  *scope
	pkg    *scope     // top-level functions; they can't be assigned to
	result types.Type // of the function being checked; nil = no result
	loops  int        // `for`s around the current statement; break and continue need one
}

func (c *checker) error(line int, format string, args ...any) {
	c.errs.Add(line, format, args...)
}

// bad: t is, or contains, types.Invalid — an error about it was already reported.
func bad(t types.Type) bool {
	switch t := t.(type) {
	case *types.Slice:
		return bad(t.Elem)
	case *types.Func:
		for _, p := range t.Params {
			if bad(p) {
				return true
			}
		}
		return t.Result != nil && bad(t.Result)
	}
	return t == types.Invalid
}

// checkProgram declares every signature first, so functions can call each other in any order.
func (c *checker) checkProgram(prog *ast.Program) {
	c.pkg = newScope(c.scope)
	c.scope = c.pkg

	sigs := make([]*types.Func, len(prog.Funcs))
	for i, f := range prog.Funcs {
		sigs[i] = c.signature(f.Sig)
		if f.Name == "main" && !validMain(sigs[i]) {
			c.error(f.Line, "func main must take no arguments or one []string, and return nothing")
		}
		if c.declare(f.Name, sigs[i], f.Line) {
			c.info.Funcs[f.Name] = sigs[i]
		}
	}
	for i, f := range prog.Funcs {
		c.checkFunc(f.Sig, sigs[i], f.Body)
	}
}

func validMain(ft *types.Func) bool {
	params := len(ft.Params) == 0 ||
		len(ft.Params) == 1 && types.Identical(ft.Params[0], &types.Slice{Elem: types.String})
	return params && ft.Result == nil
}

// checkFunc checks a FuncDecl's or a FuncLit's body. The body is a scope inside the parameters' one,
// so a body `var` may shadow a parameter (Go forbids it). A loop outside a function literal doesn't
// make `break` valid inside it.
func (c *checker) checkFunc(sig *ast.Signature, ft *types.Func, body *ast.BlockStmt) {
	outerScope, outerResult, outerLoops := c.scope, c.result, c.loops
	c.scope = newScope(outerScope)
	for i, p := range sig.Params {
		c.declare(p.Name, ft.Params[i], body.Line)
	}
	c.result, c.loops = ft.Result, 0

	c.checkBlock(body)
	if ft.Result != nil && !c.terminates(body) {
		c.error(body.Line, "missing return")
	}

	c.scope, c.result, c.loops = outerScope, outerResult, outerLoops
}

func (c *checker) signature(sig *ast.Signature) *types.Func {
	ft := &types.Func{}
	for _, p := range sig.Params {
		ft.Params = append(ft.Params, c.resolveType(p.Type))
	}
	if sig.Result != nil {
		ft.Result = c.resolveType(sig.Result)
	}
	return ft
}

func (c *checker) resolveType(t ast.TypeExpr) types.Type {
	switch t := t.(type) {
	case *ast.TypeName:
		switch b := types.Basic(t.Name); b {
		case types.Int, types.Bool, types.String, types.Rune:
			return b
		}
		c.error(t.Line, "undefined type: %s", t.Name)
		return types.Invalid
	case *ast.SliceType:
		return &types.Slice{Elem: c.resolveType(t.Elem)}
	case *ast.FuncType:
		ft := &types.Func{}
		for _, p := range t.Params {
			ft.Params = append(ft.Params, c.resolveType(p))
		}
		if t.Result != nil {
			ft.Result = c.resolveType(t.Result)
		}
		return ft
	}
	panic("checker bug: unknown type expression")
}
