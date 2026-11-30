module fleet

go 1.27

toolchain go1.27.4

require (
	github.com/cevr/ergo/modules/aws v0.0.0
	github.com/cevr/ergo/modules/fleet v0.0.0
	github.com/cevr/ergo/modules/infra v0.0.0
	github.com/cevr/ergo/modules/objstore v0.0.0
	github.com/cevr/ergo/modules/sqlite v0.0.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.63.0 // indirect
)

replace github.com/cevr/ergo/modules/aws => ../../modules/aws

replace github.com/cevr/ergo/modules/fleet => ../../modules/fleet

replace github.com/cevr/ergo/modules/infra => ../../modules/infra

replace github.com/cevr/ergo/modules/objstore => ../../modules/objstore

replace github.com/cevr/ergo/modules/sqlite => ../../modules/sqlite
