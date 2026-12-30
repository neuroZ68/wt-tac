package strategy

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

func loadTestEngine(t *testing.T) *Engine {
	t.Helper()
	eng, err := NewEngine(filepath.Join("..", "..", "assets", "nt-map"))
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	return eng
}

func TestLoadAllMapsAndUnitSpecs(t *testing.T) {
	eng := loadTestEngine(t)

	maps := eng.ListMaps()
	if len(maps) != 4 {
		t.Fatalf("expected 4 maps, got %d", len(maps))
	}

	if !strings.HasPrefix(eng.DataVersion(), "2.63.") {
		t.Errorf("expected DataVersion prefix 2.63., got %q", eng.DataVersion())
	}

	expectedCoastal := map[string]int{
		"northern_islands": 4,
		"city":             4,
		"archipelago":      2,
		"kamchatka":        0,
	}

	expectedMaps := []string{"city", "archipelago", "kamchatka", "northern_islands"}
	for _, mapID := range expectedMaps {
		for _, mirror := range []bool{false, true} {
			b, err := eng.GetMapBundle(mapID, mirror)
			if err != nil {
				t.Fatalf("GetMapBundle(%s, %v) failed: %v", mapID, mirror, err)
			}
			if b.DataVersion != eng.DataVersion() {
				t.Errorf("%s (mirror=%v): DataVersion=%q, want %q", mapID, mirror, b.DataVersion, eng.DataVersion())
			}
			if len(b.SAMs) != 16 {
				t.Errorf("%s (mirror=%v): expected 16 SAMs, got %d", mapID, mirror, len(b.SAMs))
			}
			for _, sam := range b.SAMs {
				if sam.CoverCount != 2 {
					t.Errorf("%s (mirror=%v) SAM %s: expected 2 covers, got %d", mapID, mirror, sam.Key, sam.CoverCount)
				}
				if len(sam.Subs) < 4 {
					t.Errorf("%s (mirror=%v) SAM %s: expected >=4 subs, got %d", mapID, mirror, sam.Key, len(sam.Subs))
				}
				if sam.Grid == "" || sam.Keypad < 1 || sam.Keypad > 9 {
					t.Errorf("%s (mirror=%v) SAM %s: invalid grid=%q kp=%d", mapID, mirror, sam.Key, sam.Grid, sam.Keypad)
				}
			}
			if len(b.Bases) == 0 {
				t.Errorf("%s (mirror=%v): expected non-empty Bases", mapID, mirror)
			}
			coastalCount := 0
			for _, base := range b.Bases {
				if base.Kind == "Coastal ASM" {
					coastalCount++
				}
			}
			if want := expectedCoastal[mapID]; coastalCount != want {
				t.Errorf("%s (mirror=%v): expected %d Coastal ASM batteries, got %d", mapID, mirror, want, coastalCount)
			}
			if len(b.AEWs) != 6 {
				t.Errorf("%s (mirror=%v): expected 6 AEWs, got %d", mapID, mirror, len(b.AEWs))
			}
			if len(b.Airfields) < 10 {
				t.Errorf("%s (mirror=%v): expected >=10 Airfields, got %d", mapID, mirror, len(b.Airfields))
			}
			for _, af := range b.Airfields {
				if af.IsCarrier {
					continue
				}
				if len(af.Subs) != 6 {
					t.Errorf("%s (mirror=%v) Airfield %s: expected 6 SPAA subs, got %d", mapID, mirror, af.ID, len(af.Subs))
				} else if af.Subs[0].RangeKm < 28 {
					t.Errorf("%s (mirror=%v) Airfield %s: expected >=28 km long-range AA first, got %+v", mapID, mirror, af.ID, af.Subs[0])
				}
				if af.AADesc == "" || af.AADesc == "None" {
					t.Errorf("%s (mirror=%v) Airfield %s: expected non-empty AADesc, got %q", mapID, mirror, af.ID, af.AADesc)
				}
			}
			basesWithSubs := 0
			for _, base := range b.Bases {
				if len(base.Subs) > 0 {
					basesWithSubs++
				}
			}
			if basesWithSubs == 0 {
				t.Errorf("%s (mirror=%v): expected bases to have SPAA subs", mapID, mirror)
			}
			if len(b.Convoys) == 0 {
				t.Errorf("%s (mirror=%v): expected non-empty Convoys", mapID, mirror)
			}
			if mapID != "kamchatka" && len(b.Ships) == 0 {
				t.Errorf("%s (mirror=%v): expected non-empty Ships", mapID, mirror)
			}
		}
	}

	// Verify updated 2.63.0.22 Northern Islands (std) relocated sites
	ni, _ := eng.GetMapBundle("northern_islands", false)
	var foundAf4, foundCvn2, foundCoastalT1, foundCoastalT2 bool
	for _, af := range ni.Airfields {
		if af.ID == "t1_airfield_04" {
			foundAf4 = true
			if math.Hypot(af.XKm-(-33.62), af.ZKm-(-39.75)) > 2.0 {
				t.Errorf("northern_islands t1_airfield_04 pos=(%.2f, %.2f), want near (-33.62, -39.75)", af.XKm, af.ZKm)
			}
		}
	}
	if !foundAf4 {
		t.Errorf("northern_islands t1_airfield_04 not found")
	}
	for _, sh := range ni.Ships {
		if sh.Key == "t1_aircraftcarrier_02" {
			foundCvn2 = true
			if math.Hypot(sh.XKm-32.91, sh.ZKm-(-71.65)) > 2.0 {
				t.Errorf("northern_islands t1_aircraftcarrier_02 pos=(%.2f, %.2f), want near (32.91, -71.65)", sh.XKm, sh.ZKm)
			}
		}
	}
	if !foundCvn2 {
		t.Errorf("northern_islands t1_aircraftcarrier_02 not found")
	}
	for _, base := range ni.Bases {
		if base.Key == "t1_coastal_battery_01" {
			foundCoastalT1 = true
			if !strings.Contains(base.Label, "2x 3K60 Bal") || strings.Contains(base.Label, "Rubezh") {
				t.Errorf("t1_coastal_battery_01 label=%q, want '2x 3K60 Bal' without legacy Rubezh", base.Label)
			}
		}
		if base.Key == "t2_coastal_battery_01" {
			foundCoastalT2 = true
			if !strings.Contains(base.Label, "4x HCDS Harpoon") {
				t.Errorf("t2_coastal_battery_01 label=%q, want '4x HCDS Harpoon'", base.Label)
			}
		}
	}
	if !foundCoastalT1 || !foundCoastalT2 {
		t.Errorf("expected both t1_coastal_battery_01 (%v) and t2_coastal_battery_01 (%v) on northern_islands", foundCoastalT1, foundCoastalT2)
	}

	// Verify Grid & Keypad on t2_longrange_radar_01 (city standard)
	city, _ := eng.GetMapBundle("city", false)
	var foundAEW bool
	for _, a := range city.AEWs {
		if a.Key == "t2_longrange_radar_01" {
			foundAEW = true
			if a.Grid != "D6" || a.Keypad != 9 {
				t.Errorf("t2_longrange_radar_01 grid=%s kp=%d, want D6 kp=9", a.Grid, a.Keypad)
			}
		}
	}
	if !foundAEW {
		t.Errorf("t2_longrange_radar_01 not found on city")
	}

	// Unit specs check
	for _, cls := range []string{"it_samp_t_launcher", "ussr_buk_m3_launcher", "us_destroyer_halsey", "ussr_pantsyr_s1"} {
		sp, ok := eng.GetUnitSpec(cls)
		if !ok {
			t.Errorf("missing UnitSpec for %s", cls)
		} else if sp.MaxRangeM <= 0 {
			t.Errorf("UnitSpec %s has non-positive MaxRangeM: %v", cls, sp.MaxRangeM)
		}
	}
}

