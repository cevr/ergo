package selfhostcheck

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// mappedAssetFixtures are the programs of testdata/mapped_asset, each a
// module: a file asset mapped clean and read (clean), one mapped clean
// and not read (unusedasset: S110 names the asset's stem), a mapper's
// diagnostic in the asset (assetdiag) and in a companion
// (companiondiag), and an inline derive whose mapper refuses a token of
// a literal with an escape before it (inlineliteral) or of a companion
// (inlinecompanion).
var mappedAssetFixtures = []string{"clean", "unusedasset", "assetdiag", "companiondiag", "inlineliteral", "inlinecompanion", "../mapped_datafile/jsonc", "../mapped_datafile/json5", "../mapped_datafile/toml", "../mapped_datafile/yaml", "../mapped_datafile/markdown"}

// TestCheckAgreesOnAMappedAsset checks each mapped_asset program as
// `ergo check` does on both sides: Stage 0 (`ergo check --json`) and
// the self-hosted checker (checkdump -program). The two say the same
// lines (code, file, line, column, length, message), and the clean
// program has none: the self-hosted checker reads the module's map
// lines, runs the mapper on compiler/eval, checks the generated package
// and places a mapper's diagnostic in the asset, the companion or the
// literal, as Stage 0 does.
//
// It builds Go because checkdump is the Ergo program under test: only its
// lowered, built form runs the check.
func TestCheckAgreesOnAMappedAsset(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	ergo := ergoCLI(t, ctx)
	bin := filepath.Join(t.TempDir(), "checkdump")
	if o, err := runCompiler(t, ctx, ergo, "build", "-o", bin, "./cmd/checkdump"); err != nil {
		t.Fatalf("ergo build ./cmd/checkdump: %v\n%s", err, o)
	}
	var targets []string
	for _, f := range mappedAssetFixtures {
		targets = append(targets, filepath.ToSlash(filepath.Join("conformance", "check", "accept", "selfhostcheck", "mapped_asset", f))+"/...")
	}
	got := programLines(t, runDump(t, ctx, bin, append([]string{"-std", stdDir(), "-threads", "1", "-program", repoRoot()}, targets...)...))
	for i, tg := range targets {
		want := goProgramLines(t, ctx, ergo, tg)
		w, g := checkLinesText(want), checkLinesText(got[tg])
		if w != g {
			t.Errorf("%s: Stage 0 and checkdump -program differ\nStage 0:\n%s\ncheckdump:\n%s", tg, w, g)
		}
		if mappedAssetFixtures[i] == "clean" && len(want) > 0 {
			t.Errorf("%s: want no diagnostic, Stage 0 says\n%s", tg, w)
		}
	}
}

// checkLinesText is ls one line each, in order.
func checkLinesText(ls []checkLine) string {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l.String() + "\n")
	}
	return b.String()
}
