// Command control is uipass's hand Go twin (benchmarks/uipass/cmd/uipass):
// the same screen, written the way a person keeps a screen of retained
// labels in Go. Each pass formats every text from the state and sets a
// label only when its text changed; a set is one op. Run as
// `control bench MODE N`. It prints the ops of the N passes after two
// warm ones, as uipass does.
package main

import (
	"fmt"
	"os"
	"strconv"
)

const rows = 200

type label struct{ text string }

// set stores text and counts an op when it differs from what the label shows.
func (l *label) set(text string, ops *int) {
	if l.text != text {
		l.text = text
		*ops++
	}
}

type rowLabels struct{ text, button label }

type formLabels struct{ name, value, button label }

type screen struct {
	head, sub label
	rows      []rowLabels
	form      []formLabels
}

type item struct{ id, n int }

func (s *screen) list(tick int, items []item, ops *int) {
	s.head.set("tick "+strconv.Itoa(tick), ops)
	s.sub.set("running", ops)
	for i, x := range items {
		s.rows[i].text.set("row "+strconv.Itoa(x.id)+" "+strconv.Itoa(x.n), ops)
		s.rows[i].button.set("go", ops)
	}
}

func (s *screen) settings(tick int, ops *int) {
	s.head.set("Settings", ops)
	s.sub.set("saved "+strconv.Itoa(tick)+" times", ops)
	for i := range s.form {
		s.form[i].name.set("Label", ops)
		s.form[i].value.set("a fixed value", ops)
		s.form[i].button.set("Edit", ops)
	}
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: control bench MODE N")
		os.Exit(2)
	}
	mode := os.Args[2]
	iters, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "control: N is not a count")
		os.Exit(2)
	}
	a := make([]item, rows)
	b := make([]item, rows)
	for i := range a {
		a[i] = item{i, 0}
		b[i] = item{i, 0}
	}
	b[rows/2].n = 1
	s := &screen{rows: make([]rowLabels, rows), form: make([]formLabels, rows)}
	ops := 0
	for t := 0; t < iters+2; t++ {
		n := 0
		switch mode {
		case "none-comp":
			s.list(0, a, &n)
		case "tick-comp", "tick-inline", "tick-same":
			s.list(t%2, a, &n)
		case "row-comp", "row-inline", "row-same":
			items := a
			if t%2 == 1 {
				items = b
			}
			s.list(0, items, &n)
		case "form-inline", "form-comp":
			s.settings(t%2, &n)
		default:
			fmt.Fprintln(os.Stderr, "control: unknown mode "+mode)
			os.Exit(2)
		}
		if t >= 2 {
			ops += n
		}
	}
	fmt.Printf("ops %d\n", ops)
}