func TestTerrainElevationAndComputeThreatLOS(t *testing.T) {
	eng := loadTestEngine(t)

	elev := eng.GetElevation("city", 32.24, 15.72)
	t.Logf("GetElevation(\"city\", 32.24, 15.72) = %.2f m", elev)
	if elev < 360 || elev > 480 {
		t.Errorf("expected coastal hill elevation ~380-480 m (within [360,480]), got %.2f", elev)
	}

	// Also verify sea level and LOS raycast across ridge
	seaElev := eng.GetElevation("city", 0.0, -40.0)
	if seaElev > 5.0 {
		t.Errorf("expected sea elevation <= 5m at (0,-40), got %.2f", seaElev)
	}

	start := time.Now()
	los := eng.ComputeThreatLOS("city", false, 2, 450, nil, 128)
	elapsed := time.Since(start)
	t.Logf("ComputeThreatLOS 128x128 completed in %v", elapsed)

	if elapsed > 100*time.Millisecond {
		t.Errorf("ComputeThreatLOS took %v, expected <100 ms", elapsed)
	}
	if len(los.Cells) != 128*128 {
		t.Fatalf("expected %d cells, got %d", 128*128, len(los.Cells))
	}

	counts := [5]int{}
	for _, c := range los.Cells {
		if int(c) < len(counts) {
			counts[c]++
		}
	}
	t.Logf("ThreatLOS cell histogram: clear=%d lr=%d shorad=%d ship=%d multi=%d", counts[0], counts[1], counts[2], counts[3], counts[4])
	if counts[0] == 0 || counts[1] == 0 || counts[2] == 0 || counts[4] == 0 {
		t.Errorf("expected exposed and masked/clear cells across categories, got %+v", counts)
	}
}

