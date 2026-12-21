package lower

import (
	"strings"
	"testing"
)

func TestGalDebugShared(t *testing.T) {
	for _, p := range []string{"html/template", "cmp"} {
		for _, u := range goBoundUses(t, p) {
			if strings.Contains(u.full, "Funcs(") || strings.Contains(u.full, "Compare(") {
				t.Logf("%s:\n%s\n%s", p, strings.Join(u.imports, "\n"), u.full)
				break
			}
		}
	}
}
