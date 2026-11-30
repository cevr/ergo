package selfhostcheck

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// negFamily is a family of the Go checker's rules, each member the
// smallest program one of its errorf templates rejects. A member's `$`
// names ($x, $X: a letter after the sign) are drawn per seed, so its
// names vary and two members drawn together do not clash.
type negFamily struct {
	name    string
	members []string
}

// seeds is the family's draw count: one seed per member alone, then one
// for every second member drawn with another of the family.
func (f negFamily) seeds() int { return len(f.members) + len(f.members)/2 }

// program is seed's program of the family (TestCompilerCheckAgrees draws
// it as "neg FAMILY seed N"): seeds 1..len(members) are member seed-1
// alone, with its names drawn from the seed; a later seed joins two
// members the seed draws, each under its own names, so the checker
// reports one rule after another has fired. Import lines go first, and a
// program with no main gets an empty one.
func (f negFamily) program(seed uint32) string {
	r := rand.New(rand.NewPCG(uint64(seed), 0x6e6567))
	picks := []int{int(seed-1) % len(f.members)}
	if int(seed) > len(f.members) {
		picks = []int{r.IntN(len(f.members)), r.IntN(len(f.members))}
		if picks[0] == picks[1] || strings.Contains(f.members[picks[0]], "func main(") && strings.Contains(f.members[picks[1]], "func main(") {
			picks = picks[:1]
		}
	}
	imports := map[string]bool{}
	var body []string
	hasMain := false
	for i, m := range picks {
		suffix := strconv.Itoa(10*i + r.IntN(10))
		text := negNames(f.members[m], suffix)
		for _, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(l, "import ") {
				imports[l] = true
				continue
			}
			if strings.HasPrefix(l, "func main(") {
				hasMain = true
			}
			body = append(body, l)
		}
	}
	var lines []string
	for l := range imports {
		lines = append(lines, l)
	}
	sort.Strings(lines)
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	out := strings.Join(append(lines, body...), "\n")
	if !hasMain {
		out += "\nfunc main() {}\n"
	}
	return strings.TrimLeft(out, "\n")
}

// negNames replaces each `$` name of text ($ and one letter) by the
// letter and suffix.
func negNames(text, suffix string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '$' && i+1 < len(text) && (text[i+1] >= 'a' && text[i+1] <= 'z' || text[i+1] >= 'A' && text[i+1] <= 'Z') {
			b.WriteByte(text[i+1])
			b.WriteString("q" + suffix)
			i++
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

// negFamiliesDir holds one file per family (FAMILY.txt), its members
// apart by a line "---".
var negFamiliesDir = filepath.Join("testdata", "negfamilies")

// negFamilies are the families of rules the agreement asks with negative
// programs, in name order.
func negFamilies(t *testing.T) []negFamily {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(negFamiliesDir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	var out []negFamily
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f := negFamily{name: strings.TrimSuffix(filepath.Base(p), ".txt")}
		for _, m := range strings.Split(string(b), "\n---\n") {
			if strings.TrimSpace(m) != "" {
				f.members = append(f.members, strings.TrimSpace(m)+"\n")
			}
		}
		out = append(out, f)
	}
	return out
}
