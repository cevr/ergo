# Luau patches

Numbered `.patch` files applied in name order by `sh native/build_luau.sh OUT` after it checks out `native/luau.pin`. They are this repository's fork of Luau, each as a `git format-patch`-style file that `git apply -p1` accepts against the pin. The series starts empty; the next units add `0001-<slug>.patch` and on.
