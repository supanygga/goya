package parser

import (
	"strconv"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/lexer"
	"github.com/supanygga/goya/op"
	"github.com/supanygga/goya/token"
)

// Parse turns source into a program. The error, if any, is an errs.List of every syntax error found
// (lexer ones included); the program is then incomplete and must not be checked or run.
func Parse(src string) (*ast.Program, error) {
	c := &errs.Collector{}
	p := &parser{lx: lexer.New(src, c), errs: c}
	p.next()
	prog := p.parseProgram()
	return prog, c.Err()
}

type parser struct {
	lx   *lexer.Lexer
	cur  token.Token
	errs *errs.Collector
	mark int // errs.Count() when the current statement began
	nest int // depth of the tree being built
}

// maxNesting bounds the depth of the syntax tree: the parser, the checker and the interpreter recurse
// along it, and a Go stack overflow kills the process instead of returning an error.
const maxNesting = 50_000

// enter counts one more level of the tree; past maxNesting it reports that and says to stop.
func (p *parser) enter() bool {
	p.nest++
	if p.nest > maxNesting {
		p.error(p.cur.Line, "too deeply nested: more than %d levels", maxNesting)
		return false
	}
	return true
}

// leave restores the depth a parse function started at: parseExpr's loop enters more than once.
func (p *parser) leave(nest int) { p.nest = nest }

func (p *parser) next() { p.cur = p.lx.Next() }

func (p *parser) pos() ast.Pos { return ast.Pos{Line: p.cur.Line} }

// begin starts a statement or a declaration: it may report one error of its own.
func (p *parser) begin() { p.mark = p.errs.Count() }

// error reports a syntax error, unless the current statement already has one.
func (p *parser) error(line int, format string, args ...any) {
	if p.errs.Count() == p.mark {
		p.errs.Add(line, format, args...)
	}
}

// expect consumes the current token if it has type t. Otherwise it reports an error and consumes
// nothing: the token is likely the start of what comes next.
func (p *parser) expect(t token.Type) token.Token {
	tok := p.cur
	if tok.Type != t {
		p.error(tok.Line, "expected %s, got %s", t, describe(tok))
		return tok
	}
	p.next()
	return tok
}

// describe names a token for an error message, and an inserted ';' as "newline".
func describe(tok token.Token) string {
	if tok.Type == token.SEMICOLON && tok.Text == lexer.NewlineText {
		return "newline"
	}
	return tok.Type.String()
}

// --- declarations and types ---

func (p *parser) parseProgram() *ast.Program {
	prog := &ast.Program{}
	for p.cur.Type != token.EOF {
		switch p.cur.Type {
		case token.SEMICOLON:
			p.next()
		case token.FUNC:
			prog.Funcs = append(prog.Funcs, p.parseFuncDecl())
		default:
			p.begin()
			p.error(p.cur.Line, "expected func at top level, got %s", describe(p.cur))
			p.skipToFunc()
		}
	}
	return prog
}

// skipToFunc skips up to the next top-level `func`; the bodies of function literals on the way don't count.
func (p *parser) skipToFunc() {
	depth := 0
	for {
		switch p.cur.Type {
		case token.LBRACE:
			depth++
		case token.RBRACE:
			depth = max(depth-1, 0)
		}
		p.next()
		if p.cur.Type == token.EOF || p.cur.Type == token.FUNC && depth == 0 {
			return
		}
	}
}

func (p *parser) parseFuncDecl() *ast.FuncDecl {
	p.begin()
	pos := p.pos()
	p.expect(token.FUNC)
	name := p.expect(token.IDENT).Text
	sig := p.parseSignature()
	body := p.parseBlock()
	return &ast.FuncDecl{Pos: pos, Name: name, Sig: sig, Body: body}
}

func (p *parser) parseSignature() *ast.Signature {
	p.expect(token.LPAREN)
	sig := &ast.Signature{}
	for p.cur.Type != token.RPAREN {
		name := p.expect(token.IDENT).Text
		typ := p.parseType()
		sig.Params = append(sig.Params, &ast.Field{Name: name, Type: typ})
		if p.cur.Type != token.COMMA {
			break
		}
		p.next()
	}
	p.expect(token.RPAREN)
	if p.startsType() {
		sig.Result = p.parseType()
	}
	return sig
}

// startsType: a result type follows the parameters; otherwise it's '{', '=', ';', ',' or ')'.
func (p *parser) startsType() bool {
	return p.cur.Type == token.IDENT || p.cur.Type == token.FUNC || p.cur.Type == token.LBRACK
}

