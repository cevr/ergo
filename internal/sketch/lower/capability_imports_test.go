package lower

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	v1 "ergo.local/prototype/runtime/v1"
)

// The capability packages of the runtime (v1.Packages, FT8) and the heavy
// part of Go's library that each holds: a program links it only when it
// calls a body of a package that imports it.
const (
	httpPackage = "ergo.local/prototype/runtime/v1/http" // net/http
	execPackage = "ergo.local/prototype/runtime/v1/exec" // os/exec
)

// heavyPackages are the Go packages that only a capability package of the
// runtime imports: net/http (http), os/exec (exec), crypto/sha256
// (digest) and log/slog (redact).
var heavyPackages = []string{"net/http", "os/exec", "crypto/sha256", "log/slog"}

// pureLinkPackages is the plan's bound (TESTSPEED FT8) on the packages a
// pure program links: the core runtime and what it needs.
const pureLinkPackages = 80

// TestBaseImportsOnlyWhatIsUsed: a lowered program imports a capability
// package of the runtime only when it calls one of its bodies, and the
// core runtime/v1 links none of the Go library those packages hold. A pure
// program's link holds none of heavyPackages and at most
// pureLinkPackages packages; one that parses an HTTP query imports
// runtime/v1/http, whose net/http it then links, and links no os/exec or
// log/slog; one that runs a program imports runtime/v1/exec and links no
// HTTP, digest or slog. Each program type-checks, so an import the lowering
// leaves out is a build failure, never a silent stub. It reads the
// lowered import list and `go list -deps` of the emitted module, which
// loads the packages and compiles nothing. Mutants (lower ledger):
// ft-core-imports-http (the core imports net/http again),
// ft-capability-import-missing (runtimePkg names the core for a
// capability package's body).
func TestBaseImportsOnlyWhatIsUsed(t *testing.T) {
	cases := []struct {
		name, src string
		imports   []string // the capability packages main.go imports
		links     []string // the heavyPackages its link holds; it holds no other
	}{
		{"pure", `func fib(n int) int {
	if n < 2 {
		return n
	}
	fib(n-1) + fib(n-2)
}

func main() needs Console {
	Console.Println("fib \(fib(20))")
}
`, nil, nil},
		{"query", `import http

func main() needs Console {
	for f in http.ParseQuery("a=1&b=2") {
		Console.Println(f.Name + "=" + f.Value)
	}
}
`, []string{httpPackage}, []string{"net/http", "crypto/sha256"}},
		{"process", `import exec

func main() needs Console | Ambient {
	with context { exec.Runner: exec.NewHost() } {
		let r = exec.Runner.Run(exec.New("true", []string{})) catch {
		case exec.NotFound, exec.Denied, exec.Failed:
			return
		}
		Console.Println("status \(r.Status)")
	}
}
`, []string{execPackage}, []string{"os/exec"}},
	}
	var programs []*lowered
	for _, c := range cases {
		o := mustLower(t, c.name, c.src)
		programs = append(programs, o)
		f, err := parser.ParseFile(token.NewFileSet(), "main.go", o.mainGo(), parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		var caps []string
		for _, spec := range f.Imports {
			if p, _ := strconv.Unquote(spec.Path.Value); v1.IsRuntimePackage(p) && p != v1.Packages[0] {
				caps = append(caps, p)
			}
		}
		if !slices.Equal(caps, c.imports) {
			t.Errorf("%s imports the capability packages %v, want %v", c.name, caps, c.imports)
		}
		deps := moduleDeps(t, o)
		var heavy []string
		for _, p := range heavyPackages {
			if slices.Contains(deps, p) {
				heavy = append(heavy, p)
			}
		}
		if !slices.Equal(heavy, c.links) {
			t.Errorf("%s links %v of %v, want %v (%d packages)", c.name, heavy, heavyPackages, c.links, len(deps))
		}
		if c.imports == nil && len(deps) > pureLinkPackages {
			t.Errorf("%s links %d packages, want at most %d:\n%s", c.name, len(deps), pureLinkPackages, strings.Join(deps, "\n"))
		}
		t.Logf("%s links %d packages", c.name, len(deps))
	}
	typecheckGo(t, programs)
}

// moduleDeps is `go list -deps` of the emitted module of o: every package
// its link holds. It builds Go because the closure of Go's standard
// library is the go command's to compute, and only as far as `go list`
// does: it loads the packages and compiles none, so it needs no full tier.
func moduleDeps(t *testing.T, o *lowered) []string {
	t.Helper()
	root := t.TempDir()
	write := func(rel string, data []byte) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte(goMod))
	write("main.go", []byte(o.mainGo()))
	for _, f := range Runtime() {
		write(f.Path, f.Data)
	}
	cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps of %s: %v\n%s", o.name, err, firstLines(stderr.String(), 20))
	}
	return strings.Fields(string(out))
}
