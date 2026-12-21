package source

import (
	"path/filepath"
	"runtime"
	"sync"
)

// Stat is what says a file is unchanged: its size, modification and
// change times and inode.
type Stat struct {
	Size, Mtime, Ctime int64
	Ino                uint64
}

// StatAll stats each of paths (from root; a symbolic link followed) and
// calls fn with its index and stat, from up to four goroutines, each a quarter of them.
func StatAll(root string, paths []string, fn func(i int, st Stat, err error)) {
	n := min(runtime.GOMAXPROCS(0), 4)
	var wg sync.WaitGroup
	for w := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w * len(paths) / n; i < (w+1)*len(paths)/n; i++ {
				st, err := StatOf(filepath.Join(root, paths[i]))
				fn(i, st, err)
			}
		}()
	}
	wg.Wait()
}
