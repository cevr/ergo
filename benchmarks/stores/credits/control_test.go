package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestControlAgrees is the control's drift test: on every case of
// examples/credits, the control prints the Ergo program's goldens and
// exits with its status. The examples runner holds the Ergo program to
// the same goldens, so the two cannot drift apart unseen, and the bench
// case holds the receipt's workload to one answer. In process: run is
// the control's whole program, so nothing is built.
func TestControlAgrees(t *testing.T) {
	agree(t, filepath.Join("..", "..", "..", "examples", "credits", "cases"))
}

// agree runs each case folder under dir against run.
func agree(t *testing.T, dir string) {
	cases, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s holds no case", dir)
	}
	for _, c := range cases {
		t.Run(c.Name(), func(t *testing.T) {
			read := func(name string) ([]byte, bool) {
				b, err := os.ReadFile(filepath.Join(dir, c.Name(), name))
				return b, err == nil
			}
			var args []string
			if b, ok := read("args"); ok && len(b) > 0 {
				args = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			}
			stdin, _ := read("stdin")
			var stdout, stderr bytes.Buffer
			status := run(args, bytes.NewReader(stdin), &stdout, &stderr)
			want := 0
			if b, ok := read("expected.status"); ok {
				if want, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
					t.Fatal(err)
				}
			}
			if status != want {
				t.Errorf("status %d, the program's %d", status, want)
			}
			if out, _ := read("expected.out"); stdout.String() != string(out) {
				t.Errorf("stdout:\n%s\nthe program's:\n%s", stdout.String(), out)
			}
			if errText, ok := read("expected.err"); ok && stderr.String() != string(errText) {
				t.Errorf("stderr:\n%s\nthe program's:\n%s", stderr.String(), errText)
			}
		})
	}
}
