cc --version | head -1
go run ./scripts/nativert-prebuilt 2>&1 | tail -n 15; echo REGEN_EXIT $?
go run ./scripts/nativert-prebuilt -check 2>&1 | tail -n 8; echo CHECK_EXIT $?
git status --short
