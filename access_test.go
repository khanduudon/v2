package main

import (
	"sync"
	"testing"
)

func resetAccessForTest() {
	accessOnce = sync.Once{}
	allowedIDs = nil
	adminIDs = nil
}

func TestIsAllowedUser_UnrestrictedByDefault(t *testing.T) {
	t.Setenv("ALLOWED_USER_IDS", "")
	t.Setenv("ADMIN_USER_IDS", "")
	resetAccessForTest()
	if !isAllowedUser(999) {
		t.Error("with no ALLOWED_USER_IDS set, every user should be allowed")
	}
}

func TestIsAllowedUser_Restricted(t *testing.T) {
	t.Setenv("ALLOWED_USER_IDS", "111, 222")
	t.Setenv("ADMIN_USER_IDS", "")
	resetAccessForTest()
	if !isAllowedUser(111) {
		t.Error("111 should be allowed")
	}
	if isAllowedUser(333) {
		t.Error("333 should NOT be allowed")
	}
}

func TestIsAllowedUser_AdminsImplicitlyAllowed(t *testing.T) {
	t.Setenv("ALLOWED_USER_IDS", "111")
	t.Setenv("ADMIN_USER_IDS", "555")
	resetAccessForTest()
	if !isAllowedUser(555) {
		t.Error("admin should be implicitly allowed even if not in ALLOWED_USER_IDS")
	}
	if !isAdminUser(555) {
		t.Error("555 should be recognized as admin")
	}
	if isAdminUser(111) {
		t.Error("111 is allowed but not an admin")
	}
}

func TestParseIDList(t *testing.T) {
	got := parseIDList("1,2; 3\t4\nnotanumber 5")
	if len(got) != 5 {
		t.Fatalf("got %v, want 5 valid IDs (garbage token skipped)", got)
	}
	for _, id := range []int64{1, 2, 3, 4, 5} {
		if _, ok := got[id]; !ok {
			t.Errorf("missing id %d", id)
		}
	}
}

func TestParseIDList_Empty(t *testing.T) {
	if got := parseIDList(""); got != nil {
		t.Errorf("empty string should yield nil, got %v", got)
	}
}
