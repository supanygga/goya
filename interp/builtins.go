package interp

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// eofRune is the predeclared EOF: what getchar returns at the end of input.
const eofRune = int32(-1)

// builtins returns the outermost Env: every builtin and EOF.
func (in *Interp) builtins() *Env {
	env := NewEnv(nil)
	define := func(name string, fn func(args []any, line int) any) {
		env.Define(name, &Builtin{Name: name, Fn: fn})
	}
	env.Define("EOF", eofRune)
	in.defineOutput(define)
	in.defineInput(define)
	defineChars(define)
	return env
}

type definer func(name string, fn func(args []any, line int) any)

func (in *Interp) defineOutput(define definer) {
	// Each formatter gives two builtins: `print` writes the text, `sprint` returns it.
	formatters := map[string]func(args []any) string{"print": sprint, "println": sprintln, "printf": sprintf}
	for name, format := range formatters {
		define(name, func(args []any, _ int) any {
			io.WriteString(in.out, format(args))
			return nil
		})
		define("s"+name, func(args []any, _ int) any { return []rune(format(args)) })
	}
	define("putchar", func(args []any, _ int) any {
		io.WriteString(in.out, string(rune(args[0].(int32))))
		return nil
	})
	define("len", func(args []any, _ int) any { return int64(length(args[0])) })
	define("fail", func(args []any, line int) any {
		fail(line, "%s", string(args[0].([]rune)))
		return nil
	})
}

func (in *Interp) defineInput(define definer) {
	define("readln", func(_ []any, line int) any {
		s, ok := in.input.ReadLine()
		if !ok {
			fail(line, "runtime error: read past end of input")
		}
		return []rune(s)
	})
	define("eof", func([]any, int) any { return in.input.EOF() })
	define("getchar", func([]any, int) any {
		if r, ok := in.input.ReadChar(); ok {
			return int32(r)
		}
		return eofRune
	})
	define("atoi", func(args []any, line int) any {
		s := string(args[0].([]rune))
		n, err := strconv.ParseInt(s, 10, 64)
		switch {
		case errors.Is(err, strconv.ErrRange):
			fail(line, "runtime error: integer %q out of range in atoi", s)
		case err != nil:
			fail(line, "runtime error: invalid integer %q in atoi", s)
		}
		return n
	})
}

// defineChars defines the character functions: like C's ctype, but for any Unicode character.
func defineChars(define definer) {
	tests := map[string]func(rune) bool{
		"isdigit": unicode.IsDigit, "isalpha": unicode.IsLetter, "isspace": unicode.IsSpace,
		"isupper": unicode.IsUpper, "islower": unicode.IsLower,
	}
	for name, test := range tests {
		define(name, func(args []any, _ int) any { return test(rune(args[0].(int32))) })
	}
	maps := map[string]func(rune) rune{"toupper": unicode.ToUpper, "tolower": unicode.ToLower}
	for name, mapping := range maps {
		define(name, func(args []any, _ int) any { return int32(mapping(rune(args[0].(int32)))) })
	}
}

// sprint concatenates its arguments with nothing in between.
func sprint(args []any) string {
	var sb strings.Builder
	for _, a := range args {
		sb.WriteString(format(a))
	}
	return sb.String()
}

func sprintln(args []any) string { return sprint(args) + "\n" }

// sprintf leaves the work to Go's fmt: strings and slices go as their printed text, the rest as is
// (int64, int32 for a rune, bool). So width, precision and flags behave as in C, and %c prints a rune
// as a character. The checker guarantees args[0] is a string; the format itself is assumed valid.
func sprintf(args []any) string {
	values := make([]any, len(args)-1)
	for i, a := range args[1:] {
		switch a.(type) {
		case []rune, []any:
			a = format(a)
		}
		values[i] = a
	}
	return fmt.Sprintf(string(args[0].([]rune)), values...)
}

// format prints one value: a rune as a number, like in C; a slice like Go's [1 2 3]; a function as an address.
func format(v any) string {
	switch v := v.(type) {
	case []rune:
		return string(v)
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = format(e)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case int64, int32, bool:
		return fmt.Sprint(v)
	case nil:
		return "0x0"
	default:
		return fmt.Sprintf("%p", v)
	}
}
