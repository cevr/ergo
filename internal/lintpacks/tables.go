package lintpacks

import (
	"fmt"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

func kindWord(tp *check.TypeParam) string {
	switch tp.Kind {
	case check.KindErrors:
		return "errors"
	case check.KindUses:
		return "uses"
	}
	return "type"
}

func paramKinds(n *check.Named) string {
	ws := make([]string, len(n.TParams))
	for i, tp := range n.TParams {
		ws[i] = kindWord(tp)
	}
	return strings.Join(ws, ",")
}

func visible(pkg *check.Package, f func(prefixed bool, qual, name string, tn *check.TypeName)) {
	own := map[string]bool{}
	pkg.Scope.EachName(func(name string, _ check.Object) {
		own[name] = true
	})
	var prelude *check.Package
	for s := pkg.Scope.Parent(); s != nil; s = s.Parent() {
		s.EachName(func(name string, o check.Object) {
			tn, ok := o.(*check.TypeName)
			if !ok {
				return
			}
			if tn.Pkg.Prelude() {
				prelude = tn.Pkg
			}
			if own[name] {
				return
			}
			f(false, "-", name, tn)
		})
	}
	if prelude != nil && pkg != prelude {
		if tn, ok := prelude.Lookup("hashTable").(*check.TypeName); ok {
			f(true, "@prelude", "hashTable", tn)
		}
	}
	seen := map[string]bool{}
	for id, o := range pkg.Info.Uses {
		pn, ok := o.(*check.PkgName)
		if !ok || pn.Pkg == nil || seen[id.Name] {
			continue
		}
		if spec := pn.ImportSpec(); spec != nil && spec.Kind != syntax.ImportGo {
			continue
		}
		seen[id.Name] = true
		pn.Pkg.Scope.EachName(func(name string, o check.Object) {
			if tn, ok := o.(*check.TypeName); ok {
				f(true, id.Name, name, tn)
			}
		})
	}
}

func printKey(tn *check.TypeName) string {
	t := tn.Type
	if n, ok := t.(*check.Named); ok {
		if a := n.Alias(); a != nil {
			t = a
		}
	}
	key := t.String()
	if n, ok := t.(*check.Named); ok && len(n.TArgs) == 0 && n.Obj != nil {
		key = n.Obj.Name
		if n.Obj.Pkg != nil {
			key = n.Obj.Pkg.Path + "." + key
		}
	}
	return strings.ReplaceAll(t.String(), " ", "^") + " " + strings.ReplaceAll(key, " ", "^")
}

func takesParams(v *check.Named, ps []*check.TypeParam) bool {
	if len(v.TArgs) != len(ps) {
		return false
	}
	for i, a := range v.TArgs {
		if p, ok := a.(*check.TypeParam); !ok || p != ps[i] {
			return false
		}
	}
	return true
}

// PackageTables extracts the EXT and FOREIGN tables of pkg for compiler/check/load.
func PackageTables(pkg *check.Package) (string, string) {
	if pkg == nil || pkg.Info == nil || pkg.Scope == nil {
		return "", ""
	}
	var ext []string
	visible(pkg, func(prefixed bool, qual, name string, tn *check.TypeName) {
		n, ok := tn.Type.(*check.Named)
		if !ok || len(n.TParams) == 0 {
			return
		}
		head := name
		if prefixed {
			head = qual + "." + name
		}
		ext = append(ext, head+" "+paramKinds(n))
	})
	sort.Strings(ext)

	var foreign []string
	visible(pkg, func(_ bool, qual, name string, tn *check.TypeName) {
		arity, path := 0, "-"
		if n, ok := tn.Type.(*check.Named); ok {
			arity = len(n.TParams)
		}
		if tn.Pkg != nil {
			path = tn.Pkg.Path
		}
		foreign = append(foreign, fmt.Sprintf("%s %s %d %s %s", qual, name, arity, path, printKey(tn)))
	})
	visible(pkg, func(_ bool, qual, name string, tn *check.TypeName) {
		n, ok := tn.Type.(*check.Named)
		if !ok {
			return
		}
		u, ok := n.Underlying().(*check.Union)
		if !ok || u == nil || len(u.Variants) == 0 {
			return
		}
		vs := make([]string, 0, len(u.Variants))
		for _, v := range u.Variants {
			vn, ok := v.(*check.Named)
			if !ok || vn.Obj == nil || vn.Obj.Pkg != tn.Pkg {
				return
			}
			if len(n.TParams) > 0 && len(vn.TArgs) > 0 && !takesParams(vn, n.TParams) {
				continue
			}
			vs = append(vs, vn.Obj.Name)
		}
		if len(vs) == 0 {
			return
		}
		foreign = append(foreign, "@union "+qual+" "+name+" "+strings.Join(vs, ","))
	})
	sort.Strings(foreign)
	qual := "1"
	if !pkg.Qualifies() {
		qual = "0"
	}
	pkgName := pkg.Name
	if len(pkgName) == 0 {
		pkgName = "-"
	}
	foreign = append([]string{"@pkg " + pkgName + " " + pkg.Path + " " + qual}, foreign...)
	return strings.Join(ext, "\n"), strings.Join(foreign, "\n")
}
