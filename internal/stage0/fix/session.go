package fix

import (
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0front"
)

// checkDir is stage0front.CheckDir through the run's shared session when
// there is one: a package the run already checked with the same texts and
// options is taken, not checked again (ergo fix's one check a package).
func checkDir(s *stage0front.CheckSession, dir string) (stage0front.Analysis, error) {
	if s != nil {
		return s.CheckDir(dir)
	}
	return stage0front.CheckDir(dir)
}

// checkDirOptions is stage0front.CheckDirOptions through the run's shared
// session when there is one.
func checkDirOptions(s *stage0front.CheckSession, dir string, texts map[string]string, opts check.Options) (stage0front.Analysis, error) {
	if s != nil {
		return s.CheckDirOptions(dir, texts, opts)
	}
	return stage0front.CheckDirOptions(dir, texts, opts)
}

// discoverPackages is stage0front.DiscoverPackages through the run's
// shared session when there is one: the discovery reads the trees the
// session parsed (ergo fix parses each file once).
func discoverPackages(s *stage0front.CheckSession, dir string) ([]stage0front.PackageTarget, error) {
	if s != nil {
		return s.DiscoverPackages(dir)
	}
	return stage0front.DiscoverPackages(dir)
}
