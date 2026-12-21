package strategy

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

// BuildAIRoutePlan takes a route strictly authored by an external AI agent (via MCP),
// preserves the AI's exact waypoint coordinates and altitudes WITHOUT running any
// heuristic pathfinding, enriches them with 16-bit terrain elevation, WT Grid-KP,
// headings, leg lengths, standoff range, weapon TOF, and executes a full deterministic
// multi-altitude SHORAD/LR-SAM/Ship LOS physics audit.
func (e *Engine) BuildAIRoutePlan(req model.AIRouteRequest) (*model.RoutePlan, error) {
	if len(req.Waypoints) < 2 {
		return nil, fmt.Errorf("at least 2 AI-authored waypoints are required")
	}

	mid := normalizeMapID(req.MapID)
	bundle, err := e.GetMapBundle(mid, req.Mirror)
	if err != nil {
		return nil, err
	}
	e.mu.RLock()
	tg := e.terrains[mid]
	e.mu.RUnlock()

	myTeam := req.MyTeam
	if myTeam != 1 && myTeam != 2 {
		myTeam = 2
	}
	enemyTeam := 3 - myTeam

	killed := buildKilledSet(req.KilledIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	// Optional spawn airfield resolution (matches ID or picks nearest friendly airfield to WP1)
	var spawnAf model.AirfieldSite
	if req.SpawnAfID != "" {
		if af, err := pickSpawnAirfield(bundle, myTeam, req.SpawnAfID); err == nil {
			spawnAf = af
		}
	}
	if spawnAf.ID == "" {
		spawnAf = pickNearestFriendlyAF(bundle, myTeam, req.Waypoints[0].XKm, req.Waypoints[0].ZKm, model.AirfieldSite{
			ID: "ai_start", Label: req.Waypoints[0].Name, Team: myTeam,
			XKm: req.Waypoints[0].XKm, ZKm: req.Waypoints[0].ZKm,
		})
	}

	// Optional aircraft resolution from BR 9.7+ catalog
	var ac *model.AircraftProfile
	if strings.TrimSpace(req.AircraftID) != "" {
		if found, ok := e.GetAircraft(req.AircraftID); ok {
			ac = found
		}
	}

	// Optional target resolution from TargetKey if explicit coordinates weren't supplied
	tgtLabel := strings.TrimSpace(req.TargetLabel)
	tx, tz := req.TargetXKm, req.TargetZKm
	hasTarget := req.TargetXKm != 0 || req.TargetZKm != 0
	if req.TargetKey != "" {
		for _, s := range bundle.SAMs {
			if s.Key == req.TargetKey || s.ID == req.TargetKey {
				if !hasTarget {
					tx, tz, hasTarget = s.XKm, s.ZKm, true
				}
				if tgtLabel == "" {
					tgtLabel = s.Label
				}
				break
			}
		}
		if !hasTarget {
			for _, b := range bundle.Bases {
				if b.Key == req.TargetKey || b.ID == req.TargetKey {
					tx, tz, hasTarget = b.XKm, b.ZKm, true
					if tgtLabel == "" {
						tgtLabel = b.Label
					}
					break
				}
			}
		}
		if !hasTarget {
			for _, a := range bundle.AEWs {
				if a.Key == req.TargetKey || a.ID == req.TargetKey {
					tx, tz, hasTarget = a.XKm, a.ZKm, true
					if tgtLabel == "" {
						tgtLabel = a.Label
					}
					break
				}
			}
		}
		if !hasTarget {
			for _, sh := range bundle.Ships {
				if sh.Key == req.TargetKey {
					tx, tz, hasTarget = sh.XKm, sh.ZKm, true
					if tgtLabel == "" {
						tgtLabel = sh.Name
					}
					break
				}
			}
		}
	}

	// Enrich every external-AI waypoint verbatim
	wps := make([]model.RouteWaypoint, 0, len(req.Waypoints))
	totalDist := 0.0
	launchIdx := -1

	for i, in := range req.Waypoints {
		elev := 0.0
		if tg != nil {
			elev = tg.GetElevationAt(in.XKm, in.ZKm)
		}
		alt := in.AltM
		if alt <= 0 {
			alt = math.Max(150.0, elev+50.0)
		}
		g, kp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, in.XKm, in.ZKm)
		minSam, _ := minEmitterDist(emitters, 0, in.XKm, in.ZKm)
		if minSam > 900 {
			minSam = 0
		}

		legKm := 0.0
		hdg := 0.0
		if i > 0 {
			prev := req.Waypoints[i-1]
			legKm = math.Hypot(in.XKm-prev.XKm, in.ZKm-prev.ZKm)
			hdg = bearingDeg(prev.XKm, prev.ZKm, in.XKm, in.ZKm)
			totalDist += legKm
		} else if len(req.Waypoints) > 1 {
			next := req.Waypoints[1]
			hdg = bearingDeg(in.XKm, in.ZKm, next.XKm, next.ZKm)
		}

		phase := strings.ToLower(strings.TrimSpace(in.Phase))
		if phase == "" {
			switch i {
			case 0:
				phase = "takeoff"
			case len(req.Waypoints) - 1:
				phase = "rtb"
			default:
				phase = "ingress"
			}
		}
		if phase == "launch" && launchIdx < 0 {
			launchIdx = i
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = fmt.Sprintf("WP-%d", i+1)
		}

		wps = append(wps, model.RouteWaypoint{
			Index:      i + 1,
			Name:       name,
			Phase:      phase,
			XKm:        math.Round(in.XKm*100) / 100,
			ZKm:        math.Round(in.ZKm*100) / 100,
			AltM:       math.Round(alt),
			ElevM:      math.Round(elev),
			Grid:       fmt.Sprintf("%s-KP%d", g, kp),
			HeadingDeg: math.Round(hdg*10) / 10,
			LegDistKm:  math.Round(legKm*10) / 10,
			MinSamKm:   math.Round(minSam*10) / 10,
			Note:       strings.TrimSpace(in.Note),
		})
	}

	if launchIdx < 0 {
		// Fall back to midpoint or last non-rtb waypoint
		launchIdx = len(wps) - 2
		if launchIdx < 0 {
			launchIdx = 0
		}
	}
	launchWp := wps[launchIdx]
	if !hasTarget {
		tx, tz = launchWp.XKm, launchWp.ZKm
		if tgtLabel == "" {
			tgtLabel = launchWp.Name
		}
	}

	tG, tKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, tx, tz)
	tGridStr := fmt.Sprintf("%s-KP%d", tG, tKp)
	standoffKm := math.Hypot(tx-launchWp.XKm, tz-launchWp.ZKm)
	launchBrg := bearingDeg(launchWp.XKm, launchWp.ZKm, tx, tz)
	wepSpd := req.WeaponSpeedMs
	if wepSpd <= 0 {
		wepSpd = 290.0
	}
	tofSec := 0.0
	if standoffKm > 0.1 {
		tofSec = math.Round((standoffKm*1000.0/wepSpd)*10) / 10
	}

	audit := e.AuditRouteMultiAlt(mid, req.Mirror, enemyTeam, wps, req.KilledIDs)

	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = "External AI · MCP"
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("AI Route: %s", tgtLabel)
	}
	mission := req.Mission
	if mission == "" {
		mission = model.MissionSead
	}

	recSpd := req.RecSpeedKmh
	if recSpd <= 0 && ac != nil {
		recSpd = ac.CruiseSpeedKmh
	}
	suit := strings.ToLower(strings.TrimSpace(req.Suitability))
	if suit != "optimal" && suit != "viable" && suit != "high_risk" {
		if audit.ShoradCrossings == 0 {
			suit = "optimal"
		} else {
			suit = "high_risk"
		}
	}

	plan := &model.RoutePlan{
		ID:              fmt.Sprintf("ai_%s_t%d_%d", mid, myTeam, time.Now().Unix()%100000),
		MapID:           mid,
		Mirror:          req.Mirror,
		MyTeam:          myTeam,
		Mission:         mission,
		Author:          author,
		AircraftID:      req.AircraftID,
		AircraftName:    req.AircraftName,
		LoadoutLabel:    strings.TrimSpace(req.LoadoutLabel),
		Suitability:     suit,
		SuitabilityNote: strings.TrimSpace(req.SuitabilityNote),
		Title:           title,
		Summary:         strings.TrimSpace(req.Summary),
		SpawnAf:         spawnAf,
		TargetLabel:     tgtLabel,
		TargetGrid:      tGridStr,
		TargetXKm:       math.Round(tx*100) / 100,
		TargetZKm:       math.Round(tz*100) / 100,
		PartnerLabel:    strings.TrimSpace(req.PartnerLabel),
		PartnerXKm:      math.Round(req.PartnerXKm*100) / 100,
		PartnerZKm:      math.Round(req.PartnerZKm*100) / 100,
		Waypoints:       wps,
		LaunchXKm:       launchWp.XKm,
		LaunchZKm:       launchWp.ZKm,
		LaunchGrid:      launchWp.Grid,
		LaunchBearing:   math.Round(launchBrg*10) / 10,
		StandoffKm:      math.Round(standoffKm*10) / 10,
		TotalDistKm:     math.Round(totalDist*10) / 10,
		MissileTOFS:     tofSec,
		RecAltM:         launchWp.AltM,
		RecSpeedKmh:     math.Round(recSpd),
		Audit:           audit,
		Steps:           req.Checklist,
	}
	if ac != nil {
		plan.AircraftID = ac.ID
		plan.AircraftName = ac.Name
		plan.AircraftBR = ac.BR
		plan.AircraftNation = ac.Nation
	}
	return plan, nil
}

