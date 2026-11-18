// Command control is literalbench's hand Go twin
// (benchmarks/literal/cmd/literalbench): the same texts, as a person
// optimizing Go writes them (design 4), run as `control bench KIND N`.
// KIND record, tree, map, enum and interp append into one reused buffer
// with strconv's appenders and constant segments merged, a type switch on
// the union and the Map's keys sorted, then take the text as a string;
// show is record (the generic function's twin is the direct call). Each
// KINDfloor computes the text's exact length first, so the one allocation
// is the result and nothing grows; enumfloor takes a constant per variant
// and allocates nothing.
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"unsafe"
)

type point struct {
	x, y int
	name string
}

var names = []string{"ada", "bob", "cy", "dee"}

func mkPoint(i int) point { return point{x: i, y: -i, name: names[i&3]} }

func appendPoint(b []byte, p point) []byte {
	b = append(b, "Point{X: "...)
	b = strconv.AppendInt(b, int64(p.x), 10)
	b = append(b, ", Y: "...)
	b = strconv.AppendInt(b, int64(p.y), 10)
	b = append(b, ", Name: "...)
	b = strconv.AppendQuote(b, p.name)
	return append(b, '}')
}

// digits is the length of i's decimal text.
func digits(i int) int {
	n := 1
	if i < 0 {
		n++
		i = -i
	}
	for i >= 10 {
		i /= 10
		n++
	}
	return n
}

// pointLen is the exact length of p's text: its names are plain ASCII.
func pointLen(p point) int {
	return len("Point{X: , Y: , Name: \"\"}") + digits(p.x) + digits(p.y) + len(p.name)
}

// exact returns the text of n bytes that fill writes, in one allocation.
func exact(n int, fill func([]byte) []byte) string {
	b := fill(make([]byte, 0, n))
	return unsafe.String(unsafe.SliceData(b), len(b))
}

type tree interface{ isTree() }

type leaf struct{ n int }

type node struct{ l, r tree }

func (leaf) isTree() {}
func (node) isTree() {}

func build(d, k int) tree {
	if d == 0 {
		return leaf{n: k}
	}
	return node{l: build(d-1, 2*k), r: build(d-1, 2*k+1)}
}

func appendTree(b []byte, t tree) []byte {
	switch t := t.(type) {
	case leaf:
		b = append(b, "Leaf{N: "...)
		b = strconv.AppendInt(b, int64(t.n), 10)
		return append(b, '}')
	case node:
		b = append(b, "Node{L: "...)
		b = appendTree(b, t.l)
		b = append(b, ", R: "...)
		b = appendTree(b, t.r)
		return append(b, '}')
	}
	return b
}

func treeLen(t tree) int {
	switch t := t.(type) {
	case leaf:
		return len("Leaf{N: }") + digits(t.n)
	case node:
		return len("Node{L: , R: }") + treeLen(t.l) + treeLen(t.r)
	}
	return 0
}

func appendMap(b []byte, m map[string]int, keys []string) ([]byte, []string) {
	keys = keys[:0]
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b = append(b, "Map[string, int]{"...)
	for i, k := range keys {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = strconv.AppendQuote(b, k)
		b = append(b, ": "...)
		b = strconv.AppendInt(b, int64(m[k]), 10)
	}
	return append(b, '}'), keys
}

var levelText = []string{"Low", "Mid", "High"}

func report(total int, last string) string { return strconv.Itoa(total) + "\n" + last }

func bench(kind string, n int) string {
	total, last := 0, ""
	var buf []byte
	switch kind {
	case "record", "show":
		for i := 0; i < n; i++ {
			buf = appendPoint(buf[:0], mkPoint(i))
			last = string(buf)
			total += len(last)
		}
	case "recordfloor":
		for i := 0; i < n; i++ {
			p := mkPoint(i)
			last = exact(pointLen(p), func(b []byte) []byte { return appendPoint(b, p) })
			total += len(last)
		}
	case "tree", "treefloor":
		t := build(8, 1)
		size := treeLen(t)
		for i := 0; i < n; i++ {
			if kind == "tree" {
				buf = appendTree(buf[:0], t)
				last = string(buf)
			} else {
				last = exact(size, func(b []byte) []byte { return appendTree(b, t) })
			}
			total += len(last)
		}
	case "map", "mapfloor":
		m := map[string]int{}
		for j := 0; j < 16; j++ {
			m["k"+strconv.Itoa(j/10)+strconv.Itoa(j%10)] = j * 7
		}
		var keys []string
		size := 0
		if kind == "mapfloor" {
			var b []byte
			b, keys = appendMap(nil, m, keys)
			size = len(b)
		}
		for i := 0; i < n; i++ {
			if kind == "map" {
				buf, keys = appendMap(buf[:0], m, keys)
				last = string(buf)
			} else {
				last = exact(size, func(b []byte) []byte {
					b, keys = appendMap(b, m, keys)
					return b
				})
			}
			total += len(last)
		}
	case "enum", "enumfloor":
		levels := []int{0, 1, 2}
		for i := 0; i < n; i++ {
			v := levels[i%3]
			if kind == "enum" {
				buf = append(buf[:0], levelText[v]...)
				last = string(buf)
			} else {
				last = levelText[v]
			}
			total += len(last)
		}
	default: // interp, interpfloor
		for i := 0; i < n; i++ {
			a, c := mkPoint(i), mkPoint(i+1)
			fill := func(b []byte) []byte {
				b = appendPoint(b, a)
				b = append(b, " at "...)
				b = strconv.AppendInt(b, int64(i), 10)
				b = append(b, ": "...)
				return appendPoint(b, c)
			}
			if kind == "interp" {
				buf = fill(buf[:0])
				last = string(buf)
			} else {
				last = exact(pointLen(a)+len(" at : ")+digits(i)+pointLen(c), fill)
			}
			total += len(last)
		}
	}
	return report(total, last)
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: control bench KIND N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	fmt.Println(bench(os.Args[2], n))
}
