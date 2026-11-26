package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/lawledger"
	"ergo.local/prototype/internal/lawledger/parsed"
)

func ledgerStatements() (map[string]string, error) {
	rows, err := lawledger.Read()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	parsedByPkg := map[string]map[string]string{}
	for _, r := range rows {
		if r.Runner == lawledger.NoRunner {
			continue
		}
		key := r.Key()
		if s, ok := lawledger.StdStatement(key); ok {
			out[key] = s
			continue
		}
		m, ok := parsedByPkg[r.Pkg]
		if !ok {
			files, err := parsed.Parse(r.Pkg)
			if err != nil {
				return nil, err
			}
			m, _ = parsed.Laws(r.Pkg, files)
			parsedByPkg[r.Pkg] = m
		}
		s, ok := m[key]
		if !ok {
			return nil, fmt.Errorf("no statement in std source for %s", key)
		}
		out[key] = s
	}
	return out, nil
}

func syncRunners(dirs []string) (int, error) {
	wantStmt, err := ledgerStatements()
	if err != nil {
		return 0, err
	}
	if len(dirs) == 0 {
		dirs = []string{filepath.Join("internal", "sketch", "lower")}
	}
	var paths []string
	for _, dir := range dirs {
		matches, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if err != nil {
			return 0, err
		}
		paths = append(paths, matches...)
	}
	sort.Strings(paths)
	total := 0
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			return total, err
		}
		updated, count, err := syncFileStatements(p, src, wantStmt)
		if err != nil {
			return total, err
		}
		if count == 0 {
			continue
		}
		if err := os.WriteFile(p, updated, 0o644); err != nil {
			return total, err
		}
		fmt.Printf("updated %s: %d\n", filepath.ToSlash(p), count)
		total += count
	}
	return total, nil
}

type litEdit struct {
	start, end int
	rep        string
}

func syncFileStatements(path string, src []byte, wantStmt map[string]string) ([]byte, int, error) {
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, 0, err
	}
	fileConsts := map[string]*ast.BasicLit{}
	ast.Inspect(af, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, name := range x.Names {
					if bl, ok := x.Values[i].(*ast.BasicLit); ok && bl.Kind == token.STRING {
						fileConsts[name.Name] = bl
					}
				}
			}
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						if bl, ok := x.Rhs[i].(*ast.BasicLit); ok && bl.Kind == token.STRING {
							fileConsts[id.Name] = bl
						}
					}
				}
			}
		}
		return true
	})
	seenPos := map[token.Pos]bool{}
	var edits []litEdit
	ast.Inspect(af, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		klit, ok := kv.Key.(*ast.BasicLit)
		if !ok || klit.Kind != token.STRING {
			return true
		}
		key, err := strconv.Unquote(klit.Value)
		if err != nil {
			return true
		}
		want, ok := wantStmt[key]
		if !ok {
			return true
		}
		lit := statementLiteral(kv.Value, fileConsts)
		if lit == nil || seenPos[lit.Pos()] {
			return true
		}
		cur, err := strconv.Unquote(lit.Value)
		if err != nil || lawledger.Same(cur, want) {
			return true
		}
		seenPos[lit.Pos()] = true
		rep := "`" + want + "`"
		if strings.Contains(want, "`") {
			rep = strconv.Quote(want)
		}
		edits = append(edits, litEdit{
			start: fset.Position(lit.Pos()).Offset,
			end:   fset.Position(lit.End()).Offset,
			rep:   rep,
		})
		return true
	})
	if len(edits) == 0 {
		return src, 0, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte(nil), src...)
	for _, e := range edits {
		out = append(out[:e.start], append([]byte(e.rep), out[e.end:]...)...)
	}
	formatted, err := format.Source(out)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: format: %w", path, err)
	}
	return formatted, len(edits), nil
}

func statementLiteral(v ast.Expr, fileConsts map[string]*ast.BasicLit) *ast.BasicLit {
	resolve := func(e ast.Expr) *ast.BasicLit {
		switch y := e.(type) {
		case *ast.BasicLit:
			if y.Kind == token.STRING {
				return y
			}
		case *ast.Ident:
			return fileConsts[y.Name]
		}
		return nil
	}
	if bl := resolve(v); bl != nil {
		return bl
	}
	if cl, ok := v.(*ast.CompositeLit); ok {
		for _, elt := range cl.Elts {
			fkv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := fkv.Key.(*ast.Ident)
			if !ok || id.Name != "Statement" {
				continue
			}
			return resolve(fkv.Value)
		}
	}
	return nil
}
