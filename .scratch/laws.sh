cd compiler || exit 3
../bin/ergo fmt ./eval >/dev/null 2>&1
../bin/ergo check ./eval 2>&1 | tail -n 20
for l in ResourcesReadAcrossPackagesInAnyOrder QueueReleasesLeftValuesByTheirOwnClose CloseReleasesItsFieldsAfterItsBody QueueReleasesAtItsThreePoints ClosesFollowTheGoRoutesOrder FlowWalksOnlyWhereAResourceIs; do
  CI=1 ../bin/ergo test --fresh -j 2 --law $l ./eval 2>&1 | grep -v "runs: --fresh" | tail -n 6 | cut -c1-1500
done
