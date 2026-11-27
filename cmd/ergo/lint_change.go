package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ergo.local/prototype/internal/lintpacks"
)

const lintCoChangeCommits = 200

// diffOptionsOf collects the git working-tree diff, file stat counts, commit
// subjects, and recent co-change history from rev to HEAD for self-hosted
// lint and ChangeSet construction.
func diffOptionsOf(path, rev, purpose string, includeSet bool) (lintpacks.DiffOptions, error) {
	root, single, err := diffRoot(path)
	if err != nil {
		return lintpacks.DiffOptions{}, err
	}
	git := gitAt(root)
	_, headErr := git("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	hasHead := headErr == nil
	diffUnified := ""
	numstat := ""
	if hasHead || rev != "HEAD" {
		if diffUnified, err = git("diff", "-U0", "--no-color", "--no-ext-diff", "--no-prefix", "--relative", rev, "--", "."); err != nil {
			return lintpacks.DiffOptions{}, err
		}
		if includeSet {
			if numstat, err = git("diff", "--numstat", "--no-color", "--no-ext-diff", "--relative", rev, "--", "."); err != nil {
				return lintpacks.DiffOptions{}, err
			}
		}
	}
	untrackedRaw, err := git("ls-files", "--others", "--exclude-standard", "--", ".")
	if err != nil {
		return lintpacks.DiffOptions{}, err
	}
	var untracked []lintpacks.FileChange
	for _, f := range strings.Split(untrackedRaw, "\n") {
		if f == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return lintpacks.DiffOptions{}, err
		}
		untracked = append(untracked, lintpacks.FileChange{Path: f, Added: strings.Count(string(data), "\n")})
	}
	singleBase := ""
	if single {
		singleBase = filepath.Base(path)
	}
	var subjectLog, coLog, branch string
	if hasHead && includeSet {
		if rev != "HEAD" {
			if subjectLog, err = git("log", "--reverse", "--format=%x00%s", rev+"..HEAD", "--", "."); err != nil {
				return lintpacks.DiffOptions{}, err
			}
		}
		if coLog, err = git("log", fmt.Sprintf("-%d", lintCoChangeCommits), "--name-only", "--relative", "--format=%x00%s", "HEAD", "--", "."); err != nil {
			return lintpacks.DiffOptions{}, err
		}
		if b, err := git("rev-parse", "--abbrev-ref", "HEAD"); err == nil {
			branch = strings.TrimSpace(b)
		}
	}
	return lintpacks.DiffOptions{
		Base:        rev,
		DiffUnified: diffUnified,
		Numstat:     numstat,
		SubjectLog:  subjectLog,
		CoLog:       coLog,
		Branch:      branch,
		Purpose:     purpose,
		SingleBase:  singleBase,
		Untracked:   untracked,
		IncludeSet:  includeSet,
	}, nil
}
