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

	// Team hint confidence tiers (higher tier overrides lower tier; manual user flip never overwritten).
	teamHintNone         = 0
	teamHintCraft        = 1 // Soft prior from /indicators aircraft/tank model
	teamHintHudConfirmed = 2 // Ground truth proved from /hudmsg + friendly/enemy telemetry
	teamHintManual       = 3 // Explicit user click on Mirror / BLU / RED / Flip Side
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
	lastMatchTeamSrc  int
	lastMatchMapKey   string
	confirmedMatch    *DetectedMatch
	liveWTStreak      int
	lastValidMinX     float64
	lastValidMaxX     float64
	lastValidMinZ     float64
	lastValidMaxZ     float64
	lastValidSpanX    float64
	blips             friendlyBlipTracker
	enemyBlips        enemyGroundBlipTracker
	samRotations      *samRotationTracker
	spiHistory        []spiDwellRecord
	hotSams           map[string]model.LiveHotSam
	samDamage         map[string]*samDamageRec
	aewDamage         map[string]*aewDamageRec
	aewKillsTotal     int
	hudClockSec       int
	sysKills          map[string]*sysKillRec
	liveDeaths        []model.LiveSamDeath
	hudFeed           []model.LiveHudEvent

	logStore            *LogStore
	sessionID           string
	sessionStartedMs    int64
	sessionSeq          int64
	resumedSession      bool
	pendingResumeVerify bool
	restoredSavedAtMs   int64
	lastDmgMsg          string
	lastDmgTime         int
	lastEvtMsg          string
	lastEvtTime         int
	lastCheckpointAt    time.Time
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
		samRotations: newSamRotationTracker(),
		hotSams:      map[string]model.LiveHotSam{},
		samDamage:    map[string]*samDamageRec{},
		aewDamage:    map[string]*aewDamageRec{},
		sysKills:     map[string]*sysKillRec{},
	}
}

func (p *Poller) resetBattleTrackersLocked() {
	p.blips.reset()
	p.enemyBlips.reset()
	if p.samRotations == nil {
		p.samRotations = newSamRotationTracker()
	} else {
		p.samRotations.reset()
	}
	p.spiHistory = nil
	p.hotSams = map[string]model.LiveHotSam{}
	p.samDamage = map[string]*samDamageRec{}
	p.aewDamage = map[string]*aewDamageRec{}
	p.aewKillsTotal = 0
	p.hudClockSec = 0
	p.sysKills = map[string]*sysKillRec{}
	p.liveDeaths = nil
	p.hudFeed = nil
	p.hudBootstrapped = false
}

func (p *Poller) resetMatchTrackersLocked() {
	p.matchBoundsKey = ""
	p.lastEvtID = 0
	p.lastDmgID = 0
	p.lastDmgMsg = ""
	p.lastDmgTime = 0
	p.lastEvtMsg = ""
	p.lastEvtTime = 0
	p.lastMatchCraft = ""
	p.lastMatchTeamHint = 0
	p.lastMatchTeamSrc = teamHintNone
	p.lastMatchMapKey = ""
	p.confirmedMatch = nil
	p.liveWTStreak = 0
	p.lastValidMinX = 0
	p.lastValidMaxX = 0
	p.lastValidMinZ = 0
	p.lastValidMaxZ = 0
	p.lastValidSpanX = 0
	p.resetBattleTrackersLocked()
}

// LogStore returns the attached LogStore, if any.
func (p *Poller) LogStore() *LogStore {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.logStore
}

// AttachLogStore wires a rolling LogStore onto the Poller, restores any fresh
// active_match.json checkpoint (< 90m old), and replays trailing .jsonl records
// written after the checkpoint (crash recovery).
func (p *Poller) AttachLogStore(store *LogStore) {
	p.mu.Lock()
	p.logStore = store
	p.mu.Unlock()
	if store == nil {
		return
	}

	cp, err := store.LoadCheckpoint()
	if err != nil || cp == nil || cp.SessionID == "" {
		return
	}
	if cp.SavedAtMs > 0 && time.Since(time.UnixMilli(cp.SavedAtMs)) > 90*time.Minute {
		_ = store.ClearCheckpoint()
		return
	}

	p.mu.Lock()
	p.restoreCheckpointLocked(cp)
	p.pendingResumeVerify = true
	p.resumedSession = true
	p.restoredSavedAtMs = cp.SavedAtMs
	p.latest = cp.LastLiveState
	p.mu.Unlock()

	store.SetResumedFlag(true)

	// Replay any trailing raw records appended after the last checkpoint (hard-crash recovery).
	tailRecs, err := store.ReadSessionTailRecords(cp.SessionID, cp.LastSeq, 2000)
	if err == nil && len(tailRecs) > 0 {
		for _, rec := range tailRecs {
			if rec.Kind != "" && rec.Kind != "tick" {
				p.mu.Lock()
				if rec.Seq > p.sessionSeq {
					p.sessionSeq = rec.Seq
				}
				p.mu.Unlock()
				continue
			}
			p.replayRawRecord(rec)
		}
	}
}

// Close flushes a final active-match checkpoint (if currently in-match) and closes
// the open segment file handle WITHOUT marking the session ended so a restart can resume.
func (p *Poller) Close() {
	p.mu.Lock()
	store := p.logStore
	var cp *ActiveMatchCheckpoint
	if store != nil && p.sessionID != "" && !p.pendingResumeVerify {
		c := p.buildCheckpointLocked(time.Now().UnixMilli(), p.latest)
		cp = &c
	}
	p.mu.Unlock()

	if store != nil {
		if cp != nil {
			_ = store.SaveCheckpoint(*cp)
		}
		_ = store.Close()
	}
}

