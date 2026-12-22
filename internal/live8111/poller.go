package live8111

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

const DefaultBaseURL = "http://127.0.0.1:8111"

const (
	pollOfflineInterval = 4 * time.Second
	pollMenuInterval    = 1 * time.Second
	pollMatchInterval   = 250 * time.Millisecond
	httpTimeout         = 500 * time.Millisecond
)

// Poller polls War Thunder's read-only localhost:8111 HTTP telemetry API.
type Poller struct {
	baseURL     string
	client      *http.Client
	MapCacheDir string     // Optional directory where live /map.img maps are cached for Replay Studio
	Matcher     MapMatcher // Optional exact NE bundle + mirror + team fingerprinter

	mu                sync.RWMutex
	latest            model.LiveState
	capturedKeys      map[string]bool
	matchBoundsKey    string
	lastEvtID         int
	lastDmgID         int
	hudBootstrapped   bool
	lastMatchCraft    string
	lastMatchTeamHint int
	confirmedMatch    *DetectedMatch
	liveWTStreak      int
	lastValidMinX     float64
	lastValidMaxX     float64
	lastValidMinZ     float64
	lastValidMaxZ     float64
	lastValidSpanX    float64
	blips             friendlyBlipTracker
	enemyBlips        enemyGroundBlipTracker
	hotSams           map[string]model.LiveHotSam
	samDamage         map[string]*samDamageRec
	sysKills          map[string]*sysKillRec
	liveDeaths        []model.LiveSamDeath
	hudFeed           []model.LiveHudEvent
}

// NewPoller creates a Poller targeting baseURL (defaults to DefaultBaseURL when empty).
func NewPoller(baseURL string) *Poller {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Poller{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: httpTimeout,
		},
		capturedKeys: map[string]bool{},
		hotSams:      map[string]model.LiveHotSam{},
		samDamage:    map[string]*samDamageRec{},
		sysKills:     map[string]*sysKillRec{},
	}
}

func (p *Poller) resetMatchTrackersLocked() {
	p.matchBoundsKey = ""
	p.lastEvtID = 0
	p.lastDmgID = 0
	p.hudBootstrapped = false
	p.lastMatchCraft = ""
	p.lastMatchTeamHint = 0
	p.confirmedMatch = nil
	p.liveWTStreak = 0
	p.lastValidMinX = 0
	p.lastValidMaxX = 0
	p.lastValidMinZ = 0
	p.lastValidMaxZ = 0
	p.lastValidSpanX = 0
	p.blips.reset()
	p.enemyBlips.reset()
	p.hotSams = map[string]model.LiveHotSam{}
	p.samDamage = map[string]*samDamageRec{}
	p.sysKills = map[string]*sysKillRec{}
	p.liveDeaths = nil
	p.hudFeed = nil
}

// Snapshot returns the most recently polled LiveState safely across goroutines.
func (p *Poller) Snapshot() model.LiveState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.latest
}

