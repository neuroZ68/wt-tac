package live8111

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

func TestLogStoreConfigPersistenceAndEdit(t *testing.T) {
	dir := t.TempDir()
	ls, err := OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore failed: %v", err)
	}
	cfg := ls.Config()
	if !cfg.Enabled || cfg.MaxMB != DefaultLogMaxMB || cfg.MaxBytes != DefaultLogMaxBytes {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	enabled := false
	newMB := 1200
	st, err := ls.UpdateConfig(&enabled, &newMB, nil)
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if st.Enabled || st.MaxMB != 1200 || st.MaxBytes != 1200*1024*1024 {
		t.Fatalf("unexpected updated status: %+v", st)
	}
	if err := ls.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reload from disk and verify persistence.
	ls2, err := OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("reload OpenLogStore failed: %v", err)
	}
	defer ls2.Close()
	cfg2 := ls2.Config()
	if cfg2.Enabled || cfg2.MaxMB != 1200 {
		t.Fatalf("reloaded config mismatch: %+v", cfg2)
	}
}

func TestLogStoreRollingDeletionOldestFirst(t *testing.T) {
	dir := t.TempDir()
	ls, err := OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore failed: %v", err)
	}
	defer ls.Close()

	// Configure tiny cap & segment size so rolling deletion triggers quickly.
	smallMax := int64(24 * 1024)
	ls.mu.Lock()
	ls.segmentMaxBytes = 4 * 1024
	ls.mu.Unlock()
	if _, err := ls.UpdateConfig(nil, nil, &smallMax); err != nil {
		t.Fatalf("UpdateConfig maxBytes failed: %v", err)
	}

	pad := strings.Repeat("x", 1800)
	mkRec := func(seq int64, ts int64) RawPollRecord {
		b, _ := json.Marshal(map[string]any{"pad": pad, "seq": seq})
		return RawPollRecord{Seq: seq, TsMs: ts, Kind: "tick", State: b}
	}

	base := time.Now().Add(-10 * time.Minute)
	id1, err := ls.StartSession(base, "city", "City 1", false, 2, "f_15ex")
	if err != nil {
		t.Fatalf("StartSession 1 failed: %v", err)
	}
	for i := int64(1); i <= 6; i++ {
		if err := ls.AppendRecord(mkRec(i, base.UnixMilli()+i*100), model.LiveLogSessionMeta{MapID: "city"}); err != nil {
			t.Fatalf("AppendRecord s1/%d failed: %v", i, err)
		}
	}
	_ = ls.CloseSession("done")

	t2 := base.Add(2 * time.Minute)
	id2, err := ls.StartSession(t2, "archipelago", "Arch 2", false, 2, "f_15ex")
	if err != nil {
		t.Fatalf("StartSession 2 failed: %v", err)
	}
	for i := int64(1); i <= 6; i++ {
		if err := ls.AppendRecord(mkRec(i, t2.UnixMilli()+i*100), model.LiveLogSessionMeta{MapID: "archipelago"}); err != nil {
			t.Fatalf("AppendRecord s2/%d failed: %v", i, err)
		}
	}
	_ = ls.CloseSession("done")

	t3 := base.Add(4 * time.Minute)
	id3, err := ls.StartSession(t3, "kamchatka", "Kam 3", true, 1, "su_30sm2")
	if err != nil {
		t.Fatalf("StartSession 3 failed: %v", err)
	}
	for i := int64(1); i <= 8; i++ {
		if err := ls.AppendRecord(mkRec(i, t3.UnixMilli()+i*100), model.LiveLogSessionMeta{MapID: "kamchatka"}); err != nil {
			t.Fatalf("AppendRecord s3/%d failed: %v", i, err)
		}
	}

	st := ls.Status()
	if st.UsedBytes > smallMax {
		t.Fatalf("expected UsedBytes (%d) <= maxBytes (%d)", st.UsedBytes, smallMax)
	}
	if st.PrunedFiles == 0 {
		t.Fatalf("expected rolling deletion to prune files, got 0")
	}
	if _, err := os.Stat(filepath.Join(dir, logSessionsDirName, id1)); !os.IsNotExist(err) {
		t.Fatalf("expected oldest session %s to be deleted first", id1)
	}
	if _, err := os.Stat(filepath.Join(dir, logSessionsDirName, id3)); err != nil {
		t.Fatalf("expected newest active session %s to be preserved: %v", id3, err)
	}

	// Lower quota further while active session id3 has multiple segments -> oldest closed segments pruned, open file untouched.
	_ = id2
	tinyMax := int64(9 * 1024)
	st2, err := ls.UpdateConfig(nil, nil, &tinyMax)
	if err != nil {
		t.Fatalf("UpdateConfig tinyMax failed: %v", err)
	}
	if st2.UsedBytes > tinyMax {
		t.Fatalf("expected UsedBytes (%d) <= tinyMax (%d) after lowering cap", st2.UsedBytes, tinyMax)
	}
	ls.mu.Lock()
	openSeg := ls.activeSegName
	ls.mu.Unlock()
	if openSeg == "" {
		t.Fatalf("expected active segment to remain open")
	}
	if _, err := os.Stat(filepath.Join(dir, logSessionsDirName, id3, openSeg)); err != nil {
		t.Fatalf("open active segment %s must not be deleted: %v", openSeg, err)
	}
}

