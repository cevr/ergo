package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestDirectCompileTrimCoversTheResolvedModuleDir holds the build's one
// spelling: a compile's -trimpath rule must name the directory the compiler
// runs in as the compiler learns it, so a relative name (an IR body's file,
// ergoir.json's files) rewrites to its trimmed form and the object never
// records an absolute path under a key that cannot see it. The compiler
// reads that directory from PWD when PWD names it, and from the kernel
// (getcwd(2)) else, and the kernel resolves symbolic links while PWD keeps
// the spelling it was given; the cache's module directory may be reached
// through one (a TMPDIR of /var/folders/... on darwin). It builds no Go:
// the rule compileArgs writes is the fact under test.
//
// Mutant it alone catches: direct-module-dir-spelling (the module directory
// is not resolved, so the rule names the spelled directory and the kernel's
// answer to the compile's folder matches no rule).
func TestDirectCompileTrimCoversTheResolvedModuleDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows reparse point is not a symbolic link the kernel resolves this way")
	}
	root := t.TempDir()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	if err := os.MkdirAll(filepath.Join(real, "modules", "K", "ergoroot"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	d := &direct{
		c:      Cache{Root: t.TempDir()},
		module: Module{Dir: filepath.Join(link, "modules", "K")},
		plan:   planFile{Version: "go1.27", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, mainPath: "ergo.local/program"},
	}
	if err := d.resolveModuleDir(); err != nil {
		t.Fatal(err)
	}
	if d.module.Dir == filepath.Join(link, "modules", "K") && link != real {
		t.Fatalf("the module directory kept the spelling through the symbolic link: %s", d.module.Dir)
	}
	// A package below the module's root, as the split emits one: its own
	// directory is the compile's working folder, and PWD names the module's,
	// which is another directory, so the compiler asks the kernel.
	pkg := &goPackage{ImportPath: "ergo.local/program/ergoroot", Dir: filepath.Join(d.module.Dir, "ergoroot"), Trim: "ergo.local/program/ergoroot", Lang: "1.27"}
	args, release, err := d.compileArgs(pkg, pkg.ImportPath, strings.Repeat("0", 64), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	release()
	trim := ""
	for i, arg := range args {
		if arg == "-trimpath" && i+1 < len(args) {
			trim = args[i+1]
		}
	}
	if trim == "" {
		t.Fatalf("compile args %q carry no -trimpath", args)
	}
	t.Chdir(pkg.Dir)
	t.Setenv("PWD", d.module.Dir)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if wd == "" {
		t.Fatal("no directory")
	}
	for _, rule := range strings.Split(trim, ";") {
		if old, _, ok := strings.Cut(rule, "=>"); ok && old == wd {
			return // the rule names the directory the compiler resolves
		}
	}
	t.Fatalf("the compile's folder reads %s to the compiler, and -trimpath %q has no rule for it", wd, trim)
}
