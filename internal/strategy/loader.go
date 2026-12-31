package strategy

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/wttac/wt-tac/internal/model"
)

// MapConfig defines static metadata and asset filenames for a Nuclear Escalation map.
type MapConfig struct {
	ID         string
	Label      string
	MinKm      float64
	SpanKm     float64
	WaterM     float64
	MaxElevM   float64
	StdFile    string
	MirrorFile string
	LogicStd   string
	LogicMir   string
	HeightWebP string
	HeightMeta string
	ImageURL   string
	TopoURL    string
	RoadsURL   string
}

// MapInfo summarizes an available Nuclear Escalation map for API listing.
type MapInfo struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	MinKm    float64 `json:"minKm"`
	SpanKm   float64 `json:"spanKm"`
	WaterM   float64 `json:"waterM"`
	MaxElevM float64 `json:"maxElevM"`
}

var mapConfigs = []MapConfig{
	{
		ID:         "city",
		Label:      "South Eastern City",
		MinKm:      -65.536,
		SpanKm:     131.072,
		WaterM:     0,
		MaxElevM:   1232,
		StdFile:    "map_data_city.json",
		MirrorFile: "map_data_city_mirror.json",
		LogicStd:   "mission_logic_city.json",
		LogicMir:   "mission_logic_city_mirror.json",
		HeightWebP: "generated/southeastern_city_heightmap/southeastern_city_height_16bit.webp",
		HeightMeta: "generated/southeastern_city_heightmap/southeastern_city_height_meta.json",
		ImageURL:   "/nt-map/air_south_eastern_city_map.png",
		TopoURL:    "/nt-map/generated/southeastern_city_heightmap/southeastern_city_topography.webp",
		RoadsURL:   "/nt-map/road_network_city.json",
	},
	{
		ID:         "archipelago",
		Label:      "Archipelago",
		MinKm:      -131.072,
		SpanKm:     262.144,
		WaterM:     0,
		MaxElevM:   4970,
		StdFile:    "map_data.json",
		MirrorFile: "map_data_mirror.json",
		LogicStd:   "mission_logic.json",
		LogicMir:   "mission_logic_mirror.json",
		HeightWebP: "terrain_height_16bit.webp",
		HeightMeta: "terrain_meta.json",
		ImageURL:   "/nt-map/map_4k.png",
		TopoURL:    "/nt-map/topographic_map.webp",
		RoadsURL:   "/nt-map/road_network.json",
	},
	{
		ID:         "kamchatka",
		Label:      "Kamchatka",
		MinKm:      -65.536,
		SpanKm:     131.072,
		WaterM:     -5,
		MaxElevM:   4255,
		StdFile:    "map_data_kamchatka.json",
		MirrorFile: "map_data_kamchatka_mirror.json",
		LogicStd:   "mission_logic_kamchatka.json",
		LogicMir:   "mission_logic_kamchatka_mirror.json",
		HeightWebP: "generated/kamchatka_heightmap/kamchatka_height_16bit.webp",
		HeightMeta: "generated/kamchatka_heightmap/kamchatka_height_meta.json",
		ImageURL:   "/nt-map/air_kamchatka_map.png",
		TopoURL:    "/nt-map/generated/kamchatka_heightmap/kamchatka_topography.webp",
		RoadsURL:   "/nt-map/road_network_kamchatka.json",
	},
	{
		ID:         "northern_islands",
		Label:      "Northern Islands",
		MinKm:      -131.072,
		SpanKm:     262.144,
		WaterM:     0,
		MaxElevM:   1200,
		StdFile:    "map_data_northern_islands.json",
		MirrorFile: "map_data_northern_islands_mirror.json",
		LogicStd:   "mission_logic_northern_islands.json",
		LogicMir:   "mission_logic_northern_islands_mirror.json",
		HeightWebP: "generated/northern_islands_heightmap/northern_islands_height_16bit.webp",
		HeightMeta: "generated/northern_islands_heightmap/northern_islands_height_meta.json",
		ImageURL:   "/nt-map/air_northern_islands_map.png",
		TopoURL:    "/nt-map/generated/northern_islands_heightmap/northern_islands_topography.webp",
		RoadsURL:   "/nt-map/road_network_northern_islands.json",
	},
}

// Engine holds loaded Nuclear Escalation map bundles, unit specs, terrain grids, and BR 9.7+ aircraft catalog.
type Engine struct {
	assetsDir    string
	dataVersion  string
	mu           sync.RWMutex
	configs      map[string]MapConfig
	bundles      map[string]*model.NEMapBundle
	unitSpecs    map[string]model.UnitSpec
	terrains     map[string]*TerrainGrid
	aircraft     []model.AircraftProfile
	aircraftByID map[string]model.AircraftProfile
}

var (
	defaultMu     sync.Mutex
	defaultEngine *Engine
)

// Init initializes the package-level default Strategy Engine from assetsDir.
func Init(assetsDir string) error {
	eng, err := NewEngine(assetsDir)
	if err != nil {
		return err
	}
	defaultMu.Lock()
	defaultEngine = eng
	defaultMu.Unlock()
	return nil
}

