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
		{"point_of_interest", "point_of_interest", "#fa0C00", "spi", "enemy"},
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

	// Test Kamchatka Std as REDFOR with craft hint (team=1): MUST resolve Std + T1, NOT Mirror + T2!
	gotKamStdRed := matcher.MatchLiveWithHint(-65.536, 65.536, 131.072, []model.LiveObj{
		{Category: "airfield", Side: "friendly", XKm: -50.1, ZKm: -34.9},
		{Category: "airfield", Side: "enemy", XKm: 45.0, ZKm: 35.0},
	}, 1)
	if gotKamStdRed.MapID != "kamchatka" || gotKamStdRed.Mirror || gotKamStdRed.MyTeam != 1 {
		t.Fatalf("expected kamchatka/std/T1 with REDFOR hint, got %+v", gotKamStdRed)
	}

	// Same Kamchatka layout with BLUFOR hint (team=2): MUST resolve Mirror + T2!
	gotKamMirBlu := matcher.MatchLiveWithHint(-65.536, 65.536, 131.072, []model.LiveObj{
		{Category: "airfield", Side: "friendly", XKm: -50.1, ZKm: -34.9},
		{Category: "airfield", Side: "enemy", XKm: 45.0, ZKm: 35.0},
	}, 2)
	if gotKamMirBlu.MapID != "kamchatka" || !gotKamMirBlu.Mirror || gotKamMirBlu.MyTeam != 2 {
		t.Fatalf("expected kamchatka/mirror/T2 with BLUFOR hint, got %+v", gotKamMirBlu)
	}
}

func TestInferTeamFromCraft(t *testing.T) {
	cases := []struct {
		craft string
		want  int
	}{
		{"su_30sm2", 1},
		{"j_15t", 1},
		{"j_10c", 1},
		{"jf_17", 1},
		{"f_16a_block_20_mlu", 1},
		{"f_15ex", 2},
		{"fa_18c_late", 2},
		{"f_35a", 2},
		{"ef_2000_block_10", 2},
		{"jas39c", 2},
		{"saab_j35d", 2},
		{"mig_29g", 2},
		{"unknown_proto", 0},
	}
	for _, tc := range cases {
		if got := InferTeamFromCraft(tc.craft); got != tc.want {
			t.Errorf("InferTeamFromCraft(%q) = %d, want %d", tc.craft, got, tc.want)
		}
	}
}

func TestParseHudDamageLine(t *testing.T) {
	p1, ok := ParseHudDamageLine(`FSAF SAMP/T (TEL) shot down WingmanBravo (J-15T)`)
	if !ok || p1.Kind != "sam_kill_air" || p1.Sam.Canonical != "SAMP/T" || p1.Sam.Team != 2 || p1.Victim != "WingmanBravo" || p1.Craft != "J-15T" {
		t.Fatalf("unexpected SAMP/T parse: ok=%v %+v", ok, p1)
	}

	p2, ok := ParseHudDamageLine(`"S-300" launcher shot down PilotAlpha (F-15EX)`)
	if !ok || p2.Kind != "sam_kill_air" || p2.Sam.Canonical != "S-300" || p2.Sam.Team != 1 || p2.Victim != "PilotAlpha" || p2.Craft != "F-15EX" {
		t.Fatalf("unexpected S-300 parse: ok=%v %+v", ok, p2)
	}

	p3, ok := ParseHudDamageLine(`ItO 90M shot down weapons/cn_ld10/short`)
	if !ok || p3.Kind != "sam_intercept" || p3.Sam.Canonical != "ItO 90M" || p3.Target != "LD-10" {
		t.Fatalf("unexpected LD-10 intercept parse: ok=%v %+v", ok, p3)
	}

	p4, ok := ParseHudDamageLine(`2S6 shot down weapons/us_agm_154c1_jsow/short`)
	if !ok || p4.Kind != "sam_intercept" || p4.Sam.Canonical != "2S6" || p4.Target != "AGM-154 JSOW" {
		t.Fatalf("unexpected JSOW intercept parse: ok=%v %+v", ok, p4)
	}

	p5, ok := ParseHudDamageLine(`FSAF SAMP/T (TEL) shot down 920mm_9m723`)
	if !ok || p5.Kind != "sam_intercept" || p5.Sam.Canonical != "SAMP/T" || p5.Target != "9M723 Iskander" {
		t.Fatalf("unexpected Iskander intercept parse: ok=%v %+v", ok, p5)
	}

	p6, ok := ParseHudDamageLine(`StrikerZero (F-35A) destroyed "S-300" radar`)
	if !ok || p6.Kind != "sam_destroyed" || p6.Sam.Canonical != "S-300" || p6.Actor != "StrikerZero (F-35A)" {
		t.Fatalf("unexpected SAM destroyed parse: ok=%v %+v", ok, p6)
	}

	if _, ok := ParseHudDamageLine(`PilotAlpha (F-15EX) shot down WingmanBravo (Su-30SM2)`); ok {
		t.Fatalf("air-to-air kill should not parse as SAM event")
	}
}

