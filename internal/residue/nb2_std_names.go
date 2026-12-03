package residue

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Nb2NamesNoStdType holds compiler/nb2 to the owner's rule that std has no
// privileges (wf10 NB2-FRONT-CORE, handles-from-rows.md): nb2 knows a std
// type only through data std declares (the t and c rows of
// std/native.externs), never by its name. No string literal in a non-test
// .ergo file of compiler/nb2 (outside testdata) may be "P.Name" or start
// "P.Name[" where Name is a type std's package P declares (read from the
// tree, so a new std type is covered at once).
func Nb2NamesNoStdType(t TB) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	repo := strings.TrimSpace(string(root))
	for _, f := range nb2StdNames(t, repo) {
		t.Error(f)
	}
}

var nb2StdTypeDecl = regexp.MustCompile(`(?m)^(?:extern go \S+ )?type ([A-Z]\w*)`)

var nb2StdLit = regexp.MustCompile(`"([a-z][a-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)(?:\[[^"]*)?"`)

// nb2StdNames are the findings of Nb2NamesNoStdType under repo, one
// "file:line: literal" each.
func nb2StdNames(t TB, repo string) []string {
	// std holds "P.Name" for each type a std package P declares.
	std := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(repo, "std"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(repo, "std", e.Name(), "*.ergo"))
		for _, f := range files {
			src, err := readFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range nb2StdTypeDecl.FindAllStringSubmatch(string(src), -1) {
				std[e.Name()+"."+m[1]] = true
			}
		}
	}
	var out []string
	dir := filepath.Join(repo, "compiler", "nb2")
	err = walkTree(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if e.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".ergo") || strings.HasSuffix(path, "_test.ergo") {
			return nil
		}
		src, err := readFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repo, path)
		for i, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range nb2StdLit.FindAllStringSubmatch(line, -1) {
				if std[m[1]+"."+m[2]] {
					out = append(out, filepath.ToSlash(rel)+":"+strconv.Itoa(i+1)+": names the std type "+m[0]+"; read it from std's rows (handles-from-rows.md)")
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
