package main

import (
	"os"
	"sync"
	"testing"
)

func TestPresetStore_SaveAndGet(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}

	got, err := p.Save(1, "gaming", []string{"steam", "epicgames", "riot"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Errorf("Save returned %d domains, want 3", len(got))
	}

	doms := p.Get(1, "gaming")
	if len(doms) != 3 {
		t.Fatalf("Get: %d domains, want 3", len(doms))
	}
	// Lookup is case-insensitive on name.
	if d := p.Get(1, "GAMING"); d == nil {
		t.Error("case-insensitive name lookup failed")
	}
	// Lookup by name is lowercased internally.
	if d := p.Get(1, "Gaming"); len(d) != 3 {
		t.Error("mixed-case name lookup failed")
	}
}

func TestPresetStore_SaveValidation(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}

	if _, err := p.Save(1, "", []string{"x.com"}); err == nil {
		t.Error("empty name should error")
	}
	if _, err := p.Save(1, "x", nil); err == nil {
		t.Error("empty domains should error")
	}
	if _, err := p.Save(1, "x", []string{"  "}); err == nil {
		t.Error("whitespace-only domains should error")
	}
}

func TestPresetStore_List(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}
	p.Save(1, "zebra", []string{"a.com"})
	p.Save(1, "alpha", []string{"b.com"})
	p.Save(1, "mango", []string{"c.com"})

	got := p.List(1)
	if len(got) != 3 {
		t.Fatalf("List: %d, want 3", len(got))
	}
	// Must be sorted.
	want := []string{"alpha", "mango", "zebra"}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("List[%d] = %q, want %q (not sorted?)", i, got[i], w)
		}
	}

	// Empty for unknown user.
	if l := p.List(999); l != nil && len(l) != 0 {
		t.Errorf("unknown user List should be empty, got %v", l)
	}
}

func TestPresetStore_Delete(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}
	p.Save(1, "x", []string{"a.com"})

	if !p.Delete(1, "x") {
		t.Error("Delete existing should return true")
	}
	if p.Get(1, "x") != nil {
		t.Error("preset still present after delete")
	}
	if p.Delete(1, "x") {
		t.Error("Delete twice should return false")
	}
	// Case-insensitive.
	p.Save(1, "y", []string{"b.com"})
	if !p.Delete(1, "Y") {
		t.Error("Delete should be case-insensitive")
	}
}

func TestPresetStore_PerUserIsolation(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}
	p.Save(1, "shared-name", []string{"user1.com"})
	p.Save(2, "shared-name", []string{"user2.com"})

	if d := p.Get(1, "shared-name"); len(d) != 1 || d[0] != "user1.com" {
		t.Errorf("user 1 saw wrong data: %v", d)
	}
	if d := p.Get(2, "shared-name"); len(d) != 1 || d[0] != "user2.com" {
		t.Errorf("user 2 saw wrong data: %v", d)
	}
}

