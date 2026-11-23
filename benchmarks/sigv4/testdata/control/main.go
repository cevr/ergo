// Command control is sigv4bench's hand Go twin
// (benchmarks/sigv4/cmd/sigv4bench): the same signatures, as a person
// writing Go would sign a request with SigV4: crypto/sha256 for the
// payload and the canonical request, crypto/hmac for the key chain and the
// signature, the canonical request in a strings.Builder, the headers
// lower-cased into a slice sorted with sort.Slice, the query pairs sorted by
// name then value, and the path escaped with the SigV4 rule. Run as
// `control bench sign N`.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type field struct{ name, value string }

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

func hashHex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func escape(s string, path bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' || path && c == '/' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func normalize(path string) string {
	var kept []string
	for _, seg := range strings.Split(path, "/") {
		switch seg {
		case "", ".":
		case "..":
			if len(kept) > 0 {
				kept = kept[:len(kept)-1]
			}
		default:
			kept = append(kept, seg)
		}
	}
	out := "/" + strings.Join(kept, "/")
	if len(kept) > 0 && strings.HasSuffix(path, "/") {
		out += "/"
	}
	return out
}

func canonicalQuery(q string) string {
	if q == "" {
		return ""
	}
	var pairs []field
	for _, p := range strings.Split(q, "&") {
		k, v, _ := strings.Cut(p, "=")
		if d, err := url.PathUnescape(k); err == nil {
			k = d
		}
		if d, err := url.PathUnescape(v); err == nil {
			v = d
		}
		pairs = append(pairs, field{escape(k, false), escape(v, false)})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].name != pairs[j].name {
			return pairs[i].name < pairs[j].name
		}
		return pairs[i].value < pairs[j].value
	})
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p.name + "=" + p.value
	}
	return strings.Join(out, "&")
}

func sign(method, host, target string, header []field, body string, now time.Time, region, service, keyID, secret string) string {
	date := now.UTC().Format("20060102T150405Z")
	day := date[:8]
	payload := hashHex(body)
	path, query, _ := strings.Cut(target, "?")
	fields := []field{{"host", host}}
	fields = append(fields, header...)
	fields = append(fields, field{"X-Amz-Date", date}, field{"X-Amz-Content-Sha256", payload})
	for i := range fields {
		fields[i].name = strings.ToLower(fields[i].name)
		fields[i].value = strings.Join(strings.Fields(fields[i].value), " ")
	}
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].name < fields[j].name })
	var cr strings.Builder
	cr.WriteString(method + "\n")
	p := escape(normalize(path), true)
	if p == "" {
		p = "/"
	}
	cr.WriteString(p + "\n")
	cr.WriteString(canonicalQuery(query) + "\n")
	names := make([]string, 0, len(fields))
	for i, f := range fields {
		if i > 0 && fields[i-1].name == f.name {
			continue
		}
		v := f.value
		for j := i + 1; j < len(fields) && fields[j].name == f.name; j++ {
			v += "," + fields[j].value
		}
		cr.WriteString(f.name + ":" + v + "\n")
		names = append(names, f.name)
	}
	signed := strings.Join(names, ";")
	cr.WriteString("\n" + signed + "\n" + payload)
	scope := day + "/" + region + "/" + service + "/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + date + "\n" + scope + "\n" + hashHex(cr.String())
	k := hmacSHA256([]byte("AWS4"+secret), day)
	k = hmacSHA256(k, region)
	k = hmacSHA256(k, service)
	k = hmacSHA256(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))
	return "AWS4-HMAC-SHA256 Credential=" + keyID + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + sig
}

func bench(n int) string {
	header := []field{{"Content-Type", "application/json"}, {"X-Amz-Meta-Owner", " bench  run "}}
	body := strings.Repeat("0123456789abcdef", 16)
	last := ""
	for i := range n {
		last = sign("POST", "example.amazonaws.com", "/a/b%20c/obj?prefix=x&list-type=2", header, body, time.Unix(int64(1440938160+i), 0), "us-east-1", "service", "AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY")
	}
	return last
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: control bench sign N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "control: N is not a count")
		os.Exit(2)
	}
	fmt.Println(bench(n))
}
