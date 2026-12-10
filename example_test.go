package goya_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/supanygga/goya"
	"github.com/supanygga/goya/errs"
)

// The main use: user-defined functions called from a Go template.
// Load checks the program once (main is optional); FuncMap gives its functions to the template.
func ExampleProgram_FuncMap() {
	prog, err := goya.Load(`
func greet(name string) string {
    return "Hello, " + name + "!";
}

func total(prices []int) int {
    sum := 0;
    for i := 0; i < len(prices); i = i + 1 {
        sum = sum + prices[i];
    }
    return sum;
}

func price(cents int) string {
    if cents < 0 {
        fail("price must not be negative");
    }
    return sprintf("%d.%02d $", cents / 100, cents % 100);
}
`)
	if err != nil {
		fmt.Println(err)
		return
	}

	tmpl := template.Must(template.New("page").Funcs(prog.FuncMap()).Parse(
		"{{ greet .Name }} Total: {{ price (total .Prices) }}\n"))

	// Any Go integers fit an int parameter: here []int64 becomes []int.
	data := struct {
		Name   string
		Prices []int64
	}{"Zoë", []int64{1250, 990}}
	if err := tmpl.Execute(os.Stdout, data); err != nil {
		fmt.Println(err)
	}
	// Output:
	// Hello, Zoë! Total: 22.40 $
}

// Functions can also be called from Go directly, with Go values in and out.
func ExampleProgram_Call() {
	prog, err := goya.Load(`
func initials(words []string) string {
    s := "";
    for i := 0; i < len(words); i = i + 1 {
        s = s + string(1, words[i][0]);
    }
    return s;
}
`)
	if err != nil {
		fmt.Println(err)
		return
	}

	v, err := prog.Call("initials", []string{"Ada", "Lovelace"})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(v)

	_, err = prog.Call("initials", 42) // wrong argument type: an error, not a panic
	fmt.Println(err)
	// Output:
	// AL
	// Error: cannot use int as []string value in argument 1 of initials
}

// The simplest use: run a whole program on the process's own streams, starting at main.
func ExampleRun() {
	goya.Run(`
func main() {
    println("Hello, ", "world");
}
`)
	// Output:
	// Hello, world
}

// Set the streams you need, like exec.Cmd. Here the program's output is captured in a string.
func ExampleInterpreter_Run() {
	var out strings.Builder
	g := &goya.Interpreter{Stdout: &out}

	err := g.Run(`
func square(n int) int {
    return n * n;
}

func main() {
    for i := 1; i <= 3; i = i + 1 {
        printf("%d^2 = %d\n", i, square(i));
    }
}
`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(out.String())
	// Output:
	// 1^2 = 1
	// 2^2 = 4
	// 3^2 = 9
}

// Compile errors (syntax or type) are reported all at once, as an errs.List; a runtime error is one
// *errs.Error. Either way errors.As finds the first *errs.Error, with a line and a message.
// The text is also written to Stderr, if Stderr is set.
func ExampleInterpreter_Run_error() {
	g := &goya.Interpreter{}

	err := g.Run(`
func main() {
    var n int = "five";
    println(m);
}
`)
	fmt.Println(err)

	var e *errs.Error
	if errors.As(err, &e) {
		fmt.Println(e.Line, e.Msg)
	}
	// Output:
	// Error at line 3: cannot use value of type string as int value in variable declaration
	// Error at line 4: undefined: m
	// 3 cannot use value of type string as int value in variable declaration
}

// Output printed before a runtime error stays in Stdout.
func ExampleInterpreter_Run_runtimeError() {
	var out, stderr strings.Builder
	g := &goya.Interpreter{Stdout: &out, Stderr: &stderr}

	g.Run(`
func main() {
    var z int = 0;
    println("before");
    println(1 / z);
    println("after");
}
`)
	fmt.Print(out.String())
	fmt.Print(stderr.String())
	// Output:
	// before
	// Error at line 5: runtime error: integer divide by zero
}
