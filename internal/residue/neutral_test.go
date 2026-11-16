package residue_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The neutral rule (plan STORES §7, NEUT1): an example reads as a neutral
// program, not as the owner's employer's domain. Two layers.
//
//  1. In the repository: over every tracked file of the example folders
//     testdata/neutral-examples.txt lists, and over their file names, no
//     word that testdata/neutral-words.txt refuses, and each word it marks
//     for review stands in a phrase of testdata/neutral-allow.txt, which
//     names its technical meaning. An allow line that matches nothing fails.
//  2. Outside it: a private list of names, one term a line, read from
//     $ERGO_NEUTRAL_PRIVATE or else neutralPrivateDefault, over every tracked
//     file under examples/. A hit is reported as its place and the term's
//     line number in that list, never the term, and passes only as a
//     reviewed line of testdata/neutral-private-allow.txt. With no list on
//     the host, this layer does not run.
//
// A text is read as words: each run of letters and digits, split again
// where a lower-case letter meets an upper-case one (orderId), where an
// upper-case run meets a capitalised word (HTTPServer) and where letters
// meet digits, lowercased. Comments, strings and identifiers are all text,
// so a word is found wherever it is written.

// neutralPrivateDefault is the private list's place when
// $ERGO_NEUTRAL_PRIVATE is unset, under the home directory: the
// orchestrator's run directory, never the repository.
const neutralPrivateDefault = ".cache/baton/wf10/stores/neutral-private.txt"

var neutralSeed = flag.Uint64("neutral.seed", 0, "run TestNeutralScanRule at this seed alone")

// neutralWord is one word of a text, lowercased, with its 1-based line (0
// for a word of a file's name).
type neutralWord struct {
	text string
	line int
}

// neutralWords splits text into its words; line is the line text starts
// on, or 0 for a file name, which stays 0.
func neutralWords(text string, line int) []neutralWord {
	var out []neutralWord
	runes := []rune(text)
	start := -1
	flush := func(end int) {
		if start >= 0 && end > start {
			out = append(out, neutralWord{strings.ToLower(string(runes[start:end])), line})
		}
		start = -1
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush(i)
			if r == '\n' && line > 0 {
				line++
			}
			continue
		}
		if start >= 0 && neutralBound(runes, i) {
			flush(i)
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(runes))
	return out
}

// neutralBound reports whether a word ends before runes[i], inside a run
// of letters and digits.
func neutralBound(runes []rune, i int) bool {
	prev, r := runes[i-1], runes[i]
	switch {
	case unicode.IsLower(prev) && unicode.IsUpper(r):
		return true
	case unicode.IsUpper(prev) && unicode.IsUpper(r) && i+1 < len(runes) && unicode.IsLower(runes[i+1]):
		return true
	}
	return unicode.IsDigit(prev) != unicode.IsDigit(r)
}

// neutralFile is one file the rule reads: its repository path and text.
type neutralFile struct{ path, text string }

// neutralStreams are a file's word sequences: its name's, then its text's.
func neutralStreams(f neutralFile) [][]neutralWord {
	return [][]neutralWord{neutralWords(f.path, 0), neutralWords(f.text, 1)}
}

// neutralAt names a word's place: path:line, or path:name for its name.
func neutralAt(path string, line int) string {
	if line == 0 {
		return path + ":name"
	}
	return fmt.Sprintf("%s:%d", path, line)
}

// neutralMatch reports whether the words of s from i on start with phrase.
func neutralMatch(s []neutralWord, i int, phrase []string) bool {
	if i < 0 || i+len(phrase) > len(s) {
		return false
	}
	for j, p := range phrase {
		if s[i+j].text != p {
			return false
		}
	}
	return true
}

// neutralRules are layer 1's words and allow lines.
type neutralRules struct {
	refuse, review map[string]bool
	allow          []neutralAllow
}

// neutralAllow is one line of neutral-allow.txt: a phrase of at least two
// words, one of them a reviewed word, and its technical meaning.
type neutralAllow struct {
	line   string
	phrase []string
}

