package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/amarnathcjd/gogram/telegram"
)

// PresetEntry is a saved domain set plus an optional cookie-name allowlist —
// giving user presets the same filtering power as builtin packs.
type PresetEntry struct {
	Domains     []string
	CookieNames []string
}

// PresetStore holds per-user named presets.
//
// Persistence: in-memory by default (this bot often runs on ephemeral
// GitHub Actions runners that lose their disk when the job ends, so durable
// storage would be wasted effort there). Set PRESETS_PATH to a writable file
// on a VPS/long-lived host to persist presets across restarts — every
// mutation is flushed to disk immediately (atomic write via temp+rename).
type PresetStore struct {
	mu sync.Mutex
	// userID -> presetName -> entry
	data map[int64]map[string]PresetEntry
}

var presets = &PresetStore{data: map[int64]map[string]PresetEntry{}}

var presetsPathOnce sync.Once
var presetsPathCache string

func presetsPath() string {
	presetsPathOnce.Do(func() {
		presetsPathCache = strings.TrimSpace(os.Getenv("PRESETS_PATH"))
	})
	return presetsPathCache
}

type presetFileEntry struct {
	Domains     []string `json:"domains"`
	CookieNames []string `json:"cookie_names,omitempty"`
}

// loadPresetsFromDisk populates the store from PRESETS_PATH at startup.
// Missing file is a no-op (fresh install); a malformed file logs and skips.
func loadPresetsFromDisk() {
	path := presetsPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("presets: read %s: %v", path, err)
		}
		return
	}
	var in map[string]map[string]presetFileEntry
	if err := json.Unmarshal(data, &in); err != nil {
		log.Printf("presets: parse %s: %v", path, err)
		return
	}
	presets.mu.Lock()
	defer presets.mu.Unlock()
	for uidStr, byName := range in {
		uid, err := strconv.ParseInt(uidStr, 10, 64)
		if err != nil {
			continue
		}
		user := map[string]PresetEntry{}
		for name, e := range byName {
			user[name] = PresetEntry{Domains: e.Domains, CookieNames: e.CookieNames}
		}
		presets.data[uid] = user
	}
	log.Printf("presets: loaded from %s", path)
}

// persistLocked writes the full store to PRESETS_PATH. Caller must hold p.mu.
func (p *PresetStore) persistLocked() {
	path := presetsPath()
	if path == "" {
		return
	}
	out := map[string]map[string]presetFileEntry{}
	for uid, byName := range p.data {
		user := map[string]presetFileEntry{}
		for name, e := range byName {
			user[name] = presetFileEntry{Domains: e.Domains, CookieNames: e.CookieNames}
		}
		out[strconv.FormatInt(uid, 10)] = user
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		log.Printf("presets: marshal: %v", err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		log.Printf("presets: write %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("presets: rename %s: %v", path, err)
	}
}

// Save stores a domain-only preset (no cookie-name filter). Domains are
// lowercased, whitespace-split, and deduped. Returns the normalized domains.
func (p *PresetStore) Save(userID int64, name string, domains []string) ([]string, error) {
	clean, _, err := p.SaveWithNames(userID, name, domains, nil)
	return clean, err
}

// SaveWithNames stores a preset with domains AND a cookie-name allowlist —
// parity with builtin packs (e.g. only steamLoginSecure for steam.com).
// An empty name or empty domain list is rejected.
func (p *PresetStore) SaveWithNames(userID int64, name string, domains, names []string) ([]string, []string, error) {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return nil, nil, fmt.Errorf("preset needs a name")
	}
	cleanDomains := normalizeDomains(domains)
	if len(cleanDomains) == 0 {
		return nil, nil, fmt.Errorf("preset needs at least one domain")
	}
	cleanNames := normalizeCookieNames(names)
	p.mu.Lock()
	defer p.mu.Unlock()
	user := p.data[userID]
	if user == nil {
		user = map[string]PresetEntry{}
		p.data[userID] = user
	}
	user[name] = PresetEntry{Domains: cleanDomains, CookieNames: cleanNames}
	p.persistLocked()
	return cleanDomains, cleanNames, nil
}

// Get returns the domains for a user's preset, or nil if not found.
func (p *PresetStore) Get(userID int64, name string) []string {
	e, ok := p.GetEntry(userID, name)
	if !ok {
		return nil
	}
	return e.Domains
}

// GetEntry returns the full preset (domains + cookie names).
func (p *PresetStore) GetEntry(userID int64, name string) (PresetEntry, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.data[userID][name]
	return e, ok
}

// List returns the user's preset names, sorted alphabetically.
func (p *PresetStore) List(userID int64) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	user := p.data[userID]
	if user == nil {
		return nil
	}
	out := make([]string, 0, len(user))
	for k := range user {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Delete removes a preset. Returns false if it didn't exist.
func (p *PresetStore) Delete(userID int64, name string) bool {
	name = strings.TrimSpace(strings.ToLower(name))
	p.mu.Lock()
	defer p.mu.Unlock()
	user := p.data[userID]
	if user == nil {
		return false
	}
	if _, ok := user[name]; !ok {
		return false
	}
	delete(user, name)
	p.persistLocked()
	return true
}

// normalizeDomains lowercases, splits on whitespace/commas/semicolons, trims,
// drops empties, and dedupes while preserving first-seen order.
func normalizeDomains(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, raw := range in {
		for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
		}) {
			d := strings.ToLower(strings.TrimSpace(field))
			if d == "" {
				continue
			}
			if _, ok := seen[d]; ok {
				continue
			}
			seen[d] = struct{}{}
			out = append(out, d)
		}
	}
	return out
}

