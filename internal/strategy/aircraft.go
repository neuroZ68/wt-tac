package strategy

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wttac/wt-tac/internal/macapp"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/version"
)

//go:embed aircraft_catalog.json
var embeddedAircraftCatalogJSON []byte

func (e *Engine) loadAircraftCatalog() {
	var list []model.AircraftProfile

	// Prefer external assets/aircraft_catalog.json if present (e.g. after sync-aircraft), else use embedded catalog.
	candidates := []string{
		filepath.Join(filepath.Dir(e.assetsDir), "aircraft_catalog.json"),
		filepath.Join(e.assetsDir, "aircraft_catalog.json"),
		`E:\wt_analysis\assets\aircraft_catalog.json`,
	}
	if p := macapp.Synced("aircraft_catalog.json", version.CleanVersion()); p != "" {
		candidates = append([]string{p}, candidates...)
	}
	loaded := false
	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 10 {
			if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
				loaded = true
				break
			}
		}
	}
	if !loaded && len(embeddedAircraftCatalogJSON) > 2 {
		_ = json.Unmarshal(embeddedAircraftCatalogJSON, &list)
	}

	byID := make(map[string]model.AircraftProfile, len(list))
	for _, ac := range list {
		if ac.ID == "" {
			continue
		}
		byID[strings.ToLower(ac.ID)] = ac
	}
	e.aircraft = list
	e.aircraftByID = byID
}