func TestPlanMissionEwrSnipeCity(t *testing.T) {
	eng := loadTestEngine(t)

	plan, err := eng.PlanMission(model.PlanRequest{
		MapID:   "city",
		MyTeam:  1,
		Mission: model.MissionEwrSnipe,
	})
	if err != nil {
		t.Fatalf("PlanMission(EwrSnipe) failed: %v", err)
	}

	t.Logf("EWR Snipe Plan: %s", plan.Title)
	t.Logf("  Target: %s (%s) at (%.2f, %.2f)", plan.TargetLabel, plan.TargetGrid, plan.TargetXKm, plan.TargetZKm)
	t.Logf("  Launch: (%.2f, %.2f) %s | Standoff=%.1f km | FireBrg=%.1f deg | Audit=%+v",
		plan.LaunchXKm, plan.LaunchZKm, plan.LaunchGrid, plan.StandoffKm, plan.LaunchBearing, plan.Audit)

	if !strings.Contains(plan.TargetLabel, "TPS-59 AEW #01") || plan.TargetGrid != "D6-KP9" {
		t.Errorf("expected target TPS-59 AEW #01 (D6-KP9), got %s (%s)", plan.TargetLabel, plan.TargetGrid)
	}
	// NE flanking corridor: Launch east/northeast of target (X > 45, Z > 20), firing SW/WSW (~200-260 deg)
	if plan.LaunchXKm <= 45.0 || plan.LaunchZKm <= 20.0 {
		t.Errorf("expected NE flanking launch east of target/CVN, got (%.2f, %.2f)", plan.LaunchXKm, plan.LaunchZKm)
	}
	if plan.LaunchBearing < 195.0 || plan.LaunchBearing > 270.0 {
		t.Errorf("expected SW/WSW firing bearing (~210-255 deg), got %.1f", plan.LaunchBearing)
	}
	if plan.Audit.ShoradCrossings != 0 {
		t.Errorf("expected 0 SHORAD crossings on EWR snipe route, got %d", plan.Audit.ShoradCrossings)
	}

	layer := PlanToCustomLayer(plan)
	if layer == nil || len(layer.Shapes) < 5 {
		t.Errorf("PlanToCustomLayer returned invalid layer: %+v", layer)
	}
}