// normalizeCookieNames splits/trims/dedupes (case-insensitively) while
// preserving the original case of each name — matching stays
// case-insensitive at lookup time via cookieNameMatches.
func normalizeCookieNames(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, raw := range in {
		for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
		}) {
			f := strings.TrimSpace(field)
			if f == "" {
				continue
			}
			key := strings.ToLower(f)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, f)
		}
	}
	return out
}

// --- Bot command/reply/callback handlers ---

// parsePresetArgs splits a "/preset ..." argument string into subcommand + rest.
func parsePresetArgs(text string) (sub string, rest string) {
	rest = strings.TrimSpace(text)
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		return strings.ToLower(rest[:i]), strings.TrimSpace(rest[i+1:])
	}
	return strings.ToLower(rest), ""
}

// parsePresetSaveArgs splits "NAME dom1 dom2 … [--names n1,n2]" into its
// parts. Everything after --names/-n is treated as cookie names (comma or
// space separated), everything before (excluding the name) is domains.
func parsePresetSaveArgs(rest string) (name string, domains, names []string) {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, nil
	}
	name = fields[0]
	rem := fields[1:]
	for i := 0; i < len(rem); i++ {
		f := rem[i]
		if strings.EqualFold(f, "--names") || strings.EqualFold(f, "-n") {
			for _, n := range rem[i+1:] {
				names = append(names, splitCSV(n)...)
			}
			break
		}
		domains = append(domains, f)
	}
	return
}

// handlePresetCommand handles /preset, /preset save NAME domains [--names n1,n2], /preset delete NAME.
func handlePresetCommand(bot *Bot, m *telegram.NewMessage) {
	raw := strings.TrimSpace(strings.TrimPrefix(m.Text(), m.GetCommand()))
	sub, rest := parsePresetArgs(raw)
	userID := m.SenderID()

	switch sub {
	case "", "list", "show":
		showPresetMenuReply(bot, m, userID)
	case "save":
		if rest == "" {
			reply(bot, m, "usage: `/preset save NAME domain1 domain2 … [--names cookie1,cookie2]`")
			return
		}
		name, domains, names := parsePresetSaveArgs(rest)
		if name == "" || len(domains) == 0 {
			reply(bot, m, "usage: `/preset save NAME domain1 domain2 … [--names cookie1,cookie2]`")
			return
		}
		cleanDomains, cleanNames, err := presets.SaveWithNames(userID, name, domains, names)
		if err != nil {
			reply(bot, m, friendlyError(err))
			return
		}
		reply(bot, m, presetSavedText(name, cleanDomains, cleanNames))
	case "delete", "remove", "del":
		if rest == "" {
			reply(bot, m, "usage: `/preset delete NAME`")
			return
		}
		name := strings.ToLower(rest)
		if presets.Delete(userID, name) {
			reply(bot, m, "🗑 preset `*"+escapeMd(name)+"*` deleted")
		} else {
			reply(bot, m, "no preset named `*"+escapeMd(name)+"*`")
		}
	default:
		reply(bot, m, "subcommands: `save`, `delete`, `list`\ne.g. `/preset save gaming steam epicgames riot --names steamLoginSecure,tdid`")
	}
}

func presetSavedText(name string, domains, names []string) string {
	msg := fmt.Sprintf("✅ preset `*%s*` saved with `%d` domain(s)", escapeMd(strings.ToLower(name)), len(domains))
	if len(names) > 0 {
		msg += fmt.Sprintf(" · `%d` cookie name(s)", len(names))
	}
	return msg
}

