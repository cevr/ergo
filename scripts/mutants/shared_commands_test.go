package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSharedCommandsResolve catches mutants-shared-cmd-merge-dropped,
// mutants-shared-cmd-redeclare-accepted and
// mutants-shared-cmd-writeback-leaks: the shared commands of
// scripts/mutants/commands.json are merged into every ledger that reads
// them, a ledger redeclaring one is refused, and a written ledger carries
// only its own commands again.
func TestSharedCommandsResolve(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	shared, err := loadSharedCommands(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"nb2agree":          {"sh", "-c", "cd {root} && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && out=$(mktemp -d /tmp/nb2agree-mutant-XXXXXX) && sh compiler/nb2/nb2agree.sh \"$out\""},
		"nb2agree-prebuilt": {"sh", "-c", "cd {root} && go run ./scripts/nativert-prebuilt && go build -o bin/ergo ./cmd/ergo && sh compiler/nb2/nb2agree.sh /tmp/nb2agree-mutant"},
		"nb2asserts":        {"sh", "-c", "cd {root} && go build -o bin/ergo ./cmd/ergo && sh compiler/nb2/nb2asserts.sh /tmp/nb2asserts-mutant"},
		"residue":           {"go", "run", "./scripts/residue"},
	}
	for name, words := range want {
		if got := shared[name]; !slices.Equal(got, words) {
			t.Errorf("shared command %q = %v; want %v", name, got, words)
		}
	}
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "scripts", "mutants", "commands.json"), `{"residue":["go","run","./scripts/residue"]}`)
	path := filepath.Join(tmp, "p", "testdata", "mutants.json")
	writeFile(t, path, `{"commands":{"mine":["sh","-c","true"]},"mutants":[{"name":"x","file":"p.go","from":"a","to":"b","killers":["command:residue","command:mine"]}]}`)
	l, err := readLedger(tmp, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Commands["residue"]; !slices.Equal(got, []string{"go", "run", "./scripts/residue"}) {
		t.Errorf("merged residue = %v; want the shared words", got)
	}
	if got := l.Commands["mine"]; !slices.Equal(got, []string{"sh", "-c", "true"}) {
		t.Errorf("local mine = %v; want its own words kept", got)
	}
	out := filepath.Join(tmp, "out.json")
	if err := writeLedger(out, l); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Commands map[string][]string `json:"commands"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw.Commands["residue"]; ok {
		t.Errorf("written ledger redeclares the shared residue: %v", raw.Commands)
	}
	if got := raw.Commands["mine"]; !slices.Equal(got, []string{"sh", "-c", "true"}) {
		t.Errorf("written mine = %v; want its own words kept", got)
	}
	writeFile(t, path, `{"commands":{"residue":["go","run","./scripts/residue"]},"mutants":[{"name":"x","file":"p.go","from":"a","to":"b","killers":["command:residue"]}]}`)
	if _, err := readLedger(tmp, path, nil); err == nil || !strings.Contains(err.Error(), "redeclares the shared") {
		t.Fatalf("redeclaring the shared residue: err = %v; want a redeclare refusal", err)
	}
}
