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
	{Canonical: "SAMP/T", MatchKeys: []string{"samp/t", "fsaf samp", "arabel", "mamba"}, BundleKeys: []string{"samp/t", "samp", "aster"}, Team: 2, MaxRangeKm: 48, IsLong: true},
	{Canonical: "Patriot", MatchKeys: []string{"patriot", "mim-104", "m903"}, BundleKeys: []string{"patriot", "mim-104"}, Team: 2, MaxRangeKm: 55, IsLong: true},
	{Canonical: "Type 03", MatchKeys: []string{"type 03", "chu-sam"}, BundleKeys: []string{"type 03", "chu-sam"}, Team: 2, MaxRangeKm: 40, IsLong: true},
	{Canonical: "IRIS-T SLM", MatchKeys: []string{"iris-t", "slm"}, BundleKeys: []string{"iris-t", "slm"}, Team: 2, MaxRangeKm: 40, IsLong: true},
	{Canonical: "ItO 90M", MatchKeys: []string{"ito 90m", "crotale"}, BundleKeys: []string{"ito 90", "crotale"}, Team: 2, MaxRangeKm: 15, IsLong: false},
	{Canonical: "FlaRakRad", MatchKeys: []string{"flarakrad", "flarakpz", "roland"}, BundleKeys: []string{"flarak", "roland"}, Team: 2, MaxRangeKm: 15, IsLong: false},
	{Canonical: "ADATS", MatchKeys: []string{"adats"}, BundleKeys: []string{"adats"}, Team: 2, MaxRangeKm: 12, IsLong: false},
	{Canonical: "NASAMS", MatchKeys: []string{"nasams", "slamraam", "spyder", "sky sabre"}, BundleKeys: []string{"nasams", "slamraam", "spyder", "sky sabre"}, Team: 2, MaxRangeKm: 20, IsLong: false},

	// REDFOR Long-Range & SHORAD
	{Canonical: "S-300", MatchKeys: []string{"s-300", "s300", "5p85", "30n6", "64n6", "5n63", "5n64", "96l6"}, BundleKeys: []string{"s-300", "s300"}, Team: 1, MaxRangeKm: 55, IsLong: true},
	{Canonical: "Buk-M3", MatchKeys: []string{"buk-m3", "buk", "9a317", "9s36", "9s18"}, BundleKeys: []string{"buk"}, Team: 1, MaxRangeKm: 42, IsLong: true},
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
		strings.Contains(low, "kh_") || strings.Contains(low, "kh-69") || strings.Contains(low, "gbu_") || strings.Contains(low, "jsow") ||
		strings.Contains(low, "aster") || strings.Contains(low, "atacms") || strings.Contains(low, "iskander") ||
		strings.Contains(low, "ld10") || strings.Contains(low, "9m723") || strings.Contains(low, "5v55") ||
		strings.Contains(low, "48n6") || strings.Contains(low, "9m83") || strings.Contains(low, "9m317") ||
		strings.Contains(low, "9m38") || strings.Contains(low, "95ya6") || strings.Contains(low, "vt_1") ||
		strings.Contains(low, "mim_104") || strings.Contains(low, "pac_3") || strings.Contains(low, "type_03_sam") ||
		strings.Contains(low, "mgm_140") {
		return true
	}
	return false
}

// isAirLaunchedOrdnanceToken returns true only for air-launched weapons (never ground SAM/TBM duels).
func isAirLaunchedOrdnanceToken(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return false
	}
	for _, ground := range []string{"aster", "9m723", "iskander", "mgm_140", "atacms", "5v55", "48n6", "9m317", "9m83", "9m38", "95ya6", "vt_1"} {
		if strings.Contains(low, ground) {
			return false
		}
	}
	if strings.HasPrefix(low, "weapons/") {
		return true
	}
	for _, air := range []string{"agm_", "gbu_", "jsow", "kh_", "kh-69", "ld10", "ld_10", "kd_88", "kd88", "aasm", "gb6", "spice", "harm", "aim_", "r_77", "pl_15", "pl12"} {
		if strings.Contains(low, air) {
			return true
		}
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
	case strings.Contains(low, "kh_69") || strings.Contains(low, "kh-69"):
		return "Kh-69"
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
	Kind      string // sam_kill_air | sam_intercept | sam_destroyed | aew_destroyed
	Component string // radar | launcher | cover | ""
	Sam       samSystemSpec
	Actor     string
	Target    string
	RawTarget string
	Victim    string
	Craft     string
	RawKiller string
}

