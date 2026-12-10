# REPL

The REPL works by replay. The interpreter has no way to add a statement to a running program, so for every input the REPL builds a whole new program from everything typed so far, checks it and runs it from the start, showing only the output that's new.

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
    R->>R: build the replay: every earlier input, then this one
    R->>C: check the replay
    C-->>R: errors, or Info
    R->>I: run the replay from the start
    I-->>R: output, value, or a runtime error
    alt it succeeded
        R->>U: only the output not shown before, the echoed value
        R->>R: keep the input, commit what it read to the tape
    else it failed
        R->>U: the errors
        R->>R: drop the input, as if it was never typed
    end
```

## The replay

Each input goes in a block nested inside the one before, all in one function, `$repl`:

```
>>> x := 2                    func $repl() {
>>> y := x * 21                   x := 2
>>> y                             {
                                      y := x * 21
                                      {
                                          $value := y
                                          return $value
                                      }
                                  }
                              }
```

- Nesting lets a later input see earlier variables, and also declare them again: `x := "two"` shadows the old `x` instead of failing with "no new variables".
- An expression with a value is kept as `$value := …` and returned, so the REPL can echo it, strings quoted. `$` can't appear in a name, so no input can clash with it.
- `func f(…) R {…}` becomes `var f func(…) R` plus `f = func(…) R {…}`. Declaring `f` again shadows the old one; earlier inputs keep calling the old `f`.
- A `return` typed at the top would cut every later replay short, so it's refused.

## Output and input on replay

```mermaid
flowchart LR
    prog["the replay"] -- "writes" --> out["output: drops the bytes<br/>already shown"]
    out --> screen["the terminal"]
    prog -- "reads" --> tape{"tape: recorded<br/>results left?"}
    tape -- "yes" --> recorded["give back the recorded one"]
    tape -- "no" --> real["read the terminal,<br/>record the result"]
```

The language is deterministic, so a replay makes the same calls as the first run. `output` counts the bytes the session has shown and drops that many. The `tape` records every result of `readln`, `eof` and `getchar` and gives them back in order; only past the end of the record does a read reach the terminal. That's why `x := 1` typed after `name := readln()` isn't read as the name on the next replay.

What a failed input read is not committed to the tape: the lines it consumed are gone, like its output.

## Commands

A line that starts with `:` is a command. No goya statement starts with `:`, so a command can never be code. A command is never stored in the history and never replayed.

```mermaid
flowchart TD
    c["r.command(line)"] --> which{"name?"}
    which -- ":help" --> help["print the list of commands"]
    which -- ":quit" --> quit["leave the REPL"]
    which -- ":type expr" --> typ["build the replay with a hidden<br/>$value := expr as the new input;<br/>check it, read Info.Types of expr;<br/>nothing runs"]
    which -- ":reset" --> reset["history = nil, shown = 0, a new tape"]
    which -- ":load file" --> load["read the file: functions only;<br/>then as an input typed in"]
    which -- ":export file" --> export["for each function name, in order of first<br/>appearance: its newest source; write the file"]
    which -- ":clear" --> clear["write the ANSI codes that clear the screen"]
    which -- "anything else" --> unknown["error: unknown command"]
```

For `:export`, each history entry keeps, besides its statements, the source text of every function it declared. An input that declares functions holds nothing else, so each function's text runs from its own line to the line before the next one. Tokens carry no column, so two functions on one line come out as one; accepted as rare.

- `:export` writes only functions, the newest version of each, overwriting the file. Variables, expressions and input are not written.
- `:type` runs nothing: the replay is only checked, so a call in the expression neither prints nor reads.
- `:load` of a file that holds no functions is an error; a file `:export` wrote always loads.

Back: [Go bridge](06-go-bridge.md) · [Overview](01-overview.md)
