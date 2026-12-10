# Checker

The checker walks the tree once, computes the type of every expression and reports type errors. It changes nothing in the tree: what it computes goes into `checker.Info`, which the interpreter reads.

## The order

```mermaid
flowchart TD
    start["checker.Check"] --> sigs["declare every function's signature<br/>in the package scope;<br/>main must be func() or func([]string)"]
    sigs --> bodies["check every body"]
    bodies --> ends["a body with a result type<br/>must end the function: terminates"]
    ends --> out{"any errors?"}
    out -- "yes" --> list["errs.List"]
    out -- "no" --> info["Info"]
```

Signatures come first, so functions can call each other in any order, recursion included.

## Scopes

Every `{}` is a scope, linked to the one around it. A name is looked up from the innermost scope outwards; an inner one may shadow an outer one, but the same name twice in one scope is an error.

```mermaid
flowchart BT
    block["a block inside the body<br/>if, for, switch case, { }"] --> body["the function body"]
    body --> params["the parameters"]
    params --> pkg["package scope<br/>top-level functions"]
    pkg --> universe["universe<br/>builtins, EOF"]
```

Which scope a name was found in decides whether it can be assigned: a variable can; a top-level function (package scope) or a builtin or `EOF` (universe) can't.

A `for` gets a scope of its own around its body, holding what its init declares. A function literal's scope is linked to where the literal is written, which is what makes closures see the variables around them.

## Every store goes through expectType

A value is stored by `var`, `=`, `s[i] =`, an argument and `return`. All of them check the value the same way:

```mermaid
flowchart TD
    store["expectType(value, want)"] --> isBad{"either type invalid?"}
    isBad -- "yes" --> silent["accept silently:<br/>the error was already reported"]
    isBad -- "no" --> same{"identical?"}
    same -- "yes" --> ok["ok"]
    same -- "no" --> ints{"both int or rune?"}
    ints -- "yes" --> conv["ok, and record the conversion<br/>in Info.Convert"]
    ints -- "no" --> err["error: cannot use value of type T as U value"]
```

An expression with an error gets the type `types.Invalid`, and every check accepts it without a word. So one mistake gives one error, not one more for every use of its result.

## Missing return

A function with a result, a function literal included, must end in a statement that ends it; otherwise the error is `missing return`, at the line of the body's `{`. `terminates` decides it from the tree alone, without running anything:

```mermaid
flowchart TD
    t["terminates(s)"] --> kind{"s is"}
    kind -- "return" --> yes["yes"]
    kind -- "a call of the builtin fail" --> yes
    kind -- "a block" --> last["its last statement terminates"]
    kind -- "if" --> both["it has else,<br/>and both branches terminate"]
    kind -- "for" --> forever["no condition,<br/>and hasBreak(body) is false"]
    kind -- "switch" --> sw["every case up to and including _:<br/>terminates, and there is a _:"]
    kind -- "anything else" --> no["no"]
```

`hasBreak` looks for a `break` that refers to the `for`: into blocks, `if` branches and switch cases, since a `break` in a switch leaves the `for`; but not into a nested `for`, whose `break`s are its own. Cases below `_:` can never run, so they don't count.

## switch

```mermaid
flowchart TD
    sw["checkSwitch"] --> hasTag{"Tag?"}
    hasTag -- "yes" --> cmp{"Tag's type is int, rune,<br/>bool or string?"}
    cmp -- "no" --> errCmp["cannot switch on a value of type T"]
    cmp -- "yes" --> cases
    errCmp --> cases
    hasTag -- "no" --> cases["each case"]
    cases --> vals{"a value is"}
    vals -- "single, no Tag" --> cond["a bool condition"]
    vals -- "single, with Tag" --> same["compared with Tag as by ==:<br/>int and rune mix, the conversion<br/>goes into Info.Convert"]
    vals -- "a range" --> rng{"Tag is int or rune,<br/>and so are both ends?"}
    rng -- "no" --> errRange["a range needs int or rune values<br/>in a switch on an int or rune"]
    rng -- "yes" --> lit{"both ends literals,<br/>and Lo > Hi?"}
    lit -- "yes" --> errRev["reversed range lo..hi"]
    lit -- "no" --> ok["ok; any other reversed range<br/>is caught at runtime"]
    cases --> body["the body: a scope of its own"]
```

`c.loops` is left alone, so `break` and `continue` in a case refer to the enclosing `for`, and outside one they give the usual `break is not in a loop`.

## What Info holds

| Field | What | Used by the interpreter for |
|---|---|---|
| `Types` | every expression's own type | the operator to apply: `+` on ints or on strings |
| `Convert` | the implicit int ↔ rune conversions | converting a value right after computing it |
| `Vars` | the type of each `var` | its zero value |
| `Funcs` | every top-level function's signature | calls from Go: argument conversion, FuncMap |

Back: [Parser](03-parser.md) · Next: [Interpreter](05-interpreter.md)
