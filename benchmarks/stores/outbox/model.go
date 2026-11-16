package main

import (
	"strconv"
	"sync"
	"time"
)

// The outbox as a Go programmer writes it by hand: one mutex over a map of
// documents and a slice of entries, written in place, and a sink that
// refuses by a plan. It keeps examples/outbox's contracts (outbox.Outbox,
// outbox.Lifecycle, notify.Sink): a change and its entries are one
// commit; a failed send waits 100ms doubled per failure, at most 1s, and
// after 3 failed retries the entry is dead; a delivered or dead entry
// takes no further send. Time is a parameter: a provider reads no clock.

// budget is how many times a failed entry is sent again.
const budget = 3

// State is where an entry's delivery is.
type State int

const (
	Pending State = iota
	Retrying
	Delivered
	Dead
)

// Entry is a committed notification.
type Entry struct {
	ID, Topic, Body string
	Created         time.Time
	State           State
	Attempts        int
	At              time.Time // when Retrying
	Reason          string    // when Dead
}

// Draft is a notification a change causes.
type Draft struct{ Topic, Body string }

// Outbox is documents and their entries in memory.
type Outbox struct {
	mu      sync.Mutex
	docs    map[string]Doc
	entries []Entry
}

// Doc is a document: its text and the version that counts its changes.
type Doc struct {
	Name    string
	Version int64
	Text    string
}

// NewOutbox is an outbox with no document and no entry.
func NewOutbox() *Outbox { return &Outbox{docs: map[string]Doc{}} }

// Commit sets doc's text when its version is version, and keeps one
// pending entry per draft. When the version is another, ok is false and
// current is the document's version.
func (o *Outbox) Commit(doc string, version int64, text string, drafts []Draft, now time.Time) (made []Entry, current int64, ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if current = o.docs[doc].Version; version != current {
		return nil, current, false
	}
	o.docs[doc] = Doc{Name: doc, Version: current + 1, Text: text}
	start := len(o.entries)
	for i, d := range drafts {
		o.entries = append(o.entries, Entry{ID: "e" + strconv.Itoa(start+i+1), Topic: d.Topic, Body: d.Body, Created: now})
	}
	return o.entries[start:len(o.entries):len(o.entries)], current, true
}

// Due is at most limit entries to send at now, oldest first.
func (o *Outbox) Due(limit int, now time.Time) []Entry {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []Entry
	for _, e := range o.entries {
		if len(out) >= limit {
			break
		}
		if e.State == Pending || (e.State == Retrying && !now.Before(e.At)) {
			out = append(out, e)
		}
	}
	return out
}

// Settle records the end of entry id's send: sent, or failed for reason
// at now. ok is false when no entry waiting for a send has the ID.
func (o *Outbox) Settle(id string, sent bool, reason string, now time.Time) (Entry, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := range o.entries {
		e := &o.entries[i]
		if e.ID != id {
			continue
		}
		if e.State == Delivered || e.State == Dead {
			return Entry{}, false
		}
		e.Attempts++
		switch {
		case sent:
			e.State = Delivered
		case e.Attempts <= budget:
			delay := 100 * time.Millisecond << (e.Attempts - 1)
			if delay > time.Second {
				delay = time.Second
			}
			e.State, e.At = Retrying, now.Add(delay)
		default:
			e.State, e.Reason = Dead, reason
		}
		return *e, true
	}
	return Entry{}, false
}

// Entries is every committed entry, oldest first.
func (o *Outbox) Entries() []Entry {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]Entry(nil), o.entries...)
}

// Sink takes notifications, refusing the next n sends of a topic a plan
// names, and fallback sends of every other topic.
type Sink struct {
	mu       sync.Mutex
	plan     map[string]int
	fallback int
	taken    []Message
}

// Message is one notification: an entry's ID, topic and body.
type Message struct{ ID, Topic, Body string }

// NewSink is a sink that refuses the first fallback sends of each topic.
func NewSink(fallback int) *Sink { return &Sink{plan: map[string]int{}, fallback: fallback} }

// Refuse plans that the next n sends of topic are refused.
func (s *Sink) Refuse(topic string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plan[topic] = n
}

// Send takes m, or refuses it with a reason.
func (s *Sink) Send(m Message) (reason string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	topic := m.Topic
	left, planned := s.plan[topic]
	if !planned {
		left = s.fallback
	}
	if left > 0 {
		s.plan[topic] = left - 1
		return topic + " is down", false
	}
	s.plan[topic] = 0
	s.taken = append(s.taken, m)
	return "", true
}

// Taken is every message the sink took, in the sequence it took them.
func (s *Sink) Taken() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.taken...)
}
