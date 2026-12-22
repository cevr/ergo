module source-not-wire

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/domain v0.0.0
	lease-sync v0.0.0
)

replace github.com/cevr/ergo/modules/domain => ../../../../../modules/domain

replace lease-sync => ../../..
