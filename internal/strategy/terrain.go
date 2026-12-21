package strategy

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/wttac/wt-tac/internal/model"
	"golang.org/x/image/webp"
)

const (
	terrainGridSize = 512
	losRaySteps     = 36
	losClearanceM   = 6.0
)

// TerrainGrid stores a 512x512 float32 elevation grid (row 0 = North maxZ, row 511 = South minZ).
type TerrainGrid struct {
	MapID  string
	MinKm  float64
	SpanKm float64
	WaterM float64
	Size   int
	Elev   []float32 // Size * Size
}

type rawHeightMeta struct {
	HeightEncoding struct {
		Format string  `json:"format"`
		MinM   float64 `json:"min_m"`
		StepM  float64 `json:"step_m"`
		Width  int     `json:"width"`
		Height int     `json:"height"`
	} `json:"height_encoding"`
}

func loadTerrainGrid(assetsDir string, cfg MapConfig) (*TerrainGrid, error) {
	metaBytes, err := os.ReadFile(filepath.Join(assetsDir, cfg.HeightMeta))
	if err != nil {
		return nil, fmt.Errorf("read meta %s: %w", cfg.HeightMeta, err)
	}
	var meta rawHeightMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, fmt.Errorf("parse meta %s: %w", cfg.HeightMeta, err)
	}
	minM := meta.HeightEncoding.MinM
	stepM := meta.HeightEncoding.StepM
	if stepM <= 0 {
		stepM = 0.25
	}

	f, err := os.Open(filepath.Join(assetsDir, cfg.HeightWebP))
	if err != nil {
		return nil, fmt.Errorf("open webp %s: %w", cfg.HeightWebP, err)
	}
	defer f.Close()

	img, err := webp.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode webp %s: %w", cfg.HeightWebP, err)
	}

	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w < terrainGridSize || h < terrainGridSize {
		return nil, fmt.Errorf("heightmap %s too small: %dx%d", cfg.ID, w, h)
	}

	grid := &TerrainGrid{
		MapID:  cfg.ID,
		MinKm:  cfg.MinKm,
		SpanKm: cfg.SpanKm,
		WaterM: cfg.WaterM,
		Size:   terrainGridSize,
		Elev:   make([]float32, terrainGridSize*terrainGridSize),
	}

	bx := w / terrainGridSize
	by := h / terrainGridSize

	switch src := img.(type) {
	case *image.NRGBA:
		stride := src.Stride
		pix := src.Pix
		for gy := 0; gy < terrainGridSize; gy++ {
			sy0 := gy * by
			for gx := 0; gx < terrainGridSize; gx++ {
				sx0 := gx * bx
				maxH := -1e9
				for dy := 0; dy < by; dy++ {
					rowOff := (bounds.Min.Y+sy0+dy-src.Rect.Min.Y)*stride + (bounds.Min.X+sx0-src.Rect.Min.X)*4
					for dx := 0; dx < bx; dx++ {
						off := rowOff + dx*4
						r := int(pix[off])
						g := int(pix[off+1])
						val := minM + float64(r*256+g)*stepM
						if val > maxH {
							maxH = val
						}
					}
				}
				grid.Elev[gy*terrainGridSize+gx] = float32(maxH)
			}
		}
	case *image.RGBA:
		stride := src.Stride
		pix := src.Pix
		for gy := 0; gy < terrainGridSize; gy++ {
			sy0 := gy * by
			for gx := 0; gx < terrainGridSize; gx++ {
				sx0 := gx * bx
				maxH := -1e9
				for dy := 0; dy < by; dy++ {
					rowOff := (bounds.Min.Y+sy0+dy-src.Rect.Min.Y)*stride + (bounds.Min.X+sx0-src.Rect.Min.X)*4
					for dx := 0; dx < bx; dx++ {
						off := rowOff + dx*4
						r := int(pix[off])
						g := int(pix[off+1])
						val := minM + float64(r*256+g)*stepM
						if val > maxH {
							maxH = val
						}
					}
				}
				grid.Elev[gy*terrainGridSize+gx] = float32(maxH)
			}
		}
	default:
		for gy := 0; gy < terrainGridSize; gy++ {
			sy0 := gy * by
			for gx := 0; gx < terrainGridSize; gx++ {
				sx0 := gx * bx
				maxH := -1e9
				for dy := 0; dy < by; dy++ {
					for dx := 0; dx < bx; dx++ {
						r16, g16, _, _ := img.At(bounds.Min.X+sx0+dx, bounds.Min.Y+sy0+dy).RGBA()
						r := int(r16 >> 8)
						g := int(g16 >> 8)
						val := minM + float64(r*256+g)*stepM
						if val > maxH {
							maxH = val
						}
					}
				}
				grid.Elev[gy*terrainGridSize+gx] = float32(maxH)
			}
		}
	}

	return grid, nil
}

