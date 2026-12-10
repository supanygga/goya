package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/supanygga/goya/ast"
	"github.com/supanygga/goya/checker"
	"github.com/supanygga/goya/errs"
	"github.com/supanygga/goya/interp"
	"github.com/supanygga/goya/lexer"
	"github.com/supanygga/goya/parser"
	"github.com/supanygga/goya/token"
	"github.com/supanygga/goya/types"
)

const banner = "goya REPL. Finish with Ctrl+Z, Enter (Ctrl+D on Linux/macOS)."

const help = `:help         this list
:quit         leave the REPL
:reset        forget everything typed so far
:type expr    the type of expr; nothing runs
:export file  write the newest version of each function to file
:load file    read a file's functions into the session
:clear        clear the screen
`

// The function the session is checked as and the variable holding an echoed value. `$` can't appear in a name,
// so no input can clash with them.
const (
	replFunc  = "$repl"
	valueName = "$value"
)

// The checker can't add to a checked program, so each input is checked with all the earlier ones, nested in
// blocks so it may shadow them; only the input itself runs.
//
// A function declaration becomes a variable holding a function: `func f(…) R {…}` is `var f func(…) R;
// f = func(…) R {…}`. So declaring f again shadows the old f, and earlier inputs keep calling the old one.
type repl struct {
	history []entry // every input that succeeded
	in      *interp.Interp
	env     *interp.Env  // nil before the first input
	stdin   interp.Input // the REPL's lines and the program's input alike: `readln()` takes the next line typed
	out     *output
	stderr  io.Writer
}

type entry struct {
	stmts []ast.Stmt
	funcs []funcSrc // the functions it declared, as typed
}

type funcSrc struct{ name, src string }

func runREPL(stdin io.Reader, stdout, stderr io.Writer) {
	in := interp.NewInput(stdin)
	out := &output{w: stdout}
	r := &repl{in: interp.New(&ast.Program{}, nil, out, in), stdin: in, out: out, stderr: stderr}
	fmt.Fprintln(stdout, banner)
	for {
		src, ok := r.read()
		if !ok {
			break
		}
		switch trimmed := strings.TrimSpace(src); {
		case trimmed == "":
		case strings.HasPrefix(trimmed, ":"):
			if !r.command(trimmed) {
				return
			}
		default:
			r.eval(src)
		}
	}
	fmt.Fprintln(stdout) // the last prompt is still on the screen
}

// command returns false for :quit.
func (r *repl) command(src string) bool {
	name, arg, _ := strings.Cut(src, " ")
	switch name {
	case ":help":
		r.endLine()
		io.WriteString(r.out.w, help)
	case ":quit":
		return false
	case ":reset":
		r.history, r.env = nil, nil
	case ":type":
		r.showType(arg, src)
	case ":export":
		r.export(strings.TrimSpace(arg), src)
	case ":load":
		r.load(strings.TrimSpace(arg), src)
	case ":clear":
		io.WriteString(r.out.w, "\x1b[2J\x1b[H")
		r.out.midLine = false
	default:
		r.report(errs.New(0, "unknown command %s; :help lists them", name), src)
	}
	return true
}

func (r *repl) showType(expr, src string) {
	stmts, _, err := parseInput(expr)
	var x *ast.ExprStmt
	if err == nil && len(stmts) == 1 {
		x, _ = stmts[0].(*ast.ExprStmt)
	}
	if err == nil && x == nil {
		err = errs.New(0, ":type takes one expression")
	}
	var info *checker.Info
	if err == nil {
		info, err = checker.Check(r.program(valueOf(x.X)))
	}
	if err != nil {
		r.report(err, src)
		return
	}
	r.endLine()
	fmt.Fprintln(r.out.w, info.Types[x.X])
}

func (r *repl) load(file, src string) {
	data, err := os.ReadFile(file)
	if err == nil && !declaresFuncs(string(data)) {
		err = errs.New(0, "%s holds no functions", file)
	}
	if err != nil {
		r.report(err, src)
		return
	}
	r.eval(string(data))
}

// export writes the newest version of each function, in the order the names first appeared.
func (r *repl) export(file, src string) {
	if file == "" {
		r.report(errs.New(0, ":export takes a file name"), src)
		return
	}
	var srcs []string
	at := map[string]int{}
	for _, e := range r.history {
		for _, f := range e.funcs {
			i, ok := at[f.name]
			if !ok {
				i = len(srcs)
				at[f.name] = i
				srcs = append(srcs, "")
			}
			srcs[i] = f.src
		}
	}
	text := strings.Join(srcs, "\n\n") + "\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		r.report(err, src)
	}
}

