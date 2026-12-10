package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/supanygga/goya"
)

const (
	stdinFile = "-" // as the file name: read the program from stdin, so arguments can follow it
	hint      = "goya: reading the program from stdin; finish with Ctrl+Z, Enter (Ctrl+D on Linux/macOS)"
)

const version = "goya 0.1.0: I drive. (c) literally me"

var (
	showVersion bool
)

func init() {
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
}

func main() {
	flag.Parse()
	if showVersion {
		fmt.Println(version)
		return
	}
	os.Exit(run(flag.Args(), os.Stdin, os.Stdout, os.Stderr, isTerminal(os.Stdin)))
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// run is main without the process, so it can be tested; interactive means stdin is a terminal.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer, interactive bool) int {
	if len(args) == 0 && interactive {
		runREPL(stdin, stdout, stderr)
		return 0
	}

	file := stdinFile
	if len(args) > 0 {
		file, args = args[0], args[1:]
	}
	var src []byte
	var err error
	if file == stdinFile {
		if interactive {
			fmt.Fprintln(stderr, hint)
		}
		src, err = io.ReadAll(stdin)
	} else {
		src, err = os.ReadFile(file)
	}
	if err != nil {
		fmt.Fprintln(stderr, "goya:", err)
		return 2
	}

	g := &goya.Interpreter{Stdin: stdin, Stdout: stdout, Stderr: stderr, Args: args}
	if err := g.Run(string(src)); err != nil {
		return 1 // Run has written the errors to stderr
	}
	return 0
}
