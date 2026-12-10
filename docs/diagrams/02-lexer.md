# Lexer

The parser pulls tokens one at a time with `Lexer.Next`. Each call skips spaces and comments, and either inserts a `;` or reads the next token.

```mermaid
flowchart TD
    next["Next"] --> skip["skip spaces and // comments<br/>note whether a newline was crossed"]
    skip --> auto{"crossed a newline or at the end,<br/>and the last token can end a statement?"}
    auto -- "yes" --> semi["';' with Text NewlineText<br/>on the line of the last token"]
    auto -- "no" --> first{"first character"}
    first -- "end of input" --> eof["EOF"]
    first -- "digit" --> num["INT: a run of digits"]
    first -- "letter or _" --> ident["a name"]
    ident --> kw{"a keyword, or _ alone?"}
    kw -- "yes" --> kwtok["that keyword: func, if, switch, …;<br/>_ alone is BLANK"]
    kw -- "no" --> idtok["IDENT"]
    first -- "double quote" --> str["STRING, escapes resolved"]
    first -- "single quote" --> chr["CHAR: exactly one character"]
    first -- "anything else" --> op{"longest operator that matches:<br/>3, then 2, then 1 characters:<br/>'...' before '..' before '.'"}
    op -- "found" --> optok["that operator"]
    op -- "none" --> bad["error: invalid character<br/>skip it, call Next again"]
```

## Automatic semicolons

As in Go, a newline ends a statement if the token before it can end one: a name, a literal, `true`, `false`, `_`, `)`, `]`, `}`, `break`, `continue`, `return`. `_` is in the list because it's a switch value like any other: `_` then a newline then `:` is an error, as `0` then a newline then `:` is. Anywhere else a newline is just a space, so an expression can continue on the next line after an operator or a comma.

```
x := a +       IDENT ':=' IDENT '+'           no ';' after '+'
    b          IDENT ';'                      ';' after b
f(1,           IDENT '(' INT ','              no ';' after ','
  2)           INT ')' ';'                    ';' after ')'
```

The inserted `;` has `Text` set to `lexer.NewlineText`, so the parser can report it as "newline": `expected '{', got newline`.

A comma ends no line, so a switch case's list of values goes on after it:

```
'a', 'e',      CHAR ',' CHAR ','              no ';' after ','
'i':           CHAR ':'                       one list of three values
```

## Errors

The lexer records an error in the shared `errs.Collector` and goes on, so the parser still gets a token:

- an invalid character is skipped;
- a string or a character literal broken by a newline ends there, holding what was read;
- an unknown escape such as `\u` reads as nothing; the escapes are `\n`, `\t`, `\\` and the literal's own quote.

A number is a run of digits and nothing else: in `1_000` the number ends at `1`, and `_000` is a name, so the parser reports it.

Back: [Overview](01-overview.md) · Next: [Parser](03-parser.md)
