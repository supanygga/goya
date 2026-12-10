// External test package: uses goya only through its public API, like a real caller would.
// The programs themselves live in files: examples/*.goya must run and print what their
// `// Output:` block says; testdata/errors/*.goya must fail as their `// Error:` line says.
package goya_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/goya"
	"github.com/supanygga/goya/errs"
)

// TestExamples runs every examples/*.goya. The expected output is the comment block after
// `// Output:` at the end of the file, compared like Go's own Examples: leading and trailing
// blank space of the whole output and trailing spaces of each line are ignored.
func TestExamples(t *testing.T) {
	for _, file := range glob(t, "examples/*.goya") {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src := readFile(t, file)
			_, block, ok := strings.Cut(src, "// Output:")
			require.True(t, ok, "no // Output: block")

			var out strings.Builder
			g := &goya.Interpreter{Stdin: strings.NewReader(inputBlock(src)), Stdout: &out}
			require.NoError(t, g.Run(src))
			assert.Equal(t, normalize(uncomment(block)), normalize(out.String()))
		})
	}
}

// TestErrors runs every testdata/errors/*.goya. Each must fail with exactly the errors its
// `// Error: line N: message` comments give, in order: that line, and a message containing that text.
func TestErrors(t *testing.T) {
	for _, file := range glob(t, "testdata/errors/*.goya") {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src := readFile(t, file)
			want := parseErrorComments(t, src)

			var stderr strings.Builder
			g := &goya.Interpreter{Stdin: strings.NewReader(inputBlock(src)), Stderr: &stderr}
			got := errorList(t, g.Run(src))
			assert.Len(t, got, len(want), "stderr:\n%s", stderr.String())
			for i := range min(len(got), len(want)) {
				assert.Equal(t, want[i].Line, got[i].Line, "error %d: %s", i+1, got[i].Msg)
				assert.Contains(t, got[i].Msg, want[i].Msg, "error %d", i+1)
				assert.Contains(t, stderr.String(), got[i].Error(), "error %d in Stderr", i+1)
			}
		})
	}
}

// errorList returns the errors in err: an errs.List (compile errors) or one *errs.Error (a runtime error).
func errorList(t *testing.T, err error) errs.List {
	t.Helper()
	var list errs.List
	if errors.As(err, &list) {
		return list
	}
	var e *errs.Error
	if errors.As(err, &e) {
		return errs.List{e}
	}
	require.Failf(t, "not a goya error", "want errs.List or *errs.Error, got %v", err)
	return nil
}

func load(t *testing.T, src string) *goya.Program {
	t.Helper()
	prog, err := (&goya.Interpreter{}).Load(src)
	require.NoError(t, err)
	return prog
}

// TestCall checks the conversion of every type in both directions.
func TestCall(t *testing.T) {
	prog := load(t, `
func twice(n int) int { return n * 2; }
func next(r rune) rune { return r + 1; }
func not(b bool) bool { return !b; }
func shout(s string) string { return s + "!"; }
func lengths(words []string) []int {
    out := []int{};
    for i := 0; i < len(words); i = i + 1 {
        out = []int{out..., len(words[i])};
    }
    return out;
}
func transpose(m [][]int) [][]int {
    out := [][]int(len(m[0]), []int(len(m)));
    for i := 0; i < len(m); i = i + 1 {
        for j := 0; j < len(m[0]); j = j + 1 {
            out[j][i] = m[i][j];
        }
    }
    return out;
}
func nothing() { }
`)
	type myString string
	tests := []struct {
		name string
		args []any
		want any
	}{
		{"twice", []any{21}, 42},
		{"twice", []any{int64(21)}, 42},
		{"twice", []any{uint8(21)}, 42},
		{"next", []any{'日'}, '旦'},
		{"next", []any{233}, rune(234)},
		{"not", []any{true}, false},
		{"shout", []any{"¡hola"}, "¡hola!"},
		{"shout", []any{myString("hi")}, "hi!"},
		{"lengths", []any{[]string{"a", "мир", "日本語", "Ελλάδα"}}, []int{1, 3, 3, 6}},
		{"lengths", []any{[2]string{"ab", ""}}, []int{2, 0}},
		{"transpose", []any{[][]int64{{1, 2, 3}, {4, 5, 6}}}, [][]int{{1, 4}, {2, 5}, {3, 6}}},
		{"nothing", nil, nil},
	}
	for _, tt := range tests {
		got, err := prog.Call(tt.name, tt.args...)
		if assert.NoError(t, err, "Call(%s, %v)", tt.name, tt.args) {
			assert.Equal(t, tt.want, got, "Call(%s, %v)", tt.name, tt.args)
		}
	}
}