func (p *Poller) restoreCheckpointLocked(cp *ActiveMatchCheckpoint) {
	p.sessionID = cp.SessionID
	p.sessionStartedMs = cp.StartedAtMs
	p.sessionSeq = cp.LastSeq
	p.matchBoundsKey = cp.MatchBoundsKey
	p.lastValidMinX = cp.LastValidMinX
	p.lastValidMaxX = cp.LastValidMaxX
	p.lastValidMinZ = cp.LastValidMinZ
	p.lastValidMaxZ = cp.LastValidMaxZ
	p.lastValidSpanX = cp.LastValidSpanX
	p.lastEvtID = cp.LastEvtID
	p.lastDmgID = cp.LastDmgID
	p.lastDmgMsg = cp.LastDmgMsg
	p.lastDmgTime = cp.LastDmgTime
	p.lastEvtMsg = cp.LastEvtMsg
	p.lastEvtTime = cp.LastEvtTime
	p.hudBootstrapped = cp.HudBootstrapped
	p.hudClockSec = cp.HudClockSec
	p.lastMatchCraft = cp.LastMatchCraft
	p.lastMatchTeamHint = cp.LastMatchTeamHint
	p.lastMatchTeamSrc = cp.LastMatchTeamSrc
	p.lastMatchMapKey = cp.LastMatchMapKey
	if cp.ConfirmedMatch != nil {
		cm := *cp.ConfirmedMatch
		p.confirmedMatch = &cm
	} else {
		p.confirmedMatch = nil
	}

	p.hotSams = map[string]model.LiveHotSam{}
	for k, v := range cp.HotSams {
		p.hotSams[k] = v
	}
	p.samDamage = map[string]*samDamageRec{}
	for k, v := range cp.SamDamage {
		vc := v
		p.samDamage[k] = &samDamageRec{
			radarsKilled:       vc.RadarsKilled,
			launchersKilled:    vc.LaunchersKilled,
			coverKilled:        vc.CoverKilled,
			lastActiveSec:      vc.LastActiveSec,
			lastEvent:          vc.LastEvent,
			confidence:         vc.Confidence,
			revivedAtSec:       vc.RevivedAtSec,
			coverLastActiveSec: vc.CoverLastActiveSec,
			coverLastEvent:     vc.CoverLastEvent,
			coverKills:         vc.CoverKills,
			coverIntercepts:    vc.CoverIntercepts,
			extinctAtSec:       vc.ExtinctAtSec,
		}
	}
	p.aewDamage = map[string]*aewDamageRec{}
	for k, v := range cp.AewDamage {
		vc := v
		p.aewDamage[k] = &aewDamageRec{
			dead:          vc.Dead,
			lastActiveSec: vc.LastActiveSec,
			lastEvent:     vc.LastEvent,
			confidence:    vc.Confidence,
		}
	}
	p.aewKillsTotal = cp.AewKillsTotal
	p.sysKills = map[string]*sysKillRec{}
	for k, v := range cp.SysKills {
		vc := v
		p.sysKills[k] = &sysKillRec{
			radarsKilled:     vc.RadarsKilled,
			launchersKilled:  vc.LaunchersKilled,
			coverKilled:      vc.CoverKilled,
			lastRadarKillSec: vc.LastRadarKillSec,
		}
	}
	if len(cp.LiveDeaths) > 0 {
		p.liveDeaths = append([]model.LiveSamDeath(nil), cp.LiveDeaths...)
	} else {
		p.liveDeaths = nil
	}
	if len(cp.HudFeed) > 0 {
		p.hudFeed = append([]model.LiveHudEvent(nil), cp.HudFeed...)
	} else {
		p.hudFeed = nil
	}
	p.spiHistory = nil
	for _, r := range cp.SpiHistory {
		p.spiHistory = append(p.spiHistory, spiDwellRecord{
			targetKey:  r.TargetKey,
			targetKind: r.TargetKind,
			distKm:     r.DistKm,
			firstSeen:  time.UnixMilli(r.FirstSeenMs),
			lastSeen:   time.UnixMilli(r.LastSeenMs),
		})
	}
	p.blips.reset()
	for _, b := range cp.FriendlyActive {
		p.blips.active = append(p.blips.active, trackedFriendlyBlip{
			xKm:        b.XKm,
			zKm:        b.ZKm,
			isPlayer:   b.IsPlayer,
			missTicks:  b.MissTicks,
			lastSeenAt: time.UnixMilli(b.LastSeenMs),
		})
	}
	for _, b := range cp.FriendlyVanished {
		p.blips.vanished = append(p.blips.vanished, vanishedFriendlyBlip{
			xKm:        b.XKm,
			zKm:        b.ZKm,
			isPlayer:   b.IsPlayer,
			vanishedAt: time.UnixMilli(b.VanishedMs),
			used:       b.Used,
		})
	}
	p.enemyBlips.reset()
	for _, b := range cp.EnemyActive {
		p.enemyBlips.active = append(p.enemyBlips.active, trackedEnemyGroundBlip{
			xKm:        b.XKm,
			zKm:        b.ZKm,
			missTicks:  b.MissTicks,
			lastSeenAt: time.UnixMilli(b.LastSeenMs),
		})
	}
	for _, b := range cp.EnemyVanished {
		p.enemyBlips.vanished = append(p.enemyBlips.vanished, vanishedEnemyGroundBlip{
			xKm:        b.XKm,
			zKm:        b.ZKm,
			vanishedAt: time.UnixMilli(b.VanishedMs),
			used:       b.Used,
		})
	}
	if p.samRotations == nil {
		p.samRotations = newSamRotationTracker()
	}
	p.samRotations.RestoreCheckpoint(cp.SamRotations)
}

func (p *Poller) buildCheckpointLocked(savedAtMs int64, st model.LiveState) ActiveMatchCheckpoint {
	cp := ActiveMatchCheckpoint{
		Version:           1,
		SessionID:         p.sessionID,
		SavedAtMs:         savedAtMs,
		StartedAtMs:       p.sessionStartedMs,
		LastSeq:           p.sessionSeq,
		MatchBoundsKey:    p.matchBoundsKey,
		LastValidMinX:     p.lastValidMinX,
		LastValidMaxX:     p.lastValidMaxX,
		LastValidMinZ:     p.lastValidMinZ,
		LastValidMaxZ:     p.lastValidMaxZ,
		LastValidSpanX:    p.lastValidSpanX,
		LastEvtID:         p.lastEvtID,
		LastDmgID:         p.lastDmgID,
		LastDmgMsg:        p.lastDmgMsg,
		LastDmgTime:       p.lastDmgTime,
		LastEvtMsg:        p.lastEvtMsg,
		LastEvtTime:       p.lastEvtTime,
		HudBootstrapped:   p.hudBootstrapped,
		HudClockSec:       p.hudClockSec,
		LastMatchCraft:    p.lastMatchCraft,
		LastMatchTeamHint: p.lastMatchTeamHint,
		LastMatchTeamSrc:  p.lastMatchTeamSrc,
		LastMatchMapKey:   p.lastMatchMapKey,
		AewKillsTotal:     p.aewKillsTotal,
		LastLiveState:     st,
	}
	if p.confirmedMatch != nil {
		cm := *p.confirmedMatch
		cp.ConfirmedMatch = &cm
	}
	if len(p.hotSams) > 0 {
		cp.HotSams = make(map[string]model.LiveHotSam, len(p.hotSams))
		for k, v := range p.hotSams {
			cp.HotSams[k] = v
		}
	}
	if len(p.samDamage) > 0 {
		cp.SamDamage = make(map[string]SamDamageCheckpoint, len(p.samDamage))
		for k, v := range p.samDamage {
			if v == nil {
				continue
			}
			cp.SamDamage[k] = SamDamageCheckpoint{
				RadarsKilled:       v.radarsKilled,
				LaunchersKilled:    v.launchersKilled,
				CoverKilled:        v.coverKilled,
				LastActiveSec:      v.lastActiveSec,
				LastEvent:          v.lastEvent,
				Confidence:         v.confidence,
				RevivedAtSec:       v.revivedAtSec,
				CoverLastActiveSec: v.coverLastActiveSec,
				CoverLastEvent:     v.coverLastEvent,
				CoverKills:         v.coverKills,
				CoverIntercepts:    v.coverIntercepts,
				ExtinctAtSec:       v.extinctAtSec,
			}
		}
	}
	if len(p.aewDamage) > 0 {
		cp.AewDamage = make(map[string]AewDamageCheckpoint, len(p.aewDamage))
		for k, v := range p.aewDamage {
			if v == nil {
				continue
			}
			cp.AewDamage[k] = AewDamageCheckpoint{
				Dead:          v.dead,
				LastActiveSec: v.lastActiveSec,
				LastEvent:     v.lastEvent,
				Confidence:    v.confidence,
			}
		}
	}
	if len(p.sysKills) > 0 {
		cp.SysKills = make(map[string]SysKillCheckpoint, len(p.sysKills))
		for k, v := range p.sysKills {
			if v == nil {
				continue
			}
			cp.SysKills[k] = SysKillCheckpoint{
				RadarsKilled:     v.radarsKilled,
				LaunchersKilled:  v.launchersKilled,
				CoverKilled:      v.coverKilled,
				LastRadarKillSec: v.lastRadarKillSec,
			}
		}
	}
	if len(p.liveDeaths) > 0 {
		cp.LiveDeaths = append([]model.LiveSamDeath(nil), p.liveDeaths...)
	}
	if len(p.hudFeed) > 0 {
		cp.HudFeed = append([]model.LiveHudEvent(nil), p.hudFeed...)
	}
	for _, r := range p.spiHistory {
		cp.SpiHistory = append(cp.SpiHistory, SpiDwellCheckpoint{
			TargetKey:   r.targetKey,
			TargetKind:  r.targetKind,
			DistKm:      r.distKm,
			FirstSeenMs: r.firstSeen.UnixMilli(),
			LastSeenMs:  r.lastSeen.UnixMilli(),
		})
	}
	for _, b := range p.blips.active {
		cp.FriendlyActive = append(cp.FriendlyActive, FriendlyBlipCheckpoint{
			XKm:        b.xKm,
			ZKm:        b.zKm,
			IsPlayer:   b.isPlayer,
			MissTicks:  b.missTicks,
			LastSeenMs: b.lastSeenAt.UnixMilli(),
		})
	}
	for _, b := range p.blips.vanished {
		cp.FriendlyVanished = append(cp.FriendlyVanished, VanishedFriendlyBlipCheckpoint{
			XKm:        b.xKm,
			ZKm:        b.zKm,
			IsPlayer:   b.isPlayer,
			VanishedMs: b.vanishedAt.UnixMilli(),
			Used:       b.used,
		})
	}
	for _, b := range p.enemyBlips.active {
		cp.EnemyActive = append(cp.EnemyActive, EnemyGroundBlipCheckpoint{
			XKm:        b.xKm,
			ZKm:        b.zKm,
			MissTicks:  b.missTicks,
			LastSeenMs: b.lastSeenAt.UnixMilli(),
		})
	}
	for _, b := range p.enemyBlips.vanished {
		cp.EnemyVanished = append(cp.EnemyVanished, VanishedEnemyGroundBlipCheckpoint{
			XKm:        b.xKm,
			ZKm:        b.zKm,
			VanishedMs: b.vanishedAt.UnixMilli(),
			Used:       b.used,
		})
	}
	if p.samRotations != nil {
		cp.SamRotations = p.samRotations.ExportCheckpoint()
	}
	return cp
}

