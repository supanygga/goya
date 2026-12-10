// Package types describes the static types the checker computes.
package types

import "strings"

type Type interface{ String() string }

// Basic is one of the predeclared types, named as in source.
type Basic string

const (
	Int    Basic = "int"    // int64 at runtime
	Bool   Basic = "bool"   // bool
	String Basic = "string" // []rune at runtime
	Rune   Basic = "rune"   // int32 at runtime
)

func (b Basic) String() string { return string(b) }

// Invalid is the type of an expression that already has an error. The checker accepts it
// everywhere without a word, so one mistake is reported once, not again by every use of its result.
var Invalid Type = invalid{}

type invalid struct{}

func (invalid) String() string { return "invalid type" }

// IsInteger: int and rune, the two types that convert into each other implicitly, like in C.
func IsInteger(t Type) bool { return t == Int || t == Rune }

// Func is a function type: func(int, string) bool.
type Func struct {
	Params []Type
	Result Type // nil = no result
}

func (f *Func) String() string {
	params := make([]string, len(f.Params))
	for i, p := range f.Params {
		params[i] = p.String()
	}
	s := "func(" + strings.Join(params, ", ") + ")"
	if f.Result != nil {
		s += " " + f.Result.String()
	}
	return s
}

// Slice is []T. Like a string, it's a value: copied on assign.
type Slice struct{ Elem Type }

func (s *Slice) String() string { return "[]" + s.Elem.String() }

// Builtin is the type of a builtin function such as println. It has no signature a Func could
// express (println takes anything), so the checker handles calls to it itself.
type Builtin struct{ Name string }

func (b *Builtin) String() string { return b.Name + " (built-in function)" }

// Identical reports whether a and b are the same type. A Builtin is identical to nothing: it can only be called.
func Identical(a, b Type) bool {
	switch a := a.(type) {
	case Basic:
		return a == b
	case *Slice:
		bs, ok := b.(*Slice)
		return ok && Identical(a.Elem, bs.Elem)
	case *Func:
		bf, ok := b.(*Func)
		return ok && identicalFuncs(a, bf)
	}
	return false
}

func identicalFuncs(a, b *Func) bool {
	if len(a.Params) != len(b.Params) {
		return false
	}
	for i := range a.Params {
		if !Identical(a.Params[i], b.Params[i]) {
			return false
		}
	}
	if a.Result == nil || b.Result == nil {
		return a.Result == nil && b.Result == nil
	}
	return Identical(a.Result, b.Result)
}