func TestPollerLiveSPIAndHotSamAttribution(t *testing.T) {
	span := 65536.0
	spanKm := 131.072

	kamStd := &model.NEMapBundle{
		MapID:  "kamchatka",
		Label:  "Kamchatka",
		Mirror: false,
		MinKm:  -65.536,
		SpanKm: spanKm,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: -50.0, ZKm: -35.0},
			{ID: "t2_main", Team: 2, XKm: 45.0, ZKm: 35.0},
		},
		SAMs: []model.SamSite{
			{
				Key:       "sam_sampt_01",
				Label:     "SAMP/T #01",
				System:    "FSAF SAMP/T",
				Team:      2,
				IsLong:    true,
				XKm:       34.6,
				ZKm:       -9.0,
				CoverDesc: "2x ItO 90M",
				RangeKm:   45,
				Subs: []model.SubUnitOffset{
					{DxM: 12, DzM: -8, Role: "T"},
					{DxM: -40, DzM: 25, Role: "L"},
					{DxM: 80, DzM: 40, Role: "C"},
				},
			},
		},
	}
	kamMir := &model.NEMapBundle{
		MapID:  "kamchatka",
		Label:  "Kamchatka",
		Mirror: true,
		MinKm:  -65.536,
		SpanKm: spanKm,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: 45.0, ZKm: 35.0},
			{ID: "t2_main", Team: 2, XKm: -50.0, ZKm: -35.0},
		},
		SAMs: []model.SamSite{
			{
				Key:    "sam_s300_01",
				Label:  "S-300 #01",
				System: "S-300",
				Team:   1,
				IsLong: true,
				XKm:    34.6,
				ZKm:    -9.0,
			},
		},
	}

	toNorm := func(xKm, zKm float64) (float64, float64) {
		return (xKm + 65.536) / spanKm, (65.536 - zKm) / spanKm
	}

	tick := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   true,
				"map_min": []float64{-span, -span},
				"map_max": []float64{span, span},
			})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   true,
				"type":    "j_15t",
				"compass": 90.0,
			})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "H, m": 7500.0, "M": 1.15})
		case "/map_obj.json":
			px, py := toNorm(-20.0, -10.0)
			af1x, af1y := toNorm(-50.0, -35.0)
			af2x, af2y := toNorm(45.0, 35.0)
			// SPI placed 15 m East and 5 m North of SAMP/T #01 T (TRK) radar (34.612, -9.008) -> (34.627, -9.003)
			spix, spiy := toNorm(34.627, -9.003)
			objs := []map[string]any{
				{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": px, "y": py, "dx": 1, "dy": 0},
				{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": af1x, "sy": af1y, "ex": af1x, "ey": af1y},
				{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": af2x, "sy": af2y, "ex": af2x, "ey": af2y},
				{"type": "point_of_interest", "color": "#fa0C00", "icon": "point_of_interest", "x": spix, "y": spiy},
			}
			// Friendly aircraft visible on tick 1 near SAMP/T #01 (20 km West -> 14.6, -9.0), vanishes on ticks 2 & 3!
			if tick <= 1 {
				wx, wy := toNorm(14.6, -9.0)
				objs = append(objs, map[string]any{
					"type": "aircraft", "color": "#174DFF", "icon": "Fighter", "x": wx, "y": wy, "dx": 1, "dy": 0,
				})
			}
			_ = json.NewEncoder(w).Encode(objs)
		case "/hudmsg":
			var dmg []map[string]any
			if tick == 1 {
				dmg = []map[string]any{
					{"id": 10, "time": 120, "msg": `FlaRakRad shot down OldPilot (Su-30SM2)`},
				}
			} else if tick >= 3 {
				dmg = []map[string]any{
					{"id": 11, "time": 245, "msg": `FSAF SAMP/T (TEL) shot down WingmanBravo (J-15T)`},
					{"id": 12, "time": 246, "msg": `ItO 90M shot down weapons/cn_ld10/short`},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": dmg})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(srv.URL)
	p.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{kamStd, kamMir})

	tick = 1
	st1 := p.PollOnce(context.Background())
	if st1.DetectedID != "kamchatka" || st1.DetectedMirror || st1.DetectedMyTeam != 1 {
		t.Fatalf("Tick 1 expected Kamchatka Std REDFOR (T1), got map=%q mirror=%v team=%d", st1.DetectedID, st1.DetectedMirror, st1.DetectedMyTeam)
	}
	if st1.PlayerCraft != "j_15t" {
		t.Fatalf("PlayerCraft = %q, want j_15t", st1.PlayerCraft)
	}
	if st1.SPI == nil {
		t.Fatalf("expected non-nil SPI")
	}
	if st1.SPI.TargetKey != "sam_sampt_01" || st1.SPI.SubRole != "T" || st1.SPI.Quality != "dead_on" {
		t.Fatalf("unexpected SPI: %+v", st1.SPI)
	}
	if math.Abs(st1.SPI.DistM-15.8) > 1.5 {
		t.Fatalf("SPI.DistM = %.1f m, want ~15.8 m", st1.SPI.DistM)
	}

	// Tick 2: friendly blip missing for 1st tick; Tick 3: missing for 2nd tick -> vanished + /hudmsg kill & intercept!
	tick = 2
	_ = p.PollOnce(context.Background())
	tick = 3
	st3 := p.PollOnce(context.Background())

	hot, ok := st3.HotSams["sam_sampt_01"]
	if !ok {
		t.Fatalf("expected sam_sampt_01 in HotSams, got %+v", st3.HotSams)
	}
	if hot.Kills != 1 || hot.Intercepts != 1 || hot.LastVictim != "WingmanBravo" {
		t.Fatalf("unexpected HotSam stats: %+v", hot)
	}
	if len(st3.LiveDeaths) == 0 || !st3.LiveDeaths[0].HasPos || st3.LiveDeaths[0].SiteKey != "sam_sampt_01" || st3.LiveDeaths[0].Confidence != "high" {
		t.Fatalf("unexpected LiveDeaths[0]: %+v", st3.LiveDeaths)
	}
	if len(st3.HudFeed) < 2 || st3.HudFeed[0].Kind != "sam_intercept" || st3.HudFeed[1].Kind != "sam_kill_air" {
		t.Fatalf("unexpected HudFeed: %+v", st3.HudFeed)
	}
}

func TestParseHudDestroyedComponents(t *testing.T) {
	cases := []struct {
		msg       string
		wantSys   string
		wantComp  string
	}{
		{`StrikerZero (F-35A) destroyed "S-300" radar`, "S-300", "radar"},
		{`StrikerZero (F-35A) destroyed "S-300" launcher`, "S-300", "launcher"},
		{`StrikerZero (Su-30SM2) destroyed FSAF SAMP/T (radar)`, "SAMP/T", "radar"},
		{`StrikerZero (Su-30SM2) destroyed FSAF SAMP/T (TEL)`, "SAMP/T", "launcher"},
		{`StrikerZero (Su-30SM2) destroyed ItO 90M`, "ItO 90M", "cover"},
		{`StrikerZero (F-15EX) destroyed Pantsir-S1`, "Pantsir-S1", "cover"},
	}
	for _, tc := range cases {
		p, ok := ParseHudDamageLine(tc.msg)
		if !ok || p.Kind != "sam_destroyed" || p.Sam.Canonical != tc.wantSys || p.Component != tc.wantComp {
			t.Errorf("ParseHudDamageLine(%q) = ok:%v sys:%q comp:%q, want sys:%q comp:%q",
				tc.msg, ok, p.Sam.Canonical, p.Component, tc.wantSys, tc.wantComp)
		}
	}
}

func TestPollerLiveSamLivenessLifecycle(t *testing.T) {
	span := 65536.0
	spanKm := 131.072

	kamStd := &model.NEMapBundle{
		MapID:  "kamchatka",
		Label:  "Kamchatka",
		Mirror: false,
		MinKm:  -65.536,
		SpanKm: spanKm,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: -50.0, ZKm: -35.0},
			{ID: "t2_main", Team: 2, XKm: 45.0, ZKm: 35.0},
		},
		SAMs: []model.SamSite{
			{
				Key:        "sam_sampt_01",
				Label:      "SAMP/T #01",
				System:     "SAMP/T",
				Team:       2,
				IsLong:     true,
				XKm:        34.6,
				ZKm:        -9.0,
				Grid:       "E7",
				Keypad:     4,
				CoverDesc:  "2x Crotale NG",
				CoverCount: 2,
				RangeKm:    45,
				Subs: []model.SubUnitOffset{
					{DxM: -6, DzM: -90, Role: "T"},
					{DxM: 0, DzM: 0, Role: "T"},
					{DxM: -79, DzM: -116, Role: "L"},
					{DxM: 107, DzM: -96, Role: "L"},
					{DxM: 131, DzM: 39, Role: "L"},
					{DxM: -44, DzM: 131, Role: "L"},
					{DxM: 36, DzM: -402, Role: "C"},
					{DxM: -401, DzM: -44, Role: "C"},
				},
			},
			{
				Key:        "sam_sampt_02",
				Label:      "SAMP/T #02",
				System:     "SAMP/T",
				Team:       2,
				IsLong:     true,
				XKm:        13.9,
				ZKm:        9.6,
				Grid:       "D5",
				Keypad:     6,
				CoverDesc:  "2x Crotale NG",
				CoverCount: 2,
				RangeKm:    45,
				Subs: []model.SubUnitOffset{
					{DxM: 0, DzM: 0, Role: "T"},
					{DxM: 60, DzM: -60, Role: "T"},
					{DxM: 100, DzM: 20, Role: "L"},
				},
			},
		},
	}

	toNorm := func(xKm, zKm float64) (float64, float64) {
		return (xKm + 65.536) / spanKm, (65.536 - zKm) / spanKm
	}

	tick := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"valid":   true,
				"map_min": []float64{-span, -span},
				"map_max": []float64{span, span},
			})
		case "/indicators":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "su_30sm2", "compass": 90.0})
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "H, m": 6500.0, "M": 1.05})
		case "/map_obj.json":
			px, py := toNorm(-20.0, -10.0)
			af1x, af1y := toNorm(-50.0, -35.0)
			af2x, af2y := toNorm(45.0, 35.0)
			objs := []map[string]any{
				{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": px, "y": py, "dx": 1, "dy": 0},
				{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": af1x, "sy": af1y, "ex": af1x, "ey": af1y},
				{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": af2x, "sy": af2y, "ex": af2x, "ey": af2y},
			}
			// Keep SPI on SAMP/T #01 for ticks 1..4
			if tick <= 4 {
				sx, sy := toNorm(34.60, -9.00)
				objs = append(objs, map[string]any{"type": "point_of_interest", "color": "#fa0C00", "icon": "point_of_interest", "x": sx, "y": sy})
			}
			// Spot enemy SAM #01 live on tick 1..4
			if tick <= 4 {
				ex, ey := toNorm(34.60, -9.00)
				objs = append(objs, map[string]any{"type": "ground_model", "color": "#fa0C00", "icon": "SAM", "x": ex, "y": ey})
			}
			// Spot enemy SAM #02 live on tick 1..4, then vanish on ticks 5 & 6 (no SPI needed!)
			if tick <= 4 {
				ex2, ey2 := toNorm(13.90, 9.60)
				objs = append(objs, map[string]any{"type": "ground_model", "color": "#fa0C00", "icon": "Radar", "x": ex2, "y": ey2})
			}
			_ = json.NewEncoder(w).Encode(objs)
		case "/hudmsg":
			var dmg []map[string]any
			switch {
			case tick == 2:
				dmg = []map[string]any{
					{"id": 101, "time": 300, "msg": `StrikerZero (Su-30SM2) destroyed FSAF SAMP/T (radar)`},
				}
			case tick == 4:
				dmg = []map[string]any{
					{"id": 102, "time": 310, "msg": `StrikerZero (Su-30SM2) destroyed FSAF SAMP/T (radar)`},
				}
			case tick == 6:
				dmg = []map[string]any{
					{"id": 103, "time": 340, "msg": `PilotAlpha (Su-30SM2) destroyed FSAF SAMP/T (radar)`},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": dmg})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(srv.URL)
	p.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{kamStd})

	// Tick 1: both SAMP/T #01 and #02 spotted live -> alive
	tick = 1
	st1 := p.PollOnce(context.Background())
	s1 := st1.SamStatuses["sam_sampt_01"]
	if s1.Status != "alive" || s1.RadarsTotal != 2 || s1.LaunchersTotal != 4 || s1.CoverTotal != 2 || !s1.SpottedLive {
		t.Fatalf("Tick 1 expected sam_sampt_01 alive (2R/4L/2C), got %+v", s1)
	}

	// Tick 2: 1st radar destroyed with SPI on SAMP/T #01 -> degraded (1/2 RDR)
	tick = 2
	st2 := p.PollOnce(context.Background())
	s1 = st2.SamStatuses["sam_sampt_01"]
	if s1.Status != "degraded" || s1.RadarsKilled != 1 {
		t.Fatalf("Tick 2 expected sam_sampt_01 degraded (1/2 RDR), got %+v", s1)
	}

	// Tick 4: 2nd radar destroyed with SPI on SAMP/T #01 -> dead (2/2 RDR)
	tick = 3
	_ = p.PollOnce(context.Background())
	tick = 4
	st4 := p.PollOnce(context.Background())
	s1 = st4.SamStatuses["sam_sampt_01"]
	if s1.Status != "dead" || s1.RadarsKilled != 2 {
		t.Fatalf("Tick 4 expected sam_sampt_01 dead (2/2 RDR), got %+v", s1)
	}
	if len(st4.SamSystemSummary) == 0 || st4.SamSystemSummary[0].System != "SAMP/T" || st4.SamSystemSummary[0].DeadCount != 1 || st4.SamSystemSummary[0].RadarsKilled != 2 {
		t.Fatalf("Tick 4 unexpected SamSystemSummary: %+v", st4.SamSystemSummary)
	}

	// Tick 5-6: SAMP/T #02 radar blip vanishes with NO SPI -> attributed to SAMP/T #02 with high confidence!
	tick = 5
	_ = p.PollOnce(context.Background())
	tick = 6
	st6 := p.PollOnce(context.Background())
	s2 := st6.SamStatuses["sam_sampt_02"]
	if s2.Status != "degraded" || s2.RadarsKilled != 1 || s2.Confidence != "high" {
		t.Fatalf("Tick 6 expected sam_sampt_02 degraded via vanished blip (high conf), got %+v", s2)
	}
	if len(st6.HudFeed) == 0 || st6.HudFeed[0].Component != "radar" || st6.HudFeed[0].SiteKey != "sam_sampt_02" {
		t.Fatalf("Tick 6 unexpected HudFeed[0]: %+v", st6.HudFeed)
	}
}

func TestPollerNorthernIslandsLoadingHiccupAndHangarReset(t *testing.T) {
	if got := InferTeamFromCraft("f_16am_block_15_mlu_belgium"); got != 2 {
		t.Fatalf("InferTeamFromCraft(f_16am_block_15_mlu_belgium) = %d, want 2", got)
	}

	niStd := &model.NEMapBundle{
		MapID: "northern_islands", Label: "Northern Islands", Mirror: false, MinKm: -131.072, SpanKm: 262.144,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: 15.5, ZKm: -80.6},
			{ID: "t2_main", Team: 2, XKm: 30.8, ZKm: 53.4},
		},
	}
	niMir := &model.NEMapBundle{
		MapID: "northern_islands", Label: "Northern Islands", Mirror: true, MinKm: -131.072, SpanKm: 262.144,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: 30.8, ZKm: 53.4},
			{ID: "t2_main", Team: 2, XKm: 15.5, ZKm: -80.6},
		},
	}
	kamStd := &model.NEMapBundle{
		MapID: "kamchatka", Label: "Kamchatka", Mirror: false, MinKm: -65.536, SpanKm: 131.072,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: -40.4, ZKm: -59.0},
			{ID: "t2_main", Team: 2, XKm: 52.3, ZKm: 52.6},
		},
	}

	toNorm := func(xKm, zKm, minKm, spanKm float64) (float64, float64) {
		maxKm := minKm + spanKm
		return (xKm - minKm) / spanKm, (maxKm - zKm) / spanKm
	}

	step := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			switch step {
			case 4: // Hangar
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": false})
			case 5: // New match on Kamchatka (131 km)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"valid": true, "map_min": []float64{-65536, -65536}, "map_max": []float64{65536, 65536},
				})
			default: // Northern Islands (262 km)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"valid": true, "map_min": []float64{-131072, -131072}, "map_max": []float64{131072, 131072},
				})
			}
		case "/indicators":
			if step == 5 {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "su_30sm2"})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "f_16am_block_15_mlu_belgium"})
			}
		case "/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": true})
		case "/map_obj.json":
			switch step {
			case 1: // Loading tick: empty map_obj.json MUST NOT guess archipelago/city!
				_ = json.NewEncoder(w).Encode([]any{})
			case 2: // Northern Islands Mirror airfields + 4 dummy (0.5, 0.5) placeholders
				f1x, f1y := toNorm(15.2, -80.5, -131.072, 262.144)
				e1x, e1y := toNorm(30.7, 53.0, -131.072, 262.144)
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": f1x, "sy": f1y, "ex": f1x, "ey": f1y},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": e1x, "sy": e1y, "ex": e1x, "ey": e1y},
					{"type": "airfield", "color": "#174DFF", "icon": "none", "x": 0.5, "y": 0.5},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "x": 0.5, "y": 0.5},
				})
			case 3: // Mid-match 1-tick hiccup: MUST preserve confirmed northern_islands/mirror/T2!
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{"type": "aircraft", "color": "#faC81E", "icon": "Player", "x": 0.4, "y": 0.6},
				})
			case 5: // Fresh Kamchatka Std REDFOR match after hangar reset
				f1x, f1y := toNorm(-40.4, -59.0, -65.536, 131.072)
				e1x, e1y := toNorm(52.3, 52.6, -65.536, 131.072)
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": f1x, "sy": f1y, "ex": f1x, "ey": f1y},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": e1x, "sy": e1y, "ex": e1x, "ey": e1y},
				})
			default:
				_ = json.NewEncoder(w).Encode([]any{})
			}
		case "/hudmsg":
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(srv.URL)
	p.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{niStd, niMir, kamStd})

	// Step 1: empty loading tick MUST stay empty (no false guess to archipelago/city)
	step = 1
	st1 := p.PollOnce(context.Background())
	if st1.DetectedID != "" || st1.MatchSignature != "" {
		t.Fatalf("Step 1 loading tick guessed map=%q sig=%q, want empty", st1.DetectedID, st1.MatchSignature)
	}

	// Step 2: real NI Mirror airfields lock northern_islands / mirror=true / T2
	step = 2
	st2 := p.PollOnce(context.Background())
	if st2.DetectedID != "northern_islands" || !st2.DetectedMirror || st2.DetectedMyTeam != 2 {
		t.Fatalf("Step 2 expected northern_islands/mirror/T2, got %+v", st2)
	}

	// Step 3: mid-match hiccup preserves confirmed NI Mirror match (never flips to live_wt!)
	step = 3
	st3 := p.PollOnce(context.Background())
	if st3.DetectedID != "northern_islands" || !st3.DetectedMirror || st3.DetectedMyTeam != 2 {
		t.Fatalf("Step 3 hiccup dropped confirmed match, got %+v", st3)
	}

	// Step 4: hangar clears state cleanly
	step = 4
	st4 := p.PollOnce(context.Background())
	if st4.InMatch {
		t.Fatalf("Step 4 hangar expected InMatch=false, got %+v", st4)
	}

	// Step 5: new match detects Kamchatka Std REDFOR cleanly
	step = 5
	st5 := p.PollOnce(context.Background())
	if st5.DetectedID != "kamchatka" || st5.DetectedMirror || st5.DetectedMyTeam != 1 {
		t.Fatalf("Step 5 expected kamchatka/std/T1, got %+v", st5)
	}
}