// parseNeutralAllow reads an allow line `<phrase> | <technical meaning>`.
// A phrase of one word would grant the word everywhere, so it is refused,
// as is a phrase with no reviewed word or with a refused one.
func parseNeutralAllow(line string, rules neutralRules) (neutralAllow, error) {
	phrase, meaning, ok := strings.Cut(line, "|")
	if !ok || strings.TrimSpace(meaning) == "" {
		return neutralAllow{}, fmt.Errorf("%q: want <phrase> | <its technical meaning>", line)
	}
	a := neutralAllow{line: line}
	reviewed := false
	for _, w := range neutralWords(phrase, 1) {
		a.phrase = append(a.phrase, w.text)
		reviewed = reviewed || rules.review[w.text]
		if rules.refuse[w.text] {
			return neutralAllow{}, fmt.Errorf("%q: %q is refused, never allowed", line, w.text)
		}
	}
	if len(a.phrase) < 2 {
		return neutralAllow{}, fmt.Errorf("%q: a phrase of one word allows it everywhere; name the words around it", line)
	}
	if !reviewed {
		return neutralAllow{}, fmt.Errorf("%q: the phrase holds no reviewed word", line)
	}
	return a, nil
}

// neutralScan is layer 1 over files: each refused word, each reviewed word
// that stands in no allow phrase, and each allow line that matched nothing.
func neutralScan(files []neutralFile, rules neutralRules) []string {
	used := make([]bool, len(rules.allow))
	var out []string
	for _, f := range files {
		for _, s := range neutralStreams(f) {
			for i, w := range s {
				switch {
				case rules.refuse[w.text]:
					out = append(out, fmt.Sprintf("%s: %q is a refused word (testdata/neutral-words.txt)", neutralAt(f.path, w.line), w.text))
				case rules.review[w.text]:
					ok := false
					for k, a := range rules.allow {
						for j, p := range a.phrase {
							if p == w.text && neutralMatch(s, i-j, a.phrase) {
								ok, used[k] = true, true
							}
						}
					}
					if !ok {
						out = append(out, fmt.Sprintf("%s: %q is a reviewed word: rename it, or add its phrase and technical meaning to testdata/neutral-allow.txt", neutralAt(f.path, w.line), w.text))
					}
				}
			}
		}
	}
	for k, a := range rules.allow {
		if !used[k] {
			out = append(out, fmt.Sprintf("testdata/neutral-allow.txt: %q matches nothing: remove it", a.line))
		}
	}
	return out
}

// privateScan is layer 2 over files: each occurrence of a term that allow
// does not hold, as its place and the term's number (its line in the
// list), never the term; and every hit's key (privateKey).
func privateScan(files []neutralFile, terms [][]string, allow map[string]bool) (out []string, hits map[string]bool) {
	byFirst := map[string][]int{}
	for n, term := range terms {
		if len(term) > 0 {
			byFirst[term[0]] = append(byFirst[term[0]], n)
		}
	}
	hits = map[string]bool{}
	for _, f := range files {
		streams := neutralStreams(f)
		ref := privateRef(f.path, streams[0], terms, byFirst)
		lines := strings.Split(f.text, "\n")
		for _, s := range streams {
			for i, w := range s {
				for _, n := range byFirst[w.text] {
					if !neutralMatch(s, i, terms[n]) {
						continue
					}
					text := f.path
					if w.line > 0 {
						text = lines[w.line-1]
					}
					key := privateKey(ref, n+1, text)
					hits[key] = true
					if !allow[key] {
						out = append(out, fmt.Sprintf("%s: private term #%d: rename it, or review the hit into testdata/neutral-private-allow.txt as %s | <reason>", neutralAt(ref, w.line), n+1, key))
					}
				}
			}
		}
	}
	return out, hits
}

// privateKey is a hit's allow key: the file, the term's number and the
// first 12 hex digits of the SHA-256 of the hit line's trimmed text (of the
// path, for a hit in a file's name). An edit elsewhere in the file keeps
// the key; an edit of the hit line changes it, so the hit is reviewed
// again. The key prints no term.
func privateKey(ref string, n int, line string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(line)))
	return fmt.Sprintf("%s #%d line:%s", ref, n, hex.EncodeToString(sum[:6]))
}

// privateRef is how a report names a file: its path, unless the path holds
// a term, which the report would print; then the first 12 hex digits of
// the path's SHA-256 (sha256sum of the path, with no newline, finds it).
func privateRef(path string, name []neutralWord, terms [][]string, byFirst map[string][]int) string {
	for i, w := range name {
		for _, n := range byFirst[w.text] {
			if neutralMatch(name, i, terms[n]) {
				sum := sha256.Sum256([]byte(path))
				return "examples file sha256:" + hex.EncodeToString(sum[:6])
			}
		}
	}
	return path
}

