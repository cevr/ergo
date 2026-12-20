R=$PWD
mkdir -p .licm-out
O=$R/.licm-out/final.txt
: > $O
log() { echo "$@" >> $O; }
sh .licm-base/done.cmd > .licm-out/done.txt 2>&1; log "DONE exit $?: $(tail -n 3 .licm-out/done.txt | tr '\n' '|')"
cd $R; sh -c "timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval && ../bin/ergo test --fresh -j 2 ./eval'" > .licm-out/accept1.txt 2>&1; log "ACCEPT 1 exit $?: $(tail -n 2 .licm-out/accept1.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 5400s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo-self verify mutants --check-apply ./eval'" > .licm-out/accept2.txt 2>&1; log "ACCEPT 2 exit $?: $(tail -n 2 .licm-out/accept2.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 3600s sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root .'" > .licm-out/accept3.txt 2>&1; log "ACCEPT 3 exit $?: $(tail -n 2 .licm-out/accept3.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 1800s go run ./scripts/residue" > .licm-out/accept4.txt 2>&1; log "ACCEPT 4 exit $?: $(tail -n 2 .licm-out/accept4.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 3000s go test -count=1 -timeout 0 -run '^(TestSealingIsTheVisibilityRule|TestStdOperationTypesHaveLaws|TestExternArgumentClauses|TestStdExternCallersHoldAuthority|TestStdHostProvidersHaveAuthority)\$' ./internal/stage0/check ./internal/stage0/stdlib" > .licm-out/accept5.txt 2>&1; log "ACCEPT 5 exit $?: $(tail -n 2 .licm-out/accept5.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 1800s go test -count=1 -timeout 0 -run '^TestNativeExternRowsResolve\$' ./std" > .licm-out/accept6.txt 2>&1; log "ACCEPT 6 exit $?: $(tail -n 2 .licm-out/accept6.txt | cut -c1-300 | tr '\n' '|')"
cd $R; sh -c "timeout 1800s sh -c 'go test -count=1 -timeout 0 -run \"^TestStdSnapshotIsCurrent\\\$\" ./internal/stage0front -update-std-snapshot; e=\$?; git checkout -q -- internal/stage0front/stdsnap internal/stage0front/stdsnap_gen.go; exit \$e'" > .licm-out/accept7.txt 2>&1; log "ACCEPT 7 exit $?: $(tail -n 2 .licm-out/accept7.txt | cut -c1-300 | tr '\n' '|')"
cd $R/compiler; ../bin/ergo lint ./testexec && ../bin/ergo fmt --check ./testexec && ../bin/ergo test --fresh -j 2 ./testexec > $R/.licm-out/testexec.txt 2>&1; log "TESTEXEC exit $?: $(tail -n 2 $R/.licm-out/testexec.txt | tr '\n' '|')"
cd $R/compiler; ../bin/ergo-self verify mutants --check-apply ./testexec > $R/.licm-out/ca-testexec.txt 2>&1; log "CHECKAPPLY testexec exit $?: $(tail -n 2 $R/.licm-out/ca-testexec.txt | tr '\n' '|')"
cd $R/compiler; for row in eval-member-rewrite-law-reads-self-as-the-provider eval-licence-classes-of-a-union-are-its-variants eval-generic-union-at-int-is-its-instance; do ../bin/ergo-self verify mutants --fresh -k "^$row\$" ./eval > $R/.licm-out/mut-$row.txt 2>&1; log "MUTANT $row exit $?: $(tail -n 3 $R/.licm-out/mut-$row.txt | tr '\n' '|')"; done
for row in testexec-function-claims-bind-member-laws testexec-embedded-operation-types-bind-member-laws; do ../bin/ergo-self verify mutants --fresh -k "^$row\$" ./testexec > $R/.licm-out/mut-$row.txt 2>&1; log "MUTANT $row exit $?: $(tail -n 3 $R/.licm-out/mut-$row.txt | tr '\n' '|')"; done
cd $R/compiler; cp eval/memberlaw.ergo /tmp/ml.keep
../bin/ergo test --fresh -k '^MemberlawRunsAtEachProvider$' ./eval > $R/.licm-out/kill-green.txt 2>&1; log "KILL green exit $?: $(grep -a 'law MemberlawRunsAtEachProvider' $R/.licm-out/kill-green.txt | head -1)"
sed -i 's/memberlawSubst(l.Rest, c.Self, oargs, names)/memberlawSubst(l.Rest, "", oargs, names)/' eval/memberlaw.ergo
../bin/ergo test --fresh -k '^MemberlawRunsAtEachProvider$' ./eval > $R/.licm-out/kill-red.txt 2>&1; log "KILL red exit $?: $(grep -a 'law MemberlawRunsAtEachProvider' $R/.licm-out/kill-red.txt | head -1)"
cp /tmp/ml.keep eval/memberlaw.ergo
cd $R; for spec in "std ./collections" "std ./option" "std ./core" "std ./fs" "std ./fstest" "std ./net" "modules/objstore ./file" "modules/objstore ./gcs" "modules/objstore ./memory" "modules/objstore ./s3" "modules/fleet ./objstore/fault" "modules/qualify ./stores"; do set -- $spec; tag=$(echo "$1$2" | tr '/.' '__'); (cd $1 && ERGO_STD=$R/std timeout 1500 $R/bin/ergo-self test --fresh -j 1 $2 > $R/.licm-out/$tag.final 2>&1; echo "EXIT $?" >> $R/.licm-out/$tag.final); done
cat $O
