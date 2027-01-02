package live8111

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

const (
	DefaultLogMaxMB        = 750
	DefaultLogMaxBytes     = int64(DefaultLogMaxMB) * 1024 * 1024
	DefaultSegmentMaxBytes = int64(32) * 1024 * 1024
	MinLogMaxMB            = 10
	MaxLogMaxMB            = 51200

	logConfigFileName     = "config.json"
	logCheckpointFileName = "active_match.json"
	logSessionsDirName    = "sessions"
	logMetaFileName       = "meta.json"
	logMaxLineBytes       = 4 * 1024 * 1024
)

// LogConfig persists editable rolling retention settings at <logDir>/config.json.
type LogConfig struct {
	Enabled  bool  `json:"enabled"`
	MaxMB    int   `json:"maxMB"`
	MaxBytes int64 `json:"maxBytes"`
}

// RawPollRecord captures the exact raw JSON payloads from one localhost:8111 poll cycle.
type RawPollRecord struct {
	Seq        int64           `json:"seq"`
	TsMs       int64           `json:"tsMs"`
	Kind       string          `json:"kind,omitempty"` // "" | "tick" | "match_start" | "match_resume" | "match_end"
	MapInfo    json.RawMessage `json:"mapInfo,omitempty"`
	MapObj     json.RawMessage `json:"mapObj,omitempty"`
	State      json.RawMessage `json:"state,omitempty"`
	Indicators json.RawMessage `json:"indicators,omitempty"`
	HudMsg     json.RawMessage `json:"hudMsg,omitempty"`
	ReqEvtID   int             `json:"reqEvtId,omitempty"`
	ReqDmgID   int             `json:"reqDmgId,omitempty"`
	MapID      string          `json:"mapId,omitempty"`
	Mirror     bool            `json:"mirror,omitempty"`
	MyTeam     int             `json:"myTeam,omitempty"`
	HudClock   int             `json:"hudClock,omitempty"`
}

// Exported checkpoint snapshots for internal tracker structs.
type SamDamageCheckpoint struct {
	RadarsKilled       int    `json:"radarsKilled"`
	LaunchersKilled    int    `json:"launchersKilled"`
	CoverKilled        int    `json:"coverKilled"`
	LastActiveSec      int    `json:"lastActiveSec,omitempty"`
	LastEvent          string `json:"lastEvent,omitempty"`
	Confidence         string `json:"confidence,omitempty"`
	RevivedAtSec       int    `json:"revivedAtSec,omitempty"`
	CoverLastActiveSec int    `json:"coverLastActiveSec,omitempty"`
	CoverLastEvent     string `json:"coverLastEvent,omitempty"`
	CoverKills         int    `json:"coverKills,omitempty"`
	CoverIntercepts    int    `json:"coverIntercepts,omitempty"`
	ExtinctAtSec       int    `json:"extinctAtSec,omitempty"`
}

type AewDamageCheckpoint struct {
	Dead          bool   `json:"dead"`
	LastActiveSec int    `json:"lastActiveSec,omitempty"`
	LastEvent     string `json:"lastEvent,omitempty"`
	Confidence    string `json:"confidence,omitempty"`
}

type SysKillCheckpoint struct {
	RadarsKilled     int `json:"radarsKilled"`
	LaunchersKilled  int `json:"launchersKilled"`
	CoverKilled      int `json:"coverKilled"`
	LastRadarKillSec int `json:"lastRadarKillSec,omitempty"`
}

type SpiDwellCheckpoint struct {
	TargetKey  string `json:"targetKey"`
	TargetKind string `json:"targetKind"`
	DistKm     float64 `json:"distKm"`
	FirstSeenMs int64  `json:"firstSeenMs"`
	LastSeenMs  int64  `json:"lastSeenMs"`
}

type FriendlyBlipCheckpoint struct {
	XKm        float64 `json:"xKm"`
	ZKm        float64 `json:"zKm"`
	IsPlayer   bool    `json:"isPlayer,omitempty"`
	MissTicks  int     `json:"missTicks,omitempty"`
	LastSeenMs int64   `json:"lastSeenMs"`
}

type VanishedFriendlyBlipCheckpoint struct {
	XKm        float64 `json:"xKm"`
	ZKm        float64 `json:"zKm"`
	IsPlayer   bool    `json:"isPlayer,omitempty"`
	VanishedMs int64   `json:"vanishedMs"`
	Used       bool    `json:"used,omitempty"`
}

type EnemyGroundBlipCheckpoint struct {
	XKm        float64 `json:"xKm"`
	ZKm        float64 `json:"zKm"`
	MissTicks  int     `json:"missTicks,omitempty"`
	LastSeenMs int64   `json:"lastSeenMs"`
}

type VanishedEnemyGroundBlipCheckpoint struct {
	XKm        float64 `json:"xKm"`
	ZKm        float64 `json:"zKm"`
	VanishedMs int64   `json:"vanishedMs"`
	Used       bool    `json:"used,omitempty"`
}

