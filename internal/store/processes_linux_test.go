package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// helperVariable selects a helper role when this test binary runs again.
const helperVariable = "ERGO_STORE_HELPER"

// helperMemory is the data limit (RLIMIT_DATA) each helper process sets on
// itself before it does any work: a bound the kernel enforces.
const helperMemory = 1 << 30

// runHelperRole runs a helper role, before TestMain observes anything,
// when the test binary was started as one (main_test.go).
func init() {
	runHelperRole = func() {
		if role := os.Getenv(helperVariable); role != "" {
			os.Exit(helper(role, os.Getenv("ERGO_STORE_ROOT")))
		}
	}
}

// entryData is the content of a writer's entry n: a header with the
// digest of its body, so a reader tells a whole entry from a part.
func entryData(tool string, n int) []byte {
	body := strings.Repeat(fmt.Sprintf("%s-%d;", tool, n), 200+n%50)
	sum := sha256.Sum256([]byte(body))
	return []byte(hex.EncodeToString(sum[:]) + "\n" + body)
}

func whole(data []byte) bool {
	head, body, ok := bytes.Cut(data, []byte("\n"))
	sum := sha256.Sum256(body)
	return ok && string(head) == hex.EncodeToString(sum[:])
}

// helper is one role of TestEvictingProcessesLoseNoLiveEntry: "writer"
// holds a live head and writes its snapshots and a gone tool's, reading
// back every one it wrote; "evictor" evicts the store to a cap below what
// the writer writes, again and again. Each exits 1 with its finding on
// standard error.
func helper(role, root string) int {
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: helperMemory, Max: helperMemory}); err != nil {
		fmt.Fprintln(os.Stderr, "setrlimit:", err)
		return 1
	}
	switch role {
	case "writer":
		live := Head{Identity: "sha256:writer"}
		if err := Register(root, live); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		for n := range 300 {
			for _, tool := range []string{"sha256:writer", "sha256:gone"} {
				path := filepath.Join(root, "std", Tag(tool), fmt.Sprintf("k%d.snap", n))
				if _, err := WriteShared(filepath.Join(root, "std", "content"), path, entryData(tool, n%40)); err != nil {
					fmt.Fprintln(os.Stderr, "write:", err)
					return 1
				}
			}
			for m := 0; m <= n; m++ {
				for _, tool := range []string{"sha256:writer", "sha256:gone"} {
					data, err := os.ReadFile(filepath.Join(root, "std", Tag(tool), fmt.Sprintf("k%d.snap", m)))
					switch {
					case err != nil && tool == "sha256:writer":
						fmt.Fprintf(os.Stderr, "live entry k%d lost: %v\n", m, err)
						return 1
					case err == nil && !whole(data):
						fmt.Fprintf(os.Stderr, "%s entry k%d read partial (%d bytes)\n", tool, m, len(data))
						return 1
					}
				}
			}
		}
		return 0
	case "evictor":
		for range 300 {
			Evict(root, LoadHeads(root), 16<<10)
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, "unknown role", role)
	return 1
}

// TestEvictingProcessesLoseNoLiveEntry is the concurrency law of eviction
// (STORE-EVICTION item 3): a process that writes and reads snapshots under
// a live head and one that evicts the same store, at once, lose no live
// entry and corrupt none: a reader of an evicted entry sees a miss, never
// a part. It runs two real processes (this test binary again, each under a
// kernel data limit) because what it checks is between processes: the
// head's liveness is the writer's flock, which the kernel keeps per open
// file and drops at exit, and a removal races another process's rename,
// link and read, which one process's goroutines share no kernel state
// with. Mutants head-not-held, evict-ignores-liveness.
func TestEvictingProcessesLoseNoLiveEntry(t *testing.T) {
	root := t.TempDir()
	start := func(role string) (*exec.Cmd, *bytes.Buffer) {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), helperVariable+"="+role, "ERGO_STORE_ROOT="+root, "GOMAXPROCS=1")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd, &stderr
	}
	writer, werr := start("writer")
	evictor, eerr := start("evictor")
	if err := writer.Wait(); err != nil {
		t.Errorf("writer: %v: %s", err, werr)
	}
	if err := evictor.Wait(); err != nil {
		t.Errorf("evictor: %v: %s", err, eerr)
	}
	// The writer has exited: its head is gone, so what it wrote is dead
	// now, and an eviction takes the store under the cap.
	r := Evict(root, LoadHeads(root), 16<<10)
	if r.After > 16<<10 {
		t.Fatalf("after the writer exited the store holds %d bytes: %+v", r.After, r.ByKind)
	}
}