// readPrivateTerms reads the private list, one term a line, each as its
// words; term N is line N. A host with no list has no terms.
func readPrivateTerms(path string) ([][]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var terms [][]string
	for _, line := range strings.Split(string(data), "\n") {
		var term []string
		for _, w := range neutralWords(line, 1) {
			term = append(term, w.text)
		}
		terms = append(terms, term)
	}
	return terms, nil
}

// neutralLines are a testdata file's lines, with blank lines and `#`
// comments dropped.
func neutralLines(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// neutralTracked reads every tracked text file under dir (a repository
// path), skipping files that are not UTF-8 text.
func neutralTracked(t *testing.T, root, dir string) []neutralFile {
	t.Helper()
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", dir)
	ls.Dir = root
	out, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files %s: %v", dir, err)
	}
	var files []neutralFile
	for _, path := range strings.Split(string(out), "\x00") {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
			continue
		}
		files = append(files, neutralFile{path, string(data)})
	}
	return files
}

// TestExamplesStayNeutral holds both layers over the repository.
func TestExamplesStayNeutral(t *testing.T) {
	root := specRoot(t)
	rules := neutralRules{refuse: map[string]bool{}, review: map[string]bool{}}
	for _, line := range neutralLines(t, "neutral-words.txt") {
		kind, words, _ := strings.Cut(line, " ")
		set := map[string]map[string]bool{"refuse": rules.refuse, "review": rules.review}[kind]
		if set == nil {
			t.Fatalf("testdata/neutral-words.txt: %q: want refuse or review, then words", line)
		}
		for _, w := range strings.Fields(words) {
			set[strings.ToLower(w)] = true
		}
	}
	for _, line := range neutralLines(t, "neutral-allow.txt") {
		a, err := parseNeutralAllow(line, rules)
		if err != nil {
			t.Errorf("testdata/neutral-allow.txt: %v", err)
			continue
		}
		rules.allow = append(rules.allow, a)
	}
	var listed []neutralFile
	for _, folder := range neutralLines(t, "neutral-examples.txt") {
		files := neutralTracked(t, root, "examples/"+folder)
		if len(files) == 0 {
			t.Errorf("testdata/neutral-examples.txt: examples/%s has no tracked text file", folder)
		}
		listed = append(listed, files...)
	}
	for _, p := range neutralScan(listed, rules) {
		t.Error(p)
	}

	path := os.Getenv("ERGO_NEUTRAL_PRIVATE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		path = filepath.Join(home, neutralPrivateDefault)
	}
	terms, err := readPrivateTerms(path)
	if err != nil {
		t.Fatal(err)
	}
	if terms == nil {
		t.Logf("no private list at %s: layer 2 did not run", path)
		return
	}
	allow := map[string]bool{}
	for _, line := range neutralLines(t, "neutral-private-allow.txt") {
		key, reason, ok := strings.Cut(line, "|")
		if !ok || strings.TrimSpace(reason) == "" {
			t.Errorf("testdata/neutral-private-allow.txt: %q: want <path>:<line> #<N> | <why the hit is the ordinary word>", line)
			continue
		}
		allow[strings.TrimSpace(key)] = true
	}
	problems, hits := privateScan(neutralTracked(t, root, "examples"), terms, allow)
	for _, p := range problems {
		t.Error(p)
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for k := range allow {
			if !yield(k) {
				return
			}
		}
	}) {
		if !hits[key] {
			t.Errorf("testdata/neutral-private-allow.txt: %s matches no hit: remove it", key)
		}
	}
}