func TestPollerBrokenMapInfoValidFalseRecovery(t *testing.T) {
	niStd := &model.NEMapBundle{
		MapID: "northern_islands", Label: "Northern Islands", Mirror: false, MinKm: -131.072, SpanKm: 262.144,
		Airfields: []model.AirfieldSite{
			{ID: "t1_main", Team: 1, XKm: 15.556, ZKm: -80.597},
			{ID: "t1_f1", Team: 1, XKm: -5.638, ZKm: -32.069},
			{ID: "t2_main", Team: 2, XKm: 30.848, ZKm: 53.376},
			{ID: "t2_f1", Team: 2, XKm: 36.419, ZKm: 26.030},
		},
	}
	niMir := &model.NEMapBundle{
		MapID: "northern_islands", Label: "Northern Islands", Mirror: true, MinKm: -131.072, SpanKm: 262.144,
		Airfields: []model.AirfieldSite{
			{ID: "t2_main", Team: 2, XKm: 15.556, ZKm: -80.597},
			{ID: "t2_f1", Team: 2, XKm: -5.638, ZKm: -32.069},
			{ID: "t1_main", Team: 1, XKm: 30.848, ZKm: 53.376},
			{ID: "t1_f1", Team: 1, XKm: 36.419, ZKm: 26.030},
		},
	}

	inBrokenMatch := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/map_info.json":
			// Real WT 2.63+ bug: returns {"valid": false} mid-match with no bounds!
			_ = json.NewEncoder(w).Encode(map[string]any{"valid": false})
		case "/indicators":
			if inBrokenMatch {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "type": "f_35a"})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": false})
			}
		case "/state":
			if inBrokenMatch {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": true, "H, m": 32.0})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"valid": false})
			}
		case "/map_obj.json":
			if inBrokenMatch {
				// Real normalized 0..1 airfields captured from Northern Islands Mirror + dummy (0.5, 0.5) placeholders
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": 0.474589, "sy": 0.624161, "ex": 0.480808, "ey": 0.619676},
					{"type": "airfield", "color": "#174DFF", "icon": "none", "sx": 0.555917, "sy": 0.814456, "ex": 0.559661, "ey": 0.799664},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": 0.619116, "sy": 0.290455, "ex": 0.615419, "ey": 0.305063},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "sx": 0.641971, "sy": 0.397650, "ex": 0.637661, "ey": 0.403992},
					{"type": "airfield", "color": "#174DFF", "icon": "none", "x": 0.5, "y": 0.5},
					{"type": "airfield", "color": "#fa0C00", "icon": "none", "x": 0.5, "y": 0.5},
				})
			} else {
				_ = json.NewEncoder(w).Encode([]any{})
			}
		case "/hudmsg":
			_ = json.NewEncoder(w).Encode(map[string]any{"events": []any{}, "damage": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(srv.URL)
	p.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{niStd, niMir})

	st := p.PollOnce(context.Background())
	if !st.InMatch {
		t.Fatalf("expected InMatch=true even with map_info.valid=false, got %+v", st)
	}
	if st.DetectedID != "northern_islands" || !st.DetectedMirror || st.DetectedMyTeam != 2 || st.DetectedMode != "nuclear_escalation" {
		t.Fatalf("expected northern_islands/mirror/T2, got map=%q mir=%v team=%d mode=%q", st.DetectedID, st.DetectedMirror, st.DetectedMyTeam, st.DetectedMode)
	}
	if math.Abs(st.MapMinKm-(-131.072)) > 0.01 || math.Abs(st.MapSpanKm-262.144) > 0.01 {
		t.Fatalf("expected recovered NI bounds (-131.072, span 262.144), got min=%.3f span=%.3f", st.MapMinKm, st.MapSpanKm)
	}
	if len(st.Objects) < 2 || math.Abs(st.Objects[1].XKm-15.15) > 0.5 || math.Abs(st.Objects[1].ZKm-(-80.50)) > 0.5 {
		t.Fatalf("unexpected projected airfield coords: %+v", st.Objects[1])
	}

	// Real hangar: valid=false AND empty map_obj.json -> InMatch=false
	inBrokenMatch = false
	stHangar := p.PollOnce(context.Background())
	if stHangar.InMatch {
		t.Fatalf("expected InMatch=false in hangar, got %+v", stHangar)
	}
}
