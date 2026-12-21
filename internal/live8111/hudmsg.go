package live8111

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/model"
)

type wtHudMsgResp struct {
	Events []wtHudMsgItem `json:"events"`
	Damage []wtHudMsgItem `json:"damage"`
}

type wtHudMsgItem struct {
	ID     int    `json:"id"`
	Msg    string `json:"msg"`
	Sender string `json:"sender"`
	Enemy  bool   `json:"enemy"`
	Mode   string `json:"mode"`
	Time   int    `json:"time"`
}

type samSystemSpec struct {
	Canonical  string
	MatchKeys  []string // lowercase substrings matched against /hudmsg killer/target text
	BundleKeys []string // lowercase substrings matched against NEMapBundle SAM system/label/cover
	Team       int      // 1=REDFOR, 2=BLUFOR, 0=neutral/either
	MaxRangeKm float64
	IsLong     bool
}

var knownSamSystems = []samSystemSpec{
	// BLUFOR Long-Range & SHORAD
	{Canonical: "SAMP/T", MatchKeys: []string{"samp/t", "fsaf samp", "aster"}, BundleKeys: []string{"samp/t", "samp", "aster"}, Team: 2, MaxRangeKm: 48, IsLong: true},
	{Canonical: "Patriot", MatchKeys: []string{"patriot", "mim-104", "m903"}, BundleKeys: []string{"patriot", "mim-104"}, Team: 2, MaxRangeKm: 55, IsLong: true},
	{Canonical: "Type 03", MatchKeys: []string{"type 03", "chu-sam"}, BundleKeys: []string{"type 03", "chu-sam"}, Team: 2, MaxRangeKm: 40, IsLong: true},
	{Canonical: "IRIS-T SLM", MatchKeys: []string{"iris-t", "slm"}, BundleKeys: []string{"iris-t", "slm"}, Team: 2, MaxRangeKm: 40, IsLong: true},
	{Canonical: "ItO 90M", MatchKeys: []string{"ito 90m", "crotale"}, BundleKeys: []string{"ito 90", "crotale"}, Team: 2, MaxRangeKm: 15, IsLong: false},
	{Canonical: "FlaRakRad", MatchKeys: []string{"flarakrad", "flarakpz", "roland"}, BundleKeys: []string{"flarak", "roland"}, Team: 2, MaxRangeKm: 15, IsLong: false},
	{Canonical: "ADATS", MatchKeys: []string{"adats"}, BundleKeys: []string{"adats"}, Team: 2, MaxRangeKm: 12, IsLong: false},
	{Canonical: "NASAMS", MatchKeys: []string{"nasams", "slamraam", "spyder", "sky sabre"}, BundleKeys: []string{"nasams", "slamraam", "spyder", "sky sabre"}, Team: 2, MaxRangeKm: 20, IsLong: false},

	// REDFOR Long-Range & SHORAD
	{Canonical: "S-300", MatchKeys: []string{"s-300", "s300", "5p85", "30n6", "64n6"}, BundleKeys: []string{"s-300", "s300"}, Team: 1, MaxRangeKm: 55, IsLong: true},
	{Canonical: "Buk-M3", MatchKeys: []string{"buk-m3", "buk", "9a317", "9s36"}, BundleKeys: []string{"buk"}, Team: 1, MaxRangeKm: 42, IsLong: true},
	{Canonical: "HQ-11", MatchKeys: []string{"hq11", "hq-11"}, BundleKeys: []string{"hq11", "hq-11", "hq"}, Team: 1, MaxRangeKm: 22, IsLong: false},
	{Canonical: "HQ-17", MatchKeys: []string{"hq17", "hq-17", "tor-m1", "tor m1"}, BundleKeys: []string{"hq17", "hq-17", "tor"}, Team: 1, MaxRangeKm: 18, IsLong: false},
	{Canonical: "CS/SA5", MatchKeys: []string{"cs/sa5", "cssa5"}, BundleKeys: []string{"cs/sa5", "sa5"}, Team: 1, MaxRangeKm: 15, IsLong: false},
	{Canonical: "Pantsir-S1", MatchKeys: []string{"pantsir"}, BundleKeys: []string{"pantsir"}, Team: 1, MaxRangeKm: 20, IsLong: false},
	{Canonical: "2S6", MatchKeys: []string{"2s6", "tunguska"}, BundleKeys: []string{"2s6", "tunguska"}, Team: 1, MaxRangeKm: 13, IsLong: false},
}

