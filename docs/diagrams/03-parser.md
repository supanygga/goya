# Parser

Recursive descent for declarations and statements, one function per kind; Pratt for expressions. The grammar is LL(1): every decision is made on the current token alone.

## Statements and recovery

```mermaid
flowchart TD
    block["parseBlock"] --> cur{"current token"}
    cur -- "'}'" --> done["end of block"]
    cur -- "';'" --> empty["empty statement: skip"] --> cur
    cur -- "EOF" --> eofErr["error: expected '}'"]
    cur -- "anything else" --> stmt["parseStatement<br/>begin: remember the error count"]
    stmt --> kind{"first token"}
    kind -- "'{'" --> nested["parseBlock"]
    kind -- "if, for, switch" --> compound["parseIf, parseFor, parseSwitch<br/>end at their '}'"]
    kind -- "anything else" --> simple["parseSimpleStmt<br/>var, :=, =, a call, return, break, continue"]
    simple --> after{"after it"}
    after -- "';'" --> consume["consume it"]
    after -- "'}'" --> keep["leave it to the block"]
    after -- "anything else" --> skipStmt["error, then skip up to the next ';'<br/>or the block's '}'"]
    nested --> cur
    compound --> cur
    consume --> cur
    keep --> cur
    skipStmt --> cur
```

- **One error per statement.** `begin` remembers how many errors there were; `error` reports only if the statement has none yet. A missing `(` would otherwise bring a missing `)` and a bad expression with it.
- **Skipping pairs braces**, so a `;` inside a function literal doesn't end the broken statement around it.
- **A missing `{`** is reported, and the tokens up to the next `{` are skipped, unless a `;` or `}` comes first: then the block is taken as empty.
- **At the top level** only `func` is allowed; anything else is reported once and skipped up to the next top-level `func`.
- **The `;` after a `}`**, inserted by the lexer after `if {…}` at a newline, is an empty statement.

## switch

`parseSwitch` reads the expression, if the next token isn't `{`. `switch x {` is never ambiguous: goya has no struct literals, and a slice literal starts with `[`.

The body is not a block of statements. The parser has no lookahead token, so it can't tell a case from a statement before reading it: `parseCaseItem` reads first and decides after.

```mermaid
flowchart TD
    loop{"cur?"} -- "'}'" --> done["the switch ends"]
    loop -- "';'" --> skip["an empty statement"] --> loop
    loop -- "'_'" --> def["a default case: expect ':'"] --> loop
    loop -- "if, for, switch, '{', return, …" --> stmt["parseStatement:<br/>a statement of the current case"] --> loop
    loop -- "anything else" --> simple["parseSimpleStmt"]
    simple --> after{"an expression, and cur is<br/>':', ',' or '..'?"}
    after -- "yes" --> caseVals["parseCase: a new case, its values"] --> loop
    after -- "no" --> isCall{"an expression that isn't a call?"}
    isCall -- "yes" --> errColon["missing ':' after switch value"]
    isCall -- "no" --> endStmt["a statement of the current case:<br/>';' or '}' after it"] --> loop
```

- A statement while there is no case yet is `statement before the first case of a switch`.
- `parseCase` reads the values: after each one, `..` reads the upper end of a range, `,` another value, `:` starts the body. Anything else is `switch values must end with ':' or ','`.
- The lexer inserts no `;` after a comma, so a list goes on to the next line after `,`. After any other value a newline is a `;`, which ends in that error.
- `isnumber(s)` with its `:` forgotten is a call, a valid statement: the parser can't see it, and it joins the case above.

## Expressions: Pratt

```mermaid
flowchart TD
    expr["parseExpr(prec)"] --> prefix["parsePrefix<br/>literal, name, ( … ), -x, !x, func literal,<br/>[]T{…}, []T(n), string(n)"]
    prefix --> check{"the next token binds<br/>more strongly than prec?"}
    check -- "no" --> ret["return the expression"]
    check -- "yes" --> infix["parseInfix<br/>call, index, slice, or a binary operator:<br/>its right side is parseExpr(its own precedence)"]
    infix --> check
```

`_` as an operand is an error of its own: `'_' is not a name: it can only be a switch default`.

Precedence, from loosest to tightest:

| Level | Operators |
|---|---|
| or | `\|\|` |
| and | `&&` |
| compare | `== != < <= > >=` |
| sum | `+ -` |
| product | `* / %` |
| unary | `-x !x` |
| call | `f(…)` `x[i]` `x[i:j]` |

The right side of a binary operator is parsed at the operator's own level, so operators of one level group to the left: `a - b - c` is `(a - b) - c`.

## The nesting limit

The parser, the checker and the interpreter all recurse along the tree, and a Go stack overflow can't be recovered: it ends the process. So the parser counts the depth of the tree it builds and refuses one deeper than `maxNesting`, 50 000 levels: `too deeply nested: more than 50000 levels`.

- `parseBlock` and `parseExpr` each go one level deeper (`enter`) and come back when they return (`leave`).
- `parseExpr` also goes one level deeper on every turn of its loop. `1 + 1 + … + 1` is read in that loop without any recursion in the parser, but it builds a tree as deep as the sum is long, and the checker and the interpreter recurse along it.
- Past the limit the parser reports the error once and stops going deeper, so it never gets near Go's limit itself.

The checker and the interpreter only ever see trees the parser built, so they need no counter of their own.

## What comes out

`ast.Program` holds the top-level functions only. The tree is what was written: `else if` becomes an `else` block holding one `if`, a switch holds its cases with their values and bodies, and a syntax error leaves an `ast.BadExpr` in place. A program with syntax errors goes no further than the parser, so no other package ever sees a `BadExpr`.

Back: [Lexer](02-lexer.md) · Next: [Checker](04-checker.md)
