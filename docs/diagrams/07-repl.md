# REPL

The REPL checks the whole session but runs only the new input. The checker has no way to add a statement to a checked program, so for every input the REPL builds one program from everything typed so far and checks it. The interpreter can go on where it stopped: the input runs in the environment the last one left.

## One input

```mermaid
sequenceDiagram
    participant U as user
    participant R as repl
    participant C as checker
    participant I as interp

    U->>R: lines, until the brackets balance
    R->>R: parse the input
    R->>R: function declarations become variables
    R->>R: build the session: every earlier input, then this one
    R->>C: check the session
    C-->>R: errors, or Info
    R->>I: Exec only this input, in the Env the last one left
    I-->>R: its Env, or a runtime error
    alt it succeeded
        R->>U: the echoed value, if any
        R->>R: keep the input and its Env
    else it failed
        I->>I: put back the Envs as they were
        R->>U: the errors
        R->>R: drop the input, as if it was never typed
    end
```

## The session

For the checker, each input goes in a block nested inside the one before, all in one function, `$repl`. At run time each input gets an Env nested the same way:

```
>>> x := 2                    func $repl() {
>>> y := x * 21                   x := 2
>>> y                             {
                                      y := x * 21
                                      {
                                          $value := y
                                      }
                                  }
                              }
```

- Nesting lets a later input see earlier variables, and also declare them again: `x := "two"` shadows the old `x` instead of failing with "no new variables".
- An expression with a value is kept as `$value := …`, and the REPL reads `$value` from the Env the input left to echo it, strings quoted. `$` can't appear in a name, so no input can clash with it.
- `func f(…) R {…}` becomes `var f func(…) R` plus `f = func(…) R {…}`. Declaring `f` again shadows the old one; earlier inputs keep calling the old `f`.
- A `return` typed at the top has no function to return from, so it's refused.

## A failed input

Before an input runs, `Exec` takes a snapshot of the variables of every Env from the last input's out to the globals. If the input fails, the snapshot goes back. Values never change in place (`s[0] = 9` stores a changed copy of `s`), so this undoes every assignment the input made, a function from an earlier input included; what it declared is gone with its own Env.

One hole: a variable declared inside a block of an earlier input and captured by a function lives in an Env outside that chain, so a failed input's change to it stays.

Output and input are not undone: what a failed input printed stays on the screen, and the lines it read are consumed.

## Commands

A line that starts with `:` is a command. No goya statement starts with `:`, so a command can never be code. A command is never stored in the history.

```mermaid
flowchart TD
    c["r.command(line)"] --> which{"name?"}
    which -- ":help" --> help["print the list of commands"]
    which -- ":quit" --> quit["leave the REPL"]
    which -- ":type expr" --> typ["build the session with a hidden<br/>$value := expr as the new input;<br/>check it, read Info.Types of expr;<br/>nothing runs"]
    which -- ":reset" --> reset["history = nil, env = nil"]
    which -- ":load file" --> load["read the file: functions only;<br/>then as an input typed in"]
    which -- ":export file" --> export["for each function name, in order of first<br/>appearance: its newest source; write the file"]
    which -- ":clear" --> clear["write the ANSI codes that clear the screen"]
    which -- "anything else" --> unknown["error: unknown command"]
```

For `:export`, each history entry keeps, besides its statements, the source text of every function it declared. An input that declares functions holds nothing else, so each function's text runs from its own line to the line before the next one. Tokens carry no column, so two functions on one line come out as one; accepted as rare.

- `:export` writes only functions, the newest version of each, overwriting the file. Variables, expressions and input are not written.
- `:type` runs nothing: the session is only checked, so a call in the expression neither prints nor reads.
- `:load` of a file that holds no functions is an error; a file `:export` wrote always loads.

Back: [Go bridge](06-go-bridge.md) · [Overview](01-overview.md)
