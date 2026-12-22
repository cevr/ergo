package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cevr/ergo/internal/stage0front"
)

// discoverWalk is stage0front.DiscoverPackagesThrough for a walk (DIR/...)
// of check, test, lint or build: the packages stage0front.NativeOnlyWalk
// keeps. Each one it leaves out is one line on standard output
// (nativeOnlyNotice), and the walk's exit is that of the packages it ran.
func discoverWalk(fsys stage0front.FS, dir string) ([]stage0front.PackageTarget, error) {
	packages, err := stage0front.DiscoverPackagesThrough(fsys, dir)
	if err != nil {
		return nil, err
	}
	if !stage0front.NativeOnlyMentioned(dir) {
		return packages, nil // the load reads every text that would say otherwise
	}
	kept, _ := stage0front.NativeOnlyWalk(fsys, packages)
	return kept, nil
}

// nativeOnlyNotice prints the line of each package a walk of check, test,
// lint or build leaves out (stage0front.NativeOnlyWalk), once per command,
// for each DIR/... among its targets, before the packages run. A discovery
// that fails prints nothing: the walk reports it. A tree that reaches no
// extern c by its text (stage0front.NativeOnlyMentioned) is not discovered
// here, so a warm answer parses nothing more.
func nativeOnlyNotice(opts fileOptions) {
	for _, t := range append([]string{opts.file}, opts.more...) {
		dir := filepath.Dir(filepath.Clean(t))
		if !recursivePattern(t) || !stage0front.NativeOnlyMentioned(dir) {
			continue
		}
		packages, err := stage0front.DiscoverPackages(dir)
		if err != nil {
			continue
		}
		_, left := stage0front.NativeOnlyWalk(nil, packages)
		for _, n := range left {
			fmt.Fprintln(os.Stdout, n.Line())
		}
	}
}
