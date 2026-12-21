package decoder

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

// SaveAIAnalysis persists an external AI replay debrief to <cacheDir>/<replayId>.ai.json
// and updates <cacheDir>/<replayId>.meta.json with aiStatus="analyzed" metadata.
func SaveAIAnalysis(cacheDir string, analysis *model.ReplayAIAnalysis) error {
	if analysis == nil || strings.TrimSpace(analysis.ReplayID) == "" {
		return fmt.Errorf("replayId is required")
	}
	if cacheDir == "" {
		return fmt.Errorf("cacheDir is empty")
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	if analysis.GeneratedAt <= 0 {
		analysis.GeneratedAt = time.Now().UnixMilli()
	}
	if analysis.Author == "" {
		analysis.Author = "External AI · MCP"
	}
	for i := range analysis.Layers {
		if analysis.Layers[i].Scope == "" {
			analysis.Layers[i].Scope = "replay"
		}
		if analysis.Layers[i].Author == "" {
			analysis.Layers[i].Author = "mcp-agent"
		}
		if analysis.Layers[i].Opacity <= 0 {
			analysis.Layers[i].Opacity = 0.9
		}
		if analysis.Layers[i].Name == "" {
			analysis.Layers[i].Name = analysis.Layers[i].ID
		}
		analysis.Layers[i].UpdatedAt = analysis.GeneratedAt
	}

	aiPath := filepath.Join(cacheDir, analysis.ReplayID+".ai.json")
	data, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(aiPath, data, 0644); err != nil {
		return err
	}

	// Best-effort enrichment of cached .meta.json
	metaPath := filepath.Join(cacheDir, analysis.ReplayID+".meta.json")
	if raw, err := os.ReadFile(metaPath); err == nil {
		var meta model.ReplayMeta
		if json.Unmarshal(raw, &meta) == nil {
			meta.AIStatus = "analyzed"
			meta.AIGrade = analysis.Grade
			meta.AIHeadline = analysis.Headline
			meta.AIUpdatedAt = analysis.GeneratedAt
			meta.AIUserPrompt = ""
			if mData, mErr := json.Marshal(meta); mErr == nil {
				_ = os.WriteFile(metaPath, mData, 0644)
			}
		}
	}
	return nil
}

// LoadAIAnalysis loads <cacheDir>/<replayId>.ai.json if present.
func LoadAIAnalysis(cacheDir, replayID string) *model.ReplayAIAnalysis {
	if cacheDir == "" || replayID == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(cacheDir, replayID+".ai.json"))
	if err != nil {
		return nil
	}
	var out model.ReplayAIAnalysis
	if err := json.Unmarshal(raw, &out); err != nil || out.ReplayID == "" {
		return nil
	}
	return &out
}

