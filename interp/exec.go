package interp

import (
	"fmt"

	"github.com/supanygga/goya/ast"
)

type ctrlKind int

const (
	ctrlNormal ctrlKind = iota
	ctrlReturn
	ctrlBreak
	ctrlContinue
)

// ctrl is how control leaves a statement; the zero value means it simply finished.
type ctrl struct {
	kind  ctrlKind
	value any // for ctrlReturn; nil for a bare return
}

func (in *Interp) execBlock(b *ast.BlockStmt, env *Env) ctrl {
	return in.execStmts(b.Stmts, NewEnv(env))
}

// execStmts runs statements in env until one of them leaves abnormally.
func (in *Interp) execStmts(stmts []ast.Stmt, env *Env) ctrl {
	for _, s := range stmts {
		if c := in.exec(s, env); c.kind != ctrlNormal {
			return c
		}
	}
	return ctrl{}
}

func (in *Interp) exec(s ast.Stmt, env *Env) ctrl {
	switch s := s.(type) {
	case *ast.BlockStmt:
		return in.execBlock(s, env)
	case *ast.VarStmt:
		if s.Value != nil {
			env.Define(s.Name, in.eval(s.Value, env))
		} else {
			env.Define(s.Name, zeroValue(in.info.Vars[s]))
		}
	case *ast.DefineStmt:
		env.Define(s.Name, in.eval(s.Value, env))
	case *ast.AssignStmt:
		in.assign(s, env)
	case *ast.ExprStmt:
		in.eval(s.X, env)
	case *ast.IfStmt:
		if in.eval(s.Cond, env).(bool) {
			return in.execBlock(s.Body, env)
		}
		if s.Else != nil {
			return in.execBlock(s.Else, env)
		}
	case *ast.ForStmt:
		return in.execFor(s, env)
	case *ast.SwitchStmt:
		return in.execSwitch(s, env)
	case *ast.ReturnStmt:
		var v any
		if s.Value != nil {
			v = in.eval(s.Value, env)
		}
		return ctrl{kind: ctrlReturn, value: v}
	case *ast.BreakStmt:
		return ctrl{kind: ctrlBreak}
	case *ast.ContinueStmt:
		return ctrl{kind: ctrlContinue}
	default:
		panic(fmt.Sprintf("interpreter bug: unknown statement %T", s))
	}
	return ctrl{}
}

// assign works like Go: the indexes first, left to right, then the value. Strings and slices are never
// changed in place: m[i][j] = v stores in m a changed copy of m holding a changed copy of m[i].
// So nothing is shared mutably, and copy on assign is free.
func (in *Interp) assign(s *ast.AssignStmt, env *Env) {
	name, path := in.indexPath(s.Target, env)
	v := in.eval(s.Value, env)
	old, _ := env.Get(name)
	env.Assign(name, setPath(old, path, v))
}

// indexPath evaluates the indexes of an assignment target: m[i][j] → "m", [i, j].
func (in *Interp) indexPath(target ast.Expr, env *Env) (string, []step) {
	switch t := target.(type) {
	case *ast.Ident:
		return t.Name, nil
	case *ast.IndexExpr:
		name, path := in.indexPath(t.X, env)
		return name, append(path, step{in.eval(t.Index, env).(int64), t.Line})
	}
	panic(fmt.Sprintf("interpreter bug: assignment to %T", target))
}

// execFor: init's names live in loop, visible in cond, post and body. Like Go 1.22+, every iteration
// has its own copy of them, made before post runs, so a closure keeps its own iteration's i.
func (in *Interp) execFor(s *ast.ForStmt, env *Env) ctrl {
	loop := NewEnv(env)
	if s.Init != nil {
		in.exec(s.Init, loop)
	}
	for s.Cond == nil || in.eval(s.Cond, loop).(bool) {
		in.step(s.Line)
		switch c := in.execBlock(s.Body, loop); c.kind {
		case ctrlBreak:
			return ctrl{}
		case ctrlReturn:
			return c
		}
		loop = loop.copy()
		if s.Post != nil {
			in.exec(s.Post, loop)
		}
	}
	return ctrl{}
}
