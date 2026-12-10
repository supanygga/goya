# Go bridge

How Go code calls a goya function: directly with `Program.Call`, or from a template through `FuncMap`.

## A call from a template

```mermaid
sequenceDiagram
    participant T as text/template
    participant F as FuncMap function
    participant P as Program.Call
    participant I as Interp.Call

    T->>F: price .Cents, as Go values
    F->>P: the same arguments, as any
    P->>P: check the name, the argument count
    P->>P: fromGo: each argument into a goya value
    P->>I: goya values
    I-->>P: the result, or a runtime error
    P->>P: toGo: the result into a Go value
    P-->>F: Go value, error
    F-->>T: (R, error), and an error stops Execute
```

`FuncMap` builds each function with `reflect.MakeFunc`, with the signature `func(any, …) (R, error)`: the parameters are `any`, so a template can pass any Go integer to an `int` parameter, and `R` is the Go type of the result.

Left out of `FuncMap`: `main`, functions without a result (`template.Funcs` would panic on them), and functions that take or return functions.

## Values at the boundary

| goya | Go result | Go argument accepted |
|---|---|---|
| `int` | `int` | any integer type |
| `rune` | `rune` | any integer type |
| `bool` | `bool` | `bool` |
| `string` | `string` | any string type; invalid UTF-8 becomes U+FFFD |
| `[]T` | `[]T'`, `T'` for `T` | any slice or array whose elements convert |
| `func` | — | — |

A wrong argument is an `*errs.Error` without a line, `cannot use int as string value in argument 1 of greet`, never a panic.

## Streams

`Interpreter.Load` binds the program to `Stdout` and to `Stdin`: every call of the loaded program writes to the same `Stdout`, and reads `Stdin` on from where the last call stopped. A nil stream discards output or reads as empty.

## Concurrent calls

One loaded `Program` can be called from many goroutines at once. Everything a call changes is its own; everything `Load` made is only read:

```mermaid
flowchart LR
    g1["goroutine 1: prog.Call"] --> c1["Interp.Call: c := *in<br/>its own depth, steps, Envs"]
    g2["goroutine 2: prog.Call"] --> c2["Interp.Call: c := *in<br/>its own depth, steps, Envs"]
    c1 --> shared["shared, read only:<br/>Info, the globals, the limits"]
    c2 --> shared
    c1 --> streams["shared as they are:<br/>Stdout, the input reader"]
    c2 --> streams
```

| Held by | Changes during a call | Shared between calls |
|---|---|---|
| `Info`, the globals (builtins and top-level functions) | no | yes, read only |
| `MaxDepth`, `MaxSteps` | no | yes, read only |
| `depth`, `steps` | yes | no: each call has its own copy |
| variables | yes | no: every call makes its own Envs, and goya has no globals |
| `Stdout` | written to | yes: the host makes it safe for concurrent use, if calls run at once |
| the input reader | read from | yes, and not locked: concurrent calls must not read input |

Template functions return values and don't print, and the default streams, which read nothing and discard output, are already safe.

Back: [Interpreter](05-interpreter.md) · Next: [REPL](07-repl.md)
