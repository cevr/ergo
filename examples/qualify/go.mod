module qualify

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/aws v0.0.0
	github.com/cevr/ergo/modules/cloud v0.0.0
	github.com/cevr/ergo/modules/infra v0.0.0
	github.com/cevr/ergo/modules/infra-local v0.0.0
	github.com/cevr/ergo/modules/objstore v0.0.0
	github.com/cevr/ergo/modules/qualify v0.0.0
)

replace github.com/cevr/ergo/modules/aws => ../../modules/aws

replace github.com/cevr/ergo/modules/cloud => ../../modules/cloud

replace github.com/cevr/ergo/modules/infra => ../../modules/infra

replace github.com/cevr/ergo/modules/infra-local => ../../modules/infra-local

replace github.com/cevr/ergo/modules/objstore => ../../modules/objstore

replace github.com/cevr/ergo/modules/qualify => ../../modules/qualify