func matchSamSystem(text string) (samSystemSpec, bool) {
	low := strings.ToLower(strings.TrimSpace(text))
	if low == "" {
		return samSystemSpec{}, false
	}
	for _, spec := range knownSamSystems {
		for _, k := range spec.MatchKeys {
			if strings.Contains(low, k) {
				return spec, true
			}
		}
	}
	return samSystemSpec{}, false
}

// isMunitionTarget distinguishes War Thunder SAM munition interceptions
// (e.g. "weapons/cn_ld10/short", "920mm_9m723", "380mm_aster_30") from player aircraft kills.
func isMunitionTarget(target string) bool {
	t := strings.TrimSpace(target)
	low := strings.ToLower(t)
	if low == "" {
		return false
	}
	if strings.HasPrefix(low, "weapons/") {
		return true
	}
	// Player kills almost always end with "(Aircraft Name)".
	if strings.HasSuffix(t, ")") && strings.Contains(t, "(") {
		return false
	}
	if strings.Contains(low, "mm_") || strings.Contains(low, "agm_") || strings.Contains(low, "aim_") ||
		strings.Contains(low, "kh_") || strings.Contains(low, "gbu_") || strings.Contains(low, "jsow") ||
		strings.Contains(low, "aster") || strings.Contains(low, "atacms") || strings.Contains(low, "iskander") ||
		strings.Contains(low, "ld10") || strings.Contains(low, "9m723") || strings.Contains(low, "5v55") ||
		strings.Contains(low, "mgm_140") {
		return true
	}
	return false
}

// formatWeaponToken converts raw War Thunder /hudmsg weapon tokens into clean tactical labels.
func formatWeaponToken(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(low, "cn_ld10") || strings.Contains(low, "ld_10"):
		return "LD-10"
	case strings.Contains(low, "agm_154"):
		return "AGM-154 JSOW"
	case strings.Contains(low, "agm_88"):
		return "AGM-88 HARM"
	case strings.Contains(low, "kh_31"):
		return "Kh-31P/PD"
	case strings.Contains(low, "kh_38"):
		return "Kh-38"
	case strings.Contains(low, "kh_59"):
		return "Kh-59"
	case strings.Contains(low, "kd_88") || strings.Contains(low, "kd88"):
		return "KD-88"
	case strings.Contains(low, "aim_120"):
		return "AIM-120"
	case strings.Contains(low, "pl_15"):
		return "PL-15"
	case strings.Contains(low, "r_77"):
		return "R-77"
	case strings.Contains(low, "gbu_39"):
		return "GBU-39 SDB"
	case strings.Contains(low, "gbu_53"):
		return "GBU-53"
	case strings.Contains(low, "gbu_"):
		return "GBU"
	case strings.Contains(low, "9m723"):
		return "9M723 Iskander"
	case strings.Contains(low, "mgm_140"):
		return "MGM-140 ATACMS"
	case strings.Contains(low, "aster_30"):
		return "Aster 30"
	case strings.Contains(low, "5v55"):
		return "5V55R"
	}
	s := strings.TrimPrefix(raw, "weapons/")
	s = strings.TrimSuffix(s, "/short")
	s = strings.TrimSuffix(s, "/name")
	return s
}

func splitVictimCraft(raw string) (victim, craft string) {
	s := strings.TrimSpace(raw)
	idx := strings.LastIndex(s, "(")
	if idx > 0 && strings.HasSuffix(s, ")") {
		victim = strings.TrimSpace(s[:idx])
		craft = strings.TrimSpace(s[idx+1 : len(s)-1])
		return victim, craft
	}
	return s, ""
}

type parsedHudDamage struct {
	Kind      string // sam_kill_air | sam_intercept | sam_destroyed
	Component string // radar | launcher | cover | ""
	Sam       samSystemSpec
	Actor     string
	Target    string
	Victim    string
	Craft     string
	RawKiller string
}