// ActiveMatchCheckpoint persists full in-match poller state across server restarts.
type ActiveMatchCheckpoint struct {
	Version           int                                 `json:"version"`
	SessionID         string                              `json:"sessionId"`
	SavedAtMs         int64                               `json:"savedAtMs"`
	StartedAtMs       int64                               `json:"startedAtMs"`
	LastSeq           int64                               `json:"lastSeq"`
	MatchBoundsKey    string                              `json:"matchBoundsKey,omitempty"`
	LastValidMinX     float64                             `json:"lastValidMinX,omitempty"`
	LastValidMaxX     float64                             `json:"lastValidMaxX,omitempty"`
	LastValidMinZ     float64                             `json:"lastValidMinZ,omitempty"`
	LastValidMaxZ     float64                             `json:"lastValidMaxZ,omitempty"`
	LastValidSpanX    float64                             `json:"lastValidSpanX,omitempty"`
	LastEvtID         int                                 `json:"lastEvtId"`
	LastDmgID         int                                 `json:"lastDmgId"`
	LastDmgMsg        string                              `json:"lastDmgMsg,omitempty"`
	LastDmgTime       int                                 `json:"lastDmgTime,omitempty"`
	LastEvtMsg        string                              `json:"lastEvtMsg,omitempty"`
	LastEvtTime       int                                 `json:"lastEvtTime,omitempty"`
	HudBootstrapped   bool                                `json:"hudBootstrapped"`
	HudClockSec       int                                 `json:"hudClockSec"`
	LastMatchCraft    string                              `json:"lastMatchCraft,omitempty"`
	LastMatchTeamHint int                                 `json:"lastMatchTeamHint,omitempty"`
	LastMatchTeamSrc  int                                 `json:"lastMatchTeamSrc,omitempty"`
	LastMatchMapKey   string                              `json:"lastMatchMapKey,omitempty"`
	ConfirmedMatch    *DetectedMatch                      `json:"confirmedMatch,omitempty"`
	HotSams           map[string]model.LiveHotSam         `json:"hotSams,omitempty"`
	SamDamage         map[string]SamDamageCheckpoint      `json:"samDamage,omitempty"`
	AewDamage         map[string]AewDamageCheckpoint      `json:"aewDamage,omitempty"`
	AewKillsTotal     int                                 `json:"aewKillsTotal,omitempty"`
	SysKills          map[string]SysKillCheckpoint        `json:"sysKills,omitempty"`
	LiveDeaths        []model.LiveSamDeath                `json:"liveDeaths,omitempty"`
	HudFeed           []model.LiveHudEvent                `json:"hudFeed,omitempty"`
	SpiHistory        []SpiDwellCheckpoint                `json:"spiHistory,omitempty"`
	FriendlyActive    []FriendlyBlipCheckpoint            `json:"friendlyActive,omitempty"`
	FriendlyVanished  []VanishedFriendlyBlipCheckpoint    `json:"friendlyVanished,omitempty"`
	EnemyActive       []EnemyGroundBlipCheckpoint         `json:"enemyActive,omitempty"`
	EnemyVanished     []VanishedEnemyGroundBlipCheckpoint `json:"enemyVanished,omitempty"`
	SamRotations      map[string]SamRotationCheckpoint    `json:"samRotations,omitempty"`
	LastLiveState     model.LiveState                     `json:"lastLiveState"`
}

// LogStore manages crash-safe NDJSON segments, active match checkpoints, and rolling quota pruning.
type LogStore struct {
	mu              sync.Mutex
	dir             string
	sessionsDir     string
	cfg             LogConfig
	segmentMaxBytes int64

	activeID       string
	activeMeta     model.LiveLogSessionMeta
	activeSegNum   int
	activeSegName  string
	activeSegSize  int64
	activeFile     *os.File
	resumedSession bool

	totalBytes       int64
	prunedFiles      int64
	prunedBytes      int64
	lastPrunedAtMs   int64
	lastMetaFlushAt  time.Time
	hasCheckpoint    bool
}

