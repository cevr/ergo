package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const nat = "compiler/nativert"

var actorSrcs = strings.Fields("ergo_thread.c ergo_os_alloc.c fiber.c sched.c io_linux_uring.c io_darwin_kqueue.c io_fake.c ergo_sys.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c actor.c sup.c actor_test.c actor_surface_test.c")
var scopeSrcs = strings.Fields("ergo_thread.c ergo_os_alloc.c fiber.c sched.c io_linux_uring.c io_darwin_kqueue.c io_fake.c scope.c scope_test.c")

type Mut struct {
	Name, File, From, To string
	Line                 int
	Compiles             bool
	Kills                []int
	Existing             string
}
var own = make(chan int, 3)

type Case struct{ Kind, Text, Want string }

func pool(kind string) []Case {
	b, err := os.ReadFile(nat + "/testdata/" + kind + "-events/pool/want")
	if err != nil {
		panic(err)
	}
	var cs []Case
	for _, p := range strings.Split("\n"+string(b), "\n== ")[1:] {
		h, w, _ := strings.Cut(p, "\n")
		cs = append(cs, Case{kind, h, strings.TrimSpace(w)})
	}
	return cs
}
func ex(d time.Duration, name string, a ...string) (string, error) {
	ctx, c := context.WithTimeout(context.Background(), d)
	defer c()
	as := "--as=1200000000"
	if d > time.Minute {
		as = "--as=3500000000"
		own <- 1
		defer func() { <-own }()
		ctx, c = context.WithTimeout(context.Background(), d)
		defer c()
	}
	fo, _ := os.CreateTemp("", "o")
	fe, _ := os.CreateTemp("", "e")
	defer func() { fo.Close(); fe.Close(); os.Remove(fo.Name()); os.Remove(fe.Name()) }()
	cmd := exec.CommandContext(ctx, "prlimit", append([]string{as, "--core=0", "--fsize=1000000", name}, a...)...)
	cmd.Stdout = fo
	cmd.Stderr = fe
	err := cmd.Run()
	bb, _ := os.ReadFile(fo.Name())
	eb, _ := os.ReadFile(fe.Name())
	b, e := bytes.NewBuffer(bb), bytes.NewBuffer(eb)
	if ctx.Err() != nil {
		return "", fmt.Errorf("hang")
	}
	if err != nil {
		s := e.String()
		if len(s) > 400 {
			s = s[:400]
		}
		return b.String(), fmt.Errorf("%v: %s", err, s)
	}
	return b.String(), nil
}
func num(s string) int { n, _ := strconv.Atoi(s); return n }
func canon(c Case, out string) string {
	ls := strings.Split(strings.TrimSpace(out), "\n")
	if c.Kind == "scope" {
		sort.SliceStable(ls, func(i, j int) bool {
			a, b := strings.Fields(ls[i]), strings.Fields(ls[j])
			return len(a) > 1 && len(b) > 1 && num(a[1]) < num(b[1])
		})
	} else if strings.HasPrefix(c.Text, "script ") {
		var ds, rest []string
		for _, l := range ls {
			if strings.HasPrefix(l, "d ") {
				ds = append(ds, l)
			} else {
				rest = append(rest, l)
			}
		}
		k := func(l string) int { f := strings.Fields(l); return num(f[1])*1000 + num(f[2]) }
		sort.SliceStable(ds, func(i, j int) bool { return k(ds[i]) < k(ds[j]) })
		sort.Strings(rest)
		ls = append(ds, rest...)
	}
	return strings.Join(ls, "\n")
}
func play(bin string, c Case, seed int) (bool, bool) {
	s := strconv.Itoa(seed)
	var a []string
	switch {
	case c.Kind == "scope":
		a = []string{"--script", c.Text, s}
	case strings.HasPrefix(c.Text, "script "):
		a = []string{"--script", c.Text[7:], s}
	default:
		a = append([]string{"--play2", s}, strings.Fields(c.Text[6:])...)
	}
	out, err := ex(3*time.Second, bin, a...)
	return err == nil && canon(c, out) == c.Want, err != nil && err.Error() == "hang"
}
func compile(dir, kind, out string) error {
	src := actorSrcs
	if kind == "scope" {
		src = scopeSrcs
	}
	a := []string{"-std=c11", "-w", "-Werror=implicit-function-declaration", "-O1", "-fno-omit-frame-pointer", "-pthread", "-o", out}
	for _, s := range src {
		a = append(a, filepath.Join(dir, s))
	}
	o, err := exec.Command("gcc", a...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", o)
	}
	return nil
}
func copyTree(to string) {
	os.MkdirAll(to, 0o755)
	if o, err := exec.Command("sh", "-c", "cp "+nat+"/*.c "+nat+"/*.h "+to).CombinedOutput(); err != nil {
		panic(string(o))
	}
}

