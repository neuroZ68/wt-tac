package strategy

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

type resolvedTactic struct {
	ac              *model.AircraftProfile
	isGenericLegacy bool
	weapon          *model.WeaponCapability
	loadoutKind     string
	loadoutLabel    string
	weaponExamples  []string
	minR            float64
	maxR            float64
	cruiseAltM      float64
	launchAltM      float64
	speedKmh        float64
	weaponSpeedMs   float64
	suitability     string // optimal | viable | high_risk
	suitabilityNote string
	launchVerb      string
}

func isUniversalMission(m model.MissionType) bool {
	switch m {
	case model.MissionSead, model.MissionSeadMulti, model.MissionCasConvoy, model.MissionTacticalNuke:
		return true
	}
	return false
}

func canonicalMission(m model.MissionType) model.MissionType {
	switch m {
	case model.MissionSeadJSOW, model.MissionSeadARM, model.MissionSead:
		return model.MissionSead
	case model.MissionSead2Site, model.MissionSeadMulti:
		return model.MissionSeadMulti
	case model.MissionB61Nuke, model.MissionTacticalNuke:
		return model.MissionTacticalNuke
	default:
		return m
	}
}

func synthesizeCustomAircraft(id string, br float64) *model.AircraftProfile {
	if br <= 0 {
		br = 11.0
	}
	maxSpd := 1260.0
	switch {
	case br < 10.3:
		maxSpd = 980.0
	case br < 11.3:
		maxSpd = 1180.0
	case br >= 12.7:
		maxSpd = 1380.0
	}
	weapons := []model.WeaponCapability{
		weaponKindDefaults("dumb_bombs", []string{"General Purpose Bombs"}, br >= 10.7),
		weaponKindDefaults("rockets", []string{"Unguided Rockets"}, br >= 10.7),
		weaponKindDefaults("aam_ir", []string{"IR AAM"}, false),
	}
	if br >= 10.3 {
		weapons = append([]model.WeaponCapability{weaponKindDefaults("agm_tactical", []string{"Tactical AGM"}, true)}, weapons...)
	}
	if br >= 11.3 {
		weapons = append(weapons, weaponKindDefaults("aam_sarh", []string{"SARH AAM"}, false))
	}
	if br >= 12.7 {
		weapons = append([]model.WeaponCapability{weaponKindDefaults("glide_gps", []string{"Guided Glide Munitions"}, true)}, weapons...)
		weapons = append(weapons, weaponKindDefaults("aam_arh", []string{"Fox-3 ARH"}, false))
	}
	return &model.AircraftProfile{
		ID:             strings.ToLower(id),
		Name:           id,
		ShortName:      id,
		Nation:         "custom",
		BR:             br,
		RoleClass:      "fighter",
		MaxSpeedKmh:    maxSpd,
		CruiseSpeedKmh: math.Round(maxSpd * 0.85),
		HasRadar:       br >= 10.7,
		HasRWR:         br >= 10.0,
		HasTGP:         br >= 11.0,
		HasCCRP:        br >= 10.7,
		HasCCIP:        br >= 10.3,
		HasFlares:      br >= 10.0,
		Weapons:        weapons,
	}
}

func (e *Engine) resolveAircraftForReq(req model.PlanRequest) *model.AircraftProfile {
	id := strings.TrimSpace(req.AircraftID)
	if id == "" {
		return nil
	}
	if ac, ok := e.GetAircraft(id); ok {
		return ac
	}
	return synthesizeCustomAircraft(id, req.AircraftBR)
}