// GetElevationAt performs bilinear interpolation on the 512x512 terrain grid (returns meters).
func (tg *TerrainGrid) GetElevationAt(xKm, zKm float64) float64 {
	if tg == nil || len(tg.Elev) == 0 {
		return 0
	}
	maxKm := tg.MinKm + tg.SpanKm
	nx := (xKm - tg.MinKm) / tg.SpanKm
	nz := (maxKm - zKm) / tg.SpanKm // row 0 = North (+Z)

	n := float64(tg.Size)
	gx := nx*n - 0.5
	gy := nz*n - 0.5
	if gx < 0 {
		gx = 0
	} else if gx > n-1 {
		gx = n - 1
	}
	if gy < 0 {
		gy = 0
	} else if gy > n-1 {
		gy = n - 1
	}

	x0 := int(gx)
	y0 := int(gy)
	x1 := x0 + 1
	if x1 >= tg.Size {
		x1 = tg.Size - 1
	}
	y1 := y0 + 1
	if y1 >= tg.Size {
		y1 = tg.Size - 1
	}
	fx := gx - float64(x0)
	fy := gy - float64(y0)

	s := tg.Size
	e00 := float64(tg.Elev[y0*s+x0])
	e10 := float64(tg.Elev[y0*s+x1])
	e01 := float64(tg.Elev[y1*s+x0])
	e11 := float64(tg.Elev[y1*s+x1])

	top := e00*(1-fx) + e10*fx
	bot := e01*(1-fx) + e11*fx
	return top*(1-fy) + bot*fy
}

// HasLOS checks line-of-sight between two 3D points (km, km, meters MSL) using 36-step terrain raycast.
func (tg *TerrainGrid) HasLOS(x1, z1, h1M, x2, z2, h2M float64) bool {
	if tg == nil {
		return true
	}
	dx := x2 - x1
	dz := z2 - z1
	dh := h2M - h1M
	inv := 1.0 / float64(losRaySteps)
	for i := 1; i < losRaySteps; i++ {
		t := float64(i) * inv
		ix := x1 + dx*t
		iz := z1 + dz*t
		rayH := h1M + dh*t
		if tg.GetElevationAt(ix, iz) > rayH+losClearanceM {
			return false
		}
	}
	return true
}

// GetElevation returns bilinear-interpolated terrain height (m) using the default Engine.
func GetElevation(mapID string, xKm, zKm float64) float64 {
	eng, err := Default()
	if err != nil {
		return 0
	}
	return eng.GetElevation(mapID, xKm, zKm)
}

// GetElevation returns bilinear-interpolated terrain height in meters at (xKm, zKm).
func (e *Engine) GetElevation(mapID string, xKm, zKm float64) float64 {
	e.mu.RLock()
	tg := e.terrains[normalizeMapID(mapID)]
	e.mu.RUnlock()
	if tg == nil {
		return 0
	}
	return tg.GetElevationAt(xKm, zKm)
}

