module github.com/cevr/ergo/modules/objstore

go 1.27

toolchain go1.27.4

require github.com/cevr/ergo/modules/aws v0.0.0

require github.com/cevr/ergo/modules/cloud v0.0.0

replace github.com/cevr/ergo/modules/aws => ../aws

replace github.com/cevr/ergo/modules/cloud => ../cloud
