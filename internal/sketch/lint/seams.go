package lint

import (
	"fmt"
	"slices"
	"strings"
)

// The configured options of the layout rules seam-entrypoints and
// production-uses-test-support: package paths of the configuration, read
// as written, which no rule file compares (TestLintRulesReadNoSpelling).

func validSeamOptions(o seamOptions) error {
	for i, s := range o.Seams {
		if s.Root == "" && len(s.Packages) == 0 {
			return fmt.Errorf("seams[%d] needs root or packages", i)
		}
		for _, p := range s.Packages {
			if p == "" {
				return fmt.Errorf("seams[%d].packages holds an empty package path", i)
			}
		}
		if len(s.Entries) == 0 {
			return fmt.Errorf("seams[%d] needs at least one entry package", i)
		}
		for _, e := range s.Entries {
			if e == "" {
				return fmt.Errorf("seams[%d].entries holds an empty package path", i)
			}
			if !inSeamArea(e, s) {
				return fmt.Errorf("seams[%d]: entry %q is outside the seam area", i, e)
			}
		}
		for _, ts := range s.TestSupport {
			if ts == "" {
				return fmt.Errorf("seams[%d].testSupport holds an empty package path", i)
			}
			if !inSeamArea(ts, s) {
				return fmt.Errorf("seams[%d]: testSupport %q is outside the seam area", i, ts)
			}
		}
	}
	return nil
}

func validTestSupportOptions(o testSupportOptions) error {
	for _, p := range o.Packages {
		if p == "" {
			return fmt.Errorf("packages holds an empty package path")
		}
	}
	for seam, pkgs := range o.Seams {
		if seam == "" {
			return fmt.Errorf("seams holds an empty seam name")
		}
		for _, p := range pkgs {
			if p == "" {
				return fmt.Errorf("seams[%q] holds an empty package path", seam)
			}
		}
	}
	return nil
}

func inSeamArea(pkg string, s seamConfig) bool {
	if slices.Contains(s.Packages, pkg) {
		return true
	}
	return s.Root != "" && (pkg == s.Root || strings.HasPrefix(pkg, s.Root+"/"))
}

func seamLabel(s seamConfig) string {
	if s.Root == "" {
		return s.Entries[0]
	}
	return s.Root
}

func listed(xs []string, sep string) string { return strings.Join(xs, sep) }
