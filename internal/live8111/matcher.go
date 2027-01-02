package live8111

import (
	"fmt"
	"math"
	"strings"

	"github.com/wttac/wt-tac/internal/model"
)

// DetectedMatch describes the auto-fingerprinted battle map, mirror variant,
// player team, display name, and rendering mode ("nuclear_escalation" | "live_wt").
type DetectedMatch struct {
	MapID   string
	Mirror  bool
	MyTeam  int // 1 (REDFOR) or 2 (BLUFOR), 0 if unknown
	MapName string
	Mode    string // "nuclear_escalation" | "live_wt"
}

// MapMatcher identifies the exact active map, mirror state, and team from live 8111 objects.
type MapMatcher interface {
	MatchLive(minKm, maxKm, spanKm float64, objs []model.LiveObj) DetectedMatch
}

// HintAwareMatcher extends MapMatcher with an optional playerTeamHint (1=REDFOR, 2=BLUFOR)
// and active bundle lookup for precision SPI meter offsets and SAM kill attribution.
type HintAwareMatcher interface {
	MapMatcher
	MatchLiveWithHint(minKm, maxKm, spanKm float64, objs []model.LiveObj, playerTeamHint int) DetectedMatch
	GetBundle(mapID string, mirror bool) *model.NEMapBundle
}

// InferTeamFromCraft returns the default Nuclear Escalation faction prior (1=REDFOR, 2=BLUFOR, 0=unknown)
// from War Thunder's /indicators "type" vehicle model string (e.g. "su_30sm2", "su_30mkm", "rafale_c_f3").
// Note: Nuclear Escalation matchmaker can place minor nations (France, Japan, UK, Italy, Sweden, etc.)
// on either side; Poller treats craft inference as a soft prior that live /hudmsg ground-truth
// events or a 1-click user Flip can override at any time.
func InferTeamFromCraft(craft string) int {
	c := strings.ToLower(strings.TrimSpace(craft))
	if c == "" {
		return 0
	}
	// Nuke killstreak aircraft can spawn for either team in Nuclear Escalation.
	if strings.Contains(c, "killstreak") {
		return 0
	}

	// Ground vehicles (/indicators "type": "tankModels/jp_type_10", "tankModels/fr_leclerc", etc.)
	if strings.HasPrefix(c, "tankmodels/") {
		tm := strings.TrimPrefix(c, "tankmodels/")
		for _, pfx := range []string{"ussr_", "cn_", "china_"} {
			if strings.HasPrefix(tm, pfx) {
				return 1
			}
		}
		for _, pfx := range []string{"us_", "usa_", "germ_", "uk_", "fr_", "jp_", "it_", "sw_", "il_"} {
			if strings.HasPrefix(tm, pfx) {
				return 2
			}
		}
		return 0
	}

	// Explicit REDFOR export / China / USSR markers (checked before BLUFOR export & generic prefixes)
	for _, tok := range []string{
		"_china", "_cn", "_plaa", "_ussr", "_russia",
		"su_22m4_iriaf",
		"f_16a_block_20_mlu", "f_16a_block_72v", "mirage_2000_5ei", "f_6c_pakistan", "a_5c",
	} {
		if strings.Contains(c, tok) {
			return 1
		}
	}
	if strings.HasSuffix(c, "_ru") {
		return 1
	}

	// Explicit BLUFOR export / minor-nation airframes (including Soviet-designed jets operated by
	// Japan, Germany, Britain, Italy, Israel, Hungary, Poland, etc.) MUST be checked BEFORE generic su_/mig_!
	for _, tok := range []string{
		"_germany", "_ger", "_usa", "_uk", "_britain", "_france", "_italy", "_japan",
		"_sweden", "_israel", "_hungary", "_finland", "_poland", "_belgium", "_netherlands",
		"_norway", "_canada", "_australia", "_spain", "_switzerland", "_south_africa",
		"_thailand", "_malaysia", "_indonesia", "_india", "_uae", "_brazil", "_raaf",
		// Specific export Soviet-designed airframes in BLUFOR tech trees (no nation suffix in ID)
		"su_30mkm", "mig_29n", // Japan (Malaysia)
		"mig_29k_india", "mig-21_bison", "mig_21_bison", // Britain (India)
		"mig_29g", "mig_29_9_12g", "mig_29_9_12_g", "mig-21_bis_lazur", "mig-21_bis_sau",
		"mig-21_mf", "mig-21_sps_k", "mig_23bn", "mig_23mla", "su_22um3k", "su_22m4", // Germany
		"mig_29_9_12_sniper", // Italy (Romania)
		"mig_21_2000_iaf",    // Israel
	} {
		if strings.Contains(c, tok) {
			return 2
		}
	}

	// Standard BLUFOR airframes (Team 2) — checked before generic j_ so jas39 / jaguar / saab stay BLUFOR.
	for _, pfx := range []string{
		"f_", "f-", "fa_", "fa-", "cf_", "ef_2000", "ef-2000", "eurofighter", "typhoon",
		"rafale", "mirage", "jaguar", "super_etendard", "etendard", "mystere", "vautour", "ouragan",
		"alpha_jet", "nf_5", "saab_", "jas39", "jas_39", "gripen", "tornado",
		"harrier", "sea_harrier", "av_8", "av-8", "buccaneer", "hawk_200", "hawk_209", "hunter_",
		"a_10", "a-10", "a_7", "a_6", "a_4", "kfir", "nesher", "amx", "m_346",
		"ah_", "ah-", "tiger_", "lynx", "rooivalk", "a129", "mangusta", "mh_60",
		"f1", "f8u", "f14", "f15", "f16", "f18", "f20", "f22", "f35", "t2", "b_52", "b_1", "b_2",
	} {
		if strings.HasPrefix(c, pfx) {
			return 2
		}
	}

	// Standard REDFOR airframes (Team 1) — USSR / Russia + China.
	for _, pfx := range []string{
		"su_", "su-", "mig_", "mig-", "j_", "j-", "jh_", "jh-", "jf_", "jf-",
		"q_5", "q-5", "yak_", "yak-", "ka_", "ka-", "mi_", "mi-",
		"z_10", "z-10", "z_19", "z-19", "z_9", "tu_", "il_",
	} {
		if strings.HasPrefix(c, pfx) {
			return 1
		}
	}
	return 0
}

