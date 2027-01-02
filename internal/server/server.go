package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wttac/wt-tac/internal/decoder"
	"github.com/wttac/wt-tac/internal/desktop"
	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/mcp"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/version"
	"github.com/wttac/wt-tac/web"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// NewHandler constructs the full HTTP mux for WT-TAC REST APIs, WebSocket hub,
// static 4K /nt-map/ assets, Streamable HTTP /mcp, and embedded React SPA.
func NewHandler(ctx *mcp.AppContext, mcpSrv *mcp.Server) http.Handler {
	mux := http.NewServeMux()

	// Health
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		list, _ := ctx.GetReplays()
		mapCount := 0
		dataVersion := ""
		if ctx.Strategy != nil {
			mapCount = len(ctx.Strategy.ListMaps())
			dataVersion = ctx.Strategy.DataVersion()
		}
		resp := map[string]any{
			"ok":            true,
			"service":       "wt-tac",
			"version":       version.CleanVersion(),
			"desktopEngine": desktop.NativeEngine(),
			"launchMode":    ctx.DesktopMode,
			"replays":       len(list),
			"maps":          mapCount,
		}
		if dataVersion != "" {
			resp["dataVersion"] = dataVersion
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// UI State & Dispatch
	mux.HandleFunc("/api/ui/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ctx.Store.Snapshot())
	})
	mux.HandleFunc("/api/ui/dispatch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		snap, err := ctx.Store.DispatchMap(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// If the user explicitly flipped Mirror or BLU/RED during an active Nuclear Escalation battle,
		// lock the backend Poller to their chosen side so SPI, SAM liveness, SAM rotation-lock, and
		// LiveAutoSync all stay locked on the right side for the rest of the match.
		if act, _ := body["action"].(string); act == "setMap" && ctx.Live != nil {
			if userOvr, _ := body["userOverride"].(bool); userOvr {
				if liveSnap, ok := ctx.Live.SetManualMatchOverride(snap.MapID, snap.Mirror, snap.MyTeam); ok {
					ctx.Store.Broadcast("live_update", liveSnap)
				}
			}
		}
		writeJSON(w, http.StatusOK, snap)
	})

	// WebSocket
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ctx.Store.AddWSClient(conn)
	})

	// Streamable HTTP MCP + Legacy HTTP+SSE MCP (for iPad & older MCP clients)
	mux.HandleFunc("/mcp", mcpSrv.HandleHTTP)
	mux.HandleFunc("/sse", mcpSrv.HandleSSE)
	mux.HandleFunc("/messages", mcpSrv.HandleSSEMessage)

	// LAN / iPad Network Discovery & One-Click Private LAN Firewall
	mux.HandleFunc("/api/network", func(w http.ResponseWriter, r *http.Request) {
		info := DiscoverLAN(ctx.BindHost, ctx.DefaultPort, strings.TrimSpace(ctx.AuthToken) != "")
		writeJSON(w, http.StatusOK, info)
	})
	mux.HandleFunc("/api/network/firewall", func(w http.ResponseWriter, r *http.Request) {
		info := DiscoverLAN(ctx.BindHost, ctx.DefaultPort, strings.TrimSpace(ctx.AuthToken) != "")
		writeJSON(w, http.StatusOK, map[string]any{
			"firewallStatus":        info.FirewallStatus,
			"firewallCanAutoEnable": info.FirewallCanAutoEnable,
			"firewallCommand":       info.FirewallCommand,
		})
	})
	mux.HandleFunc("/api/network/firewall/enable", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		st, err := EnableLANFirewall(ctx.DefaultPort)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":             false,
				"firewallStatus": st,
				"error":          err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"firewallStatus": st,
		})
	})

	// System Actions (open web page version in default browser)
	mux.HandleFunc("/api/system/open-browser", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if ctx.OpenBrowserFn != nil {
			ctx.OpenBrowserFn()
		} else {
			desktop.OpenExternalBrowser("http://127.0.0.1:" + strconv.Itoa(ctx.DefaultPort))
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// Auto-Updater (GitHub Releases + SHA-256 verification)
	mux.HandleFunc("/api/update/status", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Updater == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"currentVersion": version.CleanVersion(),
				"state":          "idle",
				"canAutoInstall": false,
			})
			return
		}
		writeJSON(w, http.StatusOK, ctx.Updater.Snapshot())
	})
	mux.HandleFunc("/api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if ctx.Updater == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "updater not configured"})
			return
		}
		st, err := ctx.Updater.CheckNow(r.Context())
		if err != nil {
			writeJSON(w, http.StatusOK, st)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/api/update/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if ctx.Updater == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "updater not configured"})
			return
		}
		cur := ctx.Updater.Snapshot()
		if !cur.UpdateAvailable {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no update available"})
			return
		}
		if !cur.CanAutoInstall {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "auto-install unavailable for this package format", "releaseUrl": cur.ReleaseURL})
			return
		}
		go func() {
			_ = ctx.Updater.ApplyUpdate(context.Background())
		}()
		writeJSON(w, http.StatusAccepted, ctx.Updater.Snapshot())
	})

	// Zero-Key Live Tactical Briefing (iPad quick sitrep & Apple Shortcuts / Siri)
	mux.HandleFunc("/api/live/briefing", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, BuildLiveBriefing(ctx))
	})

	// In-App AI Co-Pilot Configuration & Live MCP Tool-Calling Chat
	mux.HandleFunc("/api/ai/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			cfg, src := loadAIConfig(ctx)
			writeJSON(w, http.StatusOK, maskAIConfig(cfg, src))
		case http.MethodPost:
			var upd aiConfigUpdate
			if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&upd); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			pub, err := saveAIConfig(ctx, upd)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, pub)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/ai/chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req aiChatRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := runAIChat(r.Context(), ctx, mcpSrv, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	// Replays
	mux.HandleFunc("/api/replays", func(w http.ResponseWriter, r *http.Request) {
		list, err := ctx.GetReplays()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("/api/replays/scan", func(w http.ResponseWriter, r *http.Request) {
		list, err := ctx.ScanReplays()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("/api/replays/decode", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID          string `json:"id"`
			Path        string `json:"path"`
			FocusPlayer string `json:"focusPlayer"`
			Force       bool   `json:"force"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		q := body.ID
		if q == "" {
			q = body.Path
		}
		m, err := ctx.LoadOrDecodeReplay(q, body.FocusPlayer, body.Force)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, m)
	})

	mux.HandleFunc("/api/replays/pending", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, ctx.ListPendingAI())
	})

	mux.HandleFunc("/api/replays/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/replays/")
		rest = strings.Trim(rest, "/")
		if rest == "" {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(rest, "/ai-packet") {
			id := strings.TrimSuffix(rest, "/ai-packet")
			pkt, err := ctx.BuildReplayBriefingPacket(id, r.URL.Query().Get("focusPlayer"), r.URL.Query().Get("prompt"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, pkt)
			return
		}
		if strings.HasSuffix(rest, "/request-ai") && r.Method == http.MethodPost {
			id := strings.TrimSuffix(rest, "/request-ai")
			var body struct {
				UserPrompt string `json:"userPrompt"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body)
			meta, err := ctx.ResolveReplay(id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			pending := ctx.QueueReplayForAI(*meta, "user_requested", body.UserPrompt)
			prompt := "Analyze my War Thunder replay `" + meta.ID + "` (" + meta.MapLabel + ") using the wt-tac MCP server: call `replay_get_summary(id='" + meta.ID + "', includePacket=true)`, review my sorties/kills/deaths/enemy MVPs, and publish a rich tactical debrief + timeline annotations + replay map layers via `replay_publish_analysis`."
			if strings.TrimSpace(body.UserPrompt) != "" {
				prompt += " Focus on: " + strings.TrimSpace(body.UserPrompt)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"pending":   pending,
				"mcpPrompt": prompt,
			})
			return
		}
		if strings.HasSuffix(rest, "/ai-analysis") && r.Method == http.MethodPost {
			id := strings.TrimSuffix(rest, "/ai-analysis")
			var analysis model.ReplayAIAnalysis
			if err := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(&analysis); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if analysis.ReplayID == "" {
				analysis.ReplayID = id
			}
			m, err := ctx.PublishReplayAIAnalysis(&analysis, true)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":         true,
				"replayId":   m.Meta.ID,
				"aiAnalysis": m.AIAnalysis,
			})
			return
		}
		if strings.HasSuffix(rest, "/decode") && r.Method == http.MethodPost {
			id := strings.TrimSuffix(rest, "/decode")
			m, err := ctx.LoadOrDecodeReplay(id, r.URL.Query().Get("focusPlayer"), r.URL.Query().Get("force") == "true")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, m)
			return
		}
		m, err := ctx.LoadOrDecodeReplay(rest, r.URL.Query().Get("focusPlayer"), false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, m)
	})

	// Captured War Thunder /map.img assets for Air RB / Ground replays
	mux.HandleFunc("/api/maps/captured/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/maps/captured/")
		name = filepath.Base(strings.Trim(name, "/"))
		if name == "" || name == "." || ctx.CacheDir == "" {
			http.NotFound(w, r)
			return
		}
		mapsDir := filepath.Join(ctx.CacheDir, "maps")
		if strings.HasSuffix(strings.ToLower(name), ".png") {
			fp := filepath.Join(mapsDir, name)
			if _, err := os.Stat(fp); err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFile(w, r, fp)
			return
		}
		fp := filepath.Join(mapsDir, name+".json")
		if _, err := os.Stat(fp); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"available": false, "mapId": name})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		http.ServeFile(w, r, fp)
	})

	// Multi-match Trends
	mux.HandleFunc("/api/trends", func(w http.ResponseWriter, r *http.Request) {
		mode := strings.ToLower(r.URL.Query().Get("mode"))
		limit := 12
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 40 {
				limit = n
			}
		}
		list, err := ctx.GetReplays()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		decoded := make([]*model.DecodedMatch, 0, limit)
		for _, meta := range list {
			if mode != "" && mode != "all" && string(meta.GameType) != mode {
				continue
			}
			if meta.FileSizeMB < 1.5 {
				continue
			}
			m, err := ctx.LoadOrDecodeReplay(meta.ID, "", false)
			if err != nil {
				continue
			}
			decoded = append(decoded, m)
			if len(decoded) >= limit {
				break
			}
		}
		writeJSON(w, http.StatusOK, decoder.ComputeTrends(decoded))
	})

	// Nuclear Escalation Maps & Unit Specs & Terrain-Masked LOS
	mux.HandleFunc("/api/ne/maps", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if ctx.Strategy == nil {
			http.Error(w, "strategy engine not loaded", http.StatusServiceUnavailable)
			return
		}
		mapID := r.URL.Query().Get("mapId")
		mirror := r.URL.Query().Get("mirror") == "true"
		if mapID != "" {
			b, err := ctx.Strategy.GetMapBundle(mapID, mirror)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, b)
			return
		}
		var bundles []*model.NEMapBundle
		for _, cfg := range ctx.Strategy.ListMaps() {
			if b, err := ctx.Strategy.GetMapBundle(cfg.ID, mirror); err == nil {
				bundles = append(bundles, b)
			}
		}
		writeJSON(w, http.StatusOK, bundles)
	})

	mux.HandleFunc("/api/ne/specs", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Strategy == nil {
			writeJSON(w, http.StatusOK, map[string]any{})
			return
		}
		writeJSON(w, http.StatusOK, ctx.Strategy.ListUnitSpecs())
	})

	// BR 9.7+ Aircraft Catalog & Tactical Playbooks
	mux.HandleFunc("/api/aircraft", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Strategy == nil {
			writeJSON(w, http.StatusOK, []model.AircraftProfile{})
			return
		}
		q := r.URL.Query()
		minBr := 0.0
		maxBr := 0.0
		if v, err := strconv.ParseFloat(q.Get("minBr"), 64); err == nil {
			minBr = v
		}
		if v, err := strconv.ParseFloat(q.Get("maxBr"), 64); err == nil {
			maxBr = v
		}
		list := ctx.Strategy.ListAircraft(q.Get("q"), q.Get("nation"), q.Get("role"), q.Get("cap"), minBr, maxBr)
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("/api/aircraft/playbook", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Strategy == nil {
			http.Error(w, "strategy engine not loaded", http.StatusServiceUnavailable)
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			http.Error(w, "id query parameter is required", http.StatusBadRequest)
			return
		}
		pb, err := ctx.Strategy.BuildAircraftPlaybook(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, pb)
	})

	mux.HandleFunc("/api/ne/los", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Strategy == nil {
			http.Error(w, "strategy engine not loaded", http.StatusServiceUnavailable)
			return
		}
		q := r.URL.Query()
		mapID := q.Get("mapId")
		if mapID == "" {
			mapID = "city"
		}
		mirror := q.Get("mirror") == "true"
		myTeam := 2
		if q.Get("myTeam") == "1" {
			myTeam = 1
		}
		enemyTeam := 1
		if myTeam == 1 {
			enemyTeam = 2
		}
		altM := 1500.0
		if v, err := strconv.ParseFloat(q.Get("altM"), 64); err == nil && v >= 10 {
			altM = v
		}
		var killed []string
		if rawK := strings.TrimSpace(q.Get("killedIds")); rawK != "" {
			for _, part := range strings.Split(rawK, ",") {
				if p := strings.TrimSpace(part); p != "" {
					killed = append(killed, p)
				}
			}
		}
		grid := ctx.Strategy.ComputeThreatLOS(mapID, mirror, enemyTeam, altM, killed, 128)
		writeJSON(w, http.StatusOK, grid)
	})

	// Pure Deterministic Heightmap / LOS / Threat Physics Probe (used by Cursor, Ruler & External AIs)
	mux.HandleFunc("/api/map/probe", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Strategy == nil {
			http.Error(w, "strategy engine not loaded", http.StatusServiceUnavailable)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req model.MapProbeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := ctx.Strategy.ProbeMapPhysics(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Built-in heuristic route generation is intentionally disabled: routes must be authored by an external AI via MCP (map_publish_route).
	mux.HandleFunc("/api/strategy/plan", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusGone, map[string]any{
			"error": "Built-in route computation is disabled. Tactical routes must be authored and published by an external AI agent via MCP (map_publish_route).",
		})
	})

	// Live 8111 Telemetry
	mux.HandleFunc("/api/live", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Live == nil {
			writeJSON(w, http.StatusOK, model.LiveState{})
			return
		}
		writeJSON(w, http.StatusOK, ctx.Live.Snapshot())
	})
	mux.HandleFunc("/api/live/sam-rotation", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if ctx.Live == nil {
			http.Error(w, "live poller disabled", http.StatusServiceUnavailable)
			return
		}
		var req struct {
			SiteKey   string  `json:"siteKey"`
			SiteLabel string  `json:"siteLabel"`
			DeltaDeg  float64 `json:"deltaDeg"`
			Clear     bool    `json:"clear"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.SiteKey = strings.TrimSpace(req.SiteKey)
		if req.SiteKey == "" {
			http.Error(w, "siteKey is required", http.StatusBadRequest)
			return
		}
		lock, liveSnap := ctx.Live.SetManualSamRotation(req.SiteKey, req.SiteLabel, req.DeltaDeg, req.Clear)
		if ctx.Store != nil {
			ctx.Store.Broadcast("live_update", liveSnap)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"rotation":     lock,
			"samRotations": liveSnap.SamRotations,
		})
	})
	mux.HandleFunc("/api/live/map.img", func(w http.ResponseWriter, r *http.Request) {
		if ctx.Live == nil {
			http.Error(w, "live poller disabled", http.StatusServiceUnavailable)
			return
		}
		ctx.Live.FetchMapImage(w)
	})

	// Rolling raw Port 8111 telemetry logs & mid-match recovery status
	getLogStore := func() *live8111.LogStore {
		if ctx.Live == nil {
			return nil
		}
		return ctx.Live.LogStore()
	}
	emptyLogStatus := func() model.LiveLogStatus {
		return model.LiveLogStatus{
			Enabled:  false,
			MaxMB:    live8111.DefaultLogMaxMB,
			MaxBytes: live8111.DefaultLogMaxBytes,
			Sessions: []model.LiveLogSessionMeta{},
		}
	}
	mux.HandleFunc("/api/live/logs", func(w http.ResponseWriter, r *http.Request) {
		ls := getLogStore()
		switch r.Method {
		case http.MethodGet:
			if ls == nil {
				writeJSON(w, http.StatusOK, emptyLogStatus())
				return
			}
			writeJSON(w, http.StatusOK, ls.Status())
		case http.MethodDelete:
			if ls == nil {
				http.Error(w, "live log store unavailable", http.StatusServiceUnavailable)
				return
			}
			if err := ls.ClearAll(); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, ls.Status())
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/live/logs/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		ls := getLogStore()
		if ls == nil {
			http.Error(w, "live log store unavailable", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Enabled *bool `json:"enabled"`
			MaxMB   *int  `json:"maxMB"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.MaxMB != nil && (*body.MaxMB < live8111.MinLogMaxMB || *body.MaxMB > live8111.MaxLogMaxMB) {
			http.Error(w, "maxMB must be between "+strconv.Itoa(live8111.MinLogMaxMB)+" and "+strconv.Itoa(live8111.MaxLogMaxMB), http.StatusBadRequest)
			return
		}
		st, err := ls.UpdateConfig(body.Enabled, body.MaxMB, nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/api/live/logs/clear", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodDelete {
			http.Error(w, "POST or DELETE required", http.StatusMethodNotAllowed)
			return
		}
		ls := getLogStore()
		if ls == nil {
			http.Error(w, "live log store unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := ls.ClearAll(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, ls.Status())
	})
	mux.HandleFunc("/api/live/logs/sessions/", func(w http.ResponseWriter, r *http.Request) {
		ls := getLogStore()
		if ls == nil {
			http.Error(w, "live log store unavailable", http.StatusServiceUnavailable)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/live/logs/sessions/")
		rest = strings.Trim(rest, "/")
		if rest == "" {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(rest, "/download") {
			rawID := strings.TrimSuffix(rest, "/download")
			if strings.ContainsAny(rawID, `/\`) || rawID == "." || rawID == ".." {
				http.Error(w, "invalid session id", http.StatusBadRequest)
				return
			}
			_, resolvedID, err := ls.GetSessionMeta(filepath.Base(rawID))
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="wt8111_`+resolvedID+`.jsonl"`)
			w.WriteHeader(http.StatusOK)
			_ = ls.StreamSessionJSONL(resolvedID, w)
			return
		}
		if strings.HasSuffix(rest, "/delete") && (r.Method == http.MethodPost || r.Method == http.MethodDelete) {
			rawID := strings.TrimSuffix(rest, "/delete")
			if strings.ContainsAny(rawID, `/\`) || rawID == "." || rawID == ".." {
				http.Error(w, "invalid session id", http.StatusBadRequest)
				return
			}
			if err := ls.DeleteSession(filepath.Base(rawID)); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, ls.Status())
			return
		}
		if strings.ContainsAny(rest, `/\`) || rest == "." || rest == ".." {
			http.Error(w, "invalid session id", http.StatusBadRequest)
			return
		}
		id := filepath.Base(rest)
		if r.Method == http.MethodDelete {
			if err := ls.DeleteSession(id); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, ls.Status())
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		limit := 100
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		onlyHud := r.URL.Query().Get("onlyHud") == "true"
		tail := r.URL.Query().Get("tail") != "false"
		meta, records, err := ls.ReadSessionRecords(id, limit, onlyHud, tail)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"meta":    meta,
			"count":   len(records),
			"records": records,
		})
	})

	// Plug-in External TTS Proxy (avoids browser CORS blocks for OpenAI, ElevenLabs, Kokoro/Piper, or custom webhooks)
	mux.HandleFunc("/api/tts", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Provider string  `json:"provider"` // openai | elevenlabs | webhook
			Endpoint string  `json:"endpoint"`
			APIKey   string  `json:"apiKey"`
			Voice    string  `json:"voice"`
			Model    string  `json:"model"`
			Speed    float64 `json:"speed"`
			Text     string  `json:"text"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		text := strings.TrimSpace(req.Text)
		if text == "" {
			http.Error(w, "text is required", http.StatusBadRequest)
			return
		}
		if len(text) > 1200 {
			text = text[:1200]
		}
		if req.Speed <= 0 {
			req.Speed = 1.0
		}

		prov := strings.ToLower(strings.TrimSpace(req.Provider))
		endpoint := strings.TrimSpace(req.Endpoint)
		var payload []byte
		headers := map[string]string{
			"Content-Type": "application/json",
		}

		switch prov {
		case "elevenlabs":
			voice := strings.TrimSpace(req.Voice)
			if voice == "" {
				voice = "21m00Tcm4TlvDq8ikWAM"
			}
			if endpoint == "" {
				endpoint = "https://api.elevenlabs.io/v1/text-to-speech/" + url.PathEscape(voice)
			}
			mdl := strings.TrimSpace(req.Model)
			if mdl == "" {
				mdl = "eleven_turbo_v2_5"
			}
			payload, _ = json.Marshal(map[string]any{
				"text":     text,
				"model_id": mdl,
			})
			if req.APIKey != "" {
				headers["xi-api-key"] = req.APIKey
			}
			headers["Accept"] = "audio/mpeg"

		case "webhook":
			if endpoint == "" {
				http.Error(w, "endpoint is required for webhook TTS", http.StatusBadRequest)
				return
			}
			payload, _ = json.Marshal(map[string]any{
				"text":  text,
				"voice": req.Voice,
				"model": req.Model,
				"speed": req.Speed,
			})
			if req.APIKey != "" {
				headers["Authorization"] = "Bearer " + req.APIKey
			}

		default: // openai-compatible (OpenAI, Kokoro-FastAPI, Piper HTTP, AllTalk, OpenRouter)
			if endpoint == "" {
				endpoint = "https://api.openai.com/v1/audio/speech"
			}
			mdl := strings.TrimSpace(req.Model)
			if mdl == "" {
				mdl = "gpt-4o-mini-tts"
			}
			voice := strings.TrimSpace(req.Voice)
			if voice == "" {
				voice = "onyx"
			}
			payload, _ = json.Marshal(map[string]any{
				"model":           mdl,
				"input":           text,
				"voice":           voice,
				"speed":           req.Speed,
				"response_format": "mp3",
			})
			if req.APIKey != "" {
				headers["Authorization"] = "Bearer " + req.APIKey
			}
		}

		parsedURL, err := url.Parse(endpoint)
		if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
			http.Error(w, "invalid TTS endpoint URL", http.StatusBadRequest)
			return
		}

		upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for k, v := range headers {
			upReq.Header.Set(k, v)
		}

		client := &http.Client{Timeout: 25 * time.Second}
		resp, err := client.Do(upReq)
		if err != nil {
			http.Error(w, "TTS upstream failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			http.Error(w, "TTS provider error ("+strconv.Itoa(resp.StatusCode)+"): "+strings.TrimSpace(string(errBody)), resp.StatusCode)
			return
		}

		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = "audio/mpeg"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, io.LimitReader(resp.Body, 8*1024*1024))
	})

	// Static 4K /nt-map/ asset pack (+ /assets/nt-map/ alias)
	serveNTMap := func(prefix string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if ctx.AssetsDir == "" {
				http.NotFound(w, r)
				return
			}
			rel := strings.TrimPrefix(r.URL.Path, prefix)
			rel = filepath.FromSlash(strings.TrimPrefix(rel, "/"))
			if rel == "" {
				http.NotFound(w, r)
				return
			}
			fp := filepath.Clean(filepath.Join(ctx.AssetsDir, rel))
			baseClean := filepath.Clean(ctx.AssetsDir)
			if !strings.HasPrefix(strings.ToLower(fp), strings.ToLower(baseClean)) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			st, err := os.Stat(fp)
			if err != nil || st.IsDir() {
				http.NotFound(w, r)
				return
			}
			switch strings.ToLower(filepath.Ext(fp)) {
			case ".webp":
				w.Header().Set("Content-Type", "image/webp")
			case ".png":
				w.Header().Set("Content-Type", "image/png")
			case ".json":
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
			case ".svg":
				w.Header().Set("Content-Type", "image/svg+xml")
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFile(w, r, fp)
		}
	}
	mux.HandleFunc("/nt-map/", serveNTMap("/nt-map/"))
	mux.HandleFunc("/assets/nt-map/", serveNTMap("/assets/nt-map/"))

	// Embedded React SPA
	distFS, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "embedded web/dist missing: "+err.Error(), http.StatusInternalServerError)
		})
	} else {
		fileSrv := http.FileServer(http.FS(distFS))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			p := strings.TrimPrefix(r.URL.Path, "/")
			if p == "" {
				p = "index.html"
			}
			if _, statErr := fs.Stat(distFS, p); statErr == nil {
				if p == "index.html" {
					w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
				} else if strings.HasSuffix(strings.ToLower(p), ".webmanifest") {
					w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
				}
				fileSrv.ServeHTTP(w, r)
				return
			}
			// SPA fallback to index.html
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			r2 := *r
			u2 := *r.URL
			u2.Path = "/"
			r2.URL = &u2
			fileSrv.ServeHTTP(w, &r2)
		})
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
