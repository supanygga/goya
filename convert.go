package goya

import (
	"reflect"

	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/types"
)

// Values at the Go boundary:
//
//	int    ↔ Go int     (in: any Go integer type)
//	rune   ↔ Go rune    (in: any Go integer type)
//	bool   ↔ Go bool
//	string ↔ Go string  (in: any string kind; invalid UTF-8 becomes U+FFFD)
//	[]T    ↔ Go []T'    (in: any slice or array whose elements convert)
//
// Function types have no Go counterpart here: functions that use them can't be called from Go.

// goType is the Go type a value of type t becomes; nil for a function type.
func goType(t types.Type) reflect.Type {
	switch t {
	case types.Int:
		return reflect.TypeFor[int]()
	case types.Rune:
		return reflect.TypeFor[rune]()
	case types.Bool:
		return reflect.TypeFor[bool]()
	case types.String:
		return reflect.TypeFor[string]()
	}
	if s, ok := t.(*types.Slice); ok {
		if elem := goType(s.Elem); elem != nil {
			return reflect.SliceOf(elem)
		}
	}
	return nil
}

// convertible: every parameter and the result can cross the boundary.
func convertible(ft *types.Func) bool {
	for _, p := range ft.Params {
		if goType(p) == nil {
			return false
		}
	}
	return ft.Result == nil || goType(ft.Result) != nil
}

// toGo converts our value v of type t into a Go value of type goType(t).
func toGo(v any, t types.Type) reflect.Value {
	switch t {
	case types.Int:
		return reflect.ValueOf(int(v.(int64)))
	case types.Rune:
		return reflect.ValueOf(v.(int32))
	case types.Bool:
		return reflect.ValueOf(v.(bool))
	case types.String:
		return reflect.ValueOf(string(v.([]rune)))
	}
	elem := t.(*types.Slice).Elem
	xs := v.([]any)
	out := reflect.MakeSlice(goType(t), len(xs), len(xs))
	for i, x := range xs {
		out.Index(i).Set(toGo(x, elem))
	}
	return out
}

// fromGo converts a Go value into our value of type t, or returns an *errs.Error (line 0).
// what names the place for the message: "argument 1 of greet".
func fromGo(x any, t types.Type, what string) (any, error) {
	v := reflect.ValueOf(x)
	switch t {
	case types.Int, types.Rune:
		if n, ok := integer(v); ok {
			if t == types.Rune {
				return int32(n), nil
			}
			return n, nil
		}
	case types.Bool:
		if v.Kind() == reflect.Bool {
			return v.Bool(), nil
		}
	case types.String:
		if v.Kind() == reflect.String {
			return []rune(v.String()), nil
		}
	default:
		if s, ok := t.(*types.Slice); ok && (v.Kind() == reflect.Slice || v.Kind() == reflect.Array) {
			out := make([]any, v.Len())
			for i := range out {
				el, err := fromGo(v.Index(i).Interface(), s.Elem, what)
				if err != nil {
					return nil, err
				}
				out[i] = el
			}
			return out, nil
		}
	}
	return nil, errs.New(0, "cannot use %T as %s value in %s", x, t, what)
}

// integer reads any Go integer kind as int64. A uint64 above MaxInt64 wraps, like a conversion in Go.
func integer(v reflect.Value) (int64, bool) {
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return int64(v.Uint()), true
	}
	return 0, false
}