// Default returns the lazily initialized package-level Strategy Engine.
func Default() (*Engine, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultEngine != nil {
		return defaultEngine, nil
	}
	dir := resolveDefaultAssetsDir()
	eng, err := NewEngine(dir)
	if err != nil {
		return nil, err
	}
	defaultEngine = eng
	return defaultEngine, nil
}

func resolveDefaultAssetsDir() string {
	if env := os.Getenv("WT_ASSETS_DIR"); env != "" {
		if st, err := os.Stat(env); err == nil && st.IsDir() {
			return env
		}
	}
	candidates := []string{
		filepath.Join("assets", "nt-map"),
		filepath.Join("..", "..", "assets", "nt-map"),
		filepath.Join("..", "assets", "nt-map"),
		`E:\wt_analysis\assets\nt-map`,
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "map_data_city.json")); err == nil && !st.IsDir() {
			return c
		}
	}
	return filepath.Join("assets", "nt-map")
}

// NewEngine loads all unit specs, Nuclear Escalation maps (standard + mirror), and heightmaps.
func NewEngine(assetsDir string) (*Engine, error) {
	if assetsDir == "" {
		assetsDir = resolveDefaultAssetsDir()
	}
	e := &Engine{
		assetsDir: assetsDir,
		configs:   make(map[string]MapConfig, len(mapConfigs)),
		bundles:   make(map[string]*model.NEMapBundle, len(mapConfigs)*2),
		unitSpecs: make(map[string]model.UnitSpec),
		terrains:  make(map[string]*TerrainGrid, len(mapConfigs)),
	}
	for _, cfg := range mapConfigs {
		e.configs[cfg.ID] = cfg
	}

	if vb, err := os.ReadFile(filepath.Join(assetsDir, "version.json")); err == nil {
		var vj struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(vb, &vj) == nil {
			e.dataVersion = strings.TrimSpace(vj.Version)
		}
	}

	if err := e.loadUnitSpecs(); err != nil {
		return nil, fmt.Errorf("load unit specs: %w", err)
	}
	e.loadAircraftCatalog()
	for _, cfg := range mapConfigs {
		tg, err := loadTerrainGrid(assetsDir, cfg)
		if err != nil {
			return nil, fmt.Errorf("load terrain %s: %w", cfg.ID, err)
		}
		e.terrains[cfg.ID] = tg

		for _, mirror := range []bool{false, true} {
			bundle, err := e.loadMapBundle(cfg, mirror)
			if err != nil {
				return nil, fmt.Errorf("load bundle %s (mirror=%v): %w", cfg.ID, mirror, err)
			}
			e.bundles[bundleKey(cfg.ID, mirror)] = bundle
		}
	}
	return e, nil
}

func bundleKey(mapID string, mirror bool) string {
	if mirror {
		return mapID + ":mirror"
	}
	return mapID + ":std"
}

// ListMaps returns metadata for all supported Nuclear Escalation maps.
func ListMaps() []MapInfo {
	out := make([]MapInfo, 0, len(mapConfigs))
	for _, cfg := range mapConfigs {
		out = append(out, MapInfo{
			ID:       cfg.ID,
			Label:    cfg.Label,
			MinKm:    cfg.MinKm,
			SpanKm:   cfg.SpanKm,
			WaterM:   cfg.WaterM,
			MaxElevM: cfg.MaxElevM,
		})
	}
	return out
}

// ListMaps returns metadata for all supported Nuclear Escalation maps on the engine.
func (e *Engine) ListMaps() []MapInfo {
	return ListMaps()
}

// DataVersion returns the loaded Nuclear Escalation map data version (e.g. "2.63.0.22-1").
func (e *Engine) DataVersion() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.dataVersion
}

// GetMapBundle returns a map bundle using the default Engine.
func GetMapBundle(mapID string, mirror bool) (*model.NEMapBundle, error) {
	eng, err := Default()
	if err != nil {
		return nil, err
	}
	return eng.GetMapBundle(mapID, mirror)
}

// GetMapBundle returns the cached NEMapBundle for mapID and mirror variant.
func (e *Engine) GetMapBundle(mapID string, mirror bool) (*model.NEMapBundle, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	b, ok := e.bundles[bundleKey(normalizeMapID(mapID), mirror)]
	if !ok {
		return nil, fmt.Errorf("unknown map %q (mirror=%v)", mapID, mirror)
	}
	return b, nil
}

// GetUnitSpec returns a parsed UnitSpec using the default Engine.
func GetUnitSpec(className string) (model.UnitSpec, bool) {
	eng, err := Default()
	if err != nil {
		return model.UnitSpec{}, false
	}
	return eng.GetUnitSpec(className)
}

// GetUnitSpec returns the parsed UnitSpec for a unit class name.
func (e *Engine) GetUnitSpec(className string) (model.UnitSpec, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s, ok := e.unitSpecs[className]
	return s, ok
}

// ListUnitSpecs returns a copy of all loaded UnitSpecs keyed by unit class name.
func (e *Engine) ListUnitSpecs() map[string]model.UnitSpec {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make(map[string]model.UnitSpec, len(e.unitSpecs))
	for k, v := range e.unitSpecs {
		out[k] = v
	}
	return out
}