// HasLOS checks terrain-masked line of sight using the default Engine.
func HasLOS(mapID string, x1, z1, h1M, x2, z2, h2M float64) bool {
	eng, err := Default()
	if err != nil {
		return true
	}
	return eng.HasLOS(mapID, x1, z1, h1M, x2, z2, h2M)
}

// HasLOS checks terrain-masked line of sight between (x1,z1,h1M) and (x2,z2,h2M).
func (e *Engine) HasLOS(mapID string, x1, z1, h1M, x2, z2, h2M float64) bool {
	e.mu.RLock()
	tg := e.terrains[normalizeMapID(mapID)]
	e.mu.RUnlock()
	return tg.HasLOS(x1, z1, h1M, x2, z2, h2M)
}

type threatEmitter struct {
	name    string
	catBit  byte // 1=LR-SAM, 2=SHORAD, 4=Ship
	xKm     float64
	zKm     float64
	hM      float64
	rangeKm float64
	rangeSq float64
}

func buildKilledSet(killedIDs []string) map[string]bool {
	if len(killedIDs) == 0 {
		return nil
	}
	m := make(map[string]bool, len(killedIDs))
	for _, id := range killedIDs {
		s := strings.TrimSpace(id)
		if s != "" {
			m[s] = true
		}
	}
	return m
}

func (e *Engine) collectThreatEmitters(bundle *model.NEMapBundle, tg *TerrainGrid, enemyTeam int, killed map[string]bool) []threatEmitter {
	emitters := make([]threatEmitter, 0, 48)
	for _, sam := range bundle.SAMs {
		if sam.Team != enemyTeam {
			continue
		}
		if killed[sam.Key] || killed[sam.ID] {
			continue
		}
		samElev := sam.ElevM
		if tg != nil {
			if te := tg.GetElevationAt(sam.XKm, sam.ZKm); te > samElev {
				samElev = te
			}
		}
		rng := sam.RangeKm
		if rng <= 0 {
			rng = 40.0
		}
		emitters = append(emitters, threatEmitter{
			name:    sam.Label,
			catBit:  1,
			xKm:     sam.XKm,
			zKm:     sam.ZKm,
			hM:      samElev + 8.0,
			rangeKm: rng,
			rangeSq: rng * rng,
		})
		for _, sub := range sam.Subs {
			if sub.Role != "C" {
				continue
			}
			sx := sam.XKm + sub.DxM/1000.0
			sz := sam.ZKm + sub.DzM/1000.0
			se := samElev
			if tg != nil {
				se = tg.GetElevationAt(sx, sz)
			}
			emitters = append(emitters, threatEmitter{
				name:    sam.Label + " SHORAD",
				catBit:  2,
				xKm:     sx,
				zKm:     sz,
				hM:      se + 5.0,
				rangeKm: 12.0,
				rangeSq: 144.0,
			})
		}
	}

	for _, ship := range bundle.Ships {
		if ship.Team != enemyTeam {
			continue
		}
		if killed[ship.Key] {
			continue
		}
		if ship.Role != "Destroyer" && ship.Role != "Cruiser" {
			continue
		}
		rng := ship.RangeKm
		if rng <= 0 {
			rng = 35.0
		}
		emitters = append(emitters, threatEmitter{
			name:    ship.Name,
			catBit:  4,
			xKm:     ship.XKm,
			zKm:     ship.ZKm,
			hM:      bundle.WaterM + 20.0,
			rangeKm: rng,
			rangeSq: rng * rng,
		})
	}
	return emitters
}

// ComputeThreatLOS computes terrain-masked SAM & Ship LOS grid using the default Engine.
func ComputeThreatLOS(mapID string, mirror bool, enemyTeam int, altM float64, killedIDs []string, gridSize int) *model.LOSGridResponse {
	eng, err := Default()
	if err != nil {
		return &model.LOSGridResponse{MapID: mapID, Mirror: mirror, EnemyTeam: enemyTeam, AltM: altM, GridSize: gridSize}
	}
	return eng.ComputeThreatLOS(mapID, mirror, enemyTeam, altM, killedIDs, gridSize)
}

