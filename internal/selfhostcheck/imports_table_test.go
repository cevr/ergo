package selfhostcheck

import (
	"reflect"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
)

// The tables check/expr and check/infer read type every import of the
// package through the foreign table, Ergo imports included, as before S3t
// r3; typedump reads an Ergo import's interface instead (goKinds, goTypes).
// Adopting r3's interfaces in check/expr is a follow-up of S3d11.

// goKindsAll is goKinds' tables with every import's generic types.
func goKindsAll(pkg *check.Package) (local, ext []string) { return goKindsOf(pkg, true) }

// goTypesAll is goTypes' tables with every import's types and their unions.
func goTypesAll(pkg *check.Package) (fields, foreign []string) { return goTypesOf(pkg, true) }

// unionLines is "@union QUAL NAME V,…" per union pkg can name that is not
// its own and has no parameters, each variant a record of the union's
// package.
func unionLines(pkg *check.Package) []string {
	var out []string
	visible(pkg, true, func(qual, name string, tn *check.TypeName) {
		n, ok := tn.Type.(*check.Named)
		if !ok || len(n.TParams) > 0 {
			return
		}
		u, ok := fieldOf(reflect.ValueOf(n), "under").Interface().(*check.Union)
		if !ok || u == nil || len(u.Variants) == 0 {
			return
		}
		vs := make([]string, 0, len(u.Variants))
		for _, v := range u.Variants {
			vn, ok := v.(*check.Named)
			if !ok || vn.Obj == nil || vn.Obj.Pkg != tn.Pkg {
				return
			}
			vs = append(vs, vn.Obj.Name)
		}
		out = append(out, "@union "+qual+" "+name+" "+strings.Join(vs, ","))
	})
	return out
}