func normalizeMapID(mapID string) string {
	s := strings.ToLower(strings.TrimSpace(mapID))
	switch s {
	case "south_eastern_city", "southeastern_city", "air_south_eastern_city":
		return "city"
	case "air_archipelago":
		return "archipelago"
	case "air_kamchatka":
		return "kamchatka"
	case "air_northern_islands":
		return "northern_islands"
	default:
		return s
	}
}

// CoordsToGrid converts world coordinates (km) to an 8x8 War Thunder grid ("A1".."H8",
// where 'A' is top +Z and '1' is left -X) and numpad keypad (1 bottom-left .. 9 top-right).
func CoordsToGrid(minKm, spanKm, xKm, zKm float64) (string, int) {
	if spanKm <= 0 {
		return "A1", 5
	}
	maxKm := minKm + spanKm
	fx := (xKm - minKm) / spanKm
	fz := (maxKm - zKm) / spanKm
	if fx < 0 {
		fx = 0
	} else if fx >= 1 {
		fx = 0.999999
	}
	if fz < 0 {
		fz = 0
	} else if fz >= 1 {
		fz = 0.999999
	}

	col := int(fx * 8.0) // 0..7
	row := int(fz * 8.0) // 0..7

	grid := fmt.Sprintf("%c%d", 'A'+row, col+1)

	kx := int((fx*8.0 - float64(col)) * 3.0)
	ky := int((fz*8.0 - float64(row)) * 3.0)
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
	keypad := (2-ky)*3 + kx + 1
	return grid, keypad
}

// Raw JSON schemas for nt-map data files

type rawUnitSpecWeapon struct {
	Name             string   `json:"name"`
	Ammo             *int     `json:"ammo"`
	EffectiveMaximum *float64 `json:"effective_maximum"`
	PhysicalMaximum  *float64 `json:"physical_maximum"`
	AIMaximum        *float64 `json:"ai_maximum"`
	ReloadSeconds    *float64 `json:"reload_seconds"`
}

type rawUnitSpecSensor struct {
	Nominal          *float64  `json:"nominal"`
	Maximum          *float64  `json:"maximum"`
	ScopeRanges      []float64 `json:"scope_ranges"`
	DesignationRange *float64  `json:"designation_range"`
}

type rawUnitSpec struct {
	UnitClass         string                       `json:"unit_class"`
	UnitType          string                       `json:"unit_type"`
	MaximumSpeedKph   *float64                     `json:"maximum_speed_kph"`
	TargetChannels    *int                         `json:"target_channels"`
	EngagementRange   *float64                     `json:"engagement_range"`
	AIEngagementRange *float64                     `json:"ai_engagement_range"`
	Sensors           map[string]rawUnitSpecSensor `json:"sensors"`
	Weapons           []rawUnitSpecWeapon          `json:"weapons"`
}

type rawMapRunway struct {
	Start [3]float64 `json:"start"`
	End   [3]float64 `json:"end"`
	Width float64    `json:"width"`
}

type rawMapUnit struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	SlotType    string     `json:"slot_type"`
	WorldPos    [3]float64 `json:"world_pos"`
	ThreatRange *float64   `json:"threat_range"`
}

type rawMapRoutePoint struct {
	WorldPos [3]float64 `json:"world_pos"`
}

type rawMapRoute struct {
	Points []rawMapRoutePoint `json:"points"`
}

type rawMapEntry struct {
	Name           string                  `json:"name"`
	UnitClass      string                  `json:"unit_class"`
	Team           int                     `json:"team"`
	SourceGroup    string                  `json:"source_group"`
	Category       string                  `json:"category"`
	RandomRotation bool                    `json:"random_rotation"`
	WorldPos       [3]float64              `json:"world_pos"`
	Runways        []rawMapRunway          `json:"runways"`
	Route          *rawMapRoute            `json:"route"`
	UnitsByEra     map[string][]rawMapUnit `json:"units_by_era"`
}

type rawConvoyLink struct {
	Factory  string     `json:"factory"`
	Assembly string     `json:"assembly"`
	Team     int        `json:"team"`
	Resource string     `json:"resource"`
	From     [3]float64 `json:"from"`
	To       [3]float64 `json:"to"`
}

type rawMissionLogic struct {
	LikelyConvoyLinks []rawConvoyLink `json:"likely_convoy_links"`
}

