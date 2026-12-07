//go:build linux || darwin

package hostguard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cevr/ergo/runtime/v1/hostfs"
)

// statfsCalls is the guard of the Statfs row: hostfs declares Statfs on
// linux and darwin alone, the platforms a binding holds for
// (gobind.Platforms), so those are the platforms the row exists on.
func statfsCalls() map[string]func(s ambient) error {
	return map[string]func(s ambient) error{hostfs.Path + ".Statfs": statfsCheck}
}

// statfsCheck: Statfs of a relative path resolves in the active state's
// working directory and returns valid filesystem byte capacities.
func statfsCheck(s ambient) error {
	dir := "hg-statfs-" + filepath.Base(s.dir)
	defer clean(s, dir)
	if err := os.Mkdir(at(s, dir), 0o755); err != nil {
		return err
	}
	info, err := hostfs.Statfs(dir)
	if err != nil {
		return err
	}
	if info.Total <= 0 || info.Free < 0 || info.Available < 0 || info.Free > info.Total || info.Available > info.Total {
		return fmt.Errorf("Statfs(%s) in %s returned invalid metrics %+v", dir, s.dir, info)
	}
	if _, err := hostfs.Statfs("hg-statfs-missing"); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("Statfs(hg-statfs-missing) in %s is %v, want NotExist", s.dir, err)
	}
	return nil
}
