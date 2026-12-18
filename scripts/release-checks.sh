#!/bin/bash
# The preflight and CI both run the complete suite, including the shuffled race run.
set -eu
exec "$(dirname "$0")/check.sh" release
