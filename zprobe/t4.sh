go clean -cache; df -h /data | tail -1
go run ./scripts/mutants -fresh -workers 2 -run '^stage0-law-clause-admitted-unchecked$' ./internal/stage0/check 2>&1 | tail -4
