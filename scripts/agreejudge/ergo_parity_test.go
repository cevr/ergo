package main

// TestBuiltErgoAgreejudgeMatchesGoOnRealTables is docs/decisions.md:55's
// differential check before the Go tool is retired: the agreejudge built
// by bin/ergo from compiler/nb2/cmd/agreejudge and this package's run
// judge the repository's real excuse tables and landing-shaped outcome
// logs alike. Every case runs both, and their exit status, standard
// output and standard error are compared byte for byte; each case also
// asserts the exit status the fixture means, so a rule the two agree on
// wrongly still fails here.
//
// The tables are the ones nb2agree.sh and nb2laws.sh hand the judge
// (compiler/nb2/testdata/oracle-wrong.txt, known-found.txt,
// known-found-laws.txt and interp-bound.txt); the logs are synthesized
// from them: every row's program and tier fail with the row's kind and
// text, every interpreter-bound program is refused at its bound, and
// every other corpus program agrees on every tier, so the full table
// passes with no stale row. The other cases drop a row's failure (stale,
// exit 1), add an unexcused disagree, leak and crash (exit 1), run the
// laws' shapes (exit 0 and 1), and refuse bad flags and malformed or
// missing files (exit 2) as the Go flag package and os.ReadFile do.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/ergobuild"
)

// parityRow is one "NAME TIERS KIND TEXT -- REASON" row of an excuse list.
type parityRow struct {
	name  string
	tiers []string
	kind  string
	text  string
}

// parityCell is one "NAME TIER KIND DETAIL" outcome.
type parityCell struct {
	kind, detail string
}

// parityRoot is the repository root, from the test's working directory
// (the package's).
func parityRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(filepath.Dir(dir))
	if _, err := os.Stat(filepath.Join(root, "compiler", "nb2", "testdata", "oracle-wrong.txt")); err != nil {
		t.Fatalf("repository root %s: %v", root, err)
	}
	return root
}

// parityLines is path's non-comment, non-empty lines.
func parityLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

// parityRows parses an excuse list's rows.
func parityRows(t *testing.T, path string) []parityRow {
	t.Helper()
	var rows []parityRow
	for _, line := range parityLines(t, path) {
		head := line
		if i := strings.Index(line, " -- "); i >= 0 {
			head = line[:i]
		}
		f := strings.SplitN(head, " ", 4)
		if len(f) != 4 {
			t.Fatalf("%s: not a row: %q", path, line)
		}
		rows = append(rows, parityRow{name: f[0], tiers: strings.Split(f[1], ","), kind: f[2], text: f[3]})
	}
	return rows
}

// parityCorpus is agree-programs.txt's program names, in file order.
func parityCorpus(t *testing.T, path string) []string {
	t.Helper()
	var names []string
	for _, line := range parityLines(t, path) {
		name, _, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s: not a NAME=PATH line: %q", path, line)
		}
		names = append(names, name)
	}
	return names
}

// parityTable is the outcome map every corpus program agrees on.
func parityTable(names []string) map[string]map[string]parityCell {
	m := map[string]map[string]parityCell{}
	for _, name := range names {
		m[name] = map[string]parityCell{
			"go":       {kind: "oracle", detail: "value " + name},
			"interp":   {kind: "agree"},
			"native":   {kind: "agree"},
			"rcnative": {kind: "agree"},
		}
	}
	return m
}

// parityApply makes each row's program and tier fail as the row names:
// the tier's kind and the row's text, which its detail then holds.
func parityApply(m map[string]map[string]parityCell, rows []parityRow) {
	for _, r := range rows {
		for _, tier := range r.tiers {
			m[r.name][tier] = parityCell{kind: r.kind, detail: r.text}
		}
	}
}

// parityPin refuses each interpreter-bound program at its bound, the text
// interp-bound.txt pins (either of the interpreter's own bounds).
func parityPin(m map[string]map[string]parityCell, names []string) {
	for _, name := range names {
		m[name]["interp"] = parityCell{kind: "refused", detail: "interp: the call stack passes the interpreter's bound"}
	}
}

