#!/bin/sh
# Temporary (NB-5A r6): prints window $2 (20 lines each) of the sanitizer
# report of running $1, each line prefixed so mac-nativert.sh shows it;
# window 0 is the 20 lines the program printed before the report.
bin=$1
win=$2
./$bin > diag.out 2>&1
echo "Error status $?"
awk '/WARNING: |ERROR: |SEGV|^==[0-9]+==/{p=1} p' diag.out | grep -v '^x\[' > diag.rep
if [ "$win" = 0 ]; then
  awk '/WARNING: |ERROR: |SEGV|^==[0-9]+==/{exit} {print}' diag.out | tail -20 | cut -c1-240 | sed 's/^/Error /'
  exit 0
fi
from=$(( (win - 1) * 20 + 1 ))
to=$(( win * 20 ))
sed -n "${from},${to}p" diag.rep | cut -c1-240 | sed 's/^/Error /'
