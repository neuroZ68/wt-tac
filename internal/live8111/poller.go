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

	mu           sync.RWMutex
	latest       model.LiveState
	capturedKeys map[string]bool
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
// /state, and /indicators. Errors are swallowed silently so offline polling
// produces zero stderr noise.
func (p *Poller) PollOnce(ctx context.Context) model.LiveState {
	nowMs := time.Now().UnixMilli()
	var mapInfo wtMapInfo
	if err := p.getJSON(ctx, "/map_info.json", &mapInfo); err != nil {
		st := model.LiveState{
			Connected: false,
			InMatch:   false,
			UpdatedAt: nowMs,
		}
		p.setLatest(st)
		return st
	}

	st := model.LiveState{
		Connected: true,
		InMatch:   mapInfo.Valid && len(mapInfo.MapMin) >= 2 && len(mapInfo.MapMax) >= 2,
		UpdatedAt: nowMs,
	}
	if !st.InMatch {
		p.setLatest(st)
		return st
	}

	minX, minZ := mapInfo.MapMin[0], mapInfo.MapMin[1]
	maxX, maxZ := mapInfo.MapMax[0], mapInfo.MapMax[1]
	spanX := maxX - minX
	spanZ := maxZ - minZ

	st.MapMinKm = round3(minX / 1000.0)
	st.MapMaxKm = round3(maxX / 1000.0)
	st.MapSpanKm = round3(spanX / 1000.0)
	st.DetectedID = detectMapID(minX, maxX, minZ, maxZ)

	var (
		wg       sync.WaitGroup
		rawObjs  []wtMapObj
		stateMap map[string]any
		indMap   map[string]any
	)

	wg.Add(3)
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
	wg.Wait()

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
			xKm := round3((minX + nx*spanX) / 1000.0)
			// WT normalized Y runs 0 (top/North/+Z) to 1 (bottom/South/-Z).
			zKm := round3((maxZ - ny*spanZ) / 1000.0)

			var hdg float64
			if ro.Dx != 0 || ro.Dy != 0 {
				hdg = round1(math.Mod(math.Atan2(ro.Dx, -ro.Dy)*180.0/math.Pi+360.0, 360.0))
			}

			side := ClassifyLiveSide(ro.Color, ro.Icon)
			cat := ClassifyLiveCategory(ro.Type, ro.Icon)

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

			if side == "player" {
				st.PlayerXKm = xKm
				st.PlayerZKm = zKm
				if st.HeadingDeg == 0 && hdg != 0 {
					st.HeadingDeg = hdg
				}
			} else if side == "enemy" {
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

		// Exact NE Bundle + Mirror + Team Auto-Fingerprinting
		if p.Matcher != nil {
			det := p.Matcher.MatchLive(st.MapMinKm, st.MapMaxKm, st.MapSpanKm, objs)
			st.DetectedID = det.MapID
			st.DetectedMirror = det.Mirror
			st.DetectedMyTeam = det.MyTeam
			st.DetectedMapName = det.MapName
			st.DetectedMode = det.Mode
		}
	}

	st.MatchSignature = fmt.Sprintf("%s:%v:t%d:%.1f:%.1f", st.DetectedID, st.DetectedMirror, st.DetectedMyTeam, st.MapMinKm, st.MapSpanKm)
	if p.MapCacheDir != "" {
		captureKey := st.DetectedID
		if captureKey == "live_wt" {
			captureKey = ""
		}
		p.maybeCaptureMapImage(captureKey, minX, minZ, maxX, maxZ)
	}

	p.setLatest(st)
	return st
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

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
