package check

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// checkTestOnly is S104 at each name the program's own code reads that
// resolves to a declaration of a test file of the package (a file whose
// name ends in _test.ergo): the build without tests does not read those
// files, so it would not know the name. A test or a
// law body, in any file, is not the program and may read them.
func (c *checker) checkTestOnly() {
	if !c.hasTestFile() {
		return
	}
	declaredIn := map[Object]string{}
	for _, f := range c.pkg.Funcs {
		if f.file != nil && isTestFileName(f.file.syntax.Name) {
			declaredIn[f] = filepath.Base(f.file.syntax.Name)
		}
	}
	for _, tn := range c.pkg.Types {
		if tn.Decl == nil {
			continue
		}
		if fi := c.fileOf(tn.Decl); fi != nil && isTestFileName(fi.syntax.Name) {
			declaredIn[tn] = filepath.Base(fi.syntax.Name)
		}
	}
	if len(declaredIn) == 0 {
		return
	}
	var ids []*syntax.Ident
	called := map[*syntax.Ident]Object{}
	for id, obj := range c.pkg.Info.Uses {
		if _, ok := declaredIn[obj]; ok {
			ids = append(ids, id)
		}
	}
	// A dot call names its function by the selector, which Uses does not
	// record: the call does.
	for call, cl := range c.pkg.Info.Calls {
		if cl == nil || cl.Func == nil {
			continue
		}
		if _, ok := declaredIn[cl.Func]; !ok {
			continue
		}
		if sel, ok := call.Fun.(*syntax.SelectorExpr); ok && c.pkg.Info.Uses[sel.Sel] == nil {
			called[sel.Sel] = cl.Func
			ids = append(ids, sel.Sel)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].Pos() < ids[j].Pos() })
	for _, id := range ids {
		fi := c.fileOf(id)
		if fi == nil || isTestFileName(fi.syntax.Name) || c.pkg.OwnerOf(id) != OwnerProduction {
			continue
		}
		c.cur = fi
		c.errorf(id, CodeUnknown, "%s is declared only in %s, a test file, which the build without tests does not read: declare it in a file of the program", id.Name, declaredIn[objectAt(c.pkg.Info.Uses, called, id)])
	}
}

// objectAt is the object id names: its use, or the function its dot call
// calls.
func objectAt(uses map[*syntax.Ident]Object, called map[*syntax.Ident]Object, id *syntax.Ident) Object {
	if o, ok := uses[id]; ok {
		return o
	}
	return called[id]
}

// hasTestFile reports whether a file of the package is a test file.
func (c *checker) hasTestFile() bool {
	for _, fi := range c.files {
		if isTestFileName(fi.syntax.Name) {
			return true
		}
	}
	return false
}

// isTestFileName reports a test file: its name ends in _test.ergo.
func isTestFileName(name string) bool { return strings.HasSuffix(name, "_test.ergo") }