// parityRender writes the outcome log in nb2agree.sh's "NAME TIER KIND
// DETAIL" form, one line per program and tier.
func parityRender(m map[string]map[string]parityCell, names []string) string {
	var b strings.Builder
	for _, name := range names {
		for _, tier := range []string{"go", "interp", "native", "rcnative"} {
			c := m[name][tier]
			fmt.Fprintf(&b, "%s %s %s %s\n", name, tier, c.kind, c.detail)
		}
	}
	return b.String()
}

// parityErgo is bin/ergo, built from cmd/ergo into a temporary directory
// when the repository has none (a checkout that ran only go test). It
// builds Go because the parity is between the Go script's behavior and a
// real process built from the Ergo port, so no in-process model stands in
// for it.
func parityErgo(t *testing.T, root string) string {
	t.Helper()
	bin := filepath.Join(root, "bin", "ergo")
	if _, err := os.Stat(bin); err == nil {
		return bin
	}
	bin = filepath.Join(t.TempDir(), "ergo")
	cmd := ergobuild.Command(bin, "./cmd/ergo")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/ergo: %v\n%s", err, out)
	}
	return bin
}

// parityAgreejudge builds compiler/nb2/cmd/agreejudge with ergo, the way
// the landing's scripts build the tool they run.
func parityAgreejudge(t *testing.T, root, ergo string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agreejudge")
	cmd := exec.Command(ergo, "build", "-o", bin, "./nb2/cmd/agreejudge")
	cmd.Dir = filepath.Join(root, "compiler")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ergo build ./nb2/cmd/agreejudge: %v\n%s", err, out)
	}
	return bin
}

// parityResult is one command run's exit status and streams.
type parityResult struct {
	code           int
	stdout, stderr string
}

// parityGo runs this package's run, as main does.
func parityGo(args []string) parityResult {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return parityResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// parityBuilt runs the binary built from the Ergo port.
func parityBuilt(t *testing.T, bin string, args []string) parityResult {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %s: %v", bin, err)
		}
		code = exit.ExitCode()
	}
	return parityResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// parityCase is one differential case: files written into a fresh
// directory (args naming one of them get its path there), the flags
// after that substitution, and the exit status the fixture means.
type parityCase struct {
	name  string
	files map[string]string
	args  []string
	want  int
}

// parityRunCase writes the case's files, turns each argument that names
// one into its path, and compares the Go command with the built one.
func parityRunCase(t *testing.T, built string, c parityCase) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range c.files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Every argument naming a ".txt" is a path in the case's directory,
	// whether or not it was written: a missing one names a missing file,
	// and both commands read the same path.
	args := make([]string, len(c.args))
	for i, arg := range c.args {
		if strings.HasSuffix(arg, ".txt") {
			arg = filepath.Join(dir, arg)
		}
		args[i] = arg
	}
	wantGo, wantErgo := parityGo(args), parityBuilt(t, built, args)
	if wantGo.code != c.want {
		t.Errorf("%s: the Go command exits %d, the fixture means %d:\n%s%s", c.name, wantGo.code, c.want, wantGo.stdout, wantGo.stderr)
	}
	if wantErgo.code != c.want {
		t.Errorf("%s: the built command exits %d, the fixture means %d:\n%s%s", c.name, wantErgo.code, c.want, wantErgo.stdout, wantErgo.stderr)
	}
	if wantGo != wantErgo {
		t.Errorf("%s: the built command differs from scripts/agreejudge\n--- Go (exit %d)\nstdout:\n%s\nstderr:\n%s\n--- built (exit %d)\nstdout:\n%s\nstderr:\n%s", c.name, wantGo.code, wantGo.stdout, wantGo.stderr, wantErgo.code, wantErgo.stdout, wantErgo.stderr)
	}
}

