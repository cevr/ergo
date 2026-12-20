package lower

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
)

func TestZZProbeKeys(t *testing.T) {
	var out, full []string
	for _, path := range stdlib.Packages() {
		pkg, err := check.Std.Import(path)
		if err != nil {
			continue
		}
		for _, law := range pkg.FunctionRewrites() {
			d := newDigester()
			if claim := law.ClaimRewriteBinding(); claim != nil {
				d.derived = true
				d.claimLaw(law, claim, law.RewriteInfo())
			} else {
				d.decl("law "+d.names.Of(law.Pkg)+"."+law.Name, law.Pkg, law.Decl)
			}
			e := FuncLawEntry(law, nil, "", nil)
			for k := range d.decls {
				h := sha256.Sum256([]byte(k))
				out = append(out, e.Law+"|"+e.Provider+"\t"+strings.SplitN(k, "\n", 2)[0]+"\t"+hex.EncodeToString(h[:4]))
				if hx := hex.EncodeToString(h[:4]); hx == "829b3820" || hx == "155d37ee" || hx == "5ebfe8fb" {
					full = append(full, hx+"\n"+k)
				}
			}
		}
	}
	sort.Strings(out)
	os.WriteFile("../../../zz_go_full.txt", []byte(strings.Join(full, "\n=====\n")), 0o644)
	if err := os.WriteFile("../../../zz_go_keys.txt", []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
