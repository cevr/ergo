#!/bin/sh
# The remote call's type rule, one diagnostic row:
#   - RemoteCallFailuresAreTyped: the caller of testdata/ignores calls
#     account.Account's Deposit through its fleet client (accountfleet,
#     `ergo gen fleet`) and states a row without the two failures a remote
#     call adds, and ergo check rejects it with exactly one diagnostic,
#     S101 at ignores.ergo 12:2, naming remote.OutcomeUnknown and
#     remote.PeerUnreachable (modules/fleet/remote).
#
# Why a script and not `ergo check --want`: --want checks a fixture alone,
# as one source, so it cannot import the generated client.
#
#   sh examples/fleet/testdata/gate.sh ERGO
#
# ERGO is the checkout's ergo; run it from the repository's root.
set -u
ergo=$1
bad=0

# row DIR FILE CODE LINE COLUMN TEXT WHAT
row() {
	out=$(cd examples/fleet && "$ergo" check "./testdata/$1" 2>&1)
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

row ignores ignores.ergo S101 12 2 '{remote.OutcomeUnknown | remote.PeerUnreachable} escapes function Pay, whose error row {account.Negative} does not list it;' 'a caller that ignores the remote failures'
exit $bad