// TestCallErrors: every failure is a *errs.Error, never a panic.
func TestCallErrors(t *testing.T) {
	prog := load(t, `
func greet(name string) string { return "Hi, " + name; }
func apply(f func(int) int, x int) int { return f(x); }
func check(n int) int {
    if n < 0 {
        fail(sprintf("negative: %d", n));
    }
    return 10 / n;
}
`)
	tests := []struct {
		name    string
		args    []any
		wantMsg string
	}{
		{"missing", nil, "undefined function missing"},
		{"greet", nil, "wrong number of arguments in call to greet: have 0, want 1"},
		{"greet", []any{42}, "cannot use int as string value in argument 1 of greet"},
		{"greet", []any{nil}, "cannot use <nil> as string value"},
		{"apply", []any{nil, 1}, "cannot call apply from Go"},
		{"check", []any{-1}, "negative: -1"},
		{"check", []any{0}, "integer divide by zero"},
	}
	for _, tt := range tests {
		_, err := prog.Call(tt.name, tt.args...)
		var e *errs.Error
		if assert.ErrorAs(t, err, &e, "Call(%s, %v)", tt.name, tt.args) {
			assert.Contains(t, e.Msg, tt.wantMsg, "Call(%s, %v)", tt.name, tt.args)
		}
	}
}

// TestFuncMap: what's exposed, what's skipped, and how errors reach the template.
func TestFuncMap(t *testing.T) {
	prog := load(t, `
func main() { }
func say(s string) { print(s); }
func apply(f func(int) int, x int) int { return f(x); }
func price(cents int) string {
    if cents < 0 {
        fail("price must not be negative");
    }
    return sprintf("%d.%02d", cents / 100, cents % 100);
}
`)
	fm := prog.FuncMap()
	require.Len(t, fm, 1, "only price is exposed")
	require.Contains(t, fm, "price")
	assert.Equal(t, "func(interface {}) (string, error)", reflect.TypeOf(fm["price"]).String())

	tmpl := template.Must(template.New("t").Funcs(fm).Parse("{{ price . }}"))
	var out strings.Builder
	require.NoError(t, tmpl.Execute(&out, 1250))
	assert.Equal(t, "12.50", out.String())

	err := tmpl.Execute(&out, -5)
	var e *errs.Error
	if assert.ErrorAs(t, err, &e) {
		assert.Equal(t, 7, e.Line)
		assert.Equal(t, "price must not be negative", e.Msg)
	}
}

// TestLoad: main is optional with Load, errors are reported like Run's.
func TestLoad(t *testing.T) {
	_, err := (&goya.Interpreter{}).Load(`func f() int { return 1; }`)
	assert.NoError(t, err, "Load without main")

	var stderr strings.Builder
	_, err = (&goya.Interpreter{Stderr: &stderr}).Load(`func f() int { return "a"; }`)
	var e *errs.Error
	if assert.ErrorAs(t, err, &e) {
		assert.Equal(t, 1, e.Line)
		assert.Contains(t, stderr.String(), e.Msg)
	}

	_, err = (&goya.Interpreter{}).Load(`func main() int { return 1; }`)
	assert.Error(t, err, "Load accepted a main with a result")
}

// TestStdin: a loaded program reads Stdin across its calls; "\r\n" ends a line like "\n";
// without Stdin, input is empty.
func TestStdin(t *testing.T) {
	src := `
func next() string {
    if eof() {
        return "<end>"
    }
    return readln()
}
func first() rune { return getchar() }
`
	prog, err := (&goya.Interpreter{Stdin: strings.NewReader("ab\r\nc")}).Load(src)
	require.NoError(t, err)
	var got []any
	for _, name := range []string{"first", "next", "next", "next"} {
		v, err := prog.Call(name)
		require.NoError(t, err, "Call(%s)", name)
		got = append(got, v)
	}
	assert.Equal(t, []any{'a', "b", "c", "<end>"}, got)

	v, err := load(t, src).Call("first")
	require.NoError(t, err)
	assert.Equal(t, rune(-1), v, "first() without Stdin is EOF")
}