// classifyDestroyedSamComponent classifies a destroyed SAM target line into
// "radar", "launcher", or "cover".
func classifyDestroyedSamComponent(target string, spec samSystemSpec) string {
	if !spec.IsLong {
		return "cover"
	}
	low := strings.ToLower(strings.TrimSpace(target))
	for _, tok := range []string{"radar", "fcs", "arabel", "trk", "search", "30n6", "64n6", "9s36", "m901", "command", "control"} {
		if strings.Contains(low, tok) {
			return "radar"
		}
	}
	for _, tok := range []string{"launcher", "telar", "tel", "m903", "5p85"} {
		if strings.Contains(low, tok) {
			return "launcher"
		}
	}
	return "radar"
}

// ParseHudDamageLine parses a single War Thunder /hudmsg damage message string.
// Returns (parsed, true) only for SAM air kills, SAM munition interceptions, and enemy SAM destructions.
func ParseHudDamageLine(msg string) (parsedHudDamage, bool) {
	clean := strings.TrimSpace(msg)
	if clean == "" {
		return parsedHudDamage{}, false
	}

	if idx := strings.Index(clean, " shot down "); idx > 0 {
		killer := strings.TrimSpace(clean[:idx])
		target := strings.TrimSpace(clean[idx+len(" shot down "):])
		if sam, ok := matchSamSystem(killer); ok {
			if isMunitionTarget(target) {
				return parsedHudDamage{
					Kind:      "sam_intercept",
					Sam:       sam,
					Actor:     killer,
					Target:    formatWeaponToken(target),
					RawKiller: killer,
				}, true
			}
			victim, craft := splitVictimCraft(target)
			return parsedHudDamage{
				Kind:      "sam_kill_air",
				Sam:       sam,
				Actor:     killer,
				Target:    target,
				Victim:    victim,
				Craft:     craft,
				RawKiller: killer,
			}, true
		}
		return parsedHudDamage{}, false
	}

	if idx := strings.Index(clean, " destroyed "); idx > 0 {
		actor := strings.TrimSpace(clean[:idx])
		target := strings.TrimSpace(clean[idx+len(" destroyed "):])
		if sam, ok := matchSamSystem(target); ok {
			return parsedHudDamage{
				Kind:      "sam_destroyed",
				Component: classifyDestroyedSamComponent(target, sam),
				Sam:       sam,
				Actor:     actor,
				Target:    target,
			}, true
		}
	}

	return parsedHudDamage{}, false
}

// friendlyBlipTracker monitors friendly & player aircraft blips across 250ms ticks
// to geolocate sudden disappearances caused by enemy SAM kills.
type trackedFriendlyBlip struct {
	xKm, zKm   float64
	isPlayer   bool
	missTicks  int
	lastSeenAt time.Time
}

type vanishedFriendlyBlip struct {
	xKm, zKm   float64
	isPlayer   bool
	vanishedAt time.Time
	used       bool
}

type friendlyBlipTracker struct {
	active   []trackedFriendlyBlip
	vanished []vanishedFriendlyBlip
}

func (ft *friendlyBlipTracker) reset() {
	ft.active = nil
	ft.vanished = nil
}

func isFriendlyAirObj(o model.LiveObj) bool {
	if o.Side != "player" && o.Side != "friendly" && o.Side != "squad" {
		return false
	}
	switch o.Category {
	case "player", "air_fighter", "air_attacker", "air_bomber", "air_heli":
		return true
	}
	return false
}

