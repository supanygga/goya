# Differences from Go

goya looks like Go and, where it has the same thing, behaves like Go: operators, integer division, scopes, closures, automatic semicolons, the rule that a function with a result must end in `return`. This page lists where it doesn't. The rules themselves are in [the language reference](language.md).

## Left out

| Go has | goya |
|---|---|
| packages, imports, the standard library | a program is just functions; a few [builtins](language.md#builtins) |
| global variables, constants, type declarations | only functions at the top level |
| floats, complex numbers, `byte`, sized integers | `int` (64-bit) and `rune` |
| maps, structs, pointers, arrays, interfaces | slices only |
| `nil` | no such name: a slice is never nil, an unset function can't be compared |
| multiple results, `a, b := …`, `a, b = b, a` | at most one result, one name on each side |
| the blank identifier `_` | none: with one result there is nothing to ignore; `_` is only the switch default |
| error values and `if err != nil` | none, so no `iferrnenil`; `fail(msg)` stops the program |
| `range`, `goto`, labels, `defer`, `fallthrough` | `for`, `break`, `continue`, `switch` |
| an init statement in `if` and `switch`: `if x := f(); x > 0` | a condition or a value only |
| `++`, `--`, `+=` and the other assignment operators | `x = x + 1` |
| untyped constants | every literal has one type: `1` is an `int` |
| raw strings, hex and other number literals, `_` between digits | decimal integers, strings with `\n \t \\ \"` |
| goroutines, channels | none |
| `panic`, `recover` | `fail(msg)` stops the program; it can't be caught |

## Different

| Go | goya |
|---|---|
| a string is immutable bytes; `len` and `s[i]` count bytes | a string is runes you can change: `s[i] = 'x'`; `len` and `s[i]` count characters |
| slices share memory; `append`, `make` | slices are values: assignment copies. They grow with spreads in literals, `[]int{xs..., x}`, and are built with `[]T(n)`, `[]T(n, x)` |
| no implicit conversions | `rune` and `int` convert into each other, like C: a rune is promoted to `int` in expressions, an `int` stored into a `rune` keeps its low 32 bits |
| conversions `string(r)`, `T(x)` | constructors: `string(n)`, `string(n, r)`, `[]T(n)`, `[]T(n, x)`; one character as a string is `string(1, r)` |
| `switch x { case 1, 2: … default: … }` | no `case` keyword: `1, 2: …` and `_: …`; values may be ranges, `'a'..'z'`, both ends included |
| `break` inside a `switch` leaves the switch | it leaves the enclosing `for`: a switch has no `break` of its own |
| `func main()`; the arguments are in `os.Args` | `func main()` or `func main(args []string)`, with the arguments after the file name |
| `print` and `println` write to stderr; `println` puts spaces between values | they write to standard output, values with nothing between them |
| `fmt.Printf`, `fmt.Sprintf`, … | builtins `printf`, `sprintf`, `sprint`, `sprintln` |
| no `var` in a `for` init | `for var i int = 0; …` is allowed |
| unused variables are an error | allowed |
| a runtime panic prints a stack trace | one line: `Error at line N: runtime error: …` |

## Added

- Ranges in switch cases: `0..9:`.
- Character functions from C, for any Unicode character: `isdigit`, `isalpha`, `isspace`, `isupper`, `islower`, `toupper`, `tolower`.
- Reading standard input without packages: `readln`, `eof`, `getchar`, `putchar`, `atoi`, and the constant `EOF`.