// matchFactionShipTarget identifies unambiguous Nuclear Escalation naval vessels
// in /hudmsg damage lines (Team 1 = REDFOR PLAN/USSR, Team 2 = BLUFOR USN/NATO)
// for instant live team auto-correction.
func matchFactionShipTarget(target string) (team int, canonical string, ok bool) {
	low := strings.ToLower(strings.TrimSpace(target))
	if low == "" {
		return 0, "", false
	}
	for _, tok := range []string{"type 052", "type 054", "type 055", "fujian", "sovremenny", "krivak", "pr. 956", "pr. 1135", "kuznetsov"} {
		if strings.Contains(low, tok) {
			return 1, target, true
		}
	}
	for _, tok := range []string{"oliver hazard perry", "arleigh burke", "uss halsey", "ticonderoga", "gerald r. ford", "nimitz", "uss "} {
		if strings.Contains(low, tok) {
			return 2, target, true
		}
	}
	return 0, "", false
}

// matchAewTarget matches long-range Early Warning Radar destructions in /hudmsg.
func matchAewTarget(target string) (team int, canonical string, ok bool) {
	low := strings.ToLower(strings.TrimSpace(target))
	if low == "" {
		return 0, "", false
	}
	switch {
	case strings.Contains(low, "55zh6") || strings.Contains(low, "55j6") || strings.Contains(low, "nebo"):
		return 1, "55Zh6 Nebo", true
	case strings.Contains(low, "tps-59") || strings.Contains(low, "tps_59"):
		return 2, "TPS-59", true
	case strings.Contains(low, "early warning") || strings.Contains(low, "aew radar") || strings.Contains(low, "long-range radar"):
		return 0, "AEW Radar", true
	}
	return 0, "", false
}

