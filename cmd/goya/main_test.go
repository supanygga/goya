package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRun covers every way to start and every exit code: 0 for a program that runs, 1 for one that fails,
// 2 for bad usage.
func TestRun(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hello.goya")
	require.NoError(t, os.WriteFile(file, []byte(`func main() { println("from file"); }`), 0o644))
	const hello = `func main() { println("from stdin"); }`
	upper := filepath.Join(t.TempDir(), "upper.goya")
	src := "func main() {\n    for c := getchar(); c != EOF; c = getchar() { putchar(toupper(c)) }\n}"
	require.NoError(t, os.WriteFile(upper, []byte(src), 0o644))
	argsFile := filepath.Join(t.TempDir(), "args.goya")
	require.NoError(t, os.WriteFile(argsFile, []byte(`func main(args []string) { println(len(args), " ", args[1]); }`), 0o644))

	tests := []struct {
		name        string
		args        []string
		stdin       string
		interactive bool // stdin is a terminal
		wantCode    int
		wantStdout  string // exact
		wantStderr  string // a fragment; "" = stderr must be empty
	}{
		{"file", []string{file}, "", false, 0, "from file\n", ""},
		{"file from a terminal", []string{file}, "", true, 0, "from file\n", ""},
		{"file reads stdin", []string{upper}, "data, café, мир\n", false, 0, "DATA, CAFÉ, МИР\n", ""},
		{"program from stdin: its input is empty", []string{"-"}, "func main() { println(eof()) }", false, 0, "true\n", ""},
		{"piped, no arguments", nil, hello, false, 0, "from stdin\n", ""},
		{"piped, -", []string{"-"}, hello, false, 0, "from stdin\n", ""},
		{"- in a terminal: a hint first", []string{"-"}, hello, true, 0, "from stdin\n", "finish with Ctrl+Z, Enter"},
		{"no arguments in a terminal: the REPL", nil, "1 + 2", true, 0, banner + "\n>>> 3\n>>> \n", ""},
		{"compile errors", []string{"-"}, `func main() { var x int = "a"; y(); }`, false, 1, "",
			"Error at line 1: cannot use value of type string as int value in variable declaration\nError at line 1: undefined: y"},
		{"runtime error", []string{"-"}, "func main() {\n    print(\"a\");\n    fail(\"boom\");\n}", false, 1, "a",
			"Error at line 3: boom"},
		{"no main", []string{"-"}, `func f() { }`, false, 1, "", "function main is undeclared"},
		{"arguments after the file go to main", []string{argsFile, "x", "y z"}, "", false, 0, "2 y z\n", ""},
		{"missing file", []string{filepath.Join(t.TempDir(), "missing.goya")}, "", false, 2, "", "goya: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr, tt.interactive)
			assert.Equal(t, tt.wantCode, code, "exit code; stderr: %q", stderr.String())
			assert.Equal(t, tt.wantStdout, stdout.String(), "stdout")
			if tt.wantStderr == "" {
				assert.Empty(t, stderr.String(), "stderr")
			} else {
				assert.Contains(t, stderr.String(), tt.wantStderr, "stderr")
			}
		})
	}
}

// TestREPL runs a whole session. The input isn't echoed (a terminal would show it), so stdout holds the
// prompts, the program's output and the echoed values; errors go to stderr.
func TestREPL(t *testing.T) {
	session := []string{
		`x := 2`,
		`x * 21`,               // an expression: its value is echoed
		`func sq(n int) int {`, // three lines: brackets aren't balanced until the last
		`    return n * n;`,
		`}`,
		`for i := 1; i <= 3; i = i + 1 { print(sq(i), " "); }`, // output without a newline: the prompt moves down
		`"123"`,                             // a string is quoted
		`[]string{"a", "b c"}`,              // in a slice too
		`y + 1`,                             // an error: the input is dropped
		`fail("boom")`,                      // a runtime error: dropped too
		`return`,                            // not allowed at the top
		`func sq(n int) int { return -n; }`, // redefined: shadows the old sq; the loop above still used the old one
		`sq(3)`,
		`x := "two"`, // := again shadows, no "no new variables"
		`x`,
		`println(x)`, // a call with no value: runs as a statement
		`func fact(n int) int { if n == 0 { return 1; } return n * fact(n - 1); }`, // recursion works
		`fact(5)`,
		`println`, // a builtin can't be a value
	}
	want := banner + "\n" +
		">>> " + // x := 2
		">>> 42\n" +
		">>> ... ... " + // func sq
		">>> 1 4 9 \n" +
		">>> \"123\"\n" +
		">>> [\"a\" \"b c\"]\n" +
		">>> " + // y + 1
		">>> " + // fail
		">>> " + // return
		">>> " + // func sq again
		">>> -3\n" +
		">>> " + // x := "two"
		">>> \"two\"\n" +
		">>> two\n" +
		">>> " + // func fact
		">>> 120\n" +
		">>> " + // println
		">>> \n" // end of input
	wantErr := "Error: undefined: y\n" +
		"Error: boom\n" +
		"Error: return outside a function\n" +
		"Error: println (built-in function) must be called\n"

	var stdout, stderr strings.Builder
	runREPL(strings.NewReader(strings.Join(session, "\n")), &stdout, &stderr)
	assert.Equal(t, want, stdout.String(), "stdout")
	assert.Equal(t, wantErr, stderr.String(), "stderr")
}

