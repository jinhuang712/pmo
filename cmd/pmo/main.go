// Command pmo keeps a project's context as items in one file and writes the docs from it.
package main

import (
	"os"
	"runtime/debug"

	"github.com/jinhuang712/pmo/internal/cli"
)

// A run of pmo is short, and the store it reads is large next to the heap it starts with, so the collector
// is let wait until the heap is much larger than the live data, up to a limit on memory.
const (
	gcPercent   = 800
	memoryLimit = 2 << 30
)

func main() {
	debug.SetGCPercent(gcPercent)
	debug.SetMemoryLimit(memoryLimit)
	os.Exit(cli.Run(os.Args[1:], cli.Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}))
}
