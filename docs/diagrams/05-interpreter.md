# Interpreter

A tree-walking interpreter: `exec` runs a statement, `eval` computes an expression, both directly over the AST. It trusts the checker and checks no types itself.

## A call

```mermaid
flowchart TD
    callIn["Interp.Call(name, args)"] --> recov["defer: recover a runtime error"]
    recov --> copy["c := *in: a copy of the Interp,<br/>with its own depth and steps"]
    copy --> invoke["c.call"]
    invoke --> step["step: steps++;<br/>past MaxSteps: too many steps"]
    step --> enter["enter: depth++;<br/>past MaxDepth: stack overflow"]
    enter --> params["a new Env for the parameters,<br/>linked to the function's own Env"]
    params --> body["execBlock: a new Env,<br/>exec each statement"]
    body --> leave["leave: depth--"]
    leave --> how{"how did it end?"}
    how -- "return" --> value["the result"]
    how -- "fell off the end" --> none["nil: the checker made sure<br/>the function has no result"]
    body -.->|"fail: a panic with *errs.Error,<br/>from any depth"| caught["recovered in Call,<br/>returned as an error"]
```

A runtime error has to leave any number of nested calls at once, so inside the package it's a panic carrying an `*errs.Error`. `Interp.Call` is the only place that recovers it; no panic leaves the package. Any other panic is an interpreter bug and goes on.

Each statement returns a `ctrl`: it finished normally, or it ended with `return`, `break` or `continue`. A block stops at the first statement that didn't finish normally and passes that on. A switch passes on its case's `ctrl` unchanged (below).

## Limits

Both limits are fields of the `Interp`, set by `goya.Interpreter` after `interp.New`; zero means no limit. The counters live in the copy `Interp.Call` makes, so each call from Go starts at zero, and calls running at once don't share them.

| Counter | Goes up | Past the limit |
|---|---|---|
| `steps` | on every call of a goya function, and every turn of a `for` | `too many steps: N` |
| `depth` | on entering a goya function; down on leaving it | `stack overflow: depth N` |

Only calls and loops can run forever, so only they count; a builtin call doesn't. The depth is checked before the body runs, so Go's own stack never gets near its end. `leave` isn't deferred: a runtime error ends the whole call from Go anyway, copy and counters with it.

A spent limit is an ordinary runtime error: `fail` panics with an `*errs.Error`, and `Interp.Call` recovers it like any other.

The builtins are made once in `interp.New` and hold the original `Interp`, not a call's copy. No builtin calls a goya function, so none can escape the limits; a builtin that did would.

## switch

```mermaid
flowchart TD
    sw["execSwitch"] --> tag{"Tag?"}
    tag -- "yes" --> once["t = eval(Tag): once"]
    tag -- "no" --> cases
    once --> cases["each case, top to bottom"]
    cases --> isDef{"'_:'?"}
    isDef -- "yes" --> run
    isDef -- "no" --> vals["anyMatches: each value,<br/>left to right, until one matches"]
    vals -- "a match" --> run["run the body in a new Env"]
    vals -- "none" --> cases
    cases -- "no case left" --> none["nothing runs"]
    run --> pass["return the body's ctrl as it is"]
```

- `matches` compares a single value with `t` by the same code as `==`, or, with no Tag, takes the value as a `bool`. For a range it evaluates both ends: a reversed one is `runtime error: reversed range lo..hi`, otherwise it checks `lo <= t && t <= hi`.
- The body's `ctrl` goes up unchanged: `return` leaves the function, `break` and `continue` reach the enclosing `execFor`. A switch has no `ctrl` of its own.
- A switch isn't a loop, so it adds nothing to the step budget; calls in its values count as calls.

## Envs

```mermaid
flowchart BT
    blockEnv["Env of each block in the body"] --> callEnv["Env of the call: parameters"]
    callEnv --> closure["the function's Env:<br/>where it was created"]
    closure --> globals["globals: top-level functions"]
    globals --> builtins["builtins, EOF"]
```

A function value keeps the Env it was created in: for a top-level function that's the globals, for a function literal the Env around it. That's the whole of closures.

## eval

`eval` computes an expression, then applies the conversion the checker recorded for it in `Info.Convert`, if any: a rune widened to an int for an operator, an int stored into a rune. Binary operators read the operands' type from `Info.Types` to choose between `+` on ints and `+` on strings.

Values are plain Go values:

| Type | At runtime |
|---|---|
| `int` | `int64` |
| `rune` | `int32` |
| `bool` | `bool` |
| `string` | `[]rune` |
| `[]T` | `[]any` |
| `func` | `*Function`, `*Builtin`, or `nil` |

## Nothing changes in place

Strings and slices are values: assignment copies. Instead of copying on every assignment, nothing is ever changed in place. `m[i][j] = v` evaluates the indexes, then stores into `m` a changed copy of `m` holding a changed copy of `m[i]`:

```mermaid
flowchart LR
    old["m: [ row0, row1 ]"] --> newRow["copy of row1 with [j] = v"]
    newRow --> newM["copy of m with [1] = new row"]
    newM --> store["m = the new copy"]
```

So two variables can share one slice safely, and `t := s` costs nothing.

## Loop variables

Like Go 1.22: the variables a `for` declares live in an Env of the loop's own, and each iteration gets a copy of it before `post` runs. A closure made in one iteration keeps that iteration's `i`.

Back: [Checker](04-checker.md) · Next: [Go bridge](06-go-bridge.md)
