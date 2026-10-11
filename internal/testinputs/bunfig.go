package testinputs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// bunfigCodeKeys are the bunfig.toml keys that name code Bun loads. preload
// is modelled: each module goes through script. Any other key here fails
// the declaration.
var bunfigCodeKeys = []string{"preload", "plugins"}

// bunfigPreloadSections are the tables whose preload a bun command can run:
// the top level, [run] and [test]. All are declared, whichever applies.
var bunfigPreloadSections = []string{"", "run", "test"}

// bunfigPreloads returns the modules the bunfig.toml in a working directory
// in the repository preloads, as written. The file itself is declared by
// bunConfiguration. The reader understands the TOML a bunfig uses for these
// keys, strings and arrays of strings; anything else under a code key fails
// the declaration rather than being skipped.
func (d *declarer) bunfigPreloads() ([]string, error) {
	dir, ok := d.inside(d.base)
	if !ok {
		return nil, nil
	}
	path := filepath.Join(dir, "bunfig.toml")
	source, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var preloads []string
	section := ""
	lines := strings.Split(string(source), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(stripTOMLComment(lines[i]))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(strings.TrimSpace(strings.Trim(line, "[]")), `"`)
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.Trim(strings.TrimSpace(key), `"`)
		leaf := key[strings.LastIndex(key, ".")+1:]
		if !slices.Contains(bunfigCodeKeys, leaf) {
			continue
		}
		qualified := strings.Trim(section+"."+key, ".")
		if leaf != "preload" || !slices.Contains(bunfigPreloadSections, strings.TrimSuffix(strings.TrimSuffix(qualified, "preload"), ".")) {
			return nil, fmt.Errorf("%s: %s names code testinputs does not model", path, qualified)
		}
		value = strings.TrimSpace(value)
		// An array may continue over the following lines.
		for strings.HasPrefix(value, "[") && !strings.HasSuffix(value, "]") && i+1 < len(lines) {
			i++
			value += strings.TrimSpace(stripTOMLComment(lines[i]))
		}
		values, err := tomlStrings(value)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %v", path, qualified, err)
		}
		preloads = append(preloads, values...)
	}
	return preloads, nil
}

// stripTOMLComment removes a # comment outside a string.
func stripTOMLComment(line string) string {
	var quote rune
	for i, r := range line {
		switch {
		case quote != 0 && r == quote && (i == 0 || line[i-1] != '\\'):
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote = r
		case quote == 0 && r == '#':
			return line[:i]
		}
	}
	return line
}

// tomlStrings reads a TOML string or array of strings.
func tomlStrings(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		var values []string
		for _, item := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"), ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			text, err := tomlString(item)
			if err != nil {
				return nil, err
			}
			values = append(values, text)
		}
		return values, nil
	}
	text, err := tomlString(value)
	if err != nil {
		return nil, err
	}
	return []string{text}, nil
}

func tomlString(value string) (string, error) {
	switch {
	case len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'':
		return value[1 : len(value)-1], nil
	case len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"':
		var text string
		if err := json.Unmarshal([]byte(value), &text); err != nil {
			return "", fmt.Errorf("string %s: %v", value, err)
		}
		return text, nil
	}
	return "", fmt.Errorf("%s is not a string or an array of strings", value)
}