func TestPlanMissionSead2SiteAllMaps(t *testing.T) {
	eng := loadTestEngine(t)

	for _, mapID := range []string{"city", "archipelago", "kamchatka", "northern_islands"} {
		plan, err := eng.PlanMission(model.PlanRequest{
			MapID:   mapID,
			MyTeam:  2,
			Mission: model.MissionSead2Site,
		})
		if err != nil {
			t.Fatalf("PlanMission(Sead2Site, %s) failed: %v", mapID, err)
		}
		pairDist := math.Hypot(plan.TargetXKm-plan.PartnerXKm, plan.TargetZKm-plan.PartnerZKm)
		t.Logf("2-Site (%s): %s + %s (spacing=%.1f km, standoff=%.1f km, launch=%s, wps=%d, shorad=%d)",
			mapID, plan.TargetLabel, plan.PartnerLabel, pairDist, plan.StandoffKm, plan.LaunchGrid, len(plan.Waypoints), plan.Audit.ShoradCrossings)

		if len(plan.Waypoints) > 14 {
			t.Errorf("%s: expected <= 14 compact waypoints, got %d", mapID, len(plan.Waypoints))
		}
		if plan.PartnerLabel == "" {
			t.Errorf("%s: expected non-empty PartnerLabel for 5+5 2-site", mapID)
		}
		if pairDist > 30.0 {
			t.Errorf("%s: expected SAM pair <= 30 km apart, got %.2f km", mapID, pairDist)
		}
		if plan.StandoffKm < 34.0 || plan.StandoffKm > 43.0 {
			t.Errorf("%s: expected 35-42 km standoff, got %.1f km", mapID, plan.StandoffKm)
		}
		if plan.Audit.ShoradCrossings != 0 {
			t.Errorf("%s: expected 0 SHORAD crossings, got %d", mapID, plan.Audit.ShoradCrossings)
		}
	}
}

func TestAllMissionModesAndAnalyzeAirRB(t *testing.T) {
	eng := loadTestEngine(t)

	missions := []model.MissionType{
		model.MissionSeadJSOW,
		model.MissionSeadARM,
		model.MissionB61Nuke,
		model.MissionNavalStrike,
		model.MissionInterdiction,
		model.MissionCapCover,
	}
	for _, m := range missions {
		plan, err := eng.PlanMission(model.PlanRequest{
			MapID:   "city",
			MyTeam:  1,
			Mission: m,
		})
		if err != nil {
			t.Fatalf("PlanMission(%s) failed: %v", m, err)
		}
		if len(plan.Waypoints) < 3 || len(plan.Waypoints) > 14 {
			t.Errorf("%s: expected 3..14 waypoints, got %d", m, len(plan.Waypoints))
		}
		t.Logf("%s: %s | dist=%.1f km | wps=%d | shoradCross=%d", m, plan.Title, plan.TotalDistKm, len(plan.Waypoints), plan.Audit.ShoradCrossings)
	}

	// Test AnalyzeAirRB with synthetic DecodedMatch
	match := &model.DecodedMatch{
		Review: model.PlayerReview{
			PlayerID:   101,
			PlayerName: "AcePilot",
			Team:       1,
			AirKills:   3,
			Deaths:     1,
			CoachingNotes: []string{
				"Notch early when RWR spikes inside 35 km.",
			},
		},
		Enemy: model.EnemyTeamAnalysis{
			EnemyTeam:       2,
			SpawnCenterXKm:  30.0,
			SpawnCenterZKm:  30.0,
			ClimbBearingDeg: 225.0,
			AvgPeakAltM:     7200.0,
			AvgBVRLethalKm:  28.5,
			MaxBVRLethalKm:  44.0,
			OpeningStrategy: "Mass NW climb to 7 km followed by center furball push.",
			CounterTactics:  []string{"Flank south under radar horizon before climbing."},
			FurballHotspots: []model.Hotspot{
				{XKm: 0, ZKm: 0, RadiusKm: 8, Count: 9, Intensity: 0.9, Label: "Center Furball"},
			},
		},
		Tracks: []model.FlightTrack{
			{
				PlayerID: 101,
				Team:     1,
				Points:   []model.TrackPoint{{T: 0, X: -30, Y: 500, Z: -30}},
			},
		},
		Kills: []model.KillEvent{
			{
				TimeSec: 210, TimeFmt: "03:30",
				KillerName: "AcePilot", Weapon: "AIM-120C",
				VictimName: "Bandit1", VictimTeam: 2, VictimModel: "su_27sm",
				VictimXKm: 2, VictimZKm: 1, VictimAltM: 6400, HasVictimPos: true,
				SlantRangeKm: 24.5, Category: "air",
			},
		},
	}

	widgets, layers := AnalyzeAirRB(match)
	if len(widgets) < 2 || len(layers) < 2 {
		t.Fatalf("AnalyzeAirRB expected >=2 widgets & >=2 layers, got %d / %d", len(widgets), len(layers))
	}
	fmt.Printf("AnalyzeAirRB generated %d widgets and %d layers\n", len(widgets), len(layers))
}

