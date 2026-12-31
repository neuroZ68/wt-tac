package live8111

import (
	"math"
	"testing"

	"github.com/wttac/wt-tac/internal/model"
)

// make263054SamBundle builds a realistic 2.63.0.54 S-300 SAM site using exact
// dyn_sam_site_wide_arragement.blkx radii (55.0, 68.1, 80.0, 95.0, 130..160 m)
// plus a static SHORAD cover foundation at 320 m.
func make263054SamBundle() *model.NEMapBundle {
	return &model.NEMapBundle{
		MapID:  "archipelago",
		MinKm:  -131.072,
		SpanKm: 262.144,
		SAMs: []model.SamSite{
			{
				Key:            "t1_long_sam_site_01",
				ID:             "t1_long_sam_site_01",
				Label:          "S-300 #01",
				System:         "S-300",
				Team:           1,
				IsLong:         true,
				RandomRotation: true,
				XKm:            20.0,
				ZKm:            -15.0,
				Grid:           "E5",
				Keypad:         5,
				CoverDesc:      "Pantsir-S1",
				CoverCount:     1,
				RangeKm:        55,
				Subs: []model.SubUnitOffset{
					{DxM: 62.32, DzM: -71.71, Role: "T"},   // r = 95.0m (TR1)
					{DxM: 55.70, DzM: 39.10, Role: "T"},    // r = 68.1m (TR2)
					{DxM: -41.23, DzM: -36.41, Role: "S"},  // r = 55.0m (SR1)
					{DxM: -38.22, DzM: 70.28, Role: "S"},   // r = 80.0m (SR2)
					{DxM: 132.95, DzM: 23.44, Role: "L"},   // r = 135.0m
					{DxM: 95.43, DzM: 122.14, Role: "L"},   // r = 155.0m
					{DxM: -86.99, DzM: 96.61, Role: "L"},   // r = 130.0m
					{DxM: -159.39, DzM: 13.95, Role: "L"},  // r = 160.0m
					{DxM: -55.44, DzM: -137.22, Role: "L"}, // r = 148.0m
					{DxM: 43.88, DzM: -135.05, Role: "L"},  // r = 142.0m
					{DxM: 280.0, DzM: 155.0, Role: "C"},    // r = 320.0m (Static Pantsir cover)
				},
			},
		},
	}
}

func makeRotatedBlip(site model.SamSite, sub model.SubUnitOffset, trueDeg float64, noiseXM, noiseZM float64, cat string) model.LiveObj {
	rad := trueDeg * math.Pi / 180.0
	rx := sub.DxM*math.Cos(rad) - sub.DzM*math.Sin(rad) + noiseXM
	rz := sub.DxM*math.Sin(rad) + sub.DzM*math.Cos(rad) + noiseZM
	return model.LiveObj{
		Type:     "ground_model",
		Side:     "enemy",
		Category: cat,
		Icon:     map[string]string{"radar": "Radar", "aa": "SAM"}[cat],
		XKm:      site.XKm + rx/1000.0,
		ZKm:      site.ZKm + rz/1000.0,
	}
}

func angleDiffDeg(a, b float64) float64 {
	d := math.Mod(a-b+540.0, 360.0) - 180.0
	return math.Abs(d)
}

func TestSamRotationSingleRadarLock(t *testing.T) {
	bundle := make263054SamBundle()
	site := bundle.SAMs[0]

	// Test every radar slot across arbitrary headings with realistic 0.15m 8111 precision noise.
	cases := []struct {
		subIdx  int
		trueDeg float64
	}{
		{0, 142.7}, // TR1 @ 95.0m
		{1, 273.4}, // TR2 @ 68.1m
		{2, 31.2},  // SR1 @ 55.0m
		{3, 358.9}, // SR2 @ 80.0m
	}

	for _, tc := range cases {
		rt := newSamRotationTracker()
		blip := makeRotatedBlip(site, site.Subs[tc.subIdx], tc.trueDeg, 0.12, -0.09, "radar")
		newly, changed := rt.Update(bundle, 1, []model.LiveObj{blip}, 1000)
		if !changed || len(newly) != 1 {
			t.Fatalf("subIdx=%d deg=%.1f: expected 1 newly locked site, got len=%d changed=%v", tc.subIdx, tc.trueDeg, len(newly), changed)
		}
		lock := newly[0]
		if !lock.Locked || lock.Source != "auto_8111" || lock.Confidence != "high" {
			t.Fatalf("subIdx=%d: unexpected lock state %+v", tc.subIdx, lock)
		}
		if diff := angleDiffDeg(lock.DeltaDeg, tc.trueDeg); diff > 0.5 {
			t.Fatalf("subIdx=%d: solved %.1f° vs true %.1f° (diff=%.2f°)", tc.subIdx, lock.DeltaDeg, tc.trueDeg, diff)
		}

		// Verify RotateSubUnits recovers ALL 10 rotating sub-units to < 1m while leaving static SHORAD Cover (C) untouched!
		rotated := RotateSubUnits(site.Subs, lock.DeltaDeg)
		for i, sub := range site.Subs {
			if sub.Role == "C" {
				if rotated[i].DxM != sub.DxM || rotated[i].DzM != sub.DzM {
					t.Fatalf("static cover C must NOT rotate: got (%.1f, %.1f), want (%.1f, %.1f)", rotated[i].DxM, rotated[i].DzM, sub.DxM, sub.DzM)
				}
				continue
			}
			rad := tc.trueDeg * math.Pi / 180.0
			wantX := sub.DxM*math.Cos(rad) - sub.DzM*math.Sin(rad)
			wantZ := sub.DxM*math.Sin(rad) + sub.DzM*math.Cos(rad)
			errM := math.Hypot(rotated[i].DxM-wantX, rotated[i].DzM-wantZ)
			if errM > 1.0 {
				t.Fatalf("subIdx=%d unit %d (%s): predicted error %.2fm > 1.0m", tc.subIdx, i, sub.Role, errM)
			}
		}
	}
}

