// Command nativert-prebuilt compiles compiler/nativert's freestanding C
// units to deterministic linux/amd64 ELF64 .o objects and writes
// compiler/nativert/prebuilt_linux_amd64.ergo as a generated hex byte table.
// The header list, freestanding unit list, and compiler flags are read
// directly from compiler/nativert/nativert.ergo (Headers(), Freestanding(),
// FreestandingFlags()) so the tool and nativert share one source of truth.
// Run from the repository root:
//
//	go run ./scripts/nativert-prebuilt        # write prebuilt_linux_amd64.ergo
//	go run ./scripts/nativert-prebuilt -check # exit 1 if stale or unit list drifted
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const outPath = "compiler/nativert/prebuilt_linux_amd64.ergo"

type freestandingSpec struct {
	Headers []string
	Units   []string
	Flags   []string
}

var sourceNameRe = regexp.MustCompile(`Name:\s*"([^"]+)"`)
var quotedStringRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// funcBody returns the brace-delimited body of the function whose signature
// prefix sig appears in src, ignoring strings and // line comments.
func funcBody(src, sig string) (string, error) {
	at := strings.Index(src, sig)
	if at < 0 {
		return "", fmt.Errorf("missing %q", sig)
	}
	open := strings.IndexByte(src[at+len(sig):], '{')
	if open < 0 {
		return "", fmt.Errorf("missing opening brace for %q", sig)
	}
	start := at + len(sig) + open + 1
	depth := 1
	inStr := false
	inLineComment := false
	for i := start; i < len(src); i++ {
		c := src[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inStr {
			if c == '\\' && i+1 < len(src) {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			inLineComment = true
			i++
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start:i], nil
			}
		}
	}
	return "", fmt.Errorf("unterminated %q", sig)
}

