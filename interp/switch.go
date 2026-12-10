package interp

import (
	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/op"
	"github.com/supanygga/goya/types"
)

// execSwitch passes the body's ctrl up unchanged: break and continue belong to the enclosing for.
func (in *Interp) execSwitch(s *ast.SwitchStmt, env *Env) ctrl {
	var tag any
	var t types.Type // nil: a switch with no expression
	if s.Tag != nil {
		tag, t = in.eval(s.Tag, env), in.typeOf(s.Tag)
	}
	for _, cc := range s.Cases {
		if cc.Default || in.anyMatches(cc.Values, tag, t, env) {
			return in.execBlock(cc.Body, env)
		}
	}
	return ctrl{}
}

func (in *Interp) anyMatches(values []ast.CaseValue, tag any, t types.Type, env *Env) bool {
	for _, v := range values {
		if in.matches(v, tag, t, env) {
			return true
		}
	}
	return false
}

func (in *Interp) matches(v ast.CaseValue, tag any, t types.Type, env *Env) bool {
	if t == nil {
		return in.eval(v.Lo, env).(bool)
	}
	lo := in.eval(v.Lo, env)
	if v.Hi == nil {
		return binary(op.Eq, t, tag, lo, v.Lo.Lineno()).(bool)
	}
	l, h := lo.(int64), in.eval(v.Hi, env).(int64)
	if l > h {
		fail(v.Lo.Lineno(), "runtime error: reversed range %d..%d", l, h)
	}
	n := tag.(int64)
	return l <= n && n <= h
}