// OpenLogStore initializes (or opens) a LogStore at dir.
// If overrideMaxMB > 0, it overrides and persists the rolling quota cap in config.json.
// If envDefaultMaxMB > 0 and config.json does not yet exist, it seeds the initial cap.
func OpenLogStore(dir string, overrideMaxMB int) (*LogStore, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("log directory is required")
	}
	sessionsDir := filepath.Join(dir, logSessionsDirName)
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		return nil, err
	}

	s := &LogStore{
		dir:             dir,
		sessionsDir:     sessionsDir,
		segmentMaxBytes: DefaultSegmentMaxBytes,
		cfg: LogConfig{
			Enabled:  true,
			MaxMB:    DefaultLogMaxMB,
			MaxBytes: DefaultLogMaxBytes,
		},
	}

	cfgPath := filepath.Join(dir, logConfigFileName)
	if raw, err := os.ReadFile(cfgPath); err == nil {
		var loaded LogConfig
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.MaxBytes > 0 {
				s.cfg.MaxBytes = loaded.MaxBytes
				if loaded.MaxMB > 0 {
					s.cfg.MaxMB = loaded.MaxMB
				} else {
					s.cfg.MaxMB = int(math.Max(1, math.Round(float64(loaded.MaxBytes)/(1024*1024))))
				}
			} else if loaded.MaxMB > 0 {
				s.cfg.MaxMB = loaded.MaxMB
				s.cfg.MaxBytes = int64(loaded.MaxMB) * 1024 * 1024
			}
			s.cfg.Enabled = loaded.Enabled
		}
	} else {
		// Seed initial config.json (optionally respecting override)
		if overrideMaxMB > 0 {
			s.cfg.MaxMB = overrideMaxMB
			s.cfg.MaxBytes = int64(overrideMaxMB) * 1024 * 1024
		}
		_ = s.saveConfigLocked()
	}

	if overrideMaxMB > 0 && s.cfg.MaxMB != overrideMaxMB {
		s.cfg.MaxMB = overrideMaxMB
		s.cfg.MaxBytes = int64(overrideMaxMB) * 1024 * 1024
		_ = s.saveConfigLocked()
	}

	// Clean up stale checkpoint temp file if any
	_ = os.Remove(filepath.Join(dir, logCheckpointFileName+".tmp"))
	if _, err := os.Stat(filepath.Join(dir, logCheckpointFileName)); err == nil {
		s.hasCheckpoint = true
	}

	// Mark any leftover "active" sessions from an abrupt exit as inactive on disk unless resumed later.
	s.totalBytes = s.computeDiskUsageLocked()
	_ = s.enforceQuotaLocked()
	s.totalBytes = s.computeDiskUsageLocked()
	return s, nil
}

// Dir returns the root log directory path.
func (s *LogStore) Dir() string {
	return s.dir
}

// Config returns a copy of the current LogConfig.
func (s *LogStore) Config() LogConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// IsEnabled reports whether raw 8111 logging is currently enabled.
func (s *LogStore) IsEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Enabled
}

// ActiveSessionID returns the currently open session ID, if any.
func (s *LogStore) ActiveSessionID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeID
}

// StartSession creates a new session directory and opens seg_0001.jsonl.
func (s *LogStore) StartSession(startedAt time.Time, mapID, mapName string, mirror bool, myTeam int, craft string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closeActiveHandleLocked(false, startedAt)

	id := makeSessionID(startedAt)
	sessDir := filepath.Join(s.sessionsDir, id)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		return "", err
	}

	nowMs := startedAt.UnixMilli()
	s.activeID = id
	s.resumedSession = false
	s.activeMeta = model.LiveLogSessionMeta{
		ID:          id,
		StartedAtMs: nowMs,
		UpdatedAtMs: nowMs,
		Active:      true,
		MapID:       mapID,
		MapName:     mapName,
		Mirror:      mirror,
		MyTeam:      myTeam,
		Craft:       craft,
		Segments:    1,
	}
	s.activeSegNum = 1
	s.activeSegName = formatSegName(1)
	s.activeSegSize = 0

	segPath := filepath.Join(sessDir, s.activeSegName)
	f, err := os.OpenFile(segPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		s.activeID = ""
		return "", err
	}
	s.activeFile = f
	_ = s.writeSessionMetaLocked(sessDir, s.activeMeta)
	s.lastMetaFlushAt = startedAt
	s.totalBytes = s.computeDiskUsageLocked()
	_ = s.enforceQuotaLocked()
	return id, nil
}