// NEBundleMatcher fingerprints live 8111 airfields and secondary anchors (SAM/radar/ships/bases)
// against all loaded Nuclear Escalation map bundles (Std + Mirror).
type NEBundleMatcher struct {
	bundles []*model.NEMapBundle
}

// NewNEBundleMatcher builds a matcher from all loaded Nuclear Escalation map bundles.
func NewNEBundleMatcher(bundles []*model.NEMapBundle) *NEBundleMatcher {
	cp := make([]*model.NEMapBundle, 0, len(bundles))
	for _, b := range bundles {
		if b != nil {
			cp = append(cp, b)
		}
	}
	return &NEBundleMatcher{bundles: cp}
}

// GetBundle returns the loaded NEMapBundle matching mapID and mirror, or nil if absent.
func (m *NEBundleMatcher) GetBundle(mapID string, mirror bool) *model.NEMapBundle {
	for _, b := range m.bundles {
		if b.MapID == mapID && b.Mirror == mirror {
			return b
		}
	}
	return nil
}

func (m *NEBundleMatcher) MatchLive(minKm, maxKm, spanKm float64, objs []model.LiveObj) DetectedMatch {
	return m.MatchLiveWithHint(minKm, maxKm, spanKm, objs, 0)
}

func (m *NEBundleMatcher) MatchLiveWithHint(minKm, maxKm, spanKm float64, objs []model.LiveObj, playerTeamHint int) DetectedMatch {
	fallback := DetectedMatch{
		MapID:   "live_wt",
		Mode:    "live_wt",
		MapName: fmt.Sprintf("Live WT Map (%.0f km)", spanKm),
	}
	if len(m.bundles) == 0 {
		return fallback
	}

	type anchor struct {
		x, z   float64
		nx, ny float64
		side   string
		cat    string
	}
	var afAnchors []anchor
	var secAnchors []anchor
	for _, o := range objs {
		// Skip uninitialized/dummy map_obj.json entries (e.g. raw=(0.5, 0.5) -> (0, 0) placeholders on Northern Islands).
		if spanKm > 0 {
			if math.Abs(o.XKm) < 0.01 && math.Abs(o.ZKm) < 0.01 {
				continue
			}
		} else {
			if (o.X == 0 && o.Y == 0) || (math.Abs(o.X-0.5) < 0.001 && math.Abs(o.Y-0.5) < 0.001) {
				continue
			}
		}
		switch o.Category {
		case "airfield":
			afAnchors = append(afAnchors, anchor{x: o.XKm, z: o.ZKm, nx: o.X, ny: o.Y, side: o.Side, cat: o.Category})
		case "aa", "radar", "ship_warship", "ship_carrier", "stronghold", "warehouse_fuel", "warehouse_ammo", "warehouse_tank":
			secAnchors = append(secAnchors, anchor{x: o.XKm, z: o.ZKm, nx: o.X, ny: o.Y, side: o.Side, cat: o.Category})
		}
	}
	if len(afAnchors) == 0 && len(secAnchors) == 0 {
		return fallback
	}

	bestScore := -1
	bestPosHits := 0
	bestSecHits := 0
	var best DetectedMatch

	for _, b := range m.bundles {
		if spanKm > 0 && math.Abs(b.SpanKm-spanKm) > 1.5 {
			continue
		}
		project := func(a anchor) (float64, float64) {
			if spanKm > 0 {
				return a.x, a.z
			}
			// Normalized 0..1 fallback when /map_info.json returned {"valid": false}
			bSpan := b.SpanKm
			bMax := b.MinKm + bSpan
			return b.MinKm + a.nx*bSpan, bMax - a.ny*bSpan
		}
		for _, myTeam := range []int{2, 1} {
			posHits := 0
			colorHits := 0
			for _, a := range afAnchors {
				ax, az := project(a)
				matched := false
				for _, af := range b.Airfields {
					if math.Hypot(af.XKm-ax, af.ZKm-az) <= 3.0 {
						matched = true
						isAFriendly := af.Team == myTeam
						isObjFriendly := a.side == "friendly" || a.side == "squad" || a.side == "player"
						if (isAFriendly && isObjFriendly) || (!isAFriendly && a.side == "enemy") {
							colorHits++
						}
						break
					}
				}
				if matched {
					posHits++
				}
			}

			secHits := 0
			secColorHits := 0
			// Secondary anchors: SAMs, Radars, Ships, and Bases (also checks side alignment)
			for i, sa := range secAnchors {
				if i >= 60 {
					break
				}
				sx, sz := project(sa)
				isObjFriendly := sa.side == "friendly" || sa.side == "squad" || sa.side == "player"
				hit := false
				sideOK := false
				for _, s := range b.SAMs {
					if math.Hypot(s.XKm-sx, s.ZKm-sz) <= 3.0 {
						hit = true
						sideOK = (s.Team == myTeam && isObjFriendly) || (s.Team != myTeam && sa.side == "enemy")
						break
					}
				}
				if !hit {
					for _, r := range b.AEWs {
						if math.Hypot(r.XKm-sx, r.ZKm-sz) <= 3.0 {
							hit = true
							sideOK = (r.Team == myTeam && isObjFriendly) || (r.Team != myTeam && sa.side == "enemy")
							break
						}
					}
				}
				if !hit {
					for _, sh := range b.Ships {
						if math.Hypot(sh.XKm-sx, sh.ZKm-sz) <= 4.0 {
							hit = true
							sideOK = (sh.Team == myTeam && isObjFriendly) || (sh.Team != myTeam && sa.side == "enemy")
							break
						}
					}
				}
				if !hit {
					for _, bs := range b.Bases {
						if math.Hypot(bs.XKm-sx, bs.ZKm-sz) <= 3.0 {
							hit = true
							sideOK = (bs.Team == myTeam && isObjFriendly) || (bs.Team != myTeam && sa.side == "enemy")
							break
						}
					}
				}
				if hit {
					secHits++
					if sideOK {
						secColorHits++
					}
				}
			}

			score := posHits*10 + colorHits*4 + secHits + secColorHits
			// Deterministic symmetry breaker: when we know the player's actual faction from
			// /indicators "type" (e.g. Su-30SM2/J-15T = Team 1 REDFOR vs F-15EX/F-35A = Team 2 BLUFOR)
			// or confirmed /hudmsg enemy SAM kills, break Std+REDFOR vs Mirror+BLUFOR cleanly!
			if playerTeamHint == 1 || playerTeamHint == 2 {
				if myTeam == playerTeamHint {
					score += 20
				}
			} else if myTeam == 2 {
				// No hint available yet: tie-break symmetric Std+REDFOR vs Mirror+BLUFOR in favor of BLUFOR perspective
				score++
			}
			if score > bestScore {
				bestScore = score
				bestPosHits = posHits
				bestSecHits = secHits
				variant := "Std"
				if b.Mirror {
					variant = "Mirror"
				}
				teamLbl := "BLUFOR"
				if myTeam == 1 {
					teamLbl = "REDFOR"
				}
				label := b.Label
				if label == "" {
					label = b.MapID
				}
				best = DetectedMatch{
					MapID:   b.MapID,
					Mirror:  b.Mirror,
					MyTeam:  myTeam,
					MapName: fmt.Sprintf("%s (%s · %s)", label, variant, teamLbl),
					Mode:    "nuclear_escalation",
				}
			}
		}
	}

	if spanKm <= 0 {
		if bestPosHits >= 3 || (bestPosHits >= 2 && bestSecHits >= 3) {
			return best
		}
		return fallback
	}
	if bestPosHits >= 2 || (bestPosHits >= 1 && bestSecHits >= 3) {
		return best
	}
	return fallback
}
