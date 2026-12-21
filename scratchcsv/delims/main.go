// Scratch: checks the comma lines of the Ergo recorder against encoding/csv
// itself and adds the answers under other delimiters (Reader.Comma, Writer.Comma),
// which std/csv's Go binding does not take.
package main

import (
	"bufio"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
)

func enc(s string) string {
	if s == "" {
		return "-"
	}
	return hex.EncodeToString([]byte(s))
}

func dec(s string) string {
	if s == "-" {
		return ""
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func encRows(rows [][]string) string {
	if len(rows) == 0 {
		return "="
	}
	var out []string
	for _, r := range rows {
		var row []string
		for _, f := range r {
			row = append(row, enc(f))
		}
		if len(row) == 0 {
			row = []string{"_"}
		}
		out = append(out, strings.Join(row, ","))
	}
	return strings.Join(out, ";")
}

func decRows(s string) [][]string {
	if s == "=" {
		return nil
	}
	var rows [][]string
	for _, r := range strings.Split(s, ";") {
		row := []string{}
		if r != "_" {
			for _, f := range strings.Split(r, ",") {
				row = append(row, dec(f))
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func read(text string, d byte) string {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = rune(d)
	rows, err := r.ReadAll()
	head := fmt.Sprintf("r\t%02x\t%s\t", d, enc(text))
	if err != nil {
		var pe *csv.ParseError
		if !errors.As(err, &pe) {
			panic(err)
		}
		return head + fmt.Sprintf("!\t%d:%d\t%s\t%s", pe.Line, pe.Column, pe.Err, pe)
	}
	return head + encRows(rows) + "\tok"
}

func write(rows [][]string, d byte) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Comma = rune(d)
	if err := w.WriteAll(rows); err != nil {
		panic(err)
	}
	return fmt.Sprintf("w\t%02x\t%s\t%s", d, encRows(rows), enc(b.String()))
}

func loneEmpty(rows [][]string) bool {
	for _, r := range rows {
		if len(r) == 1 && r[0] == "" {
			return true
		}
	}
	return false
}

func main() {
	fmt.Println("# " + runtime.Version())
	head, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	fmt.Print(string(head))
	var more []string
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		line := in.Text()
		fmt.Println(line)
		f := strings.Split(line, "\t")
		switch f[0] {
		case "r":
			text := dec(f[2])
			if got := read(text, ','); got != line {
				panic("the binding and encoding/csv differ: " + line + " | " + got)
			}
			if len(text) > 3 {
				for _, d := range []byte("\t; a") {
					more = append(more, read(strings.ReplaceAll(text, ",", string(d)), d))
				}
			}
		case "w":
			rows := decRows(f[2])
			if loneEmpty(rows) {
				continue
			}
			if got := write(rows, ','); got != line {
				panic("the binding and encoding/csv differ: " + line + " | " + got)
			}
			for _, d := range []byte("\t; a") {
				more = append(more, write(rows, d))
			}
		}
	}
	for _, l := range more {
		fmt.Println(l)
	}
	for d := range 128 {
		r := csv.NewReader(strings.NewReader("x\n"))
		r.Comma = rune(d)
		_, rerr := r.Read()
		w := csv.NewWriter(&strings.Builder{})
		w.Comma = rune(d)
		werr := w.Write([]string{"x"})
		if (rerr == nil) != (werr == nil) {
			panic("the reader and the writer differ on a delimiter")
		}
		ans := "taken"
		if rerr != nil {
			ans = "refused"
		}
		fmt.Printf("b\t%02x\t%s\n", d, ans)
	}
}