// ResumeSession re-attaches to an existing session directory after a server restart,
// opening its latest segment (or rotating to a new one if full).
func (s *LogStore) ResumeSession(sessionID string, now time.Time) (model.LiveLogSessionMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := sanitizeSessionID(sessionID)
	if err != nil {
		return model.LiveLogSessionMeta{}, err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	if st, err := os.Stat(sessDir); err != nil || !st.IsDir() {
		return model.LiveLogSessionMeta{}, fmt.Errorf("session %q not found", id)
	}

	s.closeActiveHandleLocked(false, now)

	meta := s.loadSessionMetaLocked(sessDir, id)
	segs := listSegments(sessDir)
	nextNum := 1
	var segName string
	var segSize int64
	if len(segs) > 0 {
		last := segs[len(segs)-1]
		lastNum := parseSegNum(last.name)
		if last.size < s.effectiveSegmentMaxLocked() {
			nextNum = lastNum
			segName = last.name
			segSize = last.size
		} else {
			nextNum = lastNum + 1
			segName = formatSegName(nextNum)
			segSize = 0
		}
	} else {
		segName = formatSegName(1)
	}

	f, err := os.OpenFile(filepath.Join(sessDir, segName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return model.LiveLogSessionMeta{}, err
	}

	meta.Active = true
	meta.EndedAtMs = 0
	meta.UpdatedAtMs = now.UnixMilli()
	meta.ResumedCount++
	if segSize == 0 {
		meta.Segments = len(segs) + 1
	} else {
		meta.Segments = len(segs)
	}
	meta.SizeBytes = dirSizeBytes(sessDir)

	s.activeID = id
	s.activeMeta = meta
	s.activeSegNum = nextNum
	s.activeSegName = segName
	s.activeSegSize = segSize
	s.activeFile = f
	s.resumedSession = true

	_ = s.writeSessionMetaLocked(sessDir, s.activeMeta)
	s.lastMetaFlushAt = now
	s.totalBytes = s.computeDiskUsageLocked()
	_ = s.enforceQuotaLocked()
	return s.activeMeta, nil
}

// AppendRecord writes a single compacted NDJSON line to the active session, rotating segments
// and enforcing the rolling storage quota automatically.
func (s *LogStore) AppendRecord(rec RawPollRecord, metaHint model.LiveLogSessionMeta) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.cfg.Enabled {
		return nil
	}
	if s.activeID == "" || s.activeFile == nil {
		return fmt.Errorf("no active log session")
	}

	rec.MapInfo = compactJSON(rec.MapInfo)
	rec.MapObj = compactJSON(rec.MapObj)
	rec.State = compactJSON(rec.State)
	rec.Indicators = compactJSON(rec.Indicators)
	rec.HudMsg = compactJSON(rec.HudMsg)

	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	rotated := false
	segMax := s.effectiveSegmentMaxLocked()
	if s.activeSegSize > 0 && s.activeSegSize+int64(len(line)) > segMax {
		if err := s.rotateSegmentLocked(); err != nil {
			return err
		}
		rotated = true
	}

	n, err := s.activeFile.Write(line)
	if err != nil {
		return err
	}
	written := int64(n)
	s.activeSegSize += written
	s.totalBytes += written

	// Update active session metadata
	if rec.TsMs > 0 {
		s.activeMeta.UpdatedAtMs = rec.TsMs
	} else {
		s.activeMeta.UpdatedAtMs = time.Now().UnixMilli()
	}
	if rec.Seq > s.activeMeta.LastSeq {
		s.activeMeta.LastSeq = rec.Seq
	}
	if rec.Kind == "" || rec.Kind == "tick" {
		s.activeMeta.TickCount++
	}
	if len(rec.HudMsg) > 0 {
		s.activeMeta.HudEventCount++
	}
	if metaHint.MapID != "" {
		s.activeMeta.MapID = metaHint.MapID
	} else if rec.MapID != "" {
		s.activeMeta.MapID = rec.MapID
	}
	if metaHint.MapName != "" {
		s.activeMeta.MapName = metaHint.MapName
	}
	if metaHint.MyTeam == 1 || metaHint.MyTeam == 2 {
		s.activeMeta.MyTeam = metaHint.MyTeam
		s.activeMeta.Mirror = metaHint.Mirror
	}
	if metaHint.Craft != "" {
		s.activeMeta.Craft = metaHint.Craft
	}
	if metaHint.HudClockSec > s.activeMeta.HudClockSec {
		s.activeMeta.HudClockSec = metaHint.HudClockSec
	} else if rec.HudClock > s.activeMeta.HudClockSec {
		s.activeMeta.HudClockSec = rec.HudClock
	}
	s.activeMeta.SizeBytes += written

	now := time.Now()
	needMetaFlush := rotated || len(rec.HudMsg) > 0 || rec.Kind != "" && rec.Kind != "tick" || now.Sub(s.lastMetaFlushAt) >= 2*time.Second
	if needMetaFlush {
		sessDir := filepath.Join(s.sessionsDir, s.activeID)
		_ = s.writeSessionMetaLocked(sessDir, s.activeMeta)
		s.lastMetaFlushAt = now
	}

	if rotated || s.totalBytes > s.cfg.MaxBytes {
		_ = s.enforceQuotaLocked()
	}
	return nil
}

func (s *LogStore) rotateSegmentLocked() error {
	if s.activeFile != nil {
		_ = s.activeFile.Close()
		s.activeFile = nil
	}
	sessDir := filepath.Join(s.sessionsDir, s.activeID)
	s.activeSegNum++
	s.activeSegName = formatSegName(s.activeSegNum)
	s.activeSegSize = 0
	f, err := os.OpenFile(filepath.Join(sessDir, s.activeSegName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	s.activeFile = f
	s.activeMeta.Segments = len(listSegments(sessDir))
	return nil
}

// CloseSession marks the active session as ended, writes final meta.json, and closes the file handle.
func (s *LogStore) CloseSession(reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = reason
	if s.activeID == "" {
		return nil
	}
	s.closeActiveHandleLocked(true, time.Now())
	return nil
}

// Close flushes meta.json and closes the open file handle WITHOUT marking the session ended
// or deleting active_match.json, so a restart can seamlessly resume it.
func (s *LogStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeActiveHandleLocked(false, time.Now())
	return nil
}

func (s *LogStore) closeActiveHandleLocked(markEnded bool, now time.Time) {
	if s.activeFile != nil {
		_ = s.activeFile.Close()
		s.activeFile = nil
	}
	if s.activeID == "" {
		return
	}
	sessDir := filepath.Join(s.sessionsDir, s.activeID)
	if _, err := os.Stat(sessDir); err == nil {
		s.activeMeta.UpdatedAtMs = now.UnixMilli()
		if markEnded {
			s.activeMeta.Active = false
			s.activeMeta.EndedAtMs = now.UnixMilli()
		}
		s.activeMeta.Segments = len(listSegments(sessDir))
		s.activeMeta.SizeBytes = dirSizeBytes(sessDir)
		_ = s.writeSessionMetaLocked(sessDir, s.activeMeta)
	}
	if markEnded {
		s.activeID = ""
		s.activeMeta = model.LiveLogSessionMeta{}
		s.activeSegNum = 0
		s.activeSegName = ""
		s.activeSegSize = 0
		s.resumedSession = false
	}
}

// SetResumedFlag updates the reported resumed flag in Status().
func (s *LogStore) SetResumedFlag(resumed bool) {
	s.mu.Lock()
	s.resumedSession = resumed
	s.mu.Unlock()
}

// SaveCheckpoint writes active_match.json atomically via temp file + rename.
func (s *LogStore) SaveCheckpoint(cp ActiveMatchCheckpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp.Version = 1
	if cp.SavedAtMs == 0 {
		cp.SavedAtMs = time.Now().UnixMilli()
	}
	data, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(s.dir, logCheckpointFileName+".tmp")
	dstPath := filepath.Join(s.dir, logCheckpointFileName)
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(dstPath)
		if err2 := os.Rename(tmpPath, dstPath); err2 != nil {
			_ = os.Remove(tmpPath)
			return err2
		}
	}
	s.hasCheckpoint = true
	return nil
}

// LoadCheckpoint reads active_match.json if it exists.
func (s *LogStore) LoadCheckpoint() (*ActiveMatchCheckpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dstPath := filepath.Join(s.dir, logCheckpointFileName)
	raw, err := os.ReadFile(dstPath)
	if err != nil {
		if os.IsNotExist(err) {
			s.hasCheckpoint = false
		}
		return nil, err
	}
	var cp ActiveMatchCheckpoint
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil, err
	}
	s.hasCheckpoint = true
	return &cp, nil
}

// ClearCheckpoint removes active_match.json.
func (s *LogStore) ClearCheckpoint() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dstPath := filepath.Join(s.dir, logCheckpointFileName)
	err := os.Remove(dstPath)
	s.hasCheckpoint = false
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// EnforceQuota immediately prunes oldest inactive sessions / closed segments to fit within MaxBytes.
func (s *LogStore) EnforceQuota() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enforceQuotaLocked()
}

