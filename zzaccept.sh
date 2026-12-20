set -u
sed -n "7p" zzaccept.lines > /tmp/zzacc.line
sh /tmp/zzacc.line; echo "ACCEPT 7 exit $?"
