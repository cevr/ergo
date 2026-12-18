set -e
cd compiler
../bin/ergo fmt ./nb2/fromcheck
../bin/ergo fmt --check ./nb2/fromcheck
../bin/ergo lint ./nb2/fromcheck
../bin/ergo test --fresh -j 2 -k "(^|[.])(LayoutEqualTypeArgumentsKeepTheirOwnConstraintMethods|TenNewtypesOneInstance|RowArgInstancesKeepTypeIdentity)\$" ./nb2/fromcheck