func normalizeAlnum(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isLocalPlayerHudActor verifies that a /hudmsg destroyer line plausibly came from the
// local player's aircraft before pinning a kill to the local player's SPI crosshair.
func isLocalPlayerHudActor(actor string, playerCraft string) bool {
	pc := normalizeAlnum(playerCraft)
	if pc == "" {
		return false
	}
	_, craft := splitVictimCraft(actor)
	if craft == "" {
		return false
	}
	ac := normalizeAlnum(strings.TrimPrefix(craft, "☢"))
	if ac == "" {
		return false
	}
	return strings.Contains(pc, ac) || strings.Contains(ac, pc)
}

// classifyDestroyedSamComponent classifies a destroyed SAM target line into
// "radar", "launcher", or "cover".
func classifyDestroyedSamComponent(target string, spec samSystemSpec) string {
	if !spec.IsLong {
		return "cover"
	}
	low := strings.ToLower(strings.TrimSpace(target))
	for _, tok := range []string{"radar", "fcs", "tads", "arabel", "trk", "search", "30n6", "64n6", "5n63", "5n64", "96l6", "9s18", "9s36", "m901", "command", "control"} {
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
// Returns (parsed, true) only for SAM air kills, SAM munition interceptions, enemy SAM destructions, and AEW destructions.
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
					RawTarget: target,
					RawKiller: killer,
				}, true
			}
			victim, craft := splitVictimCraft(target)
			return parsedHudDamage{
				Kind:      "sam_kill_air",
				Sam:       sam,
				Actor:     killer,
				Target:    target,
				RawTarget: target,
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
		// Reject midair missile shootdowns (e.g. "destroyed 380mm_aster_30", "destroyed 48n6").
		if isMunitionTarget(target) {
			return parsedHudDamage{}, false
		}
		if sam, ok := matchSamSystem(target); ok {
			return parsedHudDamage{
				Kind:      "sam_destroyed",
				Component: classifyDestroyedSamComponent(target, sam),
				Sam:       sam,
				Actor:     actor,
				Target:    target,
				RawTarget: target,
			}, true
		}
		if aewTeam, aewCanon, ok := matchAewTarget(target); ok {
			return parsedHudDamage{
				Kind:      "aew_destroyed",
				Component: "radar",
				Sam:       samSystemSpec{Canonical: aewCanon, Team: aewTeam, IsLong: true},
				Actor:     actor,
				Target:    target,
				RawTarget: target,
			}, true
		}
		if shipTeam, shipCanon, ok := matchFactionShipTarget(target); ok {
			return parsedHudDamage{
				Kind:   "ship_destroyed",
				Sam:    samSystemSpec{Canonical: shipCanon, Team: shipTeam},
				Actor:  actor,
				Target: target,
				RawTarget: target,
			}, true
		}
	}

	// Also detect local-player hits on unambiguous faction warships ("severely damaged" / "set afire")
	for _, verb := range []string{" severely damaged ", " set afire "} {
		if idx := strings.Index(clean, verb); idx > 0 {
			actor := strings.TrimSpace(clean[:idx])
			target := strings.TrimSpace(clean[idx+len(verb):])
			if shipTeam, shipCanon, ok := matchFactionShipTarget(target); ok {
				return parsedHudDamage{
					Kind:      "ship_hit",
					Sam:       samSystemSpec{Canonical: shipCanon, Team: shipTeam},
					Actor:     actor,
					Target:    target,
					RawTarget: target,
				}, true
			}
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

func (et *enemyGroundBlipTracker) consumeNearestVanishedForAew(bundle *model.NEMapBundle, enemyTeam int, now time.Time) (aew model.AewRadar, ok bool) {
	if bundle == nil {
		return model.AewRadar{}, false
	}
	bestIdx := -1
	bestDist := 1.25
	var bestAew model.AewRadar
	for i := range et.vanished {
		v := &et.vanished[i]
		if v.used || now.Sub(v.vanishedAt) > 6*time.Second {
			continue
		}
		for _, r := range bundle.AEWs {
			if enemyTeam != 0 && r.Team != enemyTeam {
				continue
			}
			d := math.Hypot(r.XKm-v.xKm, r.ZKm-v.zKm)
			if d <= bestDist {
				bestDist = d
				bestIdx = i
				bestAew = r
			}
		}
	}
	if bestIdx < 0 {
		return model.AewRadar{}, false
	}
	et.vanished[bestIdx].used = true
	return bestAew, true
}

// spiDwellRecord captures where the player's red POI (SPI) was placed and the launch-time
// distance to that pad, enabling TOF-based standoff kill attribution even after the player
// moves their red POI to another target while missiles are in flight.
type spiDwellRecord struct {
	targetKey  string
	targetKind string
	distKm     float64
	firstSeen  time.Time
	lastSeen   time.Time
}

// matchSpiHistoryForStandoffKill matches a local-player radar kill against the player's recent
// SPI dwell history using plausible weapon Time-of-Flight (TOF) windows derived from launch range.
// Returns ("", "", "", false) whenever zero or >=2 distinct candidate sites overlap (zero false pins).
func matchSpiHistoryForStandoffKill(
	history []spiDwellRecord,
	bundle *model.NEMapBundle,
	enemyTeam int,
	spec samSystemSpec,
	isAew bool,
	now time.Time,
) (siteKey, siteLabel, conf string, ok bool) {
	if bundle == nil || len(history) == 0 {
		return "", "", "", false
	}

	type cand struct {
		key string
		lbl string
	}
	matched := map[string]cand{}

	for _, rec := range history {
		if rec.targetKey == "" {
			continue
		}
		var (
			valid bool
			lbl   string
		)
		if isAew {
			if rec.targetKind != "aew" {
				continue
			}
			for _, r := range bundle.AEWs {
				if r.Key == rec.targetKey && (enemyTeam == 0 || r.Team == enemyTeam) {
					valid = true
					lbl = r.Label
					break
				}
			}
		} else {
			if rec.targetKind != "sam" {
				continue
			}
			for _, s := range bundle.SAMs {
				if s.Key == rec.targetKey && (enemyTeam == 0 || s.Team == enemyTeam) && samSiteMatchesSpec(s, spec) {
					valid = true
					lbl = s.Label
					break
				}
			}
		}
		if !valid {
			continue
		}

		ageMin := now.Sub(rec.lastSeen).Seconds()
		ageMax := now.Sub(rec.firstSeen).Seconds()
		if ageMin < 0 {
			ageMin = 0
		}
		if ageMax < ageMin {
			ageMax = ageMin
		}

		// Plausible TOF envelope from launch range (Mach 4.1 ARM max speed down to subsonic cruise/glide).
		minTOF := math.Max(5.0, rec.distKm*1000.0/1400.0-10.0)
		maxTOF := math.Min(230.0, rec.distKm*1000.0/160.0+35.0)
		overlapsTOF := ageMin <= maxTOF && ageMax >= minTOF
		closeImmediate := rec.distKm <= 35.0 && ageMin <= 12.0
		if overlapsTOF || closeImmediate {
			matched[rec.targetKey] = cand{key: rec.targetKey, lbl: lbl}
		}
	}

	if len(matched) != 1 {
		// Either no dwell fits the TOF window OR >=2 sites overlap (ambiguous yellow-box ripple).
		return "", "", "", false
	}
	for _, c := range matched {
		return c.key, c.lbl, "high", true
	}
	return "", "", "", false
}

type samDamageRec struct {
	radarsKilled       int
	launchersKilled    int
	coverKilled        int
	lastActiveSec      int
	lastEvent          string
	confidence         string
	revivedAtSec       int
	coverLastActiveSec int
	coverLastEvent     string
	coverKills         int
	coverIntercepts    int
	extinctAtSec       int
}

type aewDamageRec struct {
	dead          bool
	lastActiveSec int
	lastEvent     string
	confidence    string
}

type sysKillRec struct {
	radarsKilled     int
	launchersKilled  int
	coverKilled      int
	lastRadarKillSec int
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

func isAewSiteSpottedLive(r model.AewRadar, objs []model.LiveObj) bool {
	for _, o := range objs {
		if !isEnemySamBlip(o) {
			continue
		}
		if math.Hypot(o.XKm-r.XKm, o.ZKm-r.ZKm) <= 0.75 {
			return true
		}
	}
	return false
}

func buildAewStatuses(
	bundle *model.NEMapBundle,
	enemyTeam int,
	objs []model.LiveObj,
	aewDamage map[string]*aewDamageRec,
	aewKillsTotal int,
) map[string]model.LiveAewStatus {
	if bundle == nil || (enemyTeam != 1 && enemyTeam != 2) {
		return nil
	}
	enemyCount := 0
	for _, r := range bundle.AEWs {
		if r.Team == enemyTeam {
			enemyCount++
		}
	}
	if enemyCount == 0 {
		return nil
	}
	allExtinct := aewKillsTotal >= enemyCount
	out := make(map[string]model.LiveAewStatus, enemyCount)
	for _, r := range bundle.AEWs {
		if r.Team != enemyTeam {
			continue
		}
		spotted := isAewSiteSpottedLive(r, objs)
		dmg := aewDamage[r.Key]
		st := model.LiveAewStatus{
			SiteKey:     r.Key,
			SiteLabel:   r.Label,
			Grid:        formatGridLabel(r.Grid, r.Keypad),
			XKm:         round4(r.XKm),
			ZKm:         round4(r.ZKm),
			SpottedLive: spotted,
			Status:      "unknown",
		}
		if dmg != nil {
			st.LastActiveSec = dmg.lastActiveSec
			st.LastEvent = dmg.lastEvent
			st.Confidence = dmg.confidence
		}
		switch {
		case (dmg != nil && dmg.dead) || allExtinct:
			st.Status = "dead"
			if allExtinct && (dmg == nil || !dmg.dead) {
				st.Confidence = "extinct"
			}
		case spotted:
			st.Status = "alive"
			if st.Confidence == "" {
				st.Confidence = "high"
			}
		}
		out[r.Key] = st
	}
	return out
}

func buildSamStatuses(
	bundle *model.NEMapBundle,
	enemyTeam int,
	objs []model.LiveObj,
	hotSams map[string]model.LiveHotSam,
	samDamage map[string]*samDamageRec,
	sysKills map[string]*sysKillRec,
	rotations map[string]model.SamRotationLock,
	hudClockSec int,
) map[string]model.LiveSamStatus {
	if bundle == nil || (enemyTeam != 1 && enemyTeam != 2) {
		return nil
	}
	sysTotalRadars := map[string]int{}
	sysAttrRadars := map[string]int{}
	for _, s := range bundle.SAMs {
		if s.Team != enemyTeam {
			continue
		}
		radTot, _, _ := countSiteComponents(s)
		sysTotalRadars[s.System] += radTot
		if d := samDamage[s.Key]; d != nil {
			sysAttrRadars[s.System] += d.radarsKilled
		}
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
		sk := sysKills[s.System]
		totSysRad := sysTotalRadars[s.System]
		sysGlobalRadKilled := 0
		if sk != nil {
			sysGlobalRadKilled = sk.radarsKilled
		}
		unattributedRadars := sysGlobalRadKilled - sysAttrRadars[s.System]
		if unattributedRadars < 0 {
			unattributedRadars = 0
		}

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
			st.CoverLastActiveSec = dmg.coverLastActiveSec
			if dmg.coverLastActiveSec > 0 && st.CoverKilled < st.CoverTotal && (hudClockSec == 0 || hudClockSec-dmg.coverLastActiveSec <= 360) {
				st.CoverHot = true
			}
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
		if hudClockSec > 0 && st.LastActiveSec > 0 && hudClockSec >= st.LastActiveSec {
			st.LastActiveAgeSec = hudClockSec - st.LastActiveSec
		}

		revivedAfterKill := dmg != nil && dmg.revivedAtSec > 0 && (sk == nil || dmg.revivedAtSec > sk.lastRadarKillSec)
		sysExtinct := totSysRad > 0 && sysGlobalRadKilled >= totSysRad && !revivedAfterKill

		// Determine canonical liveness status
		switch {
		case sysExtinct:
			st.Status = "dead"
			st.RadarsKilled = radTot
			st.Confidence = "extinct"
			st.StatusReason = fmt.Sprintf("All %d/%d %s radars destroyed", totSysRad, totSysRad, s.System)
		case st.RadarsTotal > 0 && st.RadarsKilled >= st.RadarsTotal && (dmg == nil || dmg.revivedAtSec == 0 || dmg.revivedAtSec < dmg.lastActiveSec):
			st.Status = "dead"
		case st.Kills > 0 || st.Intercepts > 0:
			// Decay stale HOT sites silent for >8 minutes when no longer spotted live.
			if hudClockSec > 0 && st.LastActiveSec > 0 && hudClockSec-st.LastActiveSec > 480 && !spotted {
				if st.RadarsKilled > 0 || st.LaunchersKilled > 0 || st.CoverKilled > 0 || unattributedRadars > 0 {
					st.Status = "degraded"
				} else {
					st.Status = "alive"
				}
			} else {
				st.Status = "hot"
			}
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
		if rotations != nil {
			if rot, ok := rotations[s.Key]; ok && rot.Locked {
				rc := rot
				st.Rotation = &rc
			}
		}
		out[s.Key] = st
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatGridLabel(grid string, keypad int) string {
	if grid == "" {
		return ""
	}
	if keypad > 0 {
		return fmt.Sprintf("%s-KP%d", grid, keypad)
	}
	return grid
}

func formatSamGrid(s model.SamSite) string {
	return formatGridLabel(s.Grid, s.Keypad)
}

func buildSamSystemSummary(
	statuses map[string]model.LiveSamStatus,
	sysKills map[string]*sysKillRec,
) []model.LiveSamSystemSummary {
	if len(statuses) == 0 && len(sysKills) == 0 {
		return nil
	}
	bySys := map[string]*model.LiveSamSystemSummary{}
	attrRadBySys := map[string]int{}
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
		entry.RadarsTotal += st.RadarsTotal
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
		attrRadBySys[st.System] += st.RadarsKilled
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
		entry := bySys[name]
		rem := entry.RadarsTotal - entry.RadarsKilled
		if rem < 0 {
			rem = 0
		}
		entry.RadarsRemaining = rem
		unattr := entry.RadarsKilled - attrRadBySys[name]
		if unattr < 0 {
			unattr = 0
		}
		entry.UnattributedRadarsKilled = unattr
		out = append(out, *entry)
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
	return ComputeLiveSPIWithRotations(bundle, myTeam, spiXKm, spiZKm, mapMinKm, mapSpanKm, nil)
}

// ComputeLiveSPIWithRotations calculates live SPI offsets using solved/manual SAM pad rotations
// when available. For randomly rotated SAM sites whose orientation is not yet locked, it guides
// onto the verified static pad center or fixed SHORAD cover foundations instead of stale slots.
func ComputeLiveSPIWithRotations(
	bundle *model.NEMapBundle,
	myTeam int,
	spiXKm, spiZKm, mapMinKm, mapSpanKm float64,
	rotations map[string]model.SamRotationLock,
) *model.LiveSPI {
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
	var bestAf *model.AirfieldSite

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
			bestAf = nil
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
			bestAf = nil
		}
	}
	for i := range bundle.Bases {
		b := &bundle.Bases[i]
		if enemyTeam != 0 && b.Team != enemyTeam {
			continue
		}
		d := math.Hypot(spiXKm-b.XKm, spiZKm-b.ZKm)
		for _, sub := range b.Subs {
			sd := math.Hypot(spiXKm-(b.XKm+sub.DxM/1000.0), spiZKm-(b.ZKm+sub.DzM/1000.0))
			if sd < d {
				d = sd
			}
		}
		if d < bestDistKm {
			bestDistKm = d
			bestKind = "base"
			bestSam = nil
			bestAew = nil
			bestBase = b
			bestAf = nil
		}
	}
	for i := range bundle.Airfields {
		af := &bundle.Airfields[i]
		if af.IsCarrier {
			continue
		}
		if enemyTeam != 0 && af.Team != enemyTeam {
			continue
		}
		d := math.Hypot(spiXKm-af.XKm, spiZKm-af.ZKm)
		for _, sub := range af.Subs {
			sd := math.Hypot(spiXKm-(af.XKm+sub.DxM/1000.0), spiZKm-(af.ZKm+sub.DzM/1000.0))
			if sd < d {
				d = sd
			}
		}
		if d < bestDistKm {
			bestDistKm = d
			bestKind = "airfield"
			bestSam = nil
			bestAew = nil
			bestBase = nil
			bestAf = af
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
			rot, hasRot := model.SamRotationLock{}, false
			if rotations != nil {
				rot, hasRot = rotations[bestSam.Key]
			}
			isLocked := !bestSam.RandomRotation || (hasRot && rot.Locked)
			spi.RotationLocked = isLocked

			if isLocked {
				effSubs := bestSam.Subs
				if bestSam.RandomRotation && hasRot && rot.Locked {
					effSubs = RotateSubUnits(bestSam.Subs, rot.DeltaDeg)
				}
				bestSubDist := math.MaxFloat64
				var bestSub model.SubUnitOffset
				for _, sub := range effSubs {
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
			} else {
				// Unlocked randomly rotated pad: only snap to static pad center or fixed SHORAD cover (C).
				bestSubDist := math.Hypot(spiXKm-bestSam.XKm, spiZKm-bestSam.ZKm)
				var bestCover model.SubUnitOffset
				snappedCover := false
				for _, sub := range bestSam.Subs {
					if strings.ToUpper(strings.TrimSpace(sub.Role)) != "C" {
						continue
					}
					ux := bestSam.XKm + sub.DxM/1000.0
					uz := bestSam.ZKm + sub.DzM/1000.0
					d := math.Hypot(spiXKm-ux, spiZKm-uz)
					if d < bestSubDist {
						bestSubDist = d
						bestCover = sub
						snappedCover = true
					}
				}
				if snappedCover {
					refXKm = bestSam.XKm + bestCover.DxM/1000.0
					refZKm = bestSam.ZKm + bestCover.DzM/1000.0
					spi.SubRole = bestCover.Role
					spi.SubLabel = formatSubRoleLabel(bestCover.Role)
					spi.SubXKm = round4(refXKm)
					spi.SubZKm = round4(refZKm)
				} else {
					spi.SubRole = "PAD"
					spi.SubLabel = "PAD CENTER"
					spi.SubXKm = round4(bestSam.XKm)
					spi.SubZKm = round4(bestSam.ZKm)
				}
			}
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
		if bestDistKm <= 1.5 && len(bestBase.Subs) > 0 {
			centerDist := math.Hypot(spiXKm-bestBase.XKm, spiZKm-bestBase.ZKm)
			bestSubDist := centerDist
			var bestSub model.SubUnitOffset
			snappedSub := false
			for _, sub := range bestBase.Subs {
				ux := bestBase.XKm + sub.DxM/1000.0
				uz := bestBase.ZKm + sub.DzM/1000.0
				d := math.Hypot(spiXKm-ux, spiZKm-uz)
				if d < bestSubDist {
					bestSubDist = d
					bestSub = sub
					snappedSub = true
				}
			}
			if snappedSub {
				refXKm = bestBase.XKm + bestSub.DxM/1000.0
				refZKm = bestBase.ZKm + bestSub.DzM/1000.0
				spi.SubRole = bestSub.Role
				if bestSub.Name != "" {
					spi.SubLabel = bestSub.Name
				} else {
					spi.SubLabel = formatSubRoleLabel(bestSub.Role)
				}
				spi.SubXKm = round4(refXKm)
				spi.SubZKm = round4(refZKm)
			}
		}
	case "airfield":
		spi.TargetKey = "af:" + bestAf.ID
		spi.TargetLabel = bestAf.Label
		spi.TargetKind = "airfield"
		spi.TargetXKm = round4(bestAf.XKm)
		spi.TargetZKm = round4(bestAf.ZKm)
		refXKm, refZKm = bestAf.XKm, bestAf.ZKm
		if bestDistKm <= 1.8 && len(bestAf.Subs) > 0 {
			bestSubDist := math.MaxFloat64
			var bestSub model.SubUnitOffset
			for _, sub := range bestAf.Subs {
				ux := bestAf.XKm + sub.DxM/1000.0
				uz := bestAf.ZKm + sub.DzM/1000.0
				d := math.Hypot(spiXKm-ux, spiZKm-uz)
				if d < bestSubDist {
					bestSubDist = d
					bestSub = sub
				}
			}
			refXKm = bestAf.XKm + bestSub.DxM/1000.0
			refZKm = bestAf.ZKm + bestSub.DzM/1000.0
			spi.SubRole = bestSub.Role
			if bestSub.Name != "" {
				spi.SubLabel = bestSub.Name
			} else {
				spi.SubLabel = formatSubRoleLabel(bestSub.Role)
			}
			spi.SubXKm = round4(refXKm)
			spi.SubZKm = round4(refZKm)
		}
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
	case "A":
		return "AA (SPAA)"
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
