package decoder

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl"
	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/carve"
	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/game"
	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/packet"
	packetecs2 "github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/packet/parser/ecs2"
	packetfm "github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/packet/parser/fm"
	packetslot "github.com/maxsupermanhd/wrpl-inspector/v3/wrpl/packet/parser/slot"
	"github.com/wttac/wt-tac/internal/discovery"
	"github.com/wttac/wt-tac/internal/model"
)

//go:embed data/ecshashes.json
var embeddedECSHashes []byte

var (
	ecsOnce   sync.Once
	ecsHashes packetecs2.ComponentHashMaps
	ecsErr    error

	clanTagPrefixRe = regexp.MustCompile(`^(?:\[[^\]]+\]|\([^\)]+\)|-[^-]+-|\*[^*]+\*|=[^=]+=)\s*`)
)

func getECSHashes() (packetecs2.ComponentHashMaps, error) {
	ecsOnce.Do(func() {
		chms, err := packetecs2.ReadComponentHashMaps(bytes.NewReader(embeddedECSHashes))
		if err != nil {
			ecsErr = fmt.Errorf("parsing embedded ecshashes.json: %w", err)
			return
		}
		ecsHashes = *chms
	})
	return ecsHashes, ecsErr
}

// CurrentDecodeVersion bumps whenever decoder fixes (e.g. 2.63 FM target bit,
// UnitStorage specific weapon extraction) invalidate older cached .decoded.json files.
const CurrentDecodeVersion = 2

// DecodeFile parses a War Thunder .wrpl replay file and produces a full DecodedMatch
// including flight tracks for all players, kills, damages, awards, chat, ECS ordnance
// events, nuke bursts, player coaching review, and enemy team analysis.
func DecodeFile(replayPath string, focusPlayer string) (*model.DecodedMatch, error) {
	chms, err := getECSHashes()
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(replayPath)
	if err != nil {
		return nil, fmt.Errorf("stat replay: %w", err)
	}
	fileBytes, err := os.ReadFile(replayPath)
	if err != nil {
		return nil, fmt.Errorf("reading replay: %w", err)
	}

	// Run carve.CarveReplay and live ECS ordnance inspection concurrently on immutable fileBytes.
	var (
		wg          sync.WaitGroup
		carved      *carve.CarvedReplay
		resultsBlk  map[string]any
		header      wrpl.WRPLHeader
		carveErr    error
		ordRaw      []rawOrdnanceEvent
		ordPaths    map[*packetecs2.Entity][]game.SpaceTime
		ordLoadouts map[*packetecs2.Entity]entityLoadout
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		rpl, openErr := wrpl.OpenReplay(bytes.NewReader(fileBytes), true, true, true)
		if openErr != nil {
			carveErr = fmt.Errorf("opening replay: %w", openErr)
			return
		}
		defer rpl.Close()
		header = rpl.Header
		if len(rpl.Results) > 0 {
			if rb, pbErr := wrpl.ParseBlk(rpl.Results); pbErr == nil {
				resultsBlk = rb
			}
		}
		c, cErr := carve.CarveReplay(map[int]*wrpl.ReplayReader{0: rpl}, chms)
		if cErr != nil {
			carveErr = fmt.Errorf("carving replay: %w", cErr)
			return
		}
		carved = c
	}()

	go func() {
		defer wg.Done()
		ordRaw, ordPaths, ordLoadouts = extractOrdnancePass(fileBytes, chms)
	}()

	wg.Wait()
	if carveErr != nil {
		return nil, carveErr
	}

	return buildDecodedMatch(replayPath, info, header, resultsBlk, carved, ordRaw, ordPaths, ordLoadouts, focusPlayer), nil
}

// DecodeAndCache decodes a replay (or returns cached <cacheDir>/<id>.decoded.json if
// available and force is false) and persists both .decoded.json and .meta.json.
func DecodeAndCache(meta model.ReplayMeta, cacheDir string, focusPlayer string, force bool) (*model.DecodedMatch, error) {
	if meta.ID == "" {
		meta.ID = discovery.BuildReplayID(meta.SessionHex, filepath.Base(meta.FilePath))
	}
	decodedPath := filepath.Join(cacheDir, meta.ID+".decoded.json")
	metaPath := filepath.Join(cacheDir, meta.ID+".meta.json")

	if !force && cacheDir != "" {
		if raw, err := os.ReadFile(decodedPath); err == nil {
			var cached model.DecodedMatch
			if json.Unmarshal(raw, &cached) == nil && cached.Meta.ID != "" && cached.DecodeVersion >= CurrentDecodeVersion {
				if focusPlayer == "" || strings.EqualFold(cached.Review.PlayerName, stripClanTag(focusPlayer)) || strings.EqualFold(cached.Review.PlayerName, focusPlayer) {
					if ai := LoadAIAnalysis(cacheDir, cached.Meta.ID); ai != nil {
						cached.AIAnalysis = ai
						cached.Meta.AIStatus = "analyzed"
						cached.Meta.AIGrade = ai.Grade
						cached.Meta.AIHeadline = ai.Headline
						cached.Meta.AIUpdatedAt = ai.GeneratedAt
					}
					return &cached, nil
				}
			}
		}
	}

	decoded, err := DecodeFile(meta.FilePath, focusPlayer)
	if err != nil {
		return nil, err
	}
	if meta.ID != "" {
		decoded.Meta.ID = meta.ID
	}
	decoded.Meta.Decoded = true
	if ai := LoadAIAnalysis(cacheDir, decoded.Meta.ID); ai != nil {
		decoded.AIAnalysis = ai
		decoded.Meta.AIStatus = "analyzed"
		decoded.Meta.AIGrade = ai.Grade
		decoded.Meta.AIHeadline = ai.Headline
		decoded.Meta.AIUpdatedAt = ai.GeneratedAt
	}

	if cacheDir != "" {
		if err := os.MkdirAll(cacheDir, 0755); err == nil {
			if data, err := json.Marshal(decoded); err == nil {
				_ = os.WriteFile(decodedPath, data, 0644)
			}
			if mData, err := json.Marshal(decoded.Meta); err == nil {
				_ = os.WriteFile(metaPath, mData, 0644)
			}
		}
	}
	return decoded, nil
}

type entityLoadout struct {
	ARH  []string
	IR   []string
	AGM  []string
	Bomb []string
	Nuke string
}

type rawOrdnanceEvent struct {
	TimeMs   uint32
	PlayerID uint64
	Player   string
	Team     int
	Craft    string
	Kind     string // bomb | rocket | arh
	PropID   uint32
	OwnerEnt *packetecs2.Entity
}

func extractOrdnancePass(fileBytes []byte, chms packetecs2.ComponentHashMaps) ([]rawOrdnanceEvent, map[*packetecs2.Entity][]game.SpaceTime, map[*packetecs2.Entity]entityLoadout) {
	rpl, err := wrpl.OpenReplay(bytes.NewReader(fileBytes), false, true, false)
	if err != nil {
		return nil, nil, nil
	}
	defer rpl.Close()

	ecsp := packetecs2.NewPacketECSParser(chms)
	fmp := &packetfm.PacketFlightModelParser{KeepResults: true, ECS: &ecsp.Mgr, ReplayVersion: uint32(rpl.Header.Version)}
	sltp := &packetslot.PacketSlotParser{}
	pm := packet.NewParserMatcher([]packet.PacketParser{ecsp, sltp, fmp})

	resolveOwner := func(e *packetecs2.Entity) (uint64, string, int, string) {
		if e == nil {
			return 0, "", 0, ""
		}
		modelName, _ := packetecs2.GetObjectData[string](&e.Data, "unit__className")
		idx, ok := packetecs2.GetObjectData[int32](&e.Data, "unit__playerId")
		if ok && idx >= 0 && idx < 256 && sltp.Players[idx] != nil {
			p := sltp.Players[idx]
			name := p.Uid.Name
			if p.RealNick != "" {
				name = p.RealNick
			}
			return uint64(p.Uid.Player_id), name, int(p.Team), modelName
		}
		return 0, "", 0, modelName
	}

	var events []rawOrdnanceEvent
	loadouts := make(map[*packetecs2.Entity]entityLoadout)
	lastMsgIdx := 0
	r := packet.NewPacketStreamReader(rpl.PacketStream)
	pk := &packet.Packet{}
	for {
		isEOF, readErr := r.ReadPacket(pk)
		if isEOF || readErr != nil {
			break
		}
		pm.MatchIgnoreData(pk)
		for lastMsgIdx < len(ecsp.Messages) {
			em := ecsp.Messages[lastMsgIdx]
			lastMsgIdx++
			if em.Control != 0x24 && em.Control != 0x25 {
				continue
			}
			for _, m := range em.Messages {
				td := ecsp.TemplateDefs[m.Template]
				if td == nil {
					continue
				}
				tn := strings.ToLower(td.Name)
				isAircraft := strings.Contains(tn, "aircraft") || strings.Contains(tn, "player_unit")
				isBomb := tn == "bomb" || strings.Contains(tn, "bomb")
				isARH := tn == "rocket+arh_shell" || strings.Contains(tn, "arh")
				isRocket := !isARH && (tn == "rocket" || strings.Contains(tn, "rocket") || strings.Contains(tn, "guid") || strings.Contains(tn, "missile"))
				if !isAircraft && !isBomb && !isARH && !isRocket {
					continue
				}
				for _, parsed := range m.Parsed {
					ent, ok := parsed.(*packetecs2.Entity)
					if !ok {
						continue
					}
					if isAircraft {
						if us, okU := packetecs2.GetObjectData[packetecs2.UnitStorage](&ent.Data, "unit_storage__aircraft"); okU && len(us.Raw) > 0 {
							craft, _ := packetecs2.GetObjectData[string](&ent.Data, "unit__className")
							loadouts[ent] = parseAircraftUnitStorage(us.Raw, craft)
						}
					}
					if isBomb {
						if bk, ok2 := packetecs2.GetObjectData[packetecs2.Rocket](&ent.Data, "bomb_component"); ok2 {
							e1 := ecsp.Mgr.Entities[packetecs2.EntityID(bk.Eid1).Index()]
							pid, pname, team, craft := resolveOwner(e1)
							if pid != 0 {
								events = append(events, rawOrdnanceEvent{
									TimeMs: em.PacketTime, PlayerID: pid, Player: pname, Team: team,
									Craft: craft, Kind: "bomb", PropID: bk.Prop, OwnerEnt: e1,
								})
							}
							continue
						}
					}
					if rk, ok2 := packetecs2.GetObjectData[packetecs2.Rocket](&ent.Data, "rocket_component"); ok2 {
						e1 := ecsp.Mgr.Entities[packetecs2.EntityID(rk.Eid1).Index()]
						pid, pname, team, craft := resolveOwner(e1)
						if pid != 0 {
							kind := "rocket"
							if isARH {
								kind = "arh"
							}
							events = append(events, rawOrdnanceEvent{
								TimeMs: em.PacketTime, PlayerID: pid, Player: pname, Team: team,
								Craft: craft, Kind: kind, PropID: rk.Prop, OwnerEnt: e1,
							})
						}
					}
				}
			}
		}
		pk.Seq++
	}

	paths := make(map[*packetecs2.Entity][]game.SpaceTime)
	for _, e0 := range fmp.Results {
		for _, entry := range e0.Entries {
			if entry.Data == nil || entry.ResolvedEntity == nil {
				continue
			}
			if !isValidWorldPos(float64(entry.Data.PosX), float64(entry.Data.PosY), float64(entry.Data.PosZ)) {
				continue
			}
			paths[entry.ResolvedEntity] = append(paths[entry.ResolvedEntity], game.SpaceTime{
				Time: e0.CurrentTime,
				X:    float64(entry.Data.PosX),
				Y:    float64(entry.Data.PosY),
				Z:    float64(entry.Data.PosZ),
			})
		}
	}
	for e := range paths {
		slices.SortFunc(paths[e], func(a, b game.SpaceTime) int {
			if a.Time < b.Time {
				return -1
			}
			if a.Time > b.Time {
				return 1
			}
			return 0
		})
	}
	return events, paths, loadouts
}

func extractASCIIRuns(raw []byte) []string {
	var out []string
	var cur []byte
	for _, b := range raw {
		if b >= 32 && b <= 126 {
			cur = append(cur, b)
		} else {
			if len(cur) >= 3 {
				out = append(out, string(cur))
			}
			cur = cur[:0]
		}
	}
	if len(cur) >= 3 {
		out = append(out, string(cur))
	}
	return out
}

