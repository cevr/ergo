package build

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestBaseImagesHoldTheBound: after an image is built, the store's images
// (a record in go/images and its two blobs) hold at most the bound, the
// least recently used removed first with their blobs, and never the image
// just built, even when it is the oldest. Counted on files the test
// writes; no image is linked. Mutants: ft-images-newest-first,
// ft-images-keep-removed, ft-images-blobs-kept.
func TestBaseImagesHoldTheBound(t *testing.T) {
	root := t.TempDir()
	images := filepath.Join(root, "go", "images")
	blobs := filepath.Join(root, "go", "blobs")
	for _, dir := range []string{images, blobs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, size int, used time.Time) {
		t.Helper()
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, used, used); err != nil {
			t.Fatal(err)
		}
	}
	// Six images of 100 bytes (an executable of 70, a table of 30), used
	// one hour apart: key0 the least recently used.
	now := time.Now()
	for i := range 6 {
		used := now.Add(time.Duration(i-6) * time.Hour)
		exe, table := fmt.Sprintf("exe%d", i), fmt.Sprintf("table%d", i)
		write(filepath.Join(blobs, exe), 70, used)
		write(filepath.Join(blobs, table), 30, used)
		if err := os.WriteFile(filepath.Join(images, fmt.Sprintf("key%d", i)), []byte(exe+" "+table+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(images, fmt.Sprintf("key%d", i)), used, used); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(images, "key9.seen"), 0, now.Add(-10*time.Hour))
	// key0 is the one just built (the oldest record, as a slow build's
	// would be); the bound keeps three images.
	if removed := trimImages(root, 300, "key0"); removed != 3 {
		t.Errorf("removed %d images, want 3", removed)
	}
	for i, want := range []bool{true, false, false, false, true, true} {
		_, err := os.Stat(filepath.Join(images, fmt.Sprintf("key%d", i)))
		_, exeErr := os.Stat(filepath.Join(blobs, fmt.Sprintf("exe%d", i)))
		_, tableErr := os.Stat(filepath.Join(blobs, fmt.Sprintf("table%d", i)))
		if got := err == nil; got != want || (exeErr == nil) != want || (tableErr == nil) != want {
			t.Errorf("key%d: record, executable, table present %t %t %t; want %t", i, err == nil, exeErr == nil, tableErr == nil, want)
		}
	}
	if _, err := os.Stat(filepath.Join(images, "key9.seen")); err != nil {
		t.Error("the trim removed a mark that is no image")
	}
}
