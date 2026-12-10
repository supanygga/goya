// Package interp walks a checked AST and executes it. It trusts the checker:
// a failing type assertion or a missing type here is an interpreter bug, not a user error.
package interp

import (
	"fmt"
	"io"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/checker"
	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/types"
)

type Interp struct {
	info    *checker.Info
	out     io.Writer
	input   Input
	globals *Env

	MaxDepth, MaxSteps int // set after New; zero means no limit
	depth, steps       int
}

// New prepares a checked program: output goes to out, readln, eof and getchar read from input.
// Nothing runs yet: Call runs a function.
func New(prog *ast.Program, info *checker.Info, out io.Writer, input Input) *Interp {
	in := &Interp{info: info, out: out, input: input}
	in.globals = NewEnv(in.builtins())
	for _, f := range prog.Funcs {
		in.globals.Define(f.Name, newFunction(f.Name, f.Sig, f.Body, in.globals))
	}
	return in
}

// Call runs a top-level function with our values (int64, []rune, …) and returns its result, nil if none.
// The caller guarantees the name exists and the arguments fit. A runtime error is returned as *errs.Error.
//
// Inside this package a runtime error is a panic (see fail): it has to leave any number of nested
// calls at once. Only protect recovers it.
func (in *Interp) Call(name string, args []any) (result any, err error) {
	fn, ok := in.globals.Get(name)
	if !ok {
		panic("interpreter bug: no function " + name)
	}
	c := *in // its own depth and steps, so calls may run concurrently
	err = protect(func() { result = c.call(fn, args, 0) })
	return result, err
}

// Exec runs stmts in a new Env inside env (nil: the globals) and returns it, for the next statements to run in.
// info must cover the functions stmts reach, earlier ones too. On failure the variables get their old values.
func (in *Interp) Exec(stmts []ast.Stmt, env *Env, info *checker.Info) (*Env, error) {
	if env == nil {
		env = in.globals
	}
	restore := env.snapshot()
	inner := NewEnv(env)
	c := *in
	c.info = info
	if err := protect(func() { c.execStmts(stmts, inner) }); err != nil {
		restore()
		return nil, err
	}
	return inner, nil
}

// fail raises a runtime error; protect recovers it.
func fail(line int, format string, args ...any) {
	panic(errs.New(line, format, args...))
}

// protect: any other panic is an interpreter bug and goes on.
func protect(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*errs.Error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	f()
	return nil
}

// typeOf is the static type of the value eval returns for e: an implicit conversion counts.
func (in *Interp) typeOf(e ast.Expr) types.Type {
	if t, ok := in.info.Convert[e]; ok {
		return t
	}
	t, ok := in.info.Types[e]
	if !ok {
		panic(fmt.Sprintf("checker bug: no type for %T at line %d", e, e.Lineno()))
	}
	return t
}

func (in *Interp) call(fn any, args []any, line int) any {
	switch f := fn.(type) {
	case *Builtin:
		return f.Fn(args, line)
	case *Function:
		in.step(line)
		in.enter(line)
		env := NewEnv(f.Env)
		for i, name := range f.Params {
			env.Define(name, args[i])
		}
		c := in.execBlock(f.Body, env)
		in.leave() // no defer: a runtime error ends the whole call
		if c.kind == ctrlReturn {
			return c.value
		}
		if f.HasResult {
			panic("interpreter bug: missing return at end of " + f.Name)
		}
		return nil
	case nil:
		fail(line, "runtime error: call of nil function")
	}
	panic(fmt.Sprintf("interpreter bug: call of %T", fn))
}

// enter checks the depth before the body runs, so Go's own stack never gets near its end.
func (in *Interp) enter(line int) {
	in.depth++
	if in.MaxDepth > 0 && in.depth > in.MaxDepth {
		fail(line, "stack overflow: depth %d", in.MaxDepth)
	}
}

func (in *Interp) leave() { in.depth-- }

// step counts a call or a loop iteration; only they can run forever.
func (in *Interp) step(line int) {
	in.steps++
	if in.MaxSteps > 0 && in.steps > in.MaxSteps {
		fail(line, "too many steps: %d", in.MaxSteps)
	}
}
