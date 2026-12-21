#!/bin/sh
# The fleet's two type rules, each one diagnostic row:
#   - AcknowledgeNeedsTheProof: the handler of testdata/answerearly
#     replies before its write's proof, and ergo check rejects it with
#     exactly one diagnostic, S102 at early.ergo 13:10, naming
#     owner.Durable (owner.Durable in modules/fleet/owner/write.ergo). The
#     row is the rule's: Durable has an unexported operation, so only
#     package owner provides it, and only owner.Ack binds it.
#   - ForwardIsNeverReplayed: the ingress of testdata/replay sends a
#     request again after its forward came back Lost, and ergo check
#     rejects it with exactly one diagnostic, S108 at replay.ergo 16:21:
#     route.Forward takes the Request, a resource, so it cannot be used
#     again (resources R20; route.Forward in modules/fleet/route).
#
# Why a script and not `ergo check --want`: --want checks a fixture alone,
# as one source, so it cannot import packages owner and route, and the
# rules are theirs.
#
#   sh modules/fleet/testdata/gate.sh ERGO
#
# ERGO is the checkout's ergo; run it from the repository's root.
set -u
ergo=$1
bad=0

# row DIR FILE CODE LINE COLUMN TEXT WHAT
row() {
	out=$(cd modules/fleet && "$ergo" check "./testdata/$1" 2>&1)
	status=$?
	diags=$(echo "$out" | grep -o '"code":"S[0-9]*"' | wc -l)
	want="\"code\":\"$3\",\"file\":\"testdata/$1/$2\",\"message\":\"$6"
	where="\"line\":$4,\"column\":$5"
	if [ "$status" -ne 0 ] && [ "$diags" -eq 1 ] && echo "$out" | grep -qF "$want" && echo "$out" | grep -qF "$where"; then
		echo "$7: rejected, $3 at $2:$4:$5"
		return
	fi
	echo "$7: not rejected as wanted (exit $status, $diags diagnostics)"
	echo "$out" | grep -o '"code":"[^"]*","file":"[^"]*","message":"[^"]*","span":{[^}]*}'
	bad=1
}

row answerearly early.ergo S102 13 10 'this call requires owner.Durable, which is not in the capability row of function handle and no with provides it;' 'answer before the proof'
row replay replay.ergo S108 16 21 'r was handed off at 13:28 (Forward takes r) and cannot be used after that (resources R15, R20)' 'a forwarded request sent again'
exit $bad
