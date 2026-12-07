package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cevr/ergo/internal/stage0/mutantderive"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0front"
	"github.com/cevr/ergo/internal/testwait"
)

var (
	deriveDumpOnce sync.Once
	deriveDumpBin  string
	deriveDumpErr  error
)

// deriveDump builds and returns the path of compiler/cmd/derivedump, the
// Ergo program that prints compiler/mutants.DeriveSource's mutants.
//
// It builds Go because derivedump is the Ergo program under test: only its
// built binary runs the Ergo-written deriver through the self-hosted
// compiler, and no in-process check (the checker's result, the lowered Go
// text, go/types) can stand in for that.
func deriveDump(t *testing.T, ctx context.Context) string {
	t.Helper()
	ergo := ergoCLI(t, ctx)
	deriveDumpOnce.Do(func() {
		dir, err := processTempDir("selfhost-derivedump-*")
		if err != nil {
			deriveDumpErr = err
			return
		}
		bin := filepath.Join(dir, "derivedump")
		cmd := exec.CommandContext(ctx, ergo, "build", "-o", bin, "./cmd/derivedump")
		cmd.Dir = filepath.Join(repoRoot(), "compiler")
		if out, err := cmd.CombinedOutput(); err != nil {
			deriveDumpErr = fmt.Errorf("ergo build ./cmd/derivedump: %w\n%s", err, out)
			return
		}
		deriveDumpBin = bin
	})
	if deriveDumpErr != nil {
		t.Fatal(deriveDumpErr)
	}
	return deriveDumpBin
}

type deriveDumpRow struct {
	Op     string `json:"op"`
	Line   int    `json:"line"`
	Decl   string `json:"decl"`
	From   string `json:"from"`
	To     string `json:"to"`
	Hash   string `json:"hash"`
	Source string `json:"source"`
}

type mutantKey struct {
	op   string
	line int
	norm string
}

type mutantEntry struct {
	key    mutantKey
	decl   string
	from   string
	to     string
	source string
}

