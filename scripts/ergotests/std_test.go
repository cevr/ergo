package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStdLawsRunInPackage: a std package's law is a killer (STD-LAW-RUN,
// Laws and proofs). It runs in-package, as std is checked: json's
// OptionOfUndoesOptional calls the package's private codec, which a folder
// check refuses (S108), so before this the law could not run at all. A std
// law check time leaves incomplete for the package step pool is decided by
// `ergo test . --law L`, as any other package's: check decided nothing
// (StringBytesReadsString, once the laws before it spent the pool). A std
// law check time skips, or cannot reach natively, is no killer: ergo test
// cannot check a std folder, so it is not asked.
//
// Mutants (testdata/mutants.json): stdlaw-std-as-folder,
// stdlaw-undecided-std-asks-ergo (a skipped std law asks ergo),
// stdlaw-budget-incomplete-not-asked (a budget-incomplete one does not).
func TestStdLawsRunInPackage(t *testing.T) {
	json := filepath.Join("..", "..", "std", "json")
	var out strings.Builder
	if code := runKiller(&out, []string{json}, "law:OptionOfUndoesOptional", ""); code != 0 {
		t.Errorf("-killer law:OptionOfUndoesOptional %s: exit %d, want 0 (it holds in-package)\n%s", json, code, out.String())
	}
	log := filepath.Join(t.TempDir(), "ergo.log")
	ergo := filepath.Join(t.TempDir(), "ergo.sh")
	if err := os.WriteFile(ergo, []byte("#!/bin/sh\necho \"$PWD $*\" > "+log+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runKiller(&out, []string{json}, "law:Text.SepAfterSet", ergo); code != 1 {
		t.Errorf("-killer law:Text.SepAfterSet (skipped at check time: tested, not proved): exit %d, want 1\n%s", code, out.String())
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("a std law skipped at check time asked ergo test, which cannot check a std folder")
	}

	// A std law the package step pool leaves incomplete is decided by
	// ergo test . --law L, as any other package's: check decided nothing.
	out.Reset()
	if code := runKiller(&out, []string{json}, "law:StringBytesReadsString", ergo); code != 0 {
		t.Fatalf("-killer law:StringBytesReadsString (incomplete for the package step pool): exit %d, want 0 (ergo test decides it)\n%s", code, out.String())
	}
	if data, err := os.ReadFile(log); err != nil || !strings.HasSuffix(string(data), " test . --law StringBytesReadsString\n") {
		t.Errorf("ergo ran as %q (%v); want a test . --law StringBytesReadsString in %s", data, err, json)
	}
}
