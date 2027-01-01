package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/uistate"
)

func TestAutoSyncDeadMarks(t *testing.T) {
	live := func(mapID string, mirror bool, clock int, session string) model.LiveState {
		return model.LiveState{
			Connected: true, InMatch: true, DetectedID: mapID, DetectedMirror: mirror, DetectedMyTeam: 2,
			HudClockSec: clock, LogSessionID: session, MatchSignature: fmt.Sprintf("%s:%v:t2", mapID, mirror),
		}
	}
	offline := model.LiveState{}
	menu := model.LiveState{Connected: true}
	type step struct {
		wait time.Duration
		st   model.LiveState
	}
	tick := 250 * time.Millisecond
	cases := []struct {
		name  string
		steps []step
		keep  bool
	}{
		{"feed drops for 5 s", []step{{tick, offline}, {5 * time.Second, live("kamchatka", false, 905, "a")}}, true},
		{"spawn screen, log session restarts", []step{{tick, menu}, {5 * time.Second, live("kamchatka", false, 905, "b")}}, true},
		{"long stall of the same session", []step{{tick, offline}, {3 * time.Minute, live("kamchatka", false, 1080, "a")}}, true},
		{"mirror flips for one poll", []step{{tick, live("kamchatka", true, 900, "a")}, {tick, live("kamchatka", false, 900, "a")}}, true},
		{"kill feed missing for one poll", []step{{tick, live("kamchatka", false, 0, "a")}, {tick, live("kamchatka", false, 901, "a")}}, true},
		{"unknown map for a moment", []step{{tick, live("live_wt", false, 0, "a")}, {tick, live("kamchatka", false, 901, "a")}}, true},
		{"another map", []step{{tick, menu}, {10 * time.Second, live("city", false, 900, "b")}}, false},
		{"same map, match clock restarts", []step{{tick, menu}, {10 * time.Second, live("kamchatka", false, 900, "b")}, {tick, live("kamchatka", false, 30, "c")}}, false},
		{"same map, kill feed still empty", []step{{tick, menu}, {10 * time.Second, live("kamchatka", false, 0, "b")}, {4 * time.Second, live("kamchatka", false, 0, "b")}}, false},
		{"same map after a long menu visit", []step{{tick, menu}, {3 * time.Minute, live("kamchatka", false, 2000, "b")}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := uistate.NewStore()
			_, _ = store.DispatchMap(map[string]any{"action": "toggleLayer", "key": "liveAutoSync", "value": true})
			a := &autoSync{store: store}
			now := time.Unix(1000, 0)
			a.observe(live("kamchatka", false, 900, "a"), now)
			_, _ = store.DispatchMap(map[string]any{"action": "toggleKilled", "key": "s1", "dead": true})
			before := store.Snapshot()
			for _, s := range tc.steps {
				now = now.Add(s.wait)
				a.observe(s.st, now)
			}
			after := store.Snapshot()
			if got := slices.Contains(after.KilledIDs, "s1"); got != tc.keep {
				t.Fatalf("mark kept = %v, want %v", got, tc.keep)
			}
			if tc.keep && after.Version != before.Version {
				t.Fatal("the same match was synced again")
			}
		})
	}
}

func TestAutoSyncNewMatchDetails(t *testing.T) {
	st := func(mapID string, clock int) model.LiveState {
		return model.LiveState{Connected: true, InMatch: true, DetectedID: mapID, DetectedMyTeam: 2, HudClockSec: clock, MatchSignature: mapID}
	}
	setup := func() (*uistate.Store, *autoSync, time.Time) {
		store := uistate.NewStore()
		_, _ = store.DispatchMap(map[string]any{"action": "toggleLayer", "key": "liveAutoSync", "value": true})
		a := &autoSync{store: store}
		now := time.Unix(1000, 0)
		a.observe(st("kamchatka", 900), now)
		_, _ = store.DispatchMap(map[string]any{"action": "toggleKilled", "key": "old", "dead": true})
		return store, a, now
	}

	t.Run("marks made before the first kill survive it", func(t *testing.T) {
		store, a, now := setup()
		a.observe(model.LiveState{Connected: true}, now.Add(time.Second))
		a.observe(st("kamchatka", 0), now.Add(10*time.Second))
		a.observe(st("kamchatka", 0), now.Add(14*time.Second))
		_, _ = store.DispatchMap(map[string]any{"action": "toggleKilled", "key": "new", "dead": true})
		a.observe(st("kamchatka", 70), now.Add(60*time.Second))
		if got := store.Snapshot().KilledIDs; !slices.Equal(got, []string{"new"}) {
			t.Fatalf("killed = %v", got)
		}
		if want := now.Add(14 * time.Second).UnixMilli(); a.matchID != want {
			t.Fatalf("matchID = %d, want %d", a.matchID, want)
		}
	})

	t.Run("new match while sync is off", func(t *testing.T) {
		store, a, now := setup()
		sync := func(on bool) {
			_, _ = store.DispatchMap(map[string]any{"action": "toggleLayer", "key": "liveAutoSync", "value": on})
		}
		sync(false)
		a.observe(st("city", 10), now.Add(time.Second))
		sync(true)
		a.observe(st("city", 11), now.Add(2*time.Second))
		if ui := store.Snapshot(); ui.MapID != "city" || len(ui.KilledIDs) != 0 {
			t.Fatalf("map=%s killed=%v", ui.MapID, ui.KilledIDs)
		}
	})
}

func TestAutoSyncFollowsTeamCorrectionAndKeepsMarks(t *testing.T) {
	store := uistate.NewStore()
	_, _ = store.DispatchMap(map[string]any{"action": "toggleLayer", "key": "liveAutoSync", "value": true})
	a := &autoSync{store: store}
	now := time.Unix(1000, 0)
	st := model.LiveState{Connected: true, InMatch: true, DetectedID: "kamchatka", DetectedMyTeam: 1, MatchSignature: "t1"}
	a.observe(st, now)
	_, _ = store.DispatchMap(map[string]any{"action": "toggleKilled", "key": "s1", "dead": true})
	st.DetectedMyTeam, st.MatchSignature = 2, "t2"
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		a.observe(st, now)
	}
	if ui := store.Snapshot(); ui.MyTeam != 2 || !slices.Contains(ui.KilledIDs, "s1") {
		t.Fatalf("team=%d killed=%v", ui.MyTeam, ui.KilledIDs)
	}
}
