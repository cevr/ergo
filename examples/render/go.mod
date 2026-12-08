module render

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/image v0.0.0
	github.com/cevr/ergo/modules/render v0.0.0
)

require golang.org/x/image v0.46.0 // indirect

replace github.com/cevr/ergo/modules/image => ../../modules/image

replace github.com/cevr/ergo/modules/render => ../../modules/render