// TestNeutralScanRule is the rule over its domain, a seeded property:
// generated example files of neutral words, each seed planting one word
// in an identifier's inner part, a comment, a string or a file name. A
// refused word is reported at its place and the same files without it
// pass; a reviewed word passes only inside an allow phrase, and an allow
// line with no occurrence fails; a private term is reported at its place
// by its number, never its text, and passes when its hit is reviewed. A
// one-word allow line is refused, and a missing private list is no list.
// A reviewed hit stays reviewed when its file changes elsewhere and needs
// a new review when its own line changes. It catches
// neut-private-key-ignores-line, neut-private-key-by-line-number,
// neut-skips-comments, neut-skips-file-names,
// neut-whole-identifier-only, neut-stale-allow-passes,
// neut-private-prints-term, neut-private-absent-fails and
// neut-allow-too-wide.
func TestNeutralScanRule(t *testing.T) {
	if terms, err := readPrivateTerms("/nonexistent/loop-probe-x/neutral-private.txt"); terms != nil || err != nil {
		t.Fatalf("a missing private list: got %v, %v; want no terms and no error", terms, err)
	}
	rules := neutralRules{
		refuse: map[string]bool{"kiosk": true, "tender": true, "cart": true},
		review: map[string]bool{"order": true, "store": true},
	}
	if _, err := parseNeutralAllow("Order | a sequence", rules); err == nil {
		t.Fatal("a one-word allow line was accepted")
	}
	seeds := []uint64{*neutralSeed}
	if *neutralSeed == 0 {
		seeds = nil
		for s := uint64(1); s <= 300; s++ {
			seeds = append(seeds, s)
		}
	}
	for _, seed := range seeds {
		neutralCase(t, seed, rules)
	}
}

// neutralVocab are the generated files' own words: none is refused,
// reviewed or private, and no two of them join into one.
var neutralVocab = []string{"ledger", "account", "job", "queue", "lease", "token", "batch", "credit", "note", "value", "entry", "clock"}