// showPresetMenuReply renders the preset list as an inline-keyboard menu, sent
// as a reply to the user's /preset command. Used outside a session.
func showPresetMenuReply(bot *Bot, m *telegram.NewMessage, userID int64) {
	names := presets.List(userID)
	var b strings.Builder
	b.WriteString("⭐ *presets*\n")
	if len(names) == 0 {
		b.WriteString("\nno saved presets yet\nsave one: `/preset save gaming steam epicgames`")
	} else {
		b.WriteString(fmt.Sprintf("\n`%d` preset(s):\n", len(names)))
		for _, n := range names {
			e, _ := presets.GetEntry(userID, n)
			b.WriteString(fmt.Sprintf("• *%s* — `%d` domain(s)", escapeMd(n), len(e.Domains)))
			if len(e.CookieNames) > 0 {
				b.WriteString(fmt.Sprintf(" · `%d` cookie name(s)", len(e.CookieNames)))
			}
			b.WriteString("\n")
		}
		b.WriteString("\ntap a preset during domain selection to apply it")
	}
	reply(bot, m, b.String())
}

// showPresetMenuSession renders the preset picker as an inline keyboard tied to
// the session — shown when the user taps "⭐ presets" on the domain selector.
func showPresetMenuSession(bot *Bot, s *Session) {
	names := presets.List(s.UserID)
	var b strings.Builder
	b.WriteString("⭐ *presets*\n")
	if len(names) == 0 {
		b.WriteString("\nno saved presets\nsave one with `/preset save NAME domains… [--names n1,n2]`")
	} else {
		b.WriteString(fmt.Sprintf("\n`%d` preset(s) — tap to apply:\n", len(names)))
		for _, n := range names {
			e, _ := presets.GetEntry(s.UserID, n)
			b.WriteString(fmt.Sprintf("• *%s* — `%d` domain(s)", escapeMd(n), len(e.Domains)))
			if len(e.CookieNames) > 0 {
				b.WriteString(fmt.Sprintf(" · `%d` cookie name(s)", len(e.CookieNames)))
			}
			b.WriteString("\n")
		}
	}

	var rows [][]telegram.KeyboardButton
	for _, n := range names {
		rows = append(rows, []telegram.KeyboardButton{
			cbBtn(fmt.Sprintf("⭐ %s", truncate(n, 22)), "pa:"+s.ID+":"+n),
			cbBtn("🗑", "pd:"+s.ID+":"+n),
		})
	}
	rows = append(rows, []telegram.KeyboardButton{
		cbBtn("💾 save current", "ps:"+s.ID),
		cbBtn("➕ new from text", "pc:"+s.ID),
	})
	rows = append(rows, []telegram.KeyboardButton{
		cbBtn("◀️ back", "pb:"+s.ID),
	})

	if s.SelectorMsgID != 0 {
		bot.EditTextWithKeyboard(s.ChatID, s.SelectorMsgID, b.String(), inlineKeyboard(rows...))
	} else {
		sent, _ := bot.SendTextWithKeyboard(s.ChatID, b.String(), inlineKeyboard(rows...))
		s.mu.Lock()
		s.SelectorMsgID = int(sent.ID)
		s.mu.Unlock()
	}
}

// handlePresetSaveNameReply: user typed a name during "save current selection"
// flow from the selector's presets button.
func handlePresetSaveNameReply(bot *Bot, m *telegram.NewMessage, s *Session) {
	name := strings.TrimSpace(m.Text())
	bot.DeleteMessage(m.ChatID(), int(m.ID))
	if name == "" {
		bot.SendText(s.ChatID, "preset save cancelled")
		restoreSelector(bot, s)
		return
	}
	doms := collectSelectedDomains(s)
	if len(doms) == 0 {
		bot.SendText(s.ChatID, "no domains selected — select some first, then save a preset")
		restoreSelector(bot, s)
		return
	}
	clean, _, err := presets.SaveWithNames(s.UserID, name, doms, nil)
	if err != nil {
		bot.SendText(s.ChatID, friendlyError(err))
		restoreSelector(bot, s)
		return
	}
	bot.SendText(s.ChatID, presetSavedText(name, clean, nil))
	restoreSelector(bot, s)
}

// handlePresetCreateReply: user typed "name domains… [--names n1,n2]" during
// the "new from text" flow.
func handlePresetCreateReply(bot *Bot, m *telegram.NewMessage, s *Session) {
	text := strings.TrimSpace(m.Text())
	bot.DeleteMessage(m.ChatID(), int(m.ID))
	name, domains, names := parsePresetSaveArgs(text)
	if name == "" || len(domains) == 0 {
		bot.SendText(s.ChatID, "usage: `NAME domain1 domain2 … [--names n1,n2]`")
		restoreSelector(bot, s)
		return
	}
	cleanDomains, cleanNames, err := presets.SaveWithNames(s.UserID, name, domains, names)
	if err != nil {
		bot.SendText(s.ChatID, friendlyError(err))
		restoreSelector(bot, s)
		return
	}
	bot.SendText(s.ChatID, presetSavedText(name, cleanDomains, cleanNames))
	restoreSelector(bot, s)
}

