// Package goya is an interpreter for a small Go-like language: the public API.
// The language: docs/language.md. Usage: example_test.go and examples/.
package goya

import (
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/supanygga/goya/checker"
	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/interp"
	"github.com/supanygga/goya/parser"
	"github.com/supanygga/goya/types"
)

// Interpreter runs programs. Like exec.Cmd: set the streams, then Run or Load.
// The zero value works: nil streams read as empty / discard.
type Interpreter struct {
	Stdin  io.Reader // readln, eof and getchar read here; a loaded Program reads it across all its calls
	Stdout io.Writer // print, println, printf write here
	Stderr io.Writer // Run and Load report errors here as text
	Args   []string  // Run passes them to main, if main takes a []string

	// The limits stop a runaway program with a runtime error; zero means no limit. A host running
	// code it doesn't trust sets both: a Go stack overflow can't be recovered and ends the process.
	MaxDepth int // goya functions called inside one another
	MaxSteps int // calls and loop iterations in one call from Go
}

// New returns an Interpreter connected to the process's own streams.
func New() *Interpreter {
	return &Interpreter{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
}

// Run executes a program on the process's own streams. Shortcut for New().Run(src).
// Errors are already printed to os.Stderr; the caller only needs the error for the exit code.
func Run(src string) error {
	return New().Run(src)
}

// Load parses and checks a program on the process's own streams. Shortcut for New().Load(src).
func Load(src string) (*Program, error) {
	return New().Load(src)
}

// Run is Load, then main: it loads src, requires a main and calls it. Each call starts fresh.
// An error is both written to Stderr (text, for people) and returned (for code): compile errors as
// Load gives them; a missing main or a runtime error as one *errs.Error. Output printed before a
// runtime error stays in Stdout. errors.As(err, &e) with e *errs.Error gets the first error either way.
func (p *Interpreter) Run(src string) error {
	prog, err := p.Load(src)
	if err != nil {
		return err // Load has reported it
	}
	main, ok := prog.funcs["main"]
	if !ok {
		return p.report(errs.New(0, "function main is undeclared"))
	}
	var args []any
	if len(main.Params) == 1 {
		args = []any{p.Args}
	}
	_, err = prog.Call("main", args...)
	return p.report(err)
}

// Load parses and checks src once, so its functions can then be called from Go: Call, FuncMap.
// main is not required, but if there is one it must be func() or func([]string). Compile errors are reported all at once,
// as an errs.List (up to errs.MaxErrors); syntax errors stop before type checking, like Go: a broken
// program's types would only give more noise. The error is also written to Stderr.
func (p *Interpreter) Load(src string) (*Program, error) {
	tree, err := parser.Parse(src)
	if err != nil {
		return nil, p.report(err)
	}
	info, err := checker.Check(tree)
	if err != nil {
		return nil, p.report(err)
	}
	in := interp.New(tree, info, p.stdout(), interp.NewInput(p.Stdin))
	in.MaxDepth, in.MaxSteps = p.MaxDepth, p.MaxSteps
	return &Program{funcs: info.Funcs, in: in}, nil
}

func (p *Interpreter) stdout() io.Writer {
	if p.Stdout == nil {
		return io.Discard
	}
	return p.Stdout
}

func (p *Interpreter) report(err error) error {
	if err != nil && p.Stderr != nil {
		fmt.Fprintln(p.Stderr, err)
	}
	return err
}

// Program is a loaded program whose functions can be called from Go.
// Calls may run concurrently. They share the streams: Stdout must then be safe for concurrent use,
// and concurrent calls must not read input.
type Program struct {
	funcs map[string]*types.Func
	in    *interp.Interp
}

// Call calls the program's function name with Go arguments and returns its result as a Go value
// (nil for a function without a result). Arguments are converted like FuncMap's: an int parameter takes
// any Go integer, a string any string, a slice any slice whose elements convert.
// An error — wrong name or arguments, a runtime error, fail(msg) — is returned as *errs.Error, not printed.
func (prog *Program) Call(name string, args ...any) (any, error) {
	ft, ok := prog.funcs[name]
	if !ok {
		return nil, errs.New(0, "undefined function %s", name)
	}
	if !convertible(ft) {
		return nil, errs.New(0, "cannot call %s from Go: it takes or returns a function", name)
	}
	if len(args) != len(ft.Params) {
		return nil, errs.New(0, "wrong number of arguments in call to %s: have %d, want %d", name, len(args), len(ft.Params))
	}
	values := make([]any, len(args))
	for i, a := range args {
		v, err := fromGo(a, ft.Params[i], fmt.Sprintf("argument %d of %s", i+1, name))
		if err != nil {
			return nil, err
		}
		values[i] = v
	}
	v, err := prog.in.Call(name, values)
	if err != nil {
		return nil, err
	}
	if ft.Result == nil {
		return nil, nil
	}
	return toGo(v, ft.Result).Interface(), nil
}

// FuncMap returns the program's functions for template.Funcs (text/template and html/template).
// Each one has the Go signature func(any, …) (R, error): parameters are converted like Call's,
// R is the Go type of the result, and an error stops the template.
// Skipped: main, functions without a result (Funcs would panic on them), and functions that take or
// return functions (a template can't pass them).
func (prog *Program) FuncMap() map[string]any {
	fm := map[string]any{}
	for name, ft := range prog.funcs {
		if name == "main" || ft.Result == nil || !convertible(ft) {
			continue
		}
		fm[name] = prog.makeFunc(name, ft)
	}
	return fm
}

var (
	anyType   = reflect.TypeFor[any]()
	errorType = reflect.TypeFor[error]()
)

// makeFunc builds a Go function func(any, …) (R, error) that calls name.
func (prog *Program) makeFunc(name string, ft *types.Func) any {
	in := make([]reflect.Type, len(ft.Params))
	for i := range in {
		in[i] = anyType
	}
	resultType := goType(ft.Result)
	fnType := reflect.FuncOf(in, []reflect.Type{resultType, errorType}, false)
	return reflect.MakeFunc(fnType, func(args []reflect.Value) []reflect.Value {
		goArgs := make([]any, len(args))
		for i, a := range args {
			goArgs[i] = a.Interface()
		}
		v, err := prog.Call(name, goArgs...)
		if err != nil {
			return []reflect.Value{reflect.Zero(resultType), reflect.ValueOf(&err).Elem()}
		}
		return []reflect.Value{reflect.ValueOf(v), reflect.Zero(errorType)}
	}).Interface()
}