// neutralCase is one seed of TestNeutralScanRule.
func neutralCase(t *testing.T, seed uint64, rules neutralRules) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 0x6e65))
	word := func() string { return neutralVocab[r.IntN(len(neutralVocab))] }
	title := func(w string) string { return strings.ToUpper(w[:1]) + w[1:] }
	kind := r.IntN(4)
	// gen writes a file; plant, when not empty, stands in one place of
	// kind (0 an identifier's inner part, 1 a comment, 2 a string, 3 the
	// file name) and the file's place of it is returned.
	gen := func(plant []string, kind int) (neutralFile, int) {
		n := 3 + r.IntN(6)
		at := r.IntN(n)
		var dir []string
		for range 2 {
			dir = append(dir, word())
		}
		var b strings.Builder
		line := -1
		for i := range n {
			// Every draw is made with or without a plant, so the file
			// with one is the file without it plus the planted words.
			form := r.IntN(3)
			var words []string
			for range 2 + r.IntN(2) {
				words = append(words, word())
			}
			k := 1 + r.IntN(len(words)-1)
			if len(plant) > 0 && i == at && kind < 3 {
				form, line = kind, i+1
				words = slices.Insert(words, k, plant...)
			}
			switch form {
			case 0:
				b.WriteString("func " + words[0])
				for _, w := range words[1:] {
					b.WriteString(title(w))
				}
				b.WriteString("() {}\n")
			case 1:
				b.WriteString("// " + strings.Join(words, " ") + "\n")
			default:
				b.WriteString("let s = \"" + strings.Join(words, " ") + "\"\n")
			}
		}
		name := strings.Join(dir, "_")
		if len(plant) > 0 && kind == 3 {
			name = dir[0] + "_" + strings.Join(plant, "_") + "_" + dir[1]
			line = 0
		}
		return neutralFile{path: "ex/" + dir[1] + "/" + name + ".ergo", text: b.String()}, line
	}
	// each runs gen from one state twice, without plant and with it.
	each := func(plant []string) (clean, planted neutralFile, line int) {
		state := r.Uint64()
		r = rand.New(rand.NewPCG(seed, state))
		clean, _ = gen(nil, kind)
		r = rand.New(rand.NewPCG(seed, state))
		planted, line = gen(plant, kind)
		return clean, planted, line
	}
	replay := fmt.Sprintf("replay: go test ./internal/residue -run TestNeutralScanRule -neutral.seed=%d", seed)
	fail := func(what string, f neutralFile, want, got []string) {
		t.Helper()
		t.Fatalf("seed %d (plant kind %d): %s\nfile %s:\n%s\nwant %q\ngot  %q\n%s", seed, kind, what, f.path, f.text, want, got, replay)
	}

	// A refused word.
	refused := []string{"kiosk", "tender", "cart"}[r.IntN(3)]
	clean, planted, line := each([]string{refused})
	if got := neutralScan([]neutralFile{clean}, rules); len(got) != 0 {
		fail("neutral files are refused", clean, nil, got)
	}
	want := []string{fmt.Sprintf("%s: %q is a refused word (testdata/neutral-words.txt)", neutralAt(planted.path, line), refused)}
	if got := neutralScan([]neutralFile{planted}, rules); !slices.Equal(got, want) {
		fail("a refused word", planted, want, got)
	}

	// A reviewed word, alone and inside its allow phrase.
	reviewed := []string{"order", "store"}[r.IntN(2)]
	// The phrase's other word is no word of neutralVocab, so the
	// reviewed word alone never stands in the phrase by chance.
	lead := []string{"sort", "page"}[r.IntN(2)]
	allowLine := lead + " " + reviewed + " | a technical meaning"
	a, err := parseNeutralAllow(allowLine, rules)
	if err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	withAllow := rules
	withAllow.allow = []neutralAllow{a}
	_, alone, line := each([]string{reviewed})
	want = []string{
		fmt.Sprintf("%s: %q is a reviewed word: rename it, or add its phrase and technical meaning to testdata/neutral-allow.txt", neutralAt(alone.path, line), reviewed),
		fmt.Sprintf("testdata/neutral-allow.txt: %q matches nothing: remove it", allowLine),
	}
	if got := neutralScan([]neutralFile{alone}, withAllow); !slices.Equal(got, want) {
		fail("a reviewed word outside its phrase, and an allow line that matches nothing", alone, want, got)
	}
	_, phrased, _ := each([]string{lead, reviewed})
	if got := neutralScan([]neutralFile{phrased}, withAllow); len(got) != 0 {
		fail("a reviewed word inside its allow phrase", phrased, nil, got)
	}

	// A private term, by its number.
	terms := [][]string{{"zorblat"}, nil, {"quux", "vend"}}
	n := []int{0, 2}[r.IntN(2)]
	_, secret, line := each(terms[n])
	ref := secret.path
	if line == 0 {
		sum := sha256.Sum256([]byte(secret.path))
		ref = "examples file sha256:" + hex.EncodeToString(sum[:6])
	}
	// The model of the key: the file, the number, and the SHA-256 of the
	// hit line's trimmed text (the path's, for a name).
	keyOf := func(f neutralFile, ref string) string {
		text := f.path
		if line > 0 {
			text = strings.Split(f.text, "\n")[line-1]
		}
		sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
		return fmt.Sprintf("%s #%d line:%x", ref, n+1, sum[:6])
	}
	key := keyOf(secret, ref)
	want = []string{fmt.Sprintf("%s: private term #%d: rename it, or review the hit into testdata/neutral-private-allow.txt as %s | <reason>", neutralAt(ref, line), n+1, key)}
	got, hits := privateScan([]neutralFile{secret}, terms, nil)
	if !slices.Equal(got, want) {
		fail("a private term", secret, want, got)
	}
	for _, p := range got {
		for _, w := range terms[n] {
			if strings.Contains(strings.ToLower(p), w) {
				fail("a private term's report names the term", secret, want, got)
			}
		}
	}
	if !hits[key] {
		fail("the hit's key "+key, secret, want, got)
	}
	allowed := map[string]bool{key: true}
	if got, _ := privateScan([]neutralFile{secret}, terms, allowed); len(got) != 0 {
		fail("a reviewed private hit", secret, nil, got)
	}
	// A line added above the hit moves it, and it stays reviewed.
	moved := neutralFile{path: secret.path, text: "// " + word() + "\n" + secret.text}
	if got, _ := privateScan([]neutralFile{moved}, terms, allowed); len(got) != 0 {
		fail("a reviewed hit after an edit elsewhere in its file", moved, nil, got)
	}
	// An edit of the hit's own line (or name) needs a new review.
	edited := secret
	if line > 0 {
		lines := strings.Split(secret.text, "\n")
		lines[line-1] += " // " + word()
		edited.text = strings.Join(lines, "\n")
	} else {
		edited.path = strings.TrimSuffix(secret.path, ".ergo") + "_" + word() + ".ergo"
	}
	if got, _ := privateScan([]neutralFile{edited}, terms, allowed); len(got) != 1 {
		fail("a reviewed hit whose line was edited", edited, []string{"one hit to review again"}, got)
	}
}
