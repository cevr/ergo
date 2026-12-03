#!/bin/sh
# update-bodies.sh: rewrite runtime/v1/files_gen.go. The writing run compares
# against the table it was compiled with, so only the second, plain run is
# the verdict.
go test -count=1 ./runtime/v1 -run '^TestBodyTableIsCurrent$' -update-bodies >/dev/null 2>&1
go test -count=1 ./runtime/v1 -run '^TestBodyTableIsCurrent$'
