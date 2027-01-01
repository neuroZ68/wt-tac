package live8111

import (
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

const (
	// The feed often drops for 5 to 25 seconds in the middle of a match (busy game, spawn
	// screen), so only a longer absence counts as having left it.
	matchAwayLimit = 60 * time.Second
	// Kill-feed times only move forward within a match.
	matchClockSlackSec = 60
	// The same match shows its kill feed again right after a dropout. One that stays empty
	// this long belongs to a new match.
	emptyFeedLimit = 3 * time.Second
)

// MatchTracker tells a new match apart from the same match coming back after a dropout.
type MatchTracker struct {
	mapID      string
	clockSec   int
	sessionID  string
	awaySince  time.Time
	emptySince time.Time // set while the kill feed is still empty after an absence
}

// Observe returns true once for each new match, on the first poll that shows it.
// Mirror and team are ignored: their detection can flip for a moment within a match.
func (t *MatchTracker) Observe(st model.LiveState, now time.Time) bool {
	if !st.InMatch || st.DetectedID == "" || st.DetectedID == "live_wt" {
		if t.awaySince.IsZero() {
			t.awaySince = now
		}
		return false
	}

	sameSession := st.LogSessionID != "" && st.LogSessionID == t.sessionID
	longAway := !t.awaySince.IsZero() && now.Sub(t.awaySince) >= matchAwayLimit
	clockBack := st.HudClockSec > 0 && st.HudClockSec < t.clockSec-matchClockSlackSec
	if st.HudClockSec > 0 {
		t.emptySince = time.Time{}
	} else if !t.awaySince.IsZero() && t.clockSec > 0 {
		t.emptySince = now
	}
	emptyFeed := !t.emptySince.IsZero() && now.Sub(t.emptySince) >= emptyFeedLimit
	isNew := st.DetectedID != t.mapID || clockBack || emptyFeed || (longAway && !sameSession)

	t.awaySince = time.Time{}
	t.mapID = st.DetectedID
	if st.LogSessionID != "" {
		t.sessionID = st.LogSessionID
	}
	if isNew || st.HudClockSec > 0 {
		t.clockSec = st.HudClockSec
		t.emptySince = time.Time{}
	}
	return isNew
}
