# CHECK-MATCH-PATTERN-QUALIFIER-RESOLVES-AGAINST-IMPORTS: round 1 findings (the Ergo root on Linux, 2026-12-09T23:13Z)

Head ae731feb7d77f24b2ededad04f1d54d52c4ba021 on main 501. My own run: build, the Done (ok law UnimportedPatternQualifierIsRefused, 100 cases), lint, fmt, the package tests, check-apply, the three rows fresh (3 judged: 3 killed), residue, the std checks, the format fixpoint, the self-hosted build and scripts/linked are all green. One line is red, and it is the head's own.

## Finding 1 (a run proved it): the guard refuses a qualifier that IS imported, when the import is a file asset

`go test -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck` (the self-hosted checker against Stage 0 over the corpus) at this head, merged on main 501:

    --- FAIL: TestCompilerCheckAgrees
    testdata/check_agree.sites: 1 site count(s) grew
    S108 extra in program modules/sqlmap/...: 0 -> 6
      modules/sqlmap/sqlite/typed.ergo 67:14+16: S108 users is not a package
      (also 68:15, 102:14, 103:15, 109:14, 115:14)

On main 501 that count is 0: Stage 0 accepts the file and so did the self-hosted checker. The file imports a SQL unit, `import ./queries/users.sql`, and uses its qualifier in composite heads: `users.AddUser{Email: a, Bio: None}` (line 67), `users.ByEmailRow{...}` (68), `users.GetUser{1}` (102). The new guard in compiler/check/types/resolve.ergo headOf,

    if !e.p.Failed && q != "go" && ImportPath(e.p, q) == "" { return HNone }

asks ImportPath, which does not know a file-asset import (a path ending in a file name, bound to a unit the expander makes), so `users` resolves to nothing and compiler/check/expr/assign.ergo:4409 then says "users is not a package".

## Round 2

1. The guard asks the same thing the rest of the checker asks to decide "does THIS FILE import a qualifier q": find how a file-asset import's qualifier is recorded for the file (read how assign.ergo:4409 and the selector path resolve `users` on main 501, where it works) and use that, so a package import, an aliased import and a file-asset import all count, and a sibling file's import still does not. Do not special-case the name or the ".sql" suffix.
2. The law gains the case that would have caught this: a file that imports a file asset (or the nearest thing the law's in-memory fixture can build: say which) and uses its qualifier in a composite head and in a match pattern is NOT refused; the unimported qualifier still is. One more row: your fixed guard turned back into the ImportPath-only test, killed by that case; run it fresh once.
3. Prove it on the real file before you hand back: the self-hosted checker over modules/sqlmap/sqlite gives no S108 "is not a package" (the same way you ran the two checkers on one source in round 1; quote the command and its output). If you can run `go test -count=1 -timeout 3600s -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck` on the Mac (about 20 minutes here, 24 GiB), run it and quote its last lines; if not, say so: I run it here either way.
4. As in round 1: bin/ergo fmt on touched .ergo files; a row's from and to as fmt prints them; go run ./scripts/linked after the last source commit, its rewrite as its own commit; residue after the commit. Same branch (ember/check-match-pattern-qualifier-resolves-against-imports), new commits on ae731feb7d, no rewrite of history. Writable paths unchanged.

Hand back: the head from git rev-parse HEAD, the Done and each also-green line with its exit code, the new row and its fresh run, point 3's output, what you assumed, Left.
