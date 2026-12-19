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

func TestZZProbe3(t *testing.T) {
	var out strings.Builder
	for _, path := range stdlib.Packages() {
		pkg, _ := check.Std.Import(path)
		for _, law := range pkg.FunctionRewrites() {
			d := newDigester()
			if claim := law.ClaimRewriteBinding(); claim != nil {
				d.derived = true
				d.claimLaw(law, claim, law.RewriteInfo())
			} else {
				d.decl("law "+d.names.Of(law.Pkg)+"."+law.Name, law.Pkg, law.Decl)
			}
			var ks []string
			for k := range d.decls {
				h, _, _ := strings.Cut(k, "\n")
				ks = append(ks, h)
			}
			sort.Strings(ks)
			for _, h := range ks {
				fmt.Fprintf(&out, "KEY %s|%s|%s\n", LedgerNames(nil).funcLaw(law), LedgerNames(nil).funcProvider(law), h)
			}
		}
	}
	os.WriteFile("../../../.probe/gokeys.txt", []byte(out.String()), 0o644)
}
