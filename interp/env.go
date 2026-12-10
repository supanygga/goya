package interp

import "maps"

// Env holds runtime values by name; one per {} plus one per call, linked to the enclosing one.
// Values are plain Go values: int64, int32 (rune), bool, []rune (string), []any (slice),
// *Function, *Builtin, or nil (zero func). Strings and slices are never changed in place.
type Env struct {
	vars   map[string]any
	parent *Env
}

func NewEnv(parent *Env) *Env { return &Env{vars: map[string]any{}, parent: parent} }

// Get looks the name up here, then in the enclosing Envs.
func (e *Env) Get(name string) (any, bool) {
	for env := e; env != nil; env = env.parent {
		if v, ok := env.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

// Define creates a name in this Env.
func (e *Env) Define(name string, v any) { e.vars[name] = v }

// Assign changes a name in the nearest Env that has it. The checker guarantees there is one.
func (e *Env) Assign(name string, v any) {
	for env := e; env != nil; env = env.parent {
		if _, ok := env.vars[name]; ok {
			env.vars[name] = v
			return
		}
	}
	panic("interpreter bug: assignment to undeclared " + name)
}

// A shallow copy is enough: values never change in place.
func (e *Env) snapshot() (restore func()) {
	type saved struct {
		env  *Env
		vars map[string]any
	}
	var all []saved
	for env := e; env != nil; env = env.parent {
		all = append(all, saved{env, maps.Clone(env.vars)})
	}
	return func() {
		for _, s := range all {
			s.env.vars = s.vars
		}
	}
}

// copy returns a sibling Env with copies of this one's variables.
func (e *Env) copy() *Env {
	c := NewEnv(e.parent)
	for name, v := range e.vars {
		c.vars[name] = v
	}
	return c
}