// Update advances the blip tracker with the latest live objects and returns any newly vanished blips.
func (ft *friendlyBlipTracker) Update(objs []model.LiveObj, now time.Time) {
	type curPos struct {
		xKm, zKm float64
		isPlayer bool
		matched  bool
	}
	var current []curPos
	for _, o := range objs {
		if !isFriendlyAirObj(o) {
			continue
		}
		if o.XKm == 0 && o.ZKm == 0 {
			continue
		}
		current = append(current, curPos{
			xKm:      o.XKm,
			zKm:      o.ZKm,
			isPlayer: o.Category == "player",
		})
	}

	var nextActive []trackedFriendlyBlip
	for _, prev := range ft.active {
		bestIdx := -1
		bestDist := 2.8 // Max realistic 250ms–500ms movement (Mach 2 ~ 0.17 km/250ms)
		for i := range current {
			if current[i].matched {
				continue
			}
			if prev.isPlayer != current[i].isPlayer {
				continue
			}
			d := math.Hypot(current[i].xKm-prev.xKm, current[i].zKm-prev.zKm)
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			current[bestIdx].matched = true
			nextActive = append(nextActive, trackedFriendlyBlip{
				xKm:        current[bestIdx].xKm,
				zKm:        current[bestIdx].zKm,
				isPlayer:   prev.isPlayer,
				missTicks:  0,
				lastSeenAt: now,
			})
		} else {
			prev.missTicks++
			// Player teleport (respawn at airfield) or 2 missed ticks -> vanished!
			if prev.isPlayer || prev.missTicks >= 2 {
				ft.vanished = append(ft.vanished, vanishedFriendlyBlip{
					xKm:        prev.xKm,
					zKm:        prev.zKm,
					isPlayer:   prev.isPlayer,
					vanishedAt: prev.lastSeenAt,
				})
			} else {
				nextActive = append(nextActive, prev)
			}
		}
	}

	for _, c := range current {
		if !c.matched {
			nextActive = append(nextActive, trackedFriendlyBlip{
				xKm:        c.xKm,
				zKm:        c.zKm,
				isPlayer:   c.isPlayer,
				missTicks:  0,
				lastSeenAt: now,
			})
		}
	}
	ft.active = nextActive

	// Prune vanished blips older than 6 seconds.
	kept := ft.vanished[:0]
	for _, v := range ft.vanished {
		if !v.used && now.Sub(v.vanishedAt) <= 6*time.Second {
			kept = append(kept, v)
		}
	}
	ft.vanished = kept
}

func (ft *friendlyBlipTracker) consumeNearestVanished(bundle *model.NEMapBundle, enemyTeam int, sam samSystemSpec, now time.Time) (xKm, zKm float64, isPlayer, ok bool) {
	bestIdx := -1
	bestScore := math.MaxFloat64
	for i := range ft.vanished {
		v := &ft.vanished[i]
		if v.used || now.Sub(v.vanishedAt) > 5*time.Second {
			continue
		}
		// Prefer vanished blip closest to a matching enemy SAM site (or newest if no bundle).
		score := now.Sub(v.vanishedAt).Seconds()
		if bundle != nil {
			_, _, distKm, matched := findNearestMatchingSamSite(bundle, enemyTeam, sam, v.xKm, v.zKm)
			if matched {
				if distKm > sam.MaxRangeKm+18 {
					continue
				}
				score = distKm
			}
		}
		if score < bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return 0, 0, false, false
	}
	v := &ft.vanished[bestIdx]
	v.used = true
	return v.xKm, v.zKm, v.isPlayer, true
}

func samSiteMatchesSpec(s model.SamSite, spec samSystemSpec) bool {
	hay := strings.ToLower(s.System + " " + s.Label + " " + s.CoverDesc)
	for _, k := range spec.BundleKeys {
		if strings.Contains(hay, k) {
			return true
		}
	}
	return false
}

// enemyGroundBlipTracker monitors spotted enemy AA/radar blips across 250ms ticks
// to attribute destroyed SAM components directly to the site whose blip vanished.
type trackedEnemyGroundBlip struct {
	xKm, zKm   float64
	missTicks  int
	lastSeenAt time.Time
}

type vanishedEnemyGroundBlip struct {
	xKm, zKm   float64
	vanishedAt time.Time
	used       bool
}

type enemyGroundBlipTracker struct {
	active   []trackedEnemyGroundBlip
	vanished []vanishedEnemyGroundBlip
}

func (et *enemyGroundBlipTracker) reset() {
	et.active = nil
	et.vanished = nil
}

func isEnemySamBlip(o model.LiveObj) bool {
	if o.Side != "enemy" {
		return false
	}
	return o.Category == "aa" || o.Category == "radar"
}

