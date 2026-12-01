// Command provenance runs the provenance analyzer over packages:
//
//	provenance -manifest internal/stage0/check/testdata/provenance-manifest.txt ./internal/stage0/check
package main

import (
	"github.com/cevr/ergo/tools/provenance"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() { singlechecker.Main(provenance.Analyzer) }
