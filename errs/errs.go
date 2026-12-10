// Package errs holds the interpreter's error types. Compile errors (lexer, parser, checker) are collected
// in a List and reported all at once; a runtime error is a single *Error.
package errs

import (
	"fmt"
	"strings"
)

type Error struct {
	Line int // 0 = the error belongs to no line ("function main is undeclared", a wrong argument from Go)
	Msg  string
}

func (e *Error) Error() string {
	if e.Line == 0 {
		return "Error: " + e.Msg
	}
	return fmt.Sprintf("Error at line %d: %s", e.Line, e.Msg)
}

// New returns an error at the given line.
func New(line int, format string, args ...any) *Error {
	return &Error{Line: line, Msg: fmt.Sprintf(format, args...)}
}

// List is several errors, in the order they were found (source order). It prints one per line.
// errors.As(err, &e) with e *Error finds the first one.
type List []*Error

func (l List) Error() string {
	lines := make([]string, len(l))
	for i, e := range l {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}

func (l List) Unwrap() []error {
	errs := make([]error, len(l))
	for i, e := range l {
		errs[i] = e
	}
	return errs
}

// MaxErrors: after this many errors the rest are dropped and "too many errors" is added, like Go.
const MaxErrors = 10

// Collector gathers the compile errors of one program; the lexer, parser and checker share it.
type Collector struct {
	list  List
	count int // every Add, kept ones and dropped ones
}

// Add records an error; past MaxErrors it's dropped.
func (c *Collector) Add(line int, format string, args ...any) {
	c.count++
	switch {
	case c.count <= MaxErrors:
		c.list = append(c.list, New(line, format, args...))
	case c.count == MaxErrors+1:
		c.list = append(c.list, New(line, "too many errors"))
	}
}

// Count is how many errors were added so far, dropped ones included: the parser compares counts
// to see whether a statement already has an error.
func (c *Collector) Count() int { return c.count }

// Err returns the errors as a List, or nil if there are none.
func (c *Collector) Err() error {
	if len(c.list) == 0 {
		return nil
	}
	return c.list
}
