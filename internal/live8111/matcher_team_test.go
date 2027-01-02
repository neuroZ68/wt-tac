package live8111

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

func TestInferTeamFromCraftCoversAllCatalogAircraftAndTanks(t *testing.T) {
	// Explicit regression checks for France, Japan, minor-nation Soviet exports, and ground spawns.
	explicit := []struct {
		craft string
		want  int
	}{
		// Japan BLUFOR (including Malaysian Su-30MKM & MiG-29N, Thai JAS39C, F-2A, F-1, T-2)
		{"su_30mkm", 2},
		{"mig_29n", 2},
		{"f_2a", 2},
		{"f_2a_adtw", 2},
		{"f_35a_japan", 2},
		{"f_15j_kai", 2},
		{"fa_18d_late_malaysia", 2},
		{"saab_jas39c_thailand", 2},
		{"alpha_jet_th_phase_1", 2},
		{"hawk_209_indonesia", 2},
		{"f1", 2},
		{"t2", 2},
		{"t2_early", 2},
		{"tankModels/jp_type_10", 2},
		// France BLUFOR (Rafale, Mirage, Jaguar, Super Etendard, Benelux F-16/F-35)
		{"rafale_c_f3", 2},
		{"rafale_m_f3r", 2},
		{"mirage_2000_5f", 2},
		{"mirage_2000_9ead_uae", 2},
		{"f_35a_netherlands", 2},
		{"f_16am_block_15_mlu_belgium", 2},
		{"f_16am_block_20_mlu_netherlands", 2},
		{"jaguar_a", 2},
		{"jaguar_e", 2},
		{"super_etendard_97", 2},
		{"nf_5a_netherlands", 2},
		{"tankModels/fr_leclerc_s2", 2},
		// Other BLUFOR exports
		{"mig_29k_india", 2},
		{"mig-21_bison", 2},
		{"mig_29_9_12g", 2},
		{"mig_29_9_12_sniper", 2},
		{"mig_21_2000_iaf", 2},
		{"su_22m4", 2},
		// REDFOR (USSR / China)
		{"su_30sm2", 1},
		{"su_35s", 1},
		{"j_15t", 1},
		{"j_16", 1},
		{"a_5c", 1},
		{"f_6c_pakistan", 1},
		{"f_16a_block_20_mlu", 1},
		{"f_16a_block_72v_china", 1},
		{"mirage_2000_5ei", 1},
		{"tankModels/ussr_t_80bvm", 1},
		{"tankModels/cn_ztz_99a", 1},
		// Killstreaks stay neutral (0)
		{"f_2a_killstreak", 0},
	}

	for _, tc := range explicit {
		if got := InferTeamFromCraft(tc.craft); got != tc.want {
			t.Errorf("InferTeamFromCraft(%q) = %d, want %d", tc.craft, got, tc.want)
		}
	}

	// Exhaustive audit against the embedded 302-aircraft catalog so ZERO aircraft regress!
	catPath := filepath.Join("..", "strategy", "aircraft_catalog.json")
	raw, err := os.ReadFile(catPath)
	if err != nil {
		t.Fatalf("read aircraft_catalog.json: %v", err)
	}
	var catalog []struct {
		ID     string `json:"id"`
		Nation string `json:"nation"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("unmarshal aircraft_catalog.json: %v", err)
	}
	for _, a := range catalog {
		nat := strings.ToLower(strings.TrimSpace(a.Nation))
		want := 2
		if nat == "ussr" || nat == "china" {
			want = 1
		}
		if got := InferTeamFromCraft(a.ID); got != want {
			t.Errorf("catalog %s (%s): InferTeamFromCraft=%d, want %d", a.ID, a.Nation, got, want)
		}
	}
}

func makeSymmetricBundles() (*model.NEMapBundle, *model.NEMapBundle) {
	// Std: Team 1 at (-20, 10), Team 2 at (+20, -10).
	// Mirror: Team 2 at (-20, 10), Team 1 at (+20, -10).
	std := &model.NEMapBundle{
		MapID:  "city",
		Label:  "South Eastern City",
		Mirror: false,
		MinKm:  -65.536,
		SpanKm: 131.072,
		Airfields: []model.AirfieldSite{
			{ID: "af_a1", Team: 1, XKm: -30, ZKm: 20},
			{ID: "af_a2", Team: 1, XKm: -25, ZKm: 15},
			{ID: "af_b1", Team: 2, XKm: 30, ZKm: -20},
			{ID: "af_b2", Team: 2, XKm: 25, ZKm: -15},
		},
		SAMs: []model.SamSite{
			{Key: "t1_sam_01", Label: "S-300 #01", System: "S-300", Team: 1, IsLong: true, XKm: -20, ZKm: 10, RangeKm: 55},
			{Key: "t2_sam_01", Label: "SAMP/T #01", System: "SAMP/T", Team: 2, IsLong: true, XKm: 20, ZKm: -10, RangeKm: 48},
		},
	}
	mir := &model.NEMapBundle{
		MapID:  "city",
		Label:  "South Eastern City",
		Mirror: true,
		MinKm:  -65.536,
		SpanKm: 131.072,
		Airfields: []model.AirfieldSite{
			{ID: "af_a1", Team: 2, XKm: -30, ZKm: 20},
			{ID: "af_a2", Team: 2, XKm: -25, ZKm: 15},
			{ID: "af_b1", Team: 1, XKm: 30, ZKm: -20},
			{ID: "af_b2", Team: 1, XKm: 25, ZKm: -15},
		},
		SAMs: []model.SamSite{
			{Key: "t2_sam_01", Label: "SAMP/T #01", System: "SAMP/T", Team: 2, IsLong: true, XKm: -20, ZKm: 10, RangeKm: 48},
			{Key: "t1_sam_01", Label: "S-300 #01", System: "S-300", Team: 1, IsLong: true, XKm: 20, ZKm: -10, RangeKm: 55},
		},
	}
	return std, mir
}

func makeSideAFriendlyMapObjs() []wtMapObj {
	// Normalized positions on 131.072km map (-65.536..+65.536) where Side A (-30, 20) & (-25, 15) are BLUE friendly
	// and Side B (+30, -20) & (+25, -15) are RED enemy.
	toNorm := func(xKm, zKm float64) (float64, float64) {
		return (xKm + 65.536) / 131.072, (65.536 - zKm) / 131.072
	}
	a1x, a1y := toNorm(-30, 20)
	a2x, a2y := toNorm(-25, 15)
	b1x, b1y := toNorm(30, -20)
	b2x, b2y := toNorm(25, -15)
	px, py := toNorm(-10, 5)
	return []wtMapObj{
		{Type: "airfield", Color: "#174DFF", X: a1x, Y: a1y, Sx: a1x, Sy: a1y, Ex: a1x + 0.005, Ey: a1y},
		{Type: "airfield", Color: "#174DFF", X: a2x, Y: a2y, Sx: a2x, Sy: a2y, Ex: a2x + 0.005, Ey: a2y},
		{Type: "airfield", Color: "#fa0C00", X: b1x, Y: b1y, Sx: b1x, Sy: b1y, Ex: b1x + 0.005, Ey: b1y},
		{Type: "airfield", Color: "#fa0C00", X: b2x, Y: b2y, Sx: b2x, Sy: b2y, Ex: b2x + 0.005, Ey: b2y},
		{Type: "aircraft", Icon: "Player", Color: "#faC81E", X: px, Y: py},
	}
}

func TestPollerJapanSu30MKMAndFrenchHudAutoCorrection(t *testing.T) {
	std, mir := makeSymmetricBundles()
	p := NewPoller("")
	p.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{std, mir})

	mi := wtMapInfo{
		Valid:  true,
		MapMin: []float64{-65536, -65536},
		MapMax: []float64{65536, 65536},
	}
	objs := makeSideAFriendlyMapObjs()

	// 1. Japanese Su-30MKM spawning on Side A -> MUST detect BLUE Mirrored (Mirror=true, MyTeam=2), NOT RED Std!
	st := p.processPollPayload(pollRawPayload{
		now:             time.Unix(1000, 0),
		hasValidMapInfo: true,
		mapInfo:         mi,
		rawObjs:         objs,
		indMap:          map[string]any{"valid": true, "type": "su_30mkm"},
		hudOK:           true,
	}, false)
	if !st.DetectedMirror || st.DetectedMyTeam != 2 {
		t.Fatalf("Japanese Su-30MKM on Side A: got mirror=%v team=%d, want mirror=true team=2 (BLUE Mirrored)", st.DetectedMirror, st.DetectedMyTeam)
	}

	// 2. Now suppose NE matchmaker ACTUALLY put a French Rafale on REDFOR (Team 1, Std, Mirror=false)
	// Initial spawn guesses BLUFOR Mirrored (soft prior). Then Rafale destroys an enemy "FSAF SAMP/T" radar ->
	// Poller MUST automatically override the soft craft prior and flip to RED Std (Mirror=false, MyTeam=1)!
	p2 := NewPoller("")
	p2.Matcher = NewNEBundleMatcher([]*model.NEMapBundle{std, mir})
	st0 := p2.processPollPayload(pollRawPayload{
		now:             time.Unix(2000, 0),
		hasValidMapInfo: true,
		mapInfo:         mi,
		rawObjs:         objs,
		indMap:          map[string]any{"valid": true, "type": "rafale_c_f3"},
		hudOK:           true,
	}, false)
	if !st0.DetectedMirror || st0.DetectedMyTeam != 2 {
		t.Fatalf("initial Rafale soft prior: got mirror=%v team=%d, want mirror=true team=2", st0.DetectedMirror, st0.DetectedMyTeam)
	}

	st1 := p2.processPollPayload(pollRawPayload{
		now:             time.Unix(2010, 0),
		hasValidMapInfo: true,
		mapInfo:         mi,
		rawObjs:         objs,
		indMap:          map[string]any{"valid": true, "type": "rafale_c_f3"},
		hudOK:           true,
		hudResp: wtHudMsgResp{
			Damage: []wtHudMsgItem{
				{ID: 101, Time: 95, Msg: `WateryFlaminguy (Rafale C F3) destroyed FSAF SAMP/T (radar)`},
			},
		},
	}, false)
	if st1.DetectedMirror || st1.DetectedMyTeam != 1 {
		t.Fatalf("Rafale destroying BLUFOR SAMP/T MUST auto-flip to REDFOR Std (mirror=false, team=1); got mirror=%v team=%d", st1.DetectedMirror, st1.DetectedMyTeam)
	}

	// 3. Subsequent ticks with rafale_c_f3 MUST NOT overwrite the HUD-confirmed REDFOR side!
	st2 := p2.processPollPayload(pollRawPayload{
		now:             time.Unix(2015, 0),
		hasValidMapInfo: true,
		mapInfo:         mi,
		rawObjs:         objs,
		indMap:          map[string]any{"valid": true, "type": "rafale_c_f3"},
		hudOK:           true,
	}, false)
	if st2.DetectedMirror || st2.DetectedMyTeam != 1 {
		t.Fatalf("subsequent craft tick overwrote HUD-confirmed side: got mirror=%v team=%d", st2.DetectedMirror, st2.DetectedMyTeam)
	}

	// 4. Manual override (1-click Flip Side) locks user side and is NEVER overwritten by soft craft ticks!
	liveSnap, ok := p2.SetManualMatchOverride("city", true, 2)
	if !ok || !liveSnap.DetectedMirror || liveSnap.DetectedMyTeam != 2 {
		t.Fatalf("SetManualMatchOverride failed: ok=%v mirror=%v team=%d", ok, liveSnap.DetectedMirror, liveSnap.DetectedMyTeam)
	}
	st3 := p2.processPollPayload(pollRawPayload{
		now:             time.Unix(2020, 0),
		hasValidMapInfo: true,
		mapInfo:         mi,
		rawObjs:         objs,
		indMap:          map[string]any{"valid": true, "type": "su_35s"},
		hudOK:           true,
	}, false)
	if !st3.DetectedMirror || st3.DetectedMyTeam != 2 {
		t.Fatalf("manual override was overwritten by subsequent tick: got mirror=%v team=%d", st3.DetectedMirror, st3.DetectedMyTeam)
	}
}