func appendUniqueStr(dst []string, v string) []string {
	if v == "" || slices.Contains(dst, v) {
		return dst
	}
	return append(dst, v)
}

// parseAircraftUnitStorage extracts the player's actual loaded pylon weapons for a sortie
// from the ECS unit_storage__aircraft blob (e.g. aim_120d_slot7, r77_fuse_x2_slot6, agm_154a1_slot8, b61_30kt_nt).
func parseAircraftUnitStorage(raw []byte, craft string) entityLoadout {
	var lo entityLoadout
	runs := extractASCIIRuns(raw)
	if len(runs) == 0 {
		return lo
	}
	craftLow := strings.ToLower(craft)
	allText := strings.ToLower(strings.Join(runs, " "))

	// Check nuke killstreak weapon name anywhere in blob (these don't use custom slot lists)
	if strings.Contains(allText, "b61_30kt") {
		lo.Nuke = "us_b61_30kt"
	} else if strings.Contains(allText, "b61_5kt") {
		lo.Nuke = "us_b61_5kt"
	} else if strings.Contains(allText, "rn_28") {
		lo.Nuke = "su_rn_28"
	} else if strings.Contains(allText, "rn_24") {
		lo.Nuke = "su_rn_24"
	}

	// Find last "slot" or "preset" header so we read ONLY the actually equipped pylons (not all unlocked mods!)
	startIdx := -1
	for i := len(runs) - 1; i >= 0; i-- {
		low := strings.ToLower(runs[i])
		if low == "slot" || low == "preset" {
			startIdx = i + 1
			break
		}
	}
	var slotTokens []string
	if startIdx >= 0 && startIdx < len(runs) {
		slotTokens = runs[startIdx:]
	} else {
		slotTokens = runs
	}

	hasR771Mod := strings.Contains(allText, "r_77_1") ||
		strings.Contains(craftLow, "su_30sm2") ||
		strings.Contains(craftLow, "su_35s") ||
		strings.Contains(craftLow, "su_30sm") ||
		strings.Contains(craftLow, "mig_35")
	hasAim120CMod := strings.Contains(allText, "aim_120c") || strings.Contains(allText, "aim_120b_c")

	for _, tok := range slotTokens {
		s := strings.ToLower(tok)
		// Skip generic headers or countermeasure pods
		if strings.Contains(s, "countermeasure") || strings.Contains(s, "chaff") || strings.Contains(s, "flare") || strings.Contains(s, "fuel_tank") || strings.Contains(s, "pod") {
			continue
		}
		// ARH BVR Missiles (specific variants!)
		switch {
		case strings.Contains(s, "aim_120d") || strings.Contains(s, "aim120d"):
			lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120d")
		case strings.Contains(s, "aim_120c") || strings.Contains(s, "aim120c"):
			lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120c_5")
		case strings.Contains(s, "aim_120b") || strings.Contains(s, "aim120b"):
			if hasAim120CMod {
				lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120c_5")
			} else {
				lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120b")
			}
		case strings.Contains(s, "aim_120a") || strings.Contains(s, "aim120a"):
			lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120a")
		case strings.Contains(s, "aim_120") || strings.Contains(s, "aim120"):
			lo.ARH = appendUniqueStr(lo.ARH, "us_aim_120b")
		case strings.Contains(s, "r_77_1") || strings.Contains(s, "r77_1"):
			lo.ARH = appendUniqueStr(lo.ARH, "su_r_77_1")
		case strings.Contains(s, "r_77") || strings.Contains(s, "r77"):
			if hasR771Mod {
				lo.ARH = appendUniqueStr(lo.ARH, "su_r_77_1")
			} else {
				lo.ARH = appendUniqueStr(lo.ARH, "su_r_77")
			}
		case strings.Contains(s, "pl15") || strings.Contains(s, "pl_15"):
			lo.ARH = appendUniqueStr(lo.ARH, "cn_pl15")
		case strings.Contains(s, "pl12a") || strings.Contains(s, "pl_12a"):
			lo.ARH = appendUniqueStr(lo.ARH, "cn_pl12a")
		case strings.Contains(s, "pl12") || strings.Contains(s, "pl_12"):
			lo.ARH = appendUniqueStr(lo.ARH, "cn_pl12")
		case strings.Contains(s, "sd_10") || strings.Contains(s, "sd10"):
			lo.ARH = appendUniqueStr(lo.ARH, "cn_sd_10")
		case strings.Contains(s, "mica_em"):
			lo.ARH = appendUniqueStr(lo.ARH, "fr_mica_em")
		case strings.Contains(s, "meteor"):
			lo.ARH = appendUniqueStr(lo.ARH, "eu_meteor")
		case strings.Contains(s, "aam_4") || strings.Contains(s, "aam4"):
			lo.ARH = appendUniqueStr(lo.ARH, "jp_aam_4")
		case strings.Contains(s, "derby"):
			lo.ARH = appendUniqueStr(lo.ARH, "il_derby")
		case strings.Contains(s, "aim_54") || strings.Contains(s, "aim54"):
			lo.ARH = appendUniqueStr(lo.ARH, "us_aim_54c")
		case strings.Contains(s, "fakour"):
			lo.ARH = appendUniqueStr(lo.ARH, "ir_fakour_90")
		case strings.Contains(s, "r_27er"):
			lo.ARH = appendUniqueStr(lo.ARH, "su_r_27er")

		// IR AAMs
		case strings.Contains(s, "aim_9x") || strings.Contains(s, "aim9x"):
			lo.IR = appendUniqueStr(lo.IR, "us_aim_9x_block_2")
		case strings.Contains(s, "aim_9m") || strings.Contains(s, "aim9m"):
			lo.IR = appendUniqueStr(lo.IR, "us_aim_9m")
		case strings.Contains(s, "aim_9l") || strings.Contains(s, "aim9l"):
			lo.IR = appendUniqueStr(lo.IR, "us_aim_9l")
		case strings.Contains(s, "r74m2") || strings.Contains(s, "r_74m2"):
			lo.IR = appendUniqueStr(lo.IR, "su_r_74m2")
		case strings.Contains(s, "r_73") || strings.Contains(s, "r73"):
			lo.IR = appendUniqueStr(lo.IR, "su_r_73")
		case strings.Contains(s, "pl10") || strings.Contains(s, "pl_10"):
			lo.IR = appendUniqueStr(lo.IR, "cn_pl10")
		case strings.Contains(s, "pl8") || strings.Contains(s, "pl_8"):
			lo.IR = appendUniqueStr(lo.IR, "cn_pl8")
		case strings.Contains(s, "mica_ir"):
			lo.IR = appendUniqueStr(lo.IR, "fr_mica_ir")
		case strings.Contains(s, "aam_5") || strings.Contains(s, "aam5"):
			lo.IR = appendUniqueStr(lo.IR, "jp_aam_5")
		case strings.Contains(s, "aam_3") || strings.Contains(s, "aam3"):
			lo.IR = appendUniqueStr(lo.IR, "jp_aam_3")
		case strings.Contains(s, "magic_2") || strings.Contains(s, "magic2"):
			lo.IR = appendUniqueStr(lo.IR, "fr_magic_2")
		case strings.Contains(s, "python_4") || strings.Contains(s, "python4"):
			lo.IR = appendUniqueStr(lo.IR, "il_python_4")
		case strings.Contains(s, "iris_t") || strings.Contains(s, "irist"):
			lo.IR = appendUniqueStr(lo.IR, "eu_iris_t")

		// Standoff AGMs / Cruise / Anti-Ship / ARM
		case strings.Contains(s, "agm_154c1") || strings.Contains(s, "agm154c1"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_154c1_jsow")
		case strings.Contains(s, "agm_154a1") || strings.Contains(s, "agm154a1"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_154a1_jsow")
		case strings.Contains(s, "agm_154") || strings.Contains(s, "agm154") || strings.Contains(s, "jsow"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_154_jsow")
		case strings.Contains(s, "kh_38mt"):
			lo.AGM = appendUniqueStr(lo.AGM, "su_kh_38mt")
		case strings.Contains(s, "kh_38ml"):
			lo.AGM = appendUniqueStr(lo.AGM, "su_kh_38ml")
		case strings.Contains(s, "kh_31pd") || strings.Contains(s, "kh_31p"):
			lo.AGM = appendUniqueStr(lo.AGM, "su_kh_31pd")
		case strings.Contains(s, "kh_31ad") || strings.Contains(s, "kh_31a"):
			lo.AGM = appendUniqueStr(lo.AGM, "su_kh_31ad")
		case strings.Contains(s, "kh_59"):
			lo.AGM = appendUniqueStr(lo.AGM, "su_kh_59mk")
		case strings.Contains(s, "kd_88") || strings.Contains(s, "kd88"):
			lo.AGM = appendUniqueStr(lo.AGM, "cn_kd_88")
		case strings.Contains(s, "agm_88") || strings.Contains(s, "harm"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_88_harm")
		case strings.Contains(s, "agm_84h"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_84h_slamer")
		case strings.Contains(s, "agm_84"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_84d_harpoon")
		case strings.Contains(s, "agm_65"):
			lo.AGM = appendUniqueStr(lo.AGM, "us_agm_65")
		case strings.Contains(s, "brimstone"):
			lo.AGM = appendUniqueStr(lo.AGM, "uk_brimstone")
		case strings.Contains(s, "aasm") || strings.Contains(s, "hammer"):
			lo.AGM = appendUniqueStr(lo.AGM, "fr_aasm_hammer")

		// Guided / Ballistic Bombs
		case strings.Contains(s, "gbu_53") || strings.Contains(s, "gbu53"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_53_sdb2")
		case strings.Contains(s, "gbu_39") || strings.Contains(s, "gbu39"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_39_sdb")
		case strings.Contains(s, "gbu_38"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_38_jdam")
		case strings.Contains(s, "gbu_31"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_31_jdam")
		case strings.Contains(s, "gbu_15"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_15")
		case strings.Contains(s, "gbu_24"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_24")
		case strings.Contains(s, "gbu_12"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "us_gbu_12")
		case strings.Contains(s, "kab_1500"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "su_kab_1500")
		case strings.Contains(s, "kab_500"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "su_kab_500")
		case strings.Contains(s, "fab_3000"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "su_fab_3000")
		case strings.Contains(s, "fab_1500"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "su_fab_1500")
		case strings.Contains(s, "fab_500"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "su_fab_500")
		case strings.Contains(s, "ls_6"):
			lo.Bomb = appendUniqueStr(lo.Bomb, "cn_ls_6")
		}
	}
	return lo
}

func buildDecodedMatch(
	replayPath string,
	info os.FileInfo,
	h wrpl.WRPLHeader,
	resultsBlk map[string]any,
	carved *carve.CarvedReplay,
	ordRaw []rawOrdnanceEvent,
	ordPaths map[*packetecs2.Entity][]game.SpaceTime,
	ordLoadouts map[*packetecs2.Entity]entityLoadout,
	focusPlayer string,
) *model.DecodedMatch {
	level := cstr(h.Raw_Level[:])
	levelSettings := cstr(h.Raw_LevelSettings[:])
	battleType := cstr(h.Raw_BattleType[:])
	battleClass := cstr(h.Raw_BattleClass[:])
	environment := cstr(h.Raw_Environment[:])
	visibility := cstr(h.Raw_Visibility[:])
	locName := cstr(h.Raw_LocName[:])

	sessionHex := h.SessionHEX()
	fileName := filepath.Base(replayPath)
	id := discovery.BuildReplayID(sessionHex, fileName)
	gameType := discovery.ClassifyGameType(level, levelSettings, battleType, locName)
	isMirror := strings.Contains(strings.ToLower(battleType+" "+levelSettings), "mirror")
	mapID := discovery.DeriveMapID(level, battleType)
	mapLabel := discovery.FormatMapLabel(mapID)

	var author string
	if resultsBlk != nil {
		if a, ok := resultsBlk["author"].(string); ok {
			author = a
		}
	}

	durationS := carved.GameDuration
	if durationS <= 0 {
		durationS = maxEntityTimeSec(carved.Entities)
	}
	if durationS < 0 {
		durationS = 0
	}

	mapSpanKm := detectMapSpanKm(mapID, carved)

	st := time.Unix(int64(h.StartTime), 0)
	headerModel := model.ReplayHeader{
		SessionID:      h.SessionID,
		SessionHex:     sessionHex,
		Version:        h.Version,
		IsServer:       h.IsServer(),
		Difficulty:     h.Difficulty,
		DifficultyName: difficultyName(h.Difficulty),
		Level:          level,
		LevelSettings:  levelSettings,
		BattleType:     battleType,
		BattleClass:    battleClass,
		Environment:    environment,
		Visibility:     visibility,
		LocName:        locName,
		StartTimeUnix:  h.StartTime,
		StartTimeLocal: st.Local().Format(time.RFC3339),
		DurationS:      round1(durationS),
		TeamWon:        int(carved.TeamWon),
		MapID:          mapID,
		MapSpanKm:      mapSpanKm,
		GameType:       gameType,
		IsMirror:       isMirror,
	}

	// Build player lookup and crafts from both carved.Players and carved.Entities.
	playersByID := make(map[uint64]carve.SessionPlayer, len(carved.Players))
	entityCraftsByPlayer := make(map[uint64][]string)
	entitySamplesByPlayer := make(map[uint64]int)
	for _, ent := range carved.Entities {
		if ent.PlayerID == 0 {
			continue
		}
		entitySamplesByPlayer[ent.PlayerID] += len(ent.Path)
		if ent.ModelName != "" && !slices.Contains(entityCraftsByPlayer[ent.PlayerID], ent.ModelName) {
			entityCraftsByPlayer[ent.PlayerID] = append(entityCraftsByPlayer[ent.PlayerID], ent.ModelName)
		}
	}
	for _, p := range carved.Players {
		playersByID[p.PlayerID] = p
	}

	focusID := resolveFocusPlayer(focusPlayer, resultsBlk, carved.Players, entitySamplesByPlayer)

	// Sample flight tracks for ALL players.
	otherIntervalMs := uint32(6000)
	focusIntervalMs := uint32(5000)
	if gameType == model.ModeAirRB {
		otherIntervalMs = 3000
		focusIntervalMs = 2000
	}

	var tracks []model.FlightTrack
	tracksByPlayer := make(map[uint64][]model.FlightTrack)
	entPathByKey := make(map[entityKey][]game.SpaceTime)

	for _, ent := range carved.Entities {
		if ent.PlayerID == 0 || len(ent.Path) == 0 {
			continue
		}
		entPathByKey[entityKey{playerID: ent.PlayerID, entityIdx: ent.EntityIndex}] = []game.SpaceTime(ent.Path)
		intervalMs := otherIntervalMs
		if ent.PlayerID == focusID {
			intervalMs = focusIntervalMs
		}
		p := playersByID[ent.PlayerID]
		ft := sampleFlightTrack(ent, p.Name, int(p.Team), intervalMs)
		if len(ft.Points) > 0 {
			tracks = append(tracks, ft)
			tracksByPlayer[ent.PlayerID] = append(tracksByPlayer[ent.PlayerID], ft)
		}
	}

	slices.SortFunc(tracks, func(a, b model.FlightTrack) int {
		if a.StartSec != b.StartSec {
			if a.StartSec < b.StartSec {
				return -1
			}
			return 1
		}
		if a.PlayerID != b.PlayerID {
			if a.PlayerID < b.PlayerID {
				return -1
			}
			return 1
		}
		return int(a.EntityIndex) - int(b.EntityIndex)
	})

	// Build KillEvents cleanly (never matching entityIndex 0 for AI units with ID 0).
	kills := make([]model.KillEvent, 0, len(carved.Kills))
	samKillsByPlayer := make(map[uint64]int)
	weaponsByPlayer := make(map[uint64]map[string]int)

	for idx, k := range carved.Kills {
		kp := playersByID[k.KillerID]
		vp := playersByID[k.VictimID]

		kPos := k.KillerPosition
		if kPos != nil && !isValidWorldPos(kPos.X, kPos.Y, kPos.Z) {
			kPos = nil
		}
		if kPos == nil && k.KillerID != 0 {
			if path, ok := entPathByKey[entityKey{playerID: k.KillerID, entityIdx: k.KillerEntityIndex}]; ok {
				if p := findNearestPos(path, k.Time, 5000); p != nil && isValidWorldPos(p.X, p.Y, p.Z) {
					kPos = p
				}
			} else {
				if p := findNearestPosInTracks(tracksByPlayer[k.KillerID], float64(k.Time)/1000.0, 5.0); p != nil && isValidWorldPos(p.X, p.Y, p.Z) {
					kPos = p
				}
			}
		}
		vPos := k.VictimPosition
		if vPos != nil && !isValidWorldPos(vPos.X, vPos.Y, vPos.Z) {
			vPos = nil
		}
		if vPos == nil && k.VictimID != 0 {
			if path, ok := entPathByKey[entityKey{playerID: k.VictimID, entityIdx: k.VictimEntityIndex}]; ok {
				if p := findNearestPos(path, k.Time, 5000); p != nil && isValidWorldPos(p.X, p.Y, p.Z) {
					vPos = p
				}
			} else {
				if p := findNearestPosInTracks(tracksByPlayer[k.VictimID], float64(k.Time)/1000.0, 5.0); p != nil && isValidWorldPos(p.X, p.Y, p.Z) {
					vPos = p
				}
			}
		}

		tSec := round3(float64(k.Time) / 1000.0)
		cat := categorizeKill(k.Weapon, k.VictimID, k.VictimModel)

		ke := model.KillEvent{
			ID:          fmt.Sprintf("k_%d_%d", k.Time, idx),
			TimeSec:     tSec,
			TimeFmt:     fmtMs(k.Time),
			KillerID:    k.KillerID,
			KillerName:  kp.Name,
			KillerTeam:  int(kp.Team),
			KillerModel: k.KillerModel,
			Weapon:      k.Weapon,
			VictimID:    k.VictimID,
			VictimName:  vp.Name,
			VictimTeam:  int(vp.Team),
			VictimModel: k.VictimModel,
			Category:    cat,
		}
		if kPos != nil {
			ke.HasKillerPos = true
			ke.KillerXKm = round3(kPos.X / 1000.0)
			ke.KillerZKm = round3(kPos.Z / 1000.0)
			ke.KillerAltM = round1(kPos.Y)
		}
		if vPos != nil {
			ke.HasVictimPos = true
			ke.VictimXKm = round3(vPos.X / 1000.0)
			ke.VictimZKm = round3(vPos.Z / 1000.0)
			ke.VictimAltM = round1(vPos.Y)
		}
		if kPos != nil && vPos != nil {
			dx := kPos.X - vPos.X
			dy := kPos.Y - vPos.Y
			dz := kPos.Z - vPos.Z
			ke.SlantRangeKm = round3(math.Sqrt(dx*dx+dy*dy+dz*dz) / 1000.0)
		}

		if k.KillerID != 0 {
			if isSAMModel(k.VictimModel) {
				samKillsByPlayer[k.KillerID]++
			}
			wKey := k.Weapon
			if wKey == "" {
				wKey = "gun/unknown"
			}
			if weaponsByPlayer[k.KillerID] == nil {
				weaponsByPlayer[k.KillerID] = make(map[string]int)
			}
			weaponsByPlayer[k.KillerID][wKey]++
		}

		kills = append(kills, ke)
	}

	// Build Damages, Awards, Chat.
	damages := make([]model.DamageEvent, 0, len(carved.DamageReports))
	for _, d := range carved.DamageReports {
		damages = append(damages, model.DamageEvent{
			TimeSec:       round3(float64(d.Time) / 1000.0),
			TimeFmt:       fmtMs(d.Time),
			Variant:       damageVariantName(d.Variant),
			OffenderID:    d.OffenderID,
			OffenderName:  playersByID[d.OffenderID].Name,
			OffenderModel: d.OffenderModel,
			OffendedID:    d.OffendedID,
			OffendedName:  playersByID[d.OffendedID].Name,
			OffendedModel: d.OffendedModel,
			CausedFire:    d.CausedFire,
		})
	}

	awards := make([]model.AwardEvent, 0, len(carved.Awards))
	for _, a := range carved.Awards {
		awards = append(awards, model.AwardEvent{
			TimeSec:   round3(float64(a.Time) / 1000.0),
			TimeFmt:   fmtMs(a.Time),
			AwardName: a.AwardName,
			PlayerID:  a.PlayerID,
		})
	}

	chat := make([]model.ChatMessage, 0, len(carved.ChatMessages))
	for _, c := range carved.ChatMessages {
		chatTeam := 0
		for _, p := range carved.Players {
			if strings.EqualFold(p.Name, c.Sender) || strings.EqualFold(stripClanTag(c.Sender), p.Name) {
				chatTeam = int(p.Team)
				break
			}
		}
		chat = append(chat, model.ChatMessage{
			TimeSec: round3(float64(c.Time) / 1000.0),
			TimeFmt: fmtMs(c.Time),
			Sender:  c.Sender,
			Team:    chatTeam,
			Channel: int(c.Channel),
			Message: c.Message,
		})
	}

	// Build filtered OrdnanceEvents with exact specific weapon names & real launch velocities.
	ordnance := buildOrdnanceEvents(ordRaw, ordPaths, ordLoadouts, tracksByPlayer, kills)

	// Group NukeBursts (15s windows per killer + weapon).
	nukes := buildNukeBursts(kills, ordnance, tracksByPlayer)

	// Build PlayerStats.
	playerStats := make([]model.PlayerStat, 0, len(carved.Players))
	for _, p := range carved.Players {
		crafts := collectPlayerCrafts(p, entityCraftsByPlayer[p.PlayerID])
		topWeapons := topNKeys(weaponsByPlayer[p.PlayerID], 3)

		airK := max(0, p.Kills)
		aiK := max(0, p.AiKills)
		groundK := max(0, p.AiGroundKills) + max(0, p.GroundKills)
		navalK := max(0, p.AiNavalKills) + max(0, p.NavalKills)

		playerStats = append(playerStats, model.PlayerStat{
			PlayerID:      p.PlayerID,
			Name:          p.Name,
			ClanTag:       p.ClanTag,
			Team:          int(p.Team),
			Score:         max(0, p.Score),
			AirKills:      airK,
			AIKills:       aiK,
			GroundKills:   groundK,
			SAMKills:      samKillsByPlayer[p.PlayerID],
			NavalKills:    navalK,
			Assists:       max(0, p.Assists),
			Deaths:        max(0, p.Deaths),
			MissileEvades: max(0, p.MissileEvades),
			AwardDamage:   max(0, p.AwardDamage),
			DamageZone:    max(0, p.DamageZone),
			Crafts:        crafts,
			TopWeapons:    topWeapons,
		})
	}

	// Compute EnemyTeamAnalysis and PlayerReview.
	var focusStat *model.PlayerStat
	for i := range playerStats {
		if playerStats[i].PlayerID == focusID {
			focusStat = &playerStats[i]
			break
		}
	}

	focusTeam := 1
	if focusStat != nil && focusStat.Team != 0 {
		focusTeam = focusStat.Team
	}
	enemyTeam := 2
	if focusTeam == 2 {
		enemyTeam = 1
	}

	enemyAnalysis := computeEnemyAnalysis(enemyTeam, playerStats, tracks, kills)
	review := computePlayerReview(focusStat, playerStats, headerModel, tracksByPlayer[focusID], kills, ordnance, nukes, awards, enemyAnalysis)

	var miniSummary *model.MiniSummary
	if focusStat != nil {
		miniSummary = &model.MiniSummary{
			Outcome:      review.Outcome,
			Team:         review.Team,
			TeamWon:      headerModel.TeamWon,
			DurationS:    headerModel.DurationS,
			Rank:         review.TeamRank,
			TotalPlayers: review.TotalPlayers,
			Score:        focusStat.Score,
			AirKills:     focusStat.AirKills,
			GroundKills:  focusStat.GroundKills,
			NavalKills:   focusStat.NavalKills,
			Deaths:       focusStat.Deaths,
			Crafts:       focusStat.Crafts,
		}
	}

	meta := model.ReplayMeta{
		ID:            id,
		FileName:      fileName,
		FilePath:      replayPath,
		FileSizeMB:    math.Round(float64(info.Size())/(1024*1024)*100) / 100,
		ModifiedUnix:  info.ModTime().Unix(),
		ModifiedLocal: info.ModTime().Local().Format("2006-01-02 15:04:05"),
		SessionHex:    sessionHex,
		GameType:      gameType,
		IsMirror:      isMirror,
		Level:         level,
		MapID:         mapID,
		MapLabel:      mapLabel,
		BattleType:    battleType,
		Author:        author,
		Decoded:       true,
		Summary:       miniSummary,
	}

	clientNotes := buildClientNotes(enemyTeam, playerStats, tracks, kills, review, len(carved.CarveErrors))

	return &model.DecodedMatch{
		DecodeVersion: CurrentDecodeVersion,
		Meta:          meta,
		Header:      headerModel,
		Players:     playerStats,
		Tracks:      tracks,
		Kills:       kills,
		Damages:     damages,
		Awards:      awards,
		Chat:        chat,
		Ordnance:    ordnance,
		Nukes:       nukes,
		Review:      review,
		Enemy:       enemyAnalysis,
		CarveErrors: len(carved.CarveErrors),
		ClientNotes: clientNotes,
	}
}

type entityKey struct {
	playerID  uint64
	entityIdx uint32
}

func resolveFocusPlayer(
	requested string,
	resultsBlk map[string]any,
	players []carve.SessionPlayer,
	samplesByPlayer map[uint64]int,
) uint64 {
	if len(players) == 0 {
		return 0
	}
	if req := strings.TrimSpace(requested); req != "" {
		strippedReq := stripClanTag(req)
		for _, p := range players {
			if strings.EqualFold(p.Name, req) || strings.EqualFold(p.Name, strippedReq) {
				return p.PlayerID
			}
		}
	}

	if resultsBlk != nil {
		if uid := parseUint64Any(resultsBlk["authorUserId"]); uid != 0 {
			for _, p := range players {
				if p.PlayerID == uid {
					return p.PlayerID
				}
			}
		}
		if author, ok := resultsBlk["author"].(string); ok && author != "" {
			strippedAuthor := stripClanTag(author)
			for _, p := range players {
				if strings.EqualFold(p.Name, author) || strings.EqualFold(p.Name, strippedAuthor) {
					return p.PlayerID
				}
			}
		}
	}

	var bestID uint64
	bestSamples := -1
	for _, p := range players {
		if cnt := samplesByPlayer[p.PlayerID]; cnt > bestSamples {
			bestSamples = cnt
			bestID = p.PlayerID
		}
	}
	if bestID != 0 {
		return bestID
	}
	return players[0].PlayerID
}

func stripClanTag(s string) string {
	s = strings.TrimSpace(s)
	s = clanTagPrefixRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func parseUint64Any(v any) uint64 {
	switch val := v.(type) {
	case uint64:
		return val
	case int64:
		if val > 0 {
			return uint64(val)
		}
	case int:
		if val > 0 {
			return uint64(val)
		}
	case float64:
		if val > 0 {
			return uint64(val)
		}
	case string:
		if u, err := strconv.ParseUint(strings.TrimSpace(val), 10, 64); err == nil {
			return u
		}
	}
	return 0
}

func detectMapSpanKm(mapID string, carved *carve.CarvedReplay) float64 {
	switch mapID {
	case "city", "kamchatka":
		return 131.072
	case "archipelago", "northern_islands":
		return 262.144
	}
	maxAbsKm := 0.0
	checkPt := func(xM, zM float64) {
		if !isValidWorldPos(xM, 0, zM) {
			return
		}
		ax := math.Abs(xM) / 1000.0
		az := math.Abs(zM) / 1000.0
		if ax > maxAbsKm {
			maxAbsKm = ax
		}
		if az > maxAbsKm {
			maxAbsKm = az
		}
	}
	for _, ent := range carved.Entities {
		for _, p := range ent.Path {
			checkPt(p.X, p.Z)
		}
	}
	for _, k := range carved.Kills {
		if k.KillerPosition != nil {
			checkPt(k.KillerPosition.X, k.KillerPosition.Z)
		}
		if k.VictimPosition != nil {
			checkPt(k.VictimPosition.X, k.VictimPosition.Z)
		}
	}
	half := math.Max(65.536, maxAbsKm*1.15)
	if half <= 65.536 {
		return 131.072
	}
	// Round span up to clean 10 km multiple.
	return math.Ceil((half*2.0)/10.0) * 10.0
}

func sampleFlightTrack(ent carve.SessionEntity, playerName string, team int, sampleIntervalMs uint32) model.FlightTrack {
	raw := make([]game.SpaceTime, 0, len(ent.Path))
	for _, p := range ent.Path {
		if isValidWorldPos(p.X, p.Y, p.Z) {
			raw = append(raw, p)
		}
	}
	slices.SortFunc(raw, func(a, b game.SpaceTime) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return 0
	})

	ft := model.FlightTrack{
		EntityIndex: ent.EntityIndex,
		PlayerID:    ent.PlayerID,
		PlayerName:  playerName,
		Team:        team,
		ModelName:   ent.ModelName,
	}
	if len(raw) == 0 {
		return ft
	}

	ft.StartSec = round3(float64(raw[0].Time) / 1000.0)
	ft.EndSec = round3(float64(raw[len(raw)-1].Time) / 1000.0)
	ft.SpawnAltM = round1(raw[0].Y)

	// Identify raw discontinuity jumps (>7 km or >2600 km/h across consecutive raw samples).
	rawJump := make([]bool, len(raw))
	peakAlt := raw[0].Y
	for i := range raw {
		if raw[i].Y > peakAlt {
			peakAlt = raw[i].Y
		}
		if i == 0 {
			continue
		}
		dx := raw[i].X - raw[i-1].X
		dy := raw[i].Y - raw[i-1].Y
		dz := raw[i].Z - raw[i-1].Z
		distKm := math.Sqrt(dx*dx+dy*dy+dz*dz) / 1000.0
		dtSec := float64(raw[i].Time-raw[i-1].Time) / 1000.0
		if distKm > 7.0 || (dtSec > 0.05 && (distKm/dtSec)*3600.0 > 2600.0) {
			rawJump[i] = true
		}
	}
	ft.PeakAltM = round1(peakAlt)

	calcKinematics := func(idx int) (speedKmh float64, climbMs float64) {
		t0 := raw[idx].Time
		lo := idx
		for lo > 0 && !rawJump[lo] && t0-raw[lo-1].Time <= 1500 {
			lo--
		}
		hi := idx
		for hi < len(raw)-1 && !rawJump[hi+1] && raw[hi+1].Time-t0 <= 1500 {
			hi++
		}
		dt := float64(raw[hi].Time-raw[lo].Time) / 1000.0
		if dt <= 0.05 {
			return 0, 0
		}
		dx := raw[hi].X - raw[lo].X
		dy := raw[hi].Y - raw[lo].Y
		dz := raw[hi].Z - raw[lo].Z
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		spd := (dist / dt) * 3.6
		if spd > 2600 {
			spd = 0
		}
		return round1(spd), round1(dy / dt)
	}

	maxSpd := 0.0
	step := max(1, len(raw)/500)
	for i := 0; i < len(raw); i += step {
		spd, _ := calcKinematics(i)
		if spd > maxSpd && spd <= 2600 {
			maxSpd = spd
		}
	}
	ft.MaxSpeedKmh = maxSpd

	var lastSampled uint32
	for i, p := range raw {
		forceSample := i == 0 || i == len(raw)-1 || rawJump[i] || (i+1 < len(raw) && rawJump[i+1])
		if !forceSample && p.Time < lastSampled+sampleIntervalMs {
			continue
		}
		spd, climb := calcKinematics(i)
		pt := model.TrackPoint{
			T:        round3(float64(p.Time) / 1000.0),
			X:        round3(p.X / 1000.0),
			Y:        round1(p.Y),
			Z:        round3(p.Z / 1000.0),
			SpeedKmh: spd,
			ClimbMs:  climb,
		}
		if len(ft.Points) > 0 {
			prev := ft.Points[len(ft.Points)-1]
			dx := pt.X - prev.X
			dy := (pt.Y - prev.Y) / 1000.0
			dz := pt.Z - prev.Z
			distKm := math.Sqrt(dx*dx + dy*dy + dz*dz)
			dtSec := pt.T - prev.T
			if rawJump[i] || distKm > 7.0 || (dtSec > 0.05 && (distKm/dtSec)*3600.0 > 2600.0) {
				pt.Jump = true
			}
		}
		ft.Points = append(ft.Points, pt)
		lastSampled = p.Time
	}

	return ft
}

func buildOrdnanceEvents(
	ordRaw []rawOrdnanceEvent,
	ordPaths map[*packetecs2.Entity][]game.SpaceTime,
	ordLoadouts map[*packetecs2.Entity]entityLoadout,
	tracksByPlayer map[uint64][]model.FlightTrack,
	kills []model.KillEvent,
) []model.OrdnanceEvent {
	// Detect countermeasure (flare/chaff) props on "rocket" template:
	// - >= 12 launches of the same (PlayerID, PropID), OR
	// - any two launches < 600 ms apart on the same (PlayerID, PropID), OR
	// - paired simultaneous twin-prop launches (<= 50 ms apart on same player, >= 3 times — classic flare+chaff pair).
	type propKey struct {
		pid  uint64
		prop uint32
	}
	rocketCounts := make(map[propKey]int)
	lastRocketTime := make(map[propKey]uint32)
	cmProps := make(map[propKey]bool)
	pairCount := make(map[propKey]int)

	for i, ev := range ordRaw {
		if ev.Kind != "rocket" {
			continue
		}
		k := propKey{pid: ev.PlayerID, prop: ev.PropID}
		rocketCounts[k]++
		if prevT, ok := lastRocketTime[k]; ok && ev.TimeMs >= prevT && ev.TimeMs-prevT < 600 {
			cmProps[k] = true
		}
		lastRocketTime[k] = ev.TimeMs
		if i > 0 {
			prev := ordRaw[i-1]
			if prev.Kind == "rocket" && prev.PlayerID == ev.PlayerID && prev.PropID != ev.PropID &&
				ev.TimeMs >= prev.TimeMs && ev.TimeMs-prev.TimeMs <= 50 {
				pairCount[k]++
				pairCount[propKey{pid: prev.PlayerID, prop: prev.PropID}]++
			}
		}
	}
	for k, cnt := range rocketCounts {
		if cnt >= 12 {
			cmProps[k] = true
		}
	}
	for k, cnt := range pairCount {
		if cnt >= 3 {
			cmProps[k] = true
		}
	}

	// Index kills by killerID and tally server-verified weapon votes per (PlayerID, PropID) & global PropID.
	killsByKiller := make(map[uint64][]model.KillEvent)
	for _, k := range kills {
		if k.KillerID != 0 {
			killsByKiller[k.KillerID] = append(killsByKiller[k.KillerID], k)
		}
	}

	playerPropVotes := make(map[propKey]map[string]int)
	globalPropVotes := make(map[uint32]map[string]int)
	for _, ev := range ordRaw {
		if ev.Kind == "rocket" && cmProps[propKey{pid: ev.PlayerID, prop: ev.PropID}] {
			continue
		}
		tSec := float64(ev.TimeMs) / 1000.0
		if w := matchKillWeaponForLaunch(ev.Kind, tSec, killsByKiller[ev.PlayerID]); w != "" {
			pk := propKey{pid: ev.PlayerID, prop: ev.PropID}
			if playerPropVotes[pk] == nil {
				playerPropVotes[pk] = make(map[string]int)
			}
			playerPropVotes[pk][w]++
			if globalPropVotes[ev.PropID] == nil {
				globalPropVotes[ev.PropID] = make(map[string]int)
			}
			globalPropVotes[ev.PropID][w]++
		}
	}

	pickTopVote := func(m map[string]int) string {
		bestW, bestC := "", 0
		for w, c := range m {
			if c > bestC || (c == bestC && w < bestW) {
				bestW, bestC = w, c
			}
		}
		return bestW
	}

	// Track distinct ARH PropIDs per entity so jets carrying 2 ARH types map cleanly across loaded ARH slots.
	entArhProps := make(map[*packetecs2.Entity][]uint32)
	for _, ev := range ordRaw {
		if ev.Kind == "arh" && ev.OwnerEnt != nil {
			if !slices.Contains(entArhProps[ev.OwnerEnt], ev.PropID) {
				entArhProps[ev.OwnerEnt] = append(entArhProps[ev.OwnerEnt], ev.PropID)
			}
		}
	}
	for e := range entArhProps {
		slices.Sort(entArhProps[e])
	}

	out := make([]model.OrdnanceEvent, 0, len(ordRaw))
	for i, ev := range ordRaw {
		if ev.Kind == "rocket" && cmProps[propKey{pid: ev.PlayerID, prop: ev.PropID}] {
			continue
		}
		tSec := round3(float64(ev.TimeMs) / 1000.0)

		var (
			x, y, z, hdg, spd float64
			posOK             bool
		)
		if ev.OwnerEnt != nil {
			if path, ok := ordPaths[ev.OwnerEnt]; ok {
				x, y, z, hdg, spd, posOK = interpEntityPos(path, ev.TimeMs)
			}
		}
		if !posOK {
			x, y, z, hdg, spd, posOK = interpTrackPos(tracksByPlayer[ev.PlayerID], tSec)
		}
		// Never emit unlocated (0,0) or frozen/stationary (spd < 80 km/h) phantom airfield shots!
		if !posOK || (x == 0 && z == 0) || spd < 80.0 {
			continue
		}

		// 4-tier specific weapon resolution (NO generic "ARH Missile"!)
		estW := matchKillWeaponForLaunch(ev.Kind, tSec, killsByKiller[ev.PlayerID])
		if estW == "" {
			estW = pickTopVote(playerPropVotes[propKey{pid: ev.PlayerID, prop: ev.PropID}])
		}
		if estW == "" {
			estW = pickTopVote(globalPropVotes[ev.PropID])
		}
		if estW == "" && ev.OwnerEnt != nil {
			if lo, ok := ordLoadouts[ev.OwnerEnt]; ok {
				estW = pickLoadedWeapon(lo, ev.Kind, ev.PropID, entArhProps[ev.OwnerEnt])
			}
		}
		if estW == "" {
			estW = defaultWeaponForCraft(ev.Craft, ev.Kind)
		}

		out = append(out, model.OrdnanceEvent{
			ID:         fmt.Sprintf("ord_%d_%d", ev.TimeMs, i),
			TimeSec:    tSec,
			TimeFmt:    fmtMs(ev.TimeMs),
			PlayerID:   ev.PlayerID,
			PlayerName: ev.Player,
			Team:       ev.Team,
			Craft:      ev.Craft,
			Kind:       ev.Kind,
			PropID:     ev.PropID,
			XKm:        round3(x / 1000.0),
			ZKm:        round3(z / 1000.0),
			AltM:       round1(y),
			HeadingDeg: round1(hdg),
			SpeedKmh:   round1(spd),
			EstWeapon:  estW,
		})
	}
	return out
}

func matchKillWeaponForLaunch(kind string, launchSec float64, killerKills []model.KillEvent) string {
	bestW := ""
	bestDt := 999.0
	for _, k := range killerKills {
		dt := k.TimeSec - launchSec
		if dt < 0.8 || dt > 65.0 || dt >= bestDt {
			continue
		}
		w := strings.ToLower(k.Weapon)
		if w == "" {
			continue
		}
		switch kind {
		case "bomb":
			if isBombOrNukeWeapon(w) {
				bestW, bestDt = k.Weapon, dt
			}
		case "arh":
			if isARHWeapon(w) {
				bestW, bestDt = k.Weapon, dt
			}
		case "rocket":
			if !isBombOrNukeWeapon(w) && !isARHWeapon(w) {
				bestW, bestDt = k.Weapon, dt
			}
		}
	}
	return bestW
}

func pickLoadedWeapon(lo entityLoadout, kind string, propID uint32, sortedArhProps []uint32) string {
	switch kind {
	case "arh":
		if len(lo.ARH) == 1 {
			return lo.ARH[0]
		}
		if len(lo.ARH) > 1 {
			idx := slices.Index(sortedArhProps, propID)
			if idx >= 0 && idx < len(lo.ARH) {
				return lo.ARH[idx]
			}
			return lo.ARH[0]
		}
	case "bomb":
		if lo.Nuke != "" {
			return lo.Nuke
		}
		if len(lo.Bomb) > 0 {
			return lo.Bomb[0]
		}
		if len(lo.AGM) > 0 {
			return lo.AGM[0]
		}
	case "rocket":
		if len(lo.IR) > 0 {
			return lo.IR[0]
		}
		if len(lo.AGM) > 0 {
			return lo.AGM[0]
		}
	}
	return ""
}

func defaultWeaponForCraft(craft string, kind string) string {
	c := strings.ToLower(craft)
	if kind == "arh" {
		switch {
		case strings.Contains(c, "f_15ex") || strings.Contains(c, "f_35") || strings.Contains(c, "fa_18f"):
			return "us_aim_120d"
		case strings.Contains(c, "f_15c_golden") || strings.Contains(c, "f_15e") || strings.Contains(c, "fa_18e") || strings.Contains(c, "f_16c_block_52"):
			return "us_aim_120c_5"
		case strings.Contains(c, "f_16") || strings.Contains(c, "f_15") || strings.Contains(c, "fa_18") || strings.Contains(c, "harrier"):
			return "us_aim_120b"
		case strings.Contains(c, "f_14"):
			return "us_aim_54c"
		case strings.Contains(c, "su_30sm2") || strings.Contains(c, "su_35") || strings.Contains(c, "su_30sm") || strings.Contains(c, "mig_35"):
			return "su_r_77_1"
		case strings.Contains(c, "su_27") || strings.Contains(c, "su_30") || strings.Contains(c, "su_34") || strings.Contains(c, "mig_29") || strings.Contains(c, "yak_141"):
			return "su_r_77"
		case strings.Contains(c, "rafale") || strings.Contains(c, "mirage_2000_5"):
			return "fr_mica_em"
		case strings.Contains(c, "typhoon") || strings.Contains(c, "ef_2000") || strings.Contains(c, "jas39") || strings.Contains(c, "gripen"):
			return "eu_meteor"
		case strings.Contains(c, "j_35") || strings.Contains(c, "j_20") || strings.Contains(c, "j_16"):
			return "cn_pl15"
		case strings.Contains(c, "j_15") || strings.Contains(c, "j_10") || strings.Contains(c, "j_11") || strings.Contains(c, "jf_17") || strings.Contains(c, "jh_7"):
			return "cn_pl12a"
		case strings.Contains(c, "f_2a"):
			return "jp_aam_4"
		case strings.Contains(c, "kfir") || strings.Contains(c, "barak") || strings.Contains(c, "baz") || strings.Contains(c, "raam"):
			return "il_derby"
		default:
			return "us_aim_120c_5"
		}
	}
	if kind == "bomb" {
		if strings.Contains(c, "killstreak") {
			return "us_b61_30kt"
		}
		if strings.Contains(c, "su_") || strings.Contains(c, "mig_") {
			return "su_kab_500"
		}
		return "us_gbu_38_jdam"
	}
	// kind == "rocket" (IR AAM or AGM)
	switch {
	case strings.Contains(c, "f_15ex") || strings.Contains(c, "f_35") || strings.Contains(c, "fa_18f") || strings.Contains(c, "fa_18e"):
		return "us_aim_9x_block_2"
	case strings.Contains(c, "f_16") || strings.Contains(c, "f_15") || strings.Contains(c, "f_14"):
		return "us_aim_9m"
	case strings.Contains(c, "su_30sm2") || strings.Contains(c, "su_35") || strings.Contains(c, "mig_35"):
		return "su_r_74m2"
	case strings.Contains(c, "su_") || strings.Contains(c, "mig_"):
		return "su_r_73"
	case strings.Contains(c, "rafale"):
		return "fr_mica_ir"
	case strings.Contains(c, "j_35") || strings.Contains(c, "j_15") || strings.Contains(c, "j_10"):
		return "cn_pl10"
	case strings.Contains(c, "f_2a"):
		return "jp_aam_5"
	case strings.Contains(c, "typhoon") || strings.Contains(c, "ef_2000"):
		return "eu_iris_t"
	default:
		return "us_aim_9m"
	}
}

func interpTrackPos(tracks []model.FlightTrack, tSec float64) (xM, yM, zM, hdg, spd float64, ok bool) {
	for _, tr := range tracks {
		if tSec < tr.StartSec-1.0 || tSec > tr.EndSec+1.0 || len(tr.Points) < 2 {
			continue
		}
		pts := tr.Points
		lo, hi := 0, len(pts)-1
		for lo+1 < hi {
			mid := (lo + hi) / 2
			if pts[mid].T <= tSec {
				lo = mid
			} else {
				hi = mid
			}
		}
		a, b := pts[lo], pts[hi]
		dt := b.T - a.T
		if b.Jump || dt <= 0.01 || dt > 12.0 {
			continue
		}
		distKm := math.Hypot(b.X-a.X, b.Z-a.Z)
		if distKm > 7.0 {
			continue
		}
		f := math.Max(0, math.Min(1, (tSec-a.T)/dt))
		xKm := a.X + (b.X-a.X)*f
		yM = a.Y + (b.Y-a.Y)*f
		zKm := a.Z + (b.Z-a.Z)*f
		vx := (b.X - a.X) * 1000.0 / dt
		vy := (b.Y - a.Y) / dt
		vz := (b.Z - a.Z) * 1000.0 / dt
		spd = math.Sqrt(vx*vx+vy*vy+vz*vz) * 3.6
		if spd > 2600 {
			continue
		}
		hdg = math.Mod(math.Atan2(vx, vz)*180/math.Pi+360, 360)
		return xKm * 1000.0, yM, zKm * 1000.0, hdg, spd, true
	}
	return 0, 0, 0, 0, 0, false
}

func buildNukeBursts(
	kills []model.KillEvent,
	ordnance []model.OrdnanceEvent,
	tracksByPlayer map[uint64][]model.FlightTrack,
) []model.NukeBurst {
	type nukeKill struct {
		kill model.KillEvent
	}
	var nks []nukeKill
	for _, k := range kills {
		if isNukeWeapon(k.Weapon) {
			nks = append(nks, nukeKill{kill: k})
		}
	}
	slices.SortFunc(nks, func(a, b nukeKill) int {
		if a.kill.TimeSec < b.kill.TimeSec {
			return -1
		}
		if a.kill.TimeSec > b.kill.TimeSec {
			return 1
		}
		return 0
	})

	var bursts []model.NukeBurst
	var burstKillerIDs []uint64

	for _, item := range nks {
		k := item.kill
		merged := false
		for i := len(bursts) - 1; i >= 0; i-- {
			if bursts[i].Killer == k.KillerName &&
				bursts[i].Weapon == k.Weapon &&
				k.TimeSec-bursts[i].TimeSec <= 15.0 {
				bursts[i].Kills++
				if bursts[i].XKm == 0 && bursts[i].ZKm == 0 && k.HasVictimPos {
					bursts[i].XKm = k.VictimXKm
					bursts[i].ZKm = k.VictimZKm
				}
				merged = true
				break
			}
		}
		if !merged {
			b := model.NukeBurst{
				TimeSec: k.TimeSec,
				TimeFmt: k.TimeFmt,
				Team:    k.KillerTeam,
				Killer:  k.KillerName,
				Weapon:  k.Weapon,
				Kills:   1,
			}
			if k.HasVictimPos {
				b.XKm = k.VictimXKm
				b.ZKm = k.VictimZKm
			}
			bursts = append(bursts, b)
			burstKillerIDs = append(burstKillerIDs, k.KillerID)
		}
	}

	// Fill missing burst coordinates from killer's nearest bomb drop or flight track.
	for i := range bursts {
		if bursts[i].XKm != 0 || bursts[i].ZKm != 0 {
			continue
		}
		kid := burstKillerIDs[i]
		bestDt := 999.0
		for _, oe := range ordnance {
			if oe.PlayerID == kid && oe.Kind == "bomb" {
				dt := bursts[i].TimeSec - oe.TimeSec
				if dt >= 0 && dt <= 75.0 && dt < bestDt && (oe.XKm != 0 || oe.ZKm != 0) {
					bestDt = dt
					bursts[i].XKm = oe.XKm
					bursts[i].ZKm = oe.ZKm
				}
			}
		}
		if bursts[i].XKm == 0 && bursts[i].ZKm == 0 {
			if pt := findNearestPosInTracks(tracksByPlayer[kid], bursts[i].TimeSec-20.0, 45.0); pt != nil {
				bursts[i].XKm = round3(pt.X / 1000.0)
				bursts[i].ZKm = round3(pt.Z / 1000.0)
			}
		}
	}

	return bursts
}

func computePlayerReview(
	focus *model.PlayerStat,
	allPlayers []model.PlayerStat,
	hdr model.ReplayHeader,
	focusTracks []model.FlightTrack,
	kills []model.KillEvent,
	ordnance []model.OrdnanceEvent,
	nukes []model.NukeBurst,
	awards []model.AwardEvent,
	enemy model.EnemyTeamAnalysis,
) model.PlayerReview {
	rev := model.PlayerReview{
		TotalPlayers:  len(allPlayers),
		WeaponKills:   make(map[string]int),
		DeathByCat:    make(map[string]int),
		AwardsSummary: make(map[string]int),
	}
	if focus == nil {
		rev.Outcome = "Unknown"
		return rev
	}

	rev.PlayerName = focus.Name
	rev.PlayerID = focus.PlayerID
	rev.Team = focus.Team
	rev.Score = focus.Score
	rev.AirKills = focus.AirKills
	rev.GroundKills = focus.GroundKills
	rev.SAMKills = focus.SAMKills
	rev.NavalKills = focus.NavalKills
	rev.Deaths = focus.Deaths
	rev.MissileEvades = focus.MissileEvades

	if hdr.TeamWon == 0 {
		rev.Outcome = "Unknown"
	} else if hdr.TeamWon == focus.Team {
		rev.Outcome = "Victory"
	} else {
		rev.Outcome = "Defeat"
	}

	// Ranks by score desc, then airKills desc.
	sortedAll := slices.Clone(allPlayers)
	var teamPlayers []model.PlayerStat
	for _, p := range allPlayers {
		if p.Team == focus.Team {
			teamPlayers = append(teamPlayers, p)
		}
	}
	cmpScore := func(a, b model.PlayerStat) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return b.AirKills - a.AirKills
	}
	slices.SortFunc(sortedAll, cmpScore)
	slices.SortFunc(teamPlayers, cmpScore)

	rev.TeamSize = len(teamPlayers)
	for i, p := range teamPlayers {
		if p.PlayerID == focus.PlayerID {
			rev.TeamRank = i + 1
			break
		}
	}
	for i, p := range sortedAll {
		if p.PlayerID == focus.PlayerID {
			rev.OverallRank = i + 1
			break
		}
	}

	// Track-derived kinematics & active duration.
	if len(focusTracks) > 0 {
		minStart := focusTracks[0].StartSec
		maxEnd := focusTracks[0].EndSec
		for _, tr := range focusTracks {
			if tr.StartSec < minStart {
				minStart = tr.StartSec
			}
			if tr.EndSec > maxEnd {
				maxEnd = tr.EndSec
			}
			if tr.PeakAltM > rev.PeakAltM {
				rev.PeakAltM = tr.PeakAltM
			}
			if tr.MaxSpeedKmh > rev.MaxSpeedKmh {
				rev.MaxSpeedKmh = tr.MaxSpeedKmh
			}
		}
		rev.ActiveMin = round1(math.Max(0.1, (maxEnd-minStart)/60.0))
		if minStart > 120.0 {
			rev.LateJoin = true
		}
	} else if hdr.DurationS > 0 {
		rev.ActiveMin = round1(hdr.DurationS / 60.0)
	}
	if rev.ActiveMin > 0 {
		rev.ScorePerMin = round1(float64(rev.Score) / rev.ActiveMin)
	}

	// Weapon breakdown, kill ranges, and death audit.
	var airRanges []float64
	for _, k := range kills {
		if k.KillerID == focus.PlayerID {
			w := k.Weapon
			if w == "" {
				w = "gun/crash"
			}
			rev.WeaponKills[w]++
			if k.Category == "air" && k.HasKillerPos && k.HasVictimPos && k.SlantRangeKm > 0 {
				airRanges = append(airRanges, k.SlantRangeKm)
			}
		}
		if k.VictimID == focus.PlayerID {
			cat := classifyDeathCategory(k, focus.PlayerID)
			rev.DeathByCat[cat]++
			altM, xKm, zKm := k.VictimAltM, k.VictimXKm, k.VictimZKm
			if !k.HasVictimPos {
				if pt := findNearestPosInTracks(focusTracks, k.TimeSec, 10.0); pt != nil {
					altM = round1(pt.Y)
					xKm = round3(pt.X / 1000.0)
					zKm = round3(pt.Z / 1000.0)
				}
			}
			killerLabel := k.KillerName
			if killerLabel == "" {
				killerLabel = k.KillerModel
			}
			if killerLabel == "" {
				killerLabel = "Terrain/Self"
			}
			rev.DeathsDetail = append(rev.DeathsDetail, model.DeathAuditItem{
				TimeSec: k.TimeSec,
				TimeFmt: k.TimeFmt,
				Cat:     cat,
				Killer:  killerLabel,
				Weapon:  k.Weapon,
				AltM:    altM,
				XKm:     xKm,
				ZKm:     zKm,
			})
		}
	}

	if len(airRanges) > 0 {
		sum := 0.0
		maxR := 0.0
		for _, r := range airRanges {
			sum += r
			if r > maxR {
				maxR = r
			}
		}
		rev.AvgKillRangeKm = round2(sum / float64(len(airRanges)))
		rev.MaxKillRangeKm = round2(maxR)
	}

	for _, nb := range nukes {
		if strings.EqualFold(nb.Killer, focus.Name) {
			rev.Nukes = append(rev.Nukes, nb)
		}
	}
	for _, a := range awards {
		if a.PlayerID == focus.PlayerID {
			rev.AwardsSummary[a.AwardName]++
		}
	}

	// Automated Coaching Notes.
	rev.CoachingNotes = buildCoachingNotes(rev, focus, ordnance, enemy)
	return rev
}

func buildCoachingNotes(
	rev model.PlayerReview,
	focus *model.PlayerStat,
	ordnance []model.OrdnanceEvent,
	enemy model.EnemyTeamAnalysis,
) []string {
	var notes []string

	if rev.LateJoin {
		notes = append(notes, fmt.Sprintf("Joined in progress (~%.1f min active); scoreboard rank #%d/%d on team reflects partial-match time.", rev.ActiveMin, rev.TeamRank, rev.TeamSize))
	}

	if shorad := rev.DeathByCat["SHORAD"]; shorad > 0 {
		avgAlt := avgDeathAlt(rev.DeathsDetail, "SHORAD")
		notes = append(notes, fmt.Sprintf("%d death(s) to SHORAD at avg %.0f m alt — extend standoff beyond 12 km or drop behind terrain before crossing frontline SAM rings.", shorad, avgAlt))
	}
	if ship := rev.DeathByCat["AI Ship"]; ship > 0 {
		avgAlt := avgDeathAlt(rev.DeathsDetail, "AI Ship")
		notes = append(notes, fmt.Sprintf("%d death(s) to AI Ship SAMs at avg %.0f m alt — stay below radar horizon or saturate destroyer channels before closing within 35 km.", ship, avgAlt))
	}
	if lrsam := rev.DeathByCat["LR-SAM"]; lrsam > 0 {
		avgAlt := avgDeathAlt(rev.DeathsDetail, "LR-SAM")
		notes = append(notes, fmt.Sprintf("%d death(s) to LR-SAM at avg %.0f m alt — mask below 600 m AGL on ingress until SEAD clears battery FCS.", lrsam, avgAlt))
	}
	if airD := rev.DeathByCat["Player Air"]; airD > 0 {
		avgAlt := avgDeathAlt(rev.DeathsDetail, "Player Air")
		if enemy.AvgBVRLethalKm > 0 {
			notes = append(notes, fmt.Sprintf("%d PvP air death(s) at avg %.0f m alt vs enemy avg BVR lethal range %.1f km — initiate crank/notch earlier inside %.0f km.", airD, avgAlt, enemy.AvgBVRLethalKm, enemy.AvgBVRLethalKm+5))
		} else {
			notes = append(notes, fmt.Sprintf("%d PvP air death(s) at avg %.0f m alt.", airD, avgAlt))
		}
	}

	arhFired := 0
	for _, oe := range ordnance {
		if oe.PlayerID == rev.PlayerID && oe.Kind == "arh" {
			arhFired++
		}
	}
	if arhFired > 0 {
		arhKills := 0
		for w, c := range rev.WeaponKills {
			if isARHWeapon(strings.ToLower(w)) {
				arhKills += c
			}
		}
		pk := float64(arhKills) / float64(arhFired) * 100.0
		notes = append(notes, fmt.Sprintf("ARH efficiency: %d kill(s) from %d ARH launches (%.0f%% Pk), avg kill range %.1f km (max %.1f km).", arhKills, arhFired, pk, rev.AvgKillRangeKm, rev.MaxKillRangeKm))
	}

	if len(rev.Nukes) > 0 {
		nukeKills := 0
		for _, nb := range rev.Nukes {
			nukeKills += nb.Kills
		}
		if focus != nil && focus.DamageZone == 0 {
			notes = append(notes, fmt.Sprintf("Delivered %d B61 nuke strike(s) (%d kills) on frontline units (damageZone=0); consider routing at least one strike onto an enemy airfield to bleed tickets.", len(rev.Nukes), nukeKills))
		} else {
			notes = append(notes, fmt.Sprintf("Delivered %d nuke strike(s) accounting for %d kills.", len(rev.Nukes), nukeKills))
		}
	}

	if len(notes) == 0 {
		notes = append(notes, fmt.Sprintf("Scored %d pts (%.1f SPM) reaching %.0f m peak alt and %.0f km/h.", rev.Score, rev.ScorePerMin, rev.PeakAltM, rev.MaxSpeedKmh))
	}
	return notes
}

func avgDeathAlt(items []model.DeathAuditItem, cat string) float64 {
	sum := 0.0
	n := 0
	for _, it := range items {
		if it.Cat == cat {
			sum += it.AltM
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func computeEnemyAnalysis(
	enemyTeam int,
	players []model.PlayerStat,
	tracks []model.FlightTrack,
	kills []model.KillEvent,
) model.EnemyTeamAnalysis {
	out := model.EnemyTeamAnalysis{
		EnemyTeam: enemyTeam,
	}

	// Index tracks & kills by enemy PlayerID.
	tracksByPlayer := make(map[uint64][]model.FlightTrack)
	for _, tr := range tracks {
		if tr.Team == enemyTeam {
			tracksByPlayer[tr.PlayerID] = append(tracksByPlayer[tr.PlayerID], tr)
		}
	}

	airRangesByPlayer := make(map[uint64][]float64)
	var allEnemyBVRRanges []float64
	for _, k := range kills {
		if k.KillerTeam == enemyTeam && k.Category == "air" && k.HasKillerPos && k.HasVictimPos && k.SlantRangeKm > 0 {
			airRangesByPlayer[k.KillerID] = append(airRangesByPlayer[k.KillerID], k.SlantRangeKm)
			allEnemyBVRRanges = append(allEnemyBVRRanges, k.SlantRangeKm)
		}
	}
	if len(allEnemyBVRRanges) > 0 {
		sum := 0.0
		maxR := 0.0
		for _, r := range allEnemyBVRRanges {
			sum += r
			if r > maxR {
				maxR = r
			}
		}
		out.AvgBVRLethalKm = round2(sum / float64(len(allEnemyBVRRanges)))
		out.MaxBVRLethalKm = round2(maxR)
	}

	var enemyProfiles []model.EnemyPlayerProfile
	var peakAlts []float64
	var spawnXs, spawnZs []float64
	var climbDx, climbDz float64
	var climbSamples int

	for _, p := range players {
		if p.Team != enemyTeam {
			continue
		}
		pTracks := tracksByPlayer[p.PlayerID]
		peakAlt := 0.0
		if len(pTracks) > 0 {
			// Sort by StartSec to find opening sortie.
			first := pTracks[0]
			for _, tr := range pTracks {
				if tr.PeakAltM > peakAlt {
					peakAlt = tr.PeakAltM
				}
				if tr.StartSec < first.StartSec {
					first = tr
				}
			}
			if peakAlt > 0 {
				peakAlts = append(peakAlts, peakAlt)
			}
			if len(first.Points) > 0 {
				p0 := first.Points[0]
				spawnXs = append(spawnXs, p0.X)
				spawnZs = append(spawnZs, p0.Z)
				// Find point ~90-180s after spawn to determine opening climb vector.
				var targetPt *model.TrackPoint
				for i := range first.Points {
					dt := first.Points[i].T - p0.T
					if dt >= 60 {
						targetPt = &first.Points[i]
						if dt >= 120 {
							break
						}
					}
				}
				if targetPt == nil && len(first.Points) > 1 {
					targetPt = &first.Points[len(first.Points)-1]
				}
				if targetPt != nil {
					dx := targetPt.X - p0.X
					dz := targetPt.Z - p0.Z
					if math.Hypot(dx, dz) > 1.0 {
						climbDx += dx
						climbDz += dz
						climbSamples++
					}
				}
			}
		}

		avgRng := 0.0
		if rngs := airRangesByPlayer[p.PlayerID]; len(rngs) > 0 {
			s := 0.0
			for _, r := range rngs {
				s += r
			}
			avgRng = round2(s / float64(len(rngs)))
		}

		playstyle := inferPlaystyle(p, peakAlt, avgRng)
		enemyProfiles = append(enemyProfiles, model.EnemyPlayerProfile{
			Name:         p.Name,
			Team:         p.Team,
			Score:        p.Score,
			AirKills:     p.AirKills,
			GroundKills:  p.GroundKills,
			NavalKills:   p.NavalKills,
			Deaths:       p.Deaths,
			Crafts:       p.Crafts,
			TopWeapons:   p.TopWeapons,
			PeakAltM:     round1(peakAlt),
			AvgKillRngKm: avgRng,
			Playstyle:    playstyle,
		})
	}

	if len(spawnXs) > 0 {
		sx, sz := 0.0, 0.0
		for i := range spawnXs {
			sx += spawnXs[i]
			sz += spawnZs[i]
		}
		out.SpawnCenterXKm = round2(sx / float64(len(spawnXs)))
		out.SpawnCenterZKm = round2(sz / float64(len(spawnZs)))
	}
	if len(peakAlts) > 0 {
		s := 0.0
		for _, a := range peakAlts {
			s += a
		}
		out.AvgPeakAltM = round1(s / float64(len(peakAlts)))
	}
	if climbSamples > 0 {
		out.ClimbBearingDeg = round1(math.Mod(math.Atan2(climbDx, climbDz)*180.0/math.Pi+360.0, 360.0))
	}

	airSorted := slices.Clone(enemyProfiles)
	slices.SortFunc(airSorted, func(a, b model.EnemyPlayerProfile) int {
		if a.AirKills != b.AirKills {
			return b.AirKills - a.AirKills
		}
		return b.Score - a.Score
	})
	if len(airSorted) > 5 {
		airSorted = airSorted[:5]
	}
	out.TopAirKillers = airSorted

	gndSorted := slices.Clone(enemyProfiles)
	slices.SortFunc(gndSorted, func(a, b model.EnemyPlayerProfile) int {
		ag := a.GroundKills + a.NavalKills
		bg := b.GroundKills + b.NavalKills
		if ag != bg {
			return bg - ag
		}
		return b.Score - a.Score
	})
	var topGround []model.EnemyPlayerProfile
	for _, ep := range gndSorted {
		if ep.GroundKills+ep.NavalKills > 0 || len(topGround) == 0 {
			topGround = append(topGround, ep)
		}
		if len(topGround) >= 5 {
			break
		}
	}
	out.TopGroundKillers = topGround

	// Furball hotspot clustering over air kills & mid-match player deaths.
	out.FurballHotspots = clusterHotspots(kills)

	// Opening strategy & counter tactics.
	out.OpeningStrategy = buildOpeningStrategy(out)
	out.CounterTactics = buildCounterTactics(out)
	return out
}

func inferPlaystyle(p model.PlayerStat, peakAltM, avgRngKm float64) string {
	for _, w := range p.TopWeapons {
		if isNukeWeapon(w) {
			return "Nuke Strike"
		}
	}
	if p.NavalKills >= 2 {
		return "Anti-Ship"
	}
	if p.GroundKills > p.AirKills*2 && p.GroundKills >= 5 {
		return "SEAD / Strike"
	}
	if avgRngKm >= 15.0 || peakAltM >= 7500 {
		return "BVR Hunter"
	}
	if p.AirKills >= 2 {
		return "Furball Fighter"
	}
	return "Multirole"
}

func clusterHotspots(kills []model.KillEvent) []model.Hotspot {
	type pt struct {
		x, z float64
	}
	var pts []pt
	for _, k := range kills {
		if k.Category == "air" && k.HasVictimPos {
			pts = append(pts, pt{x: k.VictimXKm, z: k.VictimZKm})
		}
	}
	if len(pts) < 3 {
		for _, k := range kills {
			if k.VictimID != 0 && k.HasVictimPos {
				pts = append(pts, pt{x: k.VictimXKm, z: k.VictimZKm})
			}
		}
	}
	if len(pts) == 0 {
		return nil
	}

	const radiusKm = 10.0
	used := make([]bool, len(pts))
	var clusters []model.Hotspot

	for len(clusters) < 5 {
		bestIdx := -1
		var bestMembers []int
		for i := range pts {
			if used[i] {
				continue
			}
			var members []int
			for j := range pts {
				if used[j] {
					continue
				}
				if math.Hypot(pts[i].x-pts[j].x, pts[i].z-pts[j].z) <= radiusKm {
					members = append(members, j)
				}
			}
			if len(members) > len(bestMembers) {
				bestMembers = members
				bestIdx = i
			}
		}
		if bestIdx < 0 || len(bestMembers) == 0 {
			break
		}
		cx, cz := 0.0, 0.0
		for _, idx := range bestMembers {
			used[idx] = true
			cx += pts[idx].x
			cz += pts[idx].z
		}
		n := float64(len(bestMembers))
		clusters = append(clusters, model.Hotspot{
			XKm:      round2(cx / n),
			ZKm:      round2(cz / n),
			RadiusKm: radiusKm,
			Count:    len(bestMembers),
			Label:    fmt.Sprintf("Hotspot #%d (%d kills)", len(clusters)+1, len(bestMembers)),
		})
	}

	if len(clusters) > 0 && clusters[0].Count > 0 {
		maxCount := float64(clusters[0].Count)
		for i := range clusters {
			clusters[i].Intensity = round2(float64(clusters[i].Count) / maxCount)
		}
	}
	return clusters
}

func buildOpeningStrategy(e model.EnemyTeamAnalysis) string {
	dir := bearingCardinal(e.ClimbBearingDeg)
	base := fmt.Sprintf("Team %d spawned near (%.1f, %.1f) km and climbed %s (%.0f°) toward avg peak alt %.0f m.",
		e.EnemyTeam, e.SpawnCenterXKm, e.SpawnCenterZKm, dir, e.ClimbBearingDeg, e.AvgPeakAltM)
	if len(e.FurballHotspots) > 0 {
		h := e.FurballHotspots[0]
		base += fmt.Sprintf(" Main engagement clustered around (%.1f, %.1f) km (%d air kills).", h.XKm, h.ZKm, h.Count)
	}
	return base
}

func buildCounterTactics(e model.EnemyTeamAnalysis) []string {
	var out []string
	if e.MaxBVRLethalKm >= 20.0 {
		out = append(out, fmt.Sprintf("Respect %.0f km BVR envelope (enemy avg %.1f km, max %.1f km) — pre-notch or terrain-mask before entering threat ring.",
			e.AvgBVRLethalKm+4, e.AvgBVRLethalKm, e.MaxBVRLethalKm))
	}
	if e.AvgPeakAltM >= 6000 {
		out = append(out, fmt.Sprintf("Enemy climbs high (avg peak %.0f m) — use look-up AESA shots from terrain cover or match altitude early.", e.AvgPeakAltM))
	} else if e.AvgPeakAltM > 0 {
		out = append(out, fmt.Sprintf("Enemy flies low-to-mid altitude (avg peak %.0f m) — watch for look-down clutter masking and pop-up ambushes.", e.AvgPeakAltM))
	}
	if len(e.TopAirKillers) > 0 && e.TopAirKillers[0].AirKills > 0 {
		top := e.TopAirKillers[0]
		out = append(out, fmt.Sprintf("Priority air threat: %s (%d air kills, %s).", top.Name, top.AirKills, top.Playstyle))
	}
	if len(e.TopGroundKillers) > 0 && e.TopGroundKillers[0].GroundKills+e.TopGroundKillers[0].NavalKills > 0 {
		topG := e.TopGroundKillers[0]
		out = append(out, fmt.Sprintf("Priority strike threat: %s (%d ground, %d naval kills).", topG.Name, topG.GroundKills, topG.NavalKills))
	}
	return out
}

func bearingCardinal(deg float64) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	idx := int(math.Round(deg/45.0)) % 8
	if idx < 0 {
		idx += 8
	}
	return dirs[idx]
}

func buildClientNotes(
	enemyTeam int,
	players []model.PlayerStat,
	tracks []model.FlightTrack,
	kills []model.KillEvent,
	review model.PlayerReview,
	carveErrors int,
) []string {
	var notes []string

	trackedEnemy := make(map[uint64]bool)
	jumpTracks := 0
	for _, tr := range tracks {
		if tr.Team == enemyTeam {
			trackedEnemy[tr.PlayerID] = true
		}
		for _, pt := range tr.Points {
			if pt.Jump {
				jumpTracks++
				break
			}
		}
	}
	totalEnemy := 0
	untrackedEnemy := 0
	for _, p := range players {
		if p.Team == enemyTeam {
			totalEnemy++
			if !trackedEnemy[p.PlayerID] {
				untrackedEnemy++
			}
		}
	}
	if untrackedEnemy > 0 {
		notes = append(notes, fmt.Sprintf("%d of %d enemy players had 0 tracked positions (unspotted outside client replay bubble).", untrackedEnemy, totalEnemy))
	}

	missingPosKills := 0
	for _, k := range kills {
		if !k.HasKillerPos || !k.HasVictimPos {
			missingPosKills++
		}
	}
	if missingPosKills > 0 {
		notes = append(notes, fmt.Sprintf("%d kill event(s) lack static AI or unspotted endpoint coordinates in client .wrpl.", missingPosKills))
	}
	if jumpTracks > 0 {
		notes = append(notes, fmt.Sprintf("%d flight track(s) contain ECS entity-reuse respawn jumps (marked Jump=true).", jumpTracks))
	}
	if review.LateJoin {
		notes = append(notes, "Focus player joined in progress; early-match packets prior to join are absent.")
	}
	if carveErrors > 0 {
		notes = append(notes, fmt.Sprintf("%d non-fatal ECS/packet carve warning(s) recorded.", carveErrors))
	}
	return notes
}

// ComputeTrends aggregates win rate, score/min, weapon totals, death categories,
// altitude-trap points, kill ranges, and chronological timeline points across decoded matches.
func ComputeTrends(matches []*model.DecodedMatch) *model.TrendsReport {
	report := &model.TrendsReport{
		WeaponTotals: make(map[string]int),
		DeathTotals:  make(map[string]int),
	}
	var valid []*model.DecodedMatch
	for _, m := range matches {
		if m != nil {
			valid = append(valid, m)
		}
	}
	slices.SortFunc(valid, func(a, b *model.DecodedMatch) int {
		if a.Header.StartTimeUnix != b.Header.StartTimeUnix {
			if a.Header.StartTimeUnix < b.Header.StartTimeUnix {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Meta.ID, b.Meta.ID)
	})

	report.MatchCount = len(valid)
	wins := 0
	decided := 0

	for _, m := range valid {
		if m.Review.Outcome == "Victory" {
			wins++
			decided++
		} else if m.Review.Outcome == "Defeat" {
			decided++
		}
		report.TotalScore += m.Review.Score
		report.TotalKills += m.Review.AirKills + m.Review.GroundKills + m.Review.NavalKills
		report.TotalDeaths += m.Review.Deaths

		for w, cnt := range m.Review.WeaponKills {
			report.WeaponTotals[w] += cnt
		}
		for cat, cnt := range m.Review.DeathByCat {
			report.DeathTotals[cat] += cnt
		}
		report.DeathAlts = append(report.DeathAlts, m.Review.DeathsDetail...)

		for _, k := range m.Kills {
			if k.KillerID == m.Review.PlayerID && k.Category == "air" && k.HasKillerPos && k.HasVictimPos && k.SlantRangeKm > 0 {
				report.KillRangesKm = append(report.KillRangesKm, k.SlantRangeKm)
			}
		}

		nukeKills := 0
		for _, nb := range m.Review.Nukes {
			nukeKills += nb.Kills
		}
		var crafts []string
		for _, p := range m.Players {
			if p.PlayerID == m.Review.PlayerID {
				crafts = slices.Clone(p.Crafts)
				break
			}
		}
		deathCopy := make(map[string]int, len(m.Review.DeathByCat))
		for k, v := range m.Review.DeathByCat {
			deathCopy[k] = v
		}
		startLbl := m.Header.StartTimeLocal
		if startLbl == "" {
			startLbl = m.Meta.ModifiedLocal
		}

		report.Points = append(report.Points, model.MatchTrendPoint{
			ID:            m.Meta.ID,
			StartLocal:    startLbl,
			GameType:      m.Header.GameType,
			MapLabel:      m.Meta.MapLabel,
			Outcome:       m.Review.Outcome,
			Team:          m.Review.Team,
			Score:         m.Review.Score,
			ScorePerMin:   m.Review.ScorePerMin,
			AirKills:      m.Review.AirKills,
			GroundKills:   m.Review.GroundKills,
			SAMKills:      m.Review.SAMKills,
			NavalKills:    m.Review.NavalKills,
			Deaths:        m.Review.Deaths,
			MissileEvades: m.Review.MissileEvades,
			NukeKills:     nukeKills,
			DeathByCat:    deathCopy,
			Crafts:        crafts,
		})
	}

	if decided > 0 {
		report.WinRatePct = round1(float64(wins) / float64(decided) * 100.0)
	}
	return report
}

func categorizeKill(weapon string, victimID uint64, victimModel string) string {
	if isNukeWeapon(weapon) {
		return "nuke"
	}
	vm := strings.ToLower(victimModel)
	if strings.HasPrefix(vm, "ships/") ||
		strings.Contains(vm, "destroyer") ||
		strings.Contains(vm, "frigate") ||
		strings.Contains(vm, "cruiser") ||
		strings.Contains(vm, "carrier") ||
		strings.Contains(vm, "corvette") {
		return "naval"
	}
	if victimID != 0 || isAIAirModel(vm) {
		return "air"
	}
	if isSAMModel(vm) {
		return "sam"
	}
	return "ground"
}

func classifyDeathCategory(k model.KillEvent, focusID uint64) string {
	w := strings.ToLower(k.Weapon)
	km := strings.ToLower(k.KillerModel)
	if k.KillerID == focusID || (k.KillerID == 0 && km == "" && w == "") || strings.Contains(w, "crash") {
		return "Crash"
	}
	if k.KillerID != 0 && k.KillerID != focusID {
		return "Player Air"
	}
	if strings.HasPrefix(km, "ships/") ||
		strings.Contains(km, "destroyer") ||
		strings.Contains(km, "frigate") ||
		strings.Contains(km, "cruiser") ||
		strings.Contains(km, "carrier") ||
		strings.Contains(w, "rim_174") ||
		strings.Contains(w, "sm_6") ||
		strings.Contains(w, "hhq_16") ||
		strings.Contains(w, "aster_15") {
		return "AI Ship"
	}
	if strings.Contains(km, "5p85") ||
		strings.Contains(km, "5n6") ||
		strings.Contains(km, "s_300") ||
		strings.Contains(km, "samp_t") ||
		strings.Contains(km, "patriot") ||
		strings.Contains(km, "buk") ||
		strings.Contains(km, "hq_9") ||
		strings.Contains(w, "aster_30") ||
		strings.Contains(w, "mim_104") ||
		strings.Contains(w, "9m317") ||
		strings.Contains(w, "9m38") {
		return "LR-SAM"
	}
	return "SHORAD"
}

func isNukeWeapon(weapon string) bool {
	w := strings.ToLower(weapon)
	return strings.Contains(w, "b61") ||
		strings.Contains(w, "nuke") ||
		strings.Contains(w, "rds_4") ||
		strings.Contains(w, "rn_24") ||
		strings.Contains(w, "rn_28") ||
		strings.Contains(w, "30kt") ||
		strings.Contains(w, "5kt")
}

func isBombOrNukeWeapon(w string) bool {
	return isNukeWeapon(w) ||
		strings.Contains(w, "gbu") ||
		strings.Contains(w, "jsow") ||
		strings.Contains(w, "agm_154") ||
		strings.Contains(w, "fab") ||
		strings.Contains(w, "kab") ||
		strings.Contains(w, "ls_6") ||
		strings.Contains(w, "mk_8") ||
		strings.Contains(w, "paveway") ||
		strings.Contains(w, "bomb")
}

func isARHWeapon(w string) bool {
	return strings.Contains(w, "aim_120") ||
		strings.Contains(w, "aim120") ||
		strings.Contains(w, "r_77") ||
		strings.Contains(w, "r77") ||
		strings.Contains(w, "pl12") ||
		strings.Contains(w, "pl_12") ||
		strings.Contains(w, "pl15") ||
		strings.Contains(w, "mica") ||
		strings.Contains(w, "meteor") ||
		strings.Contains(w, "aam_4") ||
		strings.Contains(w, "derby")
}

func isSAMModel(vm string) bool {
	vm = strings.ToLower(vm)
	for _, kw := range []string{
		"samp_t", "crotale", "flarakrad", "pantsyr", "zprk", "2s6",
		"buk", "tor_m", "5p85", "5n6", "s_300", "patriot", "roland",
		"adats", "osa", "strela", "ito_90", "aew_radar", "tps_59", "55j6",
	} {
		if strings.Contains(vm, kw) {
			return true
		}
	}
	return false
}

func isAIAirModel(vm string) bool {
	return strings.Contains(vm, "ai_plane") ||
		strings.Contains(vm, "f_86") ||
		strings.Contains(vm, "mig_15") ||
		strings.Contains(vm, "b_29") ||
		strings.Contains(vm, "tu_4") ||
		strings.Contains(vm, "uav") ||
		strings.Contains(vm, "drone")
}

func collectPlayerCrafts(p carve.SessionPlayer, entityCrafts []string) []string {
	var out []string
	if len(p.Crafts) > 0 {
		keys := make([]string, 0, len(p.Crafts))
		for k := range p.Crafts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if c := p.Crafts[k]; c != "" && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	for _, c := range entityCrafts {
		if c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func topNKeys(m map[string]int, n int) []string {
	if len(m) == 0 {
		return nil
	}
	type kv struct {
		k string
		v int
	}
	items := make([]kv, 0, len(m))
	for k, v := range m {
		items = append(items, kv{k: k, v: v})
	}
	slices.SortFunc(items, func(a, b kv) int {
		if a.v != b.v {
			return b.v - a.v
		}
		return strings.Compare(a.k, b.k)
	})
	if len(items) > n {
		items = items[:n]
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.k
	}
	return out
}

func findNearestPos(path []game.SpaceTime, t uint32, maxDiffMs uint32) *game.SpaceTime {
	if len(path) == 0 {
		return nil
	}
	bestIdx := -1
	var bestDiff uint32 = math.MaxUint32
	for i := range path {
		var diff uint32
		if path[i].Time >= t {
			diff = path[i].Time - t
		} else {
			diff = t - path[i].Time
		}
		if diff < bestDiff {
			bestDiff = diff
			bestIdx = i
		}
	}
	if bestIdx >= 0 && bestDiff <= maxDiffMs {
		cp := path[bestIdx]
		return &cp
	}
	return nil
}

func findNearestPosInTracks(tracks []model.FlightTrack, tSec float64, maxDiffSec float64) *game.SpaceTime {
	var best *game.SpaceTime
	bestDiff := maxDiffSec + 1.0
	for _, tr := range tracks {
		for _, pt := range tr.Points {
			diff := math.Abs(pt.T - tSec)
			if diff <= maxDiffSec && diff < bestDiff {
				bestDiff = diff
				best = &game.SpaceTime{
					Time: uint32(pt.T * 1000),
					X:    pt.X * 1000.0,
					Y:    pt.Y,
					Z:    pt.Z * 1000.0,
				}
			}
		}
	}
	return best
}

func interpEntityPos(path []game.SpaceTime, t uint32) (x, y, z, hdg, spd float64, ok bool) {
	if len(path) < 2 || t < path[0].Time || t > path[len(path)-1].Time {
		return 0, 0, 0, 0, 0, false
	}
	lo, hi := 0, len(path)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if path[mid].Time <= t {
			lo = mid
		} else {
			hi = mid
		}
	}
	a, b := path[lo], path[hi]
	// Reject large tracking gaps (> 8s) or respawn/teleport jumps (> 6 km) instead of freezing at a stale airfield with hdg=0!
	if b.Time <= a.Time || b.Time-a.Time > 8000 {
		return 0, 0, 0, 0, 0, false
	}
	segDist := math.Sqrt((b.X-a.X)*(b.X-a.X) + (b.Y-a.Y)*(b.Y-a.Y) + (b.Z-a.Z)*(b.Z-a.Z))
	if segDist > 6000 {
		return 0, 0, 0, 0, 0, false
	}
	f := float64(t-a.Time) / float64(b.Time-a.Time)
	x = a.X + (b.X-a.X)*f
	y = a.Y + (b.Y-a.Y)*f
	z = a.Z + (b.Z-a.Z)*f

	// Compute velocity heading across a clean contiguous ~2s window without crossing any jump/gap
	i0, i1 := lo, hi
	for i0 > 0 && t-path[i0-1].Time <= 1200 {
		pPrev, pCur := path[i0-1], path[i0]
		if pCur.Time-pPrev.Time > 4000 || math.Hypot(pCur.X-pPrev.X, pCur.Z-pPrev.Z) > 3500 {
			break
		}
		i0--
	}
	for i1 < len(path)-1 && path[i1+1].Time-t <= 1200 {
		pCur, pNext := path[i1], path[i1+1]
		if pNext.Time-pCur.Time > 4000 || math.Hypot(pNext.X-pCur.X, pNext.Z-pCur.Z) > 3500 {
			break
		}
		i1++
	}
	dt := float64(path[i1].Time-path[i0].Time) / 1000.0
	if dt <= 0.05 || dt > 8.0 {
		return 0, 0, 0, 0, 0, false
	}
	vx := (path[i1].X - path[i0].X) / dt
	vy := (path[i1].Y - path[i0].Y) / dt
	vz := (path[i1].Z - path[i0].Z) / dt
	spd = math.Sqrt(vx*vx+vy*vy+vz*vz) * 3.6
	if spd > 2600 {
		return 0, 0, 0, 0, 0, false
	}
	hdg = math.Mod(math.Atan2(vx, vz)*180/math.Pi+360, 360)
	return x, y, z, hdg, spd, true
}

func maxEntityTimeSec(entities []carve.SessionEntity) float64 {
	var maxMs uint32
	for _, e := range entities {
		for _, p := range e.Path {
			if p.Time > maxMs {
				maxMs = p.Time
			}
		}
	}
	return float64(maxMs) / 1000.0
}

func cstr(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		return string(b[:idx])
	}
	return string(b)
}

func fmtMs(ms uint32) string {
	totalSec := ms / 1000
	m := totalSec / 60
	s := totalSec % 60
	rem := ms % 1000
	return fmt.Sprintf("%02d:%02d.%03d", m, s, rem)
}

func difficultyName(d byte) string {
	switch d & 0x0F {
	case 0:
		return "Arcade"
	case 1:
		return "Realistic"
	case 2:
		return "Simulator"
	default:
		switch (d >> 2) & 3 {
		case 0:
			return "Arcade"
		case 1:
			return "Realistic"
		case 2:
			return "Simulator"
		default:
			return fmt.Sprintf("Custom(%d)", d)
		}
	}
}

func damageVariantName(v carve.DamageVariant) string {
	switch v {
	case carve.DamageVariantHit:
		return "hit"
	case carve.DamageVariantCritical:
		return "critical"
	case carve.DamageVariantSevere:
		return "severe"
	default:
		return fmt.Sprintf("unknown(%d)", v)
	}
}

func isValidWorldPos(xM, yM, zM float64) bool {
	if math.IsNaN(xM) || math.IsInf(xM, 0) ||
		math.IsNaN(yM) || math.IsInf(yM, 0) ||
		math.IsNaN(zM) || math.IsInf(zM, 0) {
		return false
	}
	if xM == 0 && yM == 0 && zM == 0 {
		return false
	}
	return math.Abs(xM) <= 250000 && math.Abs(zM) <= 250000 && yM >= -2000 && yM <= 40000
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}
func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}
func round3(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1000) / 1000
}
