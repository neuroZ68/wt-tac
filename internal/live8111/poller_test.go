package live8111

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wttac/wt-tac/internal/model"
)

func TestPollerOfflineAndMenuAndMatch(t *testing.T) {
	// 1. Offline server (closed httptest server).
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	offlinePoller := NewPoller(closedURL)
	st := offlinePoller.PollOnce(context.Background())
	if st.Connected || st.InMatch {
		t.Fatalf("expected offline state (Connected=false, InMatch=false), got %+v", st)
	}

	// Offline FetchMapImage returns 503.
	rec := httptest.NewRecorder()
	offlinePoller.FetchMapImage(rec)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("offline FetchMapImage status = %d, want 503", rec.Code)
	}

	// 2. Menu state (valid: false).
	inMatch := false
	span := 65536.0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   inMatch,
				"map_min": []float64{-span, -span},
				"map_max": []float64{span, span},
			})
		case "/map_obj.json":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"type":  "aircraft",
					"color": "#1859ff",
					"icon":  "Player",
					"x":     0.75, // (+0.25 * 131.072) = +32.768 km
					"y":     0.25, // top-down 0.25 -> +32.768 km North
					"dx":    1.0,
					"dy":    0.0,
				},
				{
					"type":  "airfield",
					"color": "#ff2222",
					"icon":  "airfield",
					"sx":    0.25,
					"sy":    0.25,
					"ex":    0.25,
					"ey":    0.25,
				},
			})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":     true,
				"H, m":      4250.5,
				"IAS, km/h": 980.0,
				"TAS, km/h": 1240.0,
				"M":         1.085,
				"Vy, m/s":   42.3,
				"Mfuel, kg": 3120.0,
			})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   true,
				"compass": 88.5,
			})
		case "/map.img":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("PNGDATA"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(srv.URL)
	menuState := p.PollOnce(context.Background())
	if !menuState.Connected || menuState.InMatch {
		t.Fatalf("expected Connected=true InMatch=false in menu, got %+v", menuState)
	}

	// 3. Active Southeastern City (131.072 km) match.
	inMatch = true
	matchState := p.PollOnce(context.Background())
	if !matchState.Connected || !matchState.InMatch {
		t.Fatalf("expected Connected=true InMatch=true, got %+v", matchState)
	}
	if matchState.DetectedID != "city" {
		t.Errorf("DetectedID = %q, want city", matchState.DetectedID)
	}
	if math.Abs(matchState.MapSpanKm-131.072) > 0.01 {
		t.Errorf("MapSpanKm = %v, want 131.072", matchState.MapSpanKm)
	}
	if math.Abs(matchState.PlayerXKm-32.768) > 0.01 || math.Abs(matchState.PlayerZKm-32.768) > 0.01 {
		t.Errorf("Player coords = (%.3f, %.3f), want (32.768, 32.768)", matchState.PlayerXKm, matchState.PlayerZKm)
	}
	if matchState.AltM != 4250.5 || matchState.IASKmh != 980.0 || matchState.TASKmh != 1240.0 || matchState.Mach != 1.085 || matchState.HeadingDeg != 88.5 {
		t.Errorf("unexpected telemetry state: %+v", matchState)
	}
	if len(matchState.Objects) != 2 {
		t.Fatalf("Objects len = %d, want 2", len(matchState.Objects))
	}
	if math.Abs(matchState.Objects[0].HeadingDeg-90.0) > 0.1 {
		t.Errorf("Player obj HeadingDeg = %v, want 90.0", matchState.Objects[0].HeadingDeg)
	}
	if math.Abs(matchState.Objects[1].XKm-(-32.768)) > 0.01 || math.Abs(matchState.Objects[1].ZKm-32.768) > 0.01 {
		t.Errorf("Airfield midpoint = (%.3f, %.3f), want (-32.768, 32.768)", matchState.Objects[1].XKm, matchState.Objects[1].ZKm)
	}
	if snap := p.Snapshot(); !snap.InMatch || snap.PlayerXKm != matchState.PlayerXKm {
		t.Errorf("Snapshot mismatch: %+v", snap)
	}

	// 4. Archipelago bounds (262.144 km).
	span = 131072.0
	archState := p.PollOnce(context.Background())
	if archState.DetectedID != "archipelago" {
		t.Errorf("DetectedID = %q, want archipelago", archState.DetectedID)
	}

	// 5. FetchMapImage proxy.
	imgRec := httptest.NewRecorder()
	p.FetchMapImage(imgRec)
	if imgRec.Code != http.StatusOK || imgRec.Body.String() != "PNGDATA" {
		t.Errorf("FetchMapImage = (%d, %q), want (200, PNGDATA)", imgRec.Code, imgRec.Body.String())
	}
}