func (s *LogStore) enforceQuotaLocked() error {
	total := s.computeDiskUsageLocked()
	s.totalBytes = total
	if s.cfg.MaxBytes <= 0 || total <= s.cfg.MaxBytes {
		return nil
	}

	entries := s.listSessionDirsLocked()
	// Sort oldest first: StartedAtMs asc, then directory name asc.
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].meta.StartedAtMs != entries[j].meta.StartedAtMs {
			return entries[i].meta.StartedAtMs < entries[j].meta.StartedAtMs
		}
		return entries[i].id < entries[j].id
	})

	nowMs := time.Now().UnixMilli()

	// Phase 1: Prune inactive sessions oldest-first.
	for _, entry := range entries {
		if total <= s.cfg.MaxBytes {
			break
		}
		if entry.id == s.activeID {
			continue
		}
		segs := listSegments(entry.path)
		if len(segs) == 0 {
			sz := dirSizeBytes(entry.path)
			if os.RemoveAll(entry.path) == nil {
				total -= sz
				s.prunedFiles++
				s.prunedBytes += sz
				s.lastPrunedAtMs = nowMs
			}
			continue
		}
		prunedHere := 0
		for _, seg := range segs {
			if total <= s.cfg.MaxBytes {
				break
			}
			if os.Remove(seg.path) == nil {
				total -= seg.size
				s.prunedFiles++
				s.prunedBytes += seg.size
				s.lastPrunedAtMs = nowMs
				prunedHere++
			}
		}
		remSegs := listSegments(entry.path)
		if len(remSegs) == 0 {
			sz := dirSizeBytes(entry.path)
			if os.RemoveAll(entry.path) == nil {
				total -= sz
				s.prunedBytes += sz
				s.lastPrunedAtMs = nowMs
			}
		} else if prunedHere > 0 {
			entry.meta.Segments = len(remSegs)
			entry.meta.PrunedSegments += prunedHere
			entry.meta.SizeBytes = dirSizeBytes(entry.path)
			_ = s.writeSessionMetaLocked(entry.path, entry.meta)
		}
	}

	// Phase 2: If still over budget, prune active session's oldest CLOSED segments (never the open file!).
	if total > s.cfg.MaxBytes && s.activeID != "" {
		sessDir := filepath.Join(s.sessionsDir, s.activeID)
		segs := listSegments(sessDir)
		prunedHere := 0
		for _, seg := range segs {
			if total <= s.cfg.MaxBytes {
				break
			}
			if seg.name == s.activeSegName {
				continue
			}
			if os.Remove(seg.path) == nil {
				total -= seg.size
				s.prunedFiles++
				s.prunedBytes += seg.size
				s.lastPrunedAtMs = nowMs
				prunedHere++
			}
		}
		if prunedHere > 0 {
			s.activeMeta.Segments = len(listSegments(sessDir))
			s.activeMeta.PrunedSegments += prunedHere
			s.activeMeta.SizeBytes = dirSizeBytes(sessDir)
			_ = s.writeSessionMetaLocked(sessDir, s.activeMeta)
		}
	}

	s.totalBytes = s.computeDiskUsageLocked()
	return nil
}