// TestLimits: MaxDepth and MaxSteps stop a runaway call with a runtime error, and each call from Go
// gets a fresh count.
func TestLimits(t *testing.T) {
	prog, err := (&goya.Interpreter{MaxDepth: 100, MaxSteps: 1000}).Load(`
func down(n int) int { return down(n + 1) }
func spin() { for { } }
func count(n int) int {
    i := 0
    for i < n { i = i + 1 }
    return i
}
`)
	require.NoError(t, err)

	tests := []struct {
		name    string
		args    []any
		wantMsg string
	}{
		{"down", []any{0}, "stack overflow: depth 100"},
		{"spin", nil, "too many steps: 1000"},
		{"count", []any{1000}, "too many steps: 1000"}, // the call and 1000 turns: 1001 steps
	}
	for _, tt := range tests {
		_, err := prog.Call(tt.name, tt.args...)
		var e *errs.Error
		if assert.ErrorAs(t, err, &e, "Call(%s, %v)", tt.name, tt.args) {
			assert.Equal(t, tt.wantMsg, e.Msg, "Call(%s, %v)", tt.name, tt.args)
		}
	}

	for range 3 {
		v, err := prog.Call("count", 999) // exactly 1000 steps, each time
		require.NoError(t, err)
		assert.Equal(t, 999, v)
	}

	v, err := load(t, `
func depth(n int) int {
    if n == 0 {
        return 0
    }
    return 1 + depth(n - 1)
}
`).Call("depth", 10_000)
	require.NoError(t, err, "zero means no limit")
	assert.Equal(t, 10_000, v)
}

// TestNesting: a tree too deep for Go's stack is a compile error, whether it's deep by brackets or by a long
// chain of operators.
func TestNesting(t *testing.T) {
	parens := func(n int) string { return strings.Repeat("(", n) + "1" + strings.Repeat(")", n) }
	sum := func(n int) string { return "1" + strings.Repeat(" + 1", n-1) }

	tests := []struct {
		name string
		expr string
		want any // nil: too deep
	}{
		{"parentheses", parens(1000), 1},
		{"sum", sum(10_000), 10_000},
		{"too many parentheses", parens(60_000), nil},
		{"too long a sum", sum(60_000), nil},
	}
	for _, tt := range tests {
		prog, err := (&goya.Interpreter{}).Load("func f() int { return " + tt.expr + " }")
		if tt.want == nil {
			var e *errs.Error
			if assert.ErrorAs(t, err, &e, tt.name) {
				assert.Equal(t, 1, e.Line, tt.name)
				assert.Equal(t, "too deeply nested: more than 50000 levels", e.Msg, tt.name)
			}
			continue
		}
		require.NoError(t, err, tt.name)
		v, err := prog.Call("f")
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.want, v, tt.name)
	}
}

func glob(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(pattern)
	require.NoError(t, err)
	require.NotEmpty(t, files, "no files match %s", pattern)
	return files
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	require.NoError(t, err)
	return strings.ReplaceAll(string(b), "\r\n", "\n") // a Windows checkout may have CRLF
}

// uncomment turns "// text" lines back into "text". Only one space after // is removed,
// so leading spaces of the output itself survive.
func uncomment(block string) string {
	var lines []string
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "//")
		lines = append(lines, strings.TrimPrefix(line, " "))
	}
	return strings.Join(lines, "\n")
}

func normalize(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n")
}

// inputBlock is the program's stdin: the comment lines right after a `// Input:` line, up to the first line
// that isn't a comment, uncommented like the output block; "" if there's no such block. `//` alone is an
// empty line of input.
func inputBlock(src string) string {
	_, rest, ok := strings.Cut(src, "// Input:\n")
	if !ok {
		return ""
	}
	var lines []string
	for _, line := range strings.Split(rest, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "//") {
			break
		}
		lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "//"), " ")+"\n")
	}
	return strings.Join(lines, "")
}

// parseErrorComments reads every `// Error: line N: message` comment, in order.
func parseErrorComments(t *testing.T, src string) errs.List {
	t.Helper()
	var want errs.List
	for _, line := range strings.Split(src, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// Error: line ")
		if !ok {
			continue
		}
		num, msg, ok := strings.Cut(rest, ": ")
		n, err := strconv.Atoi(num)
		require.True(t, ok && err == nil, "bad error comment %q", line)
		want = append(want, &errs.Error{Line: n, Msg: strings.TrimSpace(msg)})
	}
	require.NotEmpty(t, want, "no `// Error: line N: message` comment")
	return want
}