func (e *Engine) loadUnitSpecs() error {
	specBytes, err := os.ReadFile(filepath.Join(e.assetsDir, "unit_specs.json"))
	if err != nil {
		return err
	}
	var rawSpecs map[string]rawUnitSpec
	if err := json.Unmarshal(specBytes, &rawSpecs); err != nil {
		return err
	}

	var rawAny map[string]any
	_ = json.Unmarshal(specBytes, &rawAny)

	displayNames := make(map[string]string)
	dispBytes, err := os.ReadFile(filepath.Join(e.assetsDir, "unit_display_names.json"))
	if err == nil {
		var dispRoot map[string]map[string]string
		if json.Unmarshal(dispBytes, &dispRoot) == nil {
			if en, ok := dispRoot["en"]; ok {
				displayNames = en
			}
		}
	}

	for cls, rs := range rawSpecs {
		spec := model.UnitSpec{
			UnitClass:      cls,
			DisplayName:    pickDisplayName(displayNames, cls),
			UnitType:       rs.UnitType,
			TargetChannels: rs.TargetChannels,
			Raw:            rawAny[cls],
		}
		if rs.MaximumSpeedKph != nil {
			spec.MaxSpeedKph = *rs.MaximumSpeedKph
		}
		if rs.AIEngagementRange != nil {
			spec.AIEngagementRangeM = *rs.AIEngagementRange
		}
		if rs.EngagementRange != nil {
			spec.MaxRangeM = *rs.EngagementRange
			spec.NominalRangeM = *rs.EngagementRange
		}
		for _, w := range rs.Weapons {
			if w.EffectiveMaximum != nil && *w.EffectiveMaximum > spec.MaxRangeM {
				spec.MaxRangeM = *w.EffectiveMaximum
			}
			if w.AIMaximum != nil && *w.AIMaximum > spec.AIEngagementRangeM {
				spec.AIEngagementRangeM = *w.AIMaximum
			}
			if w.Ammo != nil && *w.Ammo > spec.AmmoCount {
				spec.AmmoCount = *w.Ammo
			}
			if w.ReloadSeconds != nil && *w.ReloadSeconds > 0 && (spec.ReloadSeconds == 0 || *w.ReloadSeconds < spec.ReloadSeconds) {
				spec.ReloadSeconds = *w.ReloadSeconds
			}
		}
		if spec.NominalRangeM == 0 {
			for _, s := range rs.Sensors {
				if s.Nominal != nil && *s.Nominal > spec.NominalRangeM {
					spec.NominalRangeM = *s.Nominal
				}
				if s.DesignationRange != nil && *s.DesignationRange > spec.NominalRangeM {
					spec.NominalRangeM = *s.DesignationRange
				}
				for _, sr := range s.ScopeRanges {
					if sr > spec.NominalRangeM {
						spec.NominalRangeM = sr
					}
				}
			}
		}
		e.unitSpecs[cls] = spec
	}
	return nil
}

func pickDisplayName(names map[string]string, cls string) string {
	if s, ok := names[cls+"#short"]; ok && s != "" {
		return s
	}
	if s, ok := names[cls]; ok && s != "" {
		return s
	}
	return cls
}

var trailingDigitsRe = regexp.MustCompile(`(\d+)$`)
var coastalBatteryRe = regexp.MustCompile(`^(t[12]_coastal_battery_\d+)`)

