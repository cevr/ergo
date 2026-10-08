package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The general callback form: a service operation with row parameters, an
// implementation renaming them, and a callback whose rows are instantiated at
// the call site. Both targets run the handler through the implementation.
const operationRowsSource = `record Req {
    path: string,
}
service Server {
    effect fn listen<E: raises, R: uses>(handler: effect fn(Req) -> string raises { E } uses { R }) -> void raises { E } uses { R }
}
impl Fake for Server {
    effect fn listen<A: raises, B: uses>(handler: effect fn(Req) -> string raises { A } uses { B }) -> void raises { A } uses { B } {
        let out = run handler(Req { path: "/x" })
        void
    }
}
effect fn route(r: Req) -> string uses { Console } {
    run Console.log(r.path)
    r.path
}
effect fn main() -> void {
    run Server.listen(route).provide<Server>(Fake).provide<Console>(Stdout)
}
`

func TestOperationRowParametersRunOnGoAndJS(t *testing.T) {
	binary := buildTestCLI(t)
	root := t.TempDir()
	file := filepath.Join(root, "main.ef")
	if err := os.WriteFile(file, []byte(operationRowsSource), 0600); err != nil {
		t.Fatal(err)
	}
	modules, err := filepath.Abs("../../node_modules")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"go", "js"} {
		stdout, stderr, code := runTestCLIDir(t, binary, root, "", "run", file, "--target", target)
		if code != 0 || string(stdout) != "/x\n" || len(stderr) != 0 {
			t.Fatalf("%s: operation callback did not run: code=%d stdout=%q stderr=%q", target, code, stdout, stderr)
		}
	}
}