// UpdateConfig updates enabled/maxMB/maxBytes, persists config.json, and enforces the new quota immediately.
func (s *LogStore) UpdateConfig(enabled *bool, maxMB *int, maxBytes *int64) (model.LiveLogStatus, error) {
	s.mu.Lock()
	if enabled != nil {
		s.cfg.Enabled = *enabled
	}
	if maxBytes != nil && *maxBytes > 0 {
		s.cfg.MaxBytes = *maxBytes
		s.cfg.MaxMB = int(math.Max(1, math.Round(float64(*maxBytes)/(1024*1024))))
	} else if maxMB != nil {
		if *maxMB < MinLogMaxMB || *maxMB > MaxLogMaxMB {
			s.mu.Unlock()
			return model.LiveLogStatus{}, fmt.Errorf("maxMB must be between %d and %d", MinLogMaxMB, MaxLogMaxMB)
		}
		s.cfg.MaxMB = *maxMB
		s.cfg.MaxBytes = int64(*maxMB) * 1024 * 1024
	}
	if err := s.saveConfigLocked(); err != nil {
		s.mu.Unlock()
		return model.LiveLogStatus{}, err
	}
	_ = s.enforceQuotaLocked()
	s.mu.Unlock()
	return s.Status(), nil
}

// Status returns a complete snapshot of quota usage, configuration, and saved sessions (newest first).
func (s *LogStore) Status() model.LiveLogStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := s.listSessionDirsLocked()
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].meta.StartedAtMs != entries[j].meta.StartedAtMs {
			return entries[i].meta.StartedAtMs > entries[j].meta.StartedAtMs
		}
		return entries[i].id > entries[j].id
	})

	sessions := make([]model.LiveLogSessionMeta, 0, len(entries))
	for _, e := range entries {
		m := e.meta
		if e.id == s.activeID && s.activeFile != nil {
			m = s.activeMeta
			m.Active = true
			m.Segments = len(listSegments(e.path))
			m.SizeBytes = dirSizeBytes(e.path)
		} else {
			m.Active = false
			m.Segments = len(listSegments(e.path))
			m.SizeBytes = dirSizeBytes(e.path)
		}
		sessions = append(sessions, m)
	}

	used := s.computeDiskUsageLocked()
	s.totalBytes = used
	usedMB := math.Round(float64(used)/(1024*1024)*100) / 100
	pct := 0.0
	if s.cfg.MaxBytes > 0 {
		pct = math.Round(float64(used)/float64(s.cfg.MaxBytes)*1000) / 10
		if pct > 100 {
			pct = 100
		}
	}
	_, cpErr := os.Stat(filepath.Join(s.dir, logCheckpointFileName))
	s.hasCheckpoint = cpErr == nil

	return model.LiveLogStatus{
		Enabled:         s.cfg.Enabled,
		LogDir:          s.dir,
		MaxMB:           s.cfg.MaxMB,
		MaxBytes:        s.cfg.MaxBytes,
		UsedBytes:       used,
		UsedMB:          usedMB,
		UsagePct:        pct,
		SessionCount:    len(sessions),
		ActiveSessionID: s.activeID,
		ResumedSession:  s.resumedSession,
		HasCheckpoint:   s.hasCheckpoint,
		PrunedFiles:     s.prunedFiles,
		PrunedBytes:     s.prunedBytes,
		LastPrunedAtMs:  s.lastPrunedAtMs,
		Sessions:        sessions,
	}
}

