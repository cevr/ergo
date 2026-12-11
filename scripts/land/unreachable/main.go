// Command unreachable prints how many Unreachable calls the Ergo source of
// a commit, or of the working tree, holds: the count land.sh's Unreachable
// ratchet compares with main's.
//
//	unreachable [-C DIR] [REV]
//
// With REV it reads the .ergo files of that commit or tree; without, the
// working tree's tracked and untracked files (ignored ones left out), as
// 'git grep --untracked' read them. The files are those under std/,
// compiler/, modules/, examples/ and hosts/.
//
// A call is the identifier Unreachable followed by '(' as the repository's
// own scanner (internal/stage0/syntax) reads the tokens: the same text in a
// comment or inside a string literal (a raw or an interpolated one too) is
// no call. Group 505's pre-flight counted two law strings that quote
// Unreachable( as calls when the ratchet counted text.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

var roots = []string{"std", "compiler", "modules", "examples", "hosts"}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("unreachable", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the repository")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 1 {
		fmt.Fprintln(stderr, "unreachable: want at most one REV")
		return 2
	}
	var n int
	var err error
	if fl.NArg() == 1 {
		n, err = countRev(*dir, fl.Arg(0))
	} else {
		n, err = countTree(*dir)
	}
	if err != nil {
		fmt.Fprintf(stderr, "unreachable: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, n)
	return 0
}

// calls counts the Unreachable calls of one source: the identifier
// followed by '(', and not the name of a func declaration (std/prelude's
// extern of it).
func calls(src string) int {
	n := 0
	prev2, prev := "", ""
	for _, line := range strings.Split(syntax.TokenText(src), "\n") {
		if line == "( \"(\"" && prev == "IDENT \"Unreachable\"" && prev2 != "func \"func\"" {
			n++
		}
		prev2, prev = prev, line
	}
	return n
}

func ergoFile(name string) bool {
	if !strings.HasSuffix(name, ".ergo") {
		return false
	}
	for _, r := range roots {
		if strings.HasPrefix(name, r+"/") {
			return true
		}
	}
	return false
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out, nil
}

func names(out []byte) []string {
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if ergoFile(f) {
			files = append(files, f)
		}
	}
	return files
}

// countTree counts the working tree's tracked and untracked files.
func countTree(dir string) (int, error) {
	out, err := git(dir, append([]string{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, roots...)...)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range names(out) {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f)))
		if os.IsNotExist(err) {
			continue // a tracked file the worktree deleted
		}
		if err != nil {
			return 0, err
		}
		n += calls(string(data))
	}
	return n, nil
}

// countRev counts the files of the commit or tree rev, read through one
// 'git cat-file --batch'.
func countRev(dir, rev string) (int, error) {
	out, err := git(dir, append([]string{"ls-tree", "-r", "-z", "--name-only", rev, "--"}, roots...)...)
	if err != nil {
		return 0, err
	}
	files := names(out)
	if len(files) == 0 {
		return 0, nil
	}
	var in bytes.Buffer
	for _, f := range files {
		fmt.Fprintf(&in, "%s:%s\n", rev, f)
	}
	cmd := exec.Command("git", "--no-optional-locks", "-C", dir, "cat-file", "--batch")
	cmd.Stdin = &in
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	r := bufio.NewReader(pipe)
	n := 0
	for _, f := range files {
		head, err := r.ReadString('\n')
		if err != nil {
			return 0, fmt.Errorf("git cat-file %s:%s: %v", rev, f, err)
		}
		fields := strings.Fields(head)
		if len(fields) != 3 {
			return 0, fmt.Errorf("git cat-file %s:%s: %s", rev, f, strings.TrimSpace(head))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return 0, err
		}
		body := make([]byte, size+1) // the blob and its trailing newline
		if _, err := io.ReadFull(r, body); err != nil {
			return 0, err
		}
		if fields[1] == "blob" {
			n += calls(string(body[:size]))
		}
	}
	if err := cmd.Wait(); err != nil {
		return 0, err
	}
	return n, nil
}