// AuditRouteMultiAlt evaluates a multi-waypoint route interpolating altitude along each leg.
func (e *Engine) AuditRouteMultiAlt(mapID string, mirror bool, enemyTeam int, wps []model.RouteWaypoint, killedIDs []string) model.RouteAudit {
	mid := normalizeMapID(mapID)
	bundle, err := e.GetMapBundle(mid, mirror)
	if err != nil || len(wps) < 2 {
		return model.RouteAudit{MinSamClearKm: 0, Warnings: []string{}}
	}
	e.mu.RLock()
	tg := e.terrains[mid]
	e.mu.RUnlock()
	killed := buildKilledSet(killedIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	shoradCross := 0
	lrSteps := 0
	shipSteps := 0
	totalSteps := 0
	maskedSteps := 0
	minClear := math.MaxFloat64
	closest := ""

	for i := 0; i < len(wps)-1; i++ {
		a, b := wps[i], wps[i+1]
		legDist := math.Hypot(b.XKm-a.XKm, b.ZKm-a.ZKm)
		steps := int(math.Ceil(legDist / 1.5))
		if steps < 1 {
			steps = 1
		}
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			px := a.XKm + (b.XKm-a.XKm)*t
			pz := a.ZKm + (b.ZKm-a.ZKm)*t
			alt := a.AltM + (b.AltM-a.AltM)*t
			if tg != nil {
				if elev := tg.GetElevationAt(px, pz); alt < elev+20 {
					alt = elev + 20
				}
			}
			totalSteps++
			anyExposed := false
			inSh := false

			for _, em := range emitters {
				d := math.Hypot(px-em.xKm, pz-em.zKm)
				if d < minClear {
					minClear = d
					closest = em.name
				}
				if d > em.rangeKm {
					continue
				}
				if tg != nil && !tg.HasLOS(em.xKm, em.zKm, em.hM, px, pz, alt) {
					continue
				}
				anyExposed = true
				switch em.catBit {
				case 2:
					inSh = true
				case 1:
					lrSteps++
				case 4:
					shipSteps++
				}
			}
			if inSh {
				shoradCross++
			}
			if !anyExposed {
				maskedSteps++
			}
		}
	}

	if minClear == math.MaxFloat64 {
		minClear = 0
	}
	maskedPct := 0.0
	if totalSteps > 0 {
		maskedPct = math.Round((float64(maskedSteps)/float64(totalSteps))*1000) / 10
	}

	warnings := []string{}
	if shoradCross > 0 {
		warnings = append(warnings, fmt.Sprintf("Crosses active 12 km SHORAD envelope for %d steps (~%.1f km).", shoradCross, float64(shoradCross)*1.5))
	}
	if lrSteps > 0 {
		warnings = append(warnings, fmt.Sprintf("Exposed to LR-SAM LOS for %d steps (~%.1f km); use ridge masking or lower ingress alt.", lrSteps, float64(lrSteps)*1.5))
	}
	if shipSteps > 0 {
		warnings = append(warnings, fmt.Sprintf("Exposed to warship AA LOS for %d steps (~%.1f km).", shipSteps, float64(shipSteps)*1.5))
	}

	return model.RouteAudit{
		ShoradCrossings:  shoradCross,
		LRSamLosSteps:    lrSteps,
		ShipLosSteps:     shipSteps,
		MinSamClearKm:    math.Round(minClear*10) / 10,
		ClosestThreat:    closest,
		TerrainMaskedPct: maskedPct,
		Warnings:         warnings,
	}
}