// GetSessionMeta returns metadata for one session ID (supports "active" / "latest").
func (s *LogStore) GetSessionMeta(sessionID string) (model.LiveLogSessionMeta, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := s.resolveSessionIDLocked(sessionID)
	if err != nil {
		return model.LiveLogSessionMeta{}, "", err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	meta := s.loadSessionMetaLocked(sessDir, id)
	if id == s.activeID && s.activeFile != nil {
		meta = s.activeMeta
		meta.Active = true
	} else {
		meta.Active = false
	}
	meta.Segments = len(listSegments(sessDir))
	meta.SizeBytes = dirSizeBytes(sessDir)
	return meta, id, nil
}

// ReadSessionTailRecords returns raw records from sessionID with Seq > afterSeq.
func (s *LogStore) ReadSessionTailRecords(sessionID string, afterSeq int64, maxRecords int) ([]RawPollRecord, error) {
	s.mu.Lock()
	id, err := sanitizeSessionID(sessionID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	segs := listSegments(sessDir)
	s.mu.Unlock()

	if len(segs) == 0 {
		return nil, nil
	}

	var out []RawPollRecord
	for _, seg := range segs {
		recs, err := readSegmentRecords(seg.path, func(rec *RawPollRecord) bool {
			return rec.Seq > afterSeq
		})
		if err != nil {
			continue
		}
		for _, r := range recs {
			out = append(out, r)
			if maxRecords > 0 && len(out) >= maxRecords {
				return out, nil
			}
		}
	}
	return out, nil
}

// ReadSessionRecords reads up to limit records from a session (supports "active" / "latest", onlyHud, and tail).
func (s *LogStore) ReadSessionRecords(sessionID string, limit int, onlyHud bool, tail bool) (model.LiveLogSessionMeta, []RawPollRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 2000 {
		limit = 2000
	}

	s.mu.Lock()
	id, err := s.resolveSessionIDLocked(sessionID)
	if err != nil {
		s.mu.Unlock()
		return model.LiveLogSessionMeta{}, nil, err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	meta := s.loadSessionMetaLocked(sessDir, id)
	if id == s.activeID && s.activeFile != nil {
		meta = s.activeMeta
		meta.Active = true
	} else {
		meta.Active = false
	}
	segs := listSegments(sessDir)
	meta.Segments = len(segs)
	meta.SizeBytes = dirSizeBytes(sessDir)
	s.mu.Unlock()

	filter := func(rec *RawPollRecord) bool {
		if onlyHud {
			return len(rec.HudMsg) > 0
		}
		return true
	}

	if tail {
		var collected []RawPollRecord
		for i := len(segs) - 1; i >= 0 && len(collected) < limit; i-- {
			recs, err := readSegmentRecords(segs[i].path, filter)
			if err != nil || len(recs) == 0 {
				continue
			}
			need := limit - len(collected)
			if len(recs) > need {
				recs = recs[len(recs)-need:]
			}
			collected = append(recs, collected...)
		}
		return meta, collected, nil
	}

	var out []RawPollRecord
	for _, seg := range segs {
		recs, err := readSegmentRecords(seg.path, filter)
		if err != nil {
			continue
		}
		for _, r := range recs {
			out = append(out, r)
			if len(out) >= limit {
				return meta, out, nil
			}
		}
	}
	return meta, out, nil
}

// StreamSessionJSONL concatenates all segments of sessionID in ascending order to w.
func (s *LogStore) StreamSessionJSONL(sessionID string, w io.Writer) error {
	s.mu.Lock()
	id, err := s.resolveSessionIDLocked(sessionID)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	segs := listSegments(sessDir)
	s.mu.Unlock()

	for _, seg := range segs {
		f, err := os.Open(seg.path)
		if err != nil {
			continue
		}
		_, _ = io.Copy(w, f)
		_ = f.Close()
	}
	return nil
}

// DeleteSession deletes one session directory. If it is currently active, closes it and clears checkpoint.
func (s *LogStore) DeleteSession(sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := sanitizeSessionID(sessionID)
	if err != nil {
		return err
	}
	sessDir := filepath.Join(s.sessionsDir, id)
	if _, err := os.Stat(sessDir); err != nil {
		return fmt.Errorf("session %q not found", id)
	}
	if id == s.activeID {
		s.closeActiveHandleLocked(true, time.Now())
		_ = os.Remove(filepath.Join(s.dir, logCheckpointFileName))
		s.hasCheckpoint = false
	}
	if err := os.RemoveAll(sessDir); err != nil {
		return err
	}
	s.totalBytes = s.computeDiskUsageLocked()
	return nil
}

// ClearAll removes all saved sessions and active_match.json, preserving config.json.
func (s *LogStore) ClearAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closeActiveHandleLocked(true, time.Now())
	_ = os.Remove(filepath.Join(s.dir, logCheckpointFileName))
	s.hasCheckpoint = false

	entries, err := os.ReadDir(s.sessionsDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				_ = os.RemoveAll(filepath.Join(s.sessionsDir, e.Name()))
			}
		}
	}
	s.totalBytes = s.computeDiskUsageLocked()
	return nil
}

// --- Internal Helpers ---

type segFileInfo struct {
	name string
	path string
	size int64
}

type sessionDirEntry struct {
	id   string
	path string
	meta model.LiveLogSessionMeta
}

func (s *LogStore) saveConfigLocked() error {
	if s.cfg.MaxMB <= 0 {
		s.cfg.MaxMB = DefaultLogMaxMB
	}
	if s.cfg.MaxBytes <= 0 {
		s.cfg.MaxBytes = int64(s.cfg.MaxMB) * 1024 * 1024
	}
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, logConfigFileName), b, 0o644)
}