// read reads one input: lines until brackets, parentheses and braces balance. ok is false at the end of input.
func (r *repl) read() (src string, ok bool) {
	prompt := ">>> "
	var lines []string
	for {
		r.endLine()
		io.WriteString(r.out.w, prompt)
		line, ok := r.stdin.ReadLine()
		if !ok {
			return strings.Join(lines, "\n"), len(lines) > 0
		}
		lines = append(lines, line)
		src = strings.Join(lines, "\n")
		if depth(src) <= 0 {
			return src, true
		}
		prompt = "... "
	}
}

// depth counts the brackets left open in src. Strings and comments don't count: it goes by tokens.
func depth(src string) int {
	lx := lexer.New(src, &errs.Collector{}) // errors are reported when the input is parsed
	d := 0
	for t := lx.Next(); t.Type != token.EOF; t = lx.Next() {
		switch t.Type {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			d++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			d--
		}
	}
	return d
}

// eval runs one input. A single expression with a value is echoed; anything else runs as statements.
func (r *repl) eval(src string) {
	stmts, funcs, err := parseInput(src)
	if err != nil {
		r.report(err, src)
		return
	}
	if hasReturn(stmts) {
		r.report(errs.New(0, "return outside a function"), src)
		return
	}
	if len(stmts) == 1 {
		if e, ok := stmts[0].(*ast.ExprStmt); ok && r.echo(e.X, src) {
			return
		}
	}
	info, err := checker.Check(r.program(stmts))
	if err == nil {
		err = r.run(entry{stmts, funcs}, info)
	}
	if err != nil {
		r.report(err, src)
	}
}

// echo evaluates x and prints its value. It returns false if x has no value (a call such as println(…)):
// then the input runs as an ordinary statement.
func (r *repl) echo(x ast.Expr, src string) bool {
	keep := valueOf(x)
	info, err := checker.Check(r.program(keep))
	if err != nil {
		if _, isCall := x.(*ast.CallExpr); isCall {
			return false // most likely a call with no value; if not, the statement reports the error
		}
		r.report(err, src)
		return true
	}
	if err := r.run(entry{stmts: keep}, info); err != nil {
		r.report(err, src)
		return true
	}
	v, _ := r.env.Get(valueName)
	r.endLine()
	fmt.Fprintln(r.out.w, show(v, info.Types[x]))
	return true
}

func valueOf(x ast.Expr) []ast.Stmt {
	return []ast.Stmt{&ast.DefineStmt{Pos: ast.Pos{Line: x.Lineno()}, Name: valueName, Value: x}}
}

// program nests the inputs in blocks the way Exec nests their Envs, cur innermost.
func (r *repl) program(cur []ast.Stmt) *ast.Program {
	body := &ast.BlockStmt{Stmts: cur}
	for i := len(r.history) - 1; i >= 0; i-- {
		body = &ast.BlockStmt{Stmts: append(slices.Clone(r.history[i].stmts), body)}
	}
	return &ast.Program{Funcs: []*ast.FuncDecl{{Name: replFunc, Sig: &ast.Signature{}, Body: body}}}
}

func (r *repl) run(e entry, info *checker.Info) error {
	env, err := r.in.Exec(e.stmts, r.env, info)
	if err != nil {
		return err
	}
	r.env = env
	r.history = append(r.history, e)
	return nil
}

// report prints the errors of one input to stderr. Lines count within the input; a one-line input needs none.
func (r *repl) report(err error, src string) {
	var list errs.List
	var one *errs.Error
	switch {
	case errors.As(err, &list):
	case errors.As(err, &one):
		list = errs.List{one}
	default:
		list = errs.List{{Msg: err.Error()}}
	}
	r.endLine()
	oneLine := !strings.Contains(src, "\n")
	for _, e := range list {
		if oneLine {
			e = &errs.Error{Msg: e.Msg}
		}
		fmt.Fprintln(r.stderr, e)
	}
}

// endLine starts a new line if the program's output stopped in the middle of one,
// so a prompt or a message doesn't stick to it.
func (r *repl) endLine() {
	if r.out.midLine {
		fmt.Fprintln(r.out.w)
		r.out.midLine = false
	}
}

