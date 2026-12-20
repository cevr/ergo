R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
(cd compiler && ../bin/ergo-self verify mutants --fresh -k ':(http-imports-fstest) ' ../std/http 2>&1 | tail -15)
(cd std && ../bin/ergo-self verify mutants --fresh -k ':(http-imports-fstest) ' ./http 2>&1 | tail -6; echo "HTTPMUT-STD $?")
i=0
while IFS= read -r line; do
  [ -z "$line" ] && continue
  i=$((i+1))
  cd "$R"
  line=$(printf '%s' "$line" | sed 's/^systemd-run.* nice -n 19 //')
  sh -c "$line" > /tmp/acc.log 2>&1; e=$?
  tail -4 /tmp/acc.log
  echo "ACCEPT $i exit $e"
done < "$R/.acc.lines"
cd "$R"
git status --short | head
sh "$R/.done.cmd" 2>&1 | tail -6; echo "DONE $?"
git status --short | head
