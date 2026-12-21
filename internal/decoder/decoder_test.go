package decoder

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/game"
	"github.com/wttac/wt-tac/internal/model"
)

func testReplayFile(envKey, defaultName string) string {
	if p := strings.TrimSpace(os.Getenv(envKey)); p != "" {
		return p
	}
	if dir := strings.TrimSpace(os.Getenv("WT_TEST_REPLAY_DIR")); dir != "" && defaultName != "" {
		return filepath.Join(dir, defaultName)
	}
	return ""
}

func TestDecodeNEAndARBAndTrends(t *testing.T) {
	neReplayPath := testReplayFile("WT_TEST_NE_REPLAY", "#2026.12.12 23.21.39.wrpl")
	arbReplayPath := testReplayFile("WT_TEST_ARB_REPLAY", "#2026.12.13 14.06.36.wrpl")
	if neReplayPath == "" {
		t.Skip("set WT_TEST_REPLAY_DIR or WT_TEST_NE_REPLAY to run local replay fixture integration test")
	}
	if _, err := os.Stat(neReplayPath); err != nil {
		t.Skipf("NE replay fixture missing: %v", err)
	}
	if arbReplayPath == "" {
		t.Skip("set WT_TEST_REPLAY_DIR or WT_TEST_ARB_REPLAY to run local replay fixture integration test")
	}
	if _, err := os.Stat(arbReplayPath); err != nil {
		t.Skipf("ARB replay fixture missing: %v", err)
	}

	neMatch, err := DecodeFile(neReplayPath, "")
	if err != nil {
		t.Fatalf("DecodeFile(NE): %v", err)
	}
	if neMatch.Header.GameType != model.ModeNuclearEscalation {
		t.Errorf("NE GameType = %q, want %q", neMatch.Header.GameType, model.ModeNuclearEscalation)
	}
	if neMatch.Header.MapSpanKm <= 0 {
		t.Errorf("NE MapSpanKm = %v, want > 0", neMatch.Header.MapSpanKm)
	}
	if neMatch.Review.PlayerName == "" {
		t.Errorf("NE focus player name empty")
	}
	if len(neMatch.Ordnance) == 0 {
		t.Errorf("NE Ordnance events empty, expected non-empty")
	}
	if len(neMatch.Tracks) == 0 {
		t.Errorf("NE FlightTracks empty")
	}
	if len(neMatch.Enemy.TopAirKillers) == 0 {
		t.Errorf("NE EnemyTeamAnalysis invalid: %+v", neMatch.Enemy)
	}
	if len(neMatch.Review.CoachingNotes) == 0 {
		t.Errorf("NE CoachingNotes empty")
	}
	if len(neMatch.ClientNotes) == 0 {
		t.Errorf("NE ClientNotes empty")
	}

	arbMatch, err := DecodeFile(arbReplayPath, "")
	if err != nil {
		t.Fatalf("DecodeFile(ARB): %v", err)
	}
	if arbMatch.Header.GameType != model.ModeAirRB {
		t.Errorf("ARB GameType = %q, want %q", arbMatch.Header.GameType, model.ModeAirRB)
	}
	if arbMatch.Review.PlayerName == "" {
		t.Errorf("ARB focus player name empty")
	}
	if len(arbMatch.Enemy.FurballHotspots) == 0 {
		t.Errorf("ARB Enemy.FurballHotspots empty")
	}
	if arbMatch.Enemy.OpeningStrategy == "" || len(arbMatch.Enemy.CounterTactics) == 0 {
		t.Errorf("ARB Enemy strategy/tactics missing: %+v", arbMatch.Enemy)
	}

	// Test DecodeAndCache roundtrip.
	cacheDir := t.TempDir()
	cached1, err := DecodeAndCache(arbMatch.Meta, cacheDir, "", false)
	if err != nil {
		t.Fatalf("DecodeAndCache first: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, cached1.Meta.ID+".meta.json")); err != nil {
		t.Errorf("expected cached .meta.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, cached1.Meta.ID+".decoded.json")); err != nil {
		t.Errorf("expected cached .decoded.json: %v", err)
	}
	cached2, err := DecodeAndCache(arbMatch.Meta, cacheDir, "", false)
	if err != nil {
		t.Fatalf("DecodeAndCache cached hit: %v", err)
	}
	if cached2.Meta.ID != cached1.Meta.ID || cached2.Review.Score != cached1.Review.Score {
		t.Errorf("cached reload mismatch: %+v vs %+v", cached2.Review, cached1.Review)
	}

	// Test ComputeTrends.
	trends := ComputeTrends([]*model.DecodedMatch{neMatch, arbMatch})
	if trends.MatchCount != 2 {
		t.Errorf("Trends MatchCount = %d, want 2", trends.MatchCount)
	}
	if trends.TotalScore != neMatch.Review.Score+arbMatch.Review.Score {
		t.Errorf("Trends TotalScore = %d, want %d", trends.TotalScore, neMatch.Review.Score+arbMatch.Review.Score)
	}
	if len(trends.Points) != 2 || len(trends.KillRangesKm) == 0 {
		t.Errorf("Trends missing details: points=%d ranges=%d", len(trends.Points), len(trends.KillRangesKm))
	}
}

func TestDecodeLocalReplaysNoOOMAndValidJSON(t *testing.T) {
	paths := []string{
		testReplayFile("WT_TEST_EXTRA_NE_REPLAY", "#2026.12.17 20.58.35.wrpl"),
		testReplayFile("WT_TEST_EXTRA_ARB_REPLAY", "#2026.12.17 23.49.13.wrpl"),
	}
	tested := 0
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		tested++
		m, err := DecodeFile(p, "")
		if err != nil {
			t.Fatalf("DecodeFile(%s): %v", filepath.Base(p), err)
		}
		b, err := json.Marshal(m)
		if err != nil || len(b) == 0 {
			t.Fatalf("json.Marshal(%s) failed: err=%v len=%d", filepath.Base(p), err, len(b))
		}
		if m.Enemy.AvgPeakAltM < 0 || m.Enemy.AvgPeakAltM > 35000 {
			t.Errorf("%s invalid Enemy.AvgPeakAltM = %v", filepath.Base(p), m.Enemy.AvgPeakAltM)
		}
		for _, tr := range m.Tracks {
			if tr.PeakAltM > 40000 || tr.SpawnAltM > 40000 || math.IsNaN(tr.PeakAltM) {
				t.Errorf("%s invalid track %s alts: spawn=%v peak=%v", filepath.Base(p), tr.PlayerName, tr.SpawnAltM, tr.PeakAltM)
			}
		}
		if len(m.Tracks) < 10 {
			t.Errorf("%s expected >= 10 tracks, got %d", filepath.Base(p), len(m.Tracks))
		}
	}
	if tested == 0 {
		t.Skip("set WT_TEST_REPLAY_DIR to run local multi-replay validation")
	}
}

func TestAIAnalysisPersistenceAndBriefingPacket(t *testing.T) {
	tmp := t.TempDir()
	analysis := &model.ReplayAIAnalysis{
		ReplayID:     "test_replay_1",
		Author:       "Unit Test · MCP",
		Grade:        "A-",
		Headline:     "Strong BVR discipline, watch SHORAD egress",
		Summary:      "Solid sortie summary.",
		KeyTakeaways: []string{"Stay above 5 km until SEAD completes"},
		Annotations: []model.TimelineAnnotation{
			{ID: "a1", TSec: 120, Label: "First Kill", Kind: "bvr"},
		},
		Layers: []model.CustomLayer{
			{
				ID:      "ai_corridor",
				Name:    "AI Corridor",
				Visible: true,
				Shapes: []model.MapShape{
					{ID: "s1", Kind: "polyline", Color: "#22d3ee", Points: [][2]float64{{0, 0}, {10, 10}}},
				},
			},
		},
	}
	if err := SaveAIAnalysis(tmp, analysis); err != nil {
		t.Fatalf("SaveAIAnalysis failed: %v", err)
	}
	loaded := LoadAIAnalysis(tmp, "test_replay_1")
	if loaded == nil || loaded.Grade != "A-" || loaded.Headline != analysis.Headline || len(loaded.Layers) != 1 || loaded.Layers[0].Scope != "replay" {
		t.Fatalf("unexpected LoadAIAnalysis result: %+v", loaded)
	}

	// BuildAIBriefingPacket works on synthetic match
	pkt := BuildAIBriefingPacket(&model.DecodedMatch{
		Meta:   model.ReplayMeta{ID: "test_replay_1", MapLabel: "Archipelago"},
		Header: model.ReplayHeader{DurationS: 600, MapID: "archipelago", GameType: model.ModeNuclearEscalation},
		Review: model.PlayerReview{PlayerName: "PilotAlpha", PlayerID: 1, Team: 2, Outcome: "Victory"},
		Tracks: []model.FlightTrack{
			{
				PlayerID: 1, PlayerName: "PilotAlpha", Team: 2, ModelName: "f_15ex",
				StartSec: 120, EndSec: 500, PeakAltM: 5000,
				Points: []model.TrackPoint{
					{T: 120, X: 10, Y: 500, Z: -10, SpeedKmh: 700},
					{T: 300, X: 25, Y: 5000, Z: -20, SpeedKmh: 1200},
				},
			},
		},
	}, nil, "Why did I lose speed?")
	if pkt["userPrompt"] != "Why did I lose speed?" || pkt["sorties"] == nil || pkt["publishInstructions"] == nil {
		t.Fatalf("unexpected briefing packet keys: %+v", pkt)
	}
}

func TestParseAircraftUnitStorageAndInterpGapGuard(t *testing.T) {
	f15Raw := []byte(strings.Join([]string{
		"f_15ex_aim_120a", "f_15ex_aim_120c", "f_15ex_aim_120d",
		"slot", "aim_120d_x2_slot3", "aim_9x_slot1", "agm_154a1_slot8",
	}, "\x00"))
	lo := parseAircraftUnitStorage(f15Raw, "f_15ex")
	if !slices.Equal(lo.ARH, []string{"us_aim_120d"}) {
		t.Fatalf("expected only equipped us_aim_120d after slot marker, got %v", lo.ARH)
	}
	if !slices.Equal(lo.IR, []string{"us_aim_9x_block_2"}) {
		t.Fatalf("expected us_aim_9x_block_2, got %v", lo.IR)
	}
	if !slices.Equal(lo.AGM, []string{"us_agm_154a1_jsow"}) {
		t.Fatalf("expected us_agm_154a1_jsow, got %v", lo.AGM)
	}

	suRaw := []byte(strings.Join([]string{
		"su_30sm2_r_77_1", "slot", "r77_fuse_x2_slot6", "r74m2_slot12", "kh_31a_slot5",
	}, "\x00"))
	loSu := parseAircraftUnitStorage(suRaw, "su_30sm2")
	if !slices.Equal(loSu.ARH, []string{"su_r_77_1"}) {
		t.Fatalf("expected su_r_77_1 (upgraded via mod flag), got %v", loSu.ARH)
	}
	if !slices.Equal(loSu.IR, []string{"su_r_74m2"}) || !slices.Equal(loSu.AGM, []string{"su_kh_31ad"}) {
		t.Fatalf("unexpected Su-30SM2 loadout: %+v", loSu)
	}

	// Verify interpEntityPos rejects huge FM tracking gaps instead of returning frozen airfield hdg=0
	gappedPath := []game.SpaceTime{
		{Time: 1986000, X: 35426, Y: 736, Z: 34696},
		{Time: 2197000, X: -12000, Y: 4800, Z: 8000},
	}
	if _, _, _, _, _, ok := interpEntityPos(gappedPath, 2040000); ok {
		t.Fatalf("expected interpEntityPos to reject 211s gap, got ok=true")
	}

	// Verify normal continuous flight interpolates position, heading & speed accurately
	goodPath := []game.SpaceTime{
		{Time: 10000, X: 0, Y: 4000, Z: 0},
		{Time: 11000, X: -300, Y: 4000, Z: -300},
		{Time: 12000, X: -600, Y: 4000, Z: -600},
	}
	x, y, z, hdg, spd, ok := interpEntityPos(goodPath, 11000)
	if !ok || math.Abs(x+300) > 1 || math.Abs(z+300) > 1 || math.Abs(y-4000) > 1 || math.Abs(hdg-225) > 1 || spd < 1500 {
		t.Fatalf("unexpected goodPath interp: x=%.1f y=%.1f z=%.1f hdg=%.1f spd=%.1f ok=%v", x, y, z, hdg, spd, ok)
	}
}

func TestDecodeWT263FMFixAndSpecificARH(t *testing.T) {
	replayPath := testReplayFile("WT_TEST_263_REPLAY", "#2026.12.19 22.13.23.wrpl")
	if replayPath == "" {
		t.Skip("set WT_TEST_REPLAY_DIR or WT_TEST_263_REPLAY to run WT 2.63+ FM integration test")
	}
	if _, err := os.Stat(replayPath); err != nil {
		t.Skipf("WT 2.63+ replay fixture missing: %v", err)
	}
	m, err := DecodeFile(replayPath, "")
	if err != nil {
		t.Fatalf("DecodeFile(WT263): %v", err)
	}
	if m.DecodeVersion != CurrentDecodeVersion {
		t.Fatalf("DecodeVersion = %d, want %d", m.DecodeVersion, CurrentDecodeVersion)
	}

	// Confirm focus player's mid-match sortie has continuous flight samples after FM 2.63 bit fix
	inWindowPts := 0
	for _, tr := range m.Tracks {
		if tr.PlayerID != m.Review.PlayerID {
			continue
		}
		for _, pt := range tr.Points {
			if pt.T >= 2000 && pt.T <= 2160 {
				inWindowPts++
			}
		}
	}
	if inWindowPts < 20 {
		t.Fatalf("expected >= 20 focus track points across 2000..2160s after FM 2.63 bit fix, got %d", inWindowPts)
	}

	// Confirm zero generic "ARH Missile" or stationary airfield shots, and specific ARH weapons in flight
	focusMidFlightARH := 0
	for _, oe := range m.Ordnance {
		if oe.EstWeapon == "" || strings.EqualFold(oe.EstWeapon, "ARH Missile") {
			t.Errorf("generic/empty ordnance estWeapon at %s: %+v", oe.TimeFmt, oe)
		}
		if (oe.XKm == 0 && oe.ZKm == 0) || oe.SpeedKmh < 80 {
			t.Errorf("stationary/unlocated phantom ordnance at %s: %+v", oe.TimeFmt, oe)
		}
		if oe.PlayerID == m.Review.PlayerID && oe.TimeSec >= 2000 && oe.TimeSec <= 2200 && oe.Kind == "arh" {
			if oe.AltM < 1200 {
				t.Errorf("expected airborne focus ARH launch in 2000..2200s, got alt=%.1fm at %s", oe.AltM, oe.TimeFmt)
			}
			focusMidFlightARH++
		}
	}
	if focusMidFlightARH == 0 {
		t.Errorf("expected focus player mid-flight ARH launches in 2000..2200s, got 0")
	}
}
