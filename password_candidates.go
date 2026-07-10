package main

import (
	"bufio"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Auto password trying: before falling back to an interactive prompt, try
// (in order) the caption password candidate, tokens pulled from the archive
// filename itself (stealer packs are often locked with the channel/pack name
// baked into the filename), and an optional operator-supplied wordlist.

var (
	wordlistOnce  sync.Once
	wordlistCache []string
)

func loadPasswordWordlist() []string {
	wordlistOnce.Do(func() {
		path := strings.TrimSpace(os.Getenv("PASSWORD_WORDLIST"))
		if path == "" {
			return
		}
		f, err := os.Open(path)
		if err != nil {
			log.Printf("password wordlist: %v", err)
			return
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 4096), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			wordlistCache = append(wordlistCache, line)
		}
	})
	return wordlistCache
}

var archiveTokenRe = regexp.MustCompile(`[A-Za-z0-9]{3,}`)

// archiveNameCandidates derives password guesses from the archive filename
// stem, e.g. "@UP_DAISY...5913_ON_CHANNEL.rar" -> whole stem + each token.
func archiveNameCandidates(name string) []string {
	base := filepath.Base(name)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.TrimPrefix(base, "@")
	if base == "" {
		return nil
	}
	var out []string
	seen := map[string]struct{}{}
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	add(base)
	for _, t := range archiveTokenRe.FindAllString(base, -1) {
		add(t)
	}
	return out
}

// passwordCandidates builds the ordered, deduped auto-try list for a
// session: caption candidate first (most likely to be correct), then
// filename-derived tokens, then the operator wordlist.
func passwordCandidates(s *Session) []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	add(s.CaptionPassword)
	for _, c := range archiveNameCandidates(s.ArchiveName) {
		add(c)
	}
	for _, w := range loadPasswordWordlist() {
		add(w)
	}
	return out
}

// tryAutoPasswords attempts each candidate in order against the archive,
// recording every attempt on s.TriedPasswords. Returns the extraction error
// from the LAST attempt (or ErrPasswordRequired if the candidate list was
// empty) so the caller's existing error handling keeps working unchanged.
func tryAutoPasswords(s *Session) error {
	candidates := passwordCandidates(s)
	if len(candidates) == 0 {
		return ErrPasswordRequired
	}
	var lastErr error = ErrPasswordRequired
	for _, cand := range candidates {
		s.mu.Lock()
		s.Password = cand
		s.TriedPasswords = append(s.TriedPasswords, cand)
		s.mu.Unlock()
		err := runArchiveExtraction(s)
		if err == nil {
			return nil
		}
		lastErr = err
		if !errors.Is(err, ErrBadPassword) && !errors.Is(err, ErrPasswordRequired) {
			// A different failure (corrupt archive, disk error, …) — stop
			// guessing, let the caller surface the real problem.
			return err
		}
	}
	s.mu.Lock()
	s.Password = ""
	s.mu.Unlock()
	return lastErr
}

// passwordsTriedText renders the /passwords summary for the active session.
// Snapshots s.TriedPasswords under lock so it doesn't race with an
// in-flight tryAutoPasswords / handlePasswordReply append.
func passwordsTriedText(s *Session) string {
	if s == nil {
		return "no password candidates tried yet this session"
	}
	s.mu.Lock()
	tried := append([]string(nil), s.TriedPasswords...)
	s.mu.Unlock()
	if len(tried) == 0 {
		return "no password candidates tried yet this session"
	}
	var b strings.Builder
	b.WriteString("🔑 *password candidates tried*\n")
	for _, p := range tried {
		b.WriteString("• `" + escapeMd(truncate(p, 40)) + "`\n")
	}
	return b.String()
}
