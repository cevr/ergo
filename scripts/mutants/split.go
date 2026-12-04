package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// parseSplitGroups parses a colon-separated group specification
// "group1=fileA,fileB:group2=fileC" into a map from file basename (or
// repo-relative path) to group name.
func parseSplitGroups(spec string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(spec) == "" {
		return out, nil
	}
	for entry := range strings.SplitSeq(spec, ":") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		group, filesStr, ok := strings.Cut(entry, "=")
		group = strings.TrimSpace(group)
		if !ok || group == "" || strings.ContainsAny(group, `/\`) || group == "." || group == ".." {
			return nil, fmt.Errorf("invalid -groups entry %q (want group=file1,file2,...)", entry)
		}
		count := 0
		for f := range strings.SplitSeq(filesStr, ",") {
			f = strings.TrimSpace(f)
			if f == "" {
				continue
			}
			if prev, dup := out[f]; dup && prev != group {
				return nil, fmt.Errorf("file %q assigned to both groups %q and %q", f, prev, group)
			}
			out[f] = group
			count++
		}
		if count == 0 {
			return nil, fmt.Errorf("group %q has no files in -groups", group)
		}
	}
	return out, nil
}

// splitLedger partitions a package's mutant ledger (both testdata/mutants.json
// and any existing testdata/mutants/*.json) into one JSON file per owner
// file group under testdata/mutants/<group>.json. It is idempotent: re-running
// after a merge folds newly added rows from mutants.json into their group
// files without duplicating existing rows.
func splitLedger(root, pathArg, groupSpec string, removeBase bool, stdout, stderr io.Writer) error {
	canonical := canonicalLedgerPath(pathArg)
	if !isPackageLedgerPath(canonical) {
		return fmt.Errorf("%s is not a package ledger (testdata/mutants.json)", pathArg)
	}
	groups, err := parseSplitGroups(groupSpec)
	if err != nil {
		return err
	}
	l, err := readLedger(root, canonical, stderr)
	if err != nil {
		return err
	}
	beforeCount := len(l.Mutants)
	byGroup := map[string][]*Mutant{}
	for _, m := range l.Mutants {
		var group string
		if len(groups) > 0 {
			if g, ok := groups[filepath.ToSlash(m.File)]; ok {
				group = g
			} else if g, ok := groups[path.Base(filepath.ToSlash(m.File))]; ok {
				group = g
			} else {
				return fmt.Errorf("mutant %q edits %q which matches no group in -groups", m.Name, m.File)
			}
		} else {
			base := path.Base(filepath.ToSlash(m.File))
			group = strings.TrimSuffix(base, path.Ext(base))
			if group == "" {
				return fmt.Errorf("mutant %q edits %q with no basename for grouping", m.Name, m.File)
			}
		}
		byGroup[group] = append(byGroup[group], m)
	}

	splitDir := filepath.Join(filepath.Dir(canonical), "mutants")
	if err := os.MkdirAll(splitDir, 0o755); err != nil {
		return err
	}
	written := map[string]bool{}
	groupNames := slices.Sorted(maps.Keys(byGroup))
	baseAbout := strings.TrimSpace(l.About)
	for _, group := range groupNames {
		filename := group + ".json"
		partAbout := baseAbout
		suffix := " (" + group + ")"
		if partAbout == "" {
			partAbout = group + " mutants"
		} else if !strings.HasSuffix(partAbout, suffix) {
			partAbout += suffix
		}
		dst := filepath.Join(splitDir, filename)
		part := &Ledger{
			About:   partAbout,
			Mutants: byGroup[group],
		}
		if err := writeSingleLedger(dst, part); err != nil {
			return err
		}
		written[filename] = true
	}

	// Remove stale group files that no longer own any rows.
	entries, err := os.ReadDir(splitDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !written[e.Name()] {
			if err := os.Remove(filepath.Join(splitDir, e.Name())); err != nil {
				return err
			}
		}
	}

	if removeBase && len(l.Env) == 0 && len(l.Commands) == 0 {
		if err := os.Remove(canonical); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else {
		base := &Ledger{
			About:    baseAbout,
			Env:      l.Env,
			Commands: l.Commands,
			Mutants:  []*Mutant{},
		}
		if err := writeSingleLedger(canonical, base); err != nil {
			return err
		}
	}

	// Verify round-trip row count matches.
	after, err := readLedger(root, canonical, nil)
	if err != nil {
		return fmt.Errorf("verify after split: %w", err)
	}
	if len(after.Mutants) != beforeCount {
		return fmt.Errorf("verify after split: row count changed from %d to %d", beforeCount, len(after.Mutants))
	}
	relDir, err := filepath.Rel(root, splitDir)
	if err != nil {
		relDir = splitDir
	}
	fmt.Fprintf(stdout, "split: %d rows written across %d files in %s\n", beforeCount, len(groupNames), filepath.ToSlash(relDir))
	return nil
}