// parseType reports a token that can't start a type and doesn't consume it; the result is then a TypeName with no name.
func (p *parser) parseType() ast.TypeExpr {
	pos := p.pos()
	switch p.cur.Type {
	case token.IDENT:
		name := p.cur.Text
		p.next()
		return &ast.TypeName{Pos: pos, Name: name}
	case token.LBRACK:
		p.next()
		p.expect(token.RBRACK)
		return &ast.SliceType{Pos: pos, Elem: p.parseType()}
	case token.FUNC:
		return p.parseFuncType()
	}
	p.error(p.cur.Line, "expected type, got %s", describe(p.cur))
	return &ast.TypeName{Pos: pos}
}

func (p *parser) parseFuncType() *ast.FuncType {
	ft := &ast.FuncType{Pos: p.pos()}
	p.expect(token.FUNC)
	p.expect(token.LPAREN)
	for p.cur.Type != token.RPAREN {
		ft.Params = append(ft.Params, p.parseType())
		if p.cur.Type != token.COMMA {
			break
		}
		p.next()
	}
	p.expect(token.RPAREN)
	if p.startsType() {
		ft.Result = p.parseType()
	}
	return ft
}

// --- statements ---

// parseBlock: if '{' is missing, it's reported and the tokens before the next '{' are skipped, unless
// a ';' or '}' comes first: then the block is taken as empty.
func (p *parser) parseBlock() *ast.BlockStmt {
	defer p.leave(p.nest)
	b := &ast.BlockStmt{Pos: p.pos()}
	if !p.enter() {
		p.skipStatement()
		return b
	}
	if !p.findBrace() {
		return b
	}
	p.next()
	for p.cur.Type != token.RBRACE {
		switch p.cur.Type {
		case token.EOF:
			p.error(p.cur.Line, "unexpected end of file, expected '}'")
			return b
		case token.SEMICOLON: // an empty statement, such as the ';' inserted after an if's '}'
			p.next()
		default:
			b.Stmts = append(b.Stmts, p.parseStatement())
		}
	}
	p.next()
	return b
}

// findBrace reports whether the current token is a block's '{', skipping to it if it's missing.
func (p *parser) findBrace() bool {
	if p.cur.Type == token.LBRACE {
		return true
	}
	p.expect(token.LBRACE)
	for p.cur.Type != token.LBRACE {
		switch p.cur.Type {
		case token.SEMICOLON, token.RBRACE, token.EOF:
			return false
		}
		p.next()
	}
	return true
}

// parseStatement: a simple statement ends with ';' — written, or inserted at a newline — or, like in Go,
// right before the '}' that closes the block: `{ f() }`. Anything else after it is reported and skipped.
func (p *parser) parseStatement() ast.Stmt {
	p.begin()
	switch p.cur.Type {
	case token.LBRACE:
		return p.parseBlock()
	case token.IF:
		return p.parseIf()
	case token.FOR:
		return p.parseFor()
	case token.SWITCH:
		return p.parseSwitch()
	}
	s := p.parseSimpleStmt()
	p.endStatement()
	return s
}

func (p *parser) endStatement() {
	switch p.cur.Type {
	case token.SEMICOLON:
		p.next()
	case token.RBRACE:
	default:
		p.expect(token.SEMICOLON)
		p.skipStatement()
	}
}

func (p *parser) parseSwitch() ast.Stmt {
	s := &ast.SwitchStmt{Pos: p.pos()}
	p.expect(token.SWITCH)
	if p.cur.Type != token.LBRACE {
		s.Tag = p.parseExpr(precLowest)
	}
	if !p.findBrace() {
		return s
	}
	p.next()
	for p.cur.Type != token.RBRACE {
		switch p.cur.Type {
		case token.EOF:
			p.error(p.cur.Line, "unexpected end of file, expected '}'")
			return s
		case token.SEMICOLON:
			p.next()
		default:
			p.parseCaseItem(s)
		}
	}
	p.next()
	return s
}

