//go:build linux && (amd64 || arm64)

package v1

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// TestFSReadDirPageResumesAtKernelOffsets: a folder of 1500 files read
// 64 children at a time gives every name once, in pages of at most 64,
// none empty before the last; a page of one name resumes at the next.
// The fs.Pages law runs on the test disk's small folders, which one
// getdents buffer holds whole; this folder spans several buffers, so
// it reaches the resume at a kernel offset.
func TestFSReadDirPageResumesAtKernelOffsets(t *testing.T) {
	dir := t.TempDir()
	want := make([]string, 0, 1500)
	for i := range 1500 {
		name := "file-with-a-long-name-" + strconv.Itoa(i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		want = append(want, name)
	}
	slices.Sort(want)
	for _, limit := range []int{1, 64} {
		var got []string
		var from int64
		for pages := 0; ; pages++ {
			if pages > len(want)+1 {
				t.Fatalf("limit %d: no end after %d pages", limit, pages)
			}
			p, err := FSReadDirPage(dir, from, limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Children) > limit || (p.More && len(p.Children) == 0) {
				t.Fatalf("limit %d: page of %d, more %v", limit, len(p.Children), p.More)
			}
			for _, c := range p.Children {
				got = append(got, c.Name)
			}
			if !p.More {
				break
			}
			from = p.Next
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("limit %d: %d names, want %d (first difference near %v)", limit, len(got), len(want), firstDiff(got, want))
		}
	}
}

func firstDiff(a, b []string) string {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return a[i] + " vs " + b[i]
		}
	}
	return "the end"
}