func TestAircraftCatalogBR97Plus(t *testing.T) {
	eng := loadTestEngine(t)

	all := eng.ListAircraft("", "", "", "", 9.7, 0)
	if len(all) < 200 {
		t.Fatalf("expected >=200 BR 9.7+ aircraft in catalog, got %d", len(all))
	}
	nations := map[string]int{}
	for _, ac := range all {
		if ac.BR < 9.7 {
			t.Errorf("aircraft %s has BR %.1f < 9.7", ac.ID, ac.BR)
		}
		for _, r := range ac.Name {
			if r >= 0xE000 && r <= 0xF8FF {
				t.Errorf("aircraft %s name %q contains PUA rune", ac.ID, ac.Name)
			}
		}
		nations[ac.Nation]++
	}
	for _, n := range []string{"usa", "ussr", "germany", "britain", "japan", "china", "italy", "france", "sweden", "israel"} {
		if nations[n] == 0 {
			t.Errorf("missing aircraft for nation %s", n)
		}
	}

	// Spot check iconic jets across BR brackets
	checks := []string{"a_10a_late", "su_25", "tornado_ids_de_assta3_sle", "fa_18e_block_2", "j_16", "su_30sm2"}
	for _, id := range checks {
		ac, ok := eng.GetAircraft(id)
		if !ok {
			t.Errorf("expected aircraft %s in catalog", id)
			continue
		}
		if ac.MaxSpeedKmh < 600 || len(ac.Weapons) == 0 {
			t.Errorf("invalid profile for %s: %+v", id, ac)
		}
	}
}

func TestAircraftAwareMissionPlanning(t *testing.T) {
	eng := loadTestEngine(t)

	missions := []model.MissionType{
		model.MissionSead,
		model.MissionSeadMulti,
		model.MissionEwrSnipe,
		model.MissionInterdiction,
		model.MissionCasConvoy,
		model.MissionNavalStrike,
		model.MissionTacticalNuke,
		model.MissionCapCover,
	}
	jets := []string{"a_10a_late", "tornado_ids_de_assta3_sle", "j_16"}

	for _, jetID := range jets {
		for _, m := range missions {
			plan, err := eng.PlanMission(model.PlanRequest{
				MapID:      "city",
				MyTeam:     1,
				Mission:    m,
				AircraftID: jetID,
			})
			if err != nil {
				t.Fatalf("PlanMission(aircraft=%s, mission=%s) failed: %v", jetID, m, err)
			}
			if plan.AircraftID != jetID || plan.AircraftName == "" {
				t.Errorf("%s/%s: missing aircraft metadata in plan: %+v", jetID, m, plan)
			}
			if len(plan.Waypoints) < 3 {
				t.Errorf("%s/%s: expected >=3 waypoints, got %d", jetID, m, len(plan.Waypoints))
			}
			// Realistic speed & ordnance checks for subsonic A-10A
			if jetID == "a_10a_late" {
				if plan.RecSpeedKmh > 820 {
					t.Errorf("A-10A Late speed too high: %.0f km/h on %s", plan.RecSpeedKmh, m)
				}
				joinedSteps := strings.Join(plan.Steps, " ")
				if strings.Contains(joinedSteps, "Mach 1.2") || strings.Contains(joinedSteps, "JSOW") || strings.Contains(joinedSteps, "Fox-3") {
					t.Errorf("A-10A Late %s leaked top-tier tactic in steps: %q", m, joinedSteps)
				}
				if m == model.MissionSeadMulti && plan.Suitability != "high_risk" {
					t.Errorf("A-10A Late sead_multi expected high_risk fallback suitability, got %q", plan.Suitability)
				}
			}
		}
	}
}

