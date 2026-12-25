#!/bin/sh
# check.sh PROG: starts the server, whose three limits are 1 s, and asks it
# for whole requests and as clients that stop sending, which the server ends:
# the 10 s only stop a hung client.
d=$(mktemp -d) || exit 9
"$1" > "$d/addr" 2> "$d/err" &
pid=$!
trap 'kill $pid 2>/dev/null; rm -rf "$d"' EXIT
until [ -s "$d/addr" ]; do kill -0 $pid 2>/dev/null || { cat "$d/err"; exit 9; }; sleep 0.1; done
a=$(cat "$d/addr")
red=0

# talk NAME TEXT: sends TEXT, then nothing, until the server ends the
# connection; what the server sent is in $d/NAME. It is no curl: curl's
# telnet client on a pipe held open exits 28 (its own time limit) though
# the server closed the connection long before.
talk() {
	timeout 10 bash -c 'exec 3<>"/dev/tcp/$1/$2" && printf "$3" >&3 && cat <&3' talk "${a%:*}" "${a##*:}" "$2" > "$d/$1"
	rc=$?
	echo "$1: exit $rc (124: the server still held the connection after 10 s)"
	[ $rc -eq 0 ] || red=1
}

# a whole request is answered, its body with its head or behind it.
got=$(curl -s -m 10 "http://$a/hello")
echo "whole: $got"
[ "$got" = "/hello " ] || red=1
got=$(printf 'some text' | curl -s -m 10 -H 'Expect:' -T - "http://$a/up")
echo "chunked: $got"
[ "$got" = "/up some text" ] || red=1

# ReadHeaderTimeout: no byte, or half a head; closed with no answer.
talk silent ''
[ ! -s "$d/silent" ] || red=1
talk half-head 'GET / HTTP/1.1\r\n'
[ ! -s "$d/half-head" ] || red=1

# ReadBodyTimeout: half a body; the handler's answer, then the close.
talk half-body 'POST /p HTTP/1.1\r\nHost: x\r\nContent-Length: 8\r\n\r\n0123'
grep -a -q '^HTTP/1.1 400 ' "$d/half-body" || red=1
grep -a -q 'read: http: the connection passed its ReadBodyTimeout$' "$d/half-body" || red=1
[ $red -eq 0 ] && echo "serve-limits: ok" || { echo "serve-limits: RED"; exit 1; }
