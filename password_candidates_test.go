package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestArchiveNameCandidates(t *testing.T) {
	got := archiveNameCandidates("@UP_DAISY0919_5913_ON_CHANNEL.rar")
	if len(got) == 0 {
		t.Fatal("expected at least one candidate")
	}
	found := map[string]bool{}
	for _, c := range got {
		found[c] = true
	}
	if !found["UP_DAISY0919_5913_ON_CHANNEL"] {
		t.Errorf("expected full stem as first candidate, got %v", got)
	}
	if !found["DAISY0919"] && !found["ON"] {
		t.Errorf("expected some tokenized candidate, got %v", got)
	}
}

func TestArchiveNameCandidates_Empty(t *testing.T) {
	if got := archiveNameCandidates(""); got != nil {
		t.Errorf("empty name should yield no candidates, got %v", got)
	}
}

func TestPasswordCandidates_OrderAndDedupe(t *testing.T) {
	s := &Session{ArchiveName: "logs.rar", CaptionPassword: "hunter2"}
	got := passwordCandidates(s)
	if len(got) == 0 || got[0] != "hunter2" {
		t.Fatalf("caption password should be first candidate, got %v", got)
	}
	// Same value shouldn't appear twice even if the filename echoes it.
	s2 := &Session{ArchiveName: "hunter2.rar", CaptionPassword: "hunter2"}
	got2 := passwordCandidates(s2)
	count := 0
	for _, c := range got2 {
		if c == "hunter2" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected dedupe, got %d occurrences in %v", count, got2)
	}
}

func TestLoadPasswordWordlist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wordlist.txt")
	content := "# comment\nhunter2\n\nletmein\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PASSWORD_WORDLIST", path)
	wordlistOnce = sync.Once{}
	wordlistCache = nil
	t.Cleanup(func() {
		wordlistOnce = sync.Once{}
		wordlistCache = nil
	})

	got := loadPasswordWordlist()
	if len(got) != 2 || got[0] != "hunter2" || got[1] != "letmein" {
		t.Fatalf("got %v, want [hunter2 letmein]", got)
	}
}

func TestPasswordsTriedText(t *testing.T) {
	if got := passwordsTriedText(nil); got == "" {
		t.Error("nil session should return a non-empty message")
	}
	s := &Session{TriedPasswords: []string{"a", "b"}}
	got := passwordsTriedText(s)
	if got == "" {
		t.Error("expected non-empty text for session with tried passwords")
	}
}

// Race: /passwords readers and auto-try writers hit s.TriedPasswords from
// different goroutines. Must be safe under -race.
func TestPasswordsTriedText_ConcurrentSafe(t *testing.T) {
	s := &Session{}
	var wg sync.WaitGroup
	stop := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			s.mu.Lock()
			s.TriedPasswords = append(s.TriedPasswords, "p")
			s.mu.Unlock()
			if i > 5000 {
				return
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5000; i++ {
			_ = passwordsTriedText(s)
		}
	}()

	wg.Wait()
	close(stop)
}
