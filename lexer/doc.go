// Package lexer turns source text into tokens.
//
// Semicolons are inserted like in Go: at a newline or the end of input, after a token that can end a
// statement (see autoSemicolon). Other whitespace and `//` comments are skipped.
//
// An error is recorded and lexing goes on: a bad character is skipped, a broken literal is returned
// as well as it could be read.
package lexer
