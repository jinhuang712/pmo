// Command pmo-synth writes a large synthetic project.pmo, for measuring the speed of pmo.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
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
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("pmo-synth", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "usage: pmo-synth <dir>\nCreate a large synthetic project.pmo in <dir> without overwriting an existing file.")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		flags.Usage()
		return 2
	}
	if err := generate(filepath.Clean(flags.Arg(0))); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func generate(dir string) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile("project.pmo", os.O_CREATE|os.O_WRONLY|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	_, err = file.Write(synth.Store(synth.Large))
	return errors.Join(err, file.Close())
}
