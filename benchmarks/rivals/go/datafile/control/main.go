// Command control is the Go floor for benchmarks/datafile: it reads the exact
// same deterministic bytes with Go's standard library encoding/json and
// encoding/csv, reporting bytes, checksum, heap allocations per op, and wall
// time.
//
//	control bench json N
//	control bench-file (json|json-stream|csv) PATH N
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func walkAny(v any) int {
	switch x := v.(type) {
	case nil:
		return 1
	case bool:
		if x {
			return 2
		}
		return 1
	case float64:
		return 1
	case string:
		return len(x)
	case []any:
		acc := 1
		for _, item := range x {
			acc += walkAny(item)
		}
		return acc
	case map[string]any:
		acc := 1
		for k, val := range x {
			acc += len(k) + walkAny(val)
		}
		return acc
	default:
		return 0
	}
}

func runJSON(data []byte) (int, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return 0, err
	}
	return walkAny(v), nil
}

func runJSONStream(data []byte) (int, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	acc := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return acc, nil
		}
		if err != nil {
			return 0, err
		}
		switch t := tok.(type) {
		case string:
			acc += len(t)
		case json.Delim:
			acc++
		case bool:
			if t {
				acc += 2
			} else {
				acc++
			}
		case float64:
			acc++
		case nil:
			acc++
		}
	}
}

func runCSV(text string) (int, error) {
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		return 0, err
	}
	acc := len(rows)
	for _, row := range rows {
		for _, field := range row {
			acc += len(field)
		}
	}
	return acc, nil
}

func generateJSON(n int) []byte {
	regions := [4]string{"us-east-1", "us-west-2", "eu-west-1", "ap-south-1"}
	envs := [4]string{"prod", "staging", "canary", "dev"}
	tiers := [4]string{"alpha", "beta", "gamma", "delta"}
	var b strings.Builder
	b.Grow(n * 230)
	b.WriteString("{\"version\":1,\"source\":\"datafile-bench\",\"items\":[")
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		pad := fmt.Sprintf("%04d", i)
		tier := tiers[i%4]
		region := regions[i%4]
		env := envs[(i/2)%4]
		enabled := "false"
		if i%3 != 0 {
			enabled = "true"
		}
		note := fmt.Sprintf("\"ok-\\\\-\\\"note\\\"-%s\"", pad)
		if i%5 == 0 {
			note = "null"
		}
		weight := fmt.Sprintf("%d.%03d", 10+(i*7)%90, (i*37+13)%1000)
		fmt.Fprintf(&b, "{\"id\":%d,\"name\":\"svc-%s-%s\",\"enabled\":%s,\"weight\":%s,\"owner\":\"team \\\"core\\\" \\\\ %s\",\"tags\":[\"%s\",\"tier-%d\",\"%s\"],\"meta\":{\"env\":\"%s\",\"region\":\"%s\",\"retries\":%d,\"note\":%s}}",
			10000+i, pad, tier, enabled, weight, tier, env, i%8, region, env, region, i%5+1, note)
	}
	b.WriteString("]}\n")
	return []byte(b.String())
}

func runBench(format string, data []byte, n int) {
	text := string(data)
	var fn func() (int, error)
	switch format {
	case "json":
		fn = func() (int, error) { return runJSON(data) }
	case "json-stream":
		fn = func() (int, error) { return runJSONStream(data) }
	case "csv":
		fn = func() (int, error) { return runCSV(text) }
	default:
		fmt.Fprintf(os.Stderr, "control: unsupported format %q (supported: json, json-stream, csv)\n", format)
		os.Exit(2)
	}
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	t0 := time.Now()
	total := 0
	for i := 0; i < n; i++ {
		c, err := fn()
		if err != nil {
			fmt.Fprintf(os.Stderr, "control: %s failed: %v\n", format, err)
			os.Exit(1)
		}
		total += c
	}
	elapsed := time.Since(t0)
	runtime.ReadMemStats(&m1)
	allocs := (m1.Mallocs - m0.Mallocs) / uint64(n)
	allocBytes := (m1.TotalAlloc - m0.TotalAlloc) / uint64(n)
	fmt.Printf("%s\tbytes=%d\titers=%d\tchecksum=%d\tallocs=%d\talloc_bytes=%d\tns_per_op=%d\n",
		format, len(data), n, total, allocs, allocBytes, elapsed.Nanoseconds()/int64(n))
}

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "usage: control (bench json N | bench-file FORMAT PATH N)")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "bench":
		format := os.Args[2]
		n, err := strconv.Atoi(os.Args[3])
		if err != nil || n <= 0 {
			fmt.Fprintln(os.Stderr, "control: N must be a positive integer")
			os.Exit(2)
		}
		if format != "json" {
			fmt.Fprintf(os.Stderr, "control: bench supports only json; use bench-file for %s\n", format)
			os.Exit(2)
		}
		runBench("json", generateJSON(4750), n)
	case "bench-file":
		if len(os.Args) != 5 {
			fmt.Fprintln(os.Stderr, "usage: control bench-file FORMAT PATH N")
			os.Exit(2)
		}
		format := os.Args[2]
		data, err := os.ReadFile(os.Args[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "control: read %s: %v\n", os.Args[3], err)
			os.Exit(1)
		}
		n, err := strconv.Atoi(os.Args[4])
		if err != nil || n <= 0 {
			fmt.Fprintln(os.Stderr, "control: N must be a positive integer")
			os.Exit(2)
		}
		runBench(format, data, n)
	default:
		fmt.Fprintf(os.Stderr, "control: unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
}
