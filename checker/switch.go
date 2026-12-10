package checker

import (
	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/op"
	"github.com/supanygga/goya/types"
)

// checkSwitch: a rune tag or value is promoted to int, as an operand of == is,
// so the interpreter compares int64 with int64.
func (c *checker) checkSwitch(s *ast.SwitchStmt) {
	var tag types.Type // nil: a switch with no expression
	if s.Tag != nil {
		t, written := c.operand(s.Tag)
		if _, ok := binaryResult(op.Eq, t); !bad(t) && !ok {
			c.error(s.Tag.Lineno(), "cannot switch on a value of type %s", written)
			t = types.Invalid
		}
		tag = t
	}
	for _, cc := range s.Cases {
		for _, v := range cc.Values {
			c.caseValue(tag, v)
		}
		c.checkBlock(cc.Body)
	}
}

func (c *checker) caseValue(tag types.Type, v ast.CaseValue) {
	if v.Hi != nil {
		c.caseRange(tag, v)
		return
	}
	if tag == nil {
		c.condition(v.Lo, "switch case")
		return
	}
	t, written := c.operand(v.Lo)
	if !bad(t) && !bad(tag) && !types.Identical(t, tag) {
		c.error(v.Lo.Lineno(), "invalid case: mismatched types %s and %s", written, tag)
	}
}

func (c *checker) caseRange(tag types.Type, v ast.CaseValue) {
	lo, _ := c.operand(v.Lo)
	hi, _ := c.operand(v.Hi)
	switch {
	case bad(lo) || bad(hi) || bad(tag):
		return
	case tag != types.Int || lo != types.Int || hi != types.Int:
		c.error(v.Lo.Lineno(), "a range needs int or rune values in a switch on an int or rune")
		return
	}
	l, lok := intLiteral(v.Lo)
	h, hok := intLiteral(v.Hi)
	if lok && hok && l > h {
		c.error(v.Lo.Lineno(), "reversed range %d..%d", l, h)
	}
}

func intLiteral(e ast.Expr) (int64, bool) {
	switch e := e.(type) {
	case *ast.IntLit:
		return e.Value, true
	case *ast.CharLit:
		return int64(e.Value), true
	case *ast.UnaryExpr:
		if n, ok := intLiteral(e.Operand); ok && e.Op == op.Neg {
			return -n, true
		}
	}
	return 0, false
}
