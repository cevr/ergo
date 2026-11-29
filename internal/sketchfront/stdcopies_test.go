package sketchfront

import (
	"path/filepath"
	"testing"
)

// stdNoCopy are std functions whose run-build lowering writes no copy: a
// std file, a function as the copy report names it (a method is
// Receiver.name), and why it is held there. A floor fix in std adds its
// row here.
var stdNoCopy = []struct{ file, fn, why string }{
	{"std/zlib/inflate.ergo", "bitReader.refillBits", "runs once per input word of every inflate"},
	{"std/zlib/inflate.ergo", "bitReader.readBits", "runs per header field and per slow code bit"},
	{"std/zlib/inflate.ergo", "bitReader.decodeSymbol", "runs per symbol whose code is longer than the table"},
	{"std/zlib/inflate.ergo", "bitReader.readDynamicTables", "runs per code length of every dynamic block"},
	{"std/zlib/inflate.ergo", "bitReader.decodeHuffmanBlock", "the per-symbol loop of every inflate"},
	{"std/zlib/inflate.ergo", "inflateBlocks", "runs per block; a copy of the output or the tables there is per block"},
}

// TestStdLoopsCopyNothing: the copy report (ergo inspect copies) of a
// program that calls std zlib's Inflate and Gunzip names no copy site in
// the functions of stdNoCopy. It counts copy sites, never time: a bit
// reader or Huffman table passed by value again (a deep copy of the
// compressed input per symbol, 43 G instructions per decoded megapixel
// before IMAGE-MODULE r2) is a copy site here.
func TestStdLoopsCopyNothing(t *testing.T) {
	src := `import io
import zlib

func main() fails zlib.Error needs io.Console {
	let z = zlib.Deflate("abcabcabc".Bytes())
	let out = try zlib.Inflate(z, 64)
	let g = try zlib.Gunzip(zlib.Gzip(out), 64)
	io.Console.Println(g.Text())
}
`
	a := Check(src)
	report, err := CopyReport(a, filepath.Join(t.TempDir(), "main.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, s := range report.Sites {
		seen[s.File] = true
		if s.Form != "copy" {
			continue
		}
		for _, row := range stdNoCopy {
			if s.File == row.file && s.Func == row.fn {
				t.Errorf("%s:%d:%d %s copies (%s %s: %s); it %s", s.File, s.Line, s.Column, s.Func, s.Form, s.Kind, s.Why, row.why)
			}
		}
	}
	for _, row := range stdNoCopy {
		if !seen[row.file] {
			t.Errorf("the report names no site of %s, so its rows hold nothing (%d sites)", row.file, len(report.Sites))
		}
	}
}