func TestNormalizeDomains(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"simple", []string{"Steam.com"}, []string{"steam.com"}},
		{"split on spaces", []string{"steam epicgames"}, []string{"steam", "epicgames"}},
		{"split on commas", []string{"steam,epicgames"}, []string{"steam", "epicgames"}},
		{"mixed delimiters", []string{"steam, epicgames; riot\nvalve"}, []string{"steam", "epicgames", "riot", "valve"}},
		{"dedupe", []string{"steam steam STEAM"}, []string{"steam"}},
		{"trim whitespace", []string{"  steam  "}, []string{"steam"}},
		{"drop empties", []string{"steam", "", "  ", "epic"}, []string{"steam", "epic"}},
		{"preserve first-seen order", []string{"zebra alpha mango"}, []string{"zebra", "alpha", "mango"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeDomains(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("len: got %v want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("[%d]: got %q want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestPresetStore_SaveWithNames(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}

	doms, names, err := p.SaveWithNames(1, "gaming", []string{"steam.com"}, []string{"steamLoginSecure", "sessionid"})
	if err != nil {
		t.Fatal(err)
	}
	if len(doms) != 1 || len(names) != 2 {
		t.Fatalf("got doms=%v names=%v", doms, names)
	}

	entry, ok := p.GetEntry(1, "gaming")
	if !ok {
		t.Fatal("entry not found")
	}
	if len(entry.CookieNames) != 2 {
		t.Errorf("CookieNames = %v, want 2 entries", entry.CookieNames)
	}
	// Get() still returns just domains for backward compat.
	if d := p.Get(1, "gaming"); len(d) != 1 {
		t.Errorf("Get() = %v, want 1 domain", d)
	}
}

func TestPresetStore_SaveWithoutNamesHasNilCookieNames(t *testing.T) {
	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}
	if _, err := p.Save(1, "plain", []string{"a.com"}); err != nil {
		t.Fatal(err)
	}
	entry, ok := p.GetEntry(1, "plain")
	if !ok {
		t.Fatal("entry not found")
	}
	if len(entry.CookieNames) != 0 {
		t.Errorf("CookieNames = %v, want empty", entry.CookieNames)
	}
}

func TestNormalizeCookieNames(t *testing.T) {
	got := normalizeCookieNames([]string{"steamLoginSecure, sessionid", "STEAMLOGINSECURE"})
	if len(got) != 2 {
		t.Fatalf("got %v, want 2 (case-insensitive dedupe)", got)
	}
	if got[0] != "steamLoginSecure" {
		t.Errorf("first-seen case should be preserved, got %q", got[0])
	}
}

func TestParsePresetSaveArgs(t *testing.T) {
	name, domains, names := parsePresetSaveArgs("gaming steam epicgames --names steamLoginSecure,tdid")
	if name != "gaming" {
		t.Errorf("name = %q, want gaming", name)
	}
	if len(domains) != 2 {
		t.Errorf("domains = %v, want 2", domains)
	}
	if len(names) != 2 {
		t.Errorf("names = %v, want 2", names)
	}

	name2, domains2, names2 := parsePresetSaveArgs("plain steam epicgames")
	if name2 != "plain" || len(domains2) != 2 || len(names2) != 0 {
		t.Errorf("no --names case: name=%q domains=%v names=%v", name2, domains2, names2)
	}
}

func TestPresetsPersistToDisk(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/presets.json"
	t.Setenv("PRESETS_PATH", path)
	presetsPathOnce = sync.Once{}
	presetsPathCache = ""
	t.Cleanup(func() {
		presetsPathOnce = sync.Once{}
		presetsPathCache = ""
	})

	p := &PresetStore{data: map[int64]map[string]PresetEntry{}}
	if _, _, err := p.SaveWithNames(42, "gaming", []string{"steam.com"}, []string{"steamLoginSecure"}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected persisted file: %v", err)
	}

	// Reload into a fresh global-like store via the disk loader.
	saved := presets
	presets = &PresetStore{data: map[int64]map[string]PresetEntry{}}
	defer func() { presets = saved }()
	loadPresetsFromDisk()

	entry, ok := presets.GetEntry(42, "gaming")
	if !ok {
		t.Fatal("preset not reloaded from disk")
	}
	if len(entry.Domains) != 1 || len(entry.CookieNames) != 1 {
		t.Errorf("reloaded entry = %+v", entry)
	}
}

func TestParsePresetArgs(t *testing.T) {
	cases := []struct {
		in       string
		sub, rst string
	}{
		{"", "", ""},
		{"save", "save", ""},
		{"save gaming", "save", "gaming"},
		{"SAVE gaming steam", "save", "gaming steam"},
		{"delete old", "delete", "old"},
	}
	for _, c := range cases {
		sub, rest := parsePresetArgs(c.in)
		if sub != c.sub || rest != c.rst {
			t.Errorf("parsePresetArgs(%q) = (%q,%q) want (%q,%q)", c.in, sub, rest, c.sub, c.rst)
		}
	}
}
