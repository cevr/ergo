package lower

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
)

func TestZZProbe2(t *testing.T) {
	entries, _ := ParseLedger(stdlib.Ledger())
	var out strings.Builder
	for _, path := range []string{"json", "xml"} {
		pkg, _ := check.Std.Import(path)
		ev := NewLedgerEvidence(pkg, nil, entries, ShippedForeignKeys())
		for prov, rules := range newRewriter(pkg, nil).rules {
			for _, r := range rules {
				for _, e := range entries {
					if e.Law != LedgerNames(nil).law(r.law) || e.Provider != LedgerNames(nil).provider(prov) {
						continue
					}
					h1, w1, b1 := LawDigest(r.law, prov, r.conv, r.ctor, e.Instance, ShippedForeignKeys())
					h2, _, _ := LawDigest(r.law, prov, r.conv, nil, e.Instance, ShippedForeignKeys())
					dg, w3, b3 := ev.digest(ledgerKey(e.Law, e.Provider, e.Instance, ""), r.law, prov, e.Instance)
					fmt.Fprintf(&out, "%s %s inst=%q ledger=%s with=%s build=%q | ld=%s w=%s b=%q | noctor=%s | ev=%s w=%s b=%q\n", e.Law, e.Provider, e.Instance, e.Digest, e.With, e.Build, h1, w1, b1, h2, dg, w3, b3)
					break
				}
			}
		}
	}
	os.WriteFile("../../../.probe/p2.txt", []byte(out.String()), 0o644)
}
