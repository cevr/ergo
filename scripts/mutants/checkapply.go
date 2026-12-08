package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cevr/ergo/scripts/mutants/anchor"
)

// formatters answers the canonical form of a source buffer. Go formats
// in-process (go/format), so internal/stage0 stays out of scripts/mutants'
// import closure; Ergo is formatted by the checkout's own binary, run as
// "ergo fmt --stdin" (nil when no binary is available to this pre-check).
type formatters struct {
	Ergo func([]byte) ([]byte, error)
}

var (
	// errNoFormatter says the file's kind has no formatter here (a C row).
	errNoFormatter = errors.New("no formatter for this file kind")
	// errNoErgo says no ergo binary is available to format .ergo rows.
	errNoErgo = errors.New("no ergo binary")
)

// format answers src's canonical form, or why the formatter cannot print
// it.
func (f formatters) format(file string, src []byte) ([]byte, error) {
	switch {
	case strings.HasSuffix(file, ".go"):
		return format.Source(src)
	case strings.HasSuffix(file, ".ergo"):
		if f.Ergo == nil {
			return nil, errNoErgo
		}
		return f.Ergo(src)
	}
	return nil, errNoFormatter
}

// printsAs names the formatter of file as a row and its owner name it.
func (f formatters) printsAs(file string) string {
	if strings.HasSuffix(file, ".ergo") {
		return "ergo fmt"
	}
	return "gofmt"
}

// formattedFile is a file's source and how its formatter sees it, read and
// formatted once for all of the file's rows.
type formattedFile struct {
	src       []byte
	readErr   error
	canonical []byte
	// formatErr is why the formatter could not answer: the kind has no
	// formatter here (a C row), no ergo binary is available, or the
	// unmutated source does not parse. Such a row is never refused for
	// formatting.
	formatErr error
	// formatted is true when the unmutated source already is what the
	// formatter prints.
	formatted bool
}

// file answers file's state under root, reading and formatting it once.
func (f formatters) file(root, file string, cache map[string]*formattedFile) *formattedFile {
	if ff, ok := cache[file]; ok {
		return ff
	}
	ff := &formattedFile{}
	cache[file] = ff
	ff.src, ff.readErr = os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if ff.readErr != nil {
		return ff
	}
	out, err := f.format(file, ff.src)
	if err != nil {
		ff.formatErr = err
		return ff
	}
	ff.canonical = out
	ff.formatted = bytes.Equal(out, ff.src)
	return ff
}

// refusal answers why m's edit keeps its file from being written as the
// formatter prints it: the unmutated file is formatted and the spliced
// buffer is not (the row's to is not what the formatter prints), or the
// unmutated file is not formatted and the from occurs only in the spacing
// the formatter rewrites. "" when the edit is acceptable, or when the row
// declares the formatter's or the compiler's refusal its point
// (Mutant.Refused: the runner skips the same check then).
func (ff *formattedFile) refusal(m *Mutant, f formatters) string {
	if m.Refused != "" || ff.formatErr != nil {
		return ""
	}
	if !ff.formatted {
		if strings.Contains(string(ff.canonical), m.From) {
			return ""
		}
		return "the row's from is written in spacing the formatter would rewrite (FK7a): write the row's from as " + f.printsAs(m.File) + " prints it"
	}
	mutated, err := anchor.Apply(m.File, ff.src, m.Decl, m.From, m.To)
	if err != nil {
		return err.Error()
	}
	out, ferr := f.format(m.File, mutated)
	if ferr != nil {
		return "the mutated source is not written as the formatter prints it (FK7a): " + f.printsAs(m.File) + " cannot parse it: " + ferr.Error()
	}
	if !bytes.Equal(out, mutated) {
		return "the mutated source is not written as the formatter prints it (FK7a): write the row's to as " + f.printsAs(m.File) + " prints it"
	}
	return ""
}