// ProbeMapPhysics performs pure deterministic terrain elevation, WT Grid-KP,
// emitter exposure, and optional point-to-point LOS/SHORAD raycasting.
func (e *Engine) ProbeMapPhysics(req model.MapProbeRequest) (*model.MapProbeResponse, error) {
	mid := normalizeMapID(req.MapID)
	bundle, err := e.GetMapBundle(mid, req.Mirror)
	if err != nil {
		return nil, err
	}
	e.mu.RLock()
	tg := e.terrains[mid]
	e.mu.RUnlock()

	myTeam := req.MyTeam
	if myTeam != 1 && myTeam != 2 {
		myTeam = 2
	}
	enemyTeam := 3 - myTeam
	killed := buildKilledSet(req.KilledIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	elev := 0.0
	if tg != nil {
		elev = tg.GetElevationAt(req.XKm, req.ZKm)
	}
	alt := req.AltM
	if alt <= 0 {
		alt = elev + 150
	}
	g, kp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, req.XKm, req.ZKm)

	resp := &model.MapProbeResponse{
		ElevM: math.Round(elev*10) / 10,
		AGLM:  math.Round(math.Max(0, alt-elev)*10) / 10,
		Grid:  g,
		Keypad: kp,
	}

	nearestD := math.MaxFloat64
	nearestName := ""
	exposed := make([]string, 0, 6)
	for _, em := range emitters {
		d := math.Hypot(req.XKm-em.xKm, req.ZKm-em.zKm)
		if d < nearestD {
			nearestD = d
			nearestName = em.name
		}
		if d > em.rangeKm {
			continue
		}
		if tg != nil && !tg.HasLOS(em.xKm, em.zKm, em.hM, req.XKm, req.ZKm, alt) {
			continue
		}
		switch em.catBit {
		case 2:
			resp.InShorad = true
		case 1:
			resp.LRSamLosCount++
		case 4:
			resp.ShipLosCount++
		}
		if len(exposed) < 8 {
			exposed = append(exposed, fmt.Sprintf("%s (%.1f km)", em.name, d))
		}
	}
	if nearestD < math.MaxFloat64 {
		resp.NearestThreat = nearestName
		resp.NearestThreatKm = math.Round(nearestD*10) / 10
	}
	resp.ExposedBy = exposed

	if req.HasEnd {
		endElev := 0.0
		if tg != nil {
			endElev = tg.GetElevationAt(req.X1Km, req.Z1Km)
		}
		endAlt := req.EndAltM
		if endAlt <= 0 {
			endAlt = endElev + 5.0
		}
		dist := math.Hypot(req.X1Km-req.XKm, req.Z1Km-req.ZKm)
		brg := bearingDeg(req.XKm, req.ZKm, req.X1Km, req.Z1Km)
		resp.EndElevM = math.Round(endElev*10) / 10
		resp.DistKm = math.Round(dist*100) / 100
		resp.BearingDeg = math.Round(brg*10) / 10

		losOK := true
		if tg != nil {
			losOK = tg.HasLOS(req.XKm, req.ZKm, alt, req.X1Km, req.Z1Km, endAlt)
		}
		resp.DirectLOS = &losOK

		// Sample terrain peak & threat exposures along segment
		steps := int(math.Ceil(dist / 0.5))
		if steps < 4 {
			steps = 4
		}
		if steps > 240 {
			steps = 240
		}
		peakM := -1e9
		peakX, peakZ := req.XKm, req.ZKm
		shoradHit := 0
		lrHit := 0
		shipHit := 0
		masked := 0
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			px := req.XKm + (req.X1Km-req.XKm)*t
			pz := req.ZKm + (req.Z1Km-req.ZKm)*t
			pAlt := alt + (endAlt-alt)*t
			pe := 0.0
			if tg != nil {
				pe = tg.GetElevationAt(px, pz)
			}
			if pe > peakM {
				peakM = pe
				peakX, peakZ = px, pz
			}
			if pAlt < pe+5 {
				pAlt = pe + 5
			}
			anyExp := false
			inSh := false
			for _, em := range emitters {
				if math.Hypot(px-em.xKm, pz-em.zKm) > em.rangeKm {
					continue
				}
				if tg != nil && !tg.HasLOS(em.xKm, em.zKm, em.hM, px, pz, pAlt) {
					continue
				}
				anyExp = true
				switch em.catBit {
				case 2:
					inSh = true
				case 1:
					lrHit++
				case 4:
					shipHit++
				}
			}
			if inSh {
				shoradHit++
			}
			if !anyExp {
				masked++
			}
		}
		resp.PeakTerrainM = math.Round(peakM*10) / 10
		resp.PeakXKm = math.Round(peakX*100) / 100
		resp.PeakZKm = math.Round(peakZ*100) / 100
		// Deduplicate SHORAD crossings into approximate km steps
		resp.ShoradCrossings = shoradHit
		resp.LRSamLosSteps = lrHit
		resp.ShipLosSteps = shipHit
		resp.TerrainMaskedPct = math.Round((float64(masked)/float64(steps+1))*1000) / 10
	}

	return resp, nil
}
