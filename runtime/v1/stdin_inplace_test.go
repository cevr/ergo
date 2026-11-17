//go:build linux || darwin

package v1

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/runtime/rt"
)

// TestIOStdinReadsInPlace: a read of standard input that the host answers
// now (a regular file, a pipe with its bytes and end waiting) runs on the
// reading task, with no read goroutine (IO-STDIN: one per 64 KiB read woke
// the scheduler at every read); a pipe with nothing waiting is not ready.
func TestIOStdinReadsInPlace(t *testing.T) {
	oldIn := os.Stdin
	defer func() { os.Stdin = oldIn }()
	text := strings.Repeat("a long line, longer than one chunk ", 3*ioDefaultChunk/32) + "\nend\n"
	os.Stdin = regularStdin(t, text)
	root := rt.Root("stdin")
	if got, err := IOReadAll(root); err != nil || got != text {
		t.Fatalf("ReadAll of a file: %d bytes, %v; want %d bytes", len(got), err, len(text))
	}
	if n := stdinReader().goReads; n != 0 {
		t.Errorf("ReadAll of a file started %d read goroutines, want 0", n)
	}

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	if readyNow(pr) {
		t.Errorf("an empty pipe is ready")
	}
	os.Stdin = pr
	if _, err := pw.WriteString("one\ntwo\n"); err != nil {
		t.Fatal(err)
	}
	pw.Close()
	var lines []string
	for line := range IOLines(root) {
		lines = append(lines, line)
	}
	if strings.Join(lines, "|") != "one|two" {
		t.Errorf("Lines of a pipe: %q", lines)
	}
	if n := stdinReader().goReads; n != 0 {
		t.Errorf("Lines of a written, closed pipe started %d read goroutines, want 0", n)
	}
}

// TestIOStdinStopBetweenReads: a stop that comes while a read runs on the
// task, between two reads the host answers at once, ends it as a stop in a
// wait does: ReadAll and Lines raise the interruption and take nothing, and
// the next read gets the whole input. The stop comes at the read's first
// wait point (WhenWaiting), before its first read of the file.
func TestIOStdinStopBetweenReads(t *testing.T) {
	oldIn := os.Stdin
	defer func() { os.Stdin = oldIn }()
	text := strings.Repeat("x", 2*ioDefaultChunk) + "\nend\n"
	for _, kind := range []string{"ReadAll", "Lines"} {
		os.Stdin = regularStdin(t, text)
		root := rt.Root("stdin")
		scope := rt.NewScope(root)
		h := rt.Go(&scope, "reader", func(ct *rt.Task) (got string, err error) {
			defer rt.WhenWaiting(ct, ct.Interrupt)()
			defer func() {
				if r := recover(); r != nil {
					if r != rt.Interrupted {
						panic(r)
					}
					err = rt.Interrupted
				}
			}()
			if kind == "ReadAll" {
				return IOReadAll(ct)
			}
			for line := range IOLines(ct) {
				return line, nil
			}
			return "", nil
		})
		got, err := h.Wait()
		if !errors.Is(err, rt.Interrupted) {
			t.Errorf("%s stopped between reads: %d bytes, %v; want the interruption", kind, len(got), err)
		}
		if rest, err := IOReadAll(root); err != nil || rest != text {
			t.Errorf("%s stopped: the next ReadAll got %d bytes, %v; want all %d", kind, len(rest), err, len(text))
		}
	}
}

// regularStdin is a regular file holding text, opened for reading.
func regularStdin(t *testing.T, text string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}
