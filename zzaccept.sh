R=$PWD
i=0
while IFS= read -r line; do
  i=$((i+1))
  [ -z "$line" ] && continue
  cmd=$(printf '%s' "$line" | sed 's/^systemd-run .* nice -n 19 //')
  o=$(mktemp)
  (cd "$R" && sh -c "$cmd") > "$o" 2>&1 < /dev/null; e=$?
  echo "ACCEPT $i exit=$e"
  tail -n 4 "$o" | cut -c1-300
done < "$1"
