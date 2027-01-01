package main

import (
	"time"

	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/uistate"
)

// A changed mirror or team must last this long within a match before the map follows it.
const autoSyncSettle = 2 * time.Second

// autoSync keeps the shown map, mirror and team on the live match, and clears the
// dead marks when a new match starts.
type autoSync struct {
	store        *uistate.Store
	tracker      live8111.MatchTracker
	matchID      int64
	newMatch     bool
	appliedSig   string
	pendingSig   string
	pendingSince time.Time
}

func (a *autoSync) observe(st model.LiveState, now time.Time) {
	if a.tracker.Observe(st, now) {
		a.matchID = now.UnixMilli()
		a.newMatch = true
	}
	if !st.InMatch || st.MatchSignature == "" || st.DetectedID == "" {
		return
	}
	ui := a.store.Snapshot()
	if !ui.Layers.LiveAutoSync {
		a.appliedSig, a.pendingSig = "", ""
		return
	}
	if !a.newMatch {
		if st.MatchSignature == a.appliedSig {
			a.pendingSig = ""
			return
		}
		if a.appliedSig != "" {
			if st.MatchSignature != a.pendingSig {
				a.pendingSig, a.pendingSince = st.MatchSignature, now
			}
			if now.Sub(a.pendingSince) < autoSyncSettle {
				return
			}
		}
	}
	newMatch := a.newMatch
	a.appliedSig, a.pendingSig, a.newMatch = st.MatchSignature, "", false

	hasTeam := st.DetectedMyTeam == 1 || st.DetectedMyTeam == 2
	if !newMatch && ui.MapID == st.DetectedID && ui.Mirror == st.DetectedMirror && (!hasTeam || ui.MyTeam == st.DetectedMyTeam) {
		return
	}
	payload := map[string]any{
		"action":      "setMap",
		"mapId":       st.DetectedID,
		"mirror":      st.DetectedMirror,
		"resetKilled": newMatch,
		"resetCamera": ui.MapID != st.DetectedID,
	}
	if hasTeam {
		payload["myTeam"] = st.DetectedMyTeam
	}
	_, _ = a.store.DispatchMap(payload)
	msg := st.DetectedMapName
	if msg == "" {
		msg = st.DetectedID
	}
	a.store.Broadcast("toast", map[string]any{
		"title":   "Live 8111 Auto-Sync",
		"message": msg,
		"level":   "success",
	})
}
