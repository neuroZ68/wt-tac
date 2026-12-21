package strategy

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/maxsupermanhd/wrpl-inspector/v3/wtcontent"
	"github.com/wttac/wt-tac/internal/model"
)

// EconomicRankToBR converts War Thunder's internal economicRank integer to Battle Rating.
// Formula: 1.0 + floor(r/3) + (0.0 | 0.3 | 0.7). So r=26 -> 9.7, r=40 -> 14.3.
func EconomicRankToBR(r int) float64 {
	if r < 0 {
		return 1.0
	}
	whole := 1 + r/3
	var frac float64
	switch r % 3 {
	case 1:
		frac = 0.3
	case 2:
		frac = 0.7
	}
	return math.Round((float64(whole)+frac)*10) / 10
}

// ExtractAircraftCatalogFromWT reads War Thunder's local VROMFS archives
// (char.vromfs.bin, lang.vromfs.bin, aces.vromfs.bin) using pure-Go wtcontent
// and extracts every playable aircraft at RB BR >= minBR (typically 9.7).
func ExtractAircraftCatalogFromWT(wtDir string, minBR float64) ([]model.AircraftProfile, error) {
	if minBR <= 0 {
		minBR = 9.7
	}
	provider, err := wtcontent.NewContentDirectory(wtDir)
	if err != nil {
		return nil, fmt.Errorf("open WT install %s: %w", wtDir, err)
	}

	var result []model.AircraftProfile
	err = wtcontent.LoadGameFiles(provider, func(l *wtcontent.GameFilesLoader) error {
		charPaths, err := indexPaths(l, "char.vromfs.bin")
		if err != nil {
			return err
		}
		langPaths, err := indexPaths(l, "lang.vromfs.bin")
		if err != nil {
			return err
		}
		acesPaths, err := indexPaths(l, "aces.vromfs.bin")
		if err != nil {
			return err
		}

		wpcostPath := lookupPath(charPaths, "config/wpcost.blk", "config/wpcost.blkx")
		if wpcostPath == "" {
			return fmt.Errorf("config/wpcost.blk not found in char.vromfs.bin")
		}
		wpcost, err := l.Blk("char.vromfs.bin", wpcostPath)
		if err != nil {
			return fmt.Errorf("parse wpcost: %w", err)
		}

		unitNames := map[string]string{}
		if p := lookupPath(langPaths, "lang/units.csv"); p != "" {
			if raw, err := l.File("lang.vromfs.bin", p); err == nil {
				unitNames = parseLangCSV(raw)
			}
		}
		weaponNames := map[string]string{}
		if p := lookupPath(langPaths, "lang/units_weaponry.csv"); p != "" {
			if raw, err := l.File("lang.vromfs.bin", p); err == nil {
				weaponNames = parseLangCSV(raw)
			}
		}

		presetCache := map[string]map[string]int{}
		fmCache := map[string]float64{}

		for unitID, rawNode := range wpcost {
			node, ok := rawNode.(map[string]any)
			if !ok {
				continue
			}
			unitClass := strings.ToLower(toString(node["unitClass"]))
			roleClass := ""
			switch unitClass {
			case "exp_fighter":
				roleClass = "fighter"
			case "exp_assault":
				roleClass = "strike"
			case "exp_bomber":
				roleClass = "bomber"
			default:
				continue
			}

			if isExcludedAircraftID(unitID) {
				continue
			}

			econRank, hasRank := toInt(node["economicRankHistorical"])
			if !hasRank {
				continue
			}
			br := EconomicRankToBR(econRank)
			if br+0.01 < minBR {
				continue
			}

			fmPath := lookupPath(acesPaths,
				"gamedata/flightmodels/"+strings.ToLower(unitID)+".blk",
				"gamedata/flightmodels/"+strings.ToLower(unitID)+".blkx",
			)
			if fmPath == "" {
				continue
			}

			fmBlk, err := l.Blk("aces.vromfs.bin", fmPath)
			if err != nil {
				continue
			}

			nation := normalizeNation(toString(node["country"]), unitID)
			rank, _ := toInt(node["rank"])
			groundBR := br
			if tRank, ok := toInt(node["economicRankTankHistorical"]); ok && tRank > 0 {
				groundBR = EconomicRankToBR(tRank)
			}

			fullName := resolveUnitDisplayName(unitNames, unitID, "_shop", "_0", "_1")
			shortName := resolveUnitDisplayName(unitNames, unitID, "_1", "_shop", "_0")
			if shortName == "" {
				shortName = fullName
			}

			hasCCRP := toBool(fmBlk["haveCCRPForBombs"]) || toBool(fmBlk["haveCCRPForRocket"])
			hasCCIP := toBool(fmBlk["haveCCIPForBombs"]) || toBool(fmBlk["haveCCIPForRocket"]) || toBool(fmBlk["haveCCIPForGun"])
			hasTGP := toBool(fmBlk["haveOpticTurret"]) || toBool(fmBlk["havePointOfInterestDesignator"])

			hasRadar, hasRWR, hasFlares, sensorTGP := inspectAircraftSensors(fmBlk)
			if sensorTGP {
				hasTGP = true
			}

			maxSpeedKmh := resolveAircraftDashSpeed(l, acesPaths, fmCache, fmBlk, node, br, roleClass)
			cruiseSpeedKmh := math.Round(maxSpeedKmh * 0.84)

			// Gather max single-sortie count per classified weapon kind across presets & WeaponSlots.
			capsMap := map[string]*weaponAgg{}
			addPresetWeapons := func(countsByWepPath map[string]int) {
				kindCounts := map[string]int{}
				kindExamples := map[string]map[string]struct{}{}
				for wepPath, cnt := range countsByWepPath {
					if cnt <= 0 {
						cnt = 1
					}
					kind := classifyWeaponPath(wepPath)
					if kind == "" {
						continue
					}
					if kind == "tgp_pod" {
						hasTGP = true
						continue
					}
					if kind == "flare_pod" {
						hasFlares = true
						continue
					}
					kindCounts[kind] += cnt
					ex := resolveWeaponLabel(weaponNames, wepPath)
					if ex != "" {
						if kindExamples[kind] == nil {
							kindExamples[kind] = map[string]struct{}{}
						}
						kindExamples[kind][ex] = struct{}{}
					}
				}
				for kind, cnt := range kindCounts {
					agg := capsMap[kind]
					if agg == nil {
						agg = &weaponAgg{kind: kind, examples: map[string]struct{}{}}
						capsMap[kind] = agg
					}
					if cnt > agg.maxCount {
						agg.maxCount = cnt
					}
					for ex := range kindExamples[kind] {
						agg.examples[ex] = struct{}{}
					}
				}
			}

			// 1) Inspect weapon_presets linked files
			for _, presetRef := range collectStringsByKeys(fmBlk["weapon_presets"], "blk") {
				resolved := lookupPresetPath(acesPaths, presetRef)
				if resolved == "" {
					continue
				}
				wCounts, cached := presetCache[resolved]
				if !cached {
					wCounts = map[string]int{}
					if pBlk, pErr := l.Blk("aces.vromfs.bin", resolved); pErr == nil {
						collectWeaponCounts(pBlk, wCounts)
					}
					presetCache[resolved] = wCounts
				}
				addPresetWeapons(wCounts)
			}

			// 2) Inspect WeaponSlots presets (modern modular loadout trees)
			collectWeaponSlotsPresets(fmBlk["WeaponSlots"], addPresetWeapons)

			// 3) Check CommonWeapons for flares/chaff pods or fixed guns
			commonStr := strings.ToLower(fmt.Sprintf("%v", fmBlk["CommonWeapons"]))
			if strings.Contains(commonStr, "flare") || strings.Contains(commonStr, "chaff") || strings.Contains(commonStr, "countermeasure") {
				hasFlares = true
			}
			// Jets at BR >= 11.7 virtually all carry integrated flares even when defined on slots/common triggers
			if br >= 11.7 && !hasFlares {
				hasFlares = true
			}

			caps := buildSortedCapabilities(capsMap, hasCCRP)
			tags := buildAircraftTags(roleClass, br, hasRadar, hasRWR, hasTGP, hasCCRP, hasCCIP, hasFlares, caps)

			result = append(result, model.AircraftProfile{
				ID:             strings.ToLower(unitID),
				Name:           fullName,
				ShortName:      shortName,
				Nation:         nation,
				BR:             br,
				GroundBR:       groundBR,
				Rank:           rank,
				RoleClass:      roleClass,
				MaxSpeedKmh:    maxSpeedKmh,
				CruiseSpeedKmh: cruiseSpeedKmh,
				HasRadar:       hasRadar,
				HasRWR:         hasRWR,
				HasTGP:         hasTGP,
				HasCCRP:        hasCCRP,
				HasCCIP:        hasCCIP,
				HasFlares:      hasFlares,
				Weapons:        caps,
				Tags:           tags,
			})
		}

		sort.Slice(result, func(i, j int) bool {
			if result[i].BR != result[j].BR {
				return result[i].BR > result[j].BR
			}
			if result[i].Nation != result[j].Nation {
				return result[i].Nation < result[j].Nation
			}
			return result[i].Name < result[j].Name
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type weaponAgg struct {
	kind     string
	maxCount int
	examples map[string]struct{}
}

func indexPaths(l *wtcontent.GameFilesLoader, vrom string) (map[string]string, error) {
	paths, err := l.Paths(vrom)
	if err != nil {
		return nil, fmt.Errorf("list paths in %s: %w", vrom, err)
	}
	m := make(map[string]string, len(paths))
	for _, p := range paths {
		norm := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(p, `\`, `/`), "/"))
		m[norm] = p
	}
	return m, nil
}

func lookupPath(idx map[string]string, candidates ...string) string {
	for _, c := range candidates {
		norm := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(c, `\`, `/`), "/"))
		if orig, ok := idx[norm]; ok {
			return orig
		}
	}
	return ""
}

func lookupPresetPath(idx map[string]string, ref string) string {
	norm := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(ref, `\`, `/`), "/"))
	if p := lookupPath(idx,
		norm,
		"gamedata/"+norm,
		"gamedata/flightmodels/"+norm,
		"gamedata/flightmodels/weaponpresets/"+norm,
		strings.TrimSuffix(norm, ".blk")+".blkx",
		"gamedata/flightmodels/weaponpresets/"+filepath.Base(norm),
	); p != "" {
		return p
	}
	return ""
}

func isExcludedAircraftID(id string) bool {
	l := strings.ToLower(id)
	excludes := []string{
		"_ai", "killstreak", "_uav", "uav_", "drone", "_race", "_tutorial",
		"_football", "_event", "nuclear_event", "_bot", "ucav", "predator",
		"reaper", "mq_1", "orion_uav", "wing_loong", "barrage_balloon",
		"_radar_target", "target_drone", "_missile_test",
	}
	for _, tok := range excludes {
		if strings.Contains(l, tok) {
			return true
		}
	}
	if strings.HasPrefix(l, "nt_") || strings.HasPrefix(l, "dummy") || strings.HasPrefix(l, "test_") {
		return true
	}
	return false
}

func normalizeNation(country, unitID string) string {
	c := strings.ToLower(country)
	c = strings.TrimPrefix(c, "country_")
	switch c {
	case "usa", "us":
		return "usa"
	case "ussr", "russia", "ru":
		return "ussr"
	case "germany", "germ":
		return "germany"
	case "britain", "uk":
		return "britain"
	case "japan", "jp":
		return "japan"
	case "china", "cn":
		return "china"
	case "italy", "it":
		return "italy"
	case "france", "fr":
		return "france"
	case "sweden", "sw", "se":
		return "sweden"
	case "israel", "il":
		return "israel"
	}
	id := strings.ToLower(unitID)
	prefixes := [][2]string{
		{"us_", "usa"}, {"usa_", "usa"},
		{"su_", "ussr"}, {"mig_", "ussr"}, {"yak_", "ussr"}, {"tu_", "ussr"}, {"il_", "ussr"}, {"ussr_", "ussr"},
		{"germ_", "germany"}, {"tornado_ids_de", "germany"}, {"ef_2000", "germany"},
		{"uk_", "britain"}, {"brit_", "britain"}, {"harrier_", "britain"}, {"jaguar_gr", "britain"}, {"sea_harrier", "britain"},
		{"jp_", "japan"}, {"f_2", "japan"},
		{"cn_", "china"}, {"j_", "china"}, {"jh_", "china"}, {"q_", "china"}, {"fc_", "china"},
		{"it_", "italy"},
		{"fr_", "france"}, {"mirage_", "france"}, {"rafale", "france"}, {"etendard", "france"}, {"jaguar_a", "france"},
		{"sw_", "sweden"}, {"saab_", "sweden"}, {"j35", "sweden"}, {"ja37", "sweden"}, {"aj37", "sweden"}, {"ajs37", "sweden"}, {"jas39", "sweden"},
		{"iaf_", "israel"}, {"kfir", "israel"}, {"ayit", "israel"}, {"kurnass", "israel"}, {"barak", "israel"}, {"raam", "israel"}, {"baz", "israel"},
	}
	for _, p := range prefixes {
		if strings.HasPrefix(id, p[0]) {
			return p[1]
		}
	}
	if c == "" {
		return "other"
	}
	return c
}

var invisReplacer = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "", "\u00a0", " ")

var wtPrefixReplacer = strings.NewReplacer(
	"▄", "", "◄", "", "◘", "", "▂", "", "▅", "", "▃", "", "▀", "",
	"◊", "", "␗", "", "◗", "", "◌", "", "▗", "", "▖", "", "⋇", "", "⋆", "",
)

func cleanLocString(s string) string {
	s = invisReplacer.Replace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0xE000 && r <= 0xF8FF {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := wtPrefixReplacer.Replace(b.String())
	return strings.Join(strings.Fields(strings.TrimSpace(cleaned)), " ")
}

func parseLangCSV(raw []byte) map[string]string {
	out := map[string]string{}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = ';'
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil {
		return out
	}
	enIdx := -1
	for i, col := range header {
		c := strings.TrimPrefix(strings.TrimSpace(col), "\ufeff")
		if strings.EqualFold(c, "<English>") || strings.EqualFold(c, "English") {
			enIdx = i
			break
		}
	}
	if enIdx < 0 {
		return out
	}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) <= enIdx {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(rec[0]))
		v := cleanLocString(rec[enIdx])
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func resolveUnitDisplayName(names map[string]string, unitID string, suffixes ...string) string {
	low := strings.ToLower(unitID)
	for _, s := range suffixes {
		if v, ok := names[low+s]; ok && v != "" {
			return v
		}
	}
	return prettifyID(unitID)
}

func resolveWeaponLabel(names map[string]string, wepPath string) string {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(wepPath, `\`, `/`),)), filepath.Ext(wepPath))
	for _, key := range []string{
		"weapons/" + base + "/short",
		"weapons/" + base,
		"weapons/" + base + "_short",
	} {
		if v, ok := names[key]; ok && v != "" {
			return v
		}
	}
	return cleanWeaponFallbackLabel(base)
}

var weaponRackNoiseTokens = map[string]bool{
	"lau": true, "88a": true, "118": true, "131a": true, "105a": true, "3a": true,
	"dra": true, "bru": true, "57": true, "pylon": true, "tornado": true, "launcher": true,
	"adapter": true, "ter": true, "mer": true, "mbd2": true, "67u": true, "auf2": true,
	"at": true, "730": true, "dual": true, "triple": true, "quad": true, "left": true,
	"right": true, "center": true, "default": true, "dm": true, "lm": true, "x": true,
	"x2": true, "x3": true, "x4": true, "x6": true, "x8": true, "f": true, "35": true,
	"su": true, "us": true, "uk": true, "fr": true, "de": true, "cn": true, "jp": true,
	"it": true, "sw": true, "il": true, "swd": true, "usaf": true, "raf": true, "mer2": true,
	"2": true, "3": true, "4": true, "6": true,
}

func cleanWeaponFallbackLabel(base string) string {
	// First check well-known weapon designators so rack wrappers collapse cleanly
	l := strings.ToLower(base)
	patterns := [][2]string{
		{"agm_65d", "AGM-65D"}, {"agm_65b", "AGM-65B"}, {"agm_65g", "AGM-65G"}, {"agm_65h", "AGM-65H"},
		{"agm_65l", "AGM-65L"}, {"agm_65k", "AGM-65K"}, {"agm_88g", "AGM-88G"}, {"agm_88c", "AGM-88C"},
		{"agm_88a", "AGM-88A"}, {"agm_88", "AGM-88"}, {"agm_154", "AGM-154"}, {"agm_130", "AGM-130"},
		{"agm_84d", "AGM-84D"}, {"agm_45b", "AGM-45B"}, {"agm_45", "AGM-45"},
		{"aim_120d", "AIM-120D"}, {"aim_120c", "AIM-120C"}, {"aim_120b", "AIM-120B"}, {"aim_120a", "AIM-120A"},
		{"aim_9m", "AIM-9M"}, {"aim_9l", "AIM-9L"}, {"aim_9x", "AIM-9X"},
		{"gbu_38", "GBU-38 JDAM"}, {"gbu_39", "GBU-39 SDB"}, {"gbu_54b", "GBU-54B LJDAM"}, {"gbu_54", "GBU-54 LJDAM"},
		{"gbu_12", "GBU-12 Paveway II"}, {"gbu_16", "GBU-16 Paveway II"}, {"gbu_24", "GBU-24 Paveway III"},
		{"aasm_250", "AASM-250 Hammer"}, {"aasm_1000", "AASM-1000 Hammer"},
		{"kormoran_mk2", "Kormoran Mk.2"}, {"kormoran", "Kormoran"},
		{"brimstone", "Brimstone"}, {"hydra_70", "Hydra 70"}, {"mk_82", "Mk 82 500 lb"}, {"mk82", "Mk 82 500 lb"},
		{"ofab_100", "OFAB-100"}, {"kh_31ad", "Kh-31AD"}, {"kh_31p", "Kh-31P"}, {"kh_38ml", "Kh-38ML"},
		{"kh_38mt", "Kh-38MT"}, {"kh_59mk2", "Kh-59MK2"}, {"kh_59me", "Kh-59ME"}, {"kd_88", "KD-88"},
		{"yj_91as", "YJ-91AS"}, {"yj_91", "YJ-91"}, {"yj_83k", "YJ-83K"}, {"ls_6_250", "LS-6 250"},
	}
	for _, p := range patterns {
		if strings.Contains(l, p[0]) {
			return p[1]
		}
	}

	raw := strings.Split(l, "_")
	var keep []string
	for i, tok := range raw {
		if tok == "" {
			continue
		}
		// Drop "x" followed by count
		if tok == "x" && i+1 < len(raw) {
			continue
		}
		if weaponRackNoiseTokens[tok] {
			continue
		}
		if strings.HasPrefix(tok, "mk") || strings.HasPrefix(tok, "gbu") || strings.HasPrefix(tok, "agm") || strings.HasPrefix(tok, "aim") || strings.HasPrefix(tok, "kab") {
			keep = append(keep, strings.ToUpper(tok))
		} else {
			r := []rune(tok)
			r[0] = unicode.ToUpper(r[0])
			keep = append(keep, string(r))
		}
	}
	if len(keep) == 0 {
		return prettifyID(base)
	}
	return strings.Join(keep, " ")
}

func prettifyID(id string) string {
	s := strings.TrimSpace(id)
	prefixes := []string{"us_", "su_", "uk_", "fr_", "de_", "cn_", "jp_", "it_", "sw_", "il_"}
	for _, p := range prefixes {
		if strings.HasPrefix(strings.ToLower(s), p) {
			s = s[len(p):]
			break
		}
	}
	parts := strings.Split(s, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		r := []rune(part)
		r[0] = unicode.ToUpper(r[0])
		parts[i] = string(r)
	}
	return strings.Join(parts, " ")
}

func inspectAircraftSensors(fmBlk map[string]any) (hasRadar, hasRWR, hasFlares, hasTGP bool) {
	for _, sensor := range collectSensorMaps(fmBlk["sensors"]) {
		ref := strings.ToLower(toString(sensor["blk"]))
		dmPart := strings.ToLower(toString(sensor["dmPart"]))
		switch {
		case strings.Contains(ref, "rwr") || strings.Contains(ref, "spo") || strings.Contains(ref, "alr") ||
			strings.Contains(ref, "ari_") || strings.Contains(ref, "serval") || strings.Contains(ref, "sherloc") ||
			strings.Contains(ref, "spectra") || strings.Contains(ref, "kj_8602") || strings.Contains(ref, "tarang") ||
			strings.Contains(ref, "warning") || strings.Contains(ref, "sirfc") || strings.Contains(ref, "praetorian") ||
			strings.Contains(ref, "bow_") || strings.Contains(ref, "asq_239") || strings.Contains(ref, "epawss") ||
			strings.Contains(ref, "apr_") || strings.Contains(ref, "lws") || strings.Contains(ref, "_esm") && !strings.Contains(ref, "harm"):
			hasRWR = true
		case strings.Contains(ref, "flare") || strings.Contains(ref, "chaff") || strings.Contains(ref, "countermeasure"):
			hasFlares = true
		case strings.Contains(ref, "tgp") || strings.Contains(ref, "optic") || strings.Contains(ref, "flir") ||
			strings.Contains(ref, "laserdesignator") || (strings.Contains(ref, "irst") && strings.Contains(ref, "pod")):
			hasTGP = true
		case dmPart == "radar_dm" || strings.Contains(ref, "radar") || strings.Contains(ref, "apg") || strings.Contains(ref, "apq") ||
			strings.Contains(ref, "es_05") || strings.Contains(ref, "ps_05") || strings.Contains(ref, "ps_37") ||
			strings.Contains(ref, "rbe2") || strings.Contains(ref, "captor") || strings.Contains(ref, "zhuk") ||
			strings.Contains(ref, "sapphire") || strings.Contains(ref, "cyr") || strings.Contains(ref, "rdm") ||
			strings.Contains(ref, "rdi") || strings.Contains(ref, "rdy") || strings.Contains(ref, "klj") ||
			strings.Contains(ref, "elta") || strings.Contains(ref, "ai_24") || strings.Contains(ref, "n0"):
			hasRadar = true
		}
	}
	return
}

func collectSensorMaps(node any) []map[string]any {
	var out []map[string]any
	switch x := node.(type) {
	case map[string]any:
		if _, hasBlk := x["blk"]; hasBlk {
			out = append(out, x)
			return out
		}
		for _, val := range x {
			out = append(out, collectSensorMaps(val)...)
		}
	case []any:
		for _, item := range x {
			out = append(out, collectSensorMaps(item)...)
		}
	}
	return out
}

func resolveAircraftDashSpeed(
	l *wtcontent.GameFilesLoader,
	acesPaths map[string]string,
	fmCache map[string]float64,
	fmBlk map[string]any,
	wpcostNode map[string]any,
	br float64,
	roleClass string,
) float64 {
	var rawSpeed float64
	if fmFile := toString(fmBlk["fmFile"]); fmFile != "" {
		norm := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(fmFile, `\`, `/`), "/"))
		p := lookupPath(acesPaths,
			norm,
			"gamedata/flightmodels/"+norm,
			"gamedata/flightmodels/fm/"+norm,
			"gamedata/flightmodels/fm/"+filepath.Base(norm),
			"gamedata/flightmodels/fm/"+strings.TrimSuffix(filepath.Base(norm), ".blk")+".blkx",
		)
		if p != "" {
			if cached, ok := fmCache[p]; ok {
				rawSpeed = cached
			} else if subBlk, err := l.Blk("aces.vromfs.bin", p); err == nil {
				rawSpeed = extractVneKmh(subBlk)
				fmCache[p] = rawSpeed
			}
		}
	}
	if rawSpeed <= 0 {
		if s, ok := toFloat(wpcostNode["maxSpeed"]); ok && s > 100 {
			if s < 850 {
				s *= 3.6
			}
			rawSpeed = s
		}
	}

	if rawSpeed > 0 {
		dash := rawSpeed * 0.88
		if rawSpeed <= 1050 {
			dash = rawSpeed * 0.78 // subsonic attackers (A-10, Su-25, Harrier early) with VneControl<=1000
		}
		if roleClass == "strike" && dash > 1240 {
			dash = math.Min(dash, 1280)
		}
		return clampSpeed(math.Round(dash/10.0)*10.0, roleClass, br)
	}

	// BR + role fallback if FM file lacked speed
	switch {
	case roleClass == "strike" && br <= 10.7:
		return 880
	case br <= 10.0:
		return 1060
	case br <= 11.3:
		return 1220
	case br <= 12.7:
		return 1340
	default:
		return 1420
	}
}

func extractVneKmh(fm map[string]any) float64 {
	for _, sectionKey := range []string{"Limits", "Restrictions", "Aerodynamics"} {
		if sec, ok := fm[sectionKey].(map[string]any); ok {
			if v, ok := toFloat(sec["Vne"]); ok && v > 200 {
				return v
			}
			if v, ok := toFloat(sec["MaxSpeed"]); ok && v > 200 {
				return v
			}
			if m, ok := toFloat(sec["VneMach"]); ok && m > 0.5 && m < 3.5 {
				return m * 1225.0
			}
		}
	}
	if v, ok := toFloat(fm["VneControl"]); ok && v > 250 {
		return v
	}
	if v, ok := toFloat(fm["Vne"]); ok && v > 200 {
		return v
	}
	if v, ok := toFloat(fm["MaxSpeedNearGround"]); ok && v > 300 {
		return v
	}
	if m, ok := toFloat(fm["VneMach"]); ok && m > 0.5 && m < 3.5 {
		return m * 1225.0
	}
	return 0
}

func clampSpeed(spd float64, roleClass string, br float64) float64 {
	if spd < 620 {
		if roleClass == "strike" {
			return 680
		}
		return 780
	}
	if spd > 1520 {
		return 1520
	}
	_ = br
	return spd
}

func collectStringsByKeys(node any, keys ...string) []string {
	keySet := make(map[string]bool, len(keys))
	for _, k := range keys {
		keySet[strings.ToLower(k)] = true
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if keySet[strings.ToLower(k)] {
					if s, ok := val.(string); ok && s != "" {
						out = append(out, s)
						continue
					}
				}
				walk(val)
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(node)
	return out
}

func collectWeaponCounts(node any, out map[string]int) {
	switch x := node.(type) {
	case map[string]any:
		blk := strings.TrimSpace(toString(x["blk"]))
		if blk != "" && isWeaponAssetPath(blk) {
			cnt, ok := toInt(x["bullets"])
			if !ok || cnt <= 0 {
				cnt = 1
			}
			if cnt == 1 {
				cnt = inferRackMultiplier(blk)
			}
			out[strings.ToLower(blk)] += cnt
			return
		}
		for _, val := range x {
			collectWeaponCounts(val, out)
		}
	case []any:
		for _, item := range x {
			collectWeaponCounts(item, out)
		}
	}
}

func inferRackMultiplier(blk string) int {
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(blk, `\`, `/`),)), filepath.Ext(blk))
	for _, n := range []struct {
		suf string
		val int
	}{
		{"_x8", 8}, {"_x6", 6}, {"_x4", 4}, {"_x3", 3}, {"_x2", 2},
		{"_x_8", 8}, {"_x_6", 6}, {"_x_4", 4}, {"_x_3", 3}, {"_x_2", 2},
		{"dual", 2}, {"triple", 3}, {"quad", 4},
	} {
		if strings.Contains(base, n.suf) {
			return n.val
		}
	}
	return 1
}

func collectWeaponSlotsPresets(wsNode any, onPreset func(map[string]int)) {
	if wsNode == nil {
		return
	}
	var slotSlice []map[string]any
	if m, ok := wsNode.(map[string]any); ok {
		slotSlice = asMapSlice(m["WeaponSlot"])
	}
	if len(slotSlice) == 0 {
		// Sometimes WeaponSlots holds presets directly or uses "slot"
		for _, s := range collectPresetMaps(wsNode) {
			wCounts := map[string]int{}
			collectWeaponCounts(s, wCounts)
			if len(wCounts) > 0 {
				onPreset(wCounts)
			}
		}
		return
	}

	// For modular WeaponSlots, find the maximum loadout of each weapon path across valid slots:
	// first track max per slot per weapon kind, then sum compatible slots conservatively.
	bestPerKindTotal := map[string]int{}
	bestExamples := map[string]string{}
	for _, slot := range slotSlice {
		presets := asMapSlice(slot["WeaponPreset"])
		if len(presets) == 0 {
			presets = []map[string]any{slot}
		}
		slotBestKind := map[string]int{}
		slotBestPath := map[string]string{}
		for _, pr := range presets {
			wc := map[string]int{}
			collectWeaponCounts(pr, wc)
			kindSum := map[string]int{}
			for wp, cnt := range wc {
				k := classifyWeaponPath(wp)
				if k == "" {
					continue
				}
				kindSum[k] += cnt
				if _, has := slotBestPath[k]; !has {
					slotBestPath[k] = wp
				}
			}
			for k, cnt := range kindSum {
				if cnt > slotBestKind[k] {
					slotBestKind[k] = cnt
				}
			}
		}
		for k, cnt := range slotBestKind {
			bestPerKindTotal[k] += cnt
			if ex := slotBestPath[k]; ex != "" && bestExamples[k] == "" {
				bestExamples[k] = ex
			}
		}
	}
	if len(bestExamples) > 0 {
		synth := map[string]int{}
		for k, path := range bestExamples {
			synth[path] = bestPerKindTotal[k]
		}
		onPreset(synth)
	}
}

func collectPresetMaps(v any) []map[string]any {
	var out []map[string]any
	switch x := v.(type) {
	case map[string]any:
		if _, hasBlk := x["Weapon"]; hasBlk {
			out = append(out, x)
			return out
		}
		for _, val := range x {
			out = append(out, collectPresetMaps(val)...)
		}
	case []any:
		for _, item := range x {
			out = append(out, collectPresetMaps(item)...)
		}
	}
	return out
}

func isWeaponAssetPath(p string) bool {
	l := strings.ToLower(p)
	return strings.Contains(l, "weapons/") || strings.Contains(l, "bombguns/") || strings.Contains(l, "rocketguns/") || strings.Contains(l, "torpedoes/")
}

func classifyWeaponPath(p string) string {
	l := strings.ToLower(p)
	if !isWeaponAssetPath(l) && !strings.Contains(l, ".blk") {
		return ""
	}
	// Exclude internal cannons, booster pods, fuel tanks, smokepods, countermeasures
	if strings.Contains(l, "cannon") || (strings.Contains(l, "gunpod") && !strings.Contains(l, "rocket")) ||
		strings.Contains(l, "drop_tank") || strings.Contains(l, "fuel_tank") ||
		strings.Contains(l, "aero_smoke") || strings.Contains(l, "booster") {
		return ""
	}
	if strings.Contains(l, "flare") || strings.Contains(l, "chaff") || strings.Contains(l, "countermeasure") {
		return "flare_pod"
	}
	if containsAny(l, "targeting", "lantirn", "litening", "atflir", "sniper", "pave_spike", "pave_tack",
		"damocles", "tiald", "cldp", "sapphir", "kps_", "pod_tgp", "_tgp", "kopyo", "merkuriy", "platan", "atlis") {
		return "tgp_pod"
	}

	// Strict precedence classification (handle both underscored and non-underscored WT weapon filenames!)
	if containsAny(l, "b61", "b_61", "rn_24", "rn24", "rn_28", "rn28", "we_177", "an_52", "_nuke") {
		return "nuke"
	}
	if containsAny(l, "agm_88", "agm88", "agm_45", "agm45", "agm_78", "agm78", "kh_31p", "kh31p",
		"kh_58", "kh58", "kh_25mp", "kh25mp", "kh_28", "kh28", "ld_10", "ld10", "cm_102", "cm102",
		"as_37", "as37", "martel", "alarm") ||
		((strings.Contains(l, "yj_91") || strings.Contains(l, "yj91")) && !containsAny(l, "yj_91as", "yj91as")) {
		return "arm"
	}
	if containsAny(l, "kormoran", "as_34", "as34", "exocet", "am_39", "am39", "harpoon", "agm_84d", "agm84d",
		"agm_84l", "agm84l", "kh_31a", "kh31a", "kh_35", "kh35", "yj_83", "yj83", "yj_91as", "yj91as",
		"yj_12", "yj12", "rb_04", "rb04", "rb_15", "rb15", "penguin", "agm_119", "agm119",
		"us_asm_1", "jp_asm_1", "jp_asm_2", "asm_1_", "asm_2_", "type_80", "type_93", "sea_eagle", "marte", "c_802", "torpedo") {
		return "ashm"
	}
	if containsAny(l, "kh_59", "kh59", "kd_88", "kd88", "akd_88", "akd88", "kh_38", "kh38",
		"agm_84e", "agm84e", "agm_84h", "agm84h", "slam", "agm_130", "agm130", "agm_158", "agm158",
		"jassm", "storm_shadow", "scalp", "taurus", "popeye", "agm_142", "agm142", "delilah") {
		return "standoff_cruise"
	}
	if containsAny(l, "agm_154", "agm154", "jsow", "gbu_39", "gbu39", "gbu_53", "gbu53", "sdb",
		"aasm", "hammer", "grom_1", "grom1", "grom_2", "grom2", "umpk", "umpb",
		"ls_6", "ls6", "ft_1", "ft_3", "ft_5", "gb250", "gb500", "gb1000", "gb_250", "gb_500", "gb_1000",
		"gbu_31", "gbu31", "gbu_32", "gbu32", "gbu_38", "gbu38", "gbu_54", "gbu54", "gbu_62", "gbu62", "jdam",
		"spice", "agm_62", "agm62", "walleye", "gbu_15", "gbu15", "gbu_8", "gbu8",
		"kab_500s", "kab500s", "kab_250s", "kab250s", "kab_1500s", "kab1500s", "upab", "paveway_iv") {
		return "glide_gps"
	}
	if containsAny(l, "gbu_10", "gbu10", "gbu_12", "gbu12", "gbu_16", "gbu16", "gbu_24", "gbu24",
		"gbu_27", "gbu27", "gbu_28", "gbu28", "gbu_48", "gbu48", "gbu_49", "gbu49", "paveway",
		"kab_500l", "kab500l", "kab_500kr", "kab500kr", "kab_1500l", "kab1500l", "kab_1500kr", "kab1500kr",
		"kab_250lg", "kab250lg", "bgl_", "griffin", "lizard", "lt_2", "lt2", "ls_500", "tg_250", "tg_500") {
		return "lgb"
	}
	if containsAny(l, "agm_65", "agm65", "maverick", "kh_25", "kh25", "kh_29", "kh29", "kh_23", "kh23",
		"kh_66", "kh66", "as_30", "as30", "as_20", "as20", "brimstone",
		"rb_75", "rb75", "rb_05", "rb05", "pgm_500", "pgm500", "pgm_2000", "pgm2000",
		"agm_12", "agm12", "bullpup", "aj_168", "akd_10", "ba_7", "s_25l", "s25l") {
		return "agm_tactical"
	}
	if containsAny(l, "aim_120", "aim120", "amraam", "r_77", "r77", "rvv_ae", "rvv_sd", "pl_12", "pl12",
		"sd_10", "sd10", "pl_15", "pl15", "mica_em", "micaem", "meteor", "derby", "aam_4", "aam4",
		"aim_54", "aim54", "fakour", "darter", "rb_99", "rb99", "aat_1") {
		return "aam_arh"
	}
	if containsAny(l, "aim_7", "aim7", "sparrow", "r_27r", "r27r", "r_27er", "r27er", "r_24r", "r24r",
		"r_23r", "r23r", "r_3r", "r3r", "r_4r", "r4r", "r_40r", "r40r", "skyflash",
		"rb_71", "rb71", "super_530", "r_530", "r530", "aspide", "pl_11", "pl11", "aim_9c", "aim9c", "matra_r530") {
		return "aam_sarh"
	}
	if containsAny(l, "aim_9", "aim9", "r_60", "r60", "r_73", "r73", "r_74", "r74",
		"r_27t", "r27t", "r_27et", "r27et", "r_24t", "r24t", "r_23t", "r23t", "r_13", "r13", "r_3s", "r3s",
		"magic", "r_550", "r550", "python", "shafrir", "pl_5", "pl5", "pl_7", "pl7", "pl_8", "pl8",
		"pl_9", "pl9", "pl_10", "pl10", "aam_3", "aam3", "aam_5", "aam5", "iris_t", "irist",
		"asraam", "mica_ir", "micair", "rb_24", "rb24", "rb_74", "rb74", "sraam", "red_top", "firestreak") {
		return "aam_ir"
	}
	if strings.Contains(l, "bombguns/") || containsAny(l, "fab_", "ofab_", "kab_", "mk_8", "mk8", "m117", "blu_", "napalm", "incendiary", "bomb", "mc_1000", "mc_2000", "type_250", "type_500", "sampa") {
		return "dumb_bombs"
	}
	if strings.Contains(l, "rocketguns/") || containsAny(l, "ffar", "zuni", "hydra", "s_5", "s_8", "s_13", "s_24", "s_25", "sneb", "crv7", "mighty_mouse", "araks", "rocket") {
		return "rockets"
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func buildSortedCapabilities(capsMap map[string]*weaponAgg, hasCCRP bool) []model.WeaponCapability {
	order := []string{
		"glide_gps", "standoff_cruise", "arm", "agm_tactical", "lgb",
		"ashm", "nuke", "dumb_bombs", "rockets",
		"aam_arh", "aam_sarh", "aam_ir",
	}
	out := make([]model.WeaponCapability, 0, len(capsMap))
	for _, kind := range order {
		agg := capsMap[kind]
		if agg == nil {
			continue
		}
		examples := make([]string, 0, len(agg.examples))
		for ex := range agg.examples {
			examples = append(examples, ex)
		}
		sort.Strings(examples)
		if len(examples) > 4 {
			examples = examples[:4]
		}
		spec := weaponKindDefaults(kind, examples, hasCCRP)
		spec.Kind = kind
		spec.MaxCount = agg.maxCount
		spec.Examples = examples
		out = append(out, spec)
	}
	return out
}

func weaponKindDefaults(kind string, examples []string, hasCCRP bool) model.WeaponCapability {
	joined := strings.ToLower(strings.Join(examples, " "))
	switch kind {
	case "glide_gps":
		// Distinguish long-range glide bombs from shorter JDAM/Walleye/GBU-8
		if containsAny(joined, "154", "jsow", "39", "53", "sdb", "aasm", "hammer", "grom", "umpk", "umpb", "ls-6", "ls 6", "paveway iv") {
			return model.WeaponCapability{Label: "Long-Range Glide / GPS Bomb", MinRangeKm: 24, MaxRangeKm: 44, OptAltM: 6500, SpeedMs: 260}
		}
		return model.WeaponCapability{Label: "Guided Glide / JDAM Bomb", MinRangeKm: 13, MaxRangeKm: 24, OptAltM: 4200, SpeedMs: 250}
	case "standoff_cruise":
		return model.WeaponCapability{Label: "Standoff Cruise / Long-Range AGM", MinRangeKm: 24, MaxRangeKm: 62, OptAltM: 2600, SpeedMs: 310}
	case "arm":
		if containsAny(joined, "45", "shrike", "25mp") {
			return model.WeaponCapability{Label: "Early Anti-Radiation Missile", MinRangeKm: 16, MaxRangeKm: 28, OptAltM: 4500, SpeedMs: 520}
		}
		return model.WeaponCapability{Label: "Supersonic Anti-Radiation Missile", MinRangeKm: 32, MaxRangeKm: 52, OptAltM: 8200, SpeedMs: 680}
	case "agm_tactical":
		if containsAny(joined, "38", "brimstone") {
			return model.WeaponCapability{Label: "Long-Range Tactical AGM", MinRangeKm: 16, MaxRangeKm: 28, OptAltM: 3200, SpeedMs: 380}
		}
		return model.WeaponCapability{Label: "Tactical Air-to-Ground Missile", MinRangeKm: 10, MaxRangeKm: 17, OptAltM: 1800, SpeedMs: 330}
	case "lgb":
		return model.WeaponCapability{Label: "Laser-Guided Bomb", MinRangeKm: 8, MaxRangeKm: 15, OptAltM: 3600, SpeedMs: 260}
	case "ashm":
		return model.WeaponCapability{Label: "Anti-Ship Missile", MinRangeKm: 24, MaxRangeKm: 42, OptAltM: 55, SpeedMs: 310}
	case "nuke":
		return model.WeaponCapability{Label: "Tactical Nuclear Bomb", MinRangeKm: 7, MaxRangeKm: 12, OptAltM: 90, SpeedMs: 320}
	case "dumb_bombs":
		if hasCCRP {
			return model.WeaponCapability{Label: "CCRP Unguided / Toss Bombs", MinRangeKm: 4.5, MaxRangeKm: 8.5, OptAltM: 180, SpeedMs: 290}
		}
		return model.WeaponCapability{Label: "Unguided Bombs (Low Pass)", MinRangeKm: 1.8, MaxRangeKm: 4.0, OptAltM: 90, SpeedMs: 270}
	case "rockets":
		return model.WeaponCapability{Label: "Heavy / Podded Rockets", MinRangeKm: 2.5, MaxRangeKm: 5.5, OptAltM: 120, SpeedMs: 550}
	case "aam_arh":
		return model.WeaponCapability{Label: "Fox-3 Active Radar (ARH)", MinRangeKm: 18, MaxRangeKm: 50, OptAltM: 7500, SpeedMs: 1100}
	case "aam_sarh":
		return model.WeaponCapability{Label: "Fox-1 Semi-Active Radar (SARH)", MinRangeKm: 8, MaxRangeKm: 24, OptAltM: 5200, SpeedMs: 950}
	case "aam_ir":
		return model.WeaponCapability{Label: "Fox-2 Infrared Dogfight (IR)", MinRangeKm: 1.5, MaxRangeKm: 6.5, OptAltM: 2800, SpeedMs: 820}
	}
	return model.WeaponCapability{Label: kind}
}

func buildAircraftTags(roleClass string, br float64, hasRadar, hasRWR, hasTGP, hasCCRP, hasCCIP, hasFlares bool, caps []model.WeaponCapability) []string {
	tags := []string{roleClass, fmt.Sprintf("BR %.1f", br)}
	if hasRadar {
		tags = append(tags, "Radar")
	}
	if hasRWR {
		tags = append(tags, "RWR")
	}
	if hasTGP {
		tags = append(tags, "TGP")
	}
	if hasCCRP {
		tags = append(tags, "CCRP")
	}
	if hasCCIP {
		tags = append(tags, "CCIP")
	}
	if hasFlares {
		tags = append(tags, "CM")
	}
	for _, c := range caps {
		switch c.Kind {
		case "glide_gps":
			tags = append(tags, "Glide/GPS")
		case "standoff_cruise":
			tags = append(tags, "Standoff-AGM")
		case "arm":
			tags = append(tags, "ARM")
		case "ashm":
			tags = append(tags, "AShM")
		case "aam_arh":
			tags = append(tags, "Fox-3")
		case "aam_sarh":
			tags = append(tags, "Fox-1")
		case "agm_tactical":
			tags = append(tags, "AGM")
		case "lgb":
			tags = append(tags, "LGB")
		}
	}
	return tags
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func toBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case uint32:
		return int(n), true
	case uint64:
		return int(n), true
	case float32:
		return int(n), true
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	}
	return 0, false
}

func asMapSlice(v any) []map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return []map[string]any{x}
	case []map[string]any:
		return x
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}
