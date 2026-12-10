// Package op lists the operators. The AST records which one was written;
// the checker and the interpreter decide what it means for a given type.
package op

type Op int

const (
	Add Op = iota // +   int, string
	Sub           // -   int
	Mul           // *   int
	Div           // /   int, truncates toward zero like Go
	Mod           // %   int, sign follows the dividend like Go
	Eq            // ==  int, bool, string
	Ne            // !=
	Lt            // <   int
	Le            // <=
	Gt            // >
	Ge            // >=
	Neg           // unary -   int
	Not           // unary !   bool
	And           // &&  bool, short-circuit
	Or            // ||  bool, short-circuit
)

var symbols = map[Op]string{
	Add: "+", Sub: "-", Mul: "*", Div: "/", Mod: "%",
	Eq: "==", Ne: "!=", Lt: "<", Le: "<=", Gt: ">", Ge: ">=",
	Neg: "-", Not: "!", And: "&&", Or: "||",
}

func (o Op) String() string { return symbols[o] }