// checkApply is -check-apply (MN0; the rule LEDGER ROWS TRAVEL WITH THE
// CODE): it judges nothing; it locates each selected row's edit, as the
// runner and LedgerEditsApplyOnce do (anchor.Locate), and checks that the
// edit's file and its spliced buffer are written as the formatter prints
// them (FK7a), so a row that landing validation would reject as invalid
// fails this pre-check instead. For each row it cannot accept it prints one
// line: the ledger, the row, its owner (origin), why, and, when the edit
// does not apply, the last commit that changed how often its from occurs in
// its file (git log -S). It exits 1 when a row is not accepted.
func checkApply(root string, ledgers []string, sel func(string) bool, f formatters, stdout, stderr io.Writer) int {
	bad := 0
	files := map[string]*formattedFile{}
	namedNoErgo := false
	for _, path := range ledgers {
		l, err := readLedger(root, path, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "mutants: %v\n", err)
			return 2
		}
		rel, _ := filepath.Rel(root, path)
		for _, m := range l.Mutants {
			if !sel(m.Name) {
				continue
			}
			ff := f.file(root, m.File, files)
			if errors.Is(ff.formatErr, errNoErgo) && !namedNoErgo {
				fmt.Fprintln(stderr, "check-apply: no ergo binary (-ergo, ERGO_BIN, or <root>/bin/ergo): .ergo rows are not format-checked (FK7a)")
				namedNoErgo = true
			}
			var why string
			applies := false
			if ff.readErr != nil {
				why, applies = ff.readErr.Error(), true
			} else if _, err := anchor.Locate(m.File, ff.src, m.Decl, m.From); err != nil {
				why, applies = err.Error(), true
			} else if why = ff.refusal(m, f); why == "" {
				continue
			}
			bad++
			if applies {
				fmt.Fprintf(stdout, "%s\t%s\towner %s\t%v\tlast changed by %s\n", rel, m.Name, m.Origin, why, lastChange(root, m.File, m.From))
			} else {
				fmt.Fprintf(stdout, "%s\t%s\towner %s\t%s\n", rel, m.Name, m.Origin, why)
			}
		}
	}
	fmt.Fprintf(stdout, "check-apply: %d rows do not apply\n", bad)
	if bad > 0 {
		return 1
	}
	return 0
}

// existingErgoBinary answers the binary -check-apply formats .ergo buffers
// with: -ergo, ERGO_BIN, or the checkout's built bin/ergo; "" when there is
// none. -check-apply is a pre-check and never builds one.
func existingErgoBinary(root, flagPath string) string {
	if flagPath != "" {
		if p, err := filepath.Abs(flagPath); err == nil {
			return p
		}
		return flagPath
	}
	if p := strings.TrimSpace(os.Getenv("ERGO_BIN")); p != "" {
		return p
	}
	p := filepath.Join(root, "bin", "ergo")
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return p
	}
	return ""
}

// ergoFormatter answers a function that formats an .ergo buffer with bin,
// or nil when bin is "".
func ergoFormatter(bin string) func([]byte) ([]byte, error) {
	if bin == "" {
		return nil
	}
	return func(src []byte) ([]byte, error) {
		cmd := exec.Command(bin, "fmt", "--stdin")
		cmd.Stdin = bytes.NewReader(src)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			msg := firstLine(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return nil, errors.New(msg)
		}
		return stdout.Bytes(), nil
	}
}

// lastChange names the newest commit that changed how often from occurs in
// file (git's pickaxe), as "HASH subject", or why there is none.
func lastChange(root, file, from string) string {
	out, err := exec.Command("git", "--no-optional-locks", "-C", root, "log", "-1", "--format=%h %s", "-S", from, "--", file).Output()
	if err != nil {
		return "unknown (" + err.Error() + ")"
	}
	if s := strings.TrimSpace(string(out)); s != "" {
		return s
	}
	return "no commit in this history (the file moved, or from never occurred)"
}
