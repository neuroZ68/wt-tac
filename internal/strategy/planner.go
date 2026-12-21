package strategy

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

const pathGridSize = 96

// PlanMission computes a terrain-aware, threat-masked route plan using the default Engine.
func PlanMission(req model.PlanRequest) (*model.RoutePlan, error) {
	eng, err := Default()
	if err != nil {
		return nil, err
	}
	return eng.PlanMission(req)
}

// PlanMission computes a complete tactical route plan for the requested Nuclear Escalation mission.
func (e *Engine) PlanMission(req model.PlanRequest) (*model.RoutePlan, error) {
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
		myTeam = 1
	}
	enemyTeam := 3 - myTeam

	spawnAf, err := pickSpawnAirfield(bundle, myTeam, req.SpawnAfID)
	if err != nil {
		return nil, err
	}

	killed := buildKilledSet(req.KilledIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	// Aircraft- & loadout-aware kinematics (falls back to exact legacy profile when neither aircraft nor universal mode is set)
	tac := e.resolveTactic(req)
	cruiseAltM, speedKmh := tac.cruiseAltM, tac.speedKmh

	var plan *model.RoutePlan
	switch req.Mission {
	case model.MissionEwrSnipe:
		plan, err = e.planEwrSnipe(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	case model.MissionSead, model.MissionSeadJSOW:
		if !tac.isGenericLegacy && tac.loadoutKind == "arm" {
			plan, err = e.planSeadARM(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
		} else {
			plan, err = e.planSeadJSOW(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
		}
	case model.MissionSeadMulti, model.MissionSead2Site:
		if !tac.isGenericLegacy && tac.weapon != nil && ((tac.weapon.Kind != "glide_gps" && tac.weapon.Kind != "standoff_cruise" && tac.weapon.Kind != "arm") || tac.maxR < 20 || tac.weapon.MaxCount < 4) {
			plan, err = e.planSeadJSOW(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
		} else {
			plan, err = e.planSead2Site(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
		}
	case model.MissionSeadARM:
		plan, err = e.planSeadARM(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	case model.MissionTacticalNuke, model.MissionB61Nuke:
		plan, err = e.planB61Nuke(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	case model.MissionNavalStrike:
		plan, err = e.planNavalStrike(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	case model.MissionInterdiction:
		plan, err = e.planInterdiction(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	case model.MissionCasConvoy:
		plan, err = e.planCasConvoy(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, tac, req)
	case model.MissionCapCover:
		plan, err = e.planCapCover(bundle, tg, spawnAf, myTeam, enemyTeam, emitters, killed, cruiseAltM, speedKmh, tac, req)
	default:
		return nil, fmt.Errorf("unsupported mission type %q", req.Mission)
	}
	if err != nil {
		return nil, err
	}
	applyTacticMetadata(plan, tac, req)
	return plan, nil
}

func defaultMissionProfile(m model.MissionType, altReq, spdReq float64) (float64, float64) {
	alt := altReq
	spd := spdReq
	switch m {
	case model.MissionEwrSnipe:
		if alt <= 0 {
			alt = 450.0
		}
		if spd <= 0 {
			spd = 1220.0
		}
	case model.MissionSead, model.MissionSeadJSOW, model.MissionSeadMulti, model.MissionSead2Site:
		if alt <= 0 {
			alt = 6500.0
		}
		if spd <= 0 {
			spd = 1180.0
		}
	case model.MissionSeadARM:
		if alt <= 0 {
			alt = 8500.0
		}
		if spd <= 0 {
			spd = 1420.0
		}
	case model.MissionTacticalNuke, model.MissionB61Nuke:
		if alt <= 0 {
			alt = 90.0 // low-alt AGL floor
		}
		if spd <= 0 {
			spd = 1380.0
		}
	case model.MissionCasConvoy:
		if alt <= 0 {
			alt = 240.0
		}
		if spd <= 0 {
			spd = 860.0
		}
	case model.MissionNavalStrike:
		if alt <= 0 {
			alt = 45.0
		}
		if spd <= 0 {
			spd = 1080.0
		}
	case model.MissionInterdiction:
		if alt <= 0 {
			alt = 350.0
		}
		if spd <= 0 {
			spd = 1200.0
		}
	case model.MissionCapCover:
		if alt <= 0 {
			alt = 6000.0
		}
		if spd <= 0 {
			spd = 1250.0
		}
	}
	return alt, spd
}

func pickSpawnAirfield(bundle *model.NEMapBundle, myTeam int, afID string) (model.AirfieldSite, error) {
	if afID != "" {
		for _, af := range bundle.Airfields {
			if af.ID == afID {
				return af, nil
			}
		}
		return model.AirfieldSite{}, fmt.Errorf("airfield %q not found on %s", afID, bundle.MapID)
	}
	// Prefer team main land airfield
	for _, af := range bundle.Airfields {
		if af.Team == myTeam && !af.IsCarrier && strings.Contains(af.ID, "main") {
			return af, nil
		}
	}
	for _, af := range bundle.Airfields {
		if af.Team == myTeam && !af.IsCarrier {
			return af, nil
		}
	}
	for _, af := range bundle.Airfields {
		if af.Team == myTeam {
			return af, nil
		}
	}
	return model.AirfieldSite{}, fmt.Errorf("no airfield for team %d on %s", myTeam, bundle.MapID)
}

func pickNearestFriendlyAF(bundle *model.NEMapBundle, myTeam int, xKm, zKm float64, fallback model.AirfieldSite) model.AirfieldSite {
	best := fallback
	bestD := math.MaxFloat64
	for _, af := range bundle.Airfields {
		if af.Team != myTeam || af.IsCarrier {
			continue
		}
		d := math.Hypot(af.XKm-xKm, af.ZKm-zKm)
		if d < bestD {
			bestD = d
			best = af
		}
	}
	return best
}

// --- A* Terrain + Threat Grid Pathfinder ---

type astarNode struct {
	idx int
	f   float64
}

type astarHeap []astarNode

func (h astarHeap) Len() int           { return len(h) }
func (h astarHeap) Less(i, j int) bool { return h[i].f < h[j].f }
func (h astarHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *astarHeap) Push(x any)        { *h = append(*h, x.(astarNode)) }
func (h *astarHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type threatField struct {
	minKm    float64
	spanKm   float64
	cellStep float64
	size     int
	cost     []float64
	shorad   []bool
	lrsamLos []bool
}

func buildThreatField(bundle *model.NEMapBundle, tg *TerrainGrid, emitters []threatEmitter, cruiseAltM float64, preferSea bool) *threatField {
	n := pathGridSize
	tf := &threatField{
		minKm:    bundle.MinKm,
		spanKm:   bundle.SpanKm,
		cellStep: bundle.SpanKm / float64(n),
		size:     n,
		cost:     make([]float64, n*n),
		shorad:   make([]bool, n*n),
		lrsamLos: make([]bool, n*n),
	}
	maxKm := bundle.MinKm + bundle.SpanKm

	for r := 0; r < n; r++ {
		z := maxKm - (float64(r)+0.5)*tf.cellStep
		for c := 0; c < n; c++ {
			x := bundle.MinKm + (float64(c)+0.5)*tf.cellStep
			idx := r*n + c
			terr := 0.0
			if tg != nil {
				terr = tg.GetElevationAt(x, z)
			}
			alt := math.Max(cruiseAltM, terr+35.0)
			mult := 1.0

			// Avoid hugging the extreme map boundary
			edgeMargin := 4.0
			if x < bundle.MinKm+edgeMargin || x > maxKm-edgeMargin || z < bundle.MinKm+edgeMargin || z > maxKm-edgeMargin {
				mult += 12.0
			}

			if preferSea && terr > bundle.WaterM+40.0 {
				mult += 3.5 + math.Min(terr/200.0, 6.0)
			} else if cruiseAltM < 500 && terr > cruiseAltM {
				mult += 0.8 + (terr-cruiseAltM)/600.0
			}

			for _, em := range emitters {
				d := math.Hypot(x-em.xKm, z-em.zKm)
				if em.catBit == 2 { // SHORAD 12 km
					if d <= 12.2 {
						tf.shorad[idx] = true
						if tg.HasLOS(em.xKm, em.zKm, em.hM, x, z, alt) {
							mult += 800.0
						} else {
							mult += 40.0 // stay outside 12 km bubble even if masked
						}
					} else if d <= 14.0 {
						mult += 6.0
					}
				} else if d <= em.rangeKm {
					if tg.HasLOS(em.xKm, em.zKm, em.hM, x, z, alt) {
						tf.lrsamLos[idx] = true
						mult += 6.5
					} else {
						mult += 0.25 // terrain-masked corridor bonus
					}
				}
			}
			tf.cost[idx] = mult
		}
	}
	return tf
}

func (tf *threatField) worldToCell(xKm, zKm float64) (int, int) {
	maxKm := tf.minKm + tf.spanKm
	c := int((xKm - tf.minKm) / tf.cellStep)
	r := int((maxKm - zKm) / tf.cellStep)
	if c < 0 {
		c = 0
	} else if c >= tf.size {
		c = tf.size - 1
	}
	if r < 0 {
		r = 0
	} else if r >= tf.size {
		r = tf.size - 1
	}
	return r, c
}

func (tf *threatField) cellToWorld(r, c int) (float64, float64) {
	maxKm := tf.minKm + tf.spanKm
	x := tf.minKm + (float64(c)+0.5)*tf.cellStep
	z := maxKm - (float64(r)+0.5)*tf.cellStep
	return x, z
}

func (tf *threatField) findPath(startX, startZ, endX, endZ float64) [][2]float64 {
	sr, sc := tf.worldToCell(startX, startZ)
	er, ec := tf.worldToCell(endX, endZ)
	n := tf.size
	startIdx := sr*n + sc
	endIdx := er*n + ec
	if startIdx == endIdx {
		return [][2]float64{{startX, startZ}, {endX, endZ}}
	}

	gScore := make([]float64, n*n)
	parent := make([]int, n*n)
	closed := make([]bool, n*n)
	for i := range gScore {
		gScore[i] = math.Inf(1)
		parent[i] = -1
	}
	gScore[startIdx] = 0

	pq := &astarHeap{{idx: startIdx, f: math.Hypot(float64(er-sr), float64(ec-sc)) * tf.cellStep}}
	heap.Init(pq)

	dr := [8]int{-1, -1, -1, 0, 0, 1, 1, 1}
	dc := [8]int{-1, 0, 1, -1, 1, -1, 0, 1}
	stepDist := [8]float64{math.Sqrt2, 1, math.Sqrt2, 1, 1, math.Sqrt2, 1, math.Sqrt2}

	for pq.Len() > 0 {
		cur := heap.Pop(pq).(astarNode)
		if cur.idx == endIdx {
			break
		}
		if closed[cur.idx] {
			continue
		}
		closed[cur.idx] = true

		r := cur.idx / n
		c := cur.idx % n
		for k := 0; k < 8; k++ {
			nr := r + dr[k]
			nc := c + dc[k]
			if nr < 0 || nr >= n || nc < 0 || nc >= n {
				continue
			}
			nIdx := nr*n + nc
			if closed[nIdx] {
				continue
			}
			edgeCost := stepDist[k] * tf.cellStep * 0.5 * (tf.cost[cur.idx] + tf.cost[nIdx])
			tentative := gScore[cur.idx] + edgeCost
			if tentative < gScore[nIdx] {
				gScore[nIdx] = tentative
				parent[nIdx] = cur.idx
				h := math.Hypot(float64(er-nr), float64(ec-nc)) * tf.cellStep
				heap.Push(pq, astarNode{idx: nIdx, f: tentative + h})
			}
		}
	}

	if parent[endIdx] == -1 {
		return [][2]float64{{startX, startZ}, {endX, endZ}}
	}

	raw := make([][2]float64, 0, 64)
	for cur := endIdx; cur != -1; cur = parent[cur] {
		r := cur / n
		c := cur % n
		x, z := tf.cellToWorld(r, c)
		raw = append(raw, [2]float64{x, z})
	}
	// Reverse to start -> end and snap endpoints
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	raw[0] = [2]float64{startX, startZ}
	raw[len(raw)-1] = [2]float64{endX, endZ}

	return tf.smoothPath(raw)
}

func (tf *threatField) segmentSafeForShortcut(raw [][2]float64, i, j int) bool {
	p0, p1 := raw[i], raw[j]
	origMaxCost := 0.0
	origHasShorad := false
	for k := i; k <= j; k++ {
		r, c := tf.worldToCell(raw[k][0], raw[k][1])
		idx := r*tf.size + c
		if tf.cost[idx] > origMaxCost {
			origMaxCost = tf.cost[idx]
		}
		if tf.shorad[idx] {
			origHasShorad = true
		}
	}
	dist := math.Hypot(p1[0]-p0[0], p1[1]-p0[1])
	steps := int(math.Ceil(dist / (tf.cellStep * 0.5)))
	if steps < 2 {
		steps = 2
	}
	maxAllowed := math.Max(8.5, origMaxCost*1.15)
	for s := 1; s < steps; s++ {
		t := float64(s) / float64(steps)
		x := p0[0] + (p1[0]-p0[0])*t
		z := p0[1] + (p1[1]-p0[1])*t
		r, c := tf.worldToCell(x, z)
		idx := r*tf.size + c
		if (tf.shorad[idx] && !origHasShorad) || tf.cost[idx] > maxAllowed {
			return false
		}
	}
	return true
}

func pointLineDistKm(p, a, b [2]float64) float64 {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dz*dz
	if l2 < 1e-9 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	return math.Abs(dz*p[0]-dx*p[1]+b[0]*a[1]-b[1]*a[0]) / math.Sqrt(l2)
}

func (tf *threatField) simplifyPolyline(pts [][2]float64, tolKm float64) [][2]float64 {
	if len(pts) <= 3 {
		return pts
	}
	cur := append([][2]float64(nil), pts...)
	for len(cur) > 3 {
		bestIdx := -1
		bestDev := tolKm
		for k := 1; k < len(cur)-1; k++ {
			dev := pointLineDistKm(cur[k], cur[k-1], cur[k+1])
			if dev < bestDev {
				// Ensure dropping cur[k] does not introduce a new SHORAD crossing
				sub := [][2]float64{cur[k-1], cur[k], cur[k+1]}
				if tf.segmentSafeForShortcut(sub, 0, 2) {
					bestDev = dev
					bestIdx = k
				}
			}
		}
		if bestIdx == -1 {
			break
		}
		cur = append(cur[:bestIdx], cur[bestIdx+1:]...)
	}
	return cur
}

func (tf *threatField) smoothPath(raw [][2]float64) [][2]float64 {
	if len(raw) <= 2 {
		return raw
	}
	out := make([][2]float64, 0, 12)
	i := 0
	out = append(out, raw[0])
	for i < len(raw)-1 {
		next := i + 1
		for j := len(raw) - 1; j > i+1; j-- {
			if tf.segmentSafeForShortcut(raw, i, j) {
				next = j
				break
			}
		}
		out = append(out, raw[next])
		i = next
	}
	return tf.simplifyPolyline(out, 1.8)
}

// enemyBacklinePenalty strongly penalizes placing a release box behind enemy backlines opposite spawnAf.
func enemyBacklinePenalty(spawnAf model.AirfieldSite, tx, tz, lx, lz float64) float64 {
	ang := angleDiffDeg(bearingDeg(tx, tz, lx, lz), bearingDeg(tx, tz, spawnAf.XKm, spawnAf.ZKm))
	if ang <= 75.0 {
		return 0
	}
	pen := (ang - 75.0) * 3.5
	if ang > 110.0 {
		pen += 300.0
	}
	return pen
}

// --- Geometry & Mission Helpers ---

func bearingDeg(x1, z1, x2, z2 float64) float64 {
	deg := math.Atan2(x2-x1, z2-z1) * 180.0 / math.Pi
	for deg < 0 {
		deg += 360.0
	}
	for deg >= 360.0 {
		deg -= 360.0
	}
	return math.Round(deg*10.0) / 10.0
}

func angleDiffDeg(a, b float64) float64 {
	d := math.Abs(a - b)
	for d > 180.0 {
		d = 360.0 - d
	}
	return d
}

func clampToMap(bundle *model.NEMapBundle, xKm, zKm, marginKm float64) (float64, float64) {
	lo := bundle.MinKm + marginKm
	hi := bundle.MinKm + bundle.SpanKm - marginKm
	if xKm < lo {
		xKm = lo
	} else if xKm > hi {
		xKm = hi
	}
	if zKm < lo {
		zKm = lo
	} else if zKm > hi {
		zKm = hi
	}
	return xKm, zKm
}

func minEmitterDist(emitters []threatEmitter, catBit byte, xKm, zKm float64) (float64, string) {
	best := 999.0
	name := ""
	for _, em := range emitters {
		if catBit != 0 && em.catBit != catBit {
			continue
		}
		d := math.Hypot(xKm-em.xKm, zKm-em.zKm)
		if d < best {
			best = d
			name = em.name
		}
	}
	return best, name
}

func countMissileShoradCrossings(tg *TerrainGrid, emitters []threatEmitter, lx, lz, lAltM, tx, tz, tAltM float64) int {
	crossings := 0
	inPrev := false
	for i := 1; i < 24; i++ {
		t := float64(i) / 24.0
		mx := lx + (tx-lx)*t
		mz := lz + (tz-lz)*t
		mh := lAltM + (tAltM-lAltM)*t
		hit := false
		for _, em := range emitters {
			if em.catBit != 2 {
				continue
			}
			if math.Hypot(mx-em.xKm, mz-em.zKm) <= 12.0 && tg.HasLOS(em.xKm, em.zKm, em.hM, mx, mz, mh) {
				hit = true
				break
			}
		}
		if hit && !inPrev {
			crossings++
		}
		inPrev = hit
	}
	return crossings
}

func buildWaypoints(bundle *model.NEMapBundle, tg *TerrainGrid, emitters []threatEmitter, spawnAf model.AirfieldSite, ingressPts [][2]float64, launchAltM float64, cruiseAltM float64, egressPts [][2]float64, launchNote string) ([]model.RouteWaypoint, float64) {
	type rawWp struct {
		name  string
		phase string
		x     float64
		z     float64
		altM  float64
		note  string
	}

	raw := make([]rawWp, 0, len(ingressPts)+len(egressPts)+2)
	for idx, p := range ingressPts {
		if idx == 0 {
			raw = append(raw, rawWp{name: spawnAf.Label, phase: "takeoff", x: p[0], z: p[1], altM: cruiseAltM, note: "Spawn & depart low"})
		} else if idx == len(ingressPts)-1 {
			if math.Abs(launchAltM-cruiseAltM) > 400 && len(ingressPts) >= 2 {
				// Add popup waypoint 4 km before launch
				prev := ingressPts[idx-1]
				d := math.Hypot(p[0]-prev[0], p[1]-prev[1])
				if d > 5.0 {
					t := (d - 4.0) / d
					raw = append(raw, rawWp{
						name:  "Popup / Climb",
						phase: "popup",
						x:     prev[0] + (p[0]-prev[0])*t,
						z:     prev[1] + (p[1]-prev[1])*t,
						altM:  launchAltM,
						note:  fmt.Sprintf("Climb to %.0f m for sensor/weapon LOS", launchAltM),
					})
				}
			}
			raw = append(raw, rawWp{name: "Launch Box", phase: "launch", x: p[0], z: p[1], altM: launchAltM, note: launchNote})
		} else {
			raw = append(raw, rawWp{name: fmt.Sprintf("IP-%d", idx), phase: "ingress", x: p[0], z: p[1], altM: cruiseAltM})
		}
	}

	for idx, p := range egressPts {
		if idx == 0 && len(ingressPts) > 0 {
			last := ingressPts[len(ingressPts)-1]
			if math.Hypot(p[0]-last[0], p[1]-last[1]) < 1.0 {
				continue
			}
		}
		phase := "egress"
		name := fmt.Sprintf("Egress-%d", idx+1)
		note := "Cold turn / terrain mask"
		if idx == len(egressPts)-1 {
			phase = "rtb"
			name = "RTB Recovery"
			note = "Return to safe airspace / forward AF"
		}
		raw = append(raw, rawWp{name: name, phase: phase, x: p[0], z: p[1], altM: cruiseAltM, note: note})
	}

	wps := make([]model.RouteWaypoint, 0, len(raw))
	totalDist := 0.0
	for i, w := range raw {
		elev := 0.0
		if tg != nil {
			elev = tg.GetElevationAt(w.x, w.z)
		}
		alt := math.Max(w.altM, elev+35.0)
		grid, kp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, w.x, w.z)
		legDist := 0.0
		hdg := 0.0
		if i > 0 {
			prev := raw[i-1]
			legDist = math.Hypot(w.x-prev.x, w.z-prev.z)
			hdg = bearingDeg(prev.x, prev.z, w.x, w.z)
			totalDist += legDist
		} else if len(raw) > 1 {
			hdg = bearingDeg(w.x, w.z, raw[1].x, raw[1].z)
		}
		minSam, _ := minEmitterDist(emitters, 0, w.x, w.z)

		wps = append(wps, model.RouteWaypoint{
			Index:      i + 1,
			Name:       w.name,
			Phase:      w.phase,
			XKm:        math.Round(w.x*100.0) / 100.0,
			ZKm:        math.Round(w.z*100.0) / 100.0,
			AltM:       math.Round(alt),
			ElevM:      math.Round(elev),
			Grid:       fmt.Sprintf("%s-KP%d", grid, kp),
			HeadingDeg: hdg,
			LegDistKm:  math.Round(legDist*10.0) / 10.0,
			MinSamKm:   math.Round(minSam*10.0) / 10.0,
			Note:       w.note,
		})
	}
	return wps, math.Round(totalDist*10.0) / 10.0
}

func ptsFromWaypoints(wps []model.RouteWaypoint) [][2]float64 {
	pts := make([][2]float64, len(wps))
	for i, w := range wps {
		pts[i] = [2]float64{w.XKm, w.ZKm}
	}
	return pts
}

func buildEgressPoint(bundle *model.NEMapBundle, emitters []threatEmitter, lx, lz, tx, tz float64, spawnAf model.AirfieldSite, myTeam int) [2]float64 {
	// 180 deg away from target or toward nearest friendly AF, whichever is safer
	af := pickNearestFriendlyAF(bundle, myTeam, lx, lz, spawnAf)
	brgOut := math.Atan2(lx-tx, lz-tz)
	candX := lx + 28.0*math.Sin(brgOut)
	candZ := lz + 28.0*math.Cos(brgOut)
	candX, candZ = clampToMap(bundle, candX, candZ, 4.0)
	dShorad, _ := minEmitterDist(emitters, 2, candX, candZ)
	dAf, _ := minEmitterDist(emitters, 2, af.XKm, af.ZKm)
	if math.Hypot(af.XKm-lx, af.ZKm-lz) < 40.0 && dAf > dShorad {
		return [2]float64{af.XKm, af.ZKm}
	}
	return [2]float64{candX, candZ}
}

// --- 1. EWR Snipe ---

func (e *Engine) planEwrSnipe(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.AewRadar
	bestScore := -1e9
	for i := range bundle.AEWs {
		aew := &bundle.AEWs[i]
		if aew.Team != enemyTeam || killed[aew.Key] || killed[aew.ID] {
			continue
		}
		if req.TargetKey != "" {
			if aew.Key == req.TargetKey || aew.ID == req.TargetKey {
				target = aew
				break
			}
			continue
		}
		minSh, _ := minEmitterDist(emitters, 2, aew.XKm, aew.ZKm)
		minLR, _ := minEmitterDist(emitters, 1, aew.XKm, aew.ZKm)
		closeCnt := 0
		for _, em := range emitters {
			if em.catBit == 2 && math.Hypot(aew.XKm-em.xKm, aew.ZKm-em.zKm) < 12.0 {
				closeCnt++
			}
		}
		sc := minSh*10.0 + minLR*3.0 - float64(closeCnt)*100.0
		if sc > bestScore {
			bestScore = sc
			target = aew
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy EWR radar found on %s", bundle.MapID)
	}

	te := target.ElevM
	if tg != nil {
		if eVal := tg.GetElevationAt(target.XKm, target.ZKm); eVal > te {
			te = eVal
		}
	}
	launchAltM := math.Max(cruiseAltM, 2600.0)
	minR, maxR, stepR := 24.0, 64.0, 4.0
	wepSpd := 310.0
	if !tac.isGenericLegacy {
		launchAltM = tac.launchAltM
		if tac.minR > 0 && tac.maxR >= tac.minR {
			minR = tac.minR
			maxR = tac.maxR
			stepR = math.Max(1.0, math.Min(4.0, (maxR-minR)/6.0))
		}
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}
	if req.CruiseAltM > 2600.0 {
		launchAltM = req.CruiseAltM
	}

	type candBox struct {
		x, z      float64
		r         float64
		score     float64
		mShorad   int
		lrExposed int
		lrMasked  int
		minSh     float64
	}
	var best candBox
	best.score = 1e12
	found := false

	margin := 3.5
	lo := bundle.MinKm + margin
	hi := bundle.MinKm + bundle.SpanKm - margin
	idealR := math.Min(math.Max(36.0, minR), maxR)

	for r := minR; r <= maxR+0.05; r += stepR {
		for deg := 0.0; deg < 360.0; deg += 5.0 {
			rad := deg * math.Pi / 180.0
			lx := target.XKm + r*math.Sin(rad)
			lz := target.ZKm + r*math.Cos(rad)
			if lx < lo || lx > hi || lz < lo || lz > hi {
				continue
			}
			minSh, _ := minEmitterDist(emitters, 2, lx, lz)
			if minSh < 12.8 && minR >= 12.0 {
				continue
			}
			if !tg.HasLOS(lx, lz, launchAltM, target.XKm, target.ZKm, te+5.0) {
				continue
			}

			mSh := countMissileShoradCrossings(tg, emitters, lx, lz, launchAltM, target.XKm, target.ZKm, te+5.0)
			lrExp := 0
			lrMask := 0
			for _, em := range emitters {
				if em.catBit != 1 {
					continue
				}
				if math.Hypot(lx-em.xKm, lz-em.zKm) <= em.rangeKm {
					if tg.HasLOS(em.xKm, em.zKm, em.hM, lx, lz, launchAltM) {
						lrExp++
					} else {
						lrMask++
					}
				}
			}

			// Strongly reward 0 SHORAD crossings and terrain-masked flanking positions
			score := float64(mSh)*500.0 + float64(lrExp)*90.0 - float64(lrMask)*40.0 + math.Abs(r-idealR)*1.2 - math.Min(minSh, 28.0)*2.5
			if mSh == 0 {
				score -= 2000.0
			}
			// Mild preference for closer ingress and non-opposite-corner flank
			dIng := math.Hypot(lx-spawnAf.XKm, lz-spawnAf.ZKm)
			ang := angleDiffDeg(bearingDeg(target.XKm, target.ZKm, lx, lz), bearingDeg(target.XKm, target.ZKm, spawnAf.XKm, spawnAf.ZKm))
			backPen := 0.0
			if ang > 125.0 {
				backPen = 0.5 * enemyBacklinePenalty(spawnAf, target.XKm, target.ZKm, lx, lz)
			}
			score += dIng*0.35 + backPen

			if !found || score < best.score {
				found = true
				best = candBox{
					x: lx, z: lz, r: r, score: score,
					mShorad: mSh, lrExposed: lrExp, lrMasked: lrMask, minSh: minSh,
				}
			}
		}
	}

	// Fallback if all positions had no direct LOS at launchAltM: climb to 4500m (or max alt for short weapons)
	if !found {
		launchAltM = math.Max(launchAltM, 4500.0)
		if minR < 10.0 {
			launchAltM = math.Max(cruiseAltM, 1200.0)
		}
		for r := minR; r <= maxR+0.05; r += math.Max(stepR, 2.0) {
			for deg := 0.0; deg < 360.0; deg += 10.0 {
				rad := deg * math.Pi / 180.0
				lx := target.XKm + r*math.Sin(rad)
				lz := target.ZKm + r*math.Cos(rad)
				if lx < lo || lx > hi || lz < lo || lz > hi {
					continue
				}
				minSh, _ := minEmitterDist(emitters, 2, lx, lz)
				if minSh < 12.2 && minR >= 12.0 {
					continue
				}
				mSh := countMissileShoradCrossings(tg, emitters, lx, lz, launchAltM, target.XKm, target.ZKm, te+5.0)
				score := float64(mSh)*500.0 + math.Abs(r-idealR)
				if !found || score < best.score {
					found = true
					best = candBox{x: lx, z: lz, r: r, score: score, mShorad: mSh, minSh: minSh}
				}
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("no valid launch corridor found for %s", target.Label)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, best.x, best.z)

	egressTarget := buildEgressPoint(bundle, emitters, best.x, best.z, target.XKm, target.ZKm, spawnAf, myTeam)
	egressPts := tf.findPath(best.x, best.z, egressTarget[0], egressTarget[1])

	wepName := "AGM/glide snipe"
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepName = shortExampleStr(tac.weapon)
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}
	launchNote := fmt.Sprintf("Release %s at %.0f km (%d SHORAD crossings, %d ridge-masked LR-SAMs)", wepName, best.r, best.mShorad, best.lrMasked)
	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, launchAltM, cruiseAltM, egressPts, launchNote)

	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, best.x, best.z)
	fireBrg := bearingDeg(best.x, best.z, target.XKm, target.ZKm)
	tofSec := math.Round((best.r * 1000.0 / wepSpd) * 10.0) / 10.0

	targetGridStr := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	launchGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)

	return &model.RoutePlan{
		ID:            fmt.Sprintf("ewr_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       model.MissionEwrSnipe,
		Title:         fmt.Sprintf("%sEWR Snipe: %s (%s)", craftPrefix, target.Label, targetGridStr),
		Summary:       fmt.Sprintf("Low-level A* flank at %.0f km/h to %s (%s), popup to %.0fm and fire %s on %05.1f deg (%.1f km standoff, %d SHORAD crossings).", speedKmh, launchGridStr, bestFlankCardinal(target.XKm, target.ZKm, best.x, best.z), launchAltM, wepName, fireBrg, best.r, best.mShorad),
		SpawnAf:       spawnAf,
		TargetLabel:   target.Label,
		TargetGrid:    targetGridStr,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(best.x*100.0) / 100.0,
		LaunchZKm:     math.Round(best.z*100.0) / 100.0,
		LaunchGrid:    launchGridStr,
		LaunchBearing: fireBrg,
		StandoffKm:    math.Round(best.r*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       launchAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Depart %s at <=%.0f m MSL (%.0f km/h) using terrain-masked A* corridor.", spawnAf.Label, cruiseAltM, speedKmh),
			fmt.Sprintf("Flank outside 12 km SHORAD bubbles to %s (%.1f km %s of target).", launchGridStr, best.r, bestFlankCardinal(target.XKm, target.ZKm, best.x, best.z)),
			fmt.Sprintf("Popup to %.0f m, slew/acquire %s (%s), fire %s on bearing %05.1f deg (TOF ~%.0fs).", launchAltM, target.Label, targetGridStr, wepName, fireBrg, tofSec),
			"Immediately break cold back down to deck level and egress along terrain mask.",
		},
	}, nil
}

func bestFlankCardinal(tx, tz, lx, lz float64) string {
	b := bearingDeg(tx, tz, lx, lz)
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	idx := int(math.Round(b/45.0)) % 8
	return dirs[idx]
}

// --- 2. SEAD (Single-Site / Universal SEAD) ---

func (e *Engine) planSeadJSOW(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.SamSite
	bestDist := math.MaxFloat64
	for i := range bundle.SAMs {
		sam := &bundle.SAMs[i]
		if sam.Team != enemyTeam || killed[sam.Key] || killed[sam.ID] {
			continue
		}
		if req.TargetKey != "" {
			if sam.Key == req.TargetKey || sam.ID == req.TargetKey {
				target = sam
				break
			}
			continue
		}
		d := math.Hypot(sam.XKm-spawnAf.XKm, sam.ZKm-spawnAf.ZKm)
		if d < bestDist {
			bestDist = d
			target = sam
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy SAM site found on %s", bundle.MapID)
	}

	minR, maxR, launchAltM, wepSpd := 22.0, 30.0, cruiseAltM, 260.0
	if !tac.isGenericLegacy {
		if tac.minR > 0 && tac.maxR >= tac.minR {
			minR, maxR = tac.minR, tac.maxR
		}
		launchAltM = tac.launchAltM
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}

	lx, lz, standoff, found := findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, minR, maxR, launchAltM)
	if !found {
		lx, lz, standoff, found = findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, math.Max(3.5, minR*0.65), maxR+8.0, launchAltM)
	}
	if !found {
		return nil, fmt.Errorf("no safe %.0f-%.0f km release box for %s", minR, maxR, target.Label)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, lx, lz)
	egressTarget := buildEgressPoint(bundle, emitters, lx, lz, target.XKm, target.ZKm, spawnAf, myTeam)
	egressPts := tf.findPath(lx, lz, egressTarget[0], egressTarget[1])

	launchNote := "Ripple 10x AGM-154/GBU-39 across SAM SPIs, then 180 deg break"
	title := fmt.Sprintf("SEAD 10x JSOW: %s (%s)", target.Label, fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad))
	summary := ""
	steps := []string(nil)

	if !tac.isGenericLegacy {
		wepName := shortExampleStr(tac.weapon)
		cnt := 4
		if tac.weapon != nil && tac.weapon.MaxCount > 0 {
			cnt = tac.weapon.MaxCount
		}
		craftPrefix := ""
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
		tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
		lGridTmp, lKpTmp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
		lGridTmpStr := fmt.Sprintf("%s-KP%d", lGridTmp, lKpTmp)
		brgTmp := bearingDeg(lx, lz, target.XKm, target.ZKm)
		launchNote = fmt.Sprintf("%s (%s) at %.1f km, then break cold", tac.launchVerb, wepName, standoff)
		title = fmt.Sprintf("%sSEAD Strike: %s (%s)", craftPrefix, target.Label, tGrid)
		summary = fmt.Sprintf("%s at %.0f m / %.0f km/h from %s (%.1f km, brg %05.1f°) against %s (%s · %s).", wepName, launchAltM, speedKmh, lGridTmpStr, standoff, brgTmp, target.Label, tGrid, target.CoverDesc)
		steps = []string{
			fmt.Sprintf("Ingress via A* corridor at %.0f m / %.0f km/h to IP %s.", cruiseAltM, speedKmh, lGridTmpStr),
			fmt.Sprintf("At %.1f km (bearing %05.1f°), %s (%dx %s): prioritize Tracker FCS + Search Radar, then launchers & %s cover.", standoff, brgTmp, tac.launchVerb, cnt, wepName, target.CoverDesc),
			"Execute immediate cold turn away from battery before enemy SAM reaction.",
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, launchAltM, cruiseAltM, egressPts, launchNote)
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
	tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(lx, lz, target.XKm, target.ZKm)
	tofSec := math.Round((standoff * 1000.0 / wepSpd) * 10.0) / 10.0
	if summary == "" {
		summary = fmt.Sprintf("High-speed JSOW release from %s (%.1f km, brg %05.1f deg) saturating %s (%s) + %s cover.", lGridStr, standoff, brg, target.Label, tGrid, target.CoverDesc)
	}
	if len(steps) == 0 {
		steps = []string{
			fmt.Sprintf("Ingress via A* corridor at %.0f m / %.0f km/h to release box %s.", cruiseAltM, speedKmh, lGridStr),
			fmt.Sprintf("At %.1f km standoff (bearing %05.1f deg), ripple 10x JSOW SPIs: 4x Launchers, 1x FCS, 1x Search Radar, 2+2x SHORAD cover (%s).", standoff, brg, target.CoverDesc),
			"Execute immediate 180 deg cold turn away from battery before missile impact.",
		}
	}

	return &model.RoutePlan{
		ID:            fmt.Sprintf("jsow_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         title,
		Summary:       summary,
		SpawnAf:       spawnAf,
		TargetLabel:   target.Label,
		TargetGrid:    tGrid,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(lx*100.0) / 100.0,
		LaunchZKm:     math.Round(lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       launchAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps:         steps,
	}, nil
}

// --- 3. SEAD Multi-Site ---

func (e *Engine) planSead2Site(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	enemySams := make([]model.SamSite, 0, 8)
	for _, sam := range bundle.SAMs {
		if sam.Team == enemyTeam && !killed[sam.Key] && !killed[sam.ID] {
			enemySams = append(enemySams, sam)
		}
	}
	if len(enemySams) < 2 {
		return nil, fmt.Errorf("fewer than 2 alive enemy SAMs on %s", bundle.MapID)
	}

	type cand2Site struct {
		a, b      model.SamSite
		lx, lz    float64
		standoff  float64
		coneDeg   float64
		pairDist  float64
		score     float64
	}
	var best cand2Site
	found := false

	lo := bundle.MinKm + 3.5
	hi := bundle.MinKm + bundle.SpanKm - 3.5

	minR, maxR, wepSpd := 35.0, 42.0, 260.0
	if !tac.isGenericLegacy && tac.minR > 0 && tac.maxR >= tac.minR {
		minR = math.Max(26.0, tac.minR)
		maxR = math.Max(minR+4.0, math.Min(46.0, tac.maxR))
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}

	for i := 0; i < len(enemySams); i++ {
		for j := i + 1; j < len(enemySams); j++ {
			a, b := enemySams[i], enemySams[j]
			if req.TargetKey != "" && req.SecondaryKey != "" {
				match := (a.Key == req.TargetKey && b.Key == req.SecondaryKey) || (b.Key == req.TargetKey && a.Key == req.SecondaryKey)
				if !match {
					continue
				}
			} else if req.TargetKey != "" {
				if a.Key != req.TargetKey && b.Key != req.TargetKey {
					continue
				}
			}

			pairDist := math.Hypot(a.XKm-b.XKm, a.ZKm-b.ZKm)
			if pairDist > 30.0 {
				continue
			}

			mx := 0.5 * (a.XKm + b.XKm)
			mz := 0.5 * (a.ZKm + b.ZKm)

			for r := minR; r <= maxR+0.05; r += 2.0 {
				for deg := 0.0; deg < 360.0; deg += 10.0 {
					rad := deg * math.Pi / 180.0
					lx := mx + r*math.Sin(rad)
					lz := mz + r*math.Cos(rad)
					if lx < lo || lx > hi || lz < lo || lz > hi {
						continue
					}
					dA := math.Hypot(a.XKm-lx, a.ZKm-lz)
					dB := math.Hypot(b.XKm-lx, b.ZKm-lz)
					if dA > 54.0 || dB > 54.0 || dA < 20.0 || dB < 20.0 {
						continue
					}
					brgA := bearingDeg(lx, lz, a.XKm, a.ZKm)
					brgB := bearingDeg(lx, lz, b.XKm, b.ZKm)
					cone := angleDiffDeg(brgA, brgB)
					if cone >= 25.0 {
						continue
					}
					minSh, _ := minEmitterDist(emitters, 2, lx, lz)
					if minSh < 12.5 {
						continue
					}
					lrExp := 0
					for _, em := range emitters {
						if em.catBit == 1 && math.Hypot(lx-em.xKm, lz-em.zKm) <= em.rangeKm && tg.HasLOS(em.xKm, em.zKm, em.hM, lx, lz, cruiseAltM) {
							lrExp++
						}
					}
					score := float64(lrExp)*40.0 + pairDist*1.5 + cone*0.8 + math.Hypot(lx-spawnAf.XKm, lz-spawnAf.ZKm)*1.1 + enemyBacklinePenalty(spawnAf, mx, mz, lx, lz) - math.Min(minSh, 25.0)
					if !found || score < best.score {
						found = true
						best = cand2Site{a: a, b: b, lx: lx, lz: lz, standoff: r, coneDeg: cone, pairDist: pairDist, score: score}
					}
				}
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("no valid 2-site 5+5 JSOW pair (<=30 km, <25 deg cone) found on %s", bundle.MapID)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, best.lx, best.lz)
	mx := 0.5 * (best.a.XKm + best.b.XKm)
	mz := 0.5 * (best.a.ZKm + best.b.ZKm)
	egressTarget := buildEgressPoint(bundle, emitters, best.lx, best.lz, mx, mz, spawnAf, myTeam)
	egressPts := tf.findPath(best.lx, best.lz, egressTarget[0], egressTarget[1])

	wepDesc := "5+5 JSOW"
	perSite := 5
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepDesc = shortExampleStr(tac.weapon)
		if tac.weapon != nil && tac.weapon.MaxCount > 0 {
			perSite = maxInt(1, tac.weapon.MaxCount/2)
		}
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, cruiseAltM, cruiseAltM, egressPts, fmt.Sprintf("%d+%d %s ripple across %s & %s (%.1f deg cone)", perSite, perSite, wepDesc, best.a.Label, best.b.Label, best.coneDeg))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, best.lx, best.lz)
	tGrid := fmt.Sprintf("%s-KP%d", best.a.Grid, best.a.Keypad)
	pGrid := fmt.Sprintf("%s-KP%d", best.b.Grid, best.b.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(best.lx, best.lz, mx, mz)
	tofSec := math.Round((best.standoff * 1000.0 / wepSpd) * 10.0) / 10.0

	return &model.RoutePlan{
		ID:            fmt.Sprintf("sead2_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sMulti-Site %d+%d: %s + %s", craftPrefix, perSite, perSite, best.a.Label, best.b.Label),
		Summary:       fmt.Sprintf("Dual-site %s (%d+%d) release from %s (%.1f km out, %.1f deg cone, %.1f km site spacing) striking %s (%s) & %s (%s).", wepDesc, perSite, perSite, lGridStr, best.standoff, best.coneDeg, best.pairDist, best.a.Label, tGrid, best.b.Label, pGrid),
		SpawnAf:       spawnAf,
		TargetLabel:   best.a.Label,
		TargetGrid:    tGrid,
		TargetXKm:     best.a.XKm,
		TargetZKm:     best.a.ZKm,
		PartnerLabel:  best.b.Label,
		PartnerXKm:    best.b.XKm,
		PartnerZKm:    best.b.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(best.lx*100.0) / 100.0,
		LaunchZKm:     math.Round(best.lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(best.standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       cruiseAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Climb to %.0f m / %.0f km/h along A* corridor to %s.", cruiseAltM, speedKmh, lGridStr),
			fmt.Sprintf("Align %.1f deg cone covering %s (%s) and %s (%s) at %.1f km standoff.", best.coneDeg, best.a.Label, tGrid, best.b.Label, pGrid, best.standoff),
			fmt.Sprintf("Drop %dx %s on Site A (prioritize FCS + Search Radar + cover) + %dx on Site B in one pass.", perSite, wepDesc, perSite),
			"Break 180 deg cold immediately before enemy LR-SAM counter-fire reaches WEZ.",
		},
	}, nil
}

// --- 4. SEAD ARM Standoff ---

func (e *Engine) planSeadARM(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.SamSite
	bestDist := math.MaxFloat64
	for i := range bundle.SAMs {
		sam := &bundle.SAMs[i]
		if sam.Team != enemyTeam || killed[sam.Key] || killed[sam.ID] {
			continue
		}
		if req.TargetKey != "" {
			if sam.Key == req.TargetKey || sam.ID == req.TargetKey {
				target = sam
				break
			}
			continue
		}
		d := math.Hypot(sam.XKm-spawnAf.XKm, sam.ZKm-spawnAf.ZKm)
		if d < bestDist {
			bestDist = d
			target = sam
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy SAM site found on %s", bundle.MapID)
	}

	minR, maxR, wepSpd := 38.0, 45.0, 680.0
	if !tac.isGenericLegacy && tac.minR > 0 && tac.maxR >= tac.minR {
		minR, maxR = tac.minR, tac.maxR
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}
	lx, lz, standoff, found := findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, minR, maxR, cruiseAltM)
	if !found {
		lx, lz, standoff, found = findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, math.Max(14.0, minR*0.65), maxR+8.0, cruiseAltM)
	}
	if !found {
		return nil, fmt.Errorf("no valid %.0f-%.0f km ARM launch box for %s", minR, maxR, target.Label)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, lx, lz)
	egressTarget := buildEgressPoint(bundle, emitters, lx, lz, target.XKm, target.ZKm, spawnAf, myTeam)
	egressPts := tf.findPath(lx, lz, egressTarget[0], egressTarget[1])

	wepDesc := "LD-10 / AGM-88G"
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepDesc = shortExampleStr(tac.weapon)
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, cruiseAltM, cruiseAltM, egressPts, fmt.Sprintf("ARM loft (%s) at %.0f km/h", wepDesc, speedKmh))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
	tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(lx, lz, target.XKm, target.ZKm)
	tofSec := math.Round((standoff * 1000.0 / wepSpd) * 10.0) / 10.0

	return &model.RoutePlan{
		ID:            fmt.Sprintf("arm_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sSEAD ARM: %s (%s)", craftPrefix, target.Label, tGrid),
		Summary:       fmt.Sprintf("Standoff %s ARM loft from %s (%.1f km, %.0f m / %.0f km/h, brg %05.1f deg) against %s (%s).", wepDesc, lGridStr, standoff, cruiseAltM, speedKmh, brg, target.Label, tGrid),
		SpawnAf:       spawnAf,
		TargetLabel:   target.Label,
		TargetGrid:    tGrid,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(lx*100.0) / 100.0,
		LaunchZKm:     math.Round(lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       cruiseAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Accelerate to %.0f km/h at %.0f m climbing along A* ingress.", speedKmh, cruiseAltM),
			fmt.Sprintf("At %s (%.1f km), loft 2-4x %s toward %s radar emitter.", lGridStr, standoff, wepDesc, target.Label),
			"Immediately crank 60 deg + descend to defeat enemy LR-SAM terminal guidance.",
		},
	}, nil
}

// --- 5. Tactical Nuke / CCRP Toss ---

func (e *Engine) planB61Nuke(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.BaseTarget
	bestScore := -1e9
	for i := range bundle.Bases {
		b := &bundle.Bases[i]
		if b.Team != enemyTeam || killed[b.Key] || killed[b.ID] {
			continue
		}
		if req.TargetKey != "" {
			if b.Key == req.TargetKey || b.ID == req.TargetKey {
				target = b
				break
			}
			continue
		}
		if b.Kind != "Assembly Area" && b.Kind != "Fuel Depot" && b.Kind != "Ammo Depot" {
			continue
		}
		// Count neighboring enemy bases within 8 km (cluster value)
		cluster := 0
		for j := range bundle.Bases {
			ob := &bundle.Bases[j]
			if ob.Team == enemyTeam && !killed[ob.Key] && math.Hypot(b.XKm-ob.XKm, b.ZKm-ob.ZKm) <= 8.0 {
				cluster++
			}
		}
		minSh, _ := minEmitterDist(emitters, 2, b.XKm, b.ZKm)
		sc := float64(cluster)*20.0 + minSh*2.0 - math.Hypot(b.XKm-spawnAf.XKm, b.ZKm-spawnAf.ZKm)*0.2
		if sc > bestScore {
			bestScore = sc
			target = b
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy base cluster found on %s", bundle.MapID)
	}

	minR, maxR, wepSpd := 10.5, 12.0, 320.0
	if !tac.isGenericLegacy && tac.minR > 0 && tac.maxR >= tac.minR {
		minR, maxR = tac.minR, tac.maxR
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}

	lx, lz, standoff, found := findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, minR, maxR, cruiseAltM)
	if !found {
		return nil, fmt.Errorf("no %.1f-%.1f km CCRP toss point for %s", minR, maxR, target.Label)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, lx, lz)
	fwdAf := pickNearestFriendlyAF(bundle, myTeam, lx, lz, spawnAf)
	egressPts := tf.findPath(lx, lz, fwdAf.XKm, fwdAf.ZKm)

	wepDesc := "B61 Toss"
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepDesc = shortExampleStr(tac.weapon)
		if wepDesc == "" {
			wepDesc = "CCRP Toss Bomb"
		}
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, cruiseAltM+120, cruiseAltM, egressPts, fmt.Sprintf("%.0f km/h CCRP %s toss (25-30 deg pull-up, release & split-S)", speedKmh, wepDesc))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
	tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(lx, lz, target.XKm, target.ZKm)
	tofSec := math.Round((standoff * 1000.0 / wepSpd) * 10.0) / 10.0

	return &model.RoutePlan{
		ID:            fmt.Sprintf("nuke_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sToss-Bomb / Nuke: %s (%s)", craftPrefix, target.Label, tGrid),
		Summary:       fmt.Sprintf("Nap-of-the-earth (<%.0f m MSL, %.0f km/h) A* corridor to %s (%.1f km CCRP toss on %s), then straight low-alt RTB to %s.", cruiseAltM+20, speedKmh, lGridStr, standoff, target.Label, fwdAf.Label),
		SpawnAf:       spawnAf,
		TargetLabel:   target.Label,
		TargetGrid:    tGrid,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(lx*100.0) / 100.0,
		LaunchZKm:     math.Round(lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       cruiseAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Fly NOE at %.0f m / %.0f km/h via terrain-masked A* waypoints avoiding 12 km SHORAD.", cruiseAltM, speedKmh),
			fmt.Sprintf("At %s (%.1f km from %s), execute 25-30 deg CCRP %s toss release on bearing %05.1f deg.", lGridStr, standoff, target.Label, wepDesc, brg),
			fmt.Sprintf("Split-S immediately back to deck and sprint RTB to %s (%s).", fwdAf.Label, fwdAf.Grid),
		},
	}, nil
}

// --- 6. Naval Strike ---

func (e *Engine) planNavalStrike(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.ShipUnit
	bestScore := -1e9
	for i := range bundle.Ships {
		sh := &bundle.Ships[i]
		if sh.Team != enemyTeam || killed[sh.Key] {
			continue
		}
		if req.TargetKey != "" {
			if sh.Key == req.TargetKey {
				target = sh
				break
			}
			continue
		}
		prio := 10.0
		switch sh.Role {
		case "Destroyer":
			prio = 100.0
		case "Carrier":
			prio = 85.0
		case "Cruiser":
			prio = 90.0
		case "Frigate":
			prio = 50.0
		}
		if !tac.isGenericLegacy && tac.suitability == "high_risk" && sh.Role == "Frigate" {
			prio = 115.0 // prefer outer Frigate when lacking AShMs/long standoff
		}
		sc := prio - math.Hypot(sh.XKm-spawnAf.XKm, sh.ZKm-spawnAf.ZKm)*0.3
		if sc > bestScore {
			bestScore = sc
			target = sh
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy naval vessel on %s", bundle.MapID)
	}

	minR, maxR, launchAltM, wepSpd := 25.0, 35.0, cruiseAltM, 300.0
	if !tac.isGenericLegacy {
		if tac.minR > 0 && tac.maxR >= tac.minR {
			minR, maxR = tac.minR, tac.maxR
		}
		launchAltM = tac.launchAltM
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}

	lx, lz, standoff, found := findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, minR, maxR, launchAltM)
	if !found {
		return nil, fmt.Errorf("no sea-skimming %.0f-%.0f km approach corridor for %s", minR, maxR, target.Name)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, true)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, lx, lz)
	egressTarget := buildEgressPoint(bundle, emitters, lx, lz, target.XKm, target.ZKm, spawnAf, myTeam)
	egressPts := tf.findPath(lx, lz, egressTarget[0], egressTarget[1])

	wepDesc := "YJ-91AS / Kh-31AD / AGM-84D"
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepDesc = shortExampleStr(tac.weapon)
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, launchAltM, cruiseAltM, egressPts, fmt.Sprintf("Maritime strike salvo (%s)", wepDesc))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
	tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(lx, lz, target.XKm, target.ZKm)
	tofSec := math.Round((standoff * 1000.0 / wepSpd) * 10.0) / 10.0

	return &model.RoutePlan{
		ID:            fmt.Sprintf("naval_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sNaval Strike: %s (%s)", craftPrefix, target.Name, tGrid),
		Summary:       fmt.Sprintf("Sea-skimming (%.0f m / %.0f km/h) approach to %s (%.1f km standoff, brg %05.1f deg) targeting %s (%s) with %s.", cruiseAltM, speedKmh, lGridStr, standoff, brg, target.Name, tGrid, wepDesc),
		SpawnAf:       spawnAf,
		TargetLabel:   target.Name,
		TargetGrid:    tGrid,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(lx*100.0) / 100.0,
		LaunchZKm:     math.Round(lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       launchAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Drop to %.0f m over water at %.0f km/h along sea-skimming corridor toward %s.", cruiseAltM, speedKmh, lGridStr),
			fmt.Sprintf("Salvo %s at %.1f km on bearing %05.1f deg to saturate CIWS/VLS.", wepDesc, standoff, brg),
			"Break 90-150 deg away at wave-top height to stay below ship radar horizon.",
		},
	}, nil
}

// --- 7. Deep Interdiction ---

func (e *Engine) planInterdiction(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	var target *model.BaseTarget
	bestScore := -1e9
	for i := range bundle.Bases {
		b := &bundle.Bases[i]
		if b.Team != enemyTeam || killed[b.Key] || killed[b.ID] {
			continue
		}
		if req.TargetKey != "" {
			if b.Key == req.TargetKey || b.ID == req.TargetKey {
				target = b
				break
			}
			continue
		}
		prio := 20.0
		switch b.Kind {
		case "Fuel Depot", "Ammo Depot":
			prio = 45.0
		case "Assembly Area":
			prio = 40.0
		case "TBM":
			prio = 35.0
		}
		minSh, _ := minEmitterDist(emitters, 2, b.XKm, b.ZKm)
		sc := prio + minSh - math.Hypot(b.XKm-spawnAf.XKm, b.ZKm-spawnAf.ZKm)*0.25
		if sc > bestScore {
			bestScore = sc
			target = b
		}
	}
	if target == nil {
		return nil, fmt.Errorf("no alive enemy interdiction target on %s", bundle.MapID)
	}

	minR, maxR, launchAltM, wepSpd := 16.0, 26.0, cruiseAltM+600, 280.0
	if !tac.isGenericLegacy {
		if tac.minR > 0 && tac.maxR >= tac.minR {
			minR, maxR = tac.minR, tac.maxR
		}
		launchAltM = tac.launchAltM
		if tac.weaponSpeedMs > 0 {
			wepSpd = tac.weaponSpeedMs
		}
	}

	lx, lz, standoff, found := findBestStandoffBox(bundle, tg, emitters, spawnAf, target.XKm, target.ZKm, minR, maxR, launchAltM)
	if !found {
		return nil, fmt.Errorf("no valid interdiction release point for %s", target.Label)
	}

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, lx, lz)
	egressTarget := buildEgressPoint(bundle, emitters, lx, lz, target.XKm, target.ZKm, spawnAf, myTeam)
	egressPts := tf.findPath(lx, lz, egressTarget[0], egressTarget[1])

	wepDesc := "Guided PGM/AGM strike"
	craftPrefix := ""
	if !tac.isGenericLegacy {
		wepDesc = shortExampleStr(tac.weapon)
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
	}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, launchAltM, cruiseAltM, egressPts, fmt.Sprintf("%s on logistics node / depot", wepDesc))
	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, lx, lz)
	tGrid := fmt.Sprintf("%s-KP%d", target.Grid, target.Keypad)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)
	brg := bearingDeg(lx, lz, target.XKm, target.ZKm)
	tofSec := math.Round((standoff * 1000.0 / wepSpd) * 10.0) / 10.0

	return &model.RoutePlan{
		ID:            fmt.Sprintf("int_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%sInterdiction: %s (%s)", craftPrefix, target.Label, tGrid),
		Summary:       fmt.Sprintf("Terrain-masked strike at %.0f m / %.0f km/h to %s (%.1f km, brg %05.1f deg) targeting %s (%s) with %s.", cruiseAltM, speedKmh, lGridStr, standoff, brg, target.Label, tGrid, wepDesc),
		SpawnAf:       spawnAf,
		TargetLabel:   target.Label,
		TargetGrid:    tGrid,
		TargetXKm:     target.XKm,
		TargetZKm:     target.ZKm,
		Waypoints:     wps,
		LaunchXKm:     math.Round(lx*100.0) / 100.0,
		LaunchZKm:     math.Round(lz*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: brg,
		StandoffKm:    math.Round(standoff*10.0) / 10.0,
		TotalDistKm:   totalDist,
		MissileTOFS:   tofSec,
		RecAltM:       launchAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Follow A* valley corridor at %.0f m / %.0f km/h to IP near %s.", cruiseAltM, speedKmh, lGridStr),
			fmt.Sprintf("Release %s at %.1f km onto %s (%s) and sweep nearby convoy lane.", wepDesc, standoff, target.Label, tGrid),
			"Egress low back toward friendly SAM umbrella.",
		},
	}, nil
}

// --- 8. CAP Cover ---

func (e *Engine) planCapCover(bundle *model.NEMapBundle, tg *TerrainGrid, spawnAf model.AirfieldSite, myTeam, enemyTeam int, emitters []threatEmitter, killed map[string]bool, cruiseAltM, speedKmh float64, tac resolvedTactic, req model.PlanRequest) (*model.RoutePlan, error) {
	// Centroid of friendly frontline SAMs vs enemy main AF
	var fX, fZ float64
	fCnt := 0
	for _, sam := range bundle.SAMs {
		if sam.Team == myTeam && !killed[sam.Key] {
			fX += sam.XKm
			fZ += sam.ZKm
			fCnt++
		}
	}
	if fCnt > 0 {
		fX /= float64(fCnt)
		fZ /= float64(fCnt)
	} else {
		fX, fZ = spawnAf.XKm, spawnAf.ZKm
	}

	var eAfX, eAfZ float64
	for _, af := range bundle.Airfields {
		if af.Team == enemyTeam && !af.IsCarrier {
			eAfX, eAfZ = af.XKm, af.ZKm
			if strings.Contains(af.ID, "main") {
				break
			}
		}
	}

	// Search a station around friendly frontline biased toward enemy AF, outside all enemy SAM WEZs
	bestX, bestZ := fX, fZ
	bestScore := 1e12
	lo := bundle.MinKm + 6.0
	hi := bundle.MinKm + bundle.SpanKm - 6.0

	for r := 0.0; r <= 30.0; r += 5.0 {
		for deg := 0.0; deg < 360.0; deg += 15.0 {
			rad := deg * math.Pi / 180.0
			cx := fX + r*math.Sin(rad)
			cz := fZ + r*math.Cos(rad)
			if cx < lo || cx > hi || cz < lo || cz > hi {
				continue
			}
			minSam, _ := minEmitterDist(emitters, 0, cx, cz)
			if minSam < 38.0 {
				continue
			}
			dEnemy := math.Hypot(cx-eAfX, cz-eAfZ)
			dFront := math.Hypot(cx-fX, cz-fZ)
			sc := dFront*0.8 + dEnemy*0.35 - math.Min(minSam, 55.0)*1.2
			if sc < bestScore {
				bestScore = sc
				bestX, bestZ = cx, cz
			}
		}
	}

	// 25 km perpendicular racetrack legs
	brgToEnemy := math.Atan2(eAfX-bestX, eAfZ-bestZ)
	perp := brgToEnemy + math.Pi/2.0
	p1x, p1z := clampToMap(bundle, bestX+12.5*math.Sin(perp), bestZ+12.5*math.Cos(perp), 4.0)
	p2x, p2z := clampToMap(bundle, bestX-12.5*math.Sin(perp), bestZ-12.5*math.Cos(perp), 4.0)

	tf := buildThreatField(bundle, tg, emitters, cruiseAltM, false)
	ingressPts := tf.findPath(spawnAf.XKm, spawnAf.ZKm, p1x, p1z)
	patrolPts := [][2]float64{{p2x, p2z}, {p1x, p1z}, {spawnAf.XKm, spawnAf.ZKm}}

	wps, totalDist := buildWaypoints(bundle, tg, emitters, spawnAf, ingressPts, cruiseAltM, cruiseAltM, patrolPts, "Establish 25 km CAP racetrack outside enemy LR-SAM WEZ")
	for i := range wps {
		if wps[i].Phase == "egress" {
			wps[i].Phase = "patrol"
			wps[i].Name = fmt.Sprintf("CAP Leg %d", i)
		}
	}

	audit := e.AuditRoute(bundle.MapID, req.Mirror, enemyTeam, cruiseAltM, ptsFromWaypoints(wps), req.KilledIDs)
	lGrid, lKp := CoordsToGrid(bundle.MinKm, bundle.SpanKm, bestX, bestZ)
	lGridStr := fmt.Sprintf("%s-KP%d", lGrid, lKp)

	craftPrefix := ""
	engageLine := "Launch ARH BVR missiles at Mach 1.2+ on inbound strikers/bombers, crank 55 deg, never cross into enemy SAM WEZ."
	capMode := "BVR CAP"
	if !tac.isGenericLegacy {
		wepDesc := shortExampleStr(tac.weapon)
		if tac.ac != nil {
			craftPrefix = tac.ac.ShortName + " · "
		}
		switch tac.loadoutKind {
		case "aam_arh":
			capMode = "Fox-3 BVR CAP"
			engageLine = fmt.Sprintf("Loft %s at %.0f km/h against inbound strikers, crank 55 deg, keep outside enemy LR-SAM WEZ.", wepDesc, speedKmh)
		case "aam_sarh":
			capMode = "Fox-1 PD CAP"
			engageLine = fmt.Sprintf("Use PD radar lock + %s from mid-alt ridge cover against head-on bandits; crank and notch immediately after splash.", wepDesc)
		default:
			capMode = "WVR / Ambush CAP"
			engageLine = fmt.Sprintf("Patrol low under ridge horizon at %.0f m / %.0f km/h; ambush distracted strikers with %s & guns inside 5 km.", cruiseAltM, speedKmh, wepDesc)
		}
	}

	return &model.RoutePlan{
		ID:            fmt.Sprintf("cap_%s_t%d_%d", bundle.MapID, myTeam, time.Now().Unix()%10000),
		MapID:         bundle.MapID,
		Mirror:        req.Mirror,
		MyTeam:        myTeam,
		Mission:       req.Mission,
		Title:         fmt.Sprintf("%s%s: %s (25 km Racetrack)", craftPrefix, capMode, lGridStr),
		Summary:       fmt.Sprintf("25 km %s racetrack centered at %s at %.0f m MSL / %.0f km/h, outside enemy SAM WEZ covering friendly frontline.", capMode, lGridStr, cruiseAltM, speedKmh),
		SpawnAf:       spawnAf,
		TargetLabel:   "Enemy Bomber / Strike Lane",
		TargetGrid:    lGridStr,
		TargetXKm:     eAfX,
		TargetZKm:     eAfZ,
		Waypoints:     wps,
		LaunchXKm:     math.Round(bestX*100.0) / 100.0,
		LaunchZKm:     math.Round(bestZ*100.0) / 100.0,
		LaunchGrid:    lGridStr,
		LaunchBearing: bearingDeg(bestX, bestZ, eAfX, eAfZ),
		StandoffKm:    25.0,
		TotalDistKm:   totalDist,
		RecAltM:       cruiseAltM,
		RecSpeedKmh:   speedKmh,
		Audit:         audit,
		Steps: []string{
			fmt.Sprintf("Climb to %.0f m (%.0f km/h) en route to CAP Anchor %s.", cruiseAltM, speedKmh, lGridStr),
			fmt.Sprintf("Orbit 25 km racetrack perpendicular to bearing %05.1f deg, scanning enemy air approaches.", bearingDeg(bestX, bestZ, eAfX, eAfZ)),
			engageLine,
		},
	}, nil
}

func findBestStandoffBox(bundle *model.NEMapBundle, tg *TerrainGrid, emitters []threatEmitter, spawnAf model.AirfieldSite, tx, tz, minR, maxR, altM float64) (float64, float64, float64, bool) {
	lo := bundle.MinKm + 3.0
	hi := bundle.MinKm + bundle.SpanKm - 3.0
	bestX, bestZ, bestR := 0.0, 0.0, 0.0
	bestScore := 1e12
	found := false

	stepR := math.Max(1.0, (maxR-minR)/4.0)
	for r := minR; r <= maxR+0.01; r += stepR {
		for deg := 0.0; deg < 360.0; deg += 10.0 {
			rad := deg * math.Pi / 180.0
			lx := tx + r*math.Sin(rad)
			lz := tz + r*math.Cos(rad)
			if lx < lo || lx > hi || lz < lo || lz > hi {
				continue
			}
			minSh, _ := minEmitterDist(emitters, 2, lx, lz)
			shPen := 0.0
			if minSh < 12.2 {
				shPen = 500.0 + (12.2-minSh)*50.0
			}
			lrExp := 0
			for _, em := range emitters {
				if em.catBit == 1 && math.Hypot(lx-em.xKm, lz-em.zKm) <= em.rangeKm && tg.HasLOS(em.xKm, em.zKm, em.hM, lx, lz, altM) {
					lrExp++
				}
			}
			dIng := math.Hypot(lx-spawnAf.XKm, lz-spawnAf.ZKm)
			sc := shPen + float64(lrExp)*35.0 + dIng*0.9 + enemyBacklinePenalty(spawnAf, tx, tz, lx, lz) - math.Min(minSh, 22.0)
			if !found || sc < bestScore {
				found = true
				bestScore = sc
				bestX, bestZ, bestR = lx, lz, r
			}
		}
	}
	return bestX, bestZ, bestR, found
}

// --- CustomLayer Conversion ---

// PlanToCustomLayer converts a RoutePlan into crisp UI map shapes (ingress, strike, egress polylines, rings, markers).
func PlanToCustomLayer(plan *model.RoutePlan) *model.CustomLayer {
	if plan == nil {
		return nil
	}
	shapes := make([]model.MapShape, 0, len(plan.Waypoints)+8)

	var ingressPts [][2]float64
	var egressPts [][2]float64
	inEgress := false

	for _, wp := range plan.Waypoints {
		pt := [2]float64{wp.XKm, wp.ZKm}
		if !inEgress {
			ingressPts = append(ingressPts, pt)
			if wp.Phase == "launch" {
				inEgress = true
				egressPts = append(egressPts, pt)
			}
		} else {
			egressPts = append(egressPts, pt)
		}
	}

	if len(ingressPts) >= 2 {
		shapes = append(shapes, model.MapShape{
			ID:        plan.ID + "_ingress",
			Kind:      "polyline",
			Label:     "Ingress Corridor",
			Color:     "#38bdf8",
			LineWidth: 3.0,
			Arrows:    true,
			Points:    ingressPts,
			Tooltip:   fmt.Sprintf("Ingress to %s (%.0f m)", plan.LaunchGrid, plan.RecAltM),
		})
	}

	// Strike vector from launch box to target (and partner for 2-site)
	shapes = append(shapes, model.MapShape{
		ID:        plan.ID + "_strike",
		Kind:      "polyline",
		Label:     "Weapon Vector",
		Color:     "#f59e0b",
		LineWidth: 2.5,
		Dashed:    true,
		Arrows:    true,
		Points:    [][2]float64{{plan.LaunchXKm, plan.LaunchZKm}, {plan.TargetXKm, plan.TargetZKm}},
		Tooltip:   fmt.Sprintf("Ordnance TOF ~%.0fs | Brg %05.1f deg | %.1f km", plan.MissileTOFS, plan.LaunchBearing, plan.StandoffKm),
	})
	if plan.PartnerLabel != "" {
		shapes = append(shapes, model.MapShape{
			ID:        plan.ID + "_strike_partner",
			Kind:      "polyline",
			Label:     "Partner Vector",
			Color:     "#fb923c",
			LineWidth: 2.5,
			Dashed:    true,
			Arrows:    true,
			Points:    [][2]float64{{plan.LaunchXKm, plan.LaunchZKm}, {plan.PartnerXKm, plan.PartnerZKm}},
			Tooltip:   fmt.Sprintf("5+5 Partner: %s", plan.PartnerLabel),
		})
		shapes = append(shapes, model.MapShape{
			ID:       plan.ID + "_partner_marker",
			Kind:     "marker",
			Label:    plan.PartnerLabel,
			Color:    "#fb923c",
			XKm:      plan.PartnerXKm,
			ZKm:      plan.PartnerZKm,
			Icon:     "target",
			Tooltip:  fmt.Sprintf("Secondary Target: %s", plan.PartnerLabel),
		})
	}

	if len(egressPts) >= 2 {
		shapes = append(shapes, model.MapShape{
			ID:        plan.ID + "_egress",
			Kind:      "polyline",
			Label:     "Egress / RTB",
			Color:     "#10b981",
			LineWidth: 2.5,
			Dashed:    true,
			Arrows:    true,
			Points:    egressPts,
			Tooltip:   "Cold turn & RTB corridor",
		})
	}

	shapes = append(shapes,
		model.MapShape{
			ID:        plan.ID + "_launch_ring",
			Kind:      "circle",
			Label:     "Launch Box",
			Color:     "#38bdf8",
			FillColor: "rgba(56,189,248,0.12)",
			LineWidth: 1.8,
			XKm:       plan.LaunchXKm,
			ZKm:       plan.LaunchZKm,
			RadiusKm:  2.5,
		},
		model.MapShape{
			ID:        plan.ID + "_target_ring",
			Kind:      "circle",
			Label:     plan.TargetLabel,
			Color:     "#ef4444",
			FillColor: "rgba(239,68,68,0.14)",
			LineWidth: 2.0,
			XKm:       plan.TargetXKm,
			ZKm:       plan.TargetZKm,
			RadiusKm:  1.8,
		},
		model.MapShape{
			ID:      plan.ID + "_target_marker",
			Kind:    "marker",
			Label:   plan.TargetLabel,
			Color:   "#ef4444",
			XKm:     plan.TargetXKm,
			ZKm:     plan.TargetZKm,
			Icon:    "target",
			Tooltip: fmt.Sprintf("%s (%s)", plan.TargetLabel, plan.TargetGrid),
		},
	)

	for _, wp := range plan.Waypoints {
		icon := "diamond"
		color := "#38bdf8"
		switch wp.Phase {
		case "takeoff":
			icon = "plane"
			color = "#22d3ee"
		case "launch":
			icon = "star"
			color = "#f59e0b"
		case "rtb", "egress":
			icon = "triangle"
			color = "#10b981"
		}
		shapes = append(shapes, model.MapShape{
			ID:      fmt.Sprintf("%s_wp_%d", plan.ID, wp.Index),
			Kind:    "marker",
			Label:   fmt.Sprintf("%d. %s", wp.Index, wp.Name),
			Color:   color,
			XKm:     wp.XKm,
			ZKm:     wp.ZKm,
			Icon:    icon,
			Tooltip: fmt.Sprintf("%s (%s) | %.0fm MSL | MinSAM %.1fkm\n%s", wp.Name, wp.Grid, wp.AltM, wp.MinSamKm, wp.Note),
		})
	}

	return &model.CustomLayer{
		ID:        "strategy_" + plan.ID,
		Name:      plan.Title,
		Visible:   true,
		Opacity:   1.0,
		ZIndex:    80,
		Author:    "strategy",
		Scope:     "tactical",
		UpdatedAt: time.Now().Unix(),
		Shapes:    shapes,
	}
}

// --- Air RB Tactical Analysis ---

// AnalyzeAirRB generates tactical ARB overlays (enemy climb corridors, furball heatmap,
// death markers, counter-route) and sidebar widgets from a decoded replay match.
func AnalyzeAirRB(match *model.DecodedMatch) ([]*model.CustomWidget, []*model.CustomLayer) {
	if match == nil {
		return nil, nil
	}
	now := time.Now().Unix()

	enemy := match.Enemy
	review := match.Review
	myTeam := review.Team
	if myTeam != 1 && myTeam != 2 {
		myTeam = 1
	}
	enemyTeam := enemy.EnemyTeam
	if enemyTeam != 1 && enemyTeam != 2 {
		enemyTeam = 3 - myTeam
	}

	// Derive spawn & climb vector from enemy tracks if Enemy fields aren't populated
	sx, sz := enemy.SpawnCenterXKm, enemy.SpawnCenterZKm
	climbDeg := enemy.ClimbBearingDeg
	if sx == 0 && sz == 0 {
		var cnt int
		var sumEx, sumEz float64
		for _, tr := range match.Tracks {
			if tr.Team == enemyTeam && len(tr.Points) > 0 {
				sx += tr.Points[0].X
				sz += tr.Points[0].Z
				endIdx := len(tr.Points) - 1
				if endIdx > 8 {
					endIdx = 8
				}
				sumEx += tr.Points[endIdx].X - tr.Points[0].X
				sumEz += tr.Points[endIdx].Z - tr.Points[0].Z
				cnt++
			}
		}
		if cnt > 0 {
			sx /= float64(cnt)
			sz /= float64(cnt)
			if sumEx != 0 || sumEz != 0 {
				climbDeg = bearingDeg(0, 0, sumEx, sumEz)
			}
		}
	}

	climbShapes := make([]model.MapShape, 0, 6)
	rad := climbDeg * math.Pi / 180.0
	cxEnd := sx + 28.0*math.Sin(rad)
	czEnd := sz + 28.0*math.Cos(rad)
	climbShapes = append(climbShapes,
		model.MapShape{
			ID:        "arb_enemy_climb_main",
			Kind:      "polyline",
			Label:     fmt.Sprintf("Enemy Climb (%05.1f deg)", climbDeg),
			Color:     "#ef4444",
			LineWidth: 3.5,
			Arrows:    true,
			Points:    [][2]float64{{sx, sz}, {cxEnd, czEnd}},
			Tooltip:   fmt.Sprintf("Avg Enemy Peak Alt: %.0f m | BVR Max: %.1f km", enemy.AvgPeakAltM, enemy.MaxBVRLethalKm),
		},
		model.MapShape{
			ID:         "arb_enemy_climb_sector",
			Kind:       "sector",
			Label:      "Enemy Climb Fan",
			Color:      "#ef4444",
			FillColor:  "rgba(239,68,68,0.12)",
			LineWidth:  1.5,
			XKm:        sx,
			ZKm:        sz,
			RadiusKm:   26.0,
			HeadingDeg: climbDeg,
			SpreadDeg:  40.0,
		},
	)

	// Counter-route flanking 45 deg wide of enemy climb axis
	counterDeg := climbDeg + 180.0 + 42.0
	cRad := counterDeg * math.Pi / 180.0
	fxStart, fzStart := sx+55.0*math.Sin((climbDeg+180.0)*math.Pi/180.0), sz+55.0*math.Cos((climbDeg+180.0)*math.Pi/180.0)
	// Use player's actual first track point if available
	for _, tr := range match.Tracks {
		if tr.PlayerID == review.PlayerID && len(tr.Points) > 0 {
			fxStart = tr.Points[0].X
			fzStart = tr.Points[0].Z
			break
		}
	}
	flankMidX := fxStart + 26.0*math.Sin(cRad)
	flankMidZ := fzStart + 26.0*math.Cos(cRad)
	interceptX := cxEnd + 8.0*math.Sin((climbDeg+90.0)*math.Pi/180.0)
	interceptZ := czEnd + 8.0*math.Cos((climbDeg+90.0)*math.Pi/180.0)

	climbShapes = append(climbShapes, model.MapShape{
		ID:        "arb_counter_route",
		Kind:      "polyline",
		Label:     "Recommended Counter-Flank",
		Color:     "#10b981",
		LineWidth: 3.0,
		Dashed:    true,
		Arrows:    true,
		Points:    [][2]float64{{fxStart, fzStart}, {flankMidX, flankMidZ}, {interceptX, interceptZ}},
		Tooltip:   "Offset flank climb outside primary enemy BVR envelope",
	})

	// Furball heatmap + death markers
	furballShapes := make([]model.MapShape, 0, len(enemy.FurballHotspots)+len(match.Kills))
	for i, hs := range enemy.FurballHotspots {
		r := hs.RadiusKm
		if r <= 0 {
			r = 6.0
		}
		furballShapes = append(furballShapes, model.MapShape{
			ID:        fmt.Sprintf("arb_hotspot_%d", i),
			Kind:      "heatmap",
			Label:     hs.Label,
			Color:     "#f59e0b",
			XKm:       hs.XKm,
			ZKm:       hs.ZKm,
			RadiusKm:  r,
			Intensity: math.Min(1.0, math.Max(0.25, hs.Intensity)),
			Tooltip:   fmt.Sprintf("%s (%d events)", hs.Label, hs.Count),
		})
	}

	for idx, k := range match.Kills {
		if k.Category != "air" || !k.HasVictimPos {
			continue
		}
		ts := k.TimeSec
		color := "#ef4444" // friendly died
		lbl := "Friendly Loss"
		icon := "alert"
		if k.VictimTeam == enemyTeam {
			color = "#38bdf8" // enemy killed
			lbl = "Enemy Kill"
			icon = "target"
		}
		furballShapes = append(furballShapes, model.MapShape{
			ID:          fmt.Sprintf("arb_kill_%d", idx),
			Kind:        "marker",
			Label:       lbl,
			Color:       color,
			XKm:         k.VictimXKm,
			ZKm:         k.VictimZKm,
			Icon:        icon,
			TimestampS:  &ts,
			JumpOnClick: true,
			Tooltip:     fmt.Sprintf("[%s] %s (%s) -> %s (%s) | %.0fm | %.1fkm", k.TimeFmt, k.KillerName, k.Weapon, k.VictimName, k.VictimModel, k.VictimAltM, k.SlantRangeKm),
		})
	}

	layers := []*model.CustomLayer{
		{
			ID:        "arb_corridors",
			Name:      "ARB Climb & Counter-Flank",
			Visible:   true,
			Opacity:   1.0,
			ZIndex:    75,
			Author:    "arb",
			Scope:     "replay",
			UpdatedAt: now,
			Shapes:    climbShapes,
		},
		{
			ID:        "arb_furball_deaths",
			Name:      "ARB Furball & Kill Map",
			Visible:   true,
			Opacity:   0.95,
			ZIndex:    76,
			Author:    "arb",
			Scope:     "replay",
			UpdatedAt: now,
			Shapes:    furballShapes,
		},
	}

	tacticsMd := strings.Builder{}
	if enemy.OpeningStrategy != "" {
		tacticsMd.WriteString("**Enemy Opening:** " + enemy.OpeningStrategy + "\n\n")
	}
	if len(enemy.CounterTactics) > 0 {
		tacticsMd.WriteString("**Counter-Tactics:**\n")
		for _, ct := range enemy.CounterTactics {
			tacticsMd.WriteString("- " + ct + "\n")
		}
	}
	if len(review.CoachingNotes) > 0 {
		tacticsMd.WriteString("\n**Coaching:**\n")
		for _, cn := range review.CoachingNotes {
			tacticsMd.WriteString("- " + cn + "\n")
		}
	}

	widgets := []*model.CustomWidget{
		{
			ID:        "arb_kpi_summary",
			Title:     "Air RB Tactical Metrics",
			Type:      "kpi_grid",
			Placement: "sidebar",
			Order:     10,
			UpdatedAt: now,
			Data: map[string]any{
				"items": []map[string]any{
					{"label": "Enemy Climb Bearing", "value": fmt.Sprintf("%05.1f deg", climbDeg)},
					{"label": "Enemy Avg Peak Alt", "value": fmt.Sprintf("%.0f m", enemy.AvgPeakAltM)},
					{"label": "Avg / Max BVR Kill", "value": fmt.Sprintf("%.1f / %.1f km", enemy.AvgBVRLethalKm, enemy.MaxBVRLethalKm)},
					{"label": "Your K / D", "value": fmt.Sprintf("%d / %d", review.AirKills, review.Deaths)},
				},
			},
		},
		{
			ID:        "arb_tactics_brief",
			Title:     "Air RB Counter-Brief",
			Type:      "markdown",
			Placement: "sidebar",
			Order:     20,
			UpdatedAt: now,
			Data: map[string]any{
				"markdown": tacticsMd.String(),
			},
		},
	}

	sort.Slice(widgets, func(i, j int) bool { return widgets[i].Order < widgets[j].Order })
	return widgets, layers
}