// parseInput parses one input into statements. Function declarations become variables holding functions,
// and their source is kept; anything else is parsed as the statements of a function body.
func parseInput(src string) ([]ast.Stmt, []funcSrc, error) {
	if declaresFuncs(src) {
		prog, err := parser.Parse(src)
		if err != nil {
			return nil, nil, err
		}
		return funcsAsVars(prog.Funcs), funcSources(src, prog.Funcs), nil
	}
	// On the same line as the input's first, so line numbers stay those of the input. The newline before
	// '}' ends the input's last statement, as at the end of any line.
	prog, err := parser.Parse("func main() { " + src + "\n}")
	if err != nil {
		return nil, nil, err
	}
	if len(prog.Funcs) != 1 {
		return nil, nil, errs.New(0, "unexpected '}'") // the input closed the wrapper early
	}
	return prog.Funcs[0].Body.Stmts, nil, nil
}

// funcSources cuts each function out of src by lines, up to the next one's line: tokens carry no column.
// Two functions on one line come out wrong, and are rare.
func funcSources(src string, funcs []*ast.FuncDecl) []funcSrc {
	lines := strings.Split(src, "\n")
	out := make([]funcSrc, len(funcs))
	end := len(lines)
	for i, f := range slices.Backward(funcs) {
		start := f.Pos.Line - 1
		out[i] = funcSrc{f.Name, strings.TrimSpace(strings.Join(lines[start:end], "\n"))}
		end = start
	}
	return out
}

// declaresFuncs: the input starts with `func NAME` — a declaration, not a function literal `func(`.
func declaresFuncs(src string) bool {
	lx := lexer.New(src, &errs.Collector{})
	return lx.Next().Type == token.FUNC && lx.Next().Type == token.IDENT
}

// funcsAsVars turns `func f(…) R {…}` into `var f func(…) R; f = func(…) R {…};`. All the vars come first,
// so functions declared in one input can call each other; the var before the assignment makes recursion work.
func funcsAsVars(funcs []*ast.FuncDecl) []ast.Stmt {
	var vars, assigns []ast.Stmt
	for _, f := range funcs {
		ft := &ast.FuncType{Pos: f.Pos, Result: f.Sig.Result}
		for _, p := range f.Sig.Params {
			ft.Params = append(ft.Params, p.Type)
		}
		vars = append(vars, &ast.VarStmt{Pos: f.Pos, Name: f.Name, Type: ft})
		assigns = append(assigns, &ast.AssignStmt{
			Pos:    f.Pos,
			Target: &ast.Ident{Pos: f.Pos, Name: f.Name},
			Value:  &ast.FuncLit{Pos: f.Pos, Sig: f.Sig, Body: f.Body},
		})
	}
	return append(vars, assigns...)
}

// hasReturn: a `return` outside any function literal. At the REPL's level there is no function to return from.
func hasReturn(stmts []ast.Stmt) bool {
	for _, s := range stmts {
		switch s := s.(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BlockStmt:
			if hasReturn(s.Stmts) {
				return true
			}
		case *ast.IfStmt:
			if hasReturn(s.Body.Stmts) || s.Else != nil && hasReturn(s.Else.Stmts) {
				return true
			}
		case *ast.ForStmt:
			if hasReturn(s.Body.Stmts) {
				return true
			}
		case *ast.SwitchStmt:
			for _, cc := range s.Cases {
				if hasReturn(cc.Body.Stmts) {
					return true
				}
			}
		}
	}
	return false
}

// show formats an echoed value: like println, but strings are quoted, so "123" doesn't look like 123.
// A function shows its type, or nil.
func show(v any, t types.Type) string {
	switch t := t.(type) {
	case *types.Slice:
		xs := v.([]any)
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = show(x, t.Elem)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case *types.Func:
		if v == nil {
			return "nil"
		}
		return t.String()
	}
	if t == types.String {
		return strconv.Quote(string(v.([]rune)))
	}
	return fmt.Sprint(v) // int64, int32 (a rune prints as a number, as everywhere), bool
}

// output remembers whether the last write ended mid-line, so the next prompt starts on a line of its own.
type output struct {
	w       io.Writer
	midLine bool
}

func (o *output) Write(p []byte) (int, error) {
	if len(p) > 0 {
		o.midLine = p[len(p)-1] != '\n'
	}
	return o.w.Write(p)
}