// parseCaseItem reads a case or a statement of the last case. With no peek token, a value and an
// expression statement look the same until ':', ',' or '..' follows.
func (p *parser) parseCaseItem(s *ast.SwitchStmt) {
	p.begin()
	pos := p.pos()
	var stmt ast.Stmt
	switch p.cur.Type {
	case token.BLANK:
		p.next()
		p.expect(token.COLON)
		s.Cases = append(s.Cases, &ast.CaseClause{Pos: pos, Default: true, Body: &ast.BlockStmt{Pos: pos}})
		return
	case token.LBRACE, token.IF, token.FOR, token.SWITCH:
		stmt = p.parseStatement()
	default:
		stmt = p.parseSimpleStmt()
		if x, ok := stmt.(*ast.ExprStmt); ok {
			switch p.cur.Type {
			case token.COLON, token.COMMA, token.DOTDOT:
				s.Cases = append(s.Cases, p.parseCase(x.X, pos))
				return
			}
			if _, call := x.X.(*ast.CallExpr); !call {
				p.error(pos.Line, "missing ':' after switch value")
			}
		}
		p.endStatement()
	}
	if len(s.Cases) == 0 {
		p.error(pos.Line, "statement before the first case of a switch")
		return
	}
	last := s.Cases[len(s.Cases)-1].Body
	last.Stmts = append(last.Stmts, stmt)
}

func (p *parser) parseCase(first ast.Expr, pos ast.Pos) *ast.CaseClause {
	c := &ast.CaseClause{Pos: pos, Body: &ast.BlockStmt{Pos: pos}}
	lo := first
	for {
		v := ast.CaseValue{Lo: lo}
		if p.cur.Type == token.DOTDOT {
			p.next()
			v.Hi = p.parseExpr(precLowest)
		}
		c.Values = append(c.Values, v)
		if p.cur.Type != token.COMMA {
			break
		}
		p.next()
		lo = p.parseExpr(precLowest)
	}
	if p.cur.Type == token.COLON {
		p.next()
	} else {
		p.error(p.cur.Line, "switch values must end with ':' or ','")
		p.skipStatement()
	}
	return c
}

// skipStatement skips up to and including the next ';', or up to the '}' that closes the enclosing block.
// Braces in between are paired, so a ';' inside a function literal doesn't end the statement.
func (p *parser) skipStatement() {
	depth := 0
	for {
		switch p.cur.Type {
		case token.EOF:
			return
		case token.SEMICOLON:
			if depth == 0 {
				p.next()
				return
			}
		case token.LBRACE:
			depth++
		case token.RBRACE:
			if depth == 0 {
				return
			}
			depth--
		}
		p.next()
	}
}

// parseSimpleStmt parses a statement without its ';'. The left side of '=' must be a name or an index chain
// such as m[i][j] (the checker makes sure the chain starts at a variable); of ':=', a name.
func (p *parser) parseSimpleStmt() ast.Stmt {
	pos := p.pos()
	switch p.cur.Type {
	case token.VAR:
		return p.parseVar()
	case token.RETURN:
		return p.parseReturn()
	case token.BREAK:
		p.next()
		return &ast.BreakStmt{Pos: pos}
	case token.CONTINUE:
		p.next()
		return &ast.ContinueStmt{Pos: pos}
	}
	x := p.parseExpr(precLowest)
	switch p.cur.Type {
	case token.ASSIGN:
		switch x.(type) {
		case *ast.Ident, *ast.IndexExpr:
		default:
			p.error(pos.Line, "cannot assign to this expression: only a variable or an element x[i] can be assigned")
		}
		p.next()
		return &ast.AssignStmt{Pos: pos, Target: x, Value: p.parseExpr(precLowest)}
	case token.DEFINE:
		name, ok := x.(*ast.Ident)
		if !ok {
			p.error(pos.Line, "non-name on left side of :=")
			name = &ast.Ident{Pos: pos}
		}
		p.next()
		return &ast.DefineStmt{Pos: pos, Name: name.Name, Value: p.parseExpr(precLowest)}
	}
	return &ast.ExprStmt{Pos: pos, X: x}
}

func (p *parser) parseVar() ast.Stmt {
	s := &ast.VarStmt{Pos: p.pos()}
	p.expect(token.VAR)
	s.Name = p.expect(token.IDENT).Text
	s.Type = p.parseType()
	if p.cur.Type == token.ASSIGN {
		p.next()
		s.Value = p.parseExpr(precLowest)
	}
	return s
}

func (p *parser) parseReturn() ast.Stmt {
	s := &ast.ReturnStmt{Pos: p.pos()}
	p.expect(token.RETURN)
	if p.cur.Type != token.SEMICOLON {
		s.Value = p.parseExpr(precLowest)
	}
	return s
}

// parseIf turns `else if` into an Else block holding the nested IfStmt.
func (p *parser) parseIf() ast.Stmt {
	s := &ast.IfStmt{Pos: p.pos()}
	p.expect(token.IF)
	s.Cond = p.parseExpr(precLowest)
	s.Body = p.parseBlock()
	if p.cur.Type != token.ELSE {
		return s
	}
	p.next()
	if p.cur.Type == token.IF {
		s.Else = &ast.BlockStmt{Pos: p.pos(), Stmts: []ast.Stmt{p.parseIf()}}
	} else {
		s.Else = p.parseBlock()
	}
	return s
}

