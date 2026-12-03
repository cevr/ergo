// Formats exactly the files TestFormatIsTheCorpusFixpoint names, so the tree is
// the formatter's fixpoint. Then ledger.ts re-anchors the mutant rows whose
// text the format moved. Re-runnable on any newer main, from the repo root:
//
//   go build -o bin/ergo ./cmd/ergo && bun scripts/fmtfix/run.ts && bun scripts/fmtfix/ledger.ts
//
// It refuses (exit 1) when a named file breaks for a reason other than format.
import { $ } from "bun";
import { resolve } from "node:path";

// LIST_TEST prints each corpus file TestFormatIsTheCorpusFixpoint names, with
// what broke ("fmt" when the file only is not formatted).
const LIST_TEST = String.raw`package syntax_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestFmtfixList prints each corpus file TestFormatIsTheCorpusFixpoint names.
func TestFmtfixList(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for _, in := range syntax.CorpusSources(t) {
		f, err := syntax.Parse(in.Src)
		if err != nil {
			continue
		}
		out, broke := roundTrip(f)
		if broke == "" && formatted(root, in.Name) && out != in.Src {
			broke = "fmt"
		}
		if broke != "" {
			rel, _ := filepath.Rel(root, in.Name)
			fmt.Println("FMTFIX", rel, broke)
		}
	}
}
`;

const root = resolve(import.meta.dir, "..", "..");
const listTest = root + "/internal/stage0/syntax/zz_fmtfix_list_test.go";
await Bun.write(listTest, LIST_TEST);
const out = await $`cd ${root} && go test -v -count=1 -run '^TestFmtfixList$' ./internal/stage0/syntax`.nothrow().text();
await $`rm ${listTest}`;
if (!out.includes("--- PASS: TestFmtfixList")) {
  console.log(out);
  process.exit(1);
}
const lines = out.split("\n").filter((l) => l.startsWith("FMTFIX "));
const bad = lines.filter((l) => !l.endsWith(" fmt"));
if (bad.length) {
  console.log("NOT FORMAT-ONLY:\n" + bad.join("\n"));
  process.exit(1);
}
const files = lines.map((l) => l.split(" ")[1]);
console.log(`${files.length} files`);
if (files.length) await $`cd ${root} && bin/ergo fmt ${files}`.quiet();