func (e *Engine) resolveTactic(req model.PlanRequest) resolvedTactic {
	ac := e.resolveAircraftForReq(req)
	canon := canonicalMission(req.Mission)

	// Legacy path when no aircraft or custom loadout was specified on legacy mission modes
	if ac == nil && strings.TrimSpace(req.LoadoutKind) == "" && !isUniversalMission(req.Mission) {
		alt, spd := defaultMissionProfile(req.Mission, req.CruiseAltM, req.SpeedKmh)
		return resolvedTactic{
			isGenericLegacy: true,
			cruiseAltM:      alt,
			launchAltM:      alt,
			speedKmh:        spd,
			suitability:     "optimal",
		}
	}

	var wep *model.WeaponCapability
	loadReq := strings.TrimSpace(strings.ToLower(req.LoadoutKind))
	if loadReq == "auto" {
		loadReq = ""
	}
	if ac != nil {
		if loadReq != "" {
			for i := range ac.Weapons {
				if ac.Weapons[i].Kind == loadReq {
					cp := ac.Weapons[i]
					wep = &cp
					break
				}
			}
		}
		if wep == nil {
			wep = pickBestWeaponForMission(ac, canon, req.Mission)
		}
	} else if loadReq != "" {
		def := weaponKindDefaults(loadReq, nil, true)
		def.Kind = loadReq
		wep = &def
	}

	// Default synthetic weapon if neither aircraft nor loadout gave one (universal mission without plane)
	if wep == nil {
		wep = defaultUniversalWeaponForMission(canon)
	}

	tac := resolvedTactic{
		ac:             ac,
		weapon:         wep,
		loadoutKind:    wep.Kind,
		loadoutLabel:   wep.Label,
		weaponExamples: append([]string(nil), wep.Examples...),
		minR:           wep.MinRangeKm,
		maxR:           wep.MaxRangeKm,
		cruiseAltM:     wep.OptAltM,
		launchAltM:     wep.OptAltM,
		weaponSpeedMs:  wep.SpeedMs,
		suitability:    "optimal",
	}

	// Realistic aircraft airspeed bounded by actual airframe envelope
	baseSpeed := 1180.0
	if ac != nil && ac.MaxSpeedKmh > 0 {
		baseSpeed = ac.MaxSpeedKmh * 0.90
		if canon == model.MissionSead && wep.Kind == "arm" {
			baseSpeed = ac.MaxSpeedKmh * 0.98
		} else if canon == model.MissionNavalStrike || canon == model.MissionCasConvoy || wep.Kind == "dumb_bombs" || wep.Kind == "rockets" {
			baseSpeed = math.Min(ac.CruiseSpeedKmh*1.02, ac.MaxSpeedKmh*0.88)
		}
		if canon == model.MissionTacticalNuke {
			baseSpeed = ac.MaxSpeedKmh * 0.96
		}
	}
	if req.SpeedKmh > 0 {
		baseSpeed = req.SpeedKmh
	}
	tac.speedKmh = math.Round(baseSpeed)

	// Subsonic aircraft lose ~30% glide/standoff kinematics compared to Mach 1.2+ jets
	if ac != nil && ac.MaxSpeedKmh > 0 && ac.MaxSpeedKmh < 960 {
		if wep.Kind == "glide_gps" || wep.Kind == "arm" || wep.Kind == "standoff_cruise" {
			tac.minR = math.Max(10.0, tac.minR*0.72)
			tac.maxR = math.Max(tac.minR+4.0, tac.maxR*0.72)
		}
		if tac.cruiseAltM > 3200 {
			tac.cruiseAltM = 2800
			tac.launchAltM = 2800
		}
	}

	// Mission-specific altitude, standoff, and suitability scoring
	switch canon {
	case model.MissionSead:
		switch wep.Kind {
		case "arm":
			tac.launchVerb = "Loft Anti-Radiation Missile"
			if tac.maxR < 30 {
				tac.suitability = "viable"
				tac.suitabilityNote = "Early/mid-range ARM — approach low behind terrain before pop-up."
			}
		case "standoff_cruise":
			tac.cruiseAltM = 450
			tac.launchAltM = math.Max(wep.OptAltM, 2600)
			tac.launchVerb = "Pop up and launch long-range standoff cruise/AGM"
		case "glide_gps":
			if tac.maxR >= 24 {
				tac.minR = math.Max(tac.minR, 22)
				tac.maxR = math.Min(tac.maxR, 34)
				tac.launchVerb = "Ripple GPS/Glide saturation across launchers, FCS, search radar & cover"
				if wep.MaxCount < 6 {
					tac.suitability = "viable"
					tac.suitabilityNote = fmt.Sprintf("Limited glide count (%dx) — prioritize Tracker/FCS + Search Radar first.", wep.MaxCount)
				}
			} else {
				tac.cruiseAltM = 350
				tac.launchAltM = math.Max(wep.OptAltM, 2800)
				tac.suitability = "viable"
				tac.suitabilityNote = "Medium-range JDAM/glide — mask low to 14–22 km before quick pop-up."
				tac.launchVerb = "Pop up to loft guided glide bombs onto SAM radars"
			}
		case "agm_tactical", "lgb":
			tac.cruiseAltM = 250
			tac.launchAltM = math.Max(1400, math.Min(wep.OptAltM, 2600))
			tac.minR = math.Max(11.5, wep.MinRangeKm)
			tac.maxR = math.Max(tac.minR+3.0, wep.MaxRangeKm)
			tac.suitability = "viable"
			tac.suitabilityNote = "Short/medium-range AGM/LGB — stay outside 12 km SHORAD bubble, mask behind ridge until final shot."
			tac.launchVerb = "Peek ridge at TGP standoff and fire precision AGM/LGB"
		default:
			tac.cruiseAltM = 90
			tac.launchAltM = 180
			tac.minR = math.Max(4.0, wep.MinRangeKm)
			tac.maxR = math.Max(6.5, wep.MaxRangeKm)
			tac.suitability = "high_risk"
			tac.suitabilityNote = "No standoff SEAD ordnance equipped — direct SAM attack is high risk against Pantsir/Crotale. Target unguarded depots/convoys or wait for friendly SEAD."
			tac.launchVerb = "NOE CCRP toss / pop-up pass (avoid active SHORAD)"
		}

	case model.MissionSeadMulti:
		if (wep.Kind == "glide_gps" && wep.MaxRangeKm >= 22) || wep.Kind == "standoff_cruise" || (wep.Kind == "arm" && wep.MaxRangeKm >= 28) {
			if wep.MaxCount >= 8 {
				tac.minR = 32
				tac.maxR = math.Min(wep.MaxRangeKm, 44)
				tac.suitability = "optimal"
			} else if wep.MaxCount >= 4 {
				tac.minR = 28
				tac.maxR = math.Min(wep.MaxRangeKm, 40)
				tac.suitability = "viable"
				tac.suitabilityNote = fmt.Sprintf("Splits %dx %s across 2 SAM sites (prioritize Tracker FCS + Search Radar at each).", wep.MaxCount, shortExampleStr(wep))
			} else {
				tac.minR = 26
				tac.maxR = math.Min(wep.MaxRangeKm, 38)
				tac.suitability = "high_risk"
				tac.suitabilityNote = fmt.Sprintf("Only %dx long-range weapons — insufficient to fully saturate 2 sites + cover; will engage primary battery cleanly.", wep.MaxCount)
			}
			tac.launchVerb = "Dual-site single-pass standoff saturation"
		} else {
			tac.suitability = "high_risk"
			tac.suitabilityNote = "Aircraft lacks long-range glide/ARM multi-target weapons — falling back to single-site masked approach."
			tac.cruiseAltM = 200
			tac.launchAltM = 1200
			tac.minR = math.Max(8.0, wep.MinRangeKm)
			tac.maxR = math.Max(13.0, wep.MaxRangeKm)
			tac.launchVerb = "Single-site masked approach"
		}

	case model.MissionEwrSnipe:
		if wep.Kind == "standoff_cruise" || (wep.Kind == "glide_gps" && wep.MaxRangeKm >= 24) || wep.Kind == "arm" {
			tac.cruiseAltM = 450
			tac.launchAltM = 2600
			tac.minR = math.Max(22, wep.MinRangeKm)
			tac.maxR = math.Min(62, wep.MaxRangeKm)
			tac.suitability = "optimal"
			tac.launchVerb = "Popup from low flank corridor and snipe EWR"
		} else if wep.Kind == "agm_tactical" || wep.Kind == "lgb" || wep.Kind == "glide_gps" {
			tac.cruiseAltM = 250
			tac.launchAltM = 1800
			tac.minR = math.Max(12.8, wep.MinRangeKm)
			tac.maxR = math.Max(16.0, wep.MaxRangeKm)
			tac.suitability = "viable"
			tac.suitabilityNote = fmt.Sprintf("Medium-range %s requires 13–18 km masked approach outside SHORAD ring.", wep.Label)
			tac.launchVerb = "Flank outside 12 km SHORAD and snipe EWR"
		} else {
			tac.cruiseAltM = 100
			tac.launchAltM = 220
			tac.minR = 3.5
			tac.maxR = 7.5
			tac.suitability = "high_risk"
			tac.suitabilityNote = "Unguided ordnance forces close-range pop-up on EWR — verify nearby SAMs are dead first."
			tac.launchVerb = "NOE ridge toss / rocket run on EWR"
		}

	case model.MissionInterdiction:
		switch wep.Kind {
		case "glide_gps", "standoff_cruise":
			tac.cruiseAltM = 450
			tac.launchAltM = 2800
			tac.minR = math.Max(18, wep.MinRangeKm*0.8)
			tac.maxR = math.Max(26, wep.MaxRangeKm*0.9)
			tac.launchVerb = "Standoff guided strike onto depot/base"
		case "agm_tactical", "lgb":
			tac.cruiseAltM = 300
			tac.launchAltM = 1500
			tac.minR = math.Max(10, wep.MinRangeKm)
			tac.maxR = math.Max(16, wep.MaxRangeKm)
			tac.launchVerb = "TGP precision strike on base buildings"
		default:
			if ac != nil && ac.HasCCRP {
				tac.cruiseAltM = 140
				tac.launchAltM = 320
				tac.minR = 5.0
				tac.maxR = 8.5
				tac.suitability = "viable"
				tac.suitabilityNote = "CCRP unguided toss — stay at deck speed, pull 25–30° for loft release, then break cold."
				tac.launchVerb = "CCRP loft/toss bombing run on depot"
			} else {
				tac.cruiseAltM = 90
				tac.launchAltM = 150
				tac.minR = 1.8
				tac.maxR = 3.8
				tac.suitability = "viable"
				tac.suitabilityNote = "No CCRP or guided weapons — fly fast NOE valley pass for CCIP/iron-bomb laydown."
				tac.launchVerb = "Fast NOE CCIP laydown across base"
			}
		}

	case model.MissionCasConvoy:
		switch wep.Kind {
		case "agm_tactical":
			tac.cruiseAltM = 280
			tac.launchAltM = 1200
			tac.minR = 8.0
			tac.maxR = math.Max(14.0, wep.MaxRangeKm)
			tac.launchVerb = "Salvo tactical AGMs along convoy column"
		case "lgb", "glide_gps":
			tac.cruiseAltM = 350
			tac.launchAltM = 1800
			tac.minR = 9.0
			tac.maxR = math.Min(20.0, wep.MaxRangeKm)
			tac.launchVerb = "Designate lead & AA vehicles in convoy with TGP"
		default:
			tac.cruiseAltM = 110
			tac.launchAltM = 240
			tac.minR = 2.5
			tac.maxR = 5.5
			if wep.Kind == "dumb_bombs" || wep.Kind == "rockets" {
				tac.suitability = "optimal"
			}
			tac.launchVerb = "Low-level rocket / gun / CCIP strafe sweep along convoy road"
		}

	case model.MissionNavalStrike:
		if wep.Kind == "ashm" {
			tac.cruiseAltM = 45
			tac.launchAltM = 55
			tac.minR = math.Max(24, wep.MinRangeKm)
			tac.maxR = math.Max(36, wep.MaxRangeKm)
			tac.suitability = "optimal"
			tac.launchVerb = "Sea-skimming AShM salvo"
		} else if wep.Kind == "standoff_cruise" || (wep.Kind == "glide_gps" && wep.MaxRangeKm >= 22) {
			tac.cruiseAltM = 60
			tac.launchAltM = 2200
			tac.minR = 22
			tac.maxR = math.Min(36, wep.MaxRangeKm)
			tac.suitability = "viable"
			tac.suitabilityNote = "No dedicated AShM — use saturation salvo from 22–32 km; CIWS/DDG SAM may intercept single bombs."
			tac.launchVerb = "High-saturation glide/cruise salvo onto warship"
		} else {
			tac.cruiseAltM = 45
			tac.launchAltM = 90
			tac.minR = math.Max(6.0, wep.MinRangeKm)
			tac.maxR = math.Max(12.0, wep.MaxRangeKm)
			tac.suitability = "high_risk"
			tac.suitabilityNote = "Lacks sea-skimming AShMs — avoid Aegis destroyers (Halsey/052D) and target outer Frigates below radar horizon."
			tac.launchVerb = "Wave-skimming Maverick/skip-bomb pass on Frigate"
		}

	case model.MissionTacticalNuke:
		tac.cruiseAltM = 90
		tac.launchAltM = 200
		if tac.speedKmh >= 1200 {
			tac.minR = 9.5
			tac.maxR = 12.0
		} else if tac.speedKmh >= 950 {
			tac.minR = 6.5
			tac.maxR = 9.0
		} else {
			tac.minR = 4.0
			tac.maxR = 6.5
			tac.suitability = "viable"
			tac.suitabilityNote = "Subsonic airframe shortens CCRP toss throw (~4–6.5 km) — approach via deepest valley mask."
		}
		if _, hasNuke := hasCapKind(ac, "nuke"); !hasNuke && ac != nil && !ac.HasCCRP {
			tac.suitability = "high_risk"
			tac.suitabilityNote = "Aircraft lacks CCRP ballistics computer — use heavy dumb bomb low-level dash."
		}
		tac.launchVerb = "Low-level NOE dash & ridge CCRP toss loft"

	case model.MissionCapCover:
		switch wep.Kind {
		case "aam_arh":
			tac.cruiseAltM = 6500
			tac.launchAltM = 6500
			tac.suitability = "optimal"
			tac.launchVerb = "Fox-3 high-energy BVR CAP racetrack"
		case "aam_sarh":
			tac.cruiseAltM = 4200
			tac.launchAltM = 4200
			tac.suitability = "viable"
			tac.suitabilityNote = "SARH Fox-1 CAP — stay mid-altitude near terrain ridges, support lock to impact, and crank."
			tac.launchVerb = "Fox-1 PD BVR patrol outside enemy SAM WEZ"
		default:
			tac.cruiseAltM = 1800
			tac.launchAltM = 1800
			if ac != nil && ac.RoleClass == "strike" {
				tac.suitability = "high_risk"
				tac.suitabilityNote = "Strike airframe with IR-only AAMs — stay behind friendly frontline SAMs for defensive ambush."
			} else {
				tac.suitability = "viable"
				tac.suitabilityNote = "IR/Gunfighter CAP — ambush low strikers below ridge horizon rather than jousting high-alt BVR jets."
			}
			tac.launchVerb = "Low/mid-alt IR ambush patrol protecting frontline"
		}
	}

	// Explicit user cruise/pop-up altitude override
	if req.CruiseAltM > 0 {
		tac.cruiseAltM = req.CruiseAltM
		tac.launchAltM = math.Max(req.CruiseAltM, 90)
	}
	if tac.weaponSpeedMs <= 0 {
		tac.weaponSpeedMs = 290
	}
	return tac
}