func extractSourceNames(src, sig string) ([]string, error) {
	body, err := funcBody(src, sig)
	if err != nil {
		return nil, err
	}
	matches := sourceNameRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no Source{Name: ...} entries in %q", sig)
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		if seen[name] {
			return nil, fmt.Errorf("duplicate name %q in %q", name, sig)
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

func extractStringSlice(src, sig string) ([]string, error) {
	body, err := funcBody(src, sig)
	if err != nil {
		return nil, err
	}
	matches := quotedStringRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no string literals in %q", sig)
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		s, err := strconv.Unquote(m[0])
		if err != nil {
			return nil, fmt.Errorf("unquote %s in %q: %w", m[0], sig, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// loadSpec reads Headers(), Freestanding(), and FreestandingFlags() from
// compiler/nativert/nativert.ergo so the prebuilt generator has no separate
// copy of the runtime unit list or flags.
func loadSpec(nativertDir string) (freestandingSpec, error) {
	path := filepath.Join(nativertDir, "nativert.ergo")
	raw, err := os.ReadFile(path)
	if err != nil {
		return freestandingSpec{}, err
	}
	src := string(raw)
	headers, err := extractSourceNames(src, "func Headers() []Source")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	units, err := extractSourceNames(src, "func Freestanding() []Source")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	flags, err := extractStringSlice(src, "func FreestandingFlags() []string")
	if err != nil {
		return freestandingSpec{}, fmt.Errorf("%s: %w", path, err)
	}
	return freestandingSpec{
		Headers: headers,
		Units:   units,
		Flags:   flags,
	}, nil
}

func pinnedFlags(baseFlags []string, srcName, dirPrefix string) []string {
	flags := make([]string, 0, len(baseFlags)+2)
	flags = append(flags, baseFlags...)
	flags = append(flags, "-frandom-seed=nativert:"+srcName, "-ffile-prefix-map="+dirPrefix+"=.")
	return flags
}

func sourcesSHA256(nativertDir string, spec freestandingSpec) (string, error) {
	h := sha256.New()
	all := make([]string, 0, len(spec.Headers)+len(spec.Units))
	all = append(all, spec.Headers...)
	all = append(all, spec.Units...)
	for _, name := range all {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(bs))
		h.Write(bs)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func compileUnits(nativertDir string, spec freestandingSpec) ([][]byte, error) {
	tmp, err := os.MkdirTemp("", "nativert-prebuilt-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range spec.Headers {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), bs, 0o600); err != nil {
			return nil, err
		}
	}
	objs := make([][]byte, 0, len(spec.Units))
	for _, name := range spec.Units {
		bs, err := os.ReadFile(filepath.Join(nativertDir, name))
		if err != nil {
			return nil, err
		}
		srcPath := filepath.Join(tmp, name)
		if err := os.WriteFile(srcPath, bs, 0o600); err != nil {
			return nil, err
		}
		objPath := filepath.Join(tmp, strings.TrimSuffix(name, ".c")+".o")
		args := append(pinnedFlags(spec.Flags, name, tmp), "-c", "-o", objPath, srcPath)
		cmd := exec.Command("cc", args...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("cc %s: %v\n%s", name, err, out)
		}
		obj, err := os.ReadFile(objPath)
		if err != nil {
			return nil, err
		}
		if len(obj) < 64 || !bytes.Equal(obj[:4], []byte{0x7f, 'E', 'L', 'F'}) {
			return nil, fmt.Errorf("%s: output is not an ELF object", name)
		}
		objs = append(objs, obj)
	}
	return objs, nil
}

func unitFuncName(cFile string) string {
	base := strings.TrimSuffix(cFile, ".c")
	parts := strings.Split(base, "_")
	var b strings.Builder
	b.WriteString("prebuiltObj")
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

func render(nativertDir string) ([]byte, error) {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return nil, err
	}
	return renderWithSpec(nativertDir, spec)
}

func renderWithSpec(nativertDir string, spec freestandingSpec) ([]byte, error) {
	srcHash, err := sourcesSHA256(nativertDir, spec)
	if err != nil {
		return nil, err
	}
	objs, err := compileUnits(nativertDir, spec)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by scripts/nativert-prebuilt; DO NOT EDIT.\n")
	b.WriteString("//\n")
	b.WriteString("// Precompiled deterministic linux/amd64 ELF64 freestanding runtime objects\n")
	b.WriteString("// stored as hex string literals (lowered directly to .rodata OStr in nb2\n")
	b.WriteString("// without requiring embed.File lowering). Regenerate with:\n")
	b.WriteString("//\n")
	b.WriteString("//\tgo run ./scripts/nativert-prebuilt\n\n")
	fmt.Fprintf(&b, "// PrebuiltSourcesSHA256 is the SHA-256 of Headers() and Freestanding() C sources.\n")
	fmt.Fprintf(&b, "let PrebuiltSourcesSHA256 = %q\n\n", srcHash)
	fmt.Fprintf(&b, "// PrebuiltFlags is the pinned compiler flag line used to build each unit.\n")
	fmt.Fprintf(&b, "let PrebuiltFlags = %q\n\n", strings.Join(spec.Flags, " ")+" -frandom-seed=nativert:<name> -ffile-prefix-map=<dir>=.")
	b.WriteString("// PrebuiltLinuxAmd64Names are the freestanding C unit names in link order.\n")
	b.WriteString("func PrebuiltLinuxAmd64Names() []string {\n")
	b.WriteString("\t[]string{\n")
	for _, name := range spec.Units {
		fmt.Fprintf(&b, "\t\t%q,\n", name)
	}
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
	b.WriteString("// PrebuiltLinuxAmd64 returns the deterministic precompiled linux/amd64 ELF64\n")
	b.WriteString("// objects for Freestanding(), one relocatable .o unit per C file so objfmt's\n")
	b.WriteString("// archive rule drops unreached units.\n")
	b.WriteString("func PrebuiltLinuxAmd64() [][]byte {\n")
	b.WriteString("\t[][]byte{\n")
	for _, name := range spec.Units {
		fmt.Fprintf(&b, "\t\tdecodePrebuiltHex(%s()),\n", unitFuncName(name))
	}
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")
	b.WriteString("func decodePrebuiltNibble(c byte) byte {\n")
	b.WriteString("\tif c >= byte(48) && c <= byte(57) {\n")
	b.WriteString("\t\treturn c - byte(48)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif c >= byte(97) && c <= byte(102) {\n")
	b.WriteString("\t\treturn c - byte(97) + byte(10)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif c >= byte(65) && c <= byte(70) {\n")
	b.WriteString("\t\treturn c - byte(65) + byte(10)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tbyte(0)\n")
	b.WriteString("}\n\n")
	b.WriteString("func decodePrebuiltHex(s string) []byte {\n")
	b.WriteString("\tlet n = s.Len() / 2\n")
	b.WriteString("\tlet mut out = []byte{}\n")
	b.WriteString("\tlet mut i = 0\n")
	b.WriteString("\tfor i < n {\n")
	b.WriteString("\t\tlet hi = decodePrebuiltNibble(s[i*2])\n")
	b.WriteString("\t\tlet lo = decodePrebuiltNibble(s[i*2+1])\n")
	b.WriteString("\t\tout = out.Append(hi*byte(16) + lo)\n")
	b.WriteString("\t\ti = i + 1\n")
	b.WriteString("\t}\n")
	b.WriteString("\tout\n")
	b.WriteString("}\n")
	for i, name := range spec.Units {
		sum := sha256.Sum256(objs[i])
		fmt.Fprintf(&b, "\n// %s (%d bytes, sha256 %s)\n", name, len(objs[i]), hex.EncodeToString(sum[:]))
		fmt.Fprintf(&b, "func %s() string { %q }\n", unitFuncName(name), hex.EncodeToString(objs[i]))
	}
	return b.Bytes(), nil
}

func checkPrebuilt(nativertDir, prebuiltPath string) error {
	spec, err := loadSpec(nativertDir)
	if err != nil {
		return err
	}
	have, err := os.ReadFile(prebuiltPath)
	if err != nil {
		return fmt.Errorf("%s is missing or unreadable (%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	haveNames, err := extractStringSlice(string(have), "func PrebuiltLinuxAmd64Names() []string")
	if err != nil {
		return fmt.Errorf("%s: %w: run go run ./scripts/nativert-prebuilt", prebuiltPath, err)
	}
	if strings.Join(haveNames, ",") != strings.Join(spec.Units, ",") {
		return fmt.Errorf("%s unit list differs from Freestanding() in nativert.ergo (prebuilt=%v, Freestanding()=%v): run go run ./scripts/nativert-prebuilt", prebuiltPath, haveNames, spec.Units)
	}
	wantFlagsLine := fmt.Sprintf("let PrebuiltFlags = %q", strings.Join(spec.Flags, " ")+" -frandom-seed=nativert:<name> -ffile-prefix-map=<dir>=.")
	if !strings.Contains(string(have), wantFlagsLine) {
		return fmt.Errorf("%s flags differ from FreestandingFlags() in nativert.ergo: run go run ./scripts/nativert-prebuilt", prebuiltPath)
	}
	wantHash, err := sourcesSHA256(nativertDir, spec)
	if err != nil {
		return err
	}
	wantHashLine := fmt.Sprintf("let PrebuiltSourcesSHA256 = %q", wantHash)
	if !strings.Contains(string(have), wantHashLine) {
		return fmt.Errorf("%s sources SHA-256 differs from Headers()+Freestanding() on disk: run go run ./scripts/nativert-prebuilt", prebuiltPath)
	}
	want, err := renderWithSpec(nativertDir, spec)
	if err != nil {
		return err
	}
	if !bytes.Equal(have, want) {
		return fmt.Errorf("%s is stale: run go run ./scripts/nativert-prebuilt", prebuiltPath)
	}
	return nil
}

func main() {
	check := flag.Bool("check", false, "exit 1 when prebuilt_linux_amd64.ergo is stale or differs from Freestanding()")
	flag.Parse()
	if *check {
		if err := checkPrebuilt("compiler/nativert", filepath.FromSlash(outPath)); err != nil {
			fmt.Fprintf(os.Stderr, "nativert-prebuilt: %v\n", err)
			os.Exit(1)
		}
		return
	}
	want, err := render("compiler/nativert")
	if err != nil {
		fmt.Fprintf(os.Stderr, "nativert-prebuilt: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.FromSlash(outPath), want, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "nativert-prebuilt: write %s: %v\n", outPath, err)
		os.Exit(1)
	}
}