func TestPollerMidMatchRestartResume(t *testing.T) {
	bundle := &model.NEMapBundle{
		MapID: "city", Label: "South Eastern City", Mirror: false, MinKm: -65.536, SpanKm: 131.072,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: -30, ZKm: 10},
			{ID: "t2_main", Team: 2, XKm: 40, ZKm: -15},
		},
		SAMs: []model.SamSite{
			{
				Key: "sams:s1", ID: "s1", Label: "S-300 North", System: "S-300", Team: 1, IsLong: true,
				XKm: -15, ZKm: 20, RangeKm: 55,
				Subs: []model.SubUnitOffset{{DxM: 0, DzM: 0, Role: "T"}, {DxM: 100, DzM: 0, Role: "L"}},
			},
		},
		AEWs: []model.AewRadar{
			{Key: "aews:r1", ID: "r1", Label: "Nebo North", Class: "ussr_ai_aew_radar_55j6", Team: 1, XKm: -25, ZKm: 25},
		},
	}
	matcher := NewNEBundleMatcher([]*model.NEMapBundle{bundle})

	mapInfoValid := true
	dmgItems := []map[string]any{
		{"id": 1, "msg": "PlayerInit (F-15E) destroyed 55Zh6 Nebo", "time": 120},
	}
	var lastHudQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			if mapInfoValid {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"valid":   true,
					"map_min": []float64{-65536, -65536},
					"map_max": []float64{65536, 65536},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": false})
			}
		case "/map_obj.json":
			// Normalized coordinates for (-30, 10) enemy AF and (40, -15) friendly AF on 131.072km map
			nx := func(xKm float64) float64 { return (xKm + 65.536) / 131.072 }
			ny := func(zKm float64) float64 { return (65.536 - zKm) / 131.072 }
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"type": "airfield", "color": "#fa0C00", "icon": "none", "x": nx(-30), "y": ny(10)},
				{"type": "airfield", "color": "#174DFF", "icon": "none", "x": nx(40), "y": ny(-15)},
				{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": nx(10), "y": ny(15)},
				{"type": "point_of_interest", "color": "#fa0C00", "icon": "point_of_interest", "x": nx(-15), "y": ny(20)},
			})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "H, m": 2400, "IAS, km/h": 950})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "f_15ex", "compass": 270})
		case "/hudmsg":
			lastHudQuery = r.URL.RawQuery
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": dmgItems})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	logDir := t.TempDir()
	ls1, err := OpenLogStore(logDir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore 1 failed: %v", err)
	}
	p1 := NewPoller(srv.URL)
	p1.Matcher = matcher
	p1.AttachLogStore(ls1)

	// Tick 1: backfill (AEW destroyed at id=1)
	st1 := p1.PollOnce(context.Background())
	if !st1.InMatch || st1.LogSessionID == "" {
		t.Fatalf("expected active session on tick 1, got %+v", st1)
	}
	if st1.AewKillsTotal != 1 {
		t.Fatalf("expected AewKillsTotal=1, got %d", st1.AewKillsTotal)
	}
	origSessID := st1.LogSessionID

	// Tick 2: live S-300 radar destroyed (id=2) by local player on SPI
	dmgItems = append(dmgItems, map[string]any{"id": 2, "msg": "Pilot (F-15EX) destroyed S-300 (5N63S Radar)", "time": 180})
	st2 := p1.PollOnce(context.Background())
	if st2.SamStatuses["sams:s1"].Status != "dead" {
		t.Fatalf("expected sams:s1 dead before restart, got %+v", st2.SamStatuses["sams:s1"])
	}

	// Graceful close (preserves active_match.json)
	p1.Close()

	// Simulate downtime: WT now returns map_info.valid=false + 2 new gap events!
	mapInfoValid = false
	dmgItems = append(dmgItems,
		map[string]any{"id": 3, "msg": "Wingman (F-16C) destroyed S-300 (5P85SE Launcher)", "time": 210},
		map[string]any{"id": 4, "msg": "S-300 (5P85SE) shot down Buddy (F-15E)", "time": 225},
	)

	// Restart: fresh Poller + fresh LogStore on same logDir
	ls2, err := OpenLogStore(logDir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore 2 failed: %v", err)
	}
	defer ls2.Close()
	p2 := NewPoller(srv.URL)
	p2.Matcher = matcher
	p2.AttachLogStore(ls2)

	stR := p2.PollOnce(context.Background())
	if !strings.Contains(lastHudQuery, "lastEvt=0&lastDmg=0") {
		t.Fatalf("expected resume verification tick to query lastEvt=0&lastDmg=0, got %q", lastHudQuery)
	}
	if !stR.InMatch || !stR.ResumedSession {
		t.Fatalf("expected resumed match, got InMatch=%v Resumed=%v", stR.InMatch, stR.ResumedSession)
	}
	if stR.LogSessionID != origSessID {
		t.Fatalf("expected same session ID %s, got %s", origSessID, stR.LogSessionID)
	}
	if stR.AewKillsTotal != 1 {
		t.Fatalf("expected AewKillsTotal=1 (no duplicate counting!), got %d", stR.AewKillsTotal)
	}
	if stR.HudClockSec != 225 {
		t.Fatalf("expected gap event caught up to HudClockSec=225, got %d", stR.HudClockSec)
	}
	if len(stR.LiveDeaths) != 1 || stR.LiveDeaths[0].Victim != "Buddy" {
		t.Fatalf("expected gap SAM kill caught up in LiveDeaths, got %+v", stR.LiveDeaths)
	}
	if stR.SamStatuses["sams:s1"].Status != "dead" {
		t.Fatalf("expected sams:s1 to remain dead after resume, got %+v", stR.SamStatuses["sams:s1"])
	}
}