func extractSiteNum(name string) string {
	m := trailingDigitsRe.FindStringSubmatch(name)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

var eraOrder = []string{
	"rank-40-50", "rank-39-39", "rank-37-38",
	"rank-35-36", "rank-34-34", "rank-31-33", "rank-31-36",
	"rank-28-30", "rank-27-27", "rank-27-30", "rank-0-26",
}

func pickEraUnits(unitsByEra map[string][]rawMapUnit) []rawMapUnit {
	if unitsByEra == nil {
		return nil
	}
	for _, era := range eraOrder {
		if u, ok := unitsByEra[era]; ok && len(u) > 0 {
			return u
		}
	}
	return nil
}

func pickStrictTopEraUnits(unitsByEra map[string][]rawMapUnit) []rawMapUnit {
	if unitsByEra == nil {
		return nil
	}
	for _, era := range eraOrder {
		if u, ok := unitsByEra[era]; ok {
			return u
		}
	}
	return nil
}

func withVersion(rawURL, ver string) string {
	if rawURL == "" || ver == "" {
		return rawURL
	}
	if strings.Contains(rawURL, "?") {
		return rawURL + "&v=" + ver
	}
	return rawURL + "?v=" + ver
}

func (e *Engine) loadMapBundle(cfg MapConfig, mirror bool) (*model.NEMapBundle, error) {
	mapFile := cfg.StdFile
	logicFile := cfg.LogicStd
	if mirror {
		mapFile = cfg.MirrorFile
		logicFile = cfg.LogicMir
	}

	rawBytes, err := os.ReadFile(filepath.Join(e.assetsDir, mapFile))
	if err != nil {
		return nil, err
	}
	var entries []rawMapEntry
	if err := json.Unmarshal(rawBytes, &entries); err != nil {
		return nil, err
	}

	logicBytes, err := os.ReadFile(filepath.Join(e.assetsDir, logicFile))
	if err != nil {
		return nil, err
	}
	var logic rawMissionLogic
	if err := json.Unmarshal(logicBytes, &logic); err != nil {
		return nil, err
	}

	bundle := &model.NEMapBundle{
		MapID:       cfg.ID,
		Label:       cfg.Label,
		Mirror:      mirror,
		DataVersion: e.dataVersion,
		MinKm:       cfg.MinKm,
		SpanKm:      cfg.SpanKm,
		WaterM:      cfg.WaterM,
		MaxElevM:    cfg.MaxElevM,
		ImageURL:      withVersion(cfg.ImageURL, e.dataVersion),
		TopoURL:       withVersion(cfg.TopoURL, e.dataVersion),
		RoadsURL:      withVersion(cfg.RoadsURL, e.dataVersion),
		HeightURL:     withVersion("/nt-map/"+cfg.HeightWebP, e.dataVersion),
		HeightMetaURL: withVersion("/nt-map/"+cfg.HeightMeta, e.dataVersion),
	}

	type coverItem struct {
		entry rawMapEntry
		xKm   float64
		zKm   float64
		cls   string
		used  bool
	}
	type coastalGroup struct {
		prefix    string
		siteNum   string
		team      int
		worldPos  [3]float64
		asmCounts map[string]int
		aaCounts  map[string]int
		aaRaw     []rawMapUnit
	}
	var covers []coverItem
	var samEntries []rawMapEntry
	coastals := make(map[string]*coastalGroup)

	for _, ent := range entries {
		nameL := strings.ToLower(ent.Name)
		clsL := strings.ToLower(ent.UnitClass)
		xKm := ent.WorldPos[0] / 1000.0
		zKm := ent.WorldPos[2] / 1000.0
		elevM := ent.WorldPos[1]
		grid, kp := CoordsToGrid(cfg.MinKm, cfg.SpanKm, xKm, zKm)

		switch {
		case strings.Contains(nameL, "sam_cover_foundation") || strings.Contains(nameL, "spaa_cover_foundation"):
			ucls := ""
			for _, u := range pickEraUnits(ent.UnitsByEra) {
				if u.Name != "" {
					ucls = u.Name
					break
				}
			}
			covers = append(covers, coverItem{entry: ent, xKm: xKm, zKm: zKm, cls: ucls})

		case strings.Contains(clsL, "dyn_sam_site") || strings.Contains(clsL, "long_sam_site") || strings.Contains(clsL, "short_sam_site") || strings.Contains(nameL, "short_sam_site") || strings.Contains(nameL, "long_sam_site"):
			samEntries = append(samEntries, ent)

		case strings.Contains(clsL, "aew_radar") || (strings.Contains(nameL, "longrange_radar") && !strings.Contains(nameL, "place")):
			sysLbl := aewShortLabel(ent.UnitClass)
			num := extractSiteNum(ent.Name)
			lbl := sysLbl
			if num != "" {
				lbl = fmt.Sprintf("%s #%s", sysLbl, num)
			}
			bundle.AEWs = append(bundle.AEWs, model.AewRadar{
				Key:    ent.Name,
				ID:     ent.Name,
				Label:  lbl,
				Class:  ent.UnitClass,
				Team:   ent.Team,
				XKm:    xKm,
				ZKm:    zKm,
				ElevM:  elevM,
				Grid:   grid,
				Keypad: kp,
			})

		case ent.SourceGroup == "ships":
			ship := e.parseShip(cfg, ent)
			bundle.Ships = append(bundle.Ships, ship)
			if ship.Role == "Carrier" {
				bundle.Airfields = append(bundle.Airfields, model.AirfieldSite{
					ID:        ship.Key,
					Label:     ship.Name,
					Team:      ship.Team,
					IsCarrier: true,
					XKm:       ship.XKm,
					ZKm:       ship.ZKm,
					Grid:      ship.Grid,
					Keypad:    ship.Keypad,
				})
			}

		case ent.Category == "airfield":
			eraUnits := pickEraUnits(ent.UnitsByEra)
			af := model.AirfieldSite{
				ID:     ent.Name,
				Label:  formatAirfieldLabel(ent.Name),
				Team:   ent.Team,
				XKm:    xKm,
				ZKm:    zKm,
				Grid:   grid,
				Keypad: kp,
				AADesc: summarizeAA(eraUnits),
				Subs:   extractSpAAOffsets(ent.WorldPos, eraUnits),
			}
			for _, rw := range ent.Runways {
				af.Runway = append(af.Runway,
					[2]float64{rw.Start[0] / 1000.0, rw.Start[2] / 1000.0},
					[2]float64{rw.End[0] / 1000.0, rw.End[2] / 1000.0},
				)
			}
			bundle.Airfields = append(bundle.Airfields, af)

		case ent.Category == "assembly_area" || ent.Category == "fuel_factory" || ent.Category == "ammo_factory" || ent.Category == "strongpoint" || strings.Contains(nameL, "tactical_missile"):
			eraUnits := pickEraUnits(ent.UnitsByEra)
			kind := baseCategoryToKind(ent.Category, nameL)
			num := extractSiteNum(ent.Name)
			lbl := kind
			if num != "" {
				lbl = fmt.Sprintf("%s #%s", kind, num)
			}
			bundle.Bases = append(bundle.Bases, model.BaseTarget{
				Key:    ent.Name,
				ID:     ent.Name,
				Label:  lbl,
				Kind:   kind,
				Team:   ent.Team,
				XKm:    xKm,
				ZKm:    zKm,
				ElevM:  elevM,
				Grid:   grid,
				Keypad: kp,
				AADesc: summarizeAA(eraUnits),
				Subs:   extractSpAAOffsets(ent.WorldPos, eraUnits),
			})

		default:
			if m := coastalBatteryRe.FindStringSubmatch(nameL); len(m) == 2 {
				prefix := m[1]
				eraUnits := pickStrictTopEraUnits(ent.UnitsByEra)
				if len(eraUnits) == 0 {
					continue
				}
				grp, ok := coastals[prefix]
				if !ok {
					grp = &coastalGroup{
						prefix:    prefix,
						siteNum:   extractSiteNum(prefix),
						team:      ent.Team,
						worldPos:  ent.WorldPos,
						asmCounts: make(map[string]int),
						aaCounts:  make(map[string]int),
					}
					coastals[prefix] = grp
				}
				if strings.HasSuffix(nameL, "_aa") {
					for _, u := range eraUnits {
						if u.Name != "" {
							grp.aaCounts[coverShortName(u.Name)]++
							grp.aaRaw = append(grp.aaRaw, u)
						}
					}
				} else {
					for _, u := range eraUnits {
						if u.Name != "" {
							grp.asmCounts[e.coastalAsmShortName(u.Name)]++
						}
					}
				}
			}
		}
	}

	// Emit grouped Coastal ASM batteries
	for _, grp := range coastals {
		if len(grp.asmCounts) == 0 && len(grp.aaCounts) == 0 {
			continue
		}
		xKm := grp.worldPos[0] / 1000.0
		zKm := grp.worldPos[2] / 1000.0
		grid, kp := CoordsToGrid(cfg.MinKm, cfg.SpanKm, xKm, zKm)
		lbl := "Coastal ASM"
		if grp.siteNum != "" {
			lbl = fmt.Sprintf("Coastal ASM #%s", grp.siteNum)
		}
		if len(grp.asmCounts) > 0 {
			lbl = fmt.Sprintf("%s (%s)", lbl, formatCoverDesc(grp.asmCounts))
		}
		bundle.Bases = append(bundle.Bases, model.BaseTarget{
			Key:    grp.prefix,
			ID:     grp.prefix,
			Label:  lbl,
			Kind:   "Coastal ASM",
			Team:   grp.team,
			XKm:    xKm,
			ZKm:    zKm,
			ElevM:  grp.worldPos[1],
			Grid:   grid,
			Keypad: kp,
			AADesc: formatCoverDesc(grp.aaCounts),
			Subs:   extractSpAAOffsets(grp.worldPos, grp.aaRaw),
		})
	}

	// Build SAM sites and pair cover foundations within 1.2 km
	for _, ent := range samEntries {
		xKm := ent.WorldPos[0] / 1000.0
		zKm := ent.WorldPos[2] / 1000.0
		grid, kp := CoordsToGrid(cfg.MinKm, cfg.SpanKm, xKm, zKm)

		eraUnits := pickEraUnits(ent.UnitsByEra)
		sysName, rangeKm := classifySamSystem(eraUnits, ent.Name)
		subs := make([]model.SubUnitOffset, 0, len(eraUnits)+2)
		for _, u := range eraUnits {
			role := ""
			switch strings.ToLower(u.Role) {
			case "launcher":
				role = "L"
			case "tracker_radar":
				role = "T"
			case "detector_radar":
				role = "S"
			}
			if role != "" {
				subs = append(subs, model.SubUnitOffset{
					DxM:  u.WorldPos[0] - ent.WorldPos[0],
					DzM:  u.WorldPos[2] - ent.WorldPos[2],
					Role: role,
				})
			}
		}

		covNames := make(map[string]int)
		covCount := 0
		for i := range covers {
			if covers[i].used || covers[i].entry.Team != ent.Team {
				continue
			}
			distKm := math.Hypot(covers[i].xKm-xKm, covers[i].zKm-zKm)
			if distKm <= 1.2 {
				covers[i].used = true
				covCount++
				subs = append(subs, model.SubUnitOffset{
					DxM:  covers[i].entry.WorldPos[0] - ent.WorldPos[0],
					DzM:  covers[i].entry.WorldPos[2] - ent.WorldPos[2],
					Role: "C",
				})
				cn := coverShortName(covers[i].cls)
				covNames[cn]++
			}
		}

		covDesc := formatCoverDesc(covNames)
		num := extractSiteNum(ent.Name)
		lbl := sysName
		if num != "" {
			lbl = fmt.Sprintf("%s #%s", sysName, num)
		}

		bundle.SAMs = append(bundle.SAMs, model.SamSite{
			Key:            ent.Name,
			ID:             ent.Name,
			Label:          lbl,
			System:         sysName,
			Team:           ent.Team,
			IsLong:         rangeKm >= 25.0 || strings.Contains(strings.ToLower(ent.Name), "long_sam_site"),
			RandomRotation: ent.RandomRotation || strings.Contains(strings.ToLower(ent.UnitClass), "dyn_sam_site_wide_arragement"),
			XKm:            xKm,
			ZKm:            zKm,
			ElevM:          ent.WorldPos[1],
			Grid:           grid,
			Keypad:         kp,
			CoverDesc:      covDesc,
			CoverCount:     covCount,
			RangeKm:        rangeKm,
			Subs:           subs,
		})
	}

	// Parse convoys from mission_logic_*.json likely_convoy_links with clean WT grid names
	for _, cl := range logic.LikelyConvoyLinks {
		resTitle := "Supply"
		if cl.Resource == "fuel" {
			resTitle = "Fuel"
		} else if cl.Resource == "ammo" {
			resTitle = "Ammo"
		} else if cl.Resource != "" {
			resTitle = strings.ToUpper(cl.Resource[:1]) + strings.ToLower(cl.Resource[1:])
		}
		fx, fz := cl.From[0]/1000.0, cl.From[2]/1000.0
		tx, tz := cl.To[0]/1000.0, cl.To[2]/1000.0
		fg, _ := CoordsToGrid(cfg.MinKm, cfg.SpanKm, fx, fz)
		tg, _ := CoordsToGrid(cfg.MinKm, cfg.SpanKm, tx, tz)
		bundle.Convoys = append(bundle.Convoys, model.ConvoyLane{
			Name: fmt.Sprintf("%s Convoy (%s → %s)", resTitle, fg, tg),
			Team: cl.Team,
			Points: [][2]float64{
				{fx, fz},
				{tx, tz},
			},
		})
	}

	// Deterministic ordering
	sort.Slice(bundle.SAMs, func(i, j int) bool { return bundle.SAMs[i].Key < bundle.SAMs[j].Key })
	sort.Slice(bundle.Bases, func(i, j int) bool { return bundle.Bases[i].Key < bundle.Bases[j].Key })
	sort.Slice(bundle.AEWs, func(i, j int) bool { return bundle.AEWs[i].Key < bundle.AEWs[j].Key })
	sort.Slice(bundle.Ships, func(i, j int) bool { return bundle.Ships[i].Key < bundle.Ships[j].Key })
	sort.Slice(bundle.Airfields, func(i, j int) bool { return bundle.Airfields[i].ID < bundle.Airfields[j].ID })

	return bundle, nil
}

func (e *Engine) parseShip(cfg MapConfig, ent rawMapEntry) model.ShipUnit {
	cls := ent.UnitClass
	for _, u := range pickEraUnits(ent.UnitsByEra) {
		if u.Name != "" {
			cls = u.Name
			break
		}
	}
	clsL := strings.ToLower(cls)
	nameL := strings.ToLower(ent.Name)

	role := "Frigate"
	rangeKm := 15.0
	switch {
	case strings.Contains(clsL, "aircraftcarrier") || strings.Contains(nameL, "aircraftcarrier"):
		role = "Carrier"
		rangeKm = 10.0
	case strings.Contains(clsL, "destroyer") || strings.Contains(nameL, "destroyer"):
		role = "Destroyer"
		rangeKm = 35.0
	case strings.Contains(clsL, "cruiser") || strings.Contains(nameL, "cruiser"):
		role = "Cruiser"
		rangeKm = 35.0
	case strings.Contains(clsL, "frigate") || strings.Contains(nameL, "frigate") || strings.Contains(clsL, "ashville") || strings.Contains(clsL, "mpk"):
		role = "Frigate"
		rangeKm = 15.0
	}

	dispName := cls
	if spec, ok := e.unitSpecs[cls]; ok && spec.DisplayName != "" {
		dispName = spec.DisplayName
	}
	if num := extractSiteNum(ent.Name); num != "" && !strings.Contains(dispName, "#") {
		dispName = fmt.Sprintf("%s #%s", dispName, num)
	}

	xKm := ent.WorldPos[0] / 1000.0
	zKm := ent.WorldPos[2] / 1000.0
	grid, kp := CoordsToGrid(cfg.MinKm, cfg.SpanKm, xKm, zKm)

	var route [][2]float64
	if ent.Route != nil {
		route = make([][2]float64, 0, len(ent.Route.Points))
		for _, pt := range ent.Route.Points {
			route = append(route, [2]float64{pt.WorldPos[0] / 1000.0, pt.WorldPos[2] / 1000.0})
		}
	}

	return model.ShipUnit{
		Key:     ent.Name,
		Name:    dispName,
		Class:   cls,
		Role:    role,
		Team:    ent.Team,
		XKm:     xKm,
		ZKm:     zKm,
		Grid:    grid,
		Keypad:  kp,
		RangeKm: rangeKm,
		Route:   route,
	}
}

func classifySamSystem(units []rawMapUnit, siteName string) (string, float64) {
	for _, u := range units {
		n := strings.ToLower(u.Name)
		switch {
		case strings.Contains(n, "samp_t"):
			return "SAMP/T", 45.0
		case strings.Contains(n, "5p85se") || strings.Contains(n, "5n63s") || strings.Contains(n, "5n64s"):
			return "S-300", 42.0
		case strings.Contains(n, "type_03") || strings.Contains(n, "chusam"):
			return "Type 03", 40.0
		case strings.Contains(n, "buk_m3"):
			return "Buk-M3", 35.0
		case strings.Contains(n, "buk_m1") || strings.Contains(n, "9a310m1"):
			return "Buk-M1", 28.0
		case strings.Contains(n, "9a310") || strings.Contains(n, "9s18"):
			return "Buk", 25.0
		case strings.Contains(n, "m901") || strings.Contains(n, "mpq_53"):
			return "Patriot", 42.0
		case strings.Contains(n, "s_75"):
			return "S-75", 25.0
		case strings.Contains(n, "m192"):
			return "I-HAWK", 22.0
		}
	}
	if strings.Contains(strings.ToLower(siteName), "long") {
		return "LR-SAM", 38.0
	}
	return "SAM", 35.0
}

func coverShortName(cls string) string {
	n := strings.ToLower(cls)
	switch {
	case strings.Contains(n, "pantsyr") || strings.Contains(n, "pantsir"):
		return "Pantsir-S1"
	case strings.Contains(n, "crotale"):
		return "Crotale NG"
	case strings.Contains(n, "2s6"):
		return "2S6 Tunguska"
	case strings.Contains(n, "flarakrad"):
		return "FlaRakRad"
	case strings.Contains(n, "hq_11"):
		return "HQ-11"
	case strings.Contains(n, "spyder"):
		return "SPYDER AIO"
	case strings.Contains(n, "adats"):
		return "ADATS"
	default:
		if cls == "" {
			return "SHORAD"
		}
		return cls
	}
}

func formatCoverDesc(counts map[string]int) string {
	if len(counts) == 0 {
		return "None"
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, strconv.Itoa(counts[k])+"x "+k)
	}
	return strings.Join(parts, ", ")
}

