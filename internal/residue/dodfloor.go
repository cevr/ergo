package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"

	"github.com/cevr/ergo/scripts/dodfloor/static"
)

// DodFloorStatic is go run ./scripts/dodfloor -check as a rule: dodfloor's
// static rules (scripts/dodfloor/static) over every .ergo file of the
// compiler outside a testdata folder report no finding. Each file's types
// and findings are kept by its bytes; a file's findings also by every
// file's types, which its map keys are judged by.
func DodFloorStatic(t TB) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, p := range inputsOf([]string{"compiler/*.ergo"}) {
		if !strings.Contains("/"+p, "/testdata/") && !missing(filepath.Join(repo, p)) {
			files = append(files, p)
		}
	}
	if len(files) == 0 {
		t.Fatal("no .ergo file below compiler/")
	}
	mod, err := readFile(filepath.Join(repo, "compiler", "ergo.mod"))
	if err != nil {
		t.Fatal(err)
	}
	module := static.Module(mod)
	// Paths are from the root ("" joined), so what a file keeps names no
	// checkout.
	var mu sync.Mutex
	parsed := map[string]static.File{}
	parse := func(rel string) (static.File, error) {
		mu.Lock()
		f, ok := parsed[rel]
		mu.Unlock()
		if ok {
			return f, nil
		}
		src, err := readFile(filepath.Join(repo, rel))
		if err != nil {
			return static.File{}, err
		}
		f, err = static.Parse("", rel, src)
		if err == nil {
			mu.Lock()
			parsed[rel] = f
			mu.Unlock()
		}
		return f, err
	}
	type kinds struct {
		Err   string
		Kinds []static.Kind
	}
	all := map[[2]string]string{}
	h := sha256.New()
	for _, rel := range files {
		k := memoFile("dod-kinds", rel, func() kinds {
			f, err := parse(rel)
			if err != nil {
				return kinds{Err: err.Error()}
			}
			return kinds{Kinds: static.Kinds(f)}
		})
		if k.Err != "" {
			t.Errorf("%s", k.Err)
			continue
		}
		for _, x := range k.Kinds {
			all[[2]string{x.Folder, x.Name}] = x.Kind
		}
		data, _ := json.Marshal(k.Kinds)
		h.Write(data)
	}
	h.Write([]byte(module))
	sum := hex.EncodeToString(h.Sum(nil))
	var findings []static.StaticFinding
	for _, rel := range files {
		findings = append(findings, memo("dod-findings\x00"+sum, []string{rel}, func() []static.StaticFinding {
			f, err := parse(rel)
			if err != nil {
				return nil // reported with the kinds
			}
			return static.Check(f, all, "compiler", module).Findings
		})...)
	}
	static.Sort(findings)
	for _, f := range findings {
		t.Errorf("%s:%d:%d: %s: %s", f.File, f.Line, f.Col, f.Rule, f.Message)
	}
}