func TestSamRotationSingleLauncherAndMultiBlipOutlierRejection(t *testing.T) {
	bundle := make263054SamBundle()
	site := bundle.SAMs[0]
	trueDeg := 215.6

	rt := newSamRotationTracker()

	// 1. Static SHORAD cover blip at 320m MUST be ignored (outside 180m pad ring)
	coverBlip := model.LiveObj{
		Type:     "ground_model",
		Side:     "enemy",
		Category: "aa",
		Icon:     "SAM",
		XKm:      site.XKm + 0.280,
		ZKm:      site.ZKm + 0.155,
	}
	if newly, _ := rt.Update(bundle, 1, []model.LiveObj{coverBlip}, 1000); len(newly) != 0 {
		t.Fatalf("expected SHORAD cover blip at 320m to be ignored, got %+v", newly)
	}

	// 2. Single spotted launcher (r=160.0m) solves immediately!
	telBlip := makeRotatedBlip(site, site.Subs[7], trueDeg, -0.10, 0.08, "aa")
	newly, _ := rt.Update(bundle, 1, []model.LiveObj{telBlip}, 2000)
	if len(newly) != 1 || angleDiffDeg(newly[0].DeltaDeg, trueDeg) > 0.5 {
		t.Fatalf("single TEL lock failed: %+v", newly)
	}

	// 3. Even after blips vanish from 8111, lock persists for the rest of the match!
	rt.Update(bundle, 1, nil, 3000)
	lock, ok := rt.Get(site.Key)
	if !ok || !lock.Locked {
		t.Fatalf("expected lock to persist after blip vanishes")
	}

	// 4. Adding a radar blip + a bogus stray vehicle blip refines via Kabsch consensus and rejects the stray outlier!
	radBlip := makeRotatedBlip(site, site.Subs[0], trueDeg, 0.05, -0.05, "radar")
	strayBlip := model.LiveObj{
		Type:     "ground_model",
		Side:     "enemy",
		Category: "aa",
		Icon:     "SAM",
		XKm:      site.XKm + 0.102,
		ZKm:      site.ZKm + 0.044,
	}
	rt.Update(bundle, 1, []model.LiveObj{radBlip, strayBlip}, 4000)
	lock, ok = rt.Get(site.Key)
	if !ok || lock.MatchedObs != 2 || lock.Confidence != "high" || angleDiffDeg(lock.DeltaDeg, trueDeg) > 0.3 {
		t.Fatalf("expected 2-blip high-confidence consensus lock ~%.1f°, got %+v", trueDeg, lock)
	}
}

func TestComputeLiveSPIUnlockedVsLocked(t *testing.T) {
	bundle := make263054SamBundle()
	site := bundle.SAMs[0]
	trueDeg := 120.0

	// Put player's SPI directly on the TRUE rotated TR1 radar (at 120°).
	rad := trueDeg * math.Pi / 180.0
	tr1 := site.Subs[0]
	trueTr1X := site.XKm + (tr1.DxM*math.Cos(rad)-tr1.DzM*math.Sin(rad))/1000.0
	trueTr1Z := site.ZKm + (tr1.DxM*math.Sin(rad)+tr1.DzM*math.Cos(rad))/1000.0

	// When UNLOCKED, SPI must NOT lie by snapping to stale template TR1; it must reference PAD CENTER (95m away).
	spiUnlocked := ComputeLiveSPIWithRotations(bundle, 2, trueTr1X, trueTr1Z, bundle.MinKm, bundle.SpanKm, nil)
	if spiUnlocked.RotationLocked {
		t.Fatalf("expected RotationLocked=false when unlocked")
	}
	if spiUnlocked.SubRole != "PAD" {
		t.Fatalf("expected unlocked SPI to snap to PAD center, got SubRole=%q", spiUnlocked.SubRole)
	}
	if math.Abs(spiUnlocked.DistM-95.0) > 2.0 {
		t.Fatalf("expected unlocked SPI dist ~95m from pad center, got %.1fm", spiUnlocked.DistM)
	}

	// When LOCKED at 120°, SPI snaps dead-on to the rotated TR1 radar (< 1m)!
	locks := map[string]model.SamRotationLock{
		site.Key: {SiteKey: site.Key, Locked: true, Source: "auto_8111", DeltaDeg: trueDeg},
	}
	spiLocked := ComputeLiveSPIWithRotations(bundle, 2, trueTr1X, trueTr1Z, bundle.MinKm, bundle.SpanKm, locks)
	if !spiLocked.RotationLocked || spiLocked.SubRole != "T" || spiLocked.DistM > 1.0 || spiLocked.Quality != "dead_on" {
		t.Fatalf("expected dead-on locked TR1 snap, got %+v", spiLocked)
	}
}
