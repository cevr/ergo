// Command floor is llmbench's Go-runtime floor (common.md GO-RUNTIME
// FLOOR), run as `floor bench KIND N`. KIND fold appends each word of a
// reply straight to one reused buffer: no delta value, no allocation per
// reply after the first. A stream reader that hands each text span to its
// sink does this work and no less. KIND policy is the inner call (the
// script's reply, made once) and one compare per wrapper: a policy around
// a model that answers costs no less. KIND replay is one pass over the
// line's bytes, the text spans counted (wf10 L3): a reader of the line
// does this work and no less. KIND stream is one pass over a message's
// event stream, its line ends counted (wf10 L4): a reader of the stream
// does this work and no less. KIND chunks is the same pass over a
// completion's chunk stream (wf10 L5).
package main

import (
	"fmt"
	"os"
	"strconv"
)

const part = 64

var words = []string{"the ", "model ", "said ", "a ", "few ", "short ", "words ", "now "}

type turn struct {
	text          string
	input, output int
}

//go:noinline
func inner(replies []turn, assistants int) (turn, bool) {
	if assistants >= len(replies) {
		return turn{}, false
	}
	return replies[assistants], true
}

func streamBody() []byte {
	var b []byte
	b = append(b, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"m\",\"stop_reason\":null,\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"...)
	b = append(b, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n"...)
	for i := 0; i < 8; i++ {
		b = append(b, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\""+words[i]+"\"}}\n\n"...)
	}
	b = append(b, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"...)
	b = append(b, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":8}}\n\n"...)
	b = append(b, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"...)
	return b
}

func chunksBody() []byte {
	head := "data: {\"id\":\"c\",\"object\":\"chat.completion.chunk\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":"
	var b []byte
	b = append(b, head+"{\"role\":\"assistant\",\"content\":\"\"},\"finish_reason\":null}]}\n\n"...)
	for i := 0; i < 8; i++ {
		b = append(b, head+"{\"content\":\""+words[i]+"\"},\"finish_reason\":null}]}\n\n"...)
	}
	b = append(b, head+"{},\"finish_reason\":\"stop\"}]}\n\n"...)
	b = append(b, "data: {\"id\":\"c\",\"object\":\"chat.completion.chunk\",\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":8,\"total_tokens\":9}}\n\n"...)
	b = append(b, "data: [DONE]\n\n"...)
	return b
}

func main() {
	if len(os.Args) != 4 || os.Args[1] != "bench" {
		fmt.Fprintln(os.Stderr, "usage: floor bench KIND N")
		os.Exit(2)
	}
	n, err := strconv.Atoi(os.Args[3])
	if err != nil {
		os.Exit(2)
	}
	t := 0
	var b []byte
	if os.Args[2] == "chunks" {
		body := chunksBody()
		for i := 0; i < n/8; i++ {
			lines := 0
			for _, c := range body {
				if c == '\n' {
					lines++
				}
			}
			t += lines & 1
		}
	}
	if os.Args[2] == "stream" {
		body := streamBody()
		for i := 0; i < n/8; i++ {
			lines := 0
			for _, c := range body {
				if c == '\n' {
					lines++
				}
			}
			t += lines & 1
		}
	}
	if os.Args[2] == "replay" {
		var line []byte
		line = append(line, `{"Digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","Deltas":[`...)
		for i := 0; i < 8; i++ {
			line = append(line, `{"_tag":"Text","Text":"`...)
			line = append(line, words[i]...)
			line = append(line, `"},`...)
		}
		line = append(line, `],"End":{"_tag":"Answered"}}`...)
		for i := 0; i < n; i++ {
			quotes := 0
			for _, c := range line {
				if c == '"' {
					quotes++
				}
			}
			t += quotes & 1
		}
	}
	if os.Args[2] == "policy" {
		replies := []turn{{text: "ok", input: 1, output: 1}}
		used := 0
		for i := 0; i < n; i++ {
			t1, ok := inner(replies, 0)
			if !ok { // fallback: a next member
				os.Exit(1)
			}
			if t1.text == "" && !ok { // retry: the class of a failure
				os.Exit(1)
			}
			used += t1.output // meter
			t += len(t1.text)
		}
		t += used
	}
	if os.Args[2] == "fold" {
		for r := 0; r < n/part; r++ {
			b = b[:0]
			for i := 0; i < part; i++ {
				b = append(b, words[(r+i)&7]...)
			}
			t += len(b)
		}
	}
	fmt.Println(t)
}