var ifRe = regexp.MustCompile("^(\\s*(?:\\} else )?if )(\\(.*\\))( \\{)$")
var stRe = regexp.MustCompile("^\\s+[a-zA-Z_(*+-].*;$")

func main() {
	actor, scope := pool("actor"), pool("scope")
	cases := map[string][]Case{"actor": actor, "scope": scope}
	tmp, _ := os.MkdirTemp("", "mx")
	copyTree(tmp + "/clean")
	stable := map[string][]bool{}
	for _, k := range []string{"actor", "scope"} {
		if err := compile(tmp+"/clean", k, tmp+"/clean/"+k); err != nil {
			panic(err)
		}
		st := make([]bool, len(cases[k]))
		var wg sync.WaitGroup
		sem := make(chan int, 8)
		for i, c := range cases[k] {
			wg.Add(1)
			sem <- 1
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				st[i] = true
				for s := 1; s <= 100; s++ {
					if ok, _ := play(tmp+"/clean/"+k, c, s); !ok {
						st[i] = false
						return
					}
				}
			}()
		}
		wg.Wait()
		n := 0
		for _, b := range st {
			if b {
				n++
			}
		}
		fmt.Println(k, "stable", n, "of", len(st))
		stable[k] = st
		t := time.Now()
		_, err := ex(5*time.Minute, tmp+"/clean/"+k)
		fmt.Println(k, "own tests", time.Since(t), err)
	}
	var muts []*Mut
	for _, f := range []string{"actor.c", "sup.c", "scope.c"} {
		b, _ := os.ReadFile(nat + "/" + f)
		for i, l := range strings.Split(string(b), "\n") {
			if m := ifRe.FindStringSubmatch(l); m != nil {
				muts = append(muts, &Mut{Name: fmt.Sprintf("%s:%d:not", f, i+1), File: f, Line: i + 1, From: l, To: m[1] + "(!" + m[2] + ")" + m[3]})
			} else if stRe.MatchString(l) && !strings.Contains(l, "return") {
				muts = append(muts, &Mut{Name: fmt.Sprintf("%s:%d:del", f, i+1), File: f, Line: i + 1, From: l, To: ";"})
			}
		}
	}
	var led struct{ Mutants []struct{ Name, File, From, To string } }
	b, _ := os.ReadFile(nat + "/testdata/mutants.json")
	if err := json.Unmarshal(b, &led); err != nil {
		panic(err)
	}
	for _, r := range led.Mutants {
		f := strings.TrimPrefix(r.File, nat+"/")
		if f == "actor.c" || f == "sup.c" || f == "scope.c" {
			muts = append(muts, &Mut{Name: r.Name, File: f, From: r.From, To: r.To})
		}
	}
	fmt.Println(len(muts), "mutants")
	var wg sync.WaitGroup
	sem := make(chan int, 8)
	for i, m := range muts {
		wg.Add(1)
		sem <- 1
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			d := fmt.Sprintf("%s/m%d", tmp, i)
			copyTree(d)
			defer os.RemoveAll(d)
			b, _ := os.ReadFile(d + "/" + m.File)
			s := string(b)
			if m.Line > 0 {
				ls := strings.Split(s, "\n")
				ls[m.Line-1] = m.To
				s = strings.Join(ls, "\n")
			} else {
				s = strings.Replace(s, m.From, m.To, 1)
			}
			os.WriteFile(d+"/"+m.File, []byte(s), 0o644)
			k := "actor"
			if m.File == "scope.c" {
				k = "scope"
			}
			if compile(d, k, d+"/bin") != nil {
				return
			}
			m.Compiles = true
			hangs := 0
			for j, c := range cases[k] {
				if !stable[k][j] {
					continue
				}
				for s := 1; s <= 1; s++ {
					ok, h := play(d+"/bin", c, s)
					if !ok {
						m.Kills = append(m.Kills, j)
						if h {
							hangs++
						}
						break
					}
				}
				if hangs > 12 {
					break
				}
			}
			if len(m.Kills) > 0 {
				_, err := ex(90*time.Second, d+"/bin")
				m.Existing = "alive"
				if err != nil {
					m.Existing = err.Error()
				}
			}
		}()
	}
	wg.Wait()
	out, _ := json.Marshal(map[string]any{"stable": stable, "muts": muts})
	os.WriteFile("zz_matrix/out.json", out, 0o644)
	os.RemoveAll(tmp)
}