// parseFor: `for {}`, `for cond {}` or `for init; cond; post {}`. After 'for' comes a simple statement:
// if ';' follows, it was init; otherwise it must be an expression, the condition.
func (p *parser) parseFor() ast.Stmt {
	s := &ast.ForStmt{Pos: p.pos()}
	p.expect(token.FOR)
	if p.cur.Type == token.LBRACE {
		s.Body = p.parseBlock()
		return s
	}

	var first ast.Stmt
	if p.cur.Type != token.SEMICOLON {
		first = p.parseSimpleStmt()
	}
	if p.cur.Type == token.SEMICOLON {
		p.next()
		p.parseForClauses(s, first)
	} else if cond, ok := first.(*ast.ExprStmt); ok {
		s.Cond = cond.X
	} else {
		p.error(s.Line, "expected for loop condition")
	}
	s.Body = p.parseBlock()
	return s
}

// parseForClauses parses `cond; post` after init.
func (p *parser) parseForClauses(s *ast.ForStmt, init ast.Stmt) {
	s.Init = p.forClause(init, false)
	if p.cur.Type != token.SEMICOLON {
		s.Cond = p.parseExpr(precLowest)
	}
	p.expect(token.SEMICOLON)
	if p.cur.Type != token.LBRACE {
		s.Post = p.forClause(p.parseSimpleStmt(), true)
	}
}

// forClause allows nothing, an assignment, an expression, or (init only) `:=` or `var` — Go has no `var`
// here; it's harmless. A wrong statement is reported and kept: the program won't run anyway.
func (p *parser) forClause(s ast.Stmt, post bool) ast.Stmt {
	switch s.(type) {
	case nil, *ast.AssignStmt, *ast.ExprStmt:
	case *ast.DefineStmt, *ast.VarStmt:
		if post {
			p.error(s.Lineno(), "cannot declare in post statement of for loop")
		}
	default:
		p.error(s.Lineno(), "only an assignment, an expression, := or var is allowed in a for clause")
	}
	return s
}

// --- expressions: Pratt ---

type precedence int

const (
	precLowest precedence = iota // also: not an infix operator
	precOr
	precAnd
	precCompare
	precSum
	precProduct
	precUnary
	precCall // f(...), s[i], s[i:j]
)

var infixPrec = map[token.Type]precedence{
	token.OR: precOr, token.AND: precAnd,
	token.EQ: precCompare, token.NE: precCompare, token.LT: precCompare,
	token.LE: precCompare, token.GT: precCompare, token.GE: precCompare,
	token.PLUS: precSum, token.MINUS: precSum,
	token.STAR: precProduct, token.SLASH: precProduct, token.PERCENT: precProduct,
	token.LPAREN: precCall, token.LBRACK: precCall,
}

var binaryOps = map[token.Type]op.Op{
	token.PLUS: op.Add, token.MINUS: op.Sub, token.STAR: op.Mul, token.SLASH: op.Div, token.PERCENT: op.Mod,
	token.EQ: op.Eq, token.NE: op.Ne, token.LT: op.Lt, token.LE: op.Le, token.GT: op.Gt, token.GE: op.Ge,
	token.AND: op.And, token.OR: op.Or,
}

// parseExpr counts each loop turn too: 1+1+…+1 is built here in a loop, but the tree is as deep as the sum is long.
func (p *parser) parseExpr(prec precedence) ast.Expr {
	defer p.leave(p.nest)
	if !p.enter() {
		return &ast.BadExpr{Pos: p.pos()}
	}
	left := p.parsePrefix()
	for infixPrec[p.cur.Type] > prec && p.enter() {
		left = p.parseInfix(left)
	}
	return left
}