func TestBuildAIRoutePlanAndMapProbe(t *testing.T) {
	eng := loadTestEngine(t)

	// 1. Verify external AI route preserves exact AI waypoints while enriching telemetry & multi-alt audit
	req := model.AIRouteRequest{
		MapID:        "city",
		MyTeam:       2,
		Title:        "AI Flank Sortie",
		Summary:      "Custom AI-authored route staying low around ridge mask.",
		AircraftID:   "a_10a_late",
		LoadoutLabel: "6x AGM-65D + 2x AIM-9L",
		TargetLabel:  "S-300 #03",
		TargetXKm:    -14.0,
		TargetZKm:    28.0,
		Waypoints: []model.AIWaypointInput{
			{Name: "Main AF", Phase: "takeoff", XKm: 42.0, ZKm: -18.0, AltM: 120},
			{Name: "Ridge Mask", Phase: "ingress", XKm: 28.0, ZKm: 18.0, AltM: 450},
			{Name: "Maverick Box", Phase: "launch", XKm: 6.0, ZKm: 28.0, AltM: 1400},
			{Name: "Cold Break", Phase: "rtb", XKm: 34.0, ZKm: 8.0, AltM: 250},
		},
		WeaponSpeedMs: 330,
		RecSpeedKmh:   650,
		Checklist:     []string{"Stay low to Ridge Mask", "Pop to 1400m and fire AGM-65D"},
		Author:        "Test AI · MCP",
	}
	plan, err := eng.BuildAIRoutePlan(req)
	if err != nil {
		t.Fatalf("BuildAIRoutePlan failed: %v", err)
	}
	if plan.Author != "Test AI · MCP" {
		t.Errorf("expected Author 'Test AI · MCP', got %q", plan.Author)
	}
	if len(plan.Waypoints) != 4 {
		t.Fatalf("expected 4 verbatim AI waypoints, got %d", len(plan.Waypoints))
	}
	if plan.Waypoints[1].XKm != 28.0 || plan.Waypoints[1].ZKm != 18.0 {
		t.Errorf("AI waypoint modified unexpectedly: %+v", plan.Waypoints[1])
	}
	if plan.LaunchGrid == "" || plan.StandoffKm < 15.0 || plan.MissileTOFS <= 0 {
		t.Errorf("expected enriched launch telemetry, got grid=%q standoff=%.1f tof=%.1f", plan.LaunchGrid, plan.StandoffKm, plan.MissileTOFS)
	}
	if plan.AircraftName != "A-10A Late" {
		t.Errorf("expected AircraftName 'A-10A Late', got %q", plan.AircraftName)
	}

	// 2. Verify pure physics probe (point + segment LOS raycast)
	pt, err := eng.ProbeMapPhysics(model.MapProbeRequest{
		MapID: "city", MyTeam: 2, XKm: 32.24, ZKm: 15.72, AltM: 600,
	})
	if err != nil {
		t.Fatalf("ProbeMapPhysics(point) failed: %v", err)
	}
	if pt.ElevM < 350 || pt.ElevM > 500 || pt.Grid != "D6" {
		t.Errorf("unexpected point probe on city D6: %+v", pt)
	}
	seg, err := eng.ProbeMapPhysics(model.MapProbeRequest{
		MapID: "city", MyTeam: 2, XKm: 42.0, ZKm: -18.0, AltM: 400,
		X1Km: -14.0, Z1Km: 28.0, EndAltM: 20, HasEnd: true,
	})
	if err != nil {
		t.Fatalf("ProbeMapPhysics(segment) failed: %v", err)
	}
	if seg.DirectLOS == nil || seg.DistKm < 60 || seg.PeakTerrainM <= 0 {
		t.Errorf("unexpected segment probe: %+v", seg)
	}
}