// Start runs the adaptive polling loop until ctx is cancelled.
// Polls every 4s when offline, 1s in menu, and 250ms while a valid match map is active.
func (p *Poller) Start(ctx context.Context, onUpdate func(model.LiveState)) {
	for {
		st := p.PollOnce(ctx)
		if onUpdate != nil {
			onUpdate(st)
		}

		wait := pollOfflineInterval
		if st.InMatch {
			wait = pollMatchInterval
		} else if st.Connected {
			wait = pollMenuInterval
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

type wtMapInfo struct {
	Valid    bool      `json:"valid"`
	MapMin   []float64 `json:"map_min"`
	MapMax   []float64 `json:"map_max"`
	GridZero []float64 `json:"grid_zero"`
}

type wtMapObj struct {
	Type  string  `json:"type"`
	Color string  `json:"color"`
	Icon  string  `json:"icon"`
	Blink int     `json:"blink"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Dx    float64 `json:"dx"`
	Dy    float64 `json:"dy"`
	Sx    float64 `json:"sx"`
	Sy    float64 `json:"sy"`
	Ex    float64 `json:"ex"`
	Ey    float64 `json:"ey"`
}

// PollOnce queries /map_info.json and, when in a valid match, /map_obj.json,
// /state, /indicators, and /hudmsg. Errors are swallowed silently so offline polling
// produces zero stderr noise.
func (p *Poller) PollOnce(ctx context.Context) model.LiveState {
	now := time.Now()
	nowMs := now.UnixMilli()
	var mapInfo wtMapInfo
	if err := p.getJSON(ctx, "/map_info.json", &mapInfo); err != nil {
		st := model.LiveState{
			Connected: false,
			InMatch:   false,
			UpdatedAt: nowMs,
		}
		p.mu.Lock()
		p.resetMatchTrackersLocked()
		p.latest = st
		p.mu.Unlock()
		return st
	}

	hasValidMapInfo := mapInfo.Valid && len(mapInfo.MapMin) >= 2 && len(mapInfo.MapMax) >= 2
	st := model.LiveState{
		Connected: true,
		InMatch:   hasValidMapInfo,
		UpdatedAt: nowMs,
	}

	p.mu.RLock()
	reqEvtID := p.lastEvtID
	reqDmgID := p.lastDmgID
	p.mu.RUnlock()

	var (
		wg       sync.WaitGroup
		rawObjs  []wtMapObj
		stateMap map[string]any
		indMap   map[string]any
		hudResp  wtHudMsgResp
		hudOK    bool
	)

	// In War Thunder 2.63+, /map_info.json can return {"valid": false} mid-match while
	// /map_obj.json, /state, and /indicators are still actively streaming live telemetry.
	// Always query the 4 endpoints when mapInfo is valid OR when a Matcher is configured.
	if hasValidMapInfo || p.Matcher != nil {
		wg.Add(4)
		go func() {
			defer wg.Done()
			_ = p.getJSON(ctx, "/map_obj.json", &rawObjs)
		}()
		go func() {
			defer wg.Done()
			_ = p.getJSON(ctx, "/state", &stateMap)
		}()
		go func() {
			defer wg.Done()
			_ = p.getJSON(ctx, "/indicators", &indMap)
		}()
		go func() {
			defer wg.Done()
			path := fmt.Sprintf("/hudmsg?lastEvt=%d&lastDmg=%d", reqEvtID, reqDmgID)
			if err := p.getJSON(ctx, path, &hudResp); err == nil {
				hudOK = true
			}
		}()
		wg.Wait()
	}

	craftNow := ""
	if indMap != nil {
		craftNow = readString(indMap, "type")
	}

	var minX, minZ, maxX, maxZ, spanX, spanZ float64
	if hasValidMapInfo {
		minX, minZ = mapInfo.MapMin[0], mapInfo.MapMin[1]
		maxX, maxZ = mapInfo.MapMax[0], mapInfo.MapMax[1]
		spanX = maxX - minX
		spanZ = maxZ - minZ
		p.mu.Lock()
		p.lastValidMinX = minX
		p.lastValidMaxX = maxX
		p.lastValidMinZ = minZ
		p.lastValidMaxZ = maxZ
		p.lastValidSpanX = spanX
		p.mu.Unlock()
	} else if p.Matcher != nil && len(rawObjs) > 0 {
		// Recover exact bounds from normalized (0..1) NE bundle matching!
		normObjs := make([]model.LiveObj, 0, len(rawObjs))
		for _, ro := range rawObjs {
			nx, ny := ro.X, ro.Y
			hasSeg := ro.Sx != 0 || ro.Ex != 0 || ro.Sy != 0 || ro.Ey != 0
			if nx == 0 && ny == 0 && hasSeg {
				nx = (ro.Sx + ro.Ex) / 2.0
				ny = (ro.Sy + ro.Ey) / 2.0
			}
			side := ClassifyLiveSide(ro.Color, ro.Icon)
			cat := ClassifyLiveCategory(ro.Type, ro.Icon)
			normObjs = append(normObjs, model.LiveObj{
				Type:     ro.Type,
				Color:    ro.Color,
				Icon:     ro.Icon,
				Category: cat,
				Side:     side,
				X:        nx,
				Y:        ny,
			})
		}

		p.mu.RLock()
		hint := p.lastMatchTeamHint
		prevMatch := p.confirmedMatch
		cachedSpan := p.lastValidSpanX
		cachedMinX, cachedMaxX, cachedMinZ, cachedMaxZ := p.lastValidMinX, p.lastValidMaxX, p.lastValidMinZ, p.lastValidMaxZ
		p.mu.RUnlock()
		if craftNow != "" {
			if h := InferTeamFromCraft(craftNow); h != 0 {
				hint = h
			}
		}

		var recoveredBundle *model.NEMapBundle
		if hm, ok := p.Matcher.(HintAwareMatcher); ok {
			det := hm.MatchLiveWithHint(0, 0, 0, normObjs, hint)
			if det.Mode == "nuclear_escalation" {
				recoveredBundle = hm.GetBundle(det.MapID, det.Mirror)
				cp := det
				p.mu.Lock()
				p.confirmedMatch = &cp
				p.liveWTStreak = 0
				p.mu.Unlock()
			} else if prevMatch != nil {
				recoveredBundle = hm.GetBundle(prevMatch.MapID, prevMatch.Mirror)
			}
		}

		if recoveredBundle != nil {
			minX = recoveredBundle.MinKm * 1000.0
			minZ = recoveredBundle.MinKm * 1000.0
			maxX = (recoveredBundle.MinKm + recoveredBundle.SpanKm) * 1000.0
			maxZ = (recoveredBundle.MinKm + recoveredBundle.SpanKm) * 1000.0
			spanX = maxX - minX
			spanZ = maxZ - minZ
			st.InMatch = true
		} else if cachedSpan > 0 && len(rawObjs) >= 4 {
			minX, maxX, minZ, maxZ = cachedMinX, cachedMaxX, cachedMinZ, cachedMaxZ
			spanX = maxX - minX
			spanZ = maxZ - minZ
			st.InMatch = true
		} else if len(rawObjs) >= 4 && indMap != nil && readBool(indMap, "valid") {
			// Active non-NE match where map_info.json failed to report bounds
			minX, maxX, minZ, maxZ = -65536.0, 65536.0, -65536.0, 65536.0
			spanX = maxX - minX
			spanZ = maxZ - minZ
			st.InMatch = true
		}
	}

	if !st.InMatch {
		p.mu.Lock()
		p.resetMatchTrackersLocked()
		p.latest = st
		p.mu.Unlock()
		return st
	}

	boundsKey := fmt.Sprintf("%.0f:%.0f:%.0f:%.0f", minX, maxX, minZ, maxZ)

	p.mu.Lock()
	if p.matchBoundsKey != "" && p.matchBoundsKey != boundsKey {
		p.resetMatchTrackersLocked()
	}
	p.matchBoundsKey = boundsKey
	p.mu.Unlock()

	st.MapMinKm = round3(minX / 1000.0)
	st.MapMaxKm = round3(maxX / 1000.0)
	st.MapSpanKm = round3(spanX / 1000.0)
	if p.Matcher == nil {
		st.DetectedID = detectMapID(minX, maxX, minZ, maxZ)
	}

	if stateMap != nil {
		st.AltM = round1(readFloat(stateMap, "H, m"))
		st.IASKmh = round1(readFloat(stateMap, "IAS, km/h"))
		st.TASKmh = round1(readFloat(stateMap, "TAS, km/h"))
		st.Mach = round3(readFloat(stateMap, "M"))
		st.ClimbMs = round1(readFloat(stateMap, "Vy, m/s"))
		fuel := readFloat(stateMap, "Mfuel, kg")
		if fuel == 0 {
			fuel = readFloat(stateMap, "Mfuel0, kg")
		}
		st.FuelKg = round1(fuel)
	}

	if indMap != nil {
		hdg := readFloat(indMap, "compass")
		if hdg == 0 {
			hdg = readFloat(indMap, "compass1")
		}
		st.HeadingDeg = round1(hdg)
		if st.Mach == 0 {
			st.Mach = round3(readFloat(indMap, "mach"))
		}
	}

	p.mu.Lock()
	if craftNow != "" {
		p.lastMatchCraft = craftNow
		if hint := InferTeamFromCraft(craftNow); hint != 0 {
			p.lastMatchTeamHint = hint
		}
	}
	st.PlayerCraft = p.lastMatchCraft
	teamHint := p.lastMatchTeamHint
	p.mu.Unlock()

	var (
		spiFound     bool
		spiXKm       float64
		spiZKm       float64
		activeBundle *model.NEMapBundle
	)

	if len(rawObjs) > 0 && spanX > 0 && spanZ > 0 {
		objs := make([]model.LiveObj, 0, len(rawObjs))
		enemyCounts := map[string]int{}
		for _, ro := range rawObjs {
			nx, ny := ro.X, ro.Y
			hasSeg := ro.Sx != 0 || ro.Ex != 0 || ro.Sy != 0 || ro.Ey != 0
			if nx == 0 && ny == 0 && hasSeg {
				nx = (ro.Sx + ro.Ex) / 2.0
				ny = (ro.Sy + ro.Ey) / 2.0
			}
			exactXKm := (minX + nx*spanX) / 1000.0
			// WT normalized Y runs 0 (top/North/+Z) to 1 (bottom/South/-Z).
			exactZKm := (maxZ - ny*spanZ) / 1000.0
			xKm := round3(exactXKm)
			zKm := round3(exactZKm)

			var hdg float64
			if ro.Dx != 0 || ro.Dy != 0 {
				hdg = round1(math.Mod(math.Atan2(ro.Dx, -ro.Dy)*180.0/math.Pi+360.0, 360.0))
			}

			side := ClassifyLiveSide(ro.Color, ro.Icon)
			cat := ClassifyLiveCategory(ro.Type, ro.Icon)
			if cat == "spi" {
				side = "player"
				spiFound = true
				spiXKm = exactXKm
				spiZKm = exactZKm
			}

			lo := model.LiveObj{
				Type:       ro.Type,
				Color:      ro.Color,
				Icon:       ro.Icon,
				Blink:      ro.Blink,
				Category:   cat,
				Side:       side,
				X:          nx,
				Y:          ny,
				Dx:         ro.Dx,
				Dy:         ro.Dy,
				HeadingDeg: hdg,
				XKm:        xKm,
				ZKm:        zKm,
			}
			if hasSeg {
				lo.SxKm = round3((minX + ro.Sx*spanX) / 1000.0)
				lo.SzKm = round3((maxZ - ro.Sy*spanZ) / 1000.0)
				lo.ExKm = round3((minX + ro.Ex*spanX) / 1000.0)
				lo.EzKm = round3((maxZ - ro.Ey*spanZ) / 1000.0)
			}
			objs = append(objs, lo)

			if cat == "player" {
				st.PlayerXKm = xKm
				st.PlayerZKm = zKm
				if st.HeadingDeg == 0 && hdg != 0 {
					st.HeadingDeg = hdg
				}
			} else if cat != "spi" && side == "enemy" {
				switch cat {
				case "air_fighter", "air_attacker", "air_bomber", "air_heli":
					enemyCounts["air"]++
				case "aa":
					enemyCounts["aa"]++
				case "radar":
					enemyCounts["radar"]++
				case "warehouse_fuel", "warehouse_ammo", "warehouse_tank":
					enemyCounts["warehouse"]++
				case "stronghold":
					enemyCounts["stronghold"]++
				case "ship_warship", "ship_carrier":
					enemyCounts["ship"]++
				case "armor", "wheeled", "artillery":
					enemyCounts["armor"]++
				}
			}
		}
		st.Objects = objs
		if len(enemyCounts) > 0 {
			st.EnemyCounts = enemyCounts
		}

		// Nearest enemy bandit BRA relative to Player
		bestDist := math.MaxFloat64
		var bestBandit *model.LiveBanditBRA
		for _, o := range objs {
			if o.Side != "enemy" {
				continue
			}
			if o.Category != "air_fighter" && o.Category != "air_attacker" && o.Category != "air_bomber" && o.Category != "air_heli" {
				continue
			}
			dx := o.XKm - st.PlayerXKm
			dz := o.ZKm - st.PlayerZKm
			d := math.Hypot(dx, dz)
			if d < bestDist {
				bestDist = d
				brg := round1(math.Mod(math.Atan2(dx, dz)*180.0/math.Pi+360.0, 360.0))
				bestBandit = &model.LiveBanditBRA{
					Icon:       o.Icon,
					BearingDeg: brg,
					RangeKm:    round1(d),
					HeadingDeg: o.HeadingDeg,
					XKm:        o.XKm,
					ZKm:        o.ZKm,
				}
			}
		}
		st.NearestBandit = bestBandit

		// Exact NE Bundle + Mirror + Team Auto-Fingerprinting (with craft/hudmsg team disambiguation & stability guard)
		if p.Matcher != nil {
			var det DetectedMatch
			if hm, ok := p.Matcher.(HintAwareMatcher); ok {
				det = hm.MatchLiveWithHint(st.MapMinKm, st.MapMaxKm, st.MapSpanKm, objs, teamHint)
			} else {
				det = p.Matcher.MatchLive(st.MapMinKm, st.MapMaxKm, st.MapSpanKm, objs)
			}

			if det.Mode == "nuclear_escalation" {
				cp := det
				p.mu.Lock()
				p.confirmedMatch = &cp
				p.liveWTStreak = 0
				p.mu.Unlock()
				st.DetectedID = det.MapID
				st.DetectedMirror = det.Mirror
				st.DetectedMyTeam = det.MyTeam
				st.DetectedMapName = det.MapName
				st.DetectedMode = det.Mode
			} else {
				isNESpan := math.Abs(st.MapSpanKm-131.072) < 1.5 || math.Abs(st.MapSpanKm-262.144) < 1.5
				p.mu.Lock()
				prev := p.confirmedMatch
				if prev != nil {
					p.mu.Unlock()
					st.DetectedID = prev.MapID
					st.DetectedMirror = prev.Mirror
					st.DetectedMyTeam = prev.MyTeam
					st.DetectedMapName = prev.MapName
					st.DetectedMode = prev.Mode
				} else if isNESpan {
					p.liveWTStreak++
					emitFallback := p.liveWTStreak >= 3
					p.mu.Unlock()
					if emitFallback {
						st.DetectedID = det.MapID
						st.DetectedMirror = det.Mirror
						st.DetectedMyTeam = det.MyTeam
						st.DetectedMapName = det.MapName
						st.DetectedMode = det.Mode
					}
				} else {
					p.liveWTStreak = 0
					p.mu.Unlock()
					st.DetectedID = det.MapID
					st.DetectedMirror = det.Mirror
					st.DetectedMyTeam = det.MyTeam
					st.DetectedMapName = det.MapName
					st.DetectedMode = det.Mode
				}
			}
			if hm, ok := p.Matcher.(HintAwareMatcher); ok && st.DetectedID != "" && st.DetectedID != "live_wt" {
				activeBundle = hm.GetBundle(st.DetectedID, st.DetectedMirror)
			}
		}

		// Live SPI crosshair exact meter-offset to nearest enemy SAM pad & sub-unit radar
		if spiFound {
			st.SPI = ComputeLiveSPI(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm)
		}
	} else if p.Matcher != nil {
		// Empty /map_obj.json during loading tick or brief mid-match hiccup:
		// reuse confirmed match if we already locked one; otherwise wait cleanly (never guess city/archipelago).
		p.mu.RLock()
		prev := p.confirmedMatch
		p.mu.RUnlock()
		if prev != nil {
			st.DetectedID = prev.MapID
			st.DetectedMirror = prev.Mirror
			st.DetectedMyTeam = prev.MyTeam
			st.DetectedMapName = prev.MapName
			st.DetectedMode = prev.Mode
			if hm, ok := p.Matcher.(HintAwareMatcher); ok && st.DetectedID != "live_wt" {
				activeBundle = hm.GetBundle(st.DetectedID, st.DetectedMirror)
			}
		}
	}

	// Update friendly & enemy SAM blip trackers & ingest live /hudmsg SAM events
	p.mu.Lock()
	if len(st.Objects) > 0 {
		p.blips.Update(st.Objects, now)
		p.enemyBlips.Update(st.Objects, now)
	}
	if hudOK {
		reMatchNeeded := p.ingestHudMsgLocked(hudResp, activeBundle, &st, now)
		if reMatchNeeded && p.Matcher != nil && len(st.Objects) > 0 {
			if hm, ok := p.Matcher.(HintAwareMatcher); ok {
				det := hm.MatchLiveWithHint(st.MapMinKm, st.MapMaxKm, st.MapSpanKm, st.Objects, p.lastMatchTeamHint)
				if det.Mode == "nuclear_escalation" {
					cp := det
					p.confirmedMatch = &cp
					p.liveWTStreak = 0
				}
				st.DetectedID = det.MapID
				st.DetectedMirror = det.Mirror
				st.DetectedMyTeam = det.MyTeam
				st.DetectedMapName = det.MapName
				st.DetectedMode = det.Mode
				activeBundle = hm.GetBundle(det.MapID, det.Mirror)
				if spiFound {
					st.SPI = ComputeLiveSPI(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm)
				}
			}
		}
	}

	// Build immutable LiveSamStatus & SamSystemSummary snapshots
	enemyTeam := 0
	if st.DetectedMyTeam == 1 {
		enemyTeam = 2
	} else if st.DetectedMyTeam == 2 {
		enemyTeam = 1
	}
	if activeBundle != nil && (enemyTeam == 1 || enemyTeam == 2) {
		st.SamStatuses = buildSamStatuses(activeBundle, enemyTeam, st.Objects, p.hotSams, p.samDamage)
	}
	st.SamSystemSummary = buildSamSystemSummary(st.SamStatuses, p.sysKills)

	// Snapshot immutable copies of HotSams, LiveDeaths, HudFeed onto LiveState
	if len(p.hotSams) > 0 {
		cp := make(map[string]model.LiveHotSam, len(p.hotSams))
		for k, v := range p.hotSams {
			cp[k] = v
		}
		st.HotSams = cp
	}
	if len(p.liveDeaths) > 0 {
		cp := make([]model.LiveSamDeath, len(p.liveDeaths))
		copy(cp, p.liveDeaths)
		st.LiveDeaths = cp
	}
	if len(p.hudFeed) > 0 {
		cp := make([]model.LiveHudEvent, len(p.hudFeed))
		copy(cp, p.hudFeed)
		st.HudFeed = cp
	}
	p.mu.Unlock()

	if st.DetectedID != "" {
		st.MatchSignature = fmt.Sprintf("%s:%v:t%d:%.1f:%.1f", st.DetectedID, st.DetectedMirror, st.DetectedMyTeam, st.MapMinKm, st.MapSpanKm)
	}
	if p.MapCacheDir != "" && st.DetectedID != "" {
		captureKey := st.DetectedID
		if captureKey == "live_wt" {
			captureKey = ""
		}
		p.maybeCaptureMapImage(captureKey, minX, minZ, maxX, maxZ)
	}

	p.setLatest(st)
	return st
}

func (p *Poller) ingestHudMsgLocked(resp wtHudMsgResp, bundle *model.NEMapBundle, st *model.LiveState, now time.Time) bool {
	// Detect new-match ID reset on same map dimensions
	if len(resp.Damage) > 0 && p.lastDmgID > 0 && resp.Damage[len(resp.Damage)-1].ID < p.lastDmgID {
		savedBounds := p.matchBoundsKey
		savedCraft := p.lastMatchCraft
		savedHint := p.lastMatchTeamHint
		p.resetMatchTrackersLocked()
		p.matchBoundsKey = savedBounds
		p.lastMatchCraft = savedCraft
		p.lastMatchTeamHint = savedHint
	}

	for _, ev := range resp.Events {
		if ev.ID > p.lastEvtID {
			p.lastEvtID = ev.ID
		}
	}

	isBackfill := !p.hudBootstrapped
	p.hudBootstrapped = true

	if len(resp.Damage) == 0 {
		return false
	}

	reMatchNeeded := false
	enemyTeam := 0
	if st.DetectedMyTeam == 1 {
		enemyTeam = 2
	} else if st.DetectedMyTeam == 2 {
		enemyTeam = 1
	}

	for _, item := range resp.Damage {
		if item.ID <= p.lastDmgID {
			continue
		}
		p.lastDmgID = item.ID

		parsed, ok := ParseHudDamageLine(item.Msg)
		if !ok {
			continue
		}

		ev := model.LiveHudEvent{
			ID:        item.ID,
			TimeSec:   item.Time,
			Kind:      parsed.Kind,
			Component: parsed.Component,
			Actor:     parsed.Actor,
			Target:    parsed.Target,
			System:    parsed.Sam.Canonical,
			Msg:       item.Msg,
		}

		switch parsed.Kind {
		case "sam_kill_air":
			isEnemySam := enemyTeam == 0 || parsed.Sam.Team == 0 || parsed.Sam.Team == enemyTeam
			if isEnemySam {
				death := model.LiveSamDeath{
					ID:           item.ID,
					TimeSec:      item.Time,
					KillerSystem: parsed.Sam.Canonical,
					Victim:       parsed.Victim,
					Craft:        parsed.Craft,
					Confidence:   "low",
					Msg:          item.Msg,
				}
				if !isBackfill {
					if vx, vz, isPl, gotPos := p.blips.consumeNearestVanished(bundle, enemyTeam, parsed.Sam, now); gotPos {
						death.HasPos = true
						death.XKm = round3(vx)
						death.ZKm = round3(vz)
						death.IsPlayer = isPl

						// Self-correct team hint if player craft wasn't known yet:
						// a vanished blue (friendly) aircraft killed by a known-faction SAM reveals enemyTeam!
						if p.lastMatchTeamHint == 0 && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) {
							p.lastMatchTeamHint = 3 - parsed.Sam.Team
							enemyTeam = parsed.Sam.Team
							reMatchNeeded = true
						}

						if site, secondDist, distKm, matched := findNearestMatchingSamSite(bundle, enemyTeam, parsed.Sam, vx, vz); matched && distKm <= parsed.Sam.MaxRangeKm+18 {
							conf := "medium"
							if distKm <= parsed.Sam.MaxRangeKm+5 && (!parsed.Sam.IsLong || secondDist-distKm >= 5) {
								conf = "high"
							}
							death.SiteKey = site.Key
							death.SiteLabel = site.Label
							death.DistKm = round1(distKm)
							death.Confidence = conf
							ev.SiteKey = site.Key
							ev.SiteLabel = site.Label

							hot := p.hotSams[site.Key]
							hot.SiteKey = site.Key
							hot.SiteLabel = site.Label
							hot.System = site.System
							hot.XKm = site.XKm
							hot.ZKm = site.ZKm
							hot.Kills++
							hot.LastTimeSec = item.Time
							hot.LastVictim = parsed.Victim
							hot.Confidence = conf
							p.hotSams[site.Key] = hot

							// Live firing proves this site still has an active radar; revive if mis-marked dead.
							dmg := p.ensureSamDamageLocked(site.Key)
							radTot, _, _ := countSiteComponents(site)
							if dmg.radarsKilled >= radTot {
								dmg.radarsKilled = radTot - 1
							}
							dmg.revivedAtSec = item.Time
							dmg.lastActiveSec = item.Time
							dmg.lastEvent = item.Msg
							if conf == "high" || dmg.confidence == "" {
								dmg.confidence = conf
							}
						}
					}
				}
				p.liveDeaths = append([]model.LiveSamDeath{death}, p.liveDeaths...)
				if len(p.liveDeaths) > 30 {
					p.liveDeaths = p.liveDeaths[:30]
				}
			}

		case "sam_intercept":
			// If the player currently has SPI placed on an enemy SAM site matching this system/cover,
			// credit the live ordnance interception directly to that HOT SAM site!
			if !isBackfill && st.SPI != nil && st.SPI.TargetKey != "" && bundle != nil && (enemyTeam == 0 || parsed.Sam.Team == 0 || parsed.Sam.Team == enemyTeam) {
				for _, s := range bundle.SAMs {
					if s.Key == st.SPI.TargetKey && samSiteMatchesSpec(s, parsed.Sam) {
						ev.SiteKey = s.Key
						ev.SiteLabel = s.Label
						hot := p.hotSams[s.Key]
						hot.SiteKey = s.Key
						hot.SiteLabel = s.Label
						hot.System = s.System
						hot.XKm = s.XKm
						hot.ZKm = s.ZKm
						hot.Intercepts++
						hot.LastTimeSec = item.Time
						if hot.Confidence == "" {
							hot.Confidence = "high"
						}
						p.hotSams[s.Key] = hot
						dmg := p.ensureSamDamageLocked(s.Key)
						radTot, _, _ := countSiteComponents(s)
						if dmg.radarsKilled >= radTot {
							dmg.radarsKilled = radTot - 1
						}
						dmg.revivedAtSec = item.Time
						dmg.lastActiveSec = item.Time
						dmg.lastEvent = item.Msg
						break
					}
				}
			}

		case "sam_destroyed":
			isEnemySam := enemyTeam == 0 || parsed.Sam.Team == 0 || parsed.Sam.Team == enemyTeam
			if isEnemySam {
				sk := p.sysKills[parsed.Sam.Canonical]
				if sk == nil {
					sk = &sysKillRec{}
					p.sysKills[parsed.Sam.Canonical] = sk
				}
				switch parsed.Component {
				case "launcher":
					sk.launchersKilled++
				case "cover":
					sk.coverKilled++
				default:
					sk.radarsKilled++
				}

				if !isBackfill && bundle != nil {
					var matchedSite model.SamSite
					attrConf := ""
					foundSite := false

					// Priority 1: Vanished spotted enemy AA/radar blip near matching site
					if s, ok := p.enemyBlips.consumeNearestVanishedForSam(bundle, enemyTeam, parsed.Sam, now); ok {
						matchedSite = s
						attrConf = "high"
						foundSite = true
					}
					// Priority 2: Active player SPI within 1.5 km of matching site
					if !foundSite && st.SPI != nil && st.SPI.TargetKey != "" && st.SPI.DistM <= 1500 {
						for _, s := range bundle.SAMs {
							if s.Key == st.SPI.TargetKey && (enemyTeam == 0 || s.Team == enemyTeam) && samSiteMatchesSpec(s, parsed.Sam) {
								matchedSite = s
								attrConf = "high"
								foundSite = true
								break
							}
						}
					}
					// Priority 3: Only one alive matching enemy SAM site remaining on the map
					if !foundSite {
						var candidates []model.SamSite
						for _, s := range bundle.SAMs {
							if enemyTeam != 0 && s.Team != enemyTeam {
								continue
							}
							if !samSiteMatchesSpec(s, parsed.Sam) {
								continue
							}
							radTot, _, _ := countSiteComponents(s)
							if d := p.samDamage[s.Key]; d != nil && d.radarsKilled >= radTot {
								continue
							}
							candidates = append(candidates, s)
						}
						if len(candidates) == 1 {
							matchedSite = candidates[0]
							attrConf = "medium"
							foundSite = true
						}
					}

					if foundSite {
						ev.SiteKey = matchedSite.Key
						ev.SiteLabel = matchedSite.Label
						dmg := p.ensureSamDamageLocked(matchedSite.Key)
						switch parsed.Component {
						case "launcher":
							dmg.launchersKilled++
						case "cover":
							dmg.coverKilled++
						default:
							dmg.radarsKilled++
						}
						dmg.lastActiveSec = item.Time
						dmg.lastEvent = item.Msg
						dmg.confidence = attrConf
					}
				}
			}
		}

		p.hudFeed = append([]model.LiveHudEvent{ev}, p.hudFeed...)
		if len(p.hudFeed) > 35 {
			p.hudFeed = p.hudFeed[:35]
		}
	}
	return reMatchNeeded
}

// FetchMapImage proxies http://127.0.0.1:8111/map.img to w.
func FetchMapImage(w http.ResponseWriter) {
	NewPoller(DefaultBaseURL).FetchMapImage(w)
}

// FetchMapImage proxies <baseURL>/map.img to w with a 500ms timeout.
func (p *Poller) FetchMapImage(w http.ResponseWriter) {
	ctx, cancel := context.WithTimeout(context.Background(), httpTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/map.img", nil)
	if err != nil {
		http.Error(w, "live map unavailable", http.StatusServiceUnavailable)
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		http.Error(w, "live map offline", http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		http.Error(w, "live map not active", resp.StatusCode)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "image/png")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, resp.Body)
}

func (p *Poller) getJSON(ctx context.Context, path string, dst any) error {
	reqCtx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return http.ErrNotSupported
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func (p *Poller) maybeCaptureMapImage(detectedID string, minX, minZ, maxX, maxZ float64) {
	key := detectedID
	if key == "" {
		key = fmt.Sprintf("bounds_%d_%d_%d_%d", int(math.Round(minX/100)), int(math.Round(minZ/100)), int(math.Round(maxX/100)), int(math.Round(maxZ/100)))
	}
	p.mu.Lock()
	if p.capturedKeys == nil {
		p.capturedKeys = map[string]bool{}
	}
	if p.capturedKeys[key] {
		p.mu.Unlock()
		return
	}
	p.capturedKeys[key] = true
	p.mu.Unlock()

	pngPath := filepath.Join(p.MapCacheDir, key+".png")
	metaPath := filepath.Join(p.MapCacheDir, key+".json")
	if _, err := os.Stat(pngPath); err == nil {
		return
	}

	go func() {
		if err := os.MkdirAll(p.MapCacheDir, 0755); err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/map.img", nil)
		if err != nil {
			return
		}
		resp, err := p.client.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				_ = resp.Body.Close()
			}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
		if err != nil || len(body) < 1024 {
			return
		}
		if err := os.WriteFile(pngPath, body, 0644); err != nil {
			return
		}
		meta := map[string]any{
			"key":        key,
			"mapId":      detectedID,
			"minKm":      round3(minX / 1000.0),
			"minZKm":     round3(minZ / 1000.0),
			"maxKm":      round3(maxX / 1000.0),
			"maxZKm":     round3(maxZ / 1000.0),
			"spanKm":     round3((maxX - minX) / 1000.0),
			"capturedAt": time.Now().UnixMilli(),
		}
		if b, err := json.MarshalIndent(meta, "", "  "); err == nil {
			_ = os.WriteFile(metaPath, b, 0644)
		}
	}()
}

func (p *Poller) setLatest(st model.LiveState) {
	p.mu.Lock()
	p.latest = st
	p.mu.Unlock()
}

func detectMapID(minX, maxX, minZ, maxZ float64) string {
	spanXKm := (maxX - minX) / 1000.0
	spanZKm := (maxZ - minZ) / 1000.0
	if math.Abs(spanXKm-131.072) < 0.25 && math.Abs(spanZKm-131.072) < 0.25 {
		return "city"
	}
	if math.Abs(spanXKm-262.144) < 0.25 && math.Abs(spanZKm-262.144) < 0.25 {
		return "archipelago"
	}
	return ""
}

func readFloat(m map[string]any, key string) float64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

func (p *Poller) ensureSamDamageLocked(siteKey string) *samDamageRec {
	if p.samDamage == nil {
		p.samDamage = map[string]*samDamageRec{}
	}
	rec := p.samDamage[siteKey]
	if rec == nil {
		rec = &samDamageRec{}
		p.samDamage[siteKey] = rec
	}
	return rec
}

func readString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func readBool(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	return ok && b
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