// BuildAIBriefingPacket distills a full DecodedMatch into a compact, high-signal
// tactical briefing JSON packet suitable for external AI agents in a single MCP call.
func BuildAIBriefingPacket(m *model.DecodedMatch, bundle *model.NEMapBundle, userPrompt string) map[string]any {
	if m == nil {
		return map[string]any{}
	}

	// Determine earliest active timestamp so AI understands join-in-progress offsets
	firstActiveSec := m.Header.DurationS
	hasFocusTrack := false
	for _, tr := range m.Tracks {
		if tr.PlayerID == m.Review.PlayerID && len(tr.Points) > 0 {
			if !hasFocusTrack || tr.StartSec < firstActiveSec {
				firstActiveSec = tr.StartSec
				hasFocusTrack = true
			}
		}
	}
	if !hasFocusTrack {
		firstActiveSec = m.Header.DurationS
		for _, tr := range m.Tracks {
			if len(tr.Points) > 0 && tr.StartSec < firstActiveSec {
				firstActiveSec = tr.StartSec
			}
		}
	}
	if firstActiveSec >= m.Header.DurationS {
		firstActiveSec = 0
	}

	// Focus player sorties with compact keypoint trajectories
	sorties := make([]map[string]any, 0, 8)
	sortieIdx := 0
	for _, tr := range m.Tracks {
		if tr.PlayerID != m.Review.PlayerID || len(tr.Points) == 0 {
			continue
		}
		sortieIdx++
		p0 := tr.Points[0]
		pLast := tr.Points[len(tr.Points)-1]
		samples := sampleKeypoints(tr.Points, 10)
		sorties = append(sorties, map[string]any{
			"sortieIndex": sortieIdx,
			"craft":       tr.ModelName,
			"startSec":    round1(tr.StartSec),
			"endSec":      round1(tr.EndSec),
			"durationSec": round1(math.Max(0, tr.EndSec-tr.StartSec)),
			"spawnAltM":   round1(tr.SpawnAltM),
			"peakAltM":    round1(tr.PeakAltM),
			"maxSpeedKmh": round1(tr.MaxSpeedKmh),
			"spawnPos":    []float64{round2(p0.X), round2(p0.Z)},
			"endPos":      []float64{round2(pLast.X), round2(pLast.Z)},
			"keypoints":   samples, // [tSec, xKm, zKm, altM, spdKmh]
		})
	}

	// Focus player kills (all air/sam/naval/nuke, cap ground spam at 15)
	focusKills := make([]map[string]any, 0, 32)
	gndIncluded := 0
	for _, k := range m.Kills {
		if k.KillerID != m.Review.PlayerID {
			continue
		}
		if k.Category == "ground" {
			if gndIncluded >= 15 {
				continue
			}
			gndIncluded++
		}
		item := map[string]any{
			"tSec":         round1(k.TimeSec),
			"tFmt":         k.TimeFmt,
			"cat":          k.Category,
			"weapon":       k.Weapon,
			"killerCraft":  k.KillerModel,
			"victim":       k.VictimName,
			"victimModel":  k.VictimModel,
			"slantRangeKm": k.SlantRangeKm,
		}
		if k.HasKillerPos {
			item["killerPos"] = []float64{round2(k.KillerXKm), round2(k.KillerZKm), round1(k.KillerAltM)}
		}
		if k.HasVictimPos {
			item["victimPos"] = []float64{round2(k.VictimXKm), round2(k.VictimZKm), round1(k.VictimAltM)}
		}
		focusKills = append(focusKills, item)
	}

	// Focus player deaths with nearest NE threat context
	focusDeaths := make([]map[string]any, 0, len(m.Review.DeathsDetail))
	for _, d := range m.Review.DeathsDetail {
		item := map[string]any{
			"tSec":   round1(d.TimeSec),
			"tFmt":   d.TimeFmt,
			"cat":    d.Cat,
			"killer": d.Killer,
			"weapon": d.Weapon,
			"altM":   round1(d.AltM),
		}
		if d.XKm != 0 || d.ZKm != 0 {
			item["pos"] = []float64{round2(d.XKm), round2(d.ZKm)}
			if bundle != nil {
				if nearLbl, nearDist := nearestEnemyThreat(bundle, m.Review.Team, d.XKm, d.ZKm); nearLbl != "" {
					item["nearestEnemyThreat"] = fmt.Sprintf("%s (%.1f km)", nearLbl, nearDist)
				}
			}
		}
		focusDeaths = append(focusDeaths, item)
	}

	// Tracks indexed by player name/id for MVP trajectory summaries
	tracksByName := map[string][]model.FlightTrack{}
	for _, tr := range m.Tracks {
		key := strings.ToLower(tr.PlayerName)
		tracksByName[key] = append(tracksByName[key], tr)
	}

	summarizeMVPs := func(list []model.EnemyPlayerProfile, limit int) []map[string]any {
		out := make([]map[string]any, 0, min(limit, len(list)))
		for i, ep := range list {
			if i >= limit {
				break
			}
			entry := map[string]any{
				"name":         ep.Name,
				"score":        ep.Score,
				"airKills":     ep.AirKills,
				"groundKills":  ep.GroundKills,
				"navalKills":   ep.NavalKills,
				"deaths":       ep.Deaths,
				"crafts":       ep.Crafts,
				"topWeapons":   ep.TopWeapons,
				"peakAltM":     round1(ep.PeakAltM),
				"avgKillRngKm": ep.AvgKillRngKm,
				"playstyle":    ep.Playstyle,
			}
			if trs := tracksByName[strings.ToLower(ep.Name)]; len(trs) > 0 {
				var bestTr model.FlightTrack
				for _, tr := range trs {
					if len(tr.Points) > len(bestTr.Points) {
						bestTr = tr
					}
				}
				if len(bestTr.Points) > 0 {
					entry["primaryTrackSummary"] = map[string]any{
						"craft":     bestTr.ModelName,
						"startSec":  round1(bestTr.StartSec),
						"endSec":    round1(bestTr.EndSec),
						"spawnPos":  []float64{round2(bestTr.Points[0].X), round2(bestTr.Points[0].Z)},
						"keypoints": sampleKeypoints(bestTr.Points, 6),
					}
				}
			}
			out = append(out, entry)
		}
		return out
	}

	// Friendly MVPs
	friends := make([]model.PlayerStat, 0, len(m.Players))
	for _, p := range m.Players {
		if p.Team == m.Review.Team && p.PlayerID != m.Review.PlayerID {
			friends = append(friends, p)
		}
	}
	slices.SortFunc(friends, func(a, b model.PlayerStat) int { return b.Score - a.Score })
	friendlyMVPs := make([]map[string]any, 0, 2)
	for i := 0; i < len(friends) && i < 2; i++ {
		p := friends[i]
		friendlyMVPs = append(friendlyMVPs, map[string]any{
			"name":        p.Name,
			"score":       p.Score,
			"airKills":    p.AirKills,
			"groundKills": p.GroundKills,
			"navalKills":  p.NavalKills,
			"deaths":      p.Deaths,
			"crafts":      p.Crafts,
		})
	}

	// Ordnance summary
	ordCounts := map[string]int{}
	focusOrdWindows := make([]map[string]any, 0, 12)
	for _, o := range m.Ordnance {
		ordCounts[o.Kind]++
		if o.PlayerID == m.Review.PlayerID && len(focusOrdWindows) < 12 {
			focusOrdWindows = append(focusOrdWindows, map[string]any{
				"tSec":      round1(o.TimeSec),
				"kind":      o.Kind,
				"estWeapon": o.EstWeapon,
				"craft":     o.Craft,
				"altM":      round1(o.AltM),
				"spdKmh":    round1(o.SpeedKmh),
				"pos":       []float64{round2(o.XKm), round2(o.ZKm)},
			})
		}
	}

	packet := map[string]any{
		"match": map[string]any{
			"replayId":       m.Meta.ID,
			"fileName":       m.Meta.FileName,
			"mapId":          m.Header.MapID,
			"mapLabel":       m.Meta.MapLabel,
			"isMirror":       m.Header.IsMirror,
			"gameType":       m.Header.GameType,
			"durationS":      round1(m.Header.DurationS),
			"firstActiveSec": round1(firstActiveSec),
			"lateJoin":       m.Review.LateJoin,
			"outcome":        m.Review.Outcome,
			"team":           m.Review.Team,
			"teamWon":        m.Header.TeamWon,
			"score":          m.Review.Score,
			"scorePerMin":    round1(m.Review.ScorePerMin),
			"teamRank":       fmt.Sprintf("#%d/%d", m.Review.TeamRank, m.Review.TeamSize),
			"overallRank":    fmt.Sprintf("#%d/%d", m.Review.OverallRank, m.Review.TotalPlayers),
			"clientNotes":    m.ClientNotes,
		},
		"focusPlayer": map[string]any{
			"name":           m.Review.PlayerName,
			"team":           m.Review.Team,
			"airKills":       m.Review.AirKills,
			"groundKills":    m.Review.GroundKills,
			"samKills":       m.Review.SAMKills,
			"navalKills":     m.Review.NavalKills,
			"deaths":         m.Review.Deaths,
			"missileEvades":  m.Review.MissileEvades,
			"peakAltM":       round1(m.Review.PeakAltM),
			"maxSpeedKmh":    round1(m.Review.MaxSpeedKmh),
			"avgKillRangeKm": m.Review.AvgKillRangeKm,
			"maxKillRangeKm": m.Review.MaxKillRangeKm,
			"weaponKills":    m.Review.WeaponKills,
			"deathByCat":     m.Review.DeathByCat,
			"nukes":          m.Review.Nukes,
		},
		"sorties":      sorties,
		"focusKills":   focusKills,
		"focusDeaths":  focusDeaths,
		"enemyMvps": map[string]any{
			"topAir":          summarizeMVPs(m.Enemy.TopAirKillers, 3),
			"topGround":       summarizeMVPs(m.Enemy.TopGroundKillers, 3),
			"avgPeakAltM":     m.Enemy.AvgPeakAltM,
			"climbBearingDeg": m.Enemy.ClimbBearingDeg,
			"avgBvrLethalKm":  m.Enemy.AvgBVRLethalKm,
			"maxBvrLethalKm":  m.Enemy.MaxBVRLethalKm,
		},
		"friendlyMvps": friendlyMVPs,
		"ordnanceSummary": map[string]any{
			"counts":             ordCounts,
			"totalEvents":        len(m.Ordnance),
			"focusLaunchSamples": focusOrdWindows,
		},
		"hotspots":   m.Enemy.FurballHotspots,
		"matchNukes": m.Nukes,
		"publishInstructions": "Call MCP tool `replay_publish_analysis` (or POST /api/replays/" + m.Meta.ID + "/ai-analysis) with replayId, author, grade (e.g. 'A-'), headline, summary, keyTakeaways[], phases[{title,startSec,endSec,summary,focusX,focusZ}], deathReviews[{timeSec,killer,weapon,cause,fix,x,z}], enemyIntel[{name,role,strategy,counter}], nextMatchPlan[], annotations[{id,tSec,label,color,kind,x,z,note}], and layers[{id,name,visible,opacity,scope:'replay',shapes:[...]}].",
	}
	if strings.TrimSpace(userPrompt) != "" {
		packet["userPrompt"] = strings.TrimSpace(userPrompt)
	}
	return packet
}