func aewShortLabel(cls string) string {
	n := strings.ToLower(cls)
	switch {
	case strings.Contains(n, "tps_59"):
		return "TPS-59 AEW"
	case strings.Contains(n, "55j6"):
		return "55Zh6 Nebo AEW"
	default:
		return "AEW Radar"
	}
}

func formatAirfieldLabel(id string) string {
	if strings.HasSuffix(id, "_main") {
		if strings.HasPrefix(id, "t1_") {
			return "T1 Main Airfield"
		}
		return "T2 Main Airfield"
	}
	num := extractSiteNum(id)
	prefix := "Airfield"
	if strings.HasPrefix(id, "t1_") {
		prefix = "T1 Forward AF"
	} else if strings.HasPrefix(id, "t2_") {
		prefix = "T2 Forward AF"
	}
	if num != "" {
		return fmt.Sprintf("%s #%s", prefix, num)
	}
	return id
}

func baseCategoryToKind(cat, nameL string) string {
	switch cat {
	case "assembly_area":
		return "Assembly Area"
	case "fuel_factory":
		return "Fuel Depot"
	case "ammo_factory":
		return "Ammo Depot"
	case "strongpoint":
		return "Strongpoint"
	default:
		if strings.Contains(nameL, "tactical_missile") {
			return "TBM"
		}
		return "Base"
	}
}