func (et *enemyGroundBlipTracker) Update(objs []model.LiveObj, now time.Time) {
	type curPos struct {
		xKm, zKm float64
		matched  bool
	}
	var current []curPos
	for _, o := range objs {
		if !isEnemySamBlip(o) || (o.XKm == 0 && o.ZKm == 0) {
			continue
		}
		current = append(current, curPos{xKm: o.XKm, zKm: o.ZKm})
	}

	var nextActive []trackedEnemyGroundBlip
	for _, prev := range et.active {
		bestIdx := -1
		bestDist := 0.6 // Ground SAM units stay anchored on pads (tight 600m match radius)
		for i := range current {
			if current[i].matched {
				continue
			}
			d := math.Hypot(current[i].xKm-prev.xKm, current[i].zKm-prev.zKm)
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			current[bestIdx].matched = true
			nextActive = append(nextActive, trackedEnemyGroundBlip{
				xKm:        current[bestIdx].xKm,
				zKm:        current[bestIdx].zKm,
				missTicks:  0,
				lastSeenAt: now,
			})
		} else {
			prev.missTicks++
			if prev.missTicks >= 2 {
				et.vanished = append(et.vanished, vanishedEnemyGroundBlip{
					xKm:        prev.xKm,
					zKm:        prev.zKm,
					vanishedAt: prev.lastSeenAt,
				})
			} else {
				nextActive = append(nextActive, prev)
			}
		}
	}

	for _, c := range current {
		if !c.matched {
			nextActive = append(nextActive, trackedEnemyGroundBlip{
				xKm:        c.xKm,
				zKm:        c.zKm,
				missTicks:  0,
				lastSeenAt: now,
			})
		}
	}
	et.active = nextActive

	kept := et.vanished[:0]
	for _, v := range et.vanished {
		if !v.used && now.Sub(v.vanishedAt) <= 6*time.Second {
			kept = append(kept, v)
		}
	}
	et.vanished = kept
}

func (et *enemyGroundBlipTracker) consumeNearestVanishedForSam(bundle *model.NEMapBundle, enemyTeam int, spec samSystemSpec, now time.Time) (site model.SamSite, ok bool) {
	if bundle == nil {
		return model.SamSite{}, false
	}
	bestIdx := -1
	bestDist := 1.25
	var bestSite model.SamSite
	for i := range et.vanished {
		v := &et.vanished[i]
		if v.used || now.Sub(v.vanishedAt) > 6*time.Second {
			continue
		}
		s, _, distKm, matched := findNearestMatchingSamSite(bundle, enemyTeam, spec, v.xKm, v.zKm)
		if matched && distKm <= bestDist {
			bestDist = distKm
			bestIdx = i
			bestSite = s
		}
	}
	if bestIdx < 0 {
		return model.SamSite{}, false
	}
	et.vanished[bestIdx].used = true
	return bestSite, true
}

type samDamageRec struct {
	radarsKilled    int
	launchersKilled int
	coverKilled     int
	lastActiveSec   int
	lastEvent       string
	confidence      string
	revivedAtSec    int
}

type sysKillRec struct {
	radarsKilled    int
	launchersKilled int
	coverKilled     int
}

func countSiteComponents(s model.SamSite) (radars, launchers, cover int) {
	for _, sub := range s.Subs {
		switch strings.ToUpper(strings.TrimSpace(sub.Role)) {
		case "T", "S":
			radars++
		case "L":
			launchers++
		case "C":
			cover++
		}
	}
	if radars == 0 {
		radars = 1
	}
	if cover == 0 && s.CoverCount > 0 {
		cover = s.CoverCount
	}
	return radars, launchers, cover
}

func isSamSiteSpottedLive(s model.SamSite, objs []model.LiveObj) bool {
	for _, o := range objs {
		if !isEnemySamBlip(o) {
			continue
		}
		if math.Hypot(o.XKm-s.XKm, o.ZKm-s.ZKm) <= 0.95 {
			return true
		}
		for _, sub := range s.Subs {
			ux := s.XKm + sub.DxM/1000.0
			uz := s.ZKm + sub.DzM/1000.0
			if math.Hypot(o.XKm-ux, o.ZKm-uz) <= 0.35 {
				return true
			}
		}
	}
	return false
}