func TestPollerMidMatchRestartDifferentMatchResets(t *testing.T) {
	dmgItems := []map[string]any{
		{"id": 10, "msg": "PlayerA (F-15E) destroyed 55Zh6 Nebo", "time": 300},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   true,
				"map_min": []float64{-65536, -65536},
				"map_max": []float64{65536, 65536},
			})
		case "/map_obj.json":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": 0.5, "y": 0.5},
			})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "H, m": 1000})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "f_15e"})
		case "/hudmsg":
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": dmgItems})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Case 1: New match has fewer events (maxID=2 < lastDmgID=10)
	dir1 := t.TempDir()
	ls1, _ := OpenLogStore(dir1, 0)
	p1 := NewPoller(srv.URL)
	p1.AttachLogStore(ls1)
	st1 := p1.PollOnce(context.Background())
	oldID := st1.LogSessionID
	p1.Close()

	dmgItems = []map[string]any{{"id": 2, "msg": "Other (Su-30) destroyed TPS-59", "time": 40}}
	ls1b, _ := OpenLogStore(dir1, 0)
	defer ls1b.Close()
	p1b := NewPoller(srv.URL)
	p1b.AttachLogStore(ls1b)
	st1b := p1b.PollOnce(context.Background())
	if st1b.ResumedSession {
		t.Fatalf("expected different match (maxID<lastDmgID) NOT to resume")
	}
	if st1b.LogSessionID == "" || st1b.LogSessionID == oldID {
		t.Fatalf("expected brand-new session ID, got %q (old=%q)", st1b.LogSessionID, oldID)
	}
	if st1b.HudClockSec != 40 {
		t.Fatalf("expected fresh HudClockSec=40, got %d", st1b.HudClockSec)
	}

	// Case 2: New match has id=10 with DIFFERENT message text
	dmgItems = []map[string]any{{"id": 10, "msg": "PlayerA (F-15E) destroyed 55Zh6 Nebo", "time": 300}}
	dir2 := t.TempDir()
	ls2, _ := OpenLogStore(dir2, 0)
	p2 := NewPoller(srv.URL)
	p2.AttachLogStore(ls2)
	st2 := p2.PollOnce(context.Background())
	oldID2 := st2.LogSessionID
	p2.Close()

	dmgItems = []map[string]any{{"id": 10, "msg": "SomeoneElse (J-16) destroyed TPS-59", "time": 290}}
	ls2b, _ := OpenLogStore(dir2, 0)
	defer ls2b.Close()
	p2b := NewPoller(srv.URL)
	p2b.AttachLogStore(ls2b)
	st2b := p2b.PollOnce(context.Background())
	if st2b.ResumedSession || st2b.LogSessionID == oldID2 {
		t.Fatalf("expected different match (same id=10, different msg) to reset cleanly: resumed=%v id=%s old=%s",
			st2b.ResumedSession, st2b.LogSessionID, oldID2)
	}
}

