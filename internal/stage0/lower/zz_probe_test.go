package lower

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
)

func TestZZProbe(t *testing.T) {
	native := map[string]bool{}
	rows := map[string][]string{}
	nat, _ := os.ReadFile("../../../std/native.externs")
	for _, l := range strings.Split(string(nat), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		native[f[0]] = true
		rows[f[0]] = f
	}
	entries, err := ParseLedger(stdlib.Ledger())
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	report := func(kind, law, prov string, d *digester, digestOf func(inst string, keys ForeignKeys) (string, string)) {
		var fs []string
		for p := range d.foreign {
			fs = append(fs, p)
		}
		sort.Strings(fs)
		var miss []string
		for _, p := range fs {
			if !native[p] {
				miss = append(miss, p)
			}
		}
		// follow Ergo rows to their bodies, transitively
		kinds := map[string]bool{}
		seenT := map[string]bool{}
		queue := append([]string{}, fs...)
		for len(queue) > 0 {
			p := queue[0]
			queue = queue[1:]
			if seenT[p] {
				continue
			}
			seenT[p] = true
			row, ok := rows[p]
			switch {
			case !ok:
				kinds["builtin:"+p] = true
			case row[1] == "c" || row[1] == "t":
				kinds["c"] = true
			default:
				kinds["ergo"] = true
				bp, err := check.Std.Import(row[1])
				if err != nil {
					kinds["badpkg:"+row[1]] = true
					continue
				}
				found := false
				for _, f := range bp.Funcs {
					if f.Name == row[2] {
						found = true
						d2 := newDigester()
						d2.fn(f)
						for q := range d2.foreign {
							queue = append(queue, q)
						}
					}
				}
				if !found {
					kinds["nobody:"+row[1]+"."+row[2]] = true
				}
			}
		}
		var ks []string
		for k := range kinds {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		lines, ok, declOnly := 0, 0, ""
		for _, e := range entries {
			if e.Fact != "" || e.Law != law || e.Provider != prov {
				continue
			}
			lines++
			h, with := digestOf(e.Instance, ShippedForeignKeys())
			if h == e.Digest && with == e.With {
				ok++
			}
			if e.Instance == "" {
				declOnly, _ = digestOf("", nil)
			}
		}
		fmt.Fprintf(&out, "%s\t%s\t%s\tlines=%d\tgo-reproduces=%d\tforeign=%d\tnot-native=%d\t%s\tdeclonly=%s\treach=%s\n", kind, law, prov, lines, ok, len(fs), len(miss), strings.Join(miss, ","), declOnly, strings.Join(ks, ","))
	}
	for _, path := range stdlib.Packages() {
		pkg, err := check.Std.Import(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, law := range pkg.FunctionRewrites() {
			d := newDigester()
			if claim := law.ClaimRewriteBinding(); claim != nil {
				d.derived = true
				d.claimLaw(law, claim, law.RewriteInfo())
			} else {
				d.decl("law "+d.names.Of(law.Pkg)+"."+law.Name, law.Pkg, law.Decl)
			}
			kind := "func"
			if law.ClaimRewriteBinding() != nil {
				kind = "claim"
			}
			report(kind, LedgerNames(nil).funcLaw(law), LedgerNames(nil).funcProvider(law), d, func(inst string, keys ForeignKeys) (string, string) {
				h, w, _ := FuncLawDigest(law, keys)
				return h, w
			})
		}
		for prov, rules := range newRewriter(pkg, nil).rules {
			for _, r := range rules {
				r := r
				prov := prov
				d := newDigester()
				d.typ(r.law.Owner)
				d.typ(prov.Obj)
				roots := tableFuncs(r.conv)
				if r.ctor != nil {
					roots = append(roots, r.ctor)
				}
				for _, f := range roots {
					d.fn(f)
				}
				report("provider", LedgerNames(nil).law(r.law), LedgerNames(nil).provider(prov), d, func(inst string, keys ForeignKeys) (string, string) {
					h, w, _ := LawDigest(r.law, prov, r.conv, r.ctor, inst, keys)
					return h, w
				})
			}
		}
	}
	os.MkdirAll("../../../.probe", 0o755)
	os.WriteFile("../../../.probe/foreign.tsv", []byte(out.String()), 0o644)
}
