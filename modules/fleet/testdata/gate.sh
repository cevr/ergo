#!/bin/sh
# AcknowledgeNeedsTheProof: the handler of testdata/answerearly replies
# before its write's proof, and ergo check rejects it with exactly one
# diagnostic, S102 at early.ergo 13:10, naming owner.Durable (owner.Durable
# in modules/fleet/owner/write.ergo). The row is the rule's: Durable has an
# unexported operation, so only package owner provides it, and only
# owner.Ack binds it.
#
# Why a script and not `ergo check --want`: --want checks a fixture alone,
# as one source, so it cannot import package owner, and the rule is owner's.
#
#   sh modules/fleet/testdata/gate.sh ERGO
#
# ERGO is the checkout's ergo; run it from the repository's root.
set -u
ergo=$1
out=$(cd modules/fleet && "$ergo" check ./testdata/answerearly 2>&1)
status=$?
diags=$(echo "$out" | grep -o '"code":"S[0-9]*"' | wc -l)
want='"code":"S102","file":"testdata/answerearly/early.ergo","message":"this call requires owner.Durable, which is not in the capability row of function handle and no with provides it;'
where='"line":13,"column":10'
if [ "$status" -ne 0 ] && [ "$diags" -eq 1 ] && echo "$out" | grep -qF "$want" && echo "$out" | grep -qF "$where"; then
	echo "answer before the proof: rejected, S102 at early.ergo:13:10"
	exit 0
fi
echo "answer before the proof: not rejected as wanted (exit $status, $diags diagnostics)"
echo "$out" | grep -o '"code":"[^"]*","file":"[^"]*","message":"[^"]*","span":{[^}]*}'
exit 1
