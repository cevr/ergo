package selfhostcheck

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// silentMissVariable makes a run of TestCompilerCheckAgrees write
// silentMissPath from the sites of its negative-family cases ("neg …"),
// grouped for the fixer (writeSilentMisses):
//
//	ERGO_WRITE_SILENT_MISS=1 ERGO_AGREE_ONLY='neg ' go test -count=1 -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck
const silentMissVariable = "ERGO_WRITE_SILENT_MISS"

// stage0Family is the negative family of Go interop (go.New, go.Zero,
// go.As), Stage-0 only: its sites are listed apart (stage0Files).
const stage0Family = "gointerop"

// negFolderPrefix names the folders of testdata/agree that ask the Go
// checker's cross-package templates (another package's unexported names,
// contexts, unions and records), which no single-file draw can ask: their
// sites are the silent misses' as the families' are.
const negFolderPrefix = "internal/selfhostcheck/testdata/agree/neg-"

// siteParts splits a site, "CODE missing|extra in CASE: FILE L:C+N: CODE MSG".
var siteParts = regexp.MustCompile(`^(S\d+|L\d+) (missing|extra) in (.*?): (\S+ \d+:\d+)\+\d+: \S+ (.*)$`)

// missGroup is the sites of one Go template (or, for an Ergo line with no
// Go line at its place, of one Ergo code): their lines, the cases they
// come from and the smallest of those cases.
type missGroup struct {
	head     string
	lines    []string
	smallest string
}

