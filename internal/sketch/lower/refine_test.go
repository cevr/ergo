package lower

import "testing"

// TestRefinedParseLowersAsFailure is the smallest repro of the L6 bug: a
// refined type of an imported package derives ParsePort, which fails the
// prelude's Unsatisfied, but the lowering gave Unsatisfied no Error method
// and returned it as the Port result, so the Go did not type-check
// (examples/confparse). Mutant: drop the prelude's error-type mark of
// Unsatisfied.
// The library is `ports`, not `net`: std has its own net since c2091df385.
func TestRefinedParseLowersAsFailure(t *testing.T) {
	lib := checkPackage(t, "ports", []pkgSource{{"/ergo-test/ports/port.ergo", `type Port int where 1 <= it && it <= 65535

func Or(n int, d Port) Port {
	ParsePort(n) catch {
	case Unsatisfied:
		d
	}
}
`}}, nil)
	main := checkPackage(t, "main", []pkgSource{{"/ergo-test/main/main.ergo", `import ports

func main() needs Console {
	let p = ports.ParsePort(8080) catch {
	case Unsatisfied as u:
		Console.Println(u.Where)
		ports.Or(0, 80)
	}
	Console.Println("\(int(p))")
}
`}}, pkgImporter{"ports": lib.Package})
	main.Imports = []Unit{lib}
	typecheckGo(t, []*lowered{mustLowerUnit(t, "refined", main, false)})
}
