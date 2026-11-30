// Command netrpc is the Go floor of a remote call (examples/fleet README,
// Cost): the account's Deposit between two processes on loopback TCP, as
// `fleet callcost` runs it over the fleet client.
//
//	go run ./testdata/netrpc rpc|http N
//
// starts itself as the server (`netrpc serve rpc|http`), which prints its
// address, and makes N calls of Deposit(1): with rpc over Go's net/rpc
// (gob on one connection), the floor; with http over net/http and
// encoding/json, a POST of a JSON request answered with a JSON outcome,
// the wire shape of modules/fleet/remote's HTTP link.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/rpc"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// Account is a balance in memory.
type Account struct {
	mu      sync.Mutex
	balance int
}

// Deposit adds n to the balance and is the new balance.
func (a *Account) Deposit(n int, reply *int) error {
	if n < 0 {
		return fmt.Errorf("negative %d", n)
	}
	a.mu.Lock()
	a.balance += n
	*reply = a.balance
	a.mu.Unlock()
	return nil
}

type request struct {
	Tag string `json:"_tag"`
	N   int    `json:"n"`
}

type outcome struct {
	Tag   string `json:"_tag"`
	Reply struct {
		Tag   string `json:"_tag"`
		Value int    `json:"value"`
	} `json:"reply"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "serve" {
		serve(os.Args[2])
		return
	}
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: netrpc rpc|http N")
		os.Exit(2)
	}
	mode := os.Args[1]
	n, err := strconv.Atoi(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage: netrpc rpc|http N")
		os.Exit(2)
	}
	server := exec.Command(os.Args[0], "serve", mode)
	out, err := server.StdoutPipe()
	if err != nil {
		panic(err)
	}
	if err := server.Start(); err != nil {
		panic(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		panic(err)
	}
	addr := strings.TrimSpace(strings.TrimPrefix(line, "ready "))
	balance := 0
	if mode == "rpc" {
		client, err := rpc.Dial("tcp", addr)
		if err != nil {
			panic(err)
		}
		for range n {
			if err := client.Call("Account.Deposit", 1, &balance); err != nil {
				panic(err)
			}
		}
	} else {
		client := &http.Client{}
		for range n {
			body, _ := json.Marshal(request{Tag: "DepositRequest", N: 1})
			resp, err := client.Post("http://"+addr+"/call", "text/plain", bytes.NewReader(body))
			if err != nil {
				panic(err)
			}
			text, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var o outcome
			if err := json.Unmarshal(text, &o); err != nil {
				panic(err)
			}
			balance = o.Reply.Value
		}
	}
	fmt.Printf("%d of %d remote calls answered\n", balance, n)
	server.Process.Kill()
	server.Wait()
}

func serve(mode string) {
	a := &Account{}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	fmt.Printf("ready %s\n", l.Addr())
	if mode == "rpc" {
		if err := rpc.Register(a); err != nil {
			panic(err)
		}
		rpc.Accept(l)
		return
	}
	http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		var q request
		if err := json.Unmarshal(text, &q); err != nil {
			w.WriteHeader(400)
			return
		}
		var o outcome
		o.Tag, o.Reply.Tag = "Done", "DepositReply"
		_ = a.Deposit(q.N, &o.Reply.Value)
		body, _ := json.Marshal(o)
		w.Write(body)
	}))
}
