module github.com/cevr/ergo/modules/qualify

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/aws v0.0.0
	github.com/cevr/ergo/modules/infra v0.0.0
	github.com/cevr/ergo/modules/objstore v0.0.0
)

replace github.com/cevr/ergo/modules/aws => ../aws

replace github.com/cevr/ergo/modules/infra => ../infra

replace github.com/cevr/ergo/modules/objstore => ../objstore
