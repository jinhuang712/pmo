// Command pmo keeps a project's context as items in one file and writes the docs from it.
package main

import (
	"os"

	"github.com/jinhuang712/pmo/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}))
}
