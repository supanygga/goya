package checker

import "github.com/supanygga/goya/types"

// scope is one {}: names and their types, linked to the enclosing scope.
type scope struct {
	names  map[string]types.Type
	parent *scope
}

func newScope(parent *scope) *scope {
	return &scope{names: map[string]types.Type{}, parent: parent}
}

// find returns the scope that declares name, and its type; nil if undeclared.
func (s *scope) find(name string) (*scope, types.Type) {
	for sc := s; sc != nil; sc = sc.parent {
		if t, ok := sc.names[name]; ok {
			return sc, t
		}
	}
	return nil, nil
}

// declare adds a name to the current scope. The same name twice in one scope is an error (the first
// one stays); shadowing a name from an enclosing scope is fine.
func (c *checker) declare(name string, t types.Type, line int) bool {
	if _, ok := c.scope.names[name]; ok {
		c.error(line, "%s redeclared in this block", name)
		return false
	}
	c.scope.names[name] = t
	return true
}

// variadic are the builtins checked by hand: the print family takes any values, len a string or a slice.
var variadic = []string{"print", "println", "printf", "sprint", "sprintln", "sprintf", "len"}

// fixed are the builtins with one plain signature, checked like a call of a function of that type.
var fixed = map[string]*types.Func{
	"fail":    {Params: []types.Type{types.String}},
	"readln":  {Result: types.String},
	"eof":     {Result: types.Bool},
	"getchar": {Result: types.Rune},
	"putchar": {Params: []types.Type{types.Rune}},
	"isdigit": {Params: []types.Type{types.Rune}, Result: types.Bool},
	"isalpha": {Params: []types.Type{types.Rune}, Result: types.Bool},
	"isspace": {Params: []types.Type{types.Rune}, Result: types.Bool},
	"isupper": {Params: []types.Type{types.Rune}, Result: types.Bool},
	"islower": {Params: []types.Type{types.Rune}, Result: types.Bool},
	"toupper": {Params: []types.Type{types.Rune}, Result: types.Rune},
	"tolower": {Params: []types.Type{types.Rune}, Result: types.Rune},
	"atoi":    {Params: []types.Type{types.String}, Result: types.Int},
}

// universe is the outermost scope: the builtins and EOF. All of them can be shadowed, none assigned.
func universe() *scope {
	s := newScope(nil)
	for _, name := range variadic {
		s.names[name] = &types.Builtin{Name: name}
	}
	for name := range fixed {
		s.names[name] = &types.Builtin{Name: name}
	}
	s.names["EOF"] = types.Rune
	return s
}
