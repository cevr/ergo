module fleet

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/aws v0.0.0
	github.com/cevr/ergo/modules/fleet v0.0.0
	github.com/cevr/ergo/modules/objstore v0.0.0
)

replace github.com/cevr/ergo/modules/aws => ../../modules/aws

replace github.com/cevr/ergo/modules/fleet => ../../modules/fleet

replace github.com/cevr/ergo/modules/objstore => ../../modules/objstore
