package live8111

import (
	"math"
	"strings"

	"github.com/wttac/wt-tac/internal/model"
)

const (
	// Strict radial bounds around a SAM pad center (cx, cz) for rotating sub-units.
	// In War Thunder 2.63.0.53+, all 10 slots of dyn_sam_site_wide_arragement lie in [55m, 160m],
	// while static SHORAD cover foundations sit at >= 238m on every Nuclear Escalation map.
	samRotMinRadiusM = 40.0
	samRotMaxRadiusM = 180.0

	// Deduplication merge distance for repeated 8111 sightings of the same stationary SAM vehicle.
	samRotObsMergeM = 4.0

	// Radial & Euclidean tolerances for slot identification and multi-blip rigid-body consensus.
	samRotSingleRadialTolM = 3.0
	samRotSingleSepMinM    = 2.2
	samRotMultiRadialTolM  = 4.0
	samRotMultiEuclidTolM  = 4.5
)

type samRotObs struct {
	oxM         float64 // East offset from pad center (meters)
	ozM         float64 // North offset from pad center (meters)
	kind        string  // "radar" | "aa"
	samples     int
	firstSeenMs int64
	lastSeenMs  int64
}

type samRotRec struct {
	siteKey   string
	siteLabel string
	obs       []samRotObs
	lock      model.SamRotationLock
}

// SamRotationObsCheckpoint persists one observed blip offset for mid-match recovery.
type SamRotationObsCheckpoint struct {
	OxM         float64 `json:"oxM"`
	OzM         float64 `json:"ozM"`
	Kind        string  `json:"kind"`
	Samples     int     `json:"samples"`
	FirstSeenMs int64   `json:"firstSeenMs"`
	LastSeenMs  int64   `json:"lastSeenMs"`
}

// SamRotationCheckpoint persists a SAM site's accumulated observations and rotation lock.
type SamRotationCheckpoint struct {
	SiteKey   string                     `json:"siteKey"`
	SiteLabel string                     `json:"siteLabel,omitempty"`
	Obs       []SamRotationObsCheckpoint `json:"obs,omitempty"`
	Lock      model.SamRotationLock      `json:"lock"`
}

type samRotationTracker struct {
	sites map[string]*samRotRec
}

func newSamRotationTracker() *samRotationTracker {
	return &samRotationTracker{
		sites: map[string]*samRotRec{},
	}
}

func (rt *samRotationTracker) reset() {
	rt.sites = map[string]*samRotRec{}
}

func normalizeDeg360(deg float64) float64 {
	d := math.Mod(deg, 360.0)
	if d < 0 {
		d += 360.0
	}
	if d >= 360.0 {
		d -= 360.0
	}
	return d
}

func round2(v float64) float64 { return math.Round(v*100.0) / 100.0 }

// RotateSubUnits returns a copy of subs with rotating SAM pad vehicles (T, S, L)
// rigidly rotated in the horizontal XZ plane by deltaDeg while keeping static
// SHORAD cover foundations (C) and other fixed units untouched.
func RotateSubUnits(subs []model.SubUnitOffset, deltaDeg float64) []model.SubUnitOffset {
	if len(subs) == 0 {
		return nil
	}
	rad := deltaDeg * math.Pi / 180.0
	c := math.Cos(rad)
	s := math.Sin(rad)
	out := make([]model.SubUnitOffset, len(subs))
	for i, sub := range subs {
		role := strings.ToUpper(strings.TrimSpace(sub.Role))
		if role == "T" || role == "S" || role == "L" {
			out[i] = model.SubUnitOffset{
				DxM:     sub.DxM*c - sub.DzM*s,
				DzM:     sub.DxM*s + sub.DzM*c,
				Role:    sub.Role,
				Name:    sub.Name,
				RangeKm: sub.RangeKm,
			}
		} else {
			out[i] = sub
		}
	}
	return out
}

func isRotatingRole(role string) bool {
	switch strings.ToUpper(strings.TrimSpace(role)) {
	case "T", "S", "L":
		return true
	}
	return false
}

func slotMatchesObsKind(role, obsKind string) bool {
	r := strings.ToUpper(strings.TrimSpace(role))
	switch obsKind {
	case "radar":
		return r == "T" || r == "S"
	case "aa":
		return r == "L"
	default:
		return r == "T" || r == "S" || r == "L"
	}
}

type tplSlot struct {
	dxM  float64
	dzM  float64
	rM   float64
	ang  float64
	role string
}

func extractRotatingSlots(site model.SamSite) []tplSlot {
	out := make([]tplSlot, 0, len(site.Subs))
	for _, sub := range site.Subs {
		if !isRotatingRole(sub.Role) {
			continue
		}
		r := math.Hypot(sub.DxM, sub.DzM)
		if r < 10.0 {
			continue
		}
		out = append(out, tplSlot{
			dxM:  sub.DxM,
			dzM:  sub.DzM,
			rM:   r,
			ang:  math.Atan2(sub.DzM, sub.DxM),
			role: strings.ToUpper(strings.TrimSpace(sub.Role)),
		})
	}
	return out
}

