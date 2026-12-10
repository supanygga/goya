package checker

import (
	"slices"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/types"
)

func (c *checker) checkBlock(b *ast.BlockStmt) {
	outer := c.scope
	c.scope = newScope(outer)
	for _, s := range b.Stmts {
		c.checkStmt(s)
	}
	c.scope = outer
}

func (c *checker) checkStmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		c.checkBlock(s)
	case *ast.VarStmt:
		c.checkVar(s)
	case *ast.DefineStmt:
		c.checkDefine(s)
	case *ast.AssignStmt:
		c.checkAssign(s)
	case *ast.ExprStmt:
		if _, ok := s.X.(*ast.CallExpr); !ok {
			c.error(s.Line, "expression is not used: only a call can be a statement")
			return
		}
		c.checkExpr(s.X)
	case *ast.IfStmt:
		c.condition(s.Cond, "if statement")
		c.checkBlock(s.Body)
		if s.Else != nil {
			c.checkBlock(s.Else)
		}
	case *ast.ForStmt:
		c.checkFor(s)
	case *ast.SwitchStmt:
		c.checkSwitch(s)
	case *ast.ReturnStmt:
		c.checkReturn(s)
	case *ast.BreakStmt:
		if c.loops == 0 {
			c.error(s.Line, "break is not in a loop")
		}
	case *ast.ContinueStmt:
		if c.loops == 0 {
			c.error(s.Line, "continue is not in a loop")
		}
	default:
		panic("checker bug: unknown statement")
	}
}

func (c *checker) checkVar(s *ast.VarStmt) {
	t := c.resolveType(s.Type)
	c.info.Vars[s] = t
	if s.Value != nil {
		c.expectType(s.Value, t, "variable declaration") // before declare: `var x int = x` sees an outer x
	}
	c.declare(s.Name, t, s.Line)
}

// checkDefine: the type is the value's own; there are no untyped constants, so nothing to infer.
func (c *checker) checkDefine(s *ast.DefineStmt) {
	if _, ok := c.scope.names[s.Name]; ok {
		c.error(s.Line, "no new variables on left side of :=")
		return
	}
	t := c.value(s.Value) // before declare: `x := x` sees an outer x
	c.declare(s.Name, t, s.Line)
}

// checkAssign checks the value even when the target is wrong, so its own errors show up at once.
func (c *checker) checkAssign(s *ast.AssignStmt) {
	t := c.checkExpr(s.Target)
	if !c.assignable(s) {
		t = types.Invalid
	}
	c.expectType(s.Value, t, "assignment")
}

// assignable reports an error unless the target is a variable, or an index chain starting at one.
func (c *checker) assignable(s *ast.AssignStmt) bool {
	root := s.Target
	for index, ok := root.(*ast.IndexExpr); ok; index, ok = root.(*ast.IndexExpr) {
		root = index.X
	}
	name, ok := root.(*ast.Ident)
	if !ok {
		c.error(s.Line, "cannot assign to this expression: x[i] can be assigned only when x is a variable (or x[j] of one)")
		return false
	}
	switch sc, _ := c.scope.find(name.Name); {
	case sc == nil:
		return false // undefined: already reported
	case sc == c.pkg:
		c.error(s.Line, "cannot assign to %s (a function or builtin, not a variable)", name.Name)
		return false
	case sc.parent == nil:
		c.error(s.Line, "cannot assign to %s (predeclared, not a variable)", name.Name)
		return false
	}
	return true
}

// checkFor: init's names are visible in cond, post and body.
func (c *checker) checkFor(s *ast.ForStmt) {
	outer := c.scope
	c.scope = newScope(outer)
	if s.Init != nil {
		c.checkStmt(s.Init)
	}
	if s.Cond != nil {
		c.condition(s.Cond, "for statement")
	}
	if s.Post != nil {
		c.checkStmt(s.Post)
	}
	c.loops++
	c.checkBlock(s.Body)
	c.loops--
	c.scope = outer
}

func (c *checker) checkReturn(s *ast.ReturnStmt) {
	switch {
	case s.Value == nil && c.result != nil:
		c.error(s.Line, "not enough return values: want %s", c.result)
	case s.Value != nil && c.result == nil:
		c.error(s.Line, "too many return values: function has no result")
	case s.Value != nil:
		c.expectType(s.Value, c.result, "return statement")
	}
}

func (c *checker) terminates(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		b, ok := c.info.Types[call.Func].(*types.Builtin)
		return ok && b.Name == "fail"
	case *ast.BlockStmt:
		return len(s.Stmts) > 0 && c.terminates(s.Stmts[len(s.Stmts)-1])
	case *ast.IfStmt:
		return s.Else != nil && c.terminates(s.Body) && c.terminates(s.Else)
	case *ast.ForStmt:
		return s.Cond == nil && !hasBreak(s.Body)
	case *ast.SwitchStmt:
		for _, cc := range s.Cases {
			if !c.terminates(cc.Body) {
				return false
			}
			if cc.Default {
				return true
			}
		}
	}
	return false
}

// hasBreak doesn't look into a nested for: its breaks are its own.
func hasBreak(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.BreakStmt:
		return true
	case *ast.BlockStmt:
		return slices.ContainsFunc(s.Stmts, hasBreak)
	case *ast.IfStmt:
		return hasBreak(s.Body) || s.Else != nil && hasBreak(s.Else)
	case *ast.SwitchStmt:
		return slices.ContainsFunc(s.Cases, func(cc *ast.CaseClause) bool { return hasBreak(cc.Body) })
	}
	return false
}

func (c *checker) condition(e ast.Expr, where string) {
	if t := c.value(e); !bad(t) && !types.Identical(t, types.Bool) {
		c.error(e.Lineno(), "non-boolean condition in %s (type %s)", where, t)
	}
}