func TestClassifyLiveUnitsAndSide(t *testing.T) {
	cases := []struct {
		typ, icon, color string
		wantCat, wantSide string
	}{
		{"aircraft", "Player", "#faC81E", "player", "player"},
		{"aircraft", "Fighter", "#fa0C00", "air_fighter", "enemy"},
		{"aircraft", "Assault", "#174DFF", "air_attacker", "friendly"},
		{"aircraft", "Bomber", "#fa0C00", "air_bomber", "enemy"},
		{"aircraft", "Helicopter", "#61e02e", "air_heli", "squad"},
		{"ground_model", "SAM", "#fa0C00", "aa", "enemy"},
		{"ground_model", "Radar", "#fa0C00", "radar", "enemy"},
		{"ground_model", "FuelStorage", "#fa0C00", "warehouse_fuel", "enemy"},
		{"ground_model", "AmmoStorage", "#fa0C00", "warehouse_ammo", "enemy"},
		{"ground_model", "TankStorage", "#fa0C00", "warehouse_tank", "enemy"},
		{"bombing_point", "none", "#fa0C00", "stronghold", "enemy"},
		{"ground_model", "Strongpoint", "#fa0C00", "stronghold", "enemy"},
		{"ground_model", "MissileDestroyer", "#fa0C00", "ship_warship", "enemy"},
		{"ground_model", "AircraftCarrier", "#174DFF", "ship_carrier", "friendly"},
		{"ground_model", "MLRS", "#fa0C00", "artillery", "enemy"},
		{"ground_model", "MediumTank", "#fa0C00", "armor", "enemy"},
		{"ground_model", "IFV", "#fa0C00", "armor", "enemy"},
		{"ground_model", "Wheeled", "#174DFF", "wheeled", "friendly"},
		{"airfield", "none", "#fa0C00", "airfield", "enemy"},
	}
	for _, tc := range cases {
		if got := ClassifyLiveCategory(tc.typ, tc.icon); got != tc.wantCat {
			t.Errorf("ClassifyLiveCategory(%q, %q) = %q, want %q", tc.typ, tc.icon, got, tc.wantCat)
		}
		if got := ClassifyLiveSide(tc.color, tc.icon); got != tc.wantSide {
			t.Errorf("ClassifyLiveSide(%q, %q) = %q, want %q", tc.color, tc.icon, got, tc.wantSide)
		}
	}
}

func TestNEBundleMatcherAllMapsAndFallback(t *testing.T) {
	// Load all real NE bundles via minimal JSON helper (avoid circular import with strategy)
	// Instead construct synthetic distinct layouts for city, kamchatka, archipelago, northern_islands
	mkBundle := func(id, lbl string, span float64, mir bool, af1x, af1z, af2x, af2z float64) *model.NEMapBundle {
		t1x, t1z, t2x, t2z := af1x, af1z, af2x, af2z
		if mir {
			t1x, t1z, t2x, t2z = af2x, af2z, af1x, af1z
		}
		return &model.NEMapBundle{
			MapID: id, Label: lbl, SpanKm: span, Mirror: mir,
			Airfields: []model.AirfieldSite{
				{ID: "t1_main", Team: 1, XKm: t1x, ZKm: t1z},
				{ID: "t2_main", Team: 2, XKm: t2x, ZKm: t2z},
			},
		}
	}
	bundles := []*model.NEMapBundle{
		mkBundle("city", "South Eastern City", 131.072, false, -30, 10, 40, -15),
		mkBundle("city", "South Eastern City", 131.072, true, -30, 10, 40, -15),
		mkBundle("kamchatka", "Kamchatka", 131.072, false, -50, -35, 45, 35),
		mkBundle("kamchatka", "Kamchatka", 131.072, true, -50, -35, 45, 35),
		mkBundle("archipelago", "Archipelago", 262.144, false, -44.7, -68.7, 68.5, 42.4),
		mkBundle("archipelago", "Archipelago", 262.144, true, -44.7, -68.7, 68.5, 42.4),
	}
	matcher := NewNEBundleMatcher(bundles)

	// Test Kamchatka Mirror as BLUFOR (friendly at -50,-35, enemy at 45,35)
	got := matcher.MatchLive(-65.536, 65.536, 131.072, []model.LiveObj{
		{Category: "airfield", Side: "friendly", XKm: -50.2, ZKm: -34.8},
		{Category: "airfield", Side: "enemy", XKm: 45.1, ZKm: 35.2},
	})
	if got.MapID != "kamchatka" || !got.Mirror || got.MyTeam != 2 || got.Mode != "nuclear_escalation" {
		t.Fatalf("expected kamchatka/mirror/T2, got %+v", got)
	}

	// Test Archipelago Std as REDFOR (symmetric with Mirror as BLUFOR)
	got2 := matcher.MatchLive(-131.072, 131.072, 262.144, []model.LiveObj{
		{Category: "airfield", Side: "friendly", XKm: -44.7, ZKm: -68.7},
		{Category: "airfield", Side: "enemy", XKm: 68.5, ZKm: 42.4},
	})
	if got2.MapID != "archipelago" || !got2.Mirror || got2.MyTeam != 2 {
		t.Fatalf("expected archipelago/mirror/T2 (BLUFOR normalized), got %+v", got2)
	}

	// Test Archipelago Std as BLUFOR (friendly at 68.5,42.4, enemy at -44.7,-68.7)
	gotStd := matcher.MatchLive(-131.072, 131.072, 262.144, []model.LiveObj{
		{Category: "airfield", Side: "enemy", XKm: -44.7, ZKm: -68.7},
		{Category: "airfield", Side: "friendly", XKm: 68.5, ZKm: 42.4},
	})
	if gotStd.MapID != "archipelago" || gotStd.Mirror || gotStd.MyTeam != 2 {
		t.Fatalf("expected archipelago/std/T2, got %+v", gotStd)
	}

	// Test non-NE Air RB fallback -> live_wt
	got3 := matcher.MatchLive(-32, 32, 64, []model.LiveObj{
		{Category: "airfield", Side: "friendly", XKm: -20, ZKm: 0},
		{Category: "airfield", Side: "enemy", XKm: 20, ZKm: 0},
	})
	if got3.MapID != "live_wt" || got3.Mode != "live_wt" {
		t.Fatalf("expected live_wt fallback, got %+v", got3)
	}
}
