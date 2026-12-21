# mutant (c): two lines sharing one dirty tree: the box's tree is made once and reused, never made afresh
# file: box/item.sh
/^if \[ -e "\$t" \]; then chmod/d
/the old tree \$t could not be removed/d
s#^git clone -q --shared --no-checkout "\$HOME/ergo" "\$t" > "\$m/\$id.log" 2>&1#{ [ -d "$t/.git" ] || git clone -q --shared --no-checkout "$HOME/ergo" "$t" > "$m/$id.log" 2>\&1; }#
