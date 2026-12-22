# go.mod names where the module ergo.dev/tn1 stands, here and in a copy the mutant judge makes.
tn1=$(cd "$1/../.." && cd "$(sed -n 's/^replace ergo.dev\/tn1 => //p' go.mod)" && pwd) || exit 1
cp -R "$tn1/testdata/vectors" .
printf 'effect.ergo\t30\tn\neffect.ergo\t32\tn\nshapes.ergo\t28\tn\n' >labels.tsv
