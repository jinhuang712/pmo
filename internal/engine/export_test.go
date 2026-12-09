package engine

import "os/exec"

// GitCmd lets the tests of package engine_test run git the way the engine does.
func GitCmd(dir string, args ...string) *exec.Cmd { return gitCmd(dir, args...) }
