// Command stdlaws writes the std law ledger, std/ergo.laws
// (runtime.md, Tests 10), from a fresh run of std's rewrite laws
// (stage0front.FreshStdLedger) and of the fact guards, and writes the
// declaration-only digest record beside the laws,
// compiler/stage0front/testdata/lawdecl.txt. TestStdLedgerFresh fails
// while either file and a fresh run differ. Run it from the repository
// root.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/cevr/ergo/internal/gofacts/hostguard"
	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/lawcache"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0front"
	"github.com/cevr/ergo/internal/toolchain"
)

func main() {
	// The guards of the reviewed tables in runtime/v1 run first, and the
	// checker reads their fresh lines (check.FactLedger; LAWFFI LF2d): a
	// shipped ledger with a stale or missing line would otherwise stop std
	// from checking, and this run could never refresh it. The shipped line
	// of each fresh key is dropped, so the checker reads the fresh one.
	host := hostguard.Entries(toolchain.Version)
	fresh := map[string]bool{}
	var lines []string
	for _, e := range host {
		fresh["fact "+e.Key+" "] = true
		lines = append(lines, e.Line())
	}
	var kept []string
	for _, l := range strings.Split(stdlib.Ledger(), "\n") {
		stale := false
		for k := range fresh {
			stale = stale || strings.HasPrefix(l, k)
		}
		if !stale {
			kept = append(kept, l)
		}
	}
	ledger := strings.Join(append(kept, lines...), "\n") + "\n"
	check.FactLedger = func() string { return ledger }

	root, err := build.DefaultRoot()
	if err == nil {
		var text, decl string
		// The check runs of std's laws at unchanged inputs are cached
		// (lawcache), so a second run builds and runs nothing.
		var store *lawcache.Store
		if compiler, cerr := build.CompilerIdentity(); cerr == nil {
			store = lawcache.Open(root, compiler)
		}
		text, decl, err = stage0front.FreshStdLedger(stage0front.BuildRequest{Cache: build.Cache{Root: root}, Toolchain: build.HostToolchain(), Stderr: os.Stderr, Laws: store}, host)
		build.Cache{Root: root}.LawsWritten(store.Wrote())
		if err == nil {
			err = os.WriteFile("std/ergo.laws", []byte(text), 0o644)
		}
		if err == nil {
			err = os.WriteFile("compiler/stage0front/testdata/lawdecl.txt", []byte(decl), 0o644)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stdlaws:", err)
		os.Exit(1)
	}
}
