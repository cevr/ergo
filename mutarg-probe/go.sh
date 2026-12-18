#!/bin/sh
R=$(pwd)
for k in ${PROBES:-a b c c0}; do
  g=$(mktemp -d /tmp/mpgo.XXXXXX); cp $R/mutarg-probe/$k/* $g/; cp $R/mutarg-probe/main.txt $g/main.ergo
  echo "== $k go:"; (cd $g && $R/bin/ergo run . 2>&1 | tail -5)
done
