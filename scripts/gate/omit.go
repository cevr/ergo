package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// omitVariable names the package directories, comma-separated, that a
// full-tier run leaves out (ERGO_GATE_OMIT): their go test steps and
// closure sweeps are not declared. Only the plain full tier honours it; a
// run with it records no whole gate and no red lines, and ends on a
// "partial" line, never the full tier's pass line.
const omitVariable = "ERGO_GATE_OMIT"

// omittable is every directory a run may omit, with the reason. The list is
// closed, so no red package is quieted by an environment variable. It is
// also the one list of packages the fast tier gives no step (tier.go
// planOf): a frozen package costs that step for nothing. The full tier and
// the deep runner still run it.
var omittable = map[string]string{
	"internal/experimental/irspike": "frozen Go-route IR path: the deep runner runs it on a bump or a diff under itself, internal/stage0 or internal/linked",
}

// omittedDirs reads the omitted directories from value: none when it is
// empty, an error when one is not in omittable.
func omittedDirs(value string) ([]string, error) {
	var dirs []string
	for _, dir := range strings.Split(value, ",") {
		dir = strings.Trim(strings.TrimSpace(dir), "/")
		dir = strings.TrimPrefix(dir, "./")
		if dir == "" {
			continue
		}
		if _, ok := omittable[dir]; !ok {
			return nil, fmt.Errorf("%s: %s is not a directory the gate may omit (scripts/gate/omit.go)", omitVariable, dir)
		}
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	return dirs, nil
}

// withoutOmitted drops from packages (import paths of module) each package
// in an omitted directory or below it; a directory that holds no package
// of packages is an error.
func withoutOmitted(module string, packages, dirs []string) ([]string, error) {
	under := func(pkg, dir string) bool {
		path := module + "/" + dir
		return pkg == path || strings.HasPrefix(pkg, path+"/")
	}
	for _, dir := range dirs {
		if !slices.ContainsFunc(packages, func(pkg string) bool { return under(pkg, dir) }) {
			return nil, fmt.Errorf("%s: %s is not a package of the tree", omitVariable, dir)
		}
	}
	return slices.DeleteFunc(slices.Clone(packages), func(pkg string) bool {
		return slices.ContainsFunc(dirs, func(dir string) bool { return under(pkg, dir) })
	}), nil
}

// omittedFromEnvironment is the run's omission, from omitVariable.
func omittedFromEnvironment() ([]string, error) {
	return omittedDirs(os.Getenv(omitVariable))
}
