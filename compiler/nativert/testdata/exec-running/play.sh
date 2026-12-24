#!/bin/sh
# play.sh DRIVER...: play the file script on DRIVER, a program that reads the lines ergo_exec_test.c
# describes, and print its events, then the text the script's file sink got. The script names its folder
# as DIR below, in hex and inside length-prefixed requests; each run has a folder of its own, whose name
# is as long, and the events name it as DIR again, so runs beside each other agree.
#
# The file want is the events Go's twins gave on this script (runtime/v1/exec exec_start.go, commit
# 2edbe56c34), recorded with their driver before Go goes:
#   go test -c -o exec.test ./runtime/v1/exec
#   ERGO_EXEC_ORACLE=running sh play.sh "$PWD/exec.test" -test.run='^TestNativeExecOracle$' > want
# make test-exec-running holds ergo_exec.c to it.
set -eu
DIR=/tmp/ergo-exec-running.XXXXXX
script=$(cd "$(dirname "$0")" && pwd)/script
hex() { printf %s "$1" | od -An -v -tx1 | tr -d ' \n'; }
dir=$(mktemp -d "$DIR")
trap 'rm -rf "$dir"' EXIT
mkdir "$dir/root"
mkfifo "$dir/ready"
sed "s/$(hex "$DIR")/$(hex "$dir")/g" "$script" > "$dir/script"
(cd "$dir/root" && "$@") < "$dir/script" > "$dir/events"
sed "s|$dir|$DIR|g" "$dir/events"
printf 'F '
cat "$dir/sink"
