package toolchain

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPatchedIdentityKeysTheCache: Go's build cache keeps the stock and
// the patched compile's objects apart on exactly the targets where the
// patch changes what the compile writes without -ergoir (the bounds fix of
// golang/go#83150, boundsMisreported), and shares them on every other
// target. The go command keys a release's compile action on the compile's
// -V=full line; the patched compile names the fix there (ergoIdentity in
// the patch's objabi/ergo_identity.go) on those targets only. A package
// that holds the fix's site (a constant index above 31) is built for
// amd64 and arm64 by the stock release, then by the patched one, in one
// GOCACHE: the patched build compiles it again on arm64 and reuses the
// stock object on amd64. With the flag.go hook dropped from the patch
// (gobounds-identity-unmarked, run with ERGO_TOOLCHAIN_TEST_IR naming a
// lock directory that holds the mutated patch and its digest) the arm64
// build reuses an object the fix would have written differently.
//
// It builds Go because the question is what the go command's cache does
// with two compiler binaries; no in-process check reaches it.
func TestPatchedIdentityKeysTheCache(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds the patched compile")
	}
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("go env GOROOT: %v", err)
	}
	source := strings.TrimSpace(string(out))
	c := PatchConfig{Cache: t.TempDir(), Source: source}
	if dir := os.Getenv("ERGO_TOOLCHAIN_TEST_IR"); dir != "" {
		c.lock = os.DirFS(dir)
	}
	patched, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	mod := t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module example.com/b\n\ngo 1.27\n",
		"b.go":   "package b\n\n// At reads index 40, a constant above 31: the site of golang/go#83150.\nfunc At(xs []int) int { return xs[40] }\n",
	} {
		if err := os.WriteFile(filepath.Join(mod, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cache := t.TempDir()
	build := func(goroot, goarch string) string {
		t.Helper()
		cmd := exec.Command(filepath.Join(source, "bin", "go"+exe()), "build", "-x", ".")
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "GOROOT="+goroot, "GOOS=linux", "GOARCH="+goarch, "GOCACHE="+cache,
			"GOTOOLCHAIN=local", "GOFLAGS=", "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("GOROOT=%s GOARCH=%s go build: %v\n%s", goroot, goarch, err, stderr.String())
		}
		return stderr.String()
	}
	for _, goarch := range []string{"amd64", "arm64"} {
		if !strings.Contains(build(source, goarch), "-p example.com/b ") {
			t.Fatalf("%s: the stock build did not compile example.com/b into the new cache", goarch)
		}
		compiled := strings.Contains(build(patched.Root, goarch), "-p example.com/b ")
		switch {
		case boundsMisreported[goarch] && !compiled:
			t.Errorf("%s: the patched build reused the stock object, which the bounds fix writes differently", goarch)
		case !boundsMisreported[goarch] && compiled:
			t.Errorf("%s: the patched build compiled again a package it writes as the stock compile does: the identity differs where the output cannot", goarch)
		}
	}
}
