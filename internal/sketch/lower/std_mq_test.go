package lower

import (
	"regexp"
	"sort"
	"testing"

	"ergo.local/prototype/internal/lawledger"
	"ergo.local/prototype/internal/sketch/std"
	"ergo.local/prototype/internal/sketch/syntax"
)

// stdMqProgram is std mq/memory as one test-build program
// (stdPackageProgram): it declares the provider Store and imports std mq,
// so its test build runs each law of the operation type mq.Store against
// Store, each case on a NewStore (types.md, Laws 10). The laws run as
// std writes them: this runner restates none by hand.
var stdMqProgram = stdPackageProgram("mq/memory")

// TestStdMqLawsRun runs the laws of std mq's Store against mq/memory's
// Store with --seed 1, as ergo test --seed 1 does, and gives
// lawledger.Run each law with its source text, which the ledger rows
// must equal, and the check that its ok line was printed. Among them is
// StoreFollowsTheModel, the seeded property of the store against the
// reference model of mq/store.ergo.
//
// It builds Go because the laws run in the built test binary (ergo test),
// the only place a law runs; the checker's evaluator skips them, since
// they start tasks and share a sync.Ref.
func TestStdMqLawsRun(t *testing.T) {
	needsBuild(t)
	stdout, stderr, code := runExeArgs(t, tableExe(t, "stdmq"), "--seed", "1")
	if code != 0 {
		t.Errorf("the std mq laws failed: exit %d\n%s\n%s", code, stdout, firstLines(stderr, 20))
	}
	files, ok := std.Package("mq")
	if !ok {
		t.Fatal("std has no package mq")
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	laws := map[string]lawledger.Law{}
	for _, name := range names {
		src := files[name]
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			td, ok := d.(*syntax.TypeDecl)
			if !ok {
				continue
			}
			it, ok := td.Spec.(*syntax.InterfaceType)
			if !ok {
				continue
			}
			for _, law := range it.Laws {
				key := td.Name.Name + "." + law.Name.Name
				ran := regexp.MustCompile(`(?m)^ok law mq\.` + regexp.QuoteMeta(key) + ` for Store \(\d+ cases\)$`)
				laws["mq "+key] = lawledger.Law{
					Statement: src[law.Name.Pos():law.Body.End()],
					Check: func(t *testing.T) {
						if !ran.MatchString(stdout) {
							t.Errorf("no ok line for law mq.%s for Store:\n%s", key, stdout)
						}
					},
				}
			}
		}
	}
	if len(laws) == 0 {
		t.Fatal("std mq declares no law")
	}
	lawledger.Run(t, laws)
}
