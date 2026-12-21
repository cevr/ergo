# The drift guard (EmitIsCommitted): the committed DNS slice and the
# committed generated package, which emit --check compares.
root="$1/../../../.."
cp "$root/modules/clientgen/testdata/models/dns.json" dns.json
mkdir dns
cp "$root"/modules/cloudflare/dns/*.ergo dns/