// solveSamRotation computes the best rigid-body XZ yaw rotation deltaDeg for a SAM pad
// given 1 or more observed enemy ground blips inside [samRotMinRadiusM, samRotMaxRadiusM].
func solveSamRotation(site model.SamSite, obs []samRotObs) (deltaDeg, errM float64, matched int, conf string, ok bool) {
	slots := extractRotatingSlots(site)
	if len(slots) == 0 || len(obs) == 0 {
		return 0, 0, 0, "", false
	}

	// Pass 1: Multi-observation rigid-body consensus (RANSAC + closed-form 2D Kabsch refinement).
	if len(obs) >= 2 {
		bestInliers := 0
		bestMeanErr := math.MaxFloat64
		bestAngle := 0.0

		for oi, o := range obs {
			ro := math.Hypot(o.oxM, o.ozM)
			angO := math.Atan2(o.ozM, o.oxM)
			for _, sl := range slots {
				if !slotMatchesObsKind(sl.role, o.kind) {
					continue
				}
				if math.Abs(ro-sl.rM) > samRotMultiRadialTolM {
					continue
				}
				candAng := angO - sl.ang
				c0, s0 := math.Cos(candAng), math.Sin(candAng)

				// Greedy unique 1-to-1 matching of all observations under candAng
				usedSlot := make([]bool, len(slots))
				type pair struct {
					oi int
					si int
				}
				pairs := make([]pair, 0, len(obs))

				// Seed with the generating pair first
				_ = oi
				for k, ob := range obs {
					bestS := -1
					bestD := samRotMultiEuclidTolM
					for si, candSlot := range slots {
						if usedSlot[si] || !slotMatchesObsKind(candSlot.role, ob.kind) {
							continue
						}
						rx := candSlot.dxM*c0 - candSlot.dzM*s0
						rz := candSlot.dxM*s0 + candSlot.dzM*c0
						d := math.Hypot(ob.oxM-rx, ob.ozM-rz)
						if d <= bestD {
							bestD = d
							bestS = si
						}
					}
					if bestS >= 0 {
						usedSlot[bestS] = true
						pairs = append(pairs, pair{oi: k, si: bestS})
					}
				}

				if len(pairs) < 2 {
					continue
				}

				// Closed-form 2D Kabsch / Procrustes optimal rotation refinement across all matched pairs
				sumSin := 0.0
				sumCos := 0.0
				for _, pr := range pairs {
					ob := obs[pr.oi]
					sl2 := slots[pr.si]
					sumSin += sl2.dxM*ob.ozM - sl2.dzM*ob.oxM
					sumCos += sl2.dxM*ob.oxM + sl2.dzM*ob.ozM
				}
				refinedAng := math.Atan2(sumSin, sumCos)
				cr, sr := math.Cos(refinedAng), math.Sin(refinedAng)

				totErr := 0.0
				validAll := true
				for _, pr := range pairs {
					ob := obs[pr.oi]
					sl2 := slots[pr.si]
					rx := sl2.dxM*cr - sl2.dzM*sr
					rz := sl2.dxM*sr + sl2.dzM*cr
					d := math.Hypot(ob.oxM-rx, ob.ozM-rz)
					if d > samRotMultiEuclidTolM {
						validAll = false
						break
					}
					totErr += d
				}
				if !validAll {
					continue
				}
				meanErr := totErr / float64(len(pairs))
				if len(pairs) > bestInliers || (len(pairs) == bestInliers && meanErr < bestMeanErr) {
					bestInliers = len(pairs)
					bestMeanErr = meanErr
					bestAngle = refinedAng
				}
			}
		}

		if bestInliers >= 2 && bestMeanErr <= 3.5 {
			deg := round1(normalizeDeg360(bestAngle * 180.0 / math.Pi))
			return deg, round2(bestMeanErr), bestInliers, "high", true
		}
	}

	// Pass 2: Single-observation unique-radius solver.
	// In 2.63.0.54, every radar slot (55.0, 68.1, 80.0, 95.0 m) is separated by >= 12 m,
	// and every launcher slot (130, 135, 142, 148, 155, 160 m) is separated by >= 5 m,
	// while localhost:8111 map_obj precision is ~0.11 m.
	bestObsErr := math.MaxFloat64
	bestObsDeg := 0.0
	bestObsConf := ""
	foundSingle := false

	for _, o := range obs {
		ro := math.Hypot(o.oxM, o.ozM)
		angO := math.Atan2(o.ozM, o.oxM)

		bestSlotIdx := -1
		bestRadialErr := math.MaxFloat64
		secondRadialErr := math.MaxFloat64

		for si, sl := range slots {
			if !slotMatchesObsKind(sl.role, o.kind) {
				continue
			}
			rErr := math.Abs(ro - sl.rM)
			if rErr < bestRadialErr {
				secondRadialErr = bestRadialErr
				bestRadialErr = rErr
				bestSlotIdx = si
			} else if rErr < secondRadialErr {
				secondRadialErr = rErr
			}
		}

		if bestSlotIdx < 0 || bestRadialErr > samRotSingleRadialTolM {
			continue
		}
		if secondRadialErr-bestRadialErr < samRotSingleSepMinM {
			continue
		}

		// Prefer radar observations over launchers when errors are comparable, or smallest radial residual.
		scoreErr := bestRadialErr
		if o.kind == "aa" {
			scoreErr += 0.25
		}
		if !foundSingle || scoreErr < bestObsErr {
			foundSingle = true
			bestObsErr = scoreErr
			bestObsDeg = round1(normalizeDeg360((angO - slots[bestSlotIdx].ang) * 180.0 / math.Pi))
			if bestRadialErr <= 1.2 {
				bestObsConf = "high"
			} else {
				bestObsConf = "medium"
			}
			errM = round2(bestRadialErr)
		}
	}

	if foundSingle {
		return bestObsDeg, errM, 1, bestObsConf, true
	}
	return 0, 0, 0, "", false
}

