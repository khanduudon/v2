package main

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

// Access control is opt-in: if ALLOWED_USER_IDS is unset/empty, every user
// is allowed (back-compat with existing deployments). Once set, only listed
// IDs (+ admins) get through. ADMIN_USER_IDS additionally unlocks /stats.
var (
	accessOnce sync.Once
	allowedIDs map[int64]struct{}
	adminIDs   map[int64]struct{}
)

func loadAccessLists() {
	accessOnce.Do(func() {
		allowedIDs = parseIDList(os.Getenv("ALLOWED_USER_IDS"))
		adminIDs = parseIDList(os.Getenv("ADMIN_USER_IDS"))
		// Admins are implicitly allowed even if omitted from ALLOWED_USER_IDS.
		for id := range adminIDs {
			if allowedIDs != nil {
				allowedIDs[id] = struct{}{}
			}
		}
	})
}

func parseIDList(raw string) map[int64]struct{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := map[int64]struct{}{}
	for _, f := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	}) {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		id, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			continue
		}
		out[id] = struct{}{}
	}
	return out
}

// isAllowedUser reports whether userID may use the bot. Unrestricted
// (allowedIDs == nil) when ALLOWED_USER_IDS was never set.
func isAllowedUser(userID int64) bool {
	loadAccessLists()
	if allowedIDs == nil {
		return true
	}
	_, ok := allowedIDs[userID]
	return ok
}

func isAdminUser(userID int64) bool {
	loadAccessLists()
	if adminIDs == nil {
		return false
	}
	_, ok := adminIDs[userID]
	return ok
}

// statsText renders a quick operational snapshot for /stats (admin-only).
func statsText() string {
	active := 0
	sessions.Range(func(_, _ any) bool {
		active++
		return true
	})
	return strings.Join([]string{
		"📊 *stats*",
		"active sessions: `" + strconv.Itoa(active) + "`",
		"extract queue (waiting): `" + strconv.Itoa(extractQueue.queueLen()) + "`",
	}, "\n")
}