// writeSilentMisses writes silentMissPath from the negative-family sites
// of a run: first the accepts (a Go diagnostic with no Ergo diagnostic at
// its place: the Ergo-written checker lets the program through), then the
// wrong ones (an Ergo diagnostic at the place with another code or text),
// then the extras (an Ergo diagnostic with no Go one at its place), and
// last every site of the Stage-0 family (stage0Family). Each
// part is grouped by the Go template the diagnostic comes from
// (negTemplates), largest group first, under a head naming the template,
// its count and its smallest program, written out as comment lines; the
// file starts with the count per template. A line keeps the date it was
// first written on.
func writeSilentMisses(t *testing.T, names, sites []string, srcs map[string]string) {
	t.Helper()
	dated := map[string]string{}
	if b, err := os.ReadFile(silentMissPath); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if d, x, ok := strings.Cut(l, " silent miss: "); ok && !strings.HasPrefix(l, "#") {
				dated[x] = d
			}
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	ts := negTemplates(t)
	template := func(code, msg string) string {
		for _, tp := range ts {
			if (tp.code == code || tp.code == "code") && tp.re.MatchString(msg) {
				return fmt.Sprintf("%s %s:%d %q", code, tp.file, tp.line, tp.format)
			}
		}
		return code + " (a message no literal template writes)"
	}
	type part struct{ kase, at, code, kind, msg, site string }
	var ps []part
	extraAt := map[string]bool{}
	missingAt := map[string]bool{}
	// The sites written: those of the negative families, those of a
	// negative fixture of the Go checker that the ratchet does not hold (a
	// new fixture's misses), and the lines of the file whose case this run
	// did not draw (a filtered run keeps them).
	drawn := map[string]bool{}
	for _, n := range names {
		drawn[n] = true
	}
	held := map[string]int{}
	if b, err := os.ReadFile(ratchetPath); err == nil {
		_, held = readSites(string(b))
	}
	var in []string
	for _, s := range sites {
		m := siteParts.FindStringSubmatch(s)
		switch {
		case m == nil:
		case strings.HasPrefix(m[3], "neg "), strings.HasPrefix(m[3], negFolderPrefix):
			in = append(in, s)
		case strings.HasPrefix(m[3], "internal/stage0/check/testdata/") && held[s] == 0:
			in = append(in, s)
		}
	}
	for x := range dated {
		if m := siteParts.FindStringSubmatch(x); m != nil && !drawn[m[3]] {
			in = append(in, x)
		}
	}
	for _, s := range in {
		m := siteParts.FindStringSubmatch(s)
		p := part{kase: m[3], at: m[4], code: m[1], kind: m[2], msg: m[5], site: s}
		ps = append(ps, p)
		if p.kind == "extra" {
			extraAt[p.kase+"\x00"+p.at] = true
		} else {
			missingAt[p.kase+"\x00"+p.at] = true
		}
	}
	sections := []struct {
		title  string
		groups map[string]*missGroup
	}{{"ACCEPTS: the Go checker rejects, the Ergo-written checker says nothing at the place", map[string]*missGroup{}},
		{"WRONG: the Ergo-written checker reports at the place with another code or text", map[string]*missGroup{}},
		{"EXTRAS: the Ergo-written checker reports where the Go checker does not", map[string]*missGroup{}},
		{"STAGE-0: Go interop, deleted at NB-7 (docs/specs/native-backend/architecture.md lines 235 and 259, Stage-0 Go Interop Disposition): not the checker lane's work", map[string]*missGroup{}}}
	for _, p := range ps {
		i, key := 0, template(p.code, p.msg)
		switch {
		case strings.HasPrefix(p.kase, "neg "+stage0Family+" "):
			i = 3
		case p.kind == "extra" && missingAt[p.kase+"\x00"+p.at]:
			continue // the other half of a wrong pair, listed with its Go line
		case p.kind == "extra":
			i, key = 2, p.code+" (Ergo-only)"
		case extraAt[p.kase+"\x00"+p.at]:
			i = 1
		}
		g := sections[i].groups[key]
		if g == nil {
			g = &missGroup{head: key}
			sections[i].groups[key] = g
		}
		d := dated[p.site]
		if d == "" {
			d = today
		}
		g.lines = append(g.lines, d+" silent miss: "+p.site)
		if g.smallest == "" || len(srcs[p.kase]) < len(srcs[g.smallest]) {
			g.smallest = p.kase
		}
	}
	// The wrong pairs' Ergo halves go with their Go line, so the file
	// holds every site.
	for _, p := range ps {
		if p.kind == "extra" && missingAt[p.kase+"\x00"+p.at] && !strings.HasPrefix(p.kase, "neg "+stage0Family+" ") {
			for _, q := range ps {
				if q.kind == "missing" && q.kase == p.kase && q.at == p.at {
					g := sections[1].groups[template(q.code, q.msg)]
					d := dated[p.site]
					if d == "" {
						d = today
					}
					g.lines = append(g.lines, d+" silent miss: "+p.site)
					break
				}
			}
		}
	}
	var out []string
	out = append(out,
		"# Sites of TestCompilerCheckAgrees where the Ergo-written checker misses",
		"# what the Go checker reports, found by the negative families",
		"# (testdata/negfamilies). Written by: "+silentMissVariable+"=1 "+onlyVariable+"='neg ' go test -count=1 -run '^TestCompilerCheckAgrees$' ./internal/selfhostcheck",
		"# A line is \"YYYY-MM-DD silent miss: SITE\". Shrink-only: the checker lane removes",
		"# the lines of a group with its fix; a line that is no longer a site fails.",
		"#")
	type sorted struct {
		title string
		gs    []*missGroup
	}
	var all []sorted
	for _, s := range sections {
		var gs []*missGroup
		for _, g := range s.groups {
			sort.Strings(g.lines)
			gs = append(gs, g)
		}
		sort.Slice(gs, func(i, j int) bool {
			if len(gs[i].lines) != len(gs[j].lines) {
				return len(gs[i].lines) > len(gs[j].lines)
			}
			return gs[i].head < gs[j].head
		})
		all = append(all, sorted{s.title, gs})
		n := 0
		for _, g := range gs {
			n += len(g.lines)
		}
		out = append(out, fmt.Sprintf("# %s: %d groups, %d sites", s.title, len(gs), n))
		for _, g := range gs {
			out = append(out, fmt.Sprintf("#   %4d %s", len(g.lines), g.head))
		}
	}
	for _, s := range all {
		out = append(out, "", "# ==== "+s.title)
		for _, g := range s.gs {
			out = append(out, "", fmt.Sprintf("# == %s: %d sites; smallest program, %s:", g.head, len(g.lines), g.smallest))
			for _, l := range strings.Split(strings.TrimRight(srcs[g.smallest], "\n"), "\n") {
				out = append(out, "#   "+l)
			}
			out = append(out, g.lines...)
		}
	}
	if err := os.WriteFile(silentMissPath, []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", silentMissPath)
}
