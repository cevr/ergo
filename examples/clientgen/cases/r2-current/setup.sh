# The drift guard (EmitIsCommitted): the committed R2 slice and the
# committed generated package, which emit --check compares.
root="$1/../../../.."
cp "$root/modules/clientgen/testdata/models/r2.json" r2.json
mkdir r2
cp "$root"/modules/cloudflare/r2/*.ergo r2/
