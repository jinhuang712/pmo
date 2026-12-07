// Command pmo-synth writes a large synthetic project.pmo, for measuring the speed of pmo.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/synth"
)

// The modes of the folder and of the file that pmo-synth makes.
const (
	dirMode  = 0o750
	fileMode = 0o600
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: pmo-synth <dir>")
		os.Exit(2)
	}
	dir := filepath.Clean(os.Args[1])
	if err := os.MkdirAll(dir, dirMode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.pmo"), synth.Store(synth.Large), fileMode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
