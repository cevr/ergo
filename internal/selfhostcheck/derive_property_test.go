package selfhostcheck

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	_ "github.com/cevr/ergo/internal/stage0/contentmap"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/testwait"
)

// derivePattern is a seeded regular expression from a small grammar of
// the forms std regex.Pattern maps: literals, classes, named captures,
// optional and repeated groups, and a two-way union of captures.
func derivePattern(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x5eed))
	names := 0
	name := func() string {
		names++
		return fmt.Sprintf("F%d", names)
	}
	classes := []string{"[0-9]", "[a-z]", "[a-f0-9]", "[A-Z]"}
	var atom func(depth int) string
	atom = func(depth int) string {
		switch k := r.IntN(6); {
		case k == 0:
			return string(rune('a' + r.IntN(6)))
		case k == 1:
			return classes[r.IntN(len(classes))] + []string{"+", "*", "{2}", ""}[r.IntN(4)]
		case k == 2 && depth < 2:
			return "(?<" + name() + ">" + atom(depth+1) + atom(depth+1) + ")" + []string{"", "?", "*"}[r.IntN(3)]
		case k == 3:
			return "-"
		default:
			return "(?<" + name() + ">" + classes[r.IntN(len(classes))] + "+)"
		}
	}
	if r.IntN(4) == 0 {
		return "(?<" + name() + ">[0-9]+)|(?<" + name() + ">[a-z]+)"
	}
	var b strings.Builder
	if r.IntN(2) == 0 {
		b.WriteString("^")
	}
	for i := 0; i < 1+r.IntN(4); i++ {
		b.WriteString(atom(0))
	}
	if r.IntN(2) == 0 {
		b.WriteString("$")
	}
	return b.String()
}

func deriveSource(pat string) string {
	return "import regex\n\ntype Sample derive regex.Pattern(" + strconv.Quote(pat) + ")\n"
}

// TestDeriveExpandAgreesWithGo is a seeded property: for each pattern
// derivePattern draws, the self-hosted expander
// (compiler/contentmap.ExpandUnit, through checkdump -derived) generates
// the same Ergo source as the Go expander
// (internal/stage0/contentmap.ExpandInlineDerives), the reference. A
// failing seed prints the source, both outputs and the replay command.
// ERGO_DERIVE_SEED and ERGO_DERIVE_CASES pick the draws (default 1, 8).
//
// It builds Go because checkdump is the Ergo program under test: only
// its built binary runs the self-hosted expander on compiler/eval.
func TestDeriveExpandAgreesWithGo(t *testing.T) {
	needsBuild(t)
	base, cases := uint64(1), 8
	if s := os.Getenv("ERGO_DERIVE_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		base = v
	}
	if s := os.Getenv("ERGO_DERIVE_CASES"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		cases = v
	}
	ctx, cancel := testwait.Context(t, t.Context())
	defer cancel()
	tmp := t.TempDir()
	empty := filepath.Join(tmp, "empty")
	writeLines(t, empty, nil)
	var manifest, srcs, want []string
	for i := 0; i < cases; i++ {
		src := deriveSource(derivePattern(base + uint64(i)))
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", base+uint64(i), err, src)
		}
		f.Name = "p.ergo"
		pkg, ds := check.CheckTestOptions(fmt.Sprintf("p%d", i), []*syntax.File{f}, check.Std, nil, check.Options{})
		if len(ds) > 0 || pkg == nil || pkg.Derive == nil || len(pkg.Derive.Records) != 1 {
			t.Fatalf("seed %d: the Go expander refuses the draw: %v\n%s", base+uint64(i), ds, src)
		}
		dir := filepath.Join(tmp, strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		manifest = append(manifest, strings.Join([]string{fmt.Sprintf("p%d", i), empty, empty, path}, " "))
		srcs = append(srcs, src)
		want = append(want, pkg.Derive.Records[0].Generated)
	}
	m := filepath.Join(tmp, "manifest")
	writeLines(t, m, manifest)
	bin := filepath.Join(t.TempDir(), "checkdump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/checkdump"); err != nil {
		t.Fatalf("ergo build ./cmd/checkdump: %v\n%s", err, o)
	}
	got := make([][]string, cases)
	at := -1
	for _, l := range runDump(t, ctx, bin, "-std", stdDir(), "-derived", "-corpus", m) {
		if n, ok := strings.CutPrefix(l, "@pkg "); ok {
			at, _ = strconv.Atoi(n)
			continue
		}
		var o struct{ Target, Source, Code, Message string }
		if err := json.Unmarshal([]byte(l), &o); err != nil || at < 0 || at >= cases {
			t.Fatalf("checkdump -derived wrote %q", l)
		}
		if o.Code != "" {
			got[at] = append(got[at], "diagnostic "+o.Code+": "+o.Message)
			continue
		}
		got[at] = append(got[at], o.Source)
	}
	for i := range cases {
		if len(got[i]) != 1 || got[i][0] != want[i] {
			t.Fatalf("seed %d: the expanders differ\nsource:\n%s\nGo:\n%s\nErgo:\n%s\nreplay: ERGO_DERIVE_SEED=%d ERGO_DERIVE_CASES=1 go test -count=1 -run '^TestDeriveExpandAgreesWithGo$' ./internal/selfhostcheck",
				base+uint64(i), srcs[i], want[i], strings.Join(got[i], "\n---\n"), base+uint64(i))
		}
	}
}