func buildSamStatuses(
	bundle *model.NEMapBundle,
	enemyTeam int,
	objs []model.LiveObj,
	hotSams map[string]model.LiveHotSam,
	samDamage map[string]*samDamageRec,
) map[string]model.LiveSamStatus {
	if bundle == nil || (enemyTeam != 1 && enemyTeam != 2) {
		return nil
	}
	out := make(map[string]model.LiveSamStatus, len(bundle.SAMs))
	for _, s := range bundle.SAMs {
		if s.Team != enemyTeam {
			continue
		}
		radTot, telTot, covTot := countSiteComponents(s)
		dmg := samDamage[s.Key]
		hot, hasHot := hotSams[s.Key]
		spotted := isSamSiteSpottedLive(s, objs)

		st := model.LiveSamStatus{
			SiteKey:        s.Key,
			SiteLabel:      s.Label,
			System:         s.System,
			Grid:           formatSamGrid(s),
			XKm:            round4(s.XKm),
			ZKm:            round4(s.ZKm),
			RadarsTotal:    radTot,
			LaunchersTotal: telTot,
			CoverTotal:     covTot,
			SpottedLive:    spotted,
		}
		if dmg != nil {
			st.RadarsKilled = dmg.radarsKilled
			st.LaunchersKilled = dmg.launchersKilled
			st.CoverKilled = dmg.coverKilled
			st.LastActiveSec = dmg.lastActiveSec
			st.LastEvent = dmg.lastEvent
			st.Confidence = dmg.confidence
		}
		if hasHot {
			st.Kills = hot.Kills
			st.Intercepts = hot.Intercepts
			if hot.LastTimeSec > st.LastActiveSec {
				st.LastActiveSec = hot.LastTimeSec
			}
			if st.Confidence == "" {
				st.Confidence = hot.Confidence
			}
		}

		// Determine canonical liveness status
		switch {
		case st.RadarsTotal > 0 && st.RadarsKilled >= st.RadarsTotal && (dmg == nil || dmg.revivedAtSec == 0 || dmg.revivedAtSec < dmg.lastActiveSec):
			st.Status = "dead"
		case st.Kills > 0 || st.Intercepts > 0:
			st.Status = "hot"
		case st.RadarsKilled > 0 || st.LaunchersKilled > 0 || st.CoverKilled > 0:
			st.Status = "degraded"
		case spotted:
			st.Status = "alive"
		default:
			st.Status = "unknown"
		}
		if st.Confidence == "" && spotted {
			st.Confidence = "high"
		}
		out[s.Key] = st
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatSamGrid(s model.SamSite) string {
	if s.Grid == "" {
		return ""
	}
	if s.Keypad > 0 {
		return fmt.Sprintf("%s-KP%d", s.Grid, s.Keypad)
	}
	return s.Grid
}

func buildSamSystemSummary(
	statuses map[string]model.LiveSamStatus,
	sysKills map[string]*sysKillRec,
) []model.LiveSamSystemSummary {
	if len(statuses) == 0 && len(sysKills) == 0 {
		return nil
	}
	bySys := map[string]*model.LiveSamSystemSummary{}
	order := make([]string, 0, 6)
	ensure := func(name string) *model.LiveSamSystemSummary {
		if name == "" {
			name = "SAM"
		}
		if cur, ok := bySys[name]; ok {
			return cur
		}
		entry := &model.LiveSamSystemSummary{System: name}
		bySys[name] = entry
		order = append(order, name)
		return entry
	}

	// Deterministic site counts + attributed kills
	for _, st := range statuses {
		entry := ensure(st.System)
		entry.SitesTotal++
		switch st.Status {
		case "hot":
			entry.HotCount++
		case "alive":
			entry.AliveCount++
		case "degraded":
			entry.DegradedCount++
		case "dead":
			entry.DeadCount++
		}
		entry.RadarsKilled += st.RadarsKilled
		entry.LaunchersKilled += st.LaunchersKilled
		entry.CoverKilled += st.CoverKilled
	}

	// Merge global /hudmsg attrition (including unattributed & backfill kills)
	for sysName, rec := range sysKills {
		if rec == nil {
			continue
		}
		entry := ensure(sysName)
		if rec.radarsKilled > entry.RadarsKilled {
			entry.RadarsKilled = rec.radarsKilled
		}
		if rec.launchersKilled > entry.LaunchersKilled {
			entry.LaunchersKilled = rec.launchersKilled
		}
		if rec.coverKilled > entry.CoverKilled {
			entry.CoverKilled = rec.coverKilled
		}
	}

	out := make([]model.LiveSamSystemSummary, 0, len(order))
	for _, name := range order {
		out = append(out, *bySys[name])
	}
	// Stable sort by SitesTotal desc, then name asc
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].SitesTotal > out[i].SitesTotal || (out[j].SitesTotal == out[i].SitesTotal && out[j].System < out[i].System) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func findNearestMatchingSamSite(bundle *model.NEMapBundle, enemyTeam int, spec samSystemSpec, xKm, zKm float64) (site model.SamSite, secondDistKm, distKm float64, ok bool) {
	if bundle == nil {
		return model.SamSite{}, math.MaxFloat64, math.MaxFloat64, false
	}
	bestDist := math.MaxFloat64
	secondDist := math.MaxFloat64
	var best model.SamSite
	found := false

	for _, s := range bundle.SAMs {
		if enemyTeam != 0 && s.Team != enemyTeam {
			continue
		}
		if !samSiteMatchesSpec(s, spec) {
			continue
		}
		d := math.Hypot(s.XKm-xKm, s.ZKm-zKm)
		if d < bestDist {
			secondDist = bestDist
			bestDist = d
			best = s
			found = true
		} else if d < secondDist {
			secondDist = d
		}
	}
	return best, secondDist, bestDist, found
}

// ComputeLiveSPI calculates exact meter offset and cardinal bearing from the player's
// live in-game point_of_interest (SPI) crosshair to the nearest enemy SAM pad and sub-unit.
func ComputeLiveSPI(bundle *model.NEMapBundle, myTeam int, spiXKm, spiZKm, mapMinKm, mapSpanKm float64) *model.LiveSPI {
	spi := &model.LiveSPI{
		XKm:     round4(spiXKm),
		ZKm:     round4(spiZKm),
		Grid:    formatGridKeypadGo(spiXKm, spiZKm, mapMinKm, mapSpanKm),
		Quality: "free",
	}
	if bundle == nil {
		return spi
	}
	enemyTeam := 0
	if myTeam == 1 {
		enemyTeam = 2
	} else if myTeam == 2 {
		enemyTeam = 1
	}

	bestDistKm := math.MaxFloat64
	bestKind := ""
	var bestSam *model.SamSite
	var bestAew *model.AewRadar
	var bestBase *model.BaseTarget

	for i := range bundle.SAMs {
		s := &bundle.SAMs[i]
		if enemyTeam != 0 && s.Team != enemyTeam {
			continue
		}
		d := math.Hypot(spiXKm-s.XKm, spiZKm-s.ZKm)
		if d < bestDistKm {
			bestDistKm = d
			bestKind = "sam"
			bestSam = s
			bestAew = nil
			bestBase = nil
		}
	}
	for i := range bundle.AEWs {
		r := &bundle.AEWs[i]
		if enemyTeam != 0 && r.Team != enemyTeam {
			continue
		}
		d := math.Hypot(spiXKm-r.XKm, spiZKm-r.ZKm)
		if d < bestDistKm {
			bestDistKm = d
			bestKind = "aew"
			bestSam = nil
			bestAew = r
			bestBase = nil
		}
	}
	for i := range bundle.Bases {
		b := &bundle.Bases[i]
		if enemyTeam != 0 && b.Team != enemyTeam {
			continue
		}
		d := math.Hypot(spiXKm-b.XKm, spiZKm-b.ZKm)
		if d < bestDistKm {
			bestDistKm = d
			bestKind = "base"
			bestSam = nil
			bestAew = nil
			bestBase = b
		}
	}

	if bestKind == "" {
		return spi
	}

	refXKm := 0.0
	refZKm := 0.0
	switch bestKind {
	case "sam":
		spi.TargetKey = bestSam.Key
		spi.TargetLabel = bestSam.Label
		spi.TargetKind = "sam"
		spi.TargetXKm = round4(bestSam.XKm)
		spi.TargetZKm = round4(bestSam.ZKm)
		refXKm, refZKm = bestSam.XKm, bestSam.ZKm

		// Check exact SAM sub-unit offsets (T=TRK, S=SRC, L=TEL, C=SHORAD) when within 1.5 km of the pad.
		if bestDistKm <= 1.5 && len(bestSam.Subs) > 0 {
			bestSubDist := math.MaxFloat64
			var bestSub model.SubUnitOffset
			for _, sub := range bestSam.Subs {
				ux := bestSam.XKm + sub.DxM/1000.0
				uz := bestSam.ZKm + sub.DzM/1000.0
				d := math.Hypot(spiXKm-ux, spiZKm-uz)
				if d < bestSubDist {
					bestSubDist = d
					bestSub = sub
				}
			}
			refXKm = bestSam.XKm + bestSub.DxM/1000.0
			refZKm = bestSam.ZKm + bestSub.DzM/1000.0
			spi.SubRole = bestSub.Role
			spi.SubLabel = formatSubRoleLabel(bestSub.Role)
			spi.SubXKm = round4(refXKm)
			spi.SubZKm = round4(refZKm)
		}
	case "aew":
		spi.TargetKey = bestAew.Key
		spi.TargetLabel = bestAew.Label
		spi.TargetKind = "aew"
		spi.TargetXKm = round4(bestAew.XKm)
		spi.TargetZKm = round4(bestAew.ZKm)
		refXKm, refZKm = bestAew.XKm, bestAew.ZKm
	case "base":
		spi.TargetKey = bestBase.Key
		spi.TargetLabel = bestBase.Label
		spi.TargetKind = "base"
		spi.TargetXKm = round4(bestBase.XKm)
		spi.TargetZKm = round4(bestBase.ZKm)
		refXKm, refZKm = bestBase.XKm, bestBase.ZKm
	}

	dxM := (spiXKm - refXKm) * 1000.0
	dzM := (spiZKm - refZKm) * 1000.0
	distM := math.Hypot(dxM, dzM)
	brg := math.Mod(math.Atan2(dxM, dzM)*180.0/math.Pi+360.0, 360.0)

	spi.DxM = round1(dxM)
	spi.DzM = round1(dzM)
	spi.DistM = round1(distM)
	spi.BearingDeg = round1(brg)
	spi.BearingCard = cardinal8(brg)

	switch {
	case distM <= 25:
		spi.Quality = "dead_on"
	case distM <= 100:
		spi.Quality = "close"
	case distM <= 1500:
		spi.Quality = "offset"
	default:
		spi.Quality = "free"
	}
	return spi
}

func formatSubRoleLabel(role string) string {
	switch strings.ToUpper(strings.TrimSpace(role)) {
	case "T":
		return "T (TRK)"
	case "S":
		return "S (SRC)"
	case "L":
		return "L (TEL)"
	case "C":
		return "C (SHORAD)"
	default:
		return role
	}
}

func cardinal8(deg float64) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	idx := int(math.Round(deg/45.0)) % 8
	if idx < 0 {
		idx += 8
	}
	return dirs[idx]
}

func formatGridKeypadGo(xKm, zKm, minKm, spanKm float64) string {
	if spanKm <= 0 {
		return ""
	}
	maxKm := minKm + spanKm
	cell := spanKm / 8.0
	col := int(math.Floor((xKm - minKm) / cell))
	row := int(math.Floor((maxKm - zKm) / cell))
	if col < 0 {
		col = 0
	} else if col > 7 {
		col = 7
	}
	if row < 0 {
		row = 0
	} else if row > 7 {
		row = 7
	}
	fx := ((xKm - minKm) - float64(col)*cell) / cell
	fy := ((maxKm - zKm) - float64(row)*cell) / cell
	kx := int(math.Floor(fx * 3.0))
	ky := int(math.Floor(fy * 3.0))
	if kx < 0 {
		kx = 0
	} else if kx > 2 {
		kx = 2
	}
	if ky < 0 {
		ky = 0
	} else if ky > 2 {
		ky = 2
	}
	kp := (2-ky)*3 + kx + 1
	return fmt.Sprintf("%c%d-KP%d", rune('A'+row), col+1, kp)
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
