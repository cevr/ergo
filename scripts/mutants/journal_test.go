package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJournalTwoRunsDoNotCollide checks that concurrent runs on different
// roots never share or remove each other's journal, concurrent runs on the
// same root and key are refused by an exclusive lock, and a completed run
// whose journal file was already removed closes without error.
func TestJournalTwoRunsDoNotCollide(t *testing.T) {
	t.Run("different roots do not share a journal", func(t *testing.T) {
		jdir := t.TempDir()
		rootA := t.TempDir()
		rootB := t.TempDir()
		const sharedKey = "0123456789abcdef"

		eA := &engine{cfg: Config{Root: rootA, JournalDir: jdir}, key: sharedKey}
		eB := &engine{cfg: Config{Root: rootB, JournalDir: jdir}, key: sharedKey}

		openedA := make(chan struct{})
		openedB := make(chan struct{})
		closedA := make(chan struct{})
		errCh := make(chan error, 2)

		go func() {
			jr, err := eA.openJournal()
			close(openedA)
			if err != nil {
				close(closedA)
				errCh <- fmt.Errorf("run A open: %w", err)
				return
			}
			<-openedB
			if err := jr.add(journalEntry{Result: &Result{
				Ledger: filepath.Join(rootA, "testdata", "mutants.json"),
				Name:   "m-a",
				Status: Killed,
			}}); err != nil {
				close(closedA)
				errCh <- fmt.Errorf("run A add: %w", err)
				return
			}
			err = jr.close(true)
			close(closedA)
			if err != nil {
				errCh <- fmt.Errorf("run A close: %w", err)
				return
			}
			errCh <- nil
		}()

		go func() {
			jr, err := eB.openJournal()
			close(openedB)
			if err != nil {
				errCh <- fmt.Errorf("run B open: %w", err)
				return
			}
			<-openedA
			if err := jr.add(journalEntry{Result: &Result{
				Ledger: filepath.Join(rootB, "testdata", "mutants.json"),
				Name:   "m-b",
				Status: Killed,
			}}); err != nil {
				errCh <- fmt.Errorf("run B add: %w", err)
				return
			}
			<-closedA
			if err := jr.close(true); err != nil {
				errCh <- fmt.Errorf("run B close: %w", err)
				return
			}
			errCh <- nil
		}()

		for range 2 {
			if err := <-errCh; err != nil {
				t.Error(err)
			}
		}
		if entries, err := os.ReadDir(jdir); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty journal dir after both complete, got %v (err=%v)", entries, err)
		}
	})

	t.Run("same root and key refuses second concurrent run", func(t *testing.T) {
		jdir := t.TempDir()
		root := t.TempDir()
		const sharedKey = "fedcba9876543210"

		e1 := &engine{cfg: Config{Root: root, JournalDir: jdir}, key: sharedKey}
		e2 := &engine{cfg: Config{Root: root, JournalDir: jdir}, key: sharedKey}

		locked := make(chan struct{})
		checkedSecond := make(chan struct{})
		err1Ch := make(chan error, 1)
		err2Ch := make(chan error, 1)

		go func() {
			jr, err := e1.openJournal()
			close(locked)
			if err != nil {
				err1Ch <- fmt.Errorf("run 1 open: %w", err)
				return
			}
			<-checkedSecond
			if err := jr.add(journalEntry{Result: &Result{
				Ledger: filepath.Join(root, "testdata", "mutants.json"),
				Name:   "m-1",
				Status: Killed,
			}}); err != nil {
				_ = jr.close(false)
				err1Ch <- fmt.Errorf("run 1 add: %w", err)
				return
			}
			err1Ch <- jr.close(true)
		}()

		go func() {
			<-locked
			jr2, err := e2.openJournal()
			if err == nil {
				_ = jr2.close(false)
			}
			close(checkedSecond)
			err2Ch <- err
		}()

		if err := <-err1Ch; err != nil {
			t.Fatalf("run 1 failed: %v", err)
		}
		err2 := <-err2Ch
		if err2 == nil {
			t.Fatalf("expected second concurrent run on same root and key to be refused, got nil")
		}
		want := fmt.Sprintf("another run is judging these rows: pid %d", os.Getpid())
		if !strings.Contains(err2.Error(), want) {
			t.Fatalf("second run error = %q, want substring %q", err2.Error(), want)
		}
		// Once the first run has completed, a new run can open and close cleanly.
		jr3, err := e2.openJournal()
		if err != nil {
			t.Fatalf("run after lock release failed: %v", err)
		}
		if err := jr3.close(true); err != nil {
			t.Fatalf("close after lock release failed: %v", err)
		}
		if entries, err := os.ReadDir(jdir); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty journal dir, got %v (err=%v)", entries, err)
		}
	})

	t.Run("complete close ignores missing journal file", func(t *testing.T) {
		jdir := t.TempDir()
		root := t.TempDir()
		e := &engine{cfg: Config{Root: root, JournalDir: jdir}, key: "abcdef0123456789"}

		jr, err := e.openJournal()
		if err != nil {
			t.Fatalf("openJournal: %v", err)
		}
		if err := jr.add(journalEntry{Result: &Result{
			Ledger: filepath.Join(root, "testdata", "mutants.json"),
			Name:   "m-1",
			Status: Killed,
		}}); err != nil {
			t.Fatalf("add: %v", err)
		}
		if err := os.Remove(jr.path); err != nil {
			t.Fatalf("remove journal: %v", err)
		}
		if err := jr.close(true); err != nil {
			t.Fatalf("close(true) after external remove = %v, want nil", err)
		}
		if entries, err := os.ReadDir(jdir); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty journal dir, got %v (err=%v)", entries, err)
		}
	})

	t.Run("interrupted run resumes and releases lock", func(t *testing.T) {
		jdir := t.TempDir()
		root := t.TempDir()
		ledger := filepath.Join(root, "testdata", "mutants.json")
		e1 := &engine{cfg: Config{Root: root, JournalDir: jdir}, key: "1122334455667788"}
		e2 := &engine{cfg: Config{Root: root, JournalDir: jdir}, key: "1122334455667788"}

		jr1, err := e1.openJournal()
		if err != nil {
			t.Fatalf("first openJournal: %v", err)
		}
		if err := jr1.add(journalEntry{Result: &Result{
			Ledger: ledger,
			Name:   "m-1",
			Status: Killed,
		}}); err != nil {
			t.Fatalf("first add: %v", err)
		}
		if err := jr1.close(false); err != nil {
			t.Fatalf("first close(false): %v", err)
		}

		jr2, err := e2.openJournal()
		if err != nil {
			t.Fatalf("second openJournal: %v", err)
		}
		if got, ok := jr2.results[resultKey(ledger, "m-1")]; !ok || got.Status != Killed {
			t.Fatalf("resumed verdict = (%+v, %v), want Killed", got, ok)
		}
		if err := jr2.close(true); err != nil {
			t.Fatalf("second close(true): %v", err)
		}
		if entries, err := os.ReadDir(jdir); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty journal dir, got %v (err=%v)", entries, err)
		}
	})
}