func pickBestWeaponForMission(ac *model.AircraftProfile, canon, orig model.MissionType) *model.WeaponCapability {
	if ac == nil {
		return nil
	}
	var order []string
	switch canon {
	case model.MissionSead:
		if orig == model.MissionSeadARM {
			order = []string{"arm", "standoff_cruise", "glide_gps", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
		} else {
			order = []string{"glide_gps", "arm", "standoff_cruise", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
		}
	case model.MissionSeadMulti:
		order = []string{"glide_gps", "standoff_cruise", "arm", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
	case model.MissionEwrSnipe:
		order = []string{"standoff_cruise", "glide_gps", "arm", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
	case model.MissionInterdiction:
		order = []string{"glide_gps", "standoff_cruise", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
	case model.MissionCasConvoy:
		order = []string{"agm_tactical", "lgb", "glide_gps", "rockets", "dumb_bombs"}
	case model.MissionNavalStrike:
		order = []string{"ashm", "standoff_cruise", "glide_gps", "agm_tactical", "lgb", "dumb_bombs", "rockets"}
	case model.MissionTacticalNuke:
		order = []string{"nuke", "dumb_bombs", "glide_gps", "lgb", "rockets"}
	case model.MissionCapCover:
		order = []string{"aam_arh", "aam_sarh", "aam_ir", "rockets", "dumb_bombs"}
	}
	for _, k := range order {
		for i := range ac.Weapons {
			if ac.Weapons[i].Kind == k {
				cp := ac.Weapons[i]
				return &cp
			}
		}
	}
	if len(ac.Weapons) > 0 {
		cp := ac.Weapons[0]
		return &cp
	}
	def := weaponKindDefaults("dumb_bombs", []string{"Standard Loadout"}, ac.HasCCRP)
	def.Kind = "dumb_bombs"
	return &def
}

func defaultUniversalWeaponForMission(canon model.MissionType) *model.WeaponCapability {
	switch canon {
	case model.MissionSead:
		w := weaponKindDefaults("glide_gps", []string{"AGM-154 / SDB / ARM"}, true)
		w.Kind = "glide_gps"
		return &w
	case model.MissionSeadMulti:
		w := weaponKindDefaults("glide_gps", []string{"5+5 Glide / ARM"}, true)
		w.Kind = "glide_gps"
		w.MaxCount = 10
		return &w
	case model.MissionEwrSnipe:
		w := weaponKindDefaults("standoff_cruise", []string{"Standoff AGM / Cruise"}, true)
		w.Kind = "standoff_cruise"
		return &w
	case model.MissionCasConvoy:
		w := weaponKindDefaults("agm_tactical", []string{"Tactical AGM / Rockets"}, true)
		w.Kind = "agm_tactical"
		return &w
	case model.MissionNavalStrike:
		w := weaponKindDefaults("ashm", []string{"Anti-Ship Missile"}, true)
		w.Kind = "ashm"
		return &w
	case model.MissionTacticalNuke:
		w := weaponKindDefaults("nuke", []string{"CCRP Toss Bomb"}, true)
		w.Kind = "nuke"
		return &w
	case model.MissionCapCover:
		w := weaponKindDefaults("aam_arh", []string{"BVR AAM"}, true)
		w.Kind = "aam_arh"
		return &w
	default:
		w := weaponKindDefaults("glide_gps", []string{"Precision Guided Munitions"}, true)
		w.Kind = "glide_gps"
		return &w
	}
}

func shortExampleStr(w *model.WeaponCapability) string {
	if w == nil {
		return "ordnance"
	}
	if len(w.Examples) > 0 {
		n := len(w.Examples)
		if n > 2 {
			n = 2
		}
		return strings.Join(w.Examples[:n], " / ")
	}
	return w.Label
}

func applyTacticMetadata(plan *model.RoutePlan, tac resolvedTactic, req model.PlanRequest) {
	if plan == nil {
		return
	}
	plan.Mission = req.Mission
	if tac.ac != nil {
		plan.AircraftID = tac.ac.ID
		plan.AircraftName = tac.ac.Name
		plan.AircraftBR = tac.ac.BR
		plan.AircraftNation = tac.ac.Nation
	} else if req.AircraftID != "" {
		plan.AircraftID = req.AircraftID
		plan.AircraftName = req.AircraftID
		plan.AircraftBR = req.AircraftBR
	}
	plan.LoadoutKind = tac.loadoutKind
	plan.LoadoutLabel = tac.loadoutLabel
	plan.WeaponExamples = tac.weaponExamples
	plan.Suitability = tac.suitability
	plan.SuitabilityNote = tac.suitabilityNote
	if tac.suitabilityNote != "" {
		plan.Audit.Warnings = append(plan.Audit.Warnings, tac.suitabilityNote)
	}
	if tac.ac != nil {
		if !tac.ac.HasRWR && plan.Audit.LRSamLosSteps > 0 {
			plan.Audit.Warnings = append(plan.Audit.Warnings, fmt.Sprintf("%s lacks RWR: avoid exposed LR-SAM steps.", tac.ac.ShortName))
		}
		if !tac.ac.HasFlares && plan.Mission != model.MissionCapCover {
			plan.Audit.Warnings = append(plan.Audit.Warnings, fmt.Sprintf("%s has no flares/chaff: break cold early before SHORAD/IR-SAM range.", tac.ac.ShortName))
		}
	}
}

// --- New Universal Mission: Convoy / CAS Sweep ---

func (e *Engine) planCasConvoy(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	type ambushCand struct {
		label      string
		tx, tz     float64
		lx, lz     float64
		standoff   float64
		score      float64
	}
	var best ambushCand
	best.score = -1e9
	found := false

	// Prefer enemy convoy lanes with lowest SHORAD density
	for i := range bundle.Convoys {
		conv := &bundle.Convoys[i]
		if conv.Team != enemyTeam || len(conv.Points) == 0 {
			continue
		}
		for pi, pt := range conv.Points {
			if pi%2 != 0 && len(conv.Points) > 3 {
				continue
			}
			minShTgt, _ := minEmitterDist(emitters, 2, pt[0], pt[1])
			lx, lz, standoff, ok := findBestStandoffBox(bundle, tg, emitters, spawnAf, pt[0], pt[1], tac.minR, tac.maxR, tac.launchAltM)
			if !ok {
				continue
			}
			minShL, _ := minEmitterDist(emitters, 2, lx, lz)
			dIng := math.Hypot(lx-spawnAf.XKm, lz-spawnAf.ZKm)
			sc := math.Min(minShTgt, 24.0)*3.0 + math.Min(minShL, 25.0)*2.0 - dIng*0.45
			if !found || sc > best.score {
				found = true
				best = ambushCand{label: conv.Name, tx: pt[0], tz: pt[1], lx: lx, lz: lz, standoff: standoff, score: sc}
			}
		}
	}

	// Fallback to frontline Strongpoint / Base if no convoy lanes matched
	if !found {
		for i := range bundle.Bases {
			b := &bundle.Bases[i]
			if b.Team != enemyTeam || killed[b.Key] || killed[b.ID] {
				continue
			}
			if req.TargetKey != "" && b.Key != req.TargetKey && b.ID != req.TargetKey {
				continue
			}
			lx, lz, standoff, ok := findBestStandoffBox(bundle, tg, emitters, spawnAf, b.XKm, b.ZKm, tac.minR, tac.maxR, tac.launchAltM)
			if !ok {
				continue
			}
			minSh, _ := minEmitterDist(emitters, 2, b.XKm, b.ZKm)
			sc := minSh*2.0 - math.Hypot(lx-spawnAf.XKm, lz-spawnAf.ZKm)*0.4
			if !found || sc > best.score {
				found = true
				best = ambushCand{label: b.Label, tx: b.XKm, tz: b.ZKm, lx: lx, lz: lz, standoff: standoff, score: sc}
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("no valid convoy/CAS corridor found on %s", bundle.MapID)
	}

	tf := buildThreatField(bundle, tg, emitters, tac.cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, best.lx, best.lz)
	egressTarget := buildEgressPoint(bundle, emitters, best.lx, best.lz, best.tx, best.tz, spawnAf, myTeam)
	egressPts := tf.findPath(best.lx, best.lz, egressTarget[0], egressTarget[1])

	wepDesc := shortExampleStr(tac.weapon)
	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, tac.launchAltM, tac.cruiseAltM, egressPts, fmt.Sprintf("CAS IP: sweep %s using %s", best.label, wepDesc))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, tac.cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, best.lx, best.lz)
	tGrid, tKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, best.tx, best.tz)
	tGridStr := fmt.Sprintf("%s-KP%d", tGrid, tKp)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(best.lx, best.lz, best.tx, best.tz)
	tofSec := math.Round((best.standoff*1000.0/tac.weaponSpeedMs)*10.0) / 10.0

	craftPrefix := ""
	if tac.ac != nil {
		craftPrefix = tac.ac.ShortName + " · "
	}

	plan := &model.RoutePlan{
		ID:            fmt.Sprintf("cas_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sCAS / Convoy: %s (%s)", craftPrefix, best.label, tGridStr),
		Summary:       fmt.Sprintf("Masked ingress at %.0f m / %.0f km/h to IP %s (%.1f km, brg %05.1f°) to ambush %s with %s.", tac.cruiseAltM, tac.speedKmh, lGridStr, best.standoff, brg, best.label, wepDesc),
		SpawnAf:       spawnAf,
		TargetLabel:   best.label,
		TargetGrid:    tGridStr,
		TargetXKm:     best.tx,
		TargetZKm:     best.tz,
		Waypoints:     wps,
		LaunchXKm:     math.Round(best.lx*100.0) / 100.0,
		LaunchZKm:     math.Round(best.lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(best.standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       tac.launchAltM,
		RecSpeedKmh:   tac.speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Depart %s via valley mask at %.0f m / %.0f km/h toward IP %s.", spawnAf.Label, tac.cruiseAltM, tac.speedKmh, lGridStr),
			fmt.Sprintf("At %.1f km (%05.1f°), ripple %s starting with column SPAAGs/SAM vehicles along %s.", best.standoff, brg, wepDesc, tGridStr),
			"Stay outside neighboring 12 km SHORAD bubbles; break cold into friendly terrain after 1–2 passes.",
		},
	}
	applyTacticMetadata(plan, tac, req)
	return plan, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