// ComputeThreatLOS evaluates terrain-masked threat coverage across a gridSize x gridSize map grid.
// Cell values: 0=clear, 1=LR-SAM LOS, 2=SHORAD(12km) LOS, 3=Ship LOS, 4=Multi-overlap.
func (e *Engine) ComputeThreatLOS(mapID string, mirror bool, enemyTeam int, altM float64, killedIDs []string, gridSize int) *model.LOSGridResponse {
	if gridSize <= 0 {
		gridSize = 128
	}
	mid := normalizeMapID(mapID)
	bundle, err := e.GetMapBundle(mid, mirror)
	if err != nil {
		return &model.LOSGridResponse{MapID: mapID, Mirror: mirror, EnemyTeam: enemyTeam, AltM: altM, GridSize: gridSize}
	}
	e.mu.RLock()
	tg := e.terrains[mid]
	e.mu.RUnlock()

	killed := buildKilledSet(killedIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	cells := make([]byte, gridSize*gridSize)
	masks := make([]byte, gridSize*gridSize)
	minKm := bundle.MinKm
	spanKm := bundle.SpanKm
	maxKm := minKm + spanKm
	cellStep := spanKm / float64(gridSize)

	// Precompute target evaluation altitude per cell so inner emitter loops avoid extra bilinear work.
	cellElev := make([]float64, gridSize*gridSize)
	for r := 0; r < gridSize; r++ {
		z := maxKm - (float64(r)+0.5)*cellStep
		for c := 0; c < gridSize; c++ {
			x := minKm + (float64(c)+0.5)*cellStep
			terr := 0.0
			if tg != nil {
				terr = tg.GetElevationAt(x, z)
			}
			cellElev[r*gridSize+c] = math.Max(altM, terr+30.0)
		}
	}

	for _, em := range emitters {
		rMin := int(math.Floor((maxKm - (em.zKm + em.rangeKm)) / cellStep))
		rMax := int(math.Ceil((maxKm - (em.zKm - em.rangeKm)) / cellStep))
		cMin := int(math.Floor(((em.xKm - em.rangeKm) - minKm) / cellStep))
		cMax := int(math.Ceil(((em.xKm + em.rangeKm) - minKm) / cellStep))
		if rMin < 0 {
			rMin = 0
		}
		if rMax >= gridSize {
			rMax = gridSize - 1
		}
		if cMin < 0 {
			cMin = 0
		}
		if cMax >= gridSize {
			cMax = gridSize - 1
		}

		for r := rMin; r <= rMax; r++ {
			z := maxKm - (float64(r)+0.5)*cellStep
			dz := z - em.zKm
			dzSq := dz * dz
			rowOff := r * gridSize
			for c := cMin; c <= cMax; c++ {
				idx := rowOff + c
				if masks[idx]&em.catBit != 0 {
					continue
				}
				x := minKm + (float64(c)+0.5)*cellStep
				dx := x - em.xKm
				if dx*dx+dzSq > em.rangeSq {
					continue
				}
				if tg.HasLOS(em.xKm, em.zKm, em.hM, x, z, cellElev[idx]) {
					masks[idx] |= em.catBit
				}
			}
		}
	}

	for i, m := range masks {
		switch m {
		case 0:
			cells[i] = 0
		case 1:
			cells[i] = 1
		case 2:
			cells[i] = 2
		case 4:
			cells[i] = 3
		default:
			cells[i] = 4
		}
	}

	return &model.LOSGridResponse{
		MapID:     bundle.MapID,
		Mirror:    mirror,
		EnemyTeam: enemyTeam,
		AltM:      altM,
		GridSize:  gridSize,
		Cells:     cells,
	}
}

// AuditRoute evaluates route threat exposure using the default Engine.
func AuditRoute(mapID string, mirror bool, enemyTeam int, cruiseAltM float64, pts [][2]float64, killedIDs []string) model.RouteAudit {
	eng, err := Default()
	if err != nil {
		return model.RouteAudit{}
	}
	return eng.AuditRoute(mapID, mirror, enemyTeam, cruiseAltM, pts, killedIDs)
}

// AuditRoute samples a polyline route and evaluates SHORAD crossings, LR-SAM/Ship LOS, and terrain masking.
func (e *Engine) AuditRoute(mapID string, mirror bool, enemyTeam int, cruiseAltM float64, pts [][2]float64, killedIDs []string) model.RouteAudit {
	audit := model.RouteAudit{
		MinSamClearKm: 999.0,
	}
	if len(pts) == 0 {
		return audit
	}
	mid := normalizeMapID(mapID)
	bundle, err := e.GetMapBundle(mid, mirror)
	if err != nil {
		return audit
	}
	e.mu.RLock()
	tg := e.terrains[mid]
	e.mu.RUnlock()

	killed := buildKilledSet(killedIDs)
	emitters := e.collectThreatEmitters(bundle, tg, enemyTeam, killed)

	// Resample polyline at <= 1.5 km steps
	samples := make([][2]float64, 0, len(pts)*8)
	samples = append(samples, pts[0])
	for i := 1; i < len(pts); i++ {
		x0, z0 := pts[i-1][0], pts[i-1][1]
		x1, z1 := pts[i][0], pts[i][1]
		seg := math.Hypot(x1-x0, z1-z0)
		steps := int(math.Ceil(seg / 1.5))
		if steps < 1 {
			steps = 1
		}
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			samples = append(samples, [2]float64{x0 + (x1-x0)*t, z0 + (z1-z0)*t})
		}
	}

	inRangeChecks := 0
	maskedChecks := 0
	inShoradPrev := false

	for _, p := range samples {
		terr := 0.0
		if tg != nil {
			terr = tg.GetElevationAt(p[0], p[1])
		}
		alt := math.Max(cruiseAltM, terr+30.0)

		shoradHere := false
		lrHere := false
		shipHere := false

		for _, em := range emitters {
			d := math.Hypot(p[0]-em.xKm, p[1]-em.zKm)
			if d < audit.MinSamClearKm {
				audit.MinSamClearKm = d
				audit.ClosestThreat = em.name
			}
			if d > em.rangeKm {
				continue
			}
			inRangeChecks++
			if tg.HasLOS(em.xKm, em.zKm, em.hM, p[0], p[1], alt) {
				switch em.catBit {
				case 2:
					shoradHere = true
				case 1:
					lrHere = true
				case 4:
					shipHere = true
				}
			} else {
				maskedChecks++
			}
		}

		if shoradHere {
			if !inShoradPrev {
				audit.ShoradCrossings++
			}
		}
		inShoradPrev = shoradHere
		if lrHere {
			audit.LRSamLosSteps++
		}
		if shipHere {
			audit.ShipLosSteps++
		}
	}

	if inRangeChecks > 0 {
		audit.TerrainMaskedPct = math.Round((float64(maskedChecks)/float64(inRangeChecks))*1000.0) / 10.0
	} else {
		audit.TerrainMaskedPct = 100.0
	}
	audit.MinSamClearKm = math.Round(audit.MinSamClearKm*10.0) / 10.0

	if audit.ShoradCrossings > 0 {
		audit.Warnings = append(audit.Warnings, fmt.Sprintf("Route crosses %d SHORAD (12 km) zone(s); maintain terrain masking or notch", audit.ShoradCrossings))
	}
	if audit.LRSamLosSteps > 8 {
		audit.Warnings = append(audit.Warnings, fmt.Sprintf("Exposed to LR-SAM LOS for %d steps (~%.1f km); drop altitude or use ridge cover", audit.LRSamLosSteps, float64(audit.LRSamLosSteps)*1.5))
	}
	if audit.ShipLosSteps > 6 {
		audit.Warnings = append(audit.Warnings, fmt.Sprintf("Exposed to Destroyer SM-6/HHQ-9 LOS for %d steps", audit.ShipLosSteps))
	}
	return audit
}
