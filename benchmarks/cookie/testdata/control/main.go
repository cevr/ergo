// Command control is cookiebench's hand Go twin
// (benchmarks/cookie/cmd/cookiebench): the same headers, run as `control
// bench KIND N`. KIND parse reads each with Go's http.ParseCookie (the
// control); parsefloor reads each in one pass, checking what ParseCookie
// checks, its names and values spans of the text, summed as it goes with
// no allocation (the floor).
package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
)

var headers = []string{
	"session=7f3a9c2e41b04d6e8a5f",
	"session=7f3a9c2e41b04d6e8a5f; _ga=GA1.2.123456789.1700000000; theme=dark",
	"prefs=\"lang=en,tz=UTC\"; sid=abc",
	"a=1; b=2; c=3; d=4; e=5; csrf=Zm9vYmFyYmF6.c2lnbmF0dXJl; remember=yes; locale=en-CA",
}

func parsed(s string) int {
	cs, err := http.ParseCookie(s)
	if err != nil {
		return -1
	}
	n := 0
	for _, c := range cs {
		n += len(c.Name) + len(c.Value)
	}
	return n
}

func space(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func token(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}

func valueByte(c byte) bool { return 0x20 <= c && c < 0x7f && c != '"' && c != ';' && c != '\\' }

// floor sums the name and value lengths of s's pairs in one pass, or -1
// where ParseCookie refuses s.
func floor(s string) int {
	n := 0
	for i := 0; i <= len(s); {
		end := i
		for end < len(s) && s[end] != ';' {
			end++
		}
		a, b := i, end
		for a < b && space(s[a]) {
			a++
		}
		for b > a && space(s[b-1]) {
			b--
		}
		eq := -1
		for k := a; k < b; k++ {
			if s[k] == '=' {
				eq = k
				break
			}
		}
		if eq <= a {
			return -1
		}
		for k := a; k < eq; k++ {
			if !token(s[k]) {
				return -1
			}
		}
		v, w := eq+1, b
		if w-v > 1 && s[v] == '"' && s[w-1] == '"' {
			v, w = v+1, w-1
		}
		for k := v; k < w; k++ {
			if !valueByte(s[k]) {
				return -1
			}
		}
		n += eq - a + w - v
		i = end + 1
	}
	return n
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: control bench KIND N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "control: N is not a count")
		os.Exit(2)
	}
	t := 0
	switch os.Args[2] {
	case "parse":
		for i := 0; i < n; i++ {
			t += parsed(headers[i&3])
		}
	case "parsefloor":
		for i := 0; i < n; i++ {
			t += floor(headers[i&3])
		}
	default:
		fmt.Fprintln(os.Stderr, "control: unknown KIND")
		os.Exit(2)
	}
	fmt.Println(t)
}
