package interp

import (
	"fmt"
	"slices"

	"github.com/supanygga/goya/types"
)

// step is one index of an index chain, with its line for the out-of-range error.
type step struct {
	i    int64
	line int
}

// setPath returns x with the element at path replaced by v, as new copies: x itself is not changed.
func setPath(x any, path []step, v any) any {
	if len(path) == 0 {
		return v
	}
	st := path[0]
	v = setPath(element(x, st), path[1:], v) // element also checks the bounds
	switch x := x.(type) {
	case []rune:
		c := slices.Clone(x)
		c[st.i] = v.(int32)
		return c
	case []any:
		c := slices.Clone(x)
		c[st.i] = v
		return c
	}
	panic(fmt.Sprintf("interpreter bug: index into %T", x))
}

func element(x any, st step) any {
	n := length(x)
	if st.i < 0 || st.i >= int64(n) {
		fail(st.line, "runtime error: index out of range [%d] with length %d", st.i, n)
	}
	switch x := x.(type) {
	case []rune:
		return x[st.i]
	case []any:
		return x[st.i]
	}
	panic(fmt.Sprintf("interpreter bug: index into %T", x))
}

func length(x any) int {
	switch x := x.(type) {
	case []rune:
		return len(x)
	case []any:
		return len(x)
	}
	panic(fmt.Sprintf("interpreter bug: len of %T", x))
}

// convert performs an implicit conversion, like C: rune → int widens, int → rune keeps the low 32 bits.
// Programs are assumed to store only valid characters into runes, so nothing is checked.
func convert(v any, t types.Type) any {
	switch t {
	case types.Int:
		return int64(v.(int32))
	case types.Rune:
		return int32(v.(int64))
	}
	panic(fmt.Sprintf("interpreter bug: conversion to %v", t))
}

func zeroValue(t types.Type) any {
	switch t {
	case types.Int:
		return int64(0)
	case types.Rune:
		return int32(0)
	case types.Bool:
		return false
	case types.String:
		return []rune{}
	}
	switch t.(type) {
	case *types.Slice:
		return []any{} // there is no nil slice
	case *types.Func:
		return nil // calling it is a runtime error
	}
	panic(fmt.Sprintf("interpreter bug: no zero value for %v", t))
}