// ListAircraft filters the BR 9.7+ aircraft catalog.
func (e *Engine) ListAircraft(query, nation, role, cap string, minBR, maxBR float64) []model.AircraftProfile {
	e.mu.RLock()
	defer e.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	nat := strings.ToLower(strings.TrimSpace(nation))
	rl := strings.ToLower(strings.TrimSpace(role))
	cp := strings.ToLower(strings.TrimSpace(cap))

	out := make([]model.AircraftProfile, 0, len(e.aircraft))
	for _, ac := range e.aircraft {
		if minBR > 0 && ac.BR+0.01 < minBR {
			continue
		}
		if maxBR > 0 && ac.BR-0.01 > maxBR {
			continue
		}
		if nat != "" && nat != "all" && ac.Nation != nat {
			continue
		}
		if rl != "" && rl != "all" && ac.RoleClass != rl {
			continue
		}
		if cp != "" && cp != "all" {
			hasCap := false
			for _, w := range ac.Weapons {
				if w.Kind == cp {
					hasCap = true
					break
				}
			}
			if !hasCap {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(ac.ID + " " + ac.Name + " " + ac.ShortName + " " + ac.Nation + " " + strings.Join(ac.Tags, " "))
			if !strings.Contains(hay, q) {
				matchedExample := false
				for _, w := range ac.Weapons {
					if strings.Contains(strings.ToLower(strings.Join(w.Examples, " ")), q) {
						matchedExample = true
						break
					}
				}
				if !matchedExample {
					continue
				}
			}
		}
		out = append(out, ac)
	}
	return out
}

// GetAircraft looks up an aircraft profile by exact ID, replay craft key, or display name.
func (e *Engine) GetAircraft(idOrName string) (*model.AircraftProfile, bool) {
	key := strings.ToLower(strings.TrimSpace(idOrName))
	if key == "" {
		return nil, false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()

	if ac, ok := e.aircraftByID[key]; ok {
		cp := ac
		return &cp, true
	}
	normKey := normalizeCraftToken(key)
	for _, ac := range e.aircraft {
		if normalizeCraftToken(ac.ID) == normKey || normalizeCraftToken(ac.Name) == normKey || normalizeCraftToken(ac.ShortName) == normKey {
			cp := ac
			return &cp, true
		}
	}
	// Substring fallback (shortest matching display name wins)
	var best *model.AircraftProfile
	for i := range e.aircraft {
		ac := &e.aircraft[i]
		if strings.Contains(strings.ToLower(ac.Name), key) || strings.Contains(strings.ToLower(ac.ID), key) {
			if best == nil || len(ac.Name) < len(best.Name) {
				cp := *ac
				best = &cp
			}
		}
	}
	if best != nil {
		return best, true
	}
	return nil, false
}

func normalizeCraftToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer("-", "", "_", "", " ", "", "/", "", ".", "")
	return r.Replace(s)
}

func hasCapKind(ac *model.AircraftProfile, kinds ...string) (*model.WeaponCapability, bool) {
	if ac == nil {
		return nil, false
	}
	for _, target := range kinds {
		for i := range ac.Weapons {
			if ac.Weapons[i].Kind == target {
				return &ac.Weapons[i], true
			}
		}
	}
	return nil, false
}

// BuildAircraftPlaybook generates BR-bracket and loadout-specific tactical advice for any BR 9.7+ aircraft.
func (e *Engine) BuildAircraftPlaybook(idOrName string) (*model.AircraftPlaybook, error) {
	ac, ok := e.GetAircraft(idOrName)
	if !ok {
		return nil, fmt.Errorf("aircraft %q not found in BR 9.7+ catalog", idOrName)
	}

	var bracket string
	var climbAltM float64
	var opening, engKm string
	switch {
	case ac.BR >= 13.7:
		bracket = "13.7–14.3+ Top-Tier Fox-3 / Standoff"
		climbAltM = 7200
		engKm = "30–55 km BVR (Fox-3 loft + crank) / 25–45 km guided standoff SEAD"
		opening = "Climb high to Mach 1.15–1.3+ on a 25–35° flank while keeping enemy radar azimuth near gimbal limits; notch at 90° and chaff-drop to ground clutter if spiked inside 35 km."
	case ac.BR >= 12.7:
		bracket = "12.7–13.3 Early Fox-3 / Heavy PD"
		climbAltM = 5800
		engKm = "22–40 km BVR / 15–35 km standoff strike"
		opening = "Build Mach 1.1 on a flank corridor at 4,500–6,000 m, fire BVR shots from high energy, then immediately notch & dive toward ridge clutter in uptiers."
	case ac.BR >= 11.3:
		bracket = "11.3–12.3 SARH / All-Aspect Supersonic"
		climbAltM = 3200
		engKm = "10–22 km Fox-1 head-on / 10–18 km AGM or LGB strike"
		opening = "Stay fast (Mach 1.0–1.15) using valley terrain masking on ingress; pop up only inside 22 km against isolated targets or after friendly fighters clear high-alt Fox-3/Fox-1 shooters."
	default:
		bracket = "9.7–11.0 Subsonic / Early Supersonic"
		climbAltM = 1200
		engKm = "2–12 km IR / Maverick / CCRP toss"
		opening = "Hug terrain (<150 m AGL if subsonic) away from center furball; preserve speed, watch 6 o'clock for all-aspect IR missiles (AIM-9L/R-60M/Magic), and hit lightly defended convoys/depots."
	}

	if ac.RoleClass == "strike" && climbAltM > 2500 {
		climbAltM = 1600
	}

	var bestMissions []string
	var strengths []string
	var watchouts []string
	var recOps []string

	if c, ok := hasCapKind(ac, "glide_gps"); ok && c.MaxCount >= 6 && c.MaxRangeKm >= 22 {
		bestMissions = append(bestMissions, "Multi-Site SEAD", "SEAD / SAM Strike")
		strengths = append(strengths, fmt.Sprintf("Carries up to %dx %s (%.0f–%.0f km standoff)", c.MaxCount, c.Label, c.MinRangeKm, c.MaxRangeKm))
	} else if c, ok := hasCapKind(ac, "arm"); ok {
		bestMissions = append(bestMissions, "SEAD / SAM Strike")
		strengths = append(strengths, fmt.Sprintf("Dedicated anti-radiation capability (%dx %s)", c.MaxCount, strings.Join(c.Examples, "/")))
	}
	if c, ok := hasCapKind(ac, "standoff_cruise"); ok {
		bestMissions = append(bestMissions, "EWR / Radar Hunt", "Base / Depot Strike")
		strengths = append(strengths, fmt.Sprintf("Long-range standoff strike (%dx %s, ~%.0f km)", c.MaxCount, strings.Join(c.Examples, "/"), c.MaxRangeKm))
	}
	if c, ok := hasCapKind(ac, "ashm"); ok {
		bestMissions = append(bestMissions, "Anti-Ship / Naval")
		strengths = append(strengths, fmt.Sprintf("Sea-skimming AShM carrier (%dx %s)", c.MaxCount, strings.Join(c.Examples, "/")))
	}
	if c, ok := hasCapKind(ac, "agm_tactical", "lgb"); ok {
		bestMissions = append(bestMissions, "Convoy / CAS Sweep", "Base / Depot Strike")
		strengths = append(strengths, fmt.Sprintf("Precision tactical strike (%dx %s)", c.MaxCount, strings.Join(c.Examples, "/")))
	}
	if _, ok := hasCapKind(ac, "nuke"); ok {
		bestMissions = append(bestMissions, "Toss Bomb / Nuke")
	}
	if c, ok := hasCapKind(ac, "aam_arh"); ok {
		bestMissions = append(bestMissions, "CAP / Air Sup")
		strengths = append(strengths, fmt.Sprintf("Active radar BVR (%dx %s)", c.MaxCount, strings.Join(c.Examples, "/")))
	} else if c, ok := hasCapKind(ac, "aam_sarh"); ok {
		bestMissions = append(bestMissions, "CAP / Air Sup")
		strengths = append(strengths, fmt.Sprintf("SARH BVR intercept (%dx %s)", c.MaxCount, strings.Join(c.Examples, "/")))
	}
	if len(bestMissions) == 0 {
		if ac.HasCCRP {
			bestMissions = append(bestMissions, "Base / Depot Strike", "Toss Bomb / Nuke", "Convoy / CAS Sweep")
		} else {
			bestMissions = append(bestMissions, "Convoy / CAS Sweep", "Base / Depot Strike")
		}
	}

	if ac.HasTGP {
		strengths = append(strengths, "Integrated/podded TGP allows long-range target point & convoy spotting")
	}
	if ac.HasCCRP {
		strengths = append(strengths, "CCRP computer supports standoff loft/toss releases")
	}

	if !ac.HasFlares {
		watchouts = append(watchouts, "No countermeasures — pre-turn before enemy IR WEZ and use terrain masking/rockets to spoof seekers.")
	}
	if !ac.HasRWR {
		watchouts = append(watchouts, "No RWR warning — stay below LR-SAM radar horizon and maintain visual scan.")
	}
	if ac.MaxSpeedKmh < 1000 {
		watchouts = append(watchouts, fmt.Sprintf("Subsonic airframe (~%.0f km/h dash): avoid open LR-SAM plateaus and SHORAD-guarded objectives.", ac.MaxSpeedKmh))
	}
	if _, hasLong := hasCapKind(ac, "glide_gps", "standoff_cruise", "arm", "ashm"); !hasLong {
		watchouts = append(watchouts, "Short-range ordnance only: skip heavy Pantsir/Crotale SAM clusters unless already softened or valley-masked.")
	}

	recOps = []string{
		fmt.Sprintf("Target Airspeed: %.0f km/h cruise / %.0f km/h max dash", ac.CruiseSpeedKmh, ac.MaxSpeedKmh),
		fmt.Sprintf("Recommended Primary NE Role: %s", bestMissions[0]),
	}
	if len(watchouts) == 0 {
		watchouts = append(watchouts, "Time cold turns immediately at weapon release to stay outside 12 km SHORAD & SAMP/T intercept envelopes.")
	}

	return &model.AircraftPlaybook{
		Aircraft:       *ac,
		BRBracket:      bracket,
		BestNEMissions: dedupStringsList(bestMissions),
		AirRBOpening:   opening,
		ClimbAltM:      climbAltM,
		EngagementKm:   engKm,
		Strengths:      strengths,
		Watchouts:      watchouts,
		RecommendedOps: recOps,
	}, nil
}

func dedupStringsList(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
