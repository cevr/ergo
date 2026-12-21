cd compiler || exit 3
for l in QueueReleasesLeftValuesByTheirOwnClose CloseReleasesItsFieldsAfterItsBody; do
  CI=1 ../bin/ergo test --fresh -j 2 --law $l ./eval 2>&1 | grep -v "runs: --fresh" | tail -n 6 | cut -c1-2500
done
