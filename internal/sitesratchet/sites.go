// Package sitesratchet keeps an agreement ratchet monotone. A run writes a
// ratchet only through VerifyAndWrite, which may record a site drop, a
// line move or a newly drawn case that agrees, and refuses a new
// disagreement site or a case that is no longer drawn. Only an explicit
// ERGO_RAISE_RATCHET=1 write may record a raise.
package sitesratchet

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Site is one disagreement a run measured, written in the ratchet as
// "site CODE KIND in CASE: DETAIL" (for example
// "site S108 extra in examples/atlas: main.ergo 295:20+30: ...").
type Site struct {
	Code   string
	Kind   string
	Case   string
	Detail string
}

// Line is the site without the "site " prefix: the form the silent-miss
// file and the diagnostic tables key on.
func (s Site) Line() string {
	return s.Code + " " + s.Kind + " in " + s.Case + ": " + s.Detail
}

// String is the site's ratchet line, prefix included.
func (s Site) String() string { return "site " + s.Line() }

// Format is the ratchet's text: header (empty or several lines, such as
// the programs a run left out with their reasons), then one "case" line
// per case and one "site" line per site, each part sorted and newline
// terminated.
func Format(header string, cases []string, sites []Site) string {
	var b strings.Builder
	if header != "" {
		b.WriteString(header)
		if !strings.HasSuffix(header, "\n") {
			b.WriteByte('\n')
		}
	}
	cs := append([]string(nil), cases...)
	sort.Strings(cs)
	for _, c := range cs {
		b.WriteString("case ")
		b.WriteString(c)
		b.WriteByte('\n')
	}
	ss := make([]string, 0, len(sites))
	for _, s := range sites {
		ss = append(ss, s.String())
	}
	sort.Strings(ss)
	for _, s := range ss {
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.String()
}

// Parse reads a ratchet's cases and sites. Lines that are neither (a
// comment, "excluded program ...") are ignored; a malformed site line is
// an error, so a corrupt ratchet is named instead of silently shrunk.
func Parse(text string) ([]string, []Site, error) {
	var cases []string
	var sites []Site
	for i, l := range strings.Split(text, "\n") {
		if c, ok := strings.CutPrefix(l, "case "); ok {
			cases = append(cases, c)
			continue
		}
		if rest, ok := strings.CutPrefix(l, "site "); ok {
			s, err := parseSite(rest)
			if err != nil {
				return cases, sites, fmt.Errorf("line %d: %w", i+1, err)
			}
			sites = append(sites, s)
		}
	}
	return cases, sites, nil
}

// parseSite parses "CODE KIND in CASE: DETAIL".
func parseSite(s string) (Site, error) {
	code, rest, ok := strings.Cut(s, " ")
	if !ok || code == "" {
		return Site{}, fmt.Errorf("site %q has no \"CODE KIND in CASE: DETAIL\" form", s)
	}
	kind, rest, ok := strings.Cut(rest, " in ")
	if !ok || kind == "" {
		return Site{}, fmt.Errorf("site %q has no \" in \" after its kind", s)
	}
	c, detail, ok := strings.Cut(rest, ": ")
	if !ok || c == "" {
		return Site{}, fmt.Errorf("site %q has no \"CASE: DETAIL\" after \" in \"", s)
	}
	return Site{Code: code, Kind: kind, Case: c, Detail: detail}, nil
}

// VerifyAndWrite checks a run against the ratchet at path. oldBytes is the
// file's text, nil for a first generation. A case the file holds that the
// run no longer draws, or a (case, code, kind) count that grew (a case the
// file does not hold counts 0, so a newly drawn case may hold no site),
// is an error that names it and leaves path untouched. A drop, a line move
// within one key, and a newly drawn case with no site pass. writeMode
// writes the run's text in the ratchet's place; only writeMode together
// with raiseMode records a raise or a gone case, so a plain run still
// fails and ERGO_RAISE_RATCHET alone never hides one.
func VerifyAndWrite(path, header string, oldBytes []byte, nowCases []string, nowSites []Site, writeMode, raiseMode bool) error {
	wasCases, wasSites, err := Parse(string(oldBytes))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	allow := writeMode && raiseMode
	nowDrawn := make(map[string]bool, len(nowCases))
	for _, c := range nowCases {
		nowDrawn[c] = true
	}
	if !allow {
		var gone []string
		for _, c := range wasCases {
			if !nowDrawn[c] {
				gone = append(gone, c)
			}
		}
		if len(gone) > 0 {
			sort.Strings(gone)
			return fmt.Errorf("%s: %d case(s) of the ratchet are no longer drawn (settle each, or record the drop with ERGO_RAISE_RATCHET=1):\n%s", path, len(gone), strings.Join(gone, "\n"))
		}
	}
	type key struct{ code, kind, name string }
	oldCount := map[key]int{}
	oldLines := map[key][]string{}
	for _, s := range wasSites {
		k := key{s.Code, s.Kind, s.Case}
		oldCount[k]++
		oldLines[k] = append(oldLines[k], s.Line())
	}
	nowCount := map[key]int{}
	nowLines := map[key][]string{}
	for _, s := range nowSites {
		k := key{s.Code, s.Kind, s.Case}
		nowCount[k]++
		nowLines[k] = append(nowLines[k], s.Line())
	}
	if !allow {
		var raised []key
		for k := range nowCount {
			if nowCount[k] > oldCount[k] {
				raised = append(raised, k)
			}
		}
		if len(raised) > 0 {
			sort.Slice(raised, func(i, j int) bool {
				a, b := raised[i], raised[j]
				if a.name != b.name {
					return a.name < b.name
				}
				if a.code != b.code {
					return a.code < b.code
				}
				return a.kind < b.kind
			})
			var b strings.Builder
			fmt.Fprintf(&b, "%s: %d site count(s) grew (fix each, or record an unported gap with ERGO_RAISE_RATCHET=1):", path, len(raised))
			for _, k := range raised {
				fmt.Fprintf(&b, "\n%s %s in %s: %d -> %d", k.code, k.kind, k.name, oldCount[k], nowCount[k])
				for _, l := range addedLines(oldLines[k], nowLines[k]) {
					fmt.Fprintf(&b, "\n  site %s", l)
				}
			}
			return fmt.Errorf("%s", b.String())
		}
	}
	if writeMode {
		if err := os.WriteFile(path, []byte(Format(header, nowCases, nowSites)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// addedLines is now less old as multisets: the site lines a raise holds
// beyond what the ratchet already had for its key.
func addedLines(old, now []string) []string {
	held := make(map[string]int, len(old))
	for _, l := range old {
		held[l]++
	}
	var out []string
	for _, l := range now {
		if held[l] > 0 {
			held[l]--
			continue
		}
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}
