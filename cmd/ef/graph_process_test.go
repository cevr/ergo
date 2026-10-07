package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type legacyGraphUsage struct {
	Nodes              int `json:"nodes"`
	Edges              int `json:"edges"`
	RowLabels          int `json:"rowLabels"`
	NameBytes          int `json:"nameBytes"`
	CompatibilityBytes int `json:"compatibilityBytes"`
	ResponseBytes      int `json:"responseBytes"`
}

// splitLegacyGraphUsage removes the single typeProjectionUsage object from an
// encoded legacy graph and returns it with the remaining bytes.
func splitLegacyGraphUsage(t *testing.T, encoded []byte) (legacyGraphUsage, []byte) {
	t.Helper()
	key := []byte(`"typeProjectionUsage":`)
	start := bytes.Index(encoded, key)
	if start < 0 || bytes.Count(encoded, key) != 1 {
		t.Fatal("legacy graph must carry one typeProjectionUsage object")
	}
	end := start + len(key) + bytes.IndexByte(encoded[start+len(key):], '}') + 1
	var usage legacyGraphUsage
	if err := json.Unmarshal(encoded[start+len(key):end], &usage); err != nil {
		t.Fatal(err)
	}
	rest := append(append([]byte{}, encoded[:start]...), encoded[end:]...)
	return usage, rest
}

func jsonStringBytes(value any) int {
	switch value := value.(type) {
	case string:
		return len(value)
	case []any:
		total := 0
		for _, item := range value {
			total += jsonStringBytes(item)
		}
		return total
	case map[string]any:
		total := 0
		for _, item := range value {
			total += jsonStringBytes(item)
		}
		return total
	}
	return 0
}

// The option-free `ef graph FILE` contract is the legacy dependency graph.
// Its bytes are frozen by the compiler goldens; the CLI adds only the
// executing producer's qualification ahead of the same compact encoding.
func TestLegacyGraphCLIBytesMatchFrozenGolden(t *testing.T) {
	binary := buildTestCLI(t)
	for _, fixture := range []struct {
		name, target string
		flags        []string
	}{
		{name: "workflow", target: "go"},
		{name: "layers", target: "js", flags: []string{"--target", "js"}},
		{name: "layers-workflow", target: "go", flags: []string{"--target", "go"}},
		{name: "callables-factory", target: "go"},
	} {
		t.Run(fixture.name+"-"+fixture.target, func(t *testing.T) {
			file := filepath.Join("..", "..", "examples", fixture.name+".ef")
			stdout, stderr, code := runTestCLI(t, binary, append([]string{"graph", file}, fixture.flags...)...)
			if code != 0 {
				t.Fatalf("legacy graph refused: %s", stderr)
			}
			golden, err := os.ReadFile(filepath.Join("..", "..", "internal", "compiler", "testdata", "graph", "legacy", fixture.name+"-"+fixture.target+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var qualification struct {
				Producer json.RawMessage `json:"producer"`
				Snapshot json.RawMessage `json:"snapshot"`
			}
			if err := json.Unmarshal(stdout, &qualification); err != nil || len(qualification.Producer) == 0 || len(qualification.Snapshot) == 0 {
				t.Fatalf("legacy graph lost producer qualification: %v", err)
			}
			prefix := `{"producer":` + string(qualification.Producer) + `,"snapshot":` + string(qualification.Snapshot) + `,`
			want := append([]byte(prefix), golden[1:]...)
			// Usage accounting is the only producer-dependent arithmetic: the
			// qualification adds its encoded bytes and its string bytes.
			actualUsage, actualRest := splitLegacyGraphUsage(t, stdout)
			goldenUsage, wantRest := splitLegacyGraphUsage(t, want)
			if !bytes.Equal(actualRest, wantRest) {
				t.Fatalf("legacy ef graph bytes changed for %s", fixture.name)
			}
			var metadata any
			if err := json.Unmarshal([]byte(`[`+string(qualification.Producer)+`,`+string(qualification.Snapshot)+`]`), &metadata); err != nil {
				t.Fatal(err)
			}
			added := len(prefix) - 1
			expected := goldenUsage
			expected.NameBytes += jsonStringBytes(metadata)
			expected.CompatibilityBytes += added
			expected.ResponseBytes += added
			if actualUsage != expected || actualUsage.ResponseBytes != len(stdout)-1 {
				t.Fatalf("legacy usage accounting changed: actual=%+v expected=%+v bytes=%d", actualUsage, expected, len(stdout)-1)
			}
		})
	}
}
