package rpcgen

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Imports records the packages a generated file may name and resolves name
// clashes by one rule: the first package of a name keeps its name, and any
// later package of the same name gets a deterministic alias derived from
// its import path (and stable regardless of the order packages were added).
type Imports struct {
	fixedOrder   []string
	fixed        map[string]string
	contractPkg  *check.Package
	contract     string
	contractName string
	deps         map[string]string
	needStdAPI   bool
	names        map[string]string
}

// NewImports returns an empty import planner.
func NewImports() *Imports {
	return &Imports{
		fixed: map[string]string{},
		deps:  map[string]string{},
	}
}

// AddFixedMap records a table of fixed imports (sorted by path for
// deterministic order).
func (m *Imports) AddFixedMap(fixed map[string]string) {
	paths := make([]string, 0, len(fixed))
	for p := range fixed {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		m.AddFixed(p, fixed[p])
	}
}

// AddFixed records a fixed import path whose qualifier name is fixed by
// generated templates (for example "rpc", "json", or the hub's apiPath).
func (m *Imports) AddFixed(path, name string) {
	if path == "" {
		return
	}
	if _, ok := m.fixed[path]; !ok {
		m.fixedOrder = append(m.fixedOrder, path)
	}
	m.fixed[path] = name
	delete(m.deps, path)
	m.names = nil
}

// SetContract records the contract package itself (whose root check names it
// main, so generated source imports it by path with default name name).
func (m *Imports) SetContract(path, name string) {
	m.contract = path
	m.contractName = name
	delete(m.deps, path)
	m.names = nil
}

// SetContractPkg records the *check.Package pointer of the contract package
// so types belonging to it map to m.contract rather than "main".
func (m *Imports) SetContractPkg(pkg *check.Package) {
	m.contractPkg = pkg
}

// SetStdAPI marks that the generated file may use std api (named "api", or
// "ergoapi" when another imported package uses "api").
func (m *Imports) SetStdAPI() {
	m.needStdAPI = true
	m.names = nil
}

// Add records a dependency package p by its path and package name.
func (m *Imports) Add(p *check.Package) {
	if p == nil || p.Path == "" {
		return
	}
	if (m.contractPkg != nil && p == m.contractPkg) || p.Path == m.contract {
		return
	}
	if _, ok := m.fixed[p.Path]; ok {
		return
	}
	m.deps[p.Path] = p.Name
	m.names = nil
}

// AddPath records a dependency package by path and default name.
func (m *Imports) AddPath(path, name string) {
	if path == "" || path == m.contract {
		return
	}
	if _, ok := m.fixed[path]; ok {
		return
	}
	m.deps[path] = name
	m.names = nil
}

// CollectType records every package named when formatting t using add.
func CollectType(t check.Type, add func(*check.Package) string) {
	if t == nil {
		return
	}
	switch u := t.(type) {
	case *check.Named:
		if a := u.Alias(); a != nil {
			CollectType(a, add)
			return
		}
		add(u.Obj.Pkg)
		for _, a := range u.TArgs {
			CollectType(a, add)
		}
	case *check.Slice:
		CollectType(u.Elem, add)
	case *check.Array:
		CollectType(u.Elem, add)
	case *check.Map:
		CollectType(u.Key, add)
		CollectType(u.Elem, add)
	case *check.Tuple:
		for _, e := range u.Types {
			CollectType(e, add)
		}
	}
}