func (p *Poller) recordSpiDwellLocked(spi *model.LiveSPI, playerXKm, playerZKm float64, now time.Time) {
	// Prune records older than 240s.
	kept := p.spiHistory[:0]
	for _, rec := range p.spiHistory {
		if now.Sub(rec.lastSeen) <= 240*time.Second {
			kept = append(kept, rec)
		}
	}
	p.spiHistory = kept

	if spi == nil || spi.TargetKey == "" || spi.DistM > 1500 {
		return
	}
	distKm := math.Hypot(spi.TargetXKm-playerXKm, spi.TargetZKm-playerZKm)
	if n := len(p.spiHistory); n > 0 {
		last := &p.spiHistory[n-1]
		if last.targetKey == spi.TargetKey && now.Sub(last.lastSeen) <= 15*time.Second {
			last.lastSeen = now
			// Keep range representative of the launch dwell.
			if distKm > 0 {
				last.distKm = distKm
			}
			return
		}
	}
	p.spiHistory = append(p.spiHistory, spiDwellRecord{
		targetKey:  spi.TargetKey,
		targetKind: spi.TargetKind,
		distKm:     distKm,
		firstSeen:  now,
		lastSeen:   now,
	})
	if len(p.spiHistory) > 24 {
		p.spiHistory = p.spiHistory[len(p.spiHistory)-24:]
	}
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
			p.Close()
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

type pollRawPayload struct {
	now             time.Time
	rawMapInfo      []byte
	rawMapObj       []byte
	rawState        []byte
	rawInd          []byte
	rawHud          []byte
	reqEvtID        int
	reqDmgID        int
	mapInfo         wtMapInfo
	hasValidMapInfo bool
	rawObjs         []wtMapObj
	stateMap        map[string]any
	indMap          map[string]any
	hudResp         wtHudMsgResp
	hudOK           bool
}

// PollOnce queries /map_info.json and, when in a valid match, /map_obj.json,
// /state, /indicators, and /hudmsg. Errors are swallowed silently so offline polling
// produces zero stderr noise.
func (p *Poller) PollOnce(ctx context.Context) model.LiveState {
	now := time.Now()
	nowMs := now.UnixMilli()
	rawMapInfo, err := p.getRawJSON(ctx, "/map_info.json")
	if err != nil {
		st := model.LiveState{
			Connected: false,
			InMatch:   false,
			UpdatedAt: nowMs,
		}
		p.mu.Lock()
		store := p.logStore
		var cp *ActiveMatchCheckpoint
		needReload := false
		if store != nil {
			if p.sessionID != "" && !p.pendingResumeVerify {
				c := p.buildCheckpointLocked(nowMs, p.latest)
				cp = &c
				needReload = true
			} else if p.pendingResumeVerify {
				// Already holding restored checkpoint; preserve trackers while offline.
				p.latest = st
				p.mu.Unlock()
				return st
			}
		}
		p.resetMatchTrackersLocked()
		p.latest = st
		p.mu.Unlock()

		if store != nil {
			if cp != nil {
				_ = store.SaveCheckpoint(*cp)
			}
			_ = store.Close()
			if needReload && cp != nil {
				p.mu.Lock()
				p.restoreCheckpointLocked(cp)
				p.pendingResumeVerify = true
				p.resumedSession = true
				p.restoredSavedAtMs = cp.SavedAtMs
				p.latest = st
				p.mu.Unlock()
				store.SetResumedFlag(true)
			}
		}
		return st
	}

	var mapInfo wtMapInfo
	if json.Unmarshal(rawMapInfo, &mapInfo) != nil {
		st := model.LiveState{
			Connected: false,
			InMatch:   false,
			UpdatedAt: nowMs,
		}
		p.mu.Lock()
		if p.logStore == nil || !p.pendingResumeVerify {
			p.resetMatchTrackersLocked()
		}
		p.latest = st
		p.mu.Unlock()
		return st
	}

	hasValidMapInfo := mapInfo.Valid && len(mapInfo.MapMin) >= 2 && len(mapInfo.MapMax) >= 2

	p.mu.RLock()
	verifyingResume := p.pendingResumeVerify
	reqEvtID := p.lastEvtID
	reqDmgID := p.lastDmgID
	p.mu.RUnlock()

	if verifyingResume {
		// On resume verification tick, ALWAYS query from 0 so a brand-new match with
		// fewer events than lastDmgID is detected instead of returning empty arrays.
		reqEvtID = 0
		reqDmgID = 0
	}

	payload := pollRawPayload{
		now:             now,
		rawMapInfo:      rawMapInfo,
		reqEvtID:        reqEvtID,
		reqDmgID:        reqDmgID,
		mapInfo:         mapInfo,
		hasValidMapInfo: hasValidMapInfo,
	}

	// In War Thunder 2.63+, /map_info.json can return {"valid": false} mid-match while
	// /map_obj.json, /state, and /indicators are still actively streaming live telemetry.
	// Always query the 4 endpoints when mapInfo is valid OR when a Matcher is configured.
	if hasValidMapInfo || p.Matcher != nil {
		var wg sync.WaitGroup
		wg.Add(4)
		go func() {
			defer wg.Done()
			if b, gErr := p.getRawJSON(ctx, "/map_obj.json"); gErr == nil {
				payload.rawMapObj = b
				_ = json.Unmarshal(b, &payload.rawObjs)
			}
		}()
		go func() {
			defer wg.Done()
			if b, gErr := p.getRawJSON(ctx, "/state"); gErr == nil {
				payload.rawState = b
				_ = json.Unmarshal(b, &payload.stateMap)
			}
		}()
		go func() {
			defer wg.Done()
			if b, gErr := p.getRawJSON(ctx, "/indicators"); gErr == nil {
				payload.rawInd = b
				_ = json.Unmarshal(b, &payload.indMap)
			}
		}()
		go func() {
			defer wg.Done()
			path := fmt.Sprintf("/hudmsg?lastEvt=%d&lastDmg=%d", reqEvtID, reqDmgID)
			if b, gErr := p.getRawJSON(ctx, path); gErr == nil {
				if json.Unmarshal(b, &payload.hudResp) == nil {
					payload.hudOK = true
					payload.rawHud = b
				}
			}
		}()
		wg.Wait()
	}

	return p.processPollPayload(payload, false)
}

func (p *Poller) replayRawRecord(rec RawPollRecord) {
	ts := time.UnixMilli(rec.TsMs)
	if rec.TsMs == 0 {
		ts = time.Now()
	}
	payload := pollRawPayload{
		now:        ts,
		rawMapInfo: rec.MapInfo,
		rawMapObj:  rec.MapObj,
		rawState:   rec.State,
		rawInd:     rec.Indicators,
		rawHud:     rec.HudMsg,
		reqEvtID:   rec.ReqEvtID,
		reqDmgID:   rec.ReqDmgID,
	}
	if len(rec.MapInfo) > 0 {
		_ = json.Unmarshal(rec.MapInfo, &payload.mapInfo)
		payload.hasValidMapInfo = payload.mapInfo.Valid && len(payload.mapInfo.MapMin) >= 2 && len(payload.mapInfo.MapMax) >= 2
	}
	if len(rec.MapObj) > 0 {
		_ = json.Unmarshal(rec.MapObj, &payload.rawObjs)
	}
	if len(rec.State) > 0 {
		_ = json.Unmarshal(rec.State, &payload.stateMap)
	}
	if len(rec.Indicators) > 0 {
		_ = json.Unmarshal(rec.Indicators, &payload.indMap)
	}
	if len(rec.HudMsg) > 0 {
		if json.Unmarshal(rec.HudMsg, &payload.hudResp) == nil {
			payload.hudOK = true
		}
	}
	p.mu.Lock()
	if rec.Seq > p.sessionSeq {
		p.sessionSeq = rec.Seq
	}
	p.mu.Unlock()
	_ = p.processPollPayload(payload, true)
}

func (p *Poller) processPollPayload(payload pollRawPayload, isReplay bool) model.LiveState {
	now := payload.now
	nowMs := now.UnixMilli()
	hasValidMapInfo := payload.hasValidMapInfo
	mapInfo := payload.mapInfo
	rawObjs := payload.rawObjs
	stateMap := payload.stateMap
	indMap := payload.indMap
	hudResp := payload.hudResp
	hudOK := payload.hudOK

	st := model.LiveState{
		Connected: true,
		InMatch:   hasValidMapInfo,
		UpdatedAt: nowMs,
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
		hintSrc := p.lastMatchTeamSrc
		prevMatch := p.confirmedMatch
		cachedSpan := p.lastValidSpanX
		cachedMinX, cachedMaxX, cachedMinZ, cachedMaxZ := p.lastValidMinX, p.lastValidMaxX, p.lastValidMinZ, p.lastValidMaxZ
		p.mu.RUnlock()
		if craftNow != "" && hintSrc <= teamHintCraft {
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
		store := p.logStore
		wasPending := p.pendingResumeVerify
		hadSession := p.sessionID != ""
		p.pendingResumeVerify = false
		p.resumedSession = false
		p.restoredSavedAtMs = 0
		p.sessionID = ""
		p.sessionStartedMs = 0
		p.sessionSeq = 0
		p.resetMatchTrackersLocked()
		p.latest = st
		p.mu.Unlock()

		if !isReplay && store != nil {
			if hadSession || wasPending {
				_ = store.CloseSession("hangar")
				_ = store.ClearCheckpoint()
				store.SetResumedFlag(false)
			}
		}
		return st
	}

	boundsKey := fmt.Sprintf("%.0f:%.0f:%.0f:%.0f", minX, maxX, minZ, maxZ)

	var (
		gapCatchup     bool
		justResumed    bool
		resumedSessID  string
		closeOldReason string
		oldSessID      string
		confirmedChanged bool
	)

	p.mu.Lock()
	store := p.logStore
	if !isReplay && p.pendingResumeVerify {
		same := p.verifySameMatchLocked(hasValidMapInfo, boundsKey, hudResp, hudOK, now)
		p.pendingResumeVerify = false
		if same && p.sessionID != "" {
			p.resumedSession = true
			gapCatchup = true
			justResumed = true
			resumedSessID = p.sessionID
		} else {
			closeOldReason = "new_match"
			oldSessID = p.sessionID
			p.resumedSession = false
			p.restoredSavedAtMs = 0
			p.sessionID = ""
			p.sessionStartedMs = 0
			p.sessionSeq = 0
			p.resetMatchTrackersLocked()
			if hasValidMapInfo {
				p.lastValidMinX = minX
				p.lastValidMaxX = maxX
				p.lastValidMinZ = minZ
				p.lastValidMaxZ = maxZ
				p.lastValidSpanX = spanX
			}
		}
	} else if p.matchBoundsKey != "" && p.matchBoundsKey != boundsKey {
		closeOldReason = "bounds_change"
		oldSessID = p.sessionID
		p.resumedSession = false
		p.sessionID = ""
		p.sessionStartedMs = 0
		p.sessionSeq = 0
		p.resetMatchTrackersLocked()
		if hasValidMapInfo {
			p.lastValidMinX = minX
			p.lastValidMaxX = maxX
			p.lastValidMinZ = minZ
			p.lastValidMaxZ = maxZ
			p.lastValidSpanX = spanX
		}
	}
	p.matchBoundsKey = boundsKey
	p.mu.Unlock()

	if !isReplay && store != nil {
		if closeOldReason != "" {
			if oldSessID != "" {
				_ = store.CloseSession(closeOldReason)
			}
			_ = store.ClearCheckpoint()
			store.SetResumedFlag(false)
		}
		if justResumed {
			if _, rErr := store.ResumeSession(resumedSessID, now); rErr != nil {
				// Session folder was pruned/deleted; start a fresh session cleanly
				p.mu.Lock()
				p.sessionID = ""
				p.sessionStartedMs = 0
				p.sessionSeq = 0
				p.resumedSession = false
				p.mu.Unlock()
				justResumed = false
				store.SetResumedFlag(false)
			} else {
				store.SetResumedFlag(true)
			}
		}
	}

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
		// Craft inference is only a soft prior: never overwrite HUD-confirmed proof or manual user side selection!
		if p.lastMatchTeamSrc <= teamHintCraft {
			if hint := InferTeamFromCraft(craftNow); hint != 0 {
				p.lastMatchTeamHint = hint
				p.lastMatchTeamSrc = teamHintCraft
			}
		}
	}
	st.PlayerCraft = p.lastMatchCraft
	teamHint := p.lastMatchTeamHint
	p.mu.Unlock()

	var (
		spiFound      bool
		spiXKm        float64
		spiZKm        float64
		preRotChanged bool
		activeBundle  *model.NEMapBundle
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
				newMapKey := fmt.Sprintf("%s:%v", det.MapID, det.Mirror)
				p.mu.Lock()
				if p.confirmedMatch == nil || p.confirmedMatch.MapID != det.MapID || p.confirmedMatch.Mirror != det.Mirror || p.confirmedMatch.MyTeam != det.MyTeam {
					confirmedChanged = true
				}
				if p.lastMatchMapKey != "" && p.lastMatchMapKey != newMapKey {
					p.resetBattleTrackersLocked()
				}
				p.lastMatchMapKey = newMapKey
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

		// Update enemy SAM rigid-body rotation solver BEFORE SPI calculation so newly spotted
		// enemy SAM blips immediately unlock pinpoint sub-unit guidance on the exact same tick!
		preRotChanged := false
		if activeBundle != nil && len(st.Objects) > 0 {
			preEnemyTeam := 0
			if st.DetectedMyTeam == 1 {
				preEnemyTeam = 2
			} else if st.DetectedMyTeam == 2 {
				preEnemyTeam = 1
			}
			p.mu.Lock()
			if p.samRotations == nil {
				p.samRotations = newSamRotationTracker()
			}
			_, preRotChanged = p.samRotations.Update(activeBundle, preEnemyTeam, st.Objects, nowMs)
			rotSnapPre := p.samRotations.Snapshot()
			p.mu.Unlock()
			if spiFound {
				st.SPI = ComputeLiveSPIWithRotations(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm, rotSnapPre)
			}
		} else if spiFound {
			p.mu.RLock()
			rotSnapPre := p.samRotations.Snapshot()
			p.mu.RUnlock()
			st.SPI = ComputeLiveSPIWithRotations(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm, rotSnapPre)
		}
		_ = preRotChanged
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

	// Update friendly & enemy SAM blip trackers, SPI launch-history & ingest live /hudmsg SAM events
	var (
		hudChanged      bool
		spiChanged      bool
		resetNewSession bool
	)
	p.mu.Lock()
	prevSpiLen := len(p.spiHistory)
	var prevSpiKey string
	var prevSpiLast time.Time
	if prevSpiLen > 0 {
		prevSpiKey = p.spiHistory[prevSpiLen-1].targetKey
		prevSpiLast = p.spiHistory[prevSpiLen-1].lastSeen
	}
	p.recordSpiDwellLocked(st.SPI, st.PlayerXKm, st.PlayerZKm, now)
	if len(p.spiHistory) != prevSpiLen || (len(p.spiHistory) > 0 && (p.spiHistory[len(p.spiHistory)-1].targetKey != prevSpiKey || !p.spiHistory[len(p.spiHistory)-1].lastSeen.Equal(prevSpiLast))) {
		spiChanged = true
	}
	if len(st.Objects) > 0 {
		p.blips.Update(st.Objects, now)
		p.enemyBlips.Update(st.Objects, now)
	}
	if hudOK {
		reMatchNeeded, hChanged, didReset := p.ingestHudMsgLocked(hudResp, activeBundle, &st, now, gapCatchup)
		hudChanged = hChanged
		if didReset {
			resetNewSession = true
		}
		if reMatchNeeded && p.Matcher != nil && len(st.Objects) > 0 {
			if hm, ok := p.Matcher.(HintAwareMatcher); ok {
				det := hm.MatchLiveWithHint(st.MapMinKm, st.MapMaxKm, st.MapSpanKm, st.Objects, p.lastMatchTeamHint)
				if det.Mode == "nuclear_escalation" {
					prevChangedSide := p.confirmedMatch != nil && (p.confirmedMatch.Mirror != det.Mirror || p.confirmedMatch.MyTeam != det.MyTeam)
					cp := det
					p.confirmedMatch = &cp
					p.liveWTStreak = 0
					confirmedChanged = true
					if prevChangedSide {
						p.hotSams = map[string]model.LiveHotSam{}
						p.samDamage = map[string]*samDamageRec{}
						p.aewDamage = map[string]*aewDamageRec{}
						p.aewKillsTotal = 0
						p.sysKills = map[string]*sysKillRec{}
						if p.samRotations != nil {
							p.samRotations.reset()
						}
					}
				}
				st.DetectedID = det.MapID
				st.DetectedMirror = det.Mirror
				st.DetectedMyTeam = det.MyTeam
				st.DetectedMapName = det.MapName
				st.DetectedMode = det.Mode
				activeBundle = hm.GetBundle(det.MapID, det.Mirror)
				if spiFound {
					st.SPI = ComputeLiveSPIWithRotations(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm, p.samRotations.Snapshot())
				}
			}
		}
	}

	// Re-run rotation solver if team/bundle changed during hudmsg ingestion, then snapshot locks
	rotChanged := preRotChanged
	enemyTeam := 0
	if st.DetectedMyTeam == 1 {
		enemyTeam = 2
	} else if st.DetectedMyTeam == 2 {
		enemyTeam = 1
	}
	if p.samRotations == nil {
		p.samRotations = newSamRotationTracker()
	}
	if activeBundle != nil && len(st.Objects) > 0 {
		if _, postRotChanged := p.samRotations.Update(activeBundle, enemyTeam, st.Objects, nowMs); postRotChanged {
			rotChanged = true
		}
	}
	rotSnap := p.samRotations.Snapshot()
	st.SamRotations = rotSnap
	if spiFound {
		st.SPI = ComputeLiveSPIWithRotations(activeBundle, st.DetectedMyTeam, spiXKm, spiZKm, st.MapMinKm, st.MapSpanKm, rotSnap)
	}

	// Build immutable LiveSamStatus & SamSystemSummary snapshots
	if activeBundle != nil && (enemyTeam == 1 || enemyTeam == 2) {
		st.SamStatuses = buildSamStatuses(activeBundle, enemyTeam, st.Objects, p.hotSams, p.samDamage, p.sysKills, rotSnap, p.hudClockSec)
		st.AewStatuses = buildAewStatuses(activeBundle, enemyTeam, st.Objects, p.aewDamage, p.aewKillsTotal)
	}
	st.SamSystemSummary = buildSamSystemSummary(st.SamStatuses, p.sysKills)
	st.AewKillsTotal = p.aewKillsTotal
	st.HudClockSec = p.hudClockSec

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

	sessID := p.sessionID
	resumedFlag := p.resumedSession
	p.mu.Unlock()

	if st.DetectedID != "" {
		st.MatchSignature = fmt.Sprintf("%s:%v:t%d:%.1f:%.1f", st.DetectedID, st.DetectedMirror, st.DetectedMyTeam, st.MapMinKm, st.MapSpanKm)
	}
	if !isReplay && p.MapCacheDir != "" && st.DetectedID != "" {
		captureKey := st.DetectedID
		if captureKey == "live_wt" {
			captureKey = ""
		}
		p.maybeCaptureMapImage(captureKey, minX, minZ, maxX, maxZ)
	}

	// Persistent raw 8111 logging & checkpointing
	if !isReplay && store != nil {
		if resetNewSession && sessID != "" {
			_ = store.CloseSession("match_reset")
			_ = store.ClearCheckpoint()
			store.SetResumedFlag(false)
			p.mu.Lock()
			p.sessionID = ""
			p.sessionStartedMs = 0
			p.sessionSeq = 0
			p.resumedSession = false
			sessID = ""
			resumedFlag = false
			p.mu.Unlock()
		}

		startedNewSession := false
		if sessID == "" && store.IsEnabled() {
			if newID, sErr := store.StartSession(now, st.DetectedID, st.DetectedMapName, st.DetectedMirror, st.DetectedMyTeam, st.PlayerCraft); sErr == nil {
				p.mu.Lock()
				p.sessionID = newID
				p.sessionStartedMs = nowMs
				p.sessionSeq = 0
				p.resumedSession = false
				sessID = newID
				resumedFlag = false
				startedNewSession = true
				p.mu.Unlock()
			}
		}

		metaHint := model.LiveLogSessionMeta{
			MapID:       st.DetectedID,
			MapName:     st.DetectedMapName,
			Mirror:      st.DetectedMirror,
			MyTeam:      st.DetectedMyTeam,
			Craft:       st.PlayerCraft,
			HudClockSec: st.HudClockSec,
		}

		if startedNewSession {
			p.mu.Lock()
			p.sessionSeq++
			startSeq := p.sessionSeq
			p.mu.Unlock()
			_ = store.AppendRecord(RawPollRecord{
				Seq:      startSeq,
				TsMs:     nowMs,
				Kind:     "match_start",
				MapID:    st.DetectedID,
				Mirror:   st.DetectedMirror,
				MyTeam:   st.DetectedMyTeam,
				HudClock: st.HudClockSec,
			}, metaHint)
		}

		if justResumed && sessID != "" {
			p.mu.Lock()
			p.sessionSeq++
			resSeq := p.sessionSeq
			p.mu.Unlock()
			_ = store.AppendRecord(RawPollRecord{
				Seq:      resSeq,
				TsMs:     nowMs,
				Kind:     "match_resume",
				MapID:    st.DetectedID,
				Mirror:   st.DetectedMirror,
				MyTeam:   st.DetectedMyTeam,
				HudClock: st.HudClockSec,
			}, metaHint)
		}

		if sessID != "" && store.IsEnabled() {
			var rawHudToLog json.RawMessage
			if hudOK && (len(hudResp.Events) > 0 || len(hudResp.Damage) > 0) {
				rawHudToLog = payload.rawHud
			}
			p.mu.Lock()
			p.sessionSeq++
			tickSeq := p.sessionSeq
			p.mu.Unlock()
			_ = store.AppendRecord(RawPollRecord{
				Seq:        tickSeq,
				TsMs:       nowMs,
				Kind:       "tick",
				MapInfo:    payload.rawMapInfo,
				MapObj:     payload.rawMapObj,
				State:      payload.rawState,
				Indicators: payload.rawInd,
				HudMsg:     rawHudToLog,
				ReqEvtID:   payload.reqEvtID,
				ReqDmgID:   payload.reqDmgID,
				MapID:      st.DetectedID,
				Mirror:     st.DetectedMirror,
				MyTeam:     st.DetectedMyTeam,
				HudClock:   st.HudClockSec,
			}, metaHint)
		}

		st.LogSessionID = sessID
		st.ResumedSession = resumedFlag

		if sessID != "" {
			p.mu.Lock()
			needCP := startedNewSession || justResumed || hudChanged || confirmedChanged || spiChanged || rotChanged || resetNewSession || now.Sub(p.lastCheckpointAt) >= 2*time.Second
			var cp *ActiveMatchCheckpoint
			if needCP {
				c := p.buildCheckpointLocked(nowMs, st)
				cp = &c
				p.lastCheckpointAt = now
			}
			p.mu.Unlock()
			if cp != nil {
				_ = store.SaveCheckpoint(*cp)
			}
		}
	}

	p.setLatest(st)
	return st
}

func (p *Poller) verifySameMatchLocked(hasValidMapInfo bool, boundsKey string, hudResp wtHudMsgResp, hudOK bool, now time.Time) bool {
	if hasValidMapInfo && p.matchBoundsKey != "" && boundsKey != p.matchBoundsKey {
		return false
	}
	age := time.Duration(0)
	if p.restoredSavedAtMs > 0 {
		age = now.Sub(time.UnixMilli(p.restoredSavedAtMs))
	}

	if !hudOK {
		return age <= 15*time.Minute && (!hasValidMapInfo || p.matchBoundsKey == "" || boundsKey == p.matchBoundsKey)
	}

	// Damage fingerprint check (primary)
	if p.lastDmgID > 0 {
		if len(hudResp.Damage) == 0 {
			return false
		}
		minID, maxID := hudResp.Damage[0].ID, hudResp.Damage[0].ID
		minTime := hudResp.Damage[0].Time
		for _, item := range hudResp.Damage {
			if item.ID < minID {
				minID = item.ID
				minTime = item.Time
			}
			if item.ID > maxID {
				maxID = item.ID
			}
			if item.ID == p.lastDmgID {
				return item.Msg == p.lastDmgMsg && item.Time == p.lastDmgTime
			}
		}
		if maxID < p.lastDmgID {
			return false
		}
		if minID > p.lastDmgID {
			return minTime >= p.hudClockSec && age <= 20*time.Minute
		}
		return false
	}

	// Event fingerprint fallback when no damage lines existed yet
	if p.lastEvtID > 0 {
		if len(hudResp.Events) == 0 {
			return false
		}
		minID, maxID := hudResp.Events[0].ID, hudResp.Events[0].ID
		minTime := hudResp.Events[0].Time
		for _, item := range hudResp.Events {
			if item.ID < minID {
				minID = item.ID
				minTime = item.Time
			}
			if item.ID > maxID {
				maxID = item.ID
			}
			if item.ID == p.lastEvtID {
				return item.Msg == p.lastEvtMsg && item.Time == p.lastEvtTime
			}
		}
		if maxID < p.lastEvtID {
			return false
		}
		if minID > p.lastEvtID {
			return minTime >= p.hudClockSec && age <= 20*time.Minute
		}
		return false
	}

	// Early-match fallback before any HUD events/damage exist
	if hasValidMapInfo && p.matchBoundsKey != "" && boundsKey != p.matchBoundsKey {
		return false
	}
	return age <= 15*time.Minute
}

func (p *Poller) ingestHudMsgLocked(resp wtHudMsgResp, bundle *model.NEMapBundle, st *model.LiveState, now time.Time, gapCatchup bool) (bool, bool, bool) {
	// Detect new-match ID reset OR match clock jump backward (same-span 262 km map transition)
	idReset := len(resp.Damage) > 0 && p.lastDmgID > 0 && resp.Damage[len(resp.Damage)-1].ID < p.lastDmgID
	clockReset := p.hudClockSec > 120 && len(resp.Damage) > 0 && resp.Damage[len(resp.Damage)-1].Time < p.hudClockSec-60
	didReset := idReset || clockReset
	if didReset {
		p.resetBattleTrackersLocked()
		// Clear previous match team/side state so a back-to-back match on a same-size map
		// never inherits the previous match's team hint or manual override!
		p.lastMatchTeamHint = 0
		p.lastMatchTeamSrc = teamHintNone
		p.confirmedMatch = nil
		if st.PlayerCraft != "" {
			if h := InferTeamFromCraft(st.PlayerCraft); h != 0 {
				p.lastMatchTeamHint = h
				p.lastMatchTeamSrc = teamHintCraft
			}
		}
		if idReset {
			p.lastDmgID = 0
			p.lastDmgMsg = ""
			p.lastDmgTime = 0
		}
	}

	hudChanged := false
	for _, ev := range resp.Events {
		if ev.ID > p.lastEvtID {
			p.lastEvtID = ev.ID
			p.lastEvtMsg = ev.Msg
			p.lastEvtTime = ev.Time
			hudChanged = true
		}
	}

	isBackfill := !p.hudBootstrapped
	skipSpatialAttr := isBackfill || gapCatchup
	p.hudBootstrapped = true

	if len(resp.Damage) == 0 {
		return false, hudChanged, didReset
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
		p.lastDmgMsg = item.Msg
		p.lastDmgTime = item.Time
		hudChanged = true
		if item.Time > p.hudClockSec {
			p.hudClockSec = item.Time
		}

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
			// Ground-truth team auto-correction BEFORE enemyTeam filter:
			// If a vanished BLUE (friendly) aircraft blip (or the local player) was just shot down
			// by an unambiguous faction SAM (S-300/Buk/Pantsir vs SAMP-T/Patriot/Type 03/ItO),
			// that proves enemyTeam == parsed.Sam.Team and overrides any soft craft-based prior!
			if !skipSpatialAttr && p.lastMatchTeamSrc < teamHintManual && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) && enemyTeam != parsed.Sam.Team {
				checkBundle := bundle
				if hm, ok := p.Matcher.(HintAwareMatcher); ok && st.DetectedID != "" && st.DetectedID != "live_wt" {
					if flipped := hm.GetBundle(st.DetectedID, !st.DetectedMirror); flipped != nil {
						checkBundle = flipped
					}
				}
				if vx, vz, isPl, gotPos := p.blips.consumeNearestVanished(checkBundle, parsed.Sam.Team, parsed.Sam, now); gotPos {
					confirmed := isPl
					if !confirmed && checkBundle != nil {
						if _, _, distKm, matched := findNearestMatchingSamSite(checkBundle, parsed.Sam.Team, parsed.Sam, vx, vz); matched && distKm <= parsed.Sam.MaxRangeKm+12 {
							confirmed = true
						}
					}
					if confirmed {
						p.lastMatchTeamHint = 3 - parsed.Sam.Team
						p.lastMatchTeamSrc = teamHintHudConfirmed
						enemyTeam = parsed.Sam.Team
						reMatchNeeded = true
						bundle = checkBundle
					}
				}
			}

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
				if !skipSpatialAttr {
					if vx, vz, isPl, gotPos := p.blips.consumeNearestVanished(bundle, enemyTeam, parsed.Sam, now); gotPos {
						death.HasPos = true
						death.XKm = round3(vx)
						death.ZKm = round3(vz)
						death.IsPlayer = isPl

						// Upgrade soft craft prior to confirmed ground truth whenever a vanished friendly blip matches!
						if p.lastMatchTeamSrc < teamHintHudConfirmed && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) {
							p.lastMatchTeamHint = 3 - parsed.Sam.Team
							p.lastMatchTeamSrc = teamHintHudConfirmed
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

							dmg := p.ensureSamDamageLocked(site.Key)
							if parsed.Sam.IsLong {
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

								// Primary long-range SAM firing proves this site still has an active radar; revive if mis-marked dead.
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
							} else {
								// SHORAD cover activity MUST NOT revive a dead parent long-range SAM or mark it HOT.
								dmg.coverKills++
								dmg.coverLastActiveSec = item.Time
								dmg.coverLastEvent = item.Msg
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
			// Only attribute air-launched ordnance intercepts to the player's active SPI site (within 1.5 km).
			// Never attribute AI ground/SAM duels (e.g. Aster 30, MGM-140, 9M723) to the player's SPI.
			if !skipSpatialAttr && isAirLaunchedOrdnanceToken(parsed.RawTarget) && st.SPI != nil && st.SPI.TargetKey != "" && st.SPI.DistM <= 1500 && bundle != nil && (enemyTeam == 0 || parsed.Sam.Team == 0 || parsed.Sam.Team == enemyTeam) {
				for _, s := range bundle.SAMs {
					if s.Key == st.SPI.TargetKey && samSiteMatchesSpec(s, parsed.Sam) {
						ev.SiteKey = s.Key
						ev.SiteLabel = s.Label
						dmg := p.ensureSamDamageLocked(s.Key)
						if parsed.Sam.IsLong {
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
							radTot, _, _ := countSiteComponents(s)
							if dmg.radarsKilled >= radTot {
								dmg.radarsKilled = radTot - 1
							}
							dmg.revivedAtSec = item.Time
							dmg.lastActiveSec = item.Time
							dmg.lastEvent = item.Msg
						} else {
							dmg.coverIntercepts++
							dmg.coverLastActiveSec = item.Time
							dmg.coverLastEvent = item.Msg
						}
						break
					}
				}
			}

		case "sam_destroyed":
			// Ground-truth team auto-correction BEFORE enemyTeam filter:
			// If the LOCAL PLAYER destroys a known-faction SAM (or a spotted enemy blip vanishes on it),
			// that proves enemyTeam == parsed.Sam.Team and overrides any soft craft prior!
			if !skipSpatialAttr && p.lastMatchTeamSrc < teamHintManual && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) && enemyTeam != parsed.Sam.Team {
				proved := isLocalPlayerHudActor(parsed.Actor, st.PlayerCraft)
				checkBundle := bundle
				if hm, ok := p.Matcher.(HintAwareMatcher); ok && st.DetectedID != "" && st.DetectedID != "live_wt" {
					if flipped := hm.GetBundle(st.DetectedID, !st.DetectedMirror); flipped != nil {
						checkBundle = flipped
					}
				}
				if !proved && checkBundle != nil {
					if _, ok := p.enemyBlips.consumeNearestVanishedForSam(checkBundle, parsed.Sam.Team, parsed.Sam, now); ok {
						proved = true
					}
				}
				if proved {
					p.lastMatchTeamHint = 3 - parsed.Sam.Team
					p.lastMatchTeamSrc = teamHintHudConfirmed
					enemyTeam = parsed.Sam.Team
					reMatchNeeded = true
					bundle = checkBundle
				}
			}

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
					if item.Time > sk.lastRadarKillSec {
						sk.lastRadarKillSec = item.Time
					}
				}

				if !skipSpatialAttr && bundle != nil {
					var matchedSite model.SamSite
					attrConf := ""
					foundSite := false

					// Priority 1: Vanished spotted enemy AA/radar blip near matching site
					if s, ok := p.enemyBlips.consumeNearestVanishedForSam(bundle, enemyTeam, parsed.Sam, now); ok {
						matchedSite = s
						attrConf = "high"
						foundSite = true
					}
					// Priority 2: SPI Launch-History TOF Matching (ONLY for local player's own kills; zero false pins when ambiguous)
					if !foundSite && isLocalPlayerHudActor(parsed.Actor, st.PlayerCraft) {
						if skey, slbl, sconf, ok := matchSpiHistoryForStandoffKill(p.spiHistory, bundle, enemyTeam, parsed.Sam, false, now); ok {
							matchedSite = model.SamSite{Key: skey, Label: slbl}
							attrConf = sconf
							foundSite = true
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

		case "aew_destroyed":
			if !skipSpatialAttr && p.lastMatchTeamSrc < teamHintManual && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) && enemyTeam != parsed.Sam.Team {
				if isLocalPlayerHudActor(parsed.Actor, st.PlayerCraft) {
					p.lastMatchTeamHint = 3 - parsed.Sam.Team
					p.lastMatchTeamSrc = teamHintHudConfirmed
					enemyTeam = parsed.Sam.Team
					reMatchNeeded = true
					if hm, ok := p.Matcher.(HintAwareMatcher); ok && st.DetectedID != "" && st.DetectedID != "live_wt" {
						if flipped := hm.GetBundle(st.DetectedID, !st.DetectedMirror); flipped != nil {
							bundle = flipped
						}
					}
				}
			}

			isEnemyAew := enemyTeam == 0 || parsed.Sam.Team == 0 || parsed.Sam.Team == enemyTeam
			if isEnemyAew {
				p.aewKillsTotal++
				if !skipSpatialAttr && bundle != nil {
					var matchedAew model.AewRadar
					attrConf := ""
					foundAew := false

					if r, ok := p.enemyBlips.consumeNearestVanishedForAew(bundle, enemyTeam, now); ok {
						matchedAew = r
						attrConf = "high"
						foundAew = true
					}
					if !foundAew && isLocalPlayerHudActor(parsed.Actor, st.PlayerCraft) {
						if akey, albl, aconf, ok := matchSpiHistoryForStandoffKill(p.spiHistory, bundle, enemyTeam, parsed.Sam, true, now); ok {
							matchedAew = model.AewRadar{Key: akey, Label: albl}
							attrConf = aconf
							foundAew = true
						}
					}
					if !foundAew {
						var candidates []model.AewRadar
						for _, r := range bundle.AEWs {
							if enemyTeam != 0 && r.Team != enemyTeam {
								continue
							}
							if d := p.aewDamage[r.Key]; d != nil && d.dead {
								continue
							}
							candidates = append(candidates, r)
						}
						if len(candidates) == 1 {
							matchedAew = candidates[0]
							attrConf = "medium"
							foundAew = true
						}
					}

					if foundAew {
						ev.SiteKey = matchedAew.Key
						ev.SiteLabel = matchedAew.Label
						p.aewDamage[matchedAew.Key] = &aewDamageRec{
							dead:          true,
							lastActiveSec: item.Time,
							lastEvent:     item.Msg,
							confidence:    attrConf,
						}
					}
				}
			}

		case "ship_destroyed", "ship_hit":
			if !skipSpatialAttr && p.lastMatchTeamSrc < teamHintManual && (parsed.Sam.Team == 1 || parsed.Sam.Team == 2) && enemyTeam != parsed.Sam.Team {
				if isLocalPlayerHudActor(parsed.Actor, st.PlayerCraft) {
					p.lastMatchTeamHint = 3 - parsed.Sam.Team
					p.lastMatchTeamSrc = teamHintHudConfirmed
					enemyTeam = parsed.Sam.Team
					reMatchNeeded = true
				}
			}
			continue
		}

		p.hudFeed = append([]model.LiveHudEvent{ev}, p.hudFeed...)
		if len(p.hudFeed) > 35 {
			p.hudFeed = p.hudFeed[:35]
		}
	}
	return reMatchNeeded, hudChanged, didReset
}

// SetManualSamRotation sets or clears a manual T-Pod/visual rotation lock on a SAM site,
// immediately updating the cached LiveState snapshot and checkpoint for desktop + iPad clients.
func (p *Poller) SetManualSamRotation(siteKey, siteLabel string, deltaDeg float64, clear bool) (model.SamRotationLock, model.LiveState) {
	now := time.Now()
	nowMs := now.UnixMilli()

	p.mu.Lock()
	if p.samRotations == nil {
		p.samRotations = newSamRotationTracker()
	}
	lock := p.samRotations.SetManual(strings.TrimSpace(siteKey), strings.TrimSpace(siteLabel), deltaDeg, clear, nowMs)
	rotSnap := p.samRotations.Snapshot()
	p.latest.SamRotations = rotSnap
	if p.latest.SamStatuses != nil {
		if st, ok := p.latest.SamStatuses[siteKey]; ok {
			if lock.Locked {
				lc := lock
				st.Rotation = &lc
			} else {
				st.Rotation = nil
			}
			p.latest.SamStatuses[siteKey] = st
		}
	}
	// Recompute SPI immediately if player has an active SPI
	if p.latest.SPI != nil && p.Matcher != nil && p.latest.DetectedID != "" && p.latest.DetectedID != "live_wt" {
		if hm, ok := p.Matcher.(HintAwareMatcher); ok {
			if b := hm.GetBundle(p.latest.DetectedID, p.latest.DetectedMirror); b != nil {
				p.latest.SPI = ComputeLiveSPIWithRotations(b, p.latest.DetectedMyTeam, p.latest.SPI.XKm, p.latest.SPI.ZKm, p.latest.MapMinKm, p.latest.MapSpanKm, rotSnap)
			}
		}
	}
	p.latest.UpdatedAt = nowMs
	snap := p.latest
	store := p.logStore
	var cp *ActiveMatchCheckpoint
	if store != nil && p.sessionID != "" && !p.pendingResumeVerify {
		c := p.buildCheckpointLocked(nowMs, snap)
		cp = &c
		p.lastCheckpointAt = now
	}
	p.mu.Unlock()

	if store != nil && cp != nil {
		_ = store.SaveCheckpoint(*cp)
	}
	return lock, snap
}

// SetManualMatchOverride locks the active live Nuclear Escalation map variant (mirror + team)
// when the user explicitly clicks Mirror / BLU / RED / Flip Side in the UI. This keeps backend
// SPI guidance, SAM liveness, SAM rotation-lock, and iPad sync aligned with the user's chosen side
// and prevents LiveAutoSync from flipping it back for the rest of the match.
func (p *Poller) SetManualMatchOverride(mapID string, mirror bool, myTeam int) (model.LiveState, bool) {
	if myTeam != 1 && myTeam != 2 {
		return p.Snapshot(), false
	}
	now := time.Now()
	nowMs := now.UnixMilli()

	p.mu.Lock()
	if !p.latest.InMatch || p.latest.DetectedMode != "nuclear_escalation" {
		snap := p.latest
		p.mu.Unlock()
		return snap, false
	}
	if mapID == "" || mapID == "live_wt" {
		mapID = p.latest.DetectedID
	}
	if p.latest.DetectedID != "" && mapID != p.latest.DetectedID {
		snap := p.latest
		p.mu.Unlock()
		return snap, false
	}

	sideChanged := p.latest.DetectedMirror != mirror || p.latest.DetectedMyTeam != myTeam
	p.lastMatchTeamHint = myTeam
	p.lastMatchTeamSrc = teamHintManual

	var bundle *model.NEMapBundle
	if hm, ok := p.Matcher.(HintAwareMatcher); ok {
		bundle = hm.GetBundle(mapID, mirror)
	}
	label := mapID
	if bundle != nil && bundle.Label != "" {
		label = bundle.Label
	}
	variant := "Std"
	if mirror {
		variant = "Mirror"
	}
	teamLbl := "BLUFOR"
	if myTeam == 1 {
		teamLbl = "REDFOR"
	}
	det := DetectedMatch{
		MapID:   mapID,
		Mirror:  mirror,
		MyTeam:  myTeam,
		MapName: fmt.Sprintf("%s (%s · %s)", label, variant, teamLbl),
		Mode:    "nuclear_escalation",
	}
	p.confirmedMatch = &det
	p.lastMatchMapKey = fmt.Sprintf("%s:%v", mapID, mirror)

	if sideChanged {
		p.hotSams = map[string]model.LiveHotSam{}
		p.samDamage = map[string]*samDamageRec{}
		p.aewDamage = map[string]*aewDamageRec{}
		p.aewKillsTotal = 0
		p.sysKills = map[string]*sysKillRec{}
		if p.samRotations != nil {
			p.samRotations.reset()
		}
	}

	enemyTeam := 3 - myTeam
	p.latest.DetectedID = det.MapID
	p.latest.DetectedMirror = det.Mirror
	p.latest.DetectedMyTeam = det.MyTeam
	p.latest.DetectedMapName = det.MapName
	p.latest.MatchSignature = fmt.Sprintf("%s:%v:t%d:%.1f:%.1f", det.MapID, det.Mirror, det.MyTeam, p.latest.MapMinKm, p.latest.MapSpanKm)
	p.latest.HotSams = nil
	p.latest.SamRotations = nil
	if bundle != nil {
		if len(p.latest.Objects) > 0 && p.samRotations != nil {
			_, _ = p.samRotations.Update(bundle, enemyTeam, p.latest.Objects, nowMs)
			p.latest.SamRotations = p.samRotations.Snapshot()
		}
		p.latest.SamStatuses = buildSamStatuses(bundle, enemyTeam, p.latest.Objects, p.hotSams, p.samDamage, p.sysKills, p.latest.SamRotations, p.hudClockSec)
		p.latest.AewStatuses = buildAewStatuses(bundle, enemyTeam, p.latest.Objects, p.aewDamage, p.aewKillsTotal)
		p.latest.SamSystemSummary = buildSamSystemSummary(p.latest.SamStatuses, p.sysKills)
		if p.latest.SPI != nil {
			p.latest.SPI = ComputeLiveSPIWithRotations(bundle, myTeam, p.latest.SPI.XKm, p.latest.SPI.ZKm, p.latest.MapMinKm, p.latest.MapSpanKm, p.latest.SamRotations)
		}
	}
	p.latest.UpdatedAt = nowMs
	snap := p.latest
	store := p.logStore
	var cp *ActiveMatchCheckpoint
	if store != nil && p.sessionID != "" && !p.pendingResumeVerify {
		c := p.buildCheckpointLocked(nowMs, snap)
		cp = &c
		p.lastCheckpointAt = now
	}
	p.mu.Unlock()

	if store != nil && cp != nil {
		_ = store.SaveCheckpoint(*cp)
	}
	return snap, true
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

func (p *Poller) getRawJSON(ctx context.Context, path string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, http.ErrNotSupported
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
}

func (p *Poller) getJSON(ctx context.Context, path string, dst any) error {
	raw, err := p.getRawJSON(ctx, path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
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
