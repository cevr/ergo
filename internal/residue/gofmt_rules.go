package residue

import (
	"bytes"
	"fmt"
	"go/format"
	"path/filepath"
	"strings"
)

// GoFilesAreFormatted holds every tracked .go file outside
// internal/linked/ and testdata/ to gofmt's formatting, test files
// included: an unformatted file is reported with the gofmt -w command
// that formats it.
func GoFilesAreFormatted(t TB) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range inputsOf([]string{"*.go", "!internal/linked/"}) {
		if missing(filepath.Join(repo, rel)) || strings.Contains("/"+filepath.ToSlash(rel), "/testdata/") {
			continue
		}
		probs := memoFile("gofmt-rule", rel, func() []string {
			src, err := readFile(filepath.Join(repo, rel))
			if err != nil {
				return []string{fmt.Sprintf("%s: %v", rel, err)}
			}
			return goFileFormatProblems(rel, src)
		})
		for _, p := range probs {
			t.Error(p)
		}
	}
}

// goFileFormatProblems reports rel when src is not the text gofmt
// prints for it.
func goFileFormatProblems(rel string, src []byte) []string {
	formatted, err := format.Source(src)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", rel, err)}
	}
	if !bytes.Equal(src, formatted) {
		return []string{fmt.Sprintf("%s: not gofmt-formatted (run gofmt -w %s)", rel, rel)}
	}
	return nil
}