// ValidImportIdent reports whether s is a valid non-blank, non-keyword
// identifier that a plain import can bind in Ergo.
func ValidImportIdent(s string) bool {
	if s == "" || s == "_" || syntax.IsKeyword(s) {
		return false
	}
	for i, r := range s {
		if r != '_' && !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

func sanitizeImportSegment(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// ClashAlias derives a deterministic valid import alias from path that is
// not in used.
func ClashAlias(path string, used map[string]bool) string {
	segs := strings.Split(path, "/")
	for k := 1; k <= len(segs); k++ {
		cand := sanitizeImportSegment(strings.Join(segs[len(segs)-k:], "_"))
		if ValidImportIdent(cand) && !used[cand] {
			return cand
		}
	}
	base := sanitizeImportSegment(strings.Join(segs, "_"))
	if !ValidImportIdent(base) {
		base = "p_" + base
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s_%d", base, n)
		if !used[cand] {
			return cand
		}
	}
}

func assignImportName(path, def string, used map[string]bool, names map[string]string) {
	if ValidImportIdent(def) && !used[def] {
		names[path] = def
		used[def] = true
		return
	}
	alias := ClashAlias(path, used)
	names[path] = alias
	used[alias] = true
}

// Resolve computes the deterministic path -> qualifier mapping for all
// recorded imports.
func (m *Imports) Resolve() map[string]string {
	names := map[string]string{}
	used := map[string]bool{}
	for _, p := range m.fixedOrder {
		name := m.fixed[p]
		names[p] = name
		used[name] = true
	}
	if m.contract != "" {
		if _, ok := names[m.contract]; !ok {
			assignImportName(m.contract, m.contractName, used, names)
		}
	}
	depPaths := make([]string, 0, len(m.deps))
	for p := range m.deps {
		if _, ok := names[p]; !ok {
			depPaths = append(depPaths, p)
		}
	}
	sortImportPaths(depPaths)
	for _, p := range depPaths {
		assignImportName(p, m.deps[p], used, names)
	}
	if m.needStdAPI {
		if _, ok := names["api"]; !ok {
			name := StdAPIName(names)
			if used[name] {
				name = ClashAlias("api", used)
			}
			names["api"] = name
			used[name] = true
		}
	}
	m.names = names
	return names
}

// Map returns the resolved path -> qualifier map, resolving if needed.
func (m *Imports) Map() map[string]string {
	if m.names == nil {
		m.Resolve()
	}
	return m.names
}

// Of returns the qualifier source uses for p, recording and assigning it if
// p was not yet registered.
func (m *Imports) Of(p *check.Package) string {
	if p == nil {
		return ""
	}
	if m.names == nil {
		m.Add(p)
		return ""
	}
	if (m.contractPkg != nil && p == m.contractPkg) || p.Path == m.contract {
		if name, ok := m.names[m.contract]; ok {
			return name
		}
		used := usedSetOf(m.names)
		assignImportName(m.contract, m.contractName, used, m.names)
		return m.names[m.contract]
	}
	if name, ok := m.names[p.Path]; ok {
		return name
	}
	m.deps[p.Path] = p.Name
	used := usedSetOf(m.names)
	assignImportName(p.Path, p.Name, used, m.names)
	return m.names[p.Path]
}

// ByPath returns the resolved qualifier for path, or "" if absent.
func (m *Imports) ByPath(path string) string {
	if m.names == nil {
		m.Resolve()
	}
	return m.names[path]
}

// StdAPI returns the resolved qualifier for std "api".
func (m *Imports) StdAPI() string {
	return m.ByPath("api")
}

func usedSetOf(names map[string]string) map[string]bool {
	used := make(map[string]bool, len(names))
	for _, n := range names {
		used[n] = true
	}
	return used
}

func sortImportPaths(paths []string) {
	sort.Slice(paths, func(i, j int) bool {
		si, sj := !strings.Contains(paths[i], "/"), !strings.Contains(paths[j], "/")
		if si != sj {
			return si // std first
		}
		return paths[i] < paths[j]
	})
}

var stringLit = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`"(?:[^"\\]|\\.)*"`) }) // compiled on first use, not at process start (TestStartBuildsNoTables)

// UsedImportPaths returns the sorted import paths from imports whose
// qualifier appears in text (excluding // comments, and optionally string
// literals).
func UsedImportPaths(imports map[string]string, text string, stripStrings bool) []string {
	var code strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			code.WriteString(line + "\n")
		}
	}
	src := code.String()
	if stripStrings {
		src = stringLit().ReplaceAllString(src, `""`)
	}
	var paths []string
	for p, name := range imports {
		if name == "" {
			continue
		}
		if regexp.MustCompile(`(^|[^A-Za-z0-9_.])` + regexp.QuoteMeta(name) + `\.`).MatchString(src) {
			paths = append(paths, p)
		}
	}
	sortImportPaths(paths)
	return paths
}

// ImportBlock formats the sorted import block for the packages from imports
// whose qualifiers appear in text. When withAliases is true, a package whose
// qualifier differs from lastElem(path) is written as "import ALIAS PATH".
func ImportBlock(imports map[string]string, text string, withAliases, stripStrings bool) string {
	paths := UsedImportPaths(imports, text, stripStrings)
	var b strings.Builder
	for _, p := range paths {
		if name := imports[p]; withAliases && name != lastElem(p) {
			fmt.Fprintf(&b, "import %s %s\n", name, p)
		} else {
			fmt.Fprintf(&b, "import %s\n", p)
		}
	}
	return b.String()
}

func (m *Imports) defaultNameOf(path string) string {
	if path == "api" {
		return "api"
	}
	if path == m.contract {
		return m.contractName
	}
	if name, ok := m.fixed[path]; ok {
		return name
	}
	if name, ok := m.deps[path]; ok {
		return name
	}
	return lastElem(path)
}

// RestrictUsed checks whether any import used in text received a clash alias
// whose clash partner was not actually used in text. If so, it returns a
// re-resolved Imports restricted to the used paths and true.
func (m *Imports) RestrictUsed(text string, stripStrings bool) (*Imports, bool) {
	if m.names == nil {
		m.Resolve()
	}
	used := UsedImportPaths(m.names, text, stripStrings)
	usedSet := make(map[string]bool, len(used))
	for _, p := range used {
		usedSet[p] = true
	}
	needless := false
	for _, p := range used {
		assigned := m.names[p]
		def := m.defaultNameOf(p)
		if assigned == lastElem(p) || !ValidImportIdent(def) {
			continue
		}
		clashes := false
		for _, q := range used {
			if q != p && m.names[q] == def {
				clashes = true
				break
			}
		}
		if !clashes {
			needless = true
			break
		}
	}
	if !needless {
		return nil, false
	}
	next := NewImports()
	for _, p := range m.fixedOrder {
		if usedSet[p] {
			next.AddFixed(p, m.fixed[p])
		}
	}
	next.SetContractPkg(m.contractPkg)
	if m.contract != "" && usedSet[m.contract] {
		next.SetContract(m.contract, m.contractName)
	}
	for p, name := range m.deps {
		if usedSet[p] {
			next.AddPath(p, name)
		}
	}
	if m.needStdAPI && usedSet["api"] {
		next.SetStdAPI()
	}
	next.Resolve()
	return next, true
}
