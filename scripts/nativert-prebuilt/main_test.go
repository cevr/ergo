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

// TestPrebuiltMatchesSourcesAndHeaders checks that:
//  1. loadSpec reads Headers(), Freestanding(), and FreestandingFlags() from nativert.ergo,
//  2. PrebuiltLinuxAmd64Names() and PrebuiltSourcesSHA256 match live nativert.ergo and C/header bytes,
//  3. every encoded unit decodes to a valid linux/amd64 ELF64 relocatable object, and
//  4. on linux/amd64 with cc, recompiling twice in distinct temp directories is
//     byte-for-byte deterministic and checkPrebuilt succeeds on the checked-in file.
func TestPrebuiltMatchesSourcesAndHeaders(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	spec, err := loadSpec(nvDir)
	if err != nil {
		t.Fatal(err)
	}

	prebuiltPath := filepath.Join(root, filepath.FromSlash(outPath))
	haveBytes, err := os.ReadFile(prebuiltPath)
	if err != nil {
		t.Fatalf("read %s: %v", outPath, err)
	}
	have := string(haveBytes)

	haveNames, err := extractStringSlice(have, "func PrebuiltLinuxAmd64Names() []string")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(haveNames, ",") != strings.Join(spec.Units, ",") {
		t.Fatalf("PrebuiltLinuxAmd64Names mismatch: prebuilt=%v Freestanding()=%v", haveNames, spec.Units)
	}

	liveHash, err := sourcesSHA256(nvDir, spec)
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
	for _, name := range spec.Units {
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
	objsA, err := compileUnits(nvDir, spec)
	if err != nil {
		t.Fatal(err)
	}
	objsB, err := compileUnits(nvDir, spec)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range spec.Units {
		if !bytes.Equal(objsA[i], objsB[i]) {
			t.Fatalf("non-deterministic compile for %s across two temp dirs", name)
		}
	}
	if err := checkPrebuilt(nvDir, prebuiltPath); err != nil {
		t.Fatalf("checkPrebuilt failed on checked-in file: %v", err)
	}
}

// TestCheckPrebuiltFailsWhenFreestandingUnitListDrifts proves that -check
// rejects any divergence between nativert.ergo's Freestanding() and
// prebuilt_linux_amd64.ergo's PrebuiltLinuxAmd64Names() (added, removed,
// or reordered unit).
func TestCheckPrebuiltFailsWhenFreestandingUnitListDrifts(t *testing.T) {
	root := repoRoot(t)
	nvDir := filepath.Join(root, "compiler", "nativert")
	nvSrc, err := os.ReadFile(filepath.Join(nvDir, "nativert.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	prebuiltPath := filepath.Join(root, filepath.FromSlash(outPath))

	cases := []struct {
		name   string
		mutate func(string) string
	}{
		{
			name: "added_unit_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s, `Source{Name: "ergo_os.c", Bytes: osC},`, "Source{Name: \"ergo_os.c\", Bytes: osC},\n\t\tSource{Name: \"ergo_extra.c\", Bytes: osC},", 1)
			},
		},
		{
			name: "removed_unit_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s, `Source{Name: "ergo_task.c", Bytes: taskC},`, "", 1)
			},
		},
		{
			name: "reordered_units_in_freestanding",
			mutate: func(s string) string {
				return strings.Replace(s,
					"Source{Name: \"ergo_fs.c\", Bytes: fsC},\n\t\tSource{Name: \"ergo_os.c\", Bytes: osC},",
					"Source{Name: \"ergo_os.c\", Bytes: osC},\n\t\tSource{Name: \"ergo_fs.c\", Bytes: fsC},",
					1)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			mutated := tc.mutate(string(nvSrc))
			if mutated == string(nvSrc) {
				t.Fatalf("mutation %s did not change nativert.ergo", tc.name)
			}
			if err := os.WriteFile(filepath.Join(tmp, "nativert.ergo"), []byte(mutated), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkPrebuilt(tmp, prebuiltPath)
			if err == nil {
				t.Fatalf("expected checkPrebuilt to fail for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), "unit list differs from Freestanding()") {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
		})
	}

	t.Run("changed_freestanding_flags", func(t *testing.T) {
		tmp := t.TempDir()
		mutated := strings.Replace(string(nvSrc), `"-O2"`, `"-O3"`, 1)
		if mutated == string(nvSrc) {
			t.Fatal("mutation did not change FreestandingFlags()")
		}
		if err := os.WriteFile(filepath.Join(tmp, "nativert.ergo"), []byte(mutated), 0o600); err != nil {
			t.Fatal(err)
		}
		err := checkPrebuilt(tmp, prebuiltPath)
		if err == nil || !strings.Contains(err.Error(), "flags differ from FreestandingFlags()") {
			t.Fatalf("expected flags mismatch error, got %v", err)
		}
	})
}
