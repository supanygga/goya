# goya

[![CI](https://github.com/supanygga/goya/actions/workflows/ci.yml/badge.svg)](https://github.com/supanygga/goya/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/supanygga/goya.svg)](https://pkg.go.dev/github.com/supanygga/goya)
[![Release](https://img.shields.io/github/v/release/supanygga/goya)](https://github.com/supanygga/goya/releases/latest)

`goya` (Go You Asked for) is a small statically typed language and its interpreter, written in Go with no dependencies outside the standard library. It is the successor of Go You Didn't Ask for. It was made for short user-defined functions that Go templates call on the fly; use it however you like: call its functions from Go, run whole programs from a file, or try things in the REPL.

```go
func price(cents int) string {
    if cents < 0 {
        fail("price must not be negative")
    }
    return sprintf("%d.%02d $", cents / 100, cents % 100)
}
```

## Install

```sh
go get github.com/supanygga/goya                      # the library
go install github.com/supanygga/goya/cmd/goya@latest  # the command
```

## From Go

`Load` parses and checks a program once; `FuncMap` hands its functions to `text/template` or `html/template`.

```go
prog, err := goya.Load(src) // the price function above
if err != nil {
	log.Fatal(err) // every compile error, one per line
}
tmpl := template.Must(template.New("page").Funcs(prog.FuncMap()).Parse("Total: {{ price .Cents }}"))
tmpl.Execute(os.Stdout, map[string]int{"Cents": 2240}) // Total: 22.40 $
```

- Each function becomes `func(any, …) (R, error)`: an `int` parameter takes any Go integer, a `string` any string, a slice any slice or array whose elements convert. A runtime error or `fail(msg)` stops the template with an error.
- `prog.Call("price", 2240)` calls a function directly and returns a Go value.
- `goya.Run(src)` runs a whole program, starting at `main`. Set the streams with `&goya.Interpreter{Stdin: …, Stdout: …, Stderr: …}`, and `main`'s arguments with `Args`; the zero value reads nothing and discards output.
- Errors carry a line: `Error at line 3: undefined: y`. Compile errors come all at once, as an `errs.List`; a runtime error is one `*errs.Error`. `errors.As(err, &e)` with `e *errs.Error` works for both.
- One loaded program can be called from many goroutines at once: each call has its own variables and its own limits. The calls share the streams, so `Stdout` must then be safe for concurrent use, and concurrent calls must not read input.

## From the command line

```sh
goya hello.goya               # runs main
goya count.goya words.txt     # main(args []string) gets ["words.txt"]
goya sum.goya < numbers.txt   # with data on stdin
goya                          # the REPL
goya -version
```

```
>>> x := 2
>>> x * 21
42
>>> func sq(n int) int { return n * n }
>>> sq(x)
4
>>> :type sq
func(int) int
```

The REPL's commands: `:help`, `:quit`, `:type expr` (the type, without running anything), `:reset` (forget everything), `:load file.goya` (read a file's functions in), `:export file.goya` (write the newest version of every function typed), `:clear`.

Exit code: 0 — ok, 1 — the program failed, 2 — an unreadable file or a bad flag.

## The language at a glance

```go
func count(words []string, min int) int {
    n := 0
    for i := 0; i < len(words); i = i + 1 {
        if len(words[i]) >= min {
            n = n + 1
        }
    }
    return n
}

func kind(c rune) string {
    switch c {
    'a', 'e', 'i', 'o', 'u': return "vowel"
    'a'..'z':                return "letter"
    _:                       return "other"
    }
}

func main() {
    words := []string{"go", "templates", "café"}
    words = []string{words..., "interpreters"} // a slice grows by a literal with a spread
    s := "café"
    s[0] = 'C'                                 // strings are runes, and they can change
    printf("%d %s %c %s\n", count(words, 3), s, s[1], kind(s[1]))
}
```

- Types: `int`, `bool`, `string`, `rune`, `[]T`, `func(…) R`. Strings and slices are values: assignment copies.
- `rune` and `int` convert into each other implicitly, like in C; `len` and `s[i]` count runes, not bytes.
- `switch` has no `case` keyword and no fallthrough; values can be ranges; `_` is the default. `break` inside it leaves the enclosing `for`.
- A function with a result that can fall off its end doesn't compile: `missing return`.
- Builtins: `print`, `println`, `printf`, `sprint`, `sprintln`, `sprintf`, `len`, `fail`; for stdin `readln`, `eof`, `getchar`, `putchar`, `atoi`; `isdigit`, `isalpha`, `isspace`, `isupper`, `islower`, `toupper`, `tolower` (for any Unicode letter); the constant `EOF`.
- `;` is optional. Functions have at most one result.

## Limitations

- No floats, maps, structs, pointers, packages, `++`, multiple results, goroutines or error values.
- The limits are off by default: a runaway recursion overflows Go's stack, which can't be recovered and ends the whole process, and an endless loop hangs the call forever. Past `MaxDepth` and `MaxSteps` on the `Interpreter` a call fails with `stack overflow` or `too many steps`; run code you don't trust without them, and you get what you fucking deserve.
- goya doesn't recover Go panics: `text/template` turns one into an error, other hosts recover around `Load` and `Call` themselves.
- A program nested more than 50 000 levels deep in the source is refused when it's loaded.

## More

- **The whole language**: [docs/language.md](docs/language.md); for readers who know Go, [the differences from Go](docs/differences-from-go.md).
- **Examples**: programs by topic in [examples/](examples), each with its expected output; the Go side in [example_test.go](example_test.go).
- **How it works inside**, as diagrams:
  1. [Overview](docs/diagrams/01-overview.md): from source text to a result, and where errors stop it.
  2. [Lexer](docs/diagrams/02-lexer.md): tokens, and where a semicolon is inserted.
  3. [Parser](docs/diagrams/03-parser.md): statements, Pratt expressions, switch cases, recovery after an error, the nesting limit.
  4. [Checker](docs/diagrams/04-checker.md): scopes, types, switch, missing returns, and what it records for the interpreter.
  5. [Interpreter](docs/diagrams/05-interpreter.md): environments, values, calls, switch, limits and runtime errors.
  6. [Go bridge](docs/diagrams/06-go-bridge.md): how Go values become goya values and back, and concurrent calls.
  7. [REPL](docs/diagrams/07-repl.md): checking the session, running one input, undoing a failed one, the commands.

## License

MIT, see [LICENSE](LICENSE).
