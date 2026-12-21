#!/bin/sh
# usage: judge-go.sh LOG PKGPATH "ALLOWED TEST NAMES" [LABEL]
# Judges ONE package's "go test" log BY NAME. Prints one line and exits 0 only when ALL hold:
#   the log exists and is not empty; exactly one verdict line (ok/FAIL) for the package; no "[build failed]" or "[setup failed]";
#   no panic and no fatal error (a test timeout is a panic); every top-level "--- FAIL" name is in ALLOWED;
#   a FAIL verdict comes with at least one named failure (a FAIL that names nothing is never excused).
# It cannot pass on an empty log, a build failure, a killed run or a timeout. Written 2026-12-09 (wf10 root) after five script errors of this family in one day.
f=$1; p=$2; allowed=" $3 "; l=${4:-$p}
[ -s "$f" ] || { echo "$l: RED :: the log is missing or empty ($f)"; exit 1; }
v=$(grep -a -c -E "^(ok|FAIL)[[:space:]]+$p([[:space:]]|\$)" "$f")
vf=$(grep -a -c -E "^FAIL[[:space:]]+$p([[:space:]]|\$)" "$f")
x=$(grep -a -c -E '\[(build|setup) failed\]|^panic: |^fatal error: ' "$f")
fl=$(grep -a -E '^--- FAIL' "$f" | awk '{print $3}' | sort -u | tr '\n' ' ')
new=""; for n in $fl; do case "$allowed" in *" $n "*) ;; *) new="$new$n " ;; esac; done
why=""
[ "$v" = 1 ] || why="$why verdict lines $v (want 1);"
[ "$x" = 0 ] || why="$why build failure, panic or timeout lines $x;"
[ -z "$new" ] || why="$why failing and NOT allowed: [$new];"
if [ "$vf" != 0 ] && [ -z "$fl" ]; then why="$why a FAIL verdict that names no test;"; fi
if [ -z "$why" ]; then echo "$l: GREEN BY NAME :: failing: [$fl] (all allowed) :: $(grep -a -E "^(ok|FAIL)[[:space:]]+$p([[:space:]]|\$)" "$f" | tr '\t' ' ' | cut -c1-110)"; exit 0; fi
echo "$l: RED ::$why failing: [$fl] :: log $f"; exit 1