func TestPollerHardCrashTailReplay(t *testing.T) {
	dir := t.TempDir()
	ls, err := OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore failed: %v", err)
	}

	now := time.Now()
	sessID, err := ls.StartSession(now.Add(-time.Minute), "city", "City", false, 2, "f_15e")
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	cp := ActiveMatchCheckpoint{
		Version:         1,
		SessionID:       sessID,
		SavedAtMs:       now.UnixMilli(),
		StartedAtMs:     now.Add(-time.Minute).UnixMilli(),
		LastSeq:         5,
		MatchBoundsKey:  "-65536:65536:-65536:65536",
		LastDmgID:       1,
		LastDmgMsg:      "Init (F-15E) destroyed 55Zh6 Nebo",
		LastDmgTime:     100,
		HudBootstrapped: true,
		HudClockSec:     100,
		AewKillsTotal:   1,
	}
	if err := ls.SaveCheckpoint(cp); err != nil {
		t.Fatalf("SaveCheckpoint failed: %v", err)
	}

	// Write seq=6, seq=7 raw records after checkpoint (simulating hard crash before next 2s checkpoint).
	mapInfoRaw, _ := json.Marshal(map[string]any{"valid": true, "map_min": []float64{-65536, -65536}, "map_max": []float64{65536, 65536}})
	hud6, _ := json.Marshal(map[string]any{"events": []any{}, "damage": []map[string]any{{"id": 2, "msg": "S-300 (5P85SE) shot down Alpha (F-15E)", "time": 115}}})
	hud7, _ := json.Marshal(map[string]any{"events": []any{}, "damage": []map[string]any{{"id": 3, "msg": "Beta (F-15E) destroyed 55Zh6 Nebo", "time": 130}}})
	_ = ls.AppendRecord(RawPollRecord{Seq: 6, TsMs: now.Add(250 * time.Millisecond).UnixMilli(), Kind: "tick", MapInfo: mapInfoRaw, HudMsg: hud6}, model.LiveLogSessionMeta{MapID: "city"})
	_ = ls.AppendRecord(RawPollRecord{Seq: 7, TsMs: now.Add(500 * time.Millisecond).UnixMilli(), Kind: "tick", MapInfo: mapInfoRaw, HudMsg: hud7}, model.LiveLogSessionMeta{MapID: "city"})
	_ = ls.Close()

	// Append a truncated garbage EOF line directly to seg_0001.jsonl.
	segPath := filepath.Join(dir, logSessionsDirName, sessID, "seg_0001.jsonl")
	f, err := os.OpenFile(segPath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatalf("open seg failed: %v", err)
	}
	_, _ = f.WriteString(`{"seq":8,"tsMs":123,"mapInf`)
	_ = f.Close()

	// Re-open LogStore and attach to a fresh Poller -> tail replay should pick up seq=6,7 and ignore truncated EOF.
	ls2, err := OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore 2 failed: %v", err)
	}
	defer ls2.Close()

	p := NewPoller("http://127.0.0.1:1")
	p.AttachLogStore(ls2)

	p.mu.RLock()
	gotSeq := p.sessionSeq
	gotDmgID := p.lastDmgID
	gotClock := p.hudClockSec
	gotAew := p.aewKillsTotal
	gotDeaths := len(p.liveDeaths)
	p.mu.RUnlock()

	if gotSeq != 7 || gotDmgID != 3 || gotClock != 130 || gotAew != 2 || gotDeaths != 1 {
		t.Fatalf("tail replay mismatch: seq=%d dmgID=%d clock=%d aew=%d deaths=%d (want 7,3,130,2,1)",
			gotSeq, gotDmgID, gotClock, gotAew, gotDeaths)
	}
}

func TestPollerHangarClearsCheckpoint(t *testing.T) {
	inMatch := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   inMatch,
				"map_min": []float64{-65536, -65536},
				"map_max": []float64{65536, 65536},
			})
		case "/map_obj.json":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": 0.5, "y": 0.5},
			})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": inMatch, "H, m": 500})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": inMatch, "type": "f_15e"})
		case "/hudmsg":
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	ls, _ := OpenLogStore(dir, 0)
	defer ls.Close()

	p := NewPoller(srv.URL)
	p.AttachLogStore(ls)

	st1 := p.PollOnce(context.Background())
	if !st1.InMatch || !ls.Status().HasCheckpoint {
		t.Fatalf("expected checkpoint created during match")
	}

	inMatch = false
	st2 := p.PollOnce(context.Background())
	if st2.InMatch {
		t.Fatalf("expected hangar state InMatch=false")
	}
	lsSt := ls.Status()
	if lsSt.HasCheckpoint || lsSt.ActiveSessionID != "" {
		t.Fatalf("expected checkpoint cleared and session closed in hangar, got %+v", lsSt)
	}
}