// seedMutantSource generates a valid, formatted, self-contained (zero-import)
// Ergo program from seed that exercises drop-stmt, return-zero, and drop-fails
// across functions with and without results, fails rows (returned and unreturned
// errors), single- and multi-statement blocks, match case bodies, catch arm
// bodies, and tail values.
func seedMutantSource(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	var b strings.Builder

	b.WriteString("type ErrA {}\n")
	b.WriteString("type ErrB {}\n")
	b.WriteString("type ErrC {}\n")
	b.WriteString("type ErrMsg { Msg string }\n")
	b.WriteString("type Unit {}\n")
	b.WriteString("type Pair { A int, B int }\n")
	b.WriteString("type Meter int\n")
	b.WriteString("type Color = Red{} | Green{}\n\n")

	b.WriteString("func sink(v int) {\n\tlet _ = v\n}\n\n")

	// Helpers that can fail with ErrA or ErrB so callers exercise catch arms.
	b.WriteString("func helper(x int) int fails ErrA | ErrB {\n")
	b.WriteString("\tif x < 0 {\n\t\treturn ErrA\n\t}\n")
	b.WriteString("\tif x == 0 {\n\t\treturn ErrB\n\t}\n")
	b.WriteString("\tx + 1\n}\n\n")

	b.WriteString("func voidHelper(x int) fails ErrA | ErrB {\n")
	b.WriteString("\tif x < 0 {\n\t\treturn ErrA\n\t}\n")
	b.WriteString("\tif x == 0 {\n\t\treturn ErrB\n\t}\n")
	b.WriteString("\tsink(x)\n}\n\n")

	for fnIdx := 0; fnIdx < 2; fnIdx++ {
		hasResult := r.IntN(3) != 0
		var retType string
		if hasResult {
			retTypes := []string{"int", "bool", "string", "int8", "float32", "duration", "[]int", "Unit", "Meter", "Color", "Pair", "Map[string, int]", "ErrA"}
			retType = retTypes[(int(seed)+fnIdx+r.IntN(len(retTypes)))%len(retTypes)]
		}

		failsMode := r.IntN(6)
		var failsList []string
		var retErrs []string
		switch failsMode {
		case 0:
		case 1:
			failsList = []string{"ErrC"}
		case 2:
			failsList = []string{"ErrA", "ErrC"}
			retErrs = []string{"ErrA"}
		case 3:
			failsList = []string{"ErrC", "ErrA"}
			retErrs = []string{"ErrA"}
		case 4:
			failsList = []string{"ErrA", "ErrB", "ErrC"}
			if r.IntN(2) == 0 {
				retErrs = []string{"ErrA", "ErrC"}
			} else {
				retErrs = []string{"ErrB"}
			}
		case 5:
			failsList = []string{"ErrMsg", "ErrC"}
			retErrs = []string{"ErrMsg"}
		}

		b.WriteString(fmt.Sprintf("func fn%d(n int, c Color) ", fnIdx))
		if hasResult {
			b.WriteString(retType)
			b.WriteString(" ")
		}
		if len(failsList) > 0 {
			b.WriteString("fails ")
			b.WriteString(strings.Join(failsList, " | "))
			b.WriteString(" ")
		}
		b.WriteString("{\n")

		if fnIdx == 0 && len(failsList) == 0 && r.IntN(4) == 0 {
			switch r.IntN(3) {
			case 0:
				if !hasResult {
					b.WriteString("\tsink(n)\n")
				} else {
					b.WriteString("\t" + zeroLiteralFor(retType) + "\n")
				}
			case 1:
				if hasResult {
					b.WriteString("\treturn " + zeroLiteralFor(retType) + "\n")
				} else {
					b.WriteString("\tsink(n)\n\tsink(n + 1)\n")
				}
			case 2:
				if hasResult {
					b.WriteString("\tlet _ = c\n\t" + zeroLiteralFor(retType) + "\n")
				}
			}
			b.WriteString("}\n\n")
			continue
		}

		b.WriteString("\tlet mut acc = n\n")
		b.WriteString("\tacc = acc + 1\n")
		if r.IntN(2) == 0 {
			b.WriteString("\tsink(acc)\n")
		}

		for ei, errName := range retErrs {
			cond := fmt.Sprintf("n == %d", -(ei + 1))
			expr := errName
			if errName == "ErrMsg" {
				expr = "ErrMsg{Msg: \"bad\"}"
			}
			if r.IntN(2) == 0 {
				b.WriteString(fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", cond, expr))
			} else {
				b.WriteString(fmt.Sprintf("\tif %s {\n\t\tfail %s\n\t}\n", cond, expr))
			}
		}

		// Occasionally call try helper(n) when both ErrA and ErrB are in failsList.
		if failsMode == 4 && r.IntN(2) == 0 {
			b.WriteString("\tlet tv = try helper(n)\n\tsink(tv)\n")
		}

		// Loop block with 1 or 2 statements.
		if r.IntN(2) == 0 {
			b.WriteString("\tfor i in 0..2 {\n")
			b.WriteString("\t\tsink(i)\n")
			if r.IntN(2) == 0 {
				b.WriteString("\t\tacc = acc + i\n")
			}
			b.WriteString("\t}\n")
		}

		// SwitchStmt (match on int) in statement position.
		if r.IntN(2) == 0 {
			b.WriteString("\tmatch n {\n")
			b.WriteString("\tcase 0:\n")
			b.WriteString("\t\tsink(acc)\n")
			b.WriteString("\tcase _:\n")
			b.WriteString("\t\tacc = acc + 1\n")
			b.WriteString("\t\tsink(acc)\n")
			b.WriteString("\t}\n")
		}

		if r.IntN(2) == 0 {
			b.WriteString("\tmatch c {\n")
			b.WriteString("\tcase Red:\n")
			b.WriteString("\t\tsink(acc)\n")
			if r.IntN(2) == 0 {
				b.WriteString("\t\tacc = acc + 2\n")
			}
			b.WriteString("\tcase Green:\n")
			b.WriteString("\t\tacc = acc + 3\n")
			b.WriteString("\t\tsink(acc)\n")
			b.WriteString("\t}\n")
		}

		if r.IntN(2) == 0 {
			b.WriteString("\tvoidHelper(n) catch {\n")
			b.WriteString("\tcase ErrA:\n")
			b.WriteString("\t\tsink(1)\n")
			if r.IntN(2) == 0 {
				b.WriteString("\t\tacc = acc + 4\n")
			}
			b.WriteString("\tcase ErrB:\n")
			b.WriteString("\t\tacc = acc + 5\n")
			b.WriteString("\t\tsink(2)\n")
			b.WriteString("\t}\n")
		}

		if r.IntN(2) == 0 {
			b.WriteString("\tlet got = helper(n) catch {\n")
			b.WriteString("\tcase ErrA:\n")
			b.WriteString("\t\tsink(3)\n")
			b.WriteString("\t\t10\n")
			b.WriteString("\tcase ErrB:\n")
			b.WriteString("\t\t20\n")
			b.WriteString("\t}\n")
			b.WriteString("\tsink(got)\n")
		}

		if !hasResult {
			if failsMode == 5 && r.IntN(2) == 0 {
				if r.IntN(2) == 0 {
					b.WriteString("\tErrMsg{Msg: \"tail\"}\n")
				} else {
					b.WriteString("\tif acc > 0 {\n\t\tErrMsg{Msg: \"branch\"}\n\t} else {\n\t\tsink(acc)\n\t}\n")
				}
			} else if failsMode == 4 && r.IntN(2) == 0 {
				b.WriteString("\tvoidHelper(acc)\n")
			} else {
				switch r.IntN(3) {
				case 0:
					b.WriteString("\tsink(acc)\n")
				case 1:
					b.WriteString("\tacc = acc + 7\n")
					b.WriteString("\tsink(acc)\n")
				case 2:
					b.WriteString("\tif acc > 0 {\n\t\tsink(acc)\n\t}\n")
				}
			}
		} else {
			if retType == "ErrA" {
				b.WriteString("\tlet _ = c\n")
				b.WriteString("\treturn ErrA\n")
				b.WriteString("}\n\n")
				continue
			}
			switch r.IntN(4) {
			case 0:
				b.WriteString("\t" + valueLiteralFor(retType, "acc") + "\n")
			case 1:
				b.WriteString("\tlet _ = c\n")
				b.WriteString("\treturn " + valueLiteralFor(retType, "acc") + "\n")
			case 2:
				if retType == "int" {
					b.WriteString("\tmatch c {\n")
					b.WriteString("\tcase Red:\n")
					b.WriteString("\t\tsink(acc)\n")
					b.WriteString("\t\tacc + 1\n")
					b.WriteString("\tcase Green:\n")
					b.WriteString("\t\tacc + 2\n")
					b.WriteString("\t}\n")
				} else {
					b.WriteString("\tif acc > 0 {\n\t\tsink(acc)\n\t\t" + valueLiteralFor(retType, "acc") + "\n\t} else {\n\t\t" + zeroLiteralFor(retType) + "\n\t}\n")
				}
			case 3:
				if retType == "int" {
					b.WriteString("\thelper(acc) catch {\n")
					b.WriteString("\tcase ErrA:\n")
					b.WriteString("\t\tsink(acc)\n")
					b.WriteString("\t\t11\n")
					b.WriteString("\tcase ErrB:\n")
					b.WriteString("\t\t22\n")
					b.WriteString("\t}\n")
				} else {
					b.WriteString("\tlet _ = c\n")
					b.WriteString("\t" + valueLiteralFor(retType, "acc") + "\n")
				}
			}
		}
		b.WriteString("}\n\n")
	}

	return b.String()
}

func zeroLiteralFor(t string) string {
	switch t {
	case "int":
		return "0"
	case "bool":
		return "false"
	case "string":
		return `""`
	case "int8":
		return "0"
	case "float32":
		return "0.0"
	case "duration":
		return "0ns"
	case "[]int":
		return "[]int{}"
	case "Unit":
		return "Unit"
	case "Meter":
		return "Meter(0)"
	case "Color":
		return "Red"
	case "Pair":
		return "Pair{A: 0, B: 0}"
	case "Map[string, int]":
		return "Map[string, int]{}"
	case "ErrA":
		return "ErrA"
	default:
		return "0"
	}
}

func valueLiteralFor(t, accVar string) string {
	switch t {
	case "int":
		return accVar + " + 1"
	case "bool":
		return accVar + " > 0"
	case "string":
		return `"ok"`
	case "int8":
		return "int8(1)"
	case "float32":
		return "float32(1.5)"
	case "duration":
		return "1s"
	case "[]int":
		return "[]int{" + accVar + "}"
	case "Unit":
		return "Unit"
	case "Meter":
		return "Meter(" + accVar + ")"
	case "Color":
		return "Green"
	case "Pair":
		return "Pair{A: " + accVar + ", B: 1}"
	case "Map[string, int]":
		return "Map[string, int]{\"k\": " + accVar + "}"
	case "ErrA":
		return "ErrA"
	default:
		return "1"
	}
}

func isThreeOp(op string) bool {
	return op == string(mutantderive.OpDropStmt) ||
		op == string(mutantderive.OpReturnZero) ||
		op == string(mutantderive.OpDropFails)
}

func formatMutantSet(ms []mutantEntry) string {
	lines := make([]string, len(ms))
	for i, m := range ms {
		from := strings.ReplaceAll(m.from, "\n", "\\n")
		to := strings.ReplaceAll(m.to, "\n", "\\n")
		if len(from) > 60 {
			from = from[:57] + "..."
		}
		if len(to) > 60 {
			to = to[:57] + "..."
		}
		lines[i] = fmt.Sprintf("%s L%d (%s): %q -> %q", m.key.op, m.key.line, m.decl, from, to)
	}
	return strings.Join(lines, "\n")
}

// TestCompilerMutantDeriversAgree is a seeded property: for each Ergo program
// seedMutantSource draws, the Ergo deriver
// (compiler/mutants.DeriveSource, through derivedump) emits the same set of
// (operator, line, mutated source) for drop-stmt, return-zero and drop-fails
// as the Go reference deriver (internal/stage0/mutantderive.GenerateSource).
// ERGO_MUTANT_DERIVE_SEED and ERGO_MUTANT_DERIVE_CASES pick the draws (default 1, 12).
// Mutants it catches: mutants-derive-conform-*.
//
// It builds Go because derivedump is the Ergo program under test: only its
// built binary runs compiler/mutants.DeriveSource.
func TestCompilerMutantDeriversAgree(t *testing.T) {
	needsBuild(t)
	base, cases := uint64(1), 12
	if s := os.Getenv("ERGO_MUTANT_DERIVE_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		base = v
	}
	if s := os.Getenv("ERGO_MUTANT_DERIVE_CASES"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		cases = v
	}

	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	bin := deriveDump(t, ctx)
	tmp := t.TempDir()

	seenOps := map[string]int{}
	for i := 0; i < cases; i++ {
		seed := base + uint64(i)
		raw := seedMutantSource(seed)
		res, err := stage0front.Format(raw, 0)
		if err != nil {
			t.Fatalf("seed %d: Format failed: %v\n%s", seed, err, raw)
		}
		src := res.Text
		chk := stage0front.Check(src)
		if len(chk.Diagnostics) > 0 {
			t.Fatalf("seed %d: base source has diagnostics: %v\n%s", seed, chk.Diagnostics, src)
		}

		path := filepath.Join(tmp, fmt.Sprintf("seed_%d.ergo", seed))
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}

		goMuts := mutantderive.GenerateSource(path, src)
		var goSet []mutantEntry
		for _, m := range goMuts {
			if !isThreeOp(string(m.Operator)) {
				continue
			}
			k := mutantKey{
				op:   string(m.Operator),
				line: m.Line,
				norm: syntax.CheckText(m.Source),
			}
			goSet = append(goSet, mutantEntry{
				key:    k,
				decl:   m.Decl,
				from:   m.From,
				to:     m.To,
				source: m.Source,
			})
			seenOps[k.op]++
		}
		sort.Slice(goSet, func(a, b int) bool {
			if goSet[a].key.op != goSet[b].key.op {
				return goSet[a].key.op < goSet[b].key.op
			}
			if goSet[a].key.line != goSet[b].key.line {
				return goSet[a].key.line < goSet[b].key.line
			}
			return goSet[a].key.norm < goSet[b].key.norm
		})

		lines := runDump(t, ctx, bin, path)
		var ergoSet []mutantEntry
		for _, l := range lines {
			if strings.TrimSpace(l) == "" {
				continue
			}
			var row deriveDumpRow
			if err := json.Unmarshal([]byte(l), &row); err != nil {
				t.Fatalf("seed %d: invalid derivedump JSON %q: %v", seed, l, err)
			}
			if !isThreeOp(row.Op) {
				continue
			}
			k := mutantKey{
				op:   row.Op,
				line: row.Line,
				norm: syntax.CheckText(row.Source),
			}
			ergoSet = append(ergoSet, mutantEntry{
				key:    k,
				decl:   row.Decl,
				from:   row.From,
				to:     row.To,
				source: row.Source,
			})
		}
		sort.Slice(ergoSet, func(a, b int) bool {
			if ergoSet[a].key.op != ergoSet[b].key.op {
				return ergoSet[a].key.op < ergoSet[b].key.op
			}
			if ergoSet[a].key.line != ergoSet[b].key.line {
				return ergoSet[a].key.line < ergoSet[b].key.line
			}
			return ergoSet[a].key.norm < ergoSet[b].key.norm
		})

		match := len(goSet) == len(ergoSet)
		if match {
			for idx := range goSet {
				if goSet[idx].key != ergoSet[idx].key || goSet[idx].source != ergoSet[idx].source {
					match = false
					break
				}
			}
		}
		if !match {
			t.Fatalf("seed %d: derivers disagree (Go=%d, Ergo=%d)\nsource:\n%s\nGo set:\n%s\n\nErgo set:\n%s\n\nreplay: ERGO_MUTANT_DERIVE_SEED=%d ERGO_MUTANT_DERIVE_CASES=1 go test -count=1 -v -run '^TestCompilerMutantDeriversAgree$' ./internal/selfhostcheck",
				seed, len(goSet), len(ergoSet), src, formatMutantSet(goSet), formatMutantSet(ergoSet), seed)
		}
	}

	if cases >= 12 {
		for _, op := range []string{string(mutantderive.OpDropStmt), string(mutantderive.OpReturnZero), string(mutantderive.OpDropFails)} {
			if seenOps[op] == 0 {
				t.Fatalf("property reached 0 mutants for operator %s across %d seeds", op, cases)
			}
		}
	}
}
