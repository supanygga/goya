// Package token defines the tokens the lexer produces.
package token

// Type is a token's kind. An operator or a keyword is its own source text; the other kinds are named
// as error messages call them.
type Type string

const (
	EOF    Type = "end of file"
	IDENT  Type = "identifier" // type names and builtins are identifiers too, like in Go
	INT    Type = "int literal"
	STRING Type = "string literal"
	CHAR   Type = "character literal"

	PLUS    Type = "+"
	MINUS   Type = "-"
	STAR    Type = "*"
	SLASH   Type = "/"
	PERCENT Type = "%"
	EQ      Type = "=="
	NE      Type = "!="
	LT      Type = "<"
	LE      Type = "<="
	GT      Type = ">"
	GE      Type = ">="
	AND     Type = "&&"
	OR      Type = "||"
	NOT     Type = "!"
	ASSIGN  Type = "="
	DEFINE  Type = ":="

	LPAREN    Type = "("
	RPAREN    Type = ")"
	LBRACE    Type = "{"
	RBRACE    Type = "}"
	LBRACK    Type = "["
	RBRACK    Type = "]"
	COLON     Type = ":"
	ELLIPSIS  Type = "..."
	DOTDOT    Type = ".."
	COMMA     Type = ","
	SEMICOLON Type = ";"

	FUNC     Type = "func"
	VAR      Type = "var"
	IF       Type = "if"
	ELSE     Type = "else"
	FOR      Type = "for"
	RETURN   Type = "return"
	BREAK    Type = "break"
	CONTINUE Type = "continue"
	SWITCH   Type = "switch"
	TRUE     Type = "true"
	FALSE    Type = "false"

	BLANK Type = "_"
)

var Keywords = map[Type]bool{
	FUNC: true, VAR: true, IF: true, ELSE: true, FOR: true,
	RETURN: true, BREAK: true, CONTINUE: true, TRUE: true, FALSE: true,
	SWITCH: true, BLANK: true,
}

// Operators holds every operator and punctuation token. "//" is not one: it starts a comment.
var Operators = map[Type]bool{
	PLUS: true, MINUS: true, STAR: true, SLASH: true, PERCENT: true,
	EQ: true, NE: true, LT: true, LE: true, GT: true, GE: true,
	AND: true, OR: true, NOT: true, ASSIGN: true, DEFINE: true,
	LPAREN: true, RPAREN: true, LBRACE: true, RBRACE: true, LBRACK: true, RBRACK: true,
	COLON: true, ELLIPSIS: true, DOTDOT: true, COMMA: true, SEMICOLON: true,
}

// String quotes operators and keywords: "expected ';', got identifier".
func (t Type) String() string {
	if Operators[t] || Keywords[t] {
		return "'" + string(t) + "'"
	}
	return string(t)
}

type Token struct {
	Type Type
	Text string // the source text; for a string literal, its contents with escapes resolved
	Line int
}
