package testinputs

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// path declares name when it lies in the repository: a file, or a directory
// as a tree. A missing path is declared absent when explicit or when it looks
// like a path rather than a word such as a subcommand.
//
// Declaring must not itself read what it declares through the os package:
// the testing package logs every such open and stat, so listing the
// repository root, whose entries a concurrent gate step or test changes,
// would make the result impossible to replay. Paths Git knows are therefore
// classified and enumerated from Git's view, and only other paths are
// examined on disk.
func (d *declarer) path(name string, explicit bool) error {
	path, ok := d.inside(name)
	if !ok {
		return nil
	}
	if view := d.repository(); view != nil {
		if view.dirs[path] != nil {
			return d.tree(path)
		}
		if view.links[path] {
			return d.link(path)
		}
		if view.files[path] {
			d.entries = append(d.entries, "open "+path+"\n")
			return d.script(path)
		}
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if explicit || strings.ContainsRune(name, filepath.Separator) || filepath.Ext(name) != "" {
			d.entries = append(d.entries, "stat "+path+"\n")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return d.tree(path)
	}
	d.entries = append(d.entries, "open "+path+"\n")
	return d.script(path)
}

// tree declares a repository directory: what Git tracks or would track
// beneath it, the gate's view of a repository tree. A directory gets a
// listing entry, which covers each child's size and modification time and
// any child added. A directory holding something Git ignores, such as bin/
// or node_modules/ that another gate step rewrites while the tests run, or
// .git, gets an entry for each tracked file in it instead: its listing, and
// even its own modification time, change whenever a step or a concurrent
// test adds or removes a scratch entry there, so neither could ever be
// replayed. A file added directly to such a directory is therefore not an
// input until Git tracks it. Ignored paths, .git and submodules are never
// entered; the gate keys a submodule's state. A tracked symbolic link is
// declared by its target (see link). A directory Git does not know, or a
// checkout without Git, is walked on disk instead.
func (d *declarer) tree(dir string) error {
	view := d.repository()
	if view == nil || view.dirs[dir] == nil {
		entries, err := tree(dir)
		d.entries = append(d.entries, entries...)
		return err
	}
	var walk func(name string) error
	walk = func(name string) error {
		node := view.dirs[name]
		if !node.mixed {
			d.entries = append(d.entries, "open "+name+"\n")
		}
		for _, child := range node.children {
			switch {
			case view.dirs[child] != nil:
				if !node.mixed || view.dirs[child].tracked {
					if err := walk(child); err != nil {
						return err
					}
				}
			case view.links[child]:
				if err := d.link(child); err != nil {
					return err
				}
			case node.mixed && view.tracked[child]:
				d.entries = append(d.entries, "open "+child+"\n")
			}
		}
		return nil
	}
	return walk(dir)
}

// link declares a tracked symbolic link by what it resolves to, under its own
// path: a parent's listing hashes the link itself, not its target, so an
// edit to the target alone would otherwise go unseen. A link to a directory
// is walked on disk like any tree, following links with cycle protection; a
// link to a file is opened, which hashes the target; a dangling link is
// covered by its parent's entry.
func (d *declarer) link(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if info.IsDir() {
		entries, err := tree(path)
		d.entries = append(d.entries, entries...)
		return err
	}
	d.entries = append(d.entries, "open "+path+"\n")
	return d.script(path)
}

// repoView is Git's view of the repository, listed once per run: each file
// it tracks or would track, and each directory holding one.
type repoView struct {
	once    sync.Once
	ok      bool
	files   map[string]bool
	tracked map[string]bool
	// links are the tracked symbolic links.
	links map[string]bool
	dirs  map[string]*repoDir
}

type repoDir struct {
	children []string
	// tracked reports a directory holding a tracked file; mixed, one
	// holding an ignored path or .git.
	tracked, mixed bool
}

// repository returns Git's view of the repository, or nil when Git cannot
// give one.
func (d *declarer) repository() *repoView {
	view := d.view
	if view == nil {
		return nil
	}
	view.once.Do(func() { view.ok = view.load(d.root) })
	if !view.ok {
		return nil
	}
	return view
}

func (view *repoView) load(root string) bool {
	list := func(args ...string) ([]string, bool) {
		output, err := exec.Command("git", append([]string{"-C", root, "ls-files", "-z"}, args...)...).Output()
		if err != nil {
			return nil, false
		}
		return strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"), true
	}
	staged, ok := list("--stage")
	if !ok {
		return false
	}
	others, ok := list("--others", "--exclude-standard")
	if !ok {
		return false
	}
	ignored, ok := list("--others", "--ignored", "--exclude-standard", "--directory")
	if !ok {
		return false
	}
	view.files, view.tracked, view.links, view.dirs = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]*repoDir{root: {mixed: true}}
	abs := func(name string) string {
		return filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(name, "/")))
	}
	// add records path and its ancestors, linking each to its parent.
	var add func(path string, tracked bool)
	add = func(path string, tracked bool) {
		parent := filepath.Dir(path)
		if parent == path || len(parent) < len(root) {
			return
		}
		node := view.dirs[parent]
		if node == nil {
			node = &repoDir{}
			view.dirs[parent] = node
			add(parent, tracked)
		} else if tracked && !node.tracked {
			add(parent, tracked)
		}
		node.tracked = node.tracked || tracked
		for _, child := range node.children {
			if child == path {
				return
			}
		}
		node.children = append(node.children, path)
	}
	for _, entry := range staged {
		meta, name, found := strings.Cut(entry, "\t")
		if !found {
			continue
		}
		if strings.HasPrefix(meta, "160000 ") {
			continue // a submodule, never entered
		}
		path := abs(name)
		view.files[path], view.tracked[path] = true, true
		if strings.HasPrefix(meta, "120000 ") {
			view.links[path] = true
		}
		add(path, true)
	}
	for _, name := range others {
		if name != "" {
			path := abs(name)
			view.files[path] = true
			add(path, false)
		}
	}
	for _, name := range ignored {
		if name == "" {
			continue
		}
		parent := filepath.Dir(abs(name))
		if node := view.dirs[parent]; node != nil {
			node.mixed = true
		} else {
			view.dirs[parent] = &repoDir{mixed: true}
			add(parent, false)
		}
	}
	return true
}