func sampleKeypoints(pts []model.TrackPoint, maxN int) [][]float64 {
	if len(pts) == 0 || maxN <= 0 {
		return nil
	}
	// Filter out jump discontinuity duplicates if possible
	clean := make([]model.TrackPoint, 0, len(pts))
	for _, p := range pts {
		if !p.Jump {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		clean = pts
	}
	if len(clean) <= maxN {
		out := make([][]float64, len(clean))
		for i, p := range clean {
			out[i] = []float64{round1(p.T), round2(p.X), round2(p.Z), round1(p.Y), round1(p.SpeedKmh)}
		}
		return out
	}
	out := make([][]float64, maxN)
	for i := 0; i < maxN; i++ {
		idx := (i * (len(clean) - 1)) / (maxN - 1)
		p := clean[idx]
		out[i] = []float64{round1(p.T), round2(p.X), round2(p.Z), round1(p.Y), round1(p.SpeedKmh)}
	}
	return out
}

func nearestEnemyThreat(b *model.NEMapBundle, myTeam int, xKm, zKm float64) (string, float64) {
	bestDist := 1e9
	bestLbl := ""
	for _, s := range b.SAMs {
		if s.Team == myTeam {
			continue
		}
		d := math.Hypot(s.XKm-xKm, s.ZKm-zKm)
		if d < bestDist {
			bestDist = d
			bestLbl = s.Label
		}
	}
	for _, af := range b.Airfields {
		if !af.IsCarrier || af.Team == myTeam {
			continue
		}
		d := math.Hypot(af.XKm-xKm, af.ZKm-zKm)
		if d < bestDist {
			bestDist = d
			bestLbl = af.Label
		}
	}
	return bestLbl, bestDist
}
