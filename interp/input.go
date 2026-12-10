package interp

import (
	"bufio"
	"io"
	"strings"
)

// Input is what readln, eof and getchar read from. Reading goes through calls rather than an io.Reader
// so the REPL can record each result and give it back on a replay (see cmd/goya).
type Input interface {
	ReadLine() (line string, ok bool) // a line without its "\n" or "\r\n"; ok is false at the end of input
	ReadChar() (r rune, ok bool)      // "\r\n" reads as '\n', like C's text mode; ok is false at the end
	EOF() bool                        // nothing more to read; may wait for input, as it looks ahead
}

// NewInput reads from r, buffered; nil is empty input. If r is a *bufio.Reader it is used as is,
// so its owner can go on reading from it between the program's reads (the REPL does).
func NewInput(r io.Reader) Input {
	if r == nil {
		r = strings.NewReader("")
	}
	return &reader{bufio.NewReader(r)}
}

// reader treats any read error as the end of input: the program has nothing more to read.
type reader struct{ r *bufio.Reader }

func (in *reader) ReadLine() (string, bool) {
	s, err := in.r.ReadString('\n')
	if s == "" && err != nil {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r"), true
}

func (in *reader) ReadChar() (rune, bool) {
	c, _, err := in.r.ReadRune()
	if err != nil {
		return 0, false
	}
	if c == '\r' {
		if next, _, err := in.r.ReadRune(); err == nil {
			if next == '\n' {
				return '\n', true
			}
			in.r.UnreadRune()
		}
	}
	return c, true
}

func (in *reader) EOF() bool {
	_, err := in.r.Peek(1)
	return err != nil
}
