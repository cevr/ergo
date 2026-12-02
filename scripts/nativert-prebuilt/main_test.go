package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..")
}

func extractQuotedNames(t *testing.T, src, funcSig string) []string {
	t.Helper()
	at := strings.Index(src, funcSig)
	if at < 0 {
		t.Fatalf("missing %q in nativert.ergo", funcSig)
	}
	rest := src[at:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("unterminated %q in nativert.ergo", funcSig)
	}
	re := regexp.MustCompile(`Name:\s*"([^"]+)"`)
	matches := re.FindAllStringSubmatch(rest[:end], -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

// TestPrebuiltMatchesSourcesAndHeaders checks that:
// 1. headerFiles and freestandingFiles match Headers() and Freestanding() in nativert.ergo,
// 2. PrebuiltSourcesSHA256 matches the live C and header SHA-256 on disk,
// 3. every encoded unit decodes to a valid linux/amd64 ELF64 relocatable object, and
// 4. on linux/amd64 with cc, recompiling twice in distinct temp directories is
//    byte-for-byte deterministic and matches the checked-in prebuilt_linux_amd64.ergo.
func TestPrebuiltMatchesSourcesAndHeaders(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	nvSrc, err := os.ReadFile(filepath.Join(nvDir, "nativert.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	wantHeaders := extractQuotedNames(t, string(nvSrc), "func Headers() []Source")
	if strings.Join(wantHeaders, ",") != strings.Join(headerFiles, ",") {
		t.Fatalf("headerFiles mismatch: tool=%v nativert.ergo=%v", headerFiles, wantHeaders)
	}
	wantFree := extractQuotedNames(t, string(nvSrc), "func Freestanding() []Source")
	if strings.Join(wantFree, ",") != strings.Join(freestandingFiles, ",") {
		t.Fatalf("freestandingFiles mismatch: tool=%v nativert.ergo=%v", freestandingFiles, wantFree)
	}

	haveBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(outPath)))
	if err != nil {
		t.Fatalf("read %s: %v", outPath, err)
	}
	have := string(haveBytes)

	liveHash, err := sourcesSHA256(nvDir)
	if err != nil {
		t.Fatal(err)
	}
	hashRe := regexp.MustCompile(`let PrebuiltSourcesSHA256 = "([0-9a-f]{64})"`)
	hm := hashRe.FindStringSubmatch(have)
	if hm == nil {
		t.Fatalf("missing PrebuiltSourcesSHA256 in %s", outPath)
	}
	if hm[1] != liveHash {
		t.Fatalf("prebuilt_linux_amd64.ergo is stale: checked-in sources sha256=%s, live=%s (run: go run ./scripts/nativert-prebuilt)", hm[1], liveHash)
	}

	// Verify every unit's hex decodes to a valid ELF64 x86-64 ET_REL object.
	for _, name := range freestandingFiles {
		fn := unitFuncName(name)
		re := regexp.MustCompile(`func ` + regexp.QuoteMeta(fn) + `\(\) string \{ "([0-9a-f]+)" \}`)
		m := re.FindStringSubmatch(have)
		if m == nil {
			t.Fatalf("missing %s for %s in %s", fn, name, outPath)
		}
		raw, err := hex.DecodeString(m[1])
		if err != nil {
			t.Fatalf("%s invalid hex: %v", name, err)
		}
		if len(raw) < 64 || !bytes.Equal(raw[:7], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1}) {
			t.Fatalf("%s: not ELF64 little-endian v1", name)
		}
		if et := binary.LittleEndian.Uint16(raw[16:18]); et != 1 {
			t.Fatalf("%s: e_type=%d, want 1 (ET_REL)", name, et)
		}
		if em := binary.LittleEndian.Uint16(raw[18:20]); em != 62 {
			t.Fatalf("%s: e_machine=%d, want 62 (EM_X86_64)", name, em)
		}
	}

	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("cc not found")
	}
	objsA, err := compileUnits(nvDir)
	if err != nil {
		t.Fatal(err)
	}
	objsB, err := compileUnits(nvDir)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range freestandingFiles {
		if !bytes.Equal(objsA[i], objsB[i]) {
			t.Fatalf("non-deterministic compile for %s across two temp dirs", name)
		}
	}
	want, err := render(nvDir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(haveBytes, want) {
		t.Fatalf("%s bytes differ from deterministic cc rebuild (run: go run ./scripts/nativert-prebuilt)", outPath)
	}
}
