R=$PWD
run() { tag=$1; (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
for p in gen metric http sql ui; do (cd $R/std && ERGO_STD=$R/std timeout 1200 $R/bin/ergo-self test --fresh -j 1 ./$p) > /tmp/c-$tag-$p 2>&1; e=$?
echo "$tag $p exit=$e ok=$(grep -a -c '^ok ' /tmp/c-$tag-$p) fail=$(grep -a -c -E '^(FAIL|DISAGREE) ' /tmp/c-$tag-$p) refused=$(grep -a -c '^REFUSED ' /tmp/c-$tag-$p) s102=$(grep -a -c 'which the checker should have refused: S102' /tmp/c-$tag-$p)"; done; }
run head
for p in gen metric http sql ui; do echo "--- head $p"; grep -a -E "^(ok|FAIL|DISAGREE|REFUSED) law (PropertyReportsTheShrunkAssert|RejectedIsNotACase|ReplayGivesTheSameDraws|ReportNamesSeedDrawsReplay|ShrinkIsLocallyMinimal|SpanDeletesARow|ServeAnswersAsGoOverThePipeNetwork|TraceAdapterPreservesRedactedAndCounts|ObservedDBAccumulatesQueriesTimingsAndErrors|ExploreEndsIdleWhenExhausted|ExploreSettlesBeforeChecking|FindingsReplay)\b" /tmp/c-head-$p | cut -c1-260; echo "-- other red, head $p"; grep -a -E "^(FAIL|DISAGREE|REFUSED) " /tmp/c-head-$p | sed -E 's/^(REFUSED|FAIL|DISAGREE) [^:]*: //' | cut -c1-90 | sort | uniq -c | sort -rn | head -4; done
cp compiler/nb2/laws/laws.ergo .nb2cap/head.ergo && cp .nb2cap/base.ergo compiler/nb2/laws/laws.ergo
run base
cp .nb2cap/head.ergo compiler/nb2/laws/laws.ergo