func (e *Engine) coastalAsmShortName(cls string) string {
	n := strings.ToLower(cls)
	switch {
	case strings.Contains(n, "3k60_bal"):
		return "3K60 Bal"
	case strings.Contains(n, "4k51_rubezh"):
		return "4K51 Rubezh"
	case strings.Contains(n, "hcds_harpoon"):
		return "HCDS Harpoon"
	default:
		if spec, ok := e.unitSpecs[cls]; ok && spec.DisplayName != "" {
			return spec.DisplayName
		}
		if cls == "" {
			return "ASM"
		}
		return cls
	}
}

func summarizeAA(units []rawMapUnit) string {
	counts := make(map[string]int)
	for _, u := range units {
		if strings.ToLower(u.Role) == "spaa" || strings.ToLower(u.SlotType) == "air_def" {
			counts[coverShortName(u.Name)]++
		}
	}
	if len(counts) == 0 {
		return "None"
	}
	return formatCoverDesc(counts)
}

func defaultSpAARangeKm(cls string) float64 {
	n := strings.ToLower(cls)
	switch {
	case strings.Contains(n, "hq_11") || strings.Contains(n, "spyder"):
		return 30
	case strings.Contains(n, "pantsyr") || strings.Contains(n, "pantsir"):
		return 23
	case strings.Contains(n, "crotale") || strings.Contains(n, "ito"):
		return 15
	case strings.Contains(n, "2s6") || strings.Contains(n, "flarakrad") || strings.Contains(n, "adats"):
		return 12
	default:
		return 10
	}
}

func extractSpAAOffsets(origin [3]float64, units []rawMapUnit) []model.SubUnitOffset {
	if len(units) == 0 {
		return nil
	}
	out := make([]model.SubUnitOffset, 0, len(units))
	for _, u := range units {
		if strings.ToLower(u.Role) != "spaa" && strings.ToLower(u.SlotType) != "air_def" {
			continue
		}
		rngKm := defaultSpAARangeKm(u.Name)
		if u.ThreatRange != nil && *u.ThreatRange > 0 {
			rngKm = math.Round(*u.ThreatRange/100.0) / 10.0
		}
		out = append(out, model.SubUnitOffset{
			DxM:     u.WorldPos[0] - origin[0],
			DzM:     u.WorldPos[2] - origin[2],
			Role:    "A",
			Name:    coverShortName(u.Name),
			RangeKm: rngKm,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RangeKm != out[j].RangeKm {
			return out[i].RangeKm > out[j].RangeKm
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].DxM != out[j].DxM {
			return out[i].DxM < out[j].DxM
		}
		return out[i].DzM < out[j].DzM
	})
	return out
}
