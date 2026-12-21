package live8111

import (
	"fmt"
	"math"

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

// NEBundleMatcher fingerprints live 8111 airfields and secondary anchors (SAM/radar/ships)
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

func (m *NEBundleMatcher) MatchLive(minKm, maxKm, spanKm float64, objs []model.LiveObj) DetectedMatch {
	fallback := DetectedMatch{
		MapID:   "live_wt",
		Mode:    "live_wt",
		MapName: fmt.Sprintf("Live WT Map (%.0f km)", spanKm),
	}
	if len(m.bundles) == 0 || spanKm <= 0 {
		return fallback
	}

	type anchor struct {
		x, z float64
		side string
	}
	var afAnchors []anchor
	var secAnchors []anchor
	for _, o := range objs {
		switch o.Category {
		case "airfield":
			afAnchors = append(afAnchors, anchor{x: o.XKm, z: o.ZKm, side: o.Side})
		case "aa", "radar", "ship_warship", "ship_carrier":
			secAnchors = append(secAnchors, anchor{x: o.XKm, z: o.ZKm, side: o.Side})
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
		if math.Abs(b.SpanKm-spanKm) > 1.5 {
			continue
		}
		for _, myTeam := range []int{2, 1} {
			posHits := 0
			colorHits := 0
			for _, a := range afAnchors {
				matched := false
				for _, af := range b.Airfields {
					if math.Hypot(af.XKm-a.x, af.ZKm-a.z) <= 3.0 {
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
			// Secondary anchors: SAMs, Radars, and Ships (also disambiguates tight pairs)
			for i, sa := range secAnchors {
				if i >= 60 {
					break
				}
				hit := false
				for _, s := range b.SAMs {
					if math.Hypot(s.XKm-sa.x, s.ZKm-sa.z) <= 3.0 {
						hit = true
						break
					}
				}
				if !hit {
					for _, r := range b.AEWs {
						if math.Hypot(r.XKm-sa.x, r.ZKm-sa.z) <= 3.0 {
							hit = true
							break
						}
					}
				}
				if !hit {
					for _, sh := range b.Ships {
						if math.Hypot(sh.XKm-sa.x, sh.ZKm-sa.z) <= 4.0 {
							hit = true
							break
						}
					}
				}
				if hit {
					secHits++
				}
			}

			score := posHits*10 + colorHits*4 + secHits
			if myTeam == 2 {
				score++ // Tie-break symmetric Std+REDFOR vs Mirror+BLUFOR in favor of BLUFOR perspective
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

	if bestPosHits >= 2 || (bestPosHits >= 1 && bestSecHits >= 3) {
		return best
	}
	return fallback
}