func (s *LogStore) effectiveSegmentMaxLocked() int64 {
	seg := s.segmentMaxBytes
	if seg <= 0 {
		seg = DefaultSegmentMaxBytes
	}
	if s.cfg.MaxBytes > 0 {
		dynCap := s.cfg.MaxBytes / 4
		if dynCap < 64*1024 {
			dynCap = 64 * 1024
		}
		if dynCap < seg {
			seg = dynCap
		}
	}
	return seg
}

func (s *LogStore) resolveSessionIDLocked(raw string) (string, error) {
	q := strings.TrimSpace(raw)
	switch strings.ToLower(q) {
	case "", "active":
		if s.activeID != "" {
			return s.activeID, nil
		}
		// Fall through to latest if no active session
		fallthrough
	case "latest":
		entries := s.listSessionDirsLocked()
		if len(entries) == 0 {
			return "", fmt.Errorf("no saved 8111 sessions")
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].meta.StartedAtMs != entries[j].meta.StartedAtMs {
				return entries[i].meta.StartedAtMs > entries[j].meta.StartedAtMs
			}
			return entries[i].id > entries[j].id
		})
		return entries[0].id, nil
	default:
		id, err := sanitizeSessionID(q)
		if err != nil {
			return "", err
		}
		if st, err := os.Stat(filepath.Join(s.sessionsDir, id)); err != nil || !st.IsDir() {
			return "", fmt.Errorf("session %q not found", id)
		}
		return id, nil
	}
}

func (s *LogStore) listSessionDirsLocked() []sessionDirEntry {
	dirEntries, err := os.ReadDir(s.sessionsDir)
	if err != nil {
		return nil
	}
	out := make([]sessionDirEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		id := de.Name()
		p := filepath.Join(s.sessionsDir, id)
		meta := s.loadSessionMetaLocked(p, id)
		out = append(out, sessionDirEntry{id: id, path: p, meta: meta})
	}
	return out
}

func (s *LogStore) loadSessionMetaLocked(sessDir, id string) model.LiveLogSessionMeta {
	meta := model.LiveLogSessionMeta{ID: id}
	if raw, err := os.ReadFile(filepath.Join(sessDir, logMetaFileName)); err == nil {
		_ = json.Unmarshal(raw, &meta)
		if meta.ID == "" {
			meta.ID = id
		}
	}
	if meta.StartedAtMs == 0 {
		if info, err := os.Stat(sessDir); err == nil {
			meta.StartedAtMs = info.ModTime().UnixMilli()
		}
	}
	return meta
}

func (s *LogStore) writeSessionMetaLocked(sessDir string, meta model.LiveLogSessionMeta) error {
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(sessDir, logMetaFileName), b, 0o644)
}

func (s *LogStore) computeDiskUsageLocked() int64 {
	var total int64
	for _, name := range []string{logConfigFileName, logCheckpointFileName} {
		if st, err := os.Stat(filepath.Join(s.dir, name)); err == nil && !st.IsDir() {
			total += st.Size()
		}
	}
	_ = filepath.WalkDir(s.sessionsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, iErr := d.Info(); iErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func listSegments(sessDir string) []segFileInfo {
	entries, err := os.ReadDir(sessDir)
	if err != nil {
		return nil
	}
	var segs []segFileInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "seg_") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		segs = append(segs, segFileInfo{
			name: name,
			path: filepath.Join(sessDir, name),
			size: info.Size(),
		})
	}
	sort.Slice(segs, func(i, j int) bool {
		ni, nj := parseSegNum(segs[i].name), parseSegNum(segs[j].name)
		if ni != nj {
			return ni < nj
		}
		return segs[i].name < segs[j].name
	})
	return segs
}

func parseSegNum(name string) int {
	trim := strings.TrimPrefix(name, "seg_")
	trim = strings.TrimSuffix(trim, ".jsonl")
	n, err := strconv.Atoi(trim)
	if err != nil {
		return 0
	}
	return n
}

func formatSegName(num int) string {
	return fmt.Sprintf("seg_%04d.jsonl", num)
}

func makeSessionID(t time.Time) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%s", t.UTC().Format("20060102_150405"), hex.EncodeToString(b[:]))
}

func sanitizeSessionID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "." || s == ".." {
		return "", fmt.Errorf("invalid session id")
	}
	if strings.ContainsAny(s, `/\`) {
		return "", fmt.Errorf("invalid session id")
	}
	base := filepath.Base(s)
	if base != s || base == "." || base == ".." {
		return "", fmt.Errorf("invalid session id")
	}
	return base, nil
}

func dirSizeBytes(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, iErr := d.Info(); iErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func compactJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return nil
	}
	return json.RawMessage(buf.Bytes())
}

func readSegmentRecords(path string, keep func(*RawPollRecord) bool) ([]RawPollRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 64*1024)
	var out []RawPollRecord
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && len(line) <= logMaxLineBytes {
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var rec RawPollRecord
				if json.Unmarshal(trimmed, &rec) == nil {
					if keep == nil || keep(&rec) {
						out = append(out, rec)
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return out, err
		}
	}
	return out, nil
}