// restoreSelector puts the session back into selecting state and redraws the
// keyboard — used after a preset flow that didn't consume the session.
func restoreSelector(bot *Bot, s *Session) {
	s.mu.Lock()
	s.State = StateSelecting
	s.mu.Unlock()
	redrawSelector(bot, s)
}

// collectSelectedDomains returns the currently-selected exact domains plus
// custom substrings, all lowercased — the snapshot to save as a preset.
func collectSelectedDomains(s *Session) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for d, sel := range s.Selected {
		if sel {
			out = append(out, d)
		}
	}
	out = append(out, s.CustomDomains...)
	return out
}

// applyPreset applies a saved preset to the session. Presets with a
// cookie-name allowlist pack immediately (same path as builtin packs);
// domain-only presets merge into CustomDomains so they can be combined with
// further picks before packing.
func applyPreset(bot *Bot, s *Session, name string) {
	entry, ok := presets.GetEntry(s.UserID, name)
	if !ok || len(entry.Domains) == 0 {
		bot.SendText(s.ChatID, "preset `*"+escapeMd(name)+"*` is empty or missing")
		return
	}
	if len(entry.CookieNames) > 0 {
		applyUserPresetWithNames(bot, s, name, entry)
		return
	}
	s.mu.Lock()
	for _, d := range entry.Domains {
		dup := false
		for _, ex := range s.CustomDomains {
			if ex == d {
				dup = true
				break
			}
		}
		if !dup {
			s.CustomDomains = append(s.CustomDomains, d)
		}
	}
	s.mu.Unlock()
	generateAndSend(bot, s)
}

// applyUserPresetWithNames packs a single combined zip filtered by the
// preset's domains AND cookie-name allowlist — mirrors applyBuiltinPreset
// but sourced from a user-saved preset instead of a BuiltinPreset.
func applyUserPresetWithNames(bot *Bot, s *Session, name string, entry PresetEntry) {
	s.mu.Lock()
	selected := map[string]bool{}
	for _, d := range s.DomainList {
		for _, pd := range entry.Domains {
			if domainMatchesTarget(d, pd) {
				selected[d] = true
				break
			}
		}
	}
	spoolPath := s.SpoolPath
	jobDir := s.JobDir
	archName := s.ArchiveName
	s.mu.Unlock()

	if len(selected) == 0 {
		bot.SendText(s.ChatID, fmt.Sprintf(
			"🤷 preset *%s* found no matching domains in this archive", escapeMd(name)))
		return
	}
	if spoolPath == "" {
		bot.SendText(s.ChatID, "spool missing — session expired")
		return
	}

	packMsg, _ := bot.SendHTML(s.ChatID, statusPacking(name, 0, 1))

	zipPath := filepath.Join(jobDir, safeFilename(name)+".zip")
	written, rows, err := streamFilterToZipNamed(spoolPath, zipPath, selected, nil, entry.CookieNames)
	if err != nil {
		editStatus(bot, sentFrom(packMsg), friendlyError(err))
		return
	}
	if rows == 0 {
		os.Remove(zipPath)
		editStatus(bot, sentFrom(packMsg), fmt.Sprintf(
			"🤷 preset *%s* — domains present but no matching cookie names", escapeMd(name)))
		return
	}
	zipStat, _ := os.Stat(zipPath)
	zipSize := int64(0)
	if zipStat != nil {
		zipSize = zipStat.Size()
	}
	caption := fmt.Sprintf("⭐ *%s*\n📊 `%s` cookies · `%d` victim(s) · `%s`\n📦 `%s`",
		escapeMd(name), commafy(rows), written, formatBytes(zipSize), escapeMd(archName))
	if err := bot.SendDocument(s.ChatID, zipPath, caption); err != nil {
		editStatus(bot, sentFrom(packMsg), friendlyError(err))
		return
	}
	os.Remove(zipPath)
	editStatus(bot, sentFrom(packMsg), fmt.Sprintf(
		"✅ *%s* done — `%s` cookies · `%d` victims", escapeMd(name), commafy(rows), written))
	if s.SelectorMsgID != 0 {
		bot.DeleteMessage(s.ChatID, s.SelectorMsgID)
	}
	cleanupSession(s)
}