// TestREPLCommands: a line starting with ':' is a command, not code, and never enters the history.
func TestREPLCommands(t *testing.T) {
	file := filepath.Join(t.TempDir(), "funcs.goya")
	session := []string{
		`:help`,
		`x := 2`,
		`:type x`,
		`:type []string{"a"}`,
		`:type println(1)`, // no value
		`:type x := 1`,     // not an expression
		`func sq(n int) int { return n * n }`,
		`func cube(n int) int { return n * sq(n) }`,
		`func sq(n int) int { return n }`, // the newest sq is the one exported
		`:export ` + file,
		`:export`,
		`:reset`,
		`x`, // forgotten
		`:load ` + file,
		`cube(3)`, // with the loaded sq: 3 * 3
		`:clear`,
		`:bogus`,
		`:quit`,
		`1 + 1`, // never read
	}
	want := banner + "\n" +
		">>> " + help +
		">>> " + // x := 2
		">>> int\n" +
		">>> []string\n" +
		">>> " + // :type println(1)
		">>> " + // :type x := 1
		">>> >>> >>> " + // the three functions
		">>> " + // :export file
		">>> " + // :export
		">>> " + // :reset
		">>> " + // x
		">>> " + // :load
		">>> 9\n" +
		">>> \x1b[2J\x1b[H" +
		">>> " + // :bogus
		">>> " // :quit, with no newline after it
	wantErr := "Error: function call (no value) used as value\n" +
		"Error: :type takes one expression\n" +
		"Error: :export takes a file name\n" +
		"Error: undefined: x\n" +
		"Error: unknown command :bogus; :help lists them\n"

	var stdout, stderr strings.Builder
	runREPL(strings.NewReader(strings.Join(session, "\n")), &stdout, &stderr)
	assert.Equal(t, want, stdout.String(), "stdout")
	assert.Equal(t, wantErr, stderr.String(), "stderr")

	exported, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "func sq(n int) int { return n }\n\nfunc cube(n int) int { return n * sq(n) }\n", string(exported))
}

// TestREPLInput: readln takes the next line typed; later inputs don't read it again.
func TestREPLInput(t *testing.T) {
	session := strings.Join([]string{
		`name := readln()`,
		`Bob`, // the program's input, not an input to the REPL
		`name`,
		`x := 1`,
		`name + sprint(x)`,
		`readln()`, // nothing left: an error, and the REPL ends
	}, "\n")
	want := banner + "\n" +
		">>> " + // name := readln(), reads "Bob"
		">>> \"Bob\"\n" +
		">>> " + // x := 1
		">>> \"Bob1\"\n" +
		">>> " + // readln()
		">>> \n"
	var stdout, stderr strings.Builder
	runREPL(strings.NewReader(session), &stdout, &stderr)
	assert.Equal(t, want, stdout.String(), "stdout")
	assert.Equal(t, "Error: runtime error: read past end of input\n", stderr.String(), "stderr")
}

// TestREPLFailedInput: an input that fails is dropped whole: what it declared is gone, and what it changed gets
// its old value back.
func TestREPLFailedInput(t *testing.T) {
	session := []string{
		`x := 1`,
		`s := []int{1, 2}`,
		`func inc() { x = x + 1 }`, // changes x from an earlier input's Env
		`x = 2; s[0] = 9; inc(); y := 3; fail("boom")`,
		`x`,
		`s`,
		`y`,
	}
	want := banner + "\n" +
		">>> >>> >>> >>> " + // x, s, inc, the failed input
		">>> 1\n" +
		">>> [1 2]\n" +
		">>> " + // y
		">>> \n"
	var stdout, stderr strings.Builder
	runREPL(strings.NewReader(strings.Join(session, "\n")), &stdout, &stderr)
	assert.Equal(t, want, stdout.String(), "stdout")
	assert.Equal(t, "Error: boom\nError: undefined: y\n", stderr.String(), "stderr")
}

// TestREPLMultiLineError: in an input of several lines, an error keeps its line, counted within the input.
func TestREPLMultiLineError(t *testing.T) {
	var stdout, stderr strings.Builder
	runREPL(strings.NewReader("if true {\n    var s string = 1;\n}"), &stdout, &stderr)
	assert.Equal(t, "Error at line 2: cannot use value of type int as string value in variable declaration\n",
		stderr.String())
}