func TestBuiltErgoAgreejudgeMatchesGoOnRealTables(t *testing.T) {
	root := parityRoot(t)
	testdata := filepath.Join(root, "compiler", "nb2", "testdata")
	built := parityAgreejudge(t, root, parityErgo(t, root))

	names := parityCorpus(t, filepath.Join(testdata, "agree-programs.txt"))
	wrong := parityRows(t, filepath.Join(testdata, "oracle-wrong.txt"))
	known := parityRows(t, filepath.Join(testdata, "known-found.txt"))
	bound := parityLines(t, filepath.Join(testdata, "interp-bound.txt"))
	wrongText := readParityFile(t, filepath.Join(testdata, "oracle-wrong.txt"))
	knownText := readParityFile(t, filepath.Join(testdata, "known-found.txt"))
	boundText := readParityFile(t, filepath.Join(testdata, "interp-bound.txt"))
	lawsText := readParityFile(t, filepath.Join(testdata, "known-found-laws.txt"))

	table := parityTable(names)
	parityApply(table, append(append([]parityRow{}, wrong...), known...))
	parityPin(table, bound)
	all := parityRender(table, names)

	// A row whose tier agrees: stale, exit 1.
	stale := parityTable(names)
	parityApply(stale, append(append([]parityRow{}, wrong...), known...))
	parityPin(stale, bound)
	stale[known[0].name][known[0].tiers[0]] = parityCell{kind: "agree"}
	staleLog := parityRender(stale, names)

	// The corpus' first program, not named by any row or bound, failing
	// where no row excuses it: exit 1 each.
	free := ""
	for _, name := range names {
		named := false
		for _, r := range append(append([]parityRow{}, wrong...), known...) {
			named = named || r.name == name
		}
		for _, b := range bound {
			named = named || b == name
		}
		if !named {
			free = name
			break
		}
	}
	if free == "" {
		t.Fatal("every corpus program has a row or a bound")
	}
	unexcused := func(kind, detail string) string {
		m := parityTable(names)
		m[free]["interp"] = parityCell{kind: "disagree", detail: "value 1"}
		m[free]["rcnative"] = parityCell{kind: kind, detail: detail}
		return parityRender(m, names)
	}

	// The laws' shape: nb2laws.sh's outcome log over the repository's own
	// laws, with and without the row that excuses one of its laws.
	lawsOutcomes := "@scope all\n" +
		"@count interp 99 2 102\n" +
		"@count native 100 1 101\n" +
		"@count rcnative 100 0 100\n" +
		"json.RoundTrip interp disagree the law says 2\n" +
		"compiler/syntax.Law native disagree the law says 3\n"
	lawsPass := lawsOutcomes
	lawsExcused := lawsText + "json.RoundTrip interp disagree the law says 2 -- parity fixture\n" +
		"compiler/syntax.Law native disagree the law says 3 -- parity fixture\n"

	cases := []parityCase{
		{
			name: "the real rows and every bound pass",
			files: map[string]string{
				"outcomes.txt":     all,
				"oracle-wrong.txt": wrongText,
				"known-found.txt":  knownText,
				"interp-bound.txt": boundText,
			},
			args: []string{"-outcomes", "outcomes.txt", "-wrong", "oracle-wrong.txt", "-known", "known-found.txt", "-interp-bound", "interp-bound.txt", "-oracle", "oracle go1.24 GOEXPERIMENT="},
			want: 0,
		},
		{
			name: "a row whose tier agrees is stale",
			files: map[string]string{
				"outcomes.txt":     staleLog,
				"oracle-wrong.txt": wrongText,
				"known-found.txt":  knownText,
				"interp-bound.txt": boundText,
			},
			args: []string{"-outcomes", "outcomes.txt", "-wrong", "oracle-wrong.txt", "-known", "known-found.txt", "-interp-bound", "interp-bound.txt"},
			want: 1,
		},
		{
			name: "an unexcused disagreement fails",
			files: map[string]string{
				"outcomes.txt": unexcused("disagree", "value 2"),
			},
			args: []string{"-outcomes", "outcomes.txt"},
			want: 1,
		},
		{
			name: "an unexcused leak fails",
			files: map[string]string{
				"outcomes.txt": unexcused("leak", "rc: live blocks at exit: 1"),
			},
			args: []string{"-outcomes", "outcomes.txt"},
			want: 1,
		},
		{
			name: "an unexcused crash fails",
			files: map[string]string{
				"outcomes.txt": unexcused("crash", "exit 139"),
			},
			args: []string{"-outcomes", "outcomes.txt"},
			want: 1,
		},
		{
			name: "the laws pass",
			files: map[string]string{
				"outcomes.txt":         "@scope all\n@count interp 100 2 102\n@count native 101 1 102\n@count rcnative 102 0 102\n",
				"known-found-laws.txt": lawsText,
			},
			args: []string{"-laws", "-outcomes", "outcomes.txt", "-known", "known-found-laws.txt"},
			want: 0,
		},
		{
			name: "the laws' rows excuse their failures",
			files: map[string]string{
				"outcomes.txt":         lawsOutcomes,
				"known-found-laws.txt": lawsExcused,
			},
			args: []string{"-laws", "-outcomes", "outcomes.txt", "-known", "known-found-laws.txt"},
			want: 0,
		},
		{
			name: "the laws' unexcused failures fail",
			files: map[string]string{
				"outcomes.txt":         lawsPass,
				"known-found-laws.txt": lawsText,
			},
			args: []string{"-laws", "-outcomes", "outcomes.txt", "-known", "known-found-laws.txt"},
			want: 1,
		},
		{
			name: "no flags is the usage line",
			args: []string{},
			want: 2,
		},
		{
			name: "an empty -outcomes is the usage line",
			args: []string{"-outcomes", ""},
			want: 2,
		},
		{
			name: "an unknown flag is the flag package's refusal",
			args: []string{"-bogus"},
			want: 2,
		},
		{
			name: "an unknown flag with a value",
			args: []string{"--bogus=1"},
			want: 2,
		},
		{
			name: "a missing flag value",
			args: []string{"-outcomes"},
			want: 2,
		},
		{
			name: "an invalid boolean value",
			args: []string{"-laws=maybe", "-outcomes", "outcomes.txt"},
			want: 2,
		},
		{
			name: "a bad flag syntax",
			args: []string{"---bogus"},
			want: 2,
		},
		{
			name: "-h prints the default usage",
			args: []string{"-h"},
			want: 2,
		},
		{
			name: "arguments after a positional are ignored",
			files: map[string]string{
				"outcomes.txt": "p go oracle value g\np interp agree \np native agree \np rcnative agree \n",
			},
			args: []string{"-outcomes", "outcomes.txt", "extra", "-bogus"},
			want: 0,
		},
		{
			name: "arguments after -- are ignored",
			files: map[string]string{
				"outcomes.txt": "p go oracle value g\np interp agree \np native agree \np rcnative agree \n",
			},
			args: []string{"-outcomes", "outcomes.txt", "--", "-bogus"},
			want: 0,
		},
		{
			name:  "a missing outcomes file",
			files: map[string]string{"other.txt": ""},
			args:  []string{"-outcomes", "missing.txt"},
			want:  2,
		},
		{
			name: "a missing list file",
			files: map[string]string{
				"outcomes.txt": "p go oracle value g\np interp agree \np native agree \np rcnative agree \n",
			},
			args: []string{"-outcomes", "outcomes.txt", "-wrong", "missing.txt"},
			want: 2,
		},
		{
			name: "a malformed outcome line",
			files: map[string]string{
				"outcomes.txt": "broken\n",
			},
			args: []string{"-outcomes", "outcomes.txt"},
			want: 2,
		},
		{
			name: "a row in both lists",
			files: map[string]string{
				"outcomes.txt":     "p go oracle value g\np interp agree \np native agree \np rcnative agree \n",
				"oracle-wrong.txt": "p interp disagree value x -- wrong\n",
				"known-found.txt":  "p interp disagree value x -- known\n",
			},
			args: []string{"-outcomes", "outcomes.txt", "-wrong", "oracle-wrong.txt", "-known", "known-found.txt"},
			want: 2,
		},
	}
	for _, c := range cases {
		parityRunCase(t, built, c)
	}
}

func readParityFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