// Update ingests all spotted enemy SAM/Radar objects from the current 8111 tick,
// accumulates per-pad observations across the match, and solves rigid-body rotation angles.
// Returns any SAM pads that newly transitioned from unlocked to locked on this tick.
func (rt *samRotationTracker) Update(
	bundle *model.NEMapBundle,
	enemyTeam int,
	objs []model.LiveObj,
	nowMs int64,
) (newlyLocked []model.SamRotationLock, changed bool) {
	if bundle == nil || len(objs) == 0 {
		return nil, false
	}

	for _, o := range objs {
		if !isEnemySamBlip(o) || (o.XKm == 0 && o.ZKm == 0) {
			continue
		}
		kind := "aa"
		if o.Category == "radar" {
			kind = "radar"
		}

		// Find the unique enemy SAM site whose rotating pad footprint contains this blip.
		bestIdx := -1
		bestR := math.MaxFloat64
		for i := range bundle.SAMs {
			s := &bundle.SAMs[i]
			if enemyTeam != 0 && s.Team != enemyTeam {
				continue
			}
			if !s.RandomRotation {
				continue
			}
			rM := math.Hypot((o.XKm-s.XKm)*1000.0, (o.ZKm-s.ZKm)*1000.0)
			if rM >= samRotMinRadiusM && rM <= samRotMaxRadiusM && rM < bestR {
				bestR = rM
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			continue
		}

		site := bundle.SAMs[bestIdx]
		oxM := (o.XKm - site.XKm) * 1000.0
		ozM := (o.ZKm - site.ZKm) * 1000.0

		rec := rt.sites[site.Key]
		if rec == nil {
			rec = &samRotRec{
				siteKey:   site.Key,
				siteLabel: site.Label,
				lock: model.SamRotationLock{
					SiteKey:   site.Key,
					SiteLabel: site.Label,
					Source:    "unlocked",
				},
			}
			rt.sites[site.Key] = rec
		}

		// Deduplicate / running-average sightings of the same stationary unit (within 4m).
		merged := false
		for i := range rec.obs {
			if rec.obs[i].kind != kind {
				continue
			}
			if math.Hypot(rec.obs[i].oxM-oxM, rec.obs[i].ozM-ozM) <= samRotObsMergeM {
				n := float64(rec.obs[i].samples)
				if n < 1 {
					n = 1
				}
				// Running average capped at weight 25 so residual jitter averages out quickly.
				w := n
				if w > 25 {
					w = 25
				}
				rec.obs[i].oxM = (rec.obs[i].oxM*w + oxM) / (w + 1.0)
				rec.obs[i].ozM = (rec.obs[i].ozM*w + ozM) / (w + 1.0)
				rec.obs[i].samples++
				rec.obs[i].lastSeenMs = nowMs
				merged = true
				break
			}
		}
		if !merged && len(rec.obs) < 24 {
			rec.obs = append(rec.obs, samRotObs{
				oxM:         oxM,
				ozM:         ozM,
				kind:        kind,
				samples:     1,
				firstSeenMs: nowMs,
				lastSeenMs:  nowMs,
			})
			changed = true
		}

		// Solve rotation across all accumulated observations for this pad.
		deltaDeg, errM, matched, conf, ok := solveSamRotation(site, rec.obs)
		if !ok {
			continue
		}

		wasLocked := rec.lock.Locked
		prevDeg := rec.lock.DeltaDeg
		prevObs := rec.lock.MatchedObs
		prevSrc := rec.lock.Source

		// Upgrade unlocked OR manual estimate with real 8111 auto-lock, or refine existing auto-lock.
		if !wasLocked || prevSrc == "manual" || matched > prevObs || (matched == prevObs && errM <= rec.lock.ErrorM+0.25) {
			lockedAt := rec.lock.LockedAtMs
			if !wasLocked || prevSrc == "manual" {
				lockedAt = nowMs
			}
			rec.lock = model.SamRotationLock{
				SiteKey:     site.Key,
				SiteLabel:   site.Label,
				Locked:      true,
				Source:      "auto_8111",
				Confidence:  conf,
				DeltaDeg:    deltaDeg,
				ErrorM:      errM,
				MatchedObs:  matched,
				LockedAtMs:  lockedAt,
				UpdatedAtMs: nowMs,
			}
			if !wasLocked || prevSrc == "manual" {
				newlyLocked = append(newlyLocked, rec.lock)
				changed = true
			} else if math.Abs(deltaDeg-prevDeg) >= 0.2 || matched != prevObs {
				changed = true
			}
		}
	}

	return newlyLocked, changed
}

// SetManual sets or clears a manual T-Pod/visual rotation lock on a SAM site.
func (rt *samRotationTracker) SetManual(siteKey, siteLabel string, deltaDeg float64, clear bool, nowMs int64) model.SamRotationLock {
	if clear {
		delete(rt.sites, siteKey)
		return model.SamRotationLock{
			SiteKey:   siteKey,
			SiteLabel: siteLabel,
			Locked:    false,
			Source:    "unlocked",
		}
	}
	deg := round1(normalizeDeg360(deltaDeg))
	rec := rt.sites[siteKey]
	if rec == nil {
		rec = &samRotRec{
			siteKey:   siteKey,
			siteLabel: siteLabel,
		}
		rt.sites[siteKey] = rec
	} else if siteLabel != "" {
		rec.siteLabel = siteLabel
	}
	rec.lock = model.SamRotationLock{
		SiteKey:     siteKey,
		SiteLabel:   rec.siteLabel,
		Locked:      true,
		Source:      "manual",
		Confidence:  "manual",
		DeltaDeg:    deg,
		ErrorM:      0,
		MatchedObs:  len(rec.obs),
		LockedAtMs:  nowMs,
		UpdatedAtMs: nowMs,
	}
	return rec.lock
}

func (rt *samRotationTracker) Get(siteKey string) (model.SamRotationLock, bool) {
	if rt == nil {
		return model.SamRotationLock{}, false
	}
	rec := rt.sites[siteKey]
	if rec == nil || !rec.lock.Locked {
		return model.SamRotationLock{}, false
	}
	return rec.lock, true
}

func (rt *samRotationTracker) Snapshot() map[string]model.SamRotationLock {
	if rt == nil || len(rt.sites) == 0 {
		return nil
	}
	out := make(map[string]model.SamRotationLock, len(rt.sites))
	for k, rec := range rt.sites {
		if rec != nil && rec.lock.Locked {
			out[k] = rec.lock
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (rt *samRotationTracker) ExportCheckpoint() map[string]SamRotationCheckpoint {
	if rt == nil || len(rt.sites) == 0 {
		return nil
	}
	out := make(map[string]SamRotationCheckpoint, len(rt.sites))
	for k, rec := range rt.sites {
		if rec == nil {
			continue
		}
		cp := SamRotationCheckpoint{
			SiteKey:   rec.siteKey,
			SiteLabel: rec.siteLabel,
			Lock:      rec.lock,
		}
		for _, o := range rec.obs {
			cp.Obs = append(cp.Obs, SamRotationObsCheckpoint{
				OxM:         o.oxM,
				OzM:         o.ozM,
				Kind:        o.kind,
				Samples:     o.samples,
				FirstSeenMs: o.firstSeenMs,
				LastSeenMs:  o.lastSeenMs,
			})
		}
		out[k] = cp
	}
	return out
}

func (rt *samRotationTracker) RestoreCheckpoint(data map[string]SamRotationCheckpoint) {
	rt.reset()
	for k, cp := range data {
		rec := &samRotRec{
			siteKey:   cp.SiteKey,
			siteLabel: cp.SiteLabel,
			lock:      cp.Lock,
		}
		for _, o := range cp.Obs {
			rec.obs = append(rec.obs, samRotObs{
				oxM:         o.OxM,
				ozM:         o.OzM,
				kind:        o.Kind,
				samples:     o.Samples,
				firstSeenMs: o.FirstSeenMs,
				lastSeenMs:  o.LastSeenMs,
			})
		}
		rt.sites[k] = rec
	}
}
