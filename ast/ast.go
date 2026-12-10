// Package ast defines the syntax tree: what was written, nothing computed.
// Types computed by the checker live in checker.Info, not here.
package ast

import "github.com/supanygga/goya/op"

type Pos struct{ Line int }

func (p Pos) Lineno() int { return p.Line }

type Node interface{ Lineno() int }

// Expr, Stmt and TypeExpr have unexported marker methods: only this package defines nodes,
// but any package can type-switch on them.
type Expr interface {
	Node
	expr()
}

type Stmt interface {
	Node
	stmt()
}

// TypeExpr is a type as written in source: `int`, `func(int) int`.
// The checker resolves it into a types.Type.
type TypeExpr interface {
	Node
	typeExpr()
}

// --- type expressions ---

type TypeName struct { // int, bool, string, rune
	Pos
	Name string
}
type SliceType struct { // []int
	Pos
	Elem TypeExpr
}
type FuncType struct { // func(int, string) bool — parameter types only, no names
	Pos
	Params []TypeExpr
	Result TypeExpr // nil = no result
}

func (*TypeName) typeExpr()  {}
func (*SliceType) typeExpr() {}
func (*FuncType) typeExpr()  {}

// --- declarations ---

// Field is a named parameter: `a int`.
type Field struct {
	Name string
	Type TypeExpr
}

// Signature is shared by function declarations and function literals.
type Signature struct {
	Params []*Field
	Result TypeExpr // nil = no result
}

type FuncDecl struct {
	Pos
	Name string
	Sig  *Signature
	Body *BlockStmt
}

// Program is a whole source file: top-level functions only.
type Program struct {
	Funcs []*FuncDecl
}

// --- expressions ---

type IntLit struct {
	Pos
	Value int64
}
type StringLit struct {
	Pos
	Value string
}
type BoolLit struct {
	Pos
	Value bool
}
type CharLit struct { // 'a', 'é'
	Pos
	Value rune
}
type Ident struct {
	Pos
	Name string
}
type BinaryExpr struct { // arithmetic and comparisons
	Pos
	Op          op.Op
	Left, Right Expr
}
type UnaryExpr struct { // -x, !x
	Pos
	Op      op.Op
	Operand Expr
}
type LogicalExpr struct { // &&, || — separate from BinaryExpr because they short-circuit
	Pos
	Op          op.Op
	Left, Right Expr
}
type CallExpr struct {
	Pos
	Func Expr
	Args []Expr
}
type IndexExpr struct { // s[i]
	Pos
	X, Index Expr
}
type SliceExpr struct { // s[lo:hi], s[:hi], s[lo:], s[:]
	Pos
	X         Expr
	Low, High Expr // nil if absent
}
type SliceLit struct { // []int{1, xs..., 2}
	Pos
	Type  *SliceType
	Elems []*Element
}

// Element is one item of a slice literal: a value, or a slice spread with `...`.
type Element struct {
	X      Expr
	Spread bool
}

type ConstructExpr struct { // string(n), string(n, r), []int(n), []int(n, x): a type called like a function
	Pos
	Type TypeExpr
	Args []Expr
}
type FuncLit struct { // func(x int) int { ... }
	Pos
	Sig  *Signature
	Body *BlockStmt
}

// BadExpr stands where the parser found a syntax error. A program with syntax errors isn't
// checked or run, so no other package ever sees one.
type BadExpr struct {
	Pos
}

func (*BadExpr) expr()       {}
func (*IntLit) expr()        {}
func (*StringLit) expr()     {}
func (*BoolLit) expr()       {}
func (*CharLit) expr()       {}
func (*IndexExpr) expr()     {}
func (*SliceExpr) expr()     {}
func (*SliceLit) expr()      {}
func (*ConstructExpr) expr() {}
func (*Ident) expr()         {}
func (*BinaryExpr) expr()    {}
func (*UnaryExpr) expr()     {}
func (*LogicalExpr) expr()   {}
func (*CallExpr) expr()      {}
func (*FuncLit) expr()       {}

// --- statements ---

type BlockStmt struct { // { ... } — a new scope
	Pos
	Stmts []Stmt
}
type VarStmt struct { // var x int = e;   var x int;
	Pos
	Name  string
	Type  TypeExpr
	Value Expr // nil → zero value
}
type DefineStmt struct { // x := e;  — a var whose type is the type of e
	Pos
	Name  string
	Value Expr
}
type AssignStmt struct { // x = e;   s[i] = e;   m[i][j] = e;
	Pos
	Target Expr // *Ident or *IndexExpr (a chain of them); the parser allows nothing else
	Value  Expr
}
type ExprStmt struct { // f(x);
	Pos
	X Expr
}
type IfStmt struct { // else if is desugared: Else is a block holding one IfStmt
	Pos
	Cond Expr
	Body *BlockStmt
	Else *BlockStmt // nil if there is no else
}
type ForStmt struct { // for {}, for cond {}, for init; cond; post {}
	Pos
	Init Stmt // nil if absent
	Cond Expr // nil = forever
	Post Stmt // nil if absent
	Body *BlockStmt
}
type ReturnStmt struct {
	Pos
	Value Expr // nil for a bare `return`
}
type BreakStmt struct{ Pos }
type ContinueStmt struct{ Pos }
type SwitchStmt struct {
	Pos
	Tag   Expr // nil: switch { … }, each value is a bool
	Cases []*CaseClause
}
type CaseClause struct {
	Pos
	Default bool // `_:`
	Values  []CaseValue
	Body    *BlockStmt
}
type CaseValue struct {
	Lo, Hi Expr // Hi is nil for a single value
}

func (*BlockStmt) stmt()    {}
func (*VarStmt) stmt()      {}
func (*DefineStmt) stmt()   {}
func (*AssignStmt) stmt()   {}
func (*ExprStmt) stmt()     {}
func (*IfStmt) stmt()       {}
func (*ForStmt) stmt()      {}
func (*ReturnStmt) stmt()   {}
func (*BreakStmt) stmt()    {}
func (*ContinueStmt) stmt() {}
func (*SwitchStmt) stmt()   {}
