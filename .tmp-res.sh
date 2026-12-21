go run ./scripts/residue > /tmp/opencode-res.out 2>&1; echo "RESIDUE exit $?: $(tail -n 2 /tmp/opencode-res.out | tr '\n' ' ' | cut -c1-200)"