// parsePrefix reports a token that can't start an expression and doesn't consume it; the result is then a BadExpr.
func (p *parser) parsePrefix() ast.Expr {
	tok := p.cur
	pos := p.pos()
	switch tok.Type {
	case token.INT:
		p.next()
		v, err := strconv.ParseInt(tok.Text, 10, 64)
		if err != nil {
			p.error(tok.Line, "integer literal %s out of range", tok.Text)
		}
		return &ast.IntLit{Pos: pos, Value: v}
	case token.STRING:
		p.next()
		return &ast.StringLit{Pos: pos, Value: tok.Text}
	case token.CHAR:
		p.next()
		return &ast.CharLit{Pos: pos, Value: []rune(tok.Text)[0]}
	case token.TRUE, token.FALSE:
		p.next()
		return &ast.BoolLit{Pos: pos, Value: tok.Type == token.TRUE}
	case token.IDENT:
		p.next()
		if tok.Text == "string" && p.cur.Type == token.LPAREN {
			return &ast.ConstructExpr{Pos: pos, Type: &ast.TypeName{Pos: pos, Name: tok.Text}, Args: p.parseArgs()}
		}
		return &ast.Ident{Pos: pos, Name: tok.Text}
	case token.LBRACK:
		return p.parseSliceTypeExpr()
	case token.LPAREN:
		p.next()
		x := p.parseExpr(precLowest)
		p.expect(token.RPAREN)
		return x
	case token.MINUS, token.NOT:
		p.next()
		o := op.Neg
		if tok.Type == token.NOT {
			o = op.Not
		}
		return &ast.UnaryExpr{Pos: pos, Op: o, Operand: p.parseExpr(precUnary)}
	case token.FUNC:
		p.next()
		sig := p.parseSignature()
		body := p.parseBlock()
		return &ast.FuncLit{Pos: pos, Sig: sig, Body: body}
	case token.BLANK:
		p.error(tok.Line, "'_' is not a name: it can only be a switch default")
		return &ast.BadExpr{Pos: pos}
	}
	p.error(tok.Line, "unexpected %s, expected expression", describe(tok))
	return &ast.BadExpr{Pos: pos}
}

// parseSliceTypeExpr: an expression starting with a slice type, []int{…} a literal, []int(n) a constructor.
func (p *parser) parseSliceTypeExpr() ast.Expr {
	pos := p.pos()
	typ := p.parseType().(*ast.SliceType)
	switch p.cur.Type {
	case token.LBRACE:
		return p.parseSliceLit(typ)
	case token.LPAREN:
		return &ast.ConstructExpr{Pos: pos, Type: typ, Args: p.parseArgs()}
	}
	p.error(p.cur.Line, "expected { or ( after a slice type, got %s", describe(p.cur))
	return &ast.BadExpr{Pos: pos}
}

func (p *parser) parseArgs() []ast.Expr {
	p.expect(token.LPAREN)
	var args []ast.Expr
	for p.cur.Type != token.RPAREN {
		args = append(args, p.parseExpr(precLowest))
		if p.cur.Type != token.COMMA {
			break
		}
		p.next()
	}
	p.expect(token.RPAREN)
	return args
}

func (p *parser) parseSliceLit(typ *ast.SliceType) ast.Expr {
	lit := &ast.SliceLit{Pos: typ.Pos, Type: typ}
	p.expect(token.LBRACE)
	for p.cur.Type != token.RBRACE {
		el := &ast.Element{X: p.parseExpr(precLowest)}
		if p.cur.Type == token.ELLIPSIS {
			el.Spread = true
			p.next()
		}
		lit.Elems = append(lit.Elems, el)
		if p.cur.Type != token.COMMA {
			break
		}
		p.next()
	}
	p.expect(token.RBRACE)
	return lit
}

// parseInfix parses the right side at the operator's own precedence, so equal operators group to the left.
func (p *parser) parseInfix(left ast.Expr) ast.Expr {
	tok := p.cur
	pos := p.pos()
	switch tok.Type {
	case token.LPAREN:
		return &ast.CallExpr{Pos: pos, Func: left, Args: p.parseArgs()}
	case token.LBRACK:
		return p.parseIndex(left)
	}
	p.next()
	o := binaryOps[tok.Type]
	right := p.parseExpr(infixPrec[tok.Type])
	if o == op.And || o == op.Or {
		return &ast.LogicalExpr{Pos: pos, Op: o, Left: left, Right: right}
	}
	return &ast.BinaryExpr{Pos: pos, Op: o, Left: left, Right: right}
}

// parseIndex: x[i], or x[lo:hi] with either side optional.
func (p *parser) parseIndex(x ast.Expr) ast.Expr {
	pos := p.pos()
	p.expect(token.LBRACK)
	var low ast.Expr
	if p.cur.Type != token.COLON {
		low = p.parseExpr(precLowest)
	}
	if p.cur.Type != token.COLON {
		p.expect(token.RBRACK)
		return &ast.IndexExpr{Pos: pos, X: x, Index: low}
	}
	p.next()
	var high ast.Expr
	if p.cur.Type != token.RBRACK {
		high = p.parseExpr(precLowest)
	}
	p.expect(token.RBRACK)
	return &ast.SliceExpr{Pos: pos, X: x, Low: low, High: high}
}
