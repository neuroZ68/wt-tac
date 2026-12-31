package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wttac/wt-tac/internal/decoder"
	"github.com/wttac/wt-tac/internal/discovery"
	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/strategy"
	"github.com/wttac/wt-tac/internal/uistate"
	"github.com/wttac/wt-tac/internal/updater"
)

// AppContext holds all shared services used by both HTTP API handlers and MCP tools.
type AppContext struct {
	CacheDir        string
	ExtraReplayDirs []string
	AssetsDir       string
	DefaultPort     int
	BindHost        string
	AuthToken       string // Optional bearer token protecting /mcp, /sse, /messages
	DesktopMode     string // "native" | "web" | "headless"
	BridgeURL       string // When non-empty, UI mutations/queries proxy to an already-running wt-tac server
	Strategy        *strategy.Engine
	Store           *uistate.Store
	Live            *live8111.Poller
	Updater         *updater.Manager
	OpenBrowserFn   func()

	mu          sync.RWMutex
	replayCache []model.ReplayMeta
	matchCache  map[string]*model.DecodedMatch
	pendingAI   map[string]model.PendingAIReplay
}

func NewAppContext(cacheDir, assetsDir string, extraDirs []string, port int, eng *strategy.Engine, store *uistate.Store, live *live8111.Poller) *AppContext {
	a := &AppContext{
		CacheDir:        cacheDir,
		AssetsDir:       assetsDir,
		ExtraReplayDirs: extraDirs,
		DefaultPort:     port,
		Strategy:        eng,
		Store:           store,
		Live:            live,
		matchCache:      map[string]*model.DecodedMatch{},
		pendingAI:       map[string]model.PendingAIReplay{},
	}
	a.loadPendingAILocked()
	return a
}

func (a *AppContext) pendingAIPath() string {
	if a.CacheDir == "" {
		return ""
	}
	return filepath.Join(a.CacheDir, "pending_ai.json")
}

func (a *AppContext) loadPendingAILocked() {
	p := a.pendingAIPath()
	if p == "" {
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var list []model.PendingAIReplay
	if json.Unmarshal(raw, &list) == nil {
		for _, item := range list {
			if item.ReplayID != "" {
				a.pendingAI[item.ReplayID] = item
			}
		}
	}
}

func (a *AppContext) savePendingAILocked() {
	p := a.pendingAIPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(a.CacheDir, 0755)
	list := make([]model.PendingAIReplay, 0, len(a.pendingAI))
	for _, item := range a.pendingAI {
		list = append(list, item)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].RequestedAt > list[j].RequestedAt })
	if b, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0644)
	}
}

func (a *AppContext) applyPendingOverlay(list []model.ReplayMeta) []model.ReplayMeta {
	a.mu.RLock()
	pending := make(map[string]model.PendingAIReplay, len(a.pendingAI))
	for k, v := range a.pendingAI {
		pending[k] = v
	}
	a.mu.RUnlock()
	for i := range list {
		if p, ok := pending[list[i].ID]; ok {
			list[i].AIStatus = "pending"
			list[i].AIUserPrompt = p.UserPrompt
		}
	}
	return list
}

func (a *AppContext) QueueReplayForAI(meta model.ReplayMeta, reason, userPrompt string) model.PendingAIReplay {
	if reason == "" {
		reason = "user_requested"
	}
	item := model.PendingAIReplay{
		ReplayID:    meta.ID,
		FileName:    meta.FileName,
		MapLabel:    meta.MapLabel,
		GameType:    meta.GameType,
		Reason:      reason,
		UserPrompt:  strings.TrimSpace(userPrompt),
		RequestedAt: time.Now().UnixMilli(),
	}
	a.mu.Lock()
	if a.pendingAI == nil {
		a.pendingAI = map[string]model.PendingAIReplay{}
	}
	a.pendingAI[meta.ID] = item
	a.savePendingAILocked()
	for i := range a.replayCache {
		if a.replayCache[i].ID == meta.ID {
			a.replayCache[i].AIStatus = "pending"
			a.replayCache[i].AIUserPrompt = item.UserPrompt
		}
	}
	a.mu.Unlock()
	if a.Store != nil {
		a.Store.Broadcast("pending_ai_updated", a.ListPendingAI())
	}
	return item
}

func (a *AppContext) ClearPendingAI(replayID string) {
	a.mu.Lock()
	delete(a.pendingAI, replayID)
	a.savePendingAILocked()
	a.mu.Unlock()
	if a.Store != nil {
		a.Store.Broadcast("pending_ai_updated", a.ListPendingAI())
	}
}

func (a *AppContext) ListPendingAI() []model.PendingAIReplay {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]model.PendingAIReplay, 0, len(a.pendingAI))
	for _, item := range a.pendingAI {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RequestedAt > out[j].RequestedAt })
	return out
}

func (a *AppContext) BuildReplayBriefingPacket(idOrPath, focusPlayer, userPrompt string) (map[string]any, error) {
	m, err := a.LoadOrDecodeReplay(idOrPath, focusPlayer, false)
	if err != nil {
		return nil, err
	}
	var bundle *model.NEMapBundle
	if a.Strategy != nil && m.Header.GameType == model.ModeNuclearEscalation && m.Header.MapID != "" {
		if b, bErr := a.Strategy.GetMapBundle(m.Header.MapID, m.Header.IsMirror); bErr == nil {
			bundle = b
		}
	}
	if userPrompt == "" {
		a.mu.RLock()
		if p, ok := a.pendingAI[m.Meta.ID]; ok {
			userPrompt = p.UserPrompt
		}
		a.mu.RUnlock()
	}
	return decoder.BuildAIBriefingPacket(m, bundle, userPrompt), nil
}

func (a *AppContext) PublishReplayAIAnalysis(analysis *model.ReplayAIAnalysis, openInUI bool) (*model.DecodedMatch, error) {
	if analysis == nil || strings.TrimSpace(analysis.ReplayID) == "" {
		return nil, fmt.Errorf("replayId is required")
	}
	m, err := a.LoadOrDecodeReplay(analysis.ReplayID, "", false)
	if err != nil {
		return nil, err
	}
	analysis.ReplayID = m.Meta.ID
	if err := decoder.SaveAIAnalysis(a.CacheDir, analysis); err != nil {
		return nil, err
	}
	a.ClearPendingAI(m.Meta.ID)

	a.mu.Lock()
	m.AIAnalysis = analysis
	m.Meta.AIStatus = "analyzed"
	m.Meta.AIGrade = analysis.Grade
	m.Meta.AIHeadline = analysis.Headline
	m.Meta.AIUpdatedAt = analysis.GeneratedAt
	m.Meta.AIUserPrompt = ""
	a.matchCache[m.Meta.ID] = m
	for i := range a.replayCache {
		if a.replayCache[i].ID == m.Meta.ID {
			a.replayCache[i].AIStatus = "analyzed"
			a.replayCache[i].AIGrade = analysis.Grade
			a.replayCache[i].AIHeadline = analysis.Headline
			a.replayCache[i].AIUpdatedAt = analysis.GeneratedAt
			a.replayCache[i].AIUserPrompt = ""
		}
	}
	a.mu.Unlock()

	if openInUI {
		_, _ = a.DispatchUI("ui_configure", map[string]any{"activeView": "replay"})
		if m.Header.GameType == model.ModeNuclearEscalation && m.Header.MapID != "" {
			_, _ = a.DispatchUI("setMap", map[string]any{
				"mapId":  m.Header.MapID,
				"mirror": m.Header.IsMirror,
				"myTeam": m.Review.Team,
			})
		}
		_, _ = a.DispatchUI("map_manage_layers", map[string]any{"op": "clear_replay"})
		for _, layer := range analysis.Layers {
			lCopy := layer
			lCopy.Scope = "replay"
			if lCopy.Author == "" {
				lCopy.Author = "mcp-agent"
			}
			_, _ = a.DispatchUI("map_upsert_layer", map[string]any{"layer": &lCopy})
		}
		if analysis.Annotations != nil {
			_, _ = a.DispatchUI("ui_set_timeline_annotations", map[string]any{
				"mode":        "replace",
				"annotations": analysis.Annotations,
			})
		}
		_, _ = a.DispatchUI("ui_control_replay", map[string]any{
			"replayId":     m.Meta.ID,
			"showAiLayers": true,
		})
	}
	if a.Store != nil {
		a.Store.Broadcast("ai_analysis_ready", map[string]any{
			"replayId": m.Meta.ID,
			"mapLabel": m.Meta.MapLabel,
			"grade":    analysis.Grade,
			"headline": analysis.Headline,
		})
	}
	return m, nil
}

func (a *AppContext) ScanReplays() ([]model.ReplayMeta, error) {
	list, err := discovery.ScanReplays(a.ExtraReplayDirs, a.CacheDir)
	if err != nil {
		return nil, err
	}
	list = a.applyPendingOverlay(list)
	a.mu.Lock()
	a.replayCache = list
	a.mu.Unlock()
	return list, nil
}

func (a *AppContext) GetReplays() ([]model.ReplayMeta, error) {
	a.mu.RLock()
	cached := a.replayCache
	a.mu.RUnlock()
	if len(cached) > 0 {
		return cached, nil
	}
	return a.ScanReplays()
}

func (a *AppContext) ResolveReplay(idOrPath string) (*model.ReplayMeta, error) {
	if idOrPath == "" {
		idOrPath = "latest"
	}
	list, err := a.GetReplays()
	if err != nil {
		return nil, err
	}
	if statInfo, statErr := os.Stat(idOrPath); statErr == nil {
		m, err := discovery.ExtractReplayMeta(idOrPath, statInfo, a.CacheDir)
		if err != nil {
			return nil, err
		}
		return &m, nil
	}
	low := strings.ToLower(strings.TrimSpace(idOrPath))
	switch low {
	case "latest", "newest":
		if len(list) == 0 {
			return nil, fmt.Errorf("no replays found")
		}
		cp := list[0]
		return &cp, nil
	case "latest_ne", "newest_ne", "ne":
		for _, m := range list {
			if m.GameType == model.ModeNuclearEscalation && m.FileSizeMB > 3 {
				cp := m
				return &cp, nil
			}
		}
	case "latest_arb", "newest_arb", "arb":
		for _, m := range list {
			if m.GameType == model.ModeAirRB && m.FileSizeMB > 1.5 {
				cp := m
				return &cp, nil
			}
		}
	}
	for _, m := range list {
		if m.ID == idOrPath || strings.EqualFold(m.FileName, idOrPath) || strings.Contains(strings.ToLower(m.ID), low) {
			cp := m
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("replay %q not found across %d indexed replays", idOrPath, len(list))
}

func (a *AppContext) LoadOrDecodeReplay(idOrPath, focusPlayer string, force bool) (*model.DecodedMatch, error) {
	meta, err := a.ResolveReplay(idOrPath)
	if err != nil {
		return nil, err
	}
	if !force && focusPlayer == "" {
		a.mu.RLock()
		if m, ok := a.matchCache[meta.ID]; ok && m != nil {
			a.mu.RUnlock()
			return m, nil
		}
		a.mu.RUnlock()
	}
	m, err := decoder.DecodeAndCache(*meta, a.CacheDir, focusPlayer, force)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.matchCache[meta.ID] = m
	a.mu.Unlock()
	// Refresh index entry
	_, _ = a.ScanReplays()
	return m, nil
}

func (a *AppContext) DispatchUI(action string, payload map[string]any) (model.UIState, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	body := map[string]any{"action": action, "payload": payload}
	for k, v := range payload {
		if _, exists := body[k]; !exists {
			body[k] = v
		}
	}

	if a.BridgeURL != "" {
		b, err := json.Marshal(body)
		if err != nil {
			return model.UIState{}, err
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Post(strings.TrimRight(a.BridgeURL, "/")+"/api/ui/dispatch", "application/json", bytes.NewReader(b))
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var st model.UIState
				if json.NewDecoder(resp.Body).Decode(&st) == nil {
					return st, nil
				}
			}
		}
	}
	if a.Store == nil {
		return model.UIState{}, fmt.Errorf("ui store unavailable")
	}
	return a.Store.DispatchMap(body)
}

func (a *AppContext) GetUIState() (model.UIState, error) {
	if a.BridgeURL != "" {
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(strings.TrimRight(a.BridgeURL, "/") + "/api/ui/state")
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var st model.UIState
				if json.NewDecoder(resp.Body).Decode(&st) == nil {
					return st, nil
				}
			}
		}
	}
	if a.Store == nil {
		return model.UIState{}, fmt.Errorf("ui store unavailable")
	}
	return a.Store.Snapshot(), nil
}

func (a *AppContext) LogMCP(tool, summary string) {
	if a.BridgeURL != "" {
		_, _ = a.DispatchUI("log_mcp", map[string]any{"tool": tool, "summary": summary})
		return
	}
	if a.Store != nil {
		a.Store.LogMCP(tool, summary)
	}
}

// JSON-RPC 2.0 Types

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type Server struct {
	ctx *AppContext

	sseMu       sync.Mutex
	sseSessions map[string]chan []byte
	sseSeq      uint64
}

func NewServer(ctx *AppContext) *Server {
	return &Server{
		ctx:         ctx,
		sseSessions: map[string]chan []byte{},
	}
}

// CallTool exposes MCP tool execution directly to the in-app AI Co-Pilot.
func (s *Server) CallTool(name string, args map[string]any) (any, bool) {
	if args == nil {
		args = map[string]any{}
	}
	return s.dispatchTool(name, args)
}

// ToolDefinitionsForLLM returns MCP tool definitions formatted as generic descriptors for LLM tool calling.
func (s *Server) ToolDefinitionsForLLM() []map[string]any {
	defs := s.toolDefinitions()
	out := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]any{
			"name":        d.Name,
			"description": d.Description,
			"inputSchema": d.InputSchema,
		})
	}
	return out
}

func (s *Server) checkAuth(r *http.Request) bool {
	tok := strings.TrimSpace(s.ctx.AuthToken)
	if tok == "" {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		if strings.TrimSpace(auth[7:]) == tok {
			return true
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q == tok {
		return true
	}
	return false
}

func setMCPCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization, Mcp-Session-Id, MCP-Protocol-Version")
	w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id, MCP-Protocol-Version")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
}

// ServeSTDIO runs JSON-RPC 2.0 MCP over os.Stdin/os.Stdout with zero non-protocol writes to stdout.
func (s *Server) ServeSTDIO() error {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)

	var writeMu sync.Mutex
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			writeMu.Lock()
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: err.Error()}})
			writeMu.Unlock()
			continue
		}
		resp := s.handleRequest(&req)
		if resp == nil {
			continue // Notification
		}
		writeMu.Lock()
		_ = enc.Encode(resp)
		writeMu.Unlock()
	}
	return scanner.Err()
}

// HandleHTTP exposes Streamable HTTP MCP endpoint (/mcp) supporting single JSON-RPC, batches, and SSE GET streams.
func (s *Server) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	setMCPCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.checkAuth(r) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32001, Message: "unauthorized: valid Bearer token required"},
		})
		return
	}
	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method == http.MethodGet {
		if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream") {
			flusher, ok := w.(http.Flusher)
			if !ok {
				http.Error(w, "streaming unsupported", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, ": connected\n\n")
			flusher.Flush()

			ticker := time.NewTicker(25 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-ticker.C:
					_, _ = io.WriteString(w, ": keepalive\n\n")
					flusher.Flush()
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":       "wt-tac-mcp",
			"version":    "1.0.0",
			"protocol":   "mcp-streamable-http",
			"transports": []string{"streamable-http", "sse"},
			"ssePath":    "/sse",
			"tools":      len(s.toolDefinitions()),
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sessID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
	if sessID == "" {
		sessID = "wt-tac-session"
	}
	w.Header().Set("Mcp-Session-Id", sessID)

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: err.Error()}})
			return
		}
		resps := make([]*rpcResponse, 0, len(batch))
		for i := range batch {
			if resp := s.handleRequest(&batch[i]); resp != nil {
				resps = append(resps, resp)
			}
		}
		if len(resps) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(resps)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: err.Error()}})
		return
	}

	resp := s.handleRequest(&req)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(resp)
}

// HandleSSE implements the legacy MCP 2024-11-05 HTTP+SSE transport (/sse) for older and iPad MCP clients.
func (s *Server) HandleSSE(w http.ResponseWriter, r *http.Request) {
	setMCPCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.checkAuth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	s.sseMu.Lock()
	if s.sseSessions == nil {
		s.sseSessions = map[string]chan []byte{}
	}
	s.sseSeq++
	sessID := fmt.Sprintf("sse-%d-%d", time.Now().UnixNano(), s.sseSeq)
	ch := make(chan []byte, 64)
	s.sseSessions[sessID] = ch
	s.sseMu.Unlock()

	defer func() {
		s.sseMu.Lock()
		delete(s.sseSessions, sessID)
		s.sseMu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	endpointURL := "/messages?sessionId=" + sessID
	if qTok := strings.TrimSpace(r.URL.Query().Get("token")); qTok != "" {
		endpointURL += "&token=" + qTok
	}
	_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s\n\n", endpointURL)
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(msg))
			flusher.Flush()
		case <-ticker.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

// HandleSSEMessage receives JSON-RPC POST messages paired with an active /sse session (/messages?sessionId=...).
func (s *Server) HandleSSEMessage(w http.ResponseWriter, r *http.Request) {
	setMCPCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.checkAuth(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessID := strings.TrimSpace(r.URL.Query().Get("sessionId"))
	s.sseMu.Lock()
	ch, ok := s.sseSessions[sessID]
	s.sseMu.Unlock()
	if !ok {
		http.Error(w, "unknown or closed SSE sessionId", http.StatusNotFound)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp := s.handleRequest(&req)
	if resp != nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(resp); err == nil {
			payload := bytes.TrimSpace(buf.Bytes())
			select {
			case ch <- payload:
			default:
			}
		}
	}
	w.WriteHeader(http.StatusAccepted)
	_, _ = io.WriteString(w, "Accepted")
}

func (s *Server) handleRequest(req *rpcRequest) *rpcResponse {
	if strings.HasPrefix(req.Method, "notifications/") && (len(req.ID) == 0 || string(req.ID) == "null") {
		return nil
	}

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		pv := p.ProtocolVersion
		if pv == "" {
			pv = "2025-03-26"
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": pv,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": true},
					"resources": map[string]any{"listChanged": false},
					"prompts":   map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "wt-tac",
					"version": "1.0.0",
				},
				"instructions": "WT-TAC provides War Thunder Air RB & Nuclear Escalation replay analysis, multi-match coaching, 4K terrain/LOS/elevation physics probing, 302-jet BR 9.7+ specs, live telemetry, and live browser HUD control. IMPORTANT: WT-TAC intentionally does NOT auto-compute routes. YOU (the external AI with deep War Thunder knowledge) must inspect map intel (ne_get_map_intel), unit specs (ne_get_unit_specs), aircraft capabilities (aircraft_catalog), and verify sightlines/corridors (ne_audit_threat_los), then publish YOUR authored route onto the live map via map_publish_route.",
			},
		}

	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": s.toolDefinitions()}}

	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}}
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		res, isErr := s.dispatchTool(p.Name, p.Arguments)
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": toJSONText(res)}},
				"isError": isErr,
			},
		}

	case "resources/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{"uri": "wttac://ui/state", "name": "Live Tactical UI State", "mimeType": "application/json", "description": "Current view, camera, map, layer toggles, custom layers, widgets, and replay playback state."},
					{"uri": "wttac://replays/recent", "name": "Auto-Discovered Replays", "mimeType": "application/json", "description": "All War Thunder Air RB and Nuclear Escalation replays indexed automatically."},
					{"uri": "wttac://replays/pending", "name": "Pending AI Replay Analysis Queue", "mimeType": "application/json", "description": "Newly finished or user-queued replays waiting for external AI debrief via MCP."},
					{"uri": "wttac://ne/maps", "name": "Nuclear Escalation Tactical Maps", "mimeType": "application/json", "description": "Supported NE maps, fixed bounds, and site counts."},
					{"uri": "wttac://live/telemetry", "name": "War Thunder Port 8111 Live Feed", "mimeType": "application/json", "description": "Real-time aircraft position, airspeed, altitude, and spotted map objects."},
				},
			},
		}

	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(req.Params, &p)
		val, err := s.readResource(p.URI)
		if err != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: err.Error()}}
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{{"uri": p.URI, "mimeType": "application/json", "text": toJSONText(val)}},
			},
		}

	case "prompts/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"prompts": []map[string]any{
					{"name": "post_match_coaching", "description": "Decode my newest replay, inspect deaths & enemy tactics, push key timeline annotations & coaching widgets directly into the Replay Studio HUD, and give actionable review."},
					{"name": "analyze_new_replay", "description": "Poll newly finished or user-queued replays from WT-TAC, read the compact AI briefing packet, produce a deep War Thunder tactical debrief with custom replay layers & annotations, and publish it directly into the Replay Studio UI."},
					{"name": "plan_ne_sortie", "description": "Plan an unguarded Nuclear Escalation sortie (JSOW 5+5 SEAD, Kh-59ME EWR snipe, B61 toss-nuke, naval strike, or cover patrol) on the chosen map and draw it live on the 4K Tactical Map."},
					{"name": "air_rb_counter_strategy", "description": "Analyze enemy climb corridors, furball hotspots, and BVR ranges in my recent Air RB match, draw the heatmap + counter-flank arrows on the map, and recommend opening positioning."},
					{"name": "customize_replay_hud", "description": "Customize the WT-TAC Replay Studio & Tactical Map theme, visible layers, camera framing, custom overlays, and sidebar widgets for a match debrief."},
				},
			},
		}

	case "prompts/get":
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"description": "Guided WT-TAC tactical workflow",
				"messages": []map[string]any{
					{
						"role": "user",
						"content": map[string]any{
							"type": "text",
							"text": s.promptText(p.Name),
						},
					},
				},
			},
		}
	}

	if len(req.ID) == 0 {
		return nil
	}
	return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}
}

func (s *Server) promptText(name string) string {
	switch name {
	case "post_match_coaching":
		return "1) Call replays_discover to inspect the latest replay. 2) Call replay_decode with openInUI=true. 3) Call replay_enemy_analysis with renderToMap=true. 4) Use ui_set_timeline_annotations to pin key deaths/kills/nukes and ui_upsert_widget to add a concise coaching scorecard, then summarize findings."
	case "analyze_new_replay":
		return "1) Call replay_poll_pending (or replays_discover with pendingOnly=true) to check newly finished or user-requested replays. 2) Call replay_get_summary(id=replayId, includePacket=true) to inspect the compact sorties, kills, deaths, enemy MVPs, and hotspots. 3) Apply real War Thunder air combat / SEAD / BVR reasoning to write a thorough tactical debrief, timeline annotations, and replay-scoped custom map layers. 4) Publish it live into the Replay Studio via replay_publish_analysis."
	case "plan_ne_sortie":
		return "1) Check live ui_get_state, ne_get_map_intel, ne_get_unit_specs, and aircraft_catalog for the pilot's chosen aircraft. 2) Use ne_audit_threat_los to probe candidate terrain ridges, elevation, SHORAD crossings, and weapon sightlines. 3) Design the route yourself using real War Thunder tactics and publish it live via map_publish_route (with waypoints, altitudes, checklist, and suitability). Iteratively refine if the returned physics audit shows unwanted SHORAD crossings or LOS exposure."
	case "air_rb_counter_strategy":
		return "1) Decode latest Air RB replay (id='latest_arb') via replay_decode(openInUI=true). 2) Call arb_strategize(renderToMap=true) and replay_enemy_analysis(renderToMap=true). 3) Add custom vector counter-route polylines via map_upsert_layer and explain enemy climb lanes, furball altitude, and BVR ranges."
	default:
		return "Use ui_get_state, ui_configure, ui_control_replay, map_upsert_layer, ui_upsert_widget, and ui_set_timeline_annotations to build a bespoke replay HUD and tactical briefing."
	}
}

func (s *Server) readResource(uri string) (any, error) {
	switch uri {
	case "wttac://ui/state":
		return s.ctx.GetUIState()
	case "wttac://replays/recent":
		return s.ctx.GetReplays()
	case "wttac://replays/pending":
		return s.ctx.ListPendingAI(), nil
	case "wttac://ne/maps":
		if s.ctx.Strategy == nil {
			return []any{}, nil
		}
		return s.ctx.Strategy.ListMaps(), nil
	case "wttac://live/telemetry":
		if s.ctx.Live == nil {
			return model.LiveState{}, nil
		}
		return s.ctx.Live.Snapshot(), nil
	default:
		return nil, fmt.Errorf("unknown resource %q", uri)
	}
}

func (s *Server) dispatchTool(name string, args map[string]any) (any, bool) {
	var res any
	var err error

	switch name {
	case "replays_discover":
		res, err = s.toolReplaysDiscover(args)
	case "replay_decode":
		res, err = s.toolReplayDecode(args)
	case "replay_get_summary":
		res, err = s.toolReplayGetSummary(args)
	case "replay_poll_pending":
		res, err = s.toolReplayPollPending(args)
	case "replay_publish_analysis":
		res, err = s.toolReplayPublishAnalysis(args)
	case "replay_query_events":
		res, err = s.toolReplayQueryEvents(args)
	case "replay_compare_trends":
		res, err = s.toolReplayCompareTrends(args)
	case "replay_enemy_analysis":
		res, err = s.toolReplayEnemyAnalysis(args)
	case "ne_get_map_intel":
		res, err = s.toolNEGetMapIntel(args)
	case "ne_get_unit_specs":
		res, err = s.toolNEGetUnitSpecs(args)
	case "ne_audit_threat_los":
		res, err = s.toolNEAuditThreatLOS(args)
	case "map_publish_route":
		res, err = s.toolMapPublishRoute(args)
	case "aircraft_catalog":
		res, err = s.toolAircraftCatalog(args)
	case "arb_strategize":
		res, err = s.toolARBStrategize(args)
	case "ne_mark_targets":
		res, err = s.toolNEMarkTargets(args)
	case "ui_get_state":
		res, err = s.ctx.GetUIState()
	case "ui_configure":
		res, err = s.toolUIConfigure(args)
	case "ui_focus_camera":
		res, err = s.toolUIFocusCamera(args)
	case "ui_control_replay":
		res, err = s.toolUIControlReplay(args)
	case "map_upsert_layer":
		res, err = s.toolMapUpsertLayer(args)
	case "map_manage_layers":
		res, err = s.toolMapManageLayers(args)
	case "ui_upsert_widget":
		res, err = s.toolUIUpsertWidget(args)
	case "ui_remove_widget":
		res, err = s.toolUIRemoveWidget(args)
	case "ui_set_timeline_annotations":
		res, err = s.toolUITimelineAnnotations(args)
	case "live_get_telemetry":
		res, err = s.toolLiveGetTelemetry(args)
	case "live_logs":
		res, err = s.toolLiveLogs(args)
	default:
		return map[string]any{"error": "unknown tool: " + name}, true
	}

	if err != nil {
		return map[string]any{"error": err.Error()}, true
	}
	s.ctx.LogMCP(name, summarizeCall(name, args))
	return res, false
}

// --- Tool Implementations ---

func (s *Server) toolReplaysDiscover(args map[string]any) (any, error) {
	if strArg(args, "rescan", "") == "true" || boolArg(args, "rescan", false) {
		_, _ = s.ctx.ScanReplays()
	}
	all, err := s.ctx.GetReplays()
	if err != nil {
		return nil, err
	}
	dirs := discovery.FindReplayDirs()
	pendingList := s.ctx.ListPendingAI()
	pendingOnly := boolArg(args, "pendingOnly", false)
	modeFilter := strings.ToLower(strArg(args, "mode", "all"))
	limit := intArg(args, "limit", 30)
	out := make([]model.ReplayMeta, 0, min(limit, len(all)))
	for _, m := range all {
		if pendingOnly && m.AIStatus != "pending" {
			continue
		}
		if modeFilter != "" && modeFilter != "all" && string(m.GameType) != modeFilter {
			continue
		}
		out = append(out, m)
		if len(out) >= limit {
			break
		}
	}
	return map[string]any{
		"dirs":            dirs,
		"total":           len(all),
		"matched":         len(out),
		"pendingAnalysis": pendingList,
		"replays":         out,
	}, nil
}

func (s *Server) toolReplayDecode(args map[string]any) (any, error) {
	id := strArg(args, "id", "")
	if id == "" {
		id = strArg(args, "path", "latest")
	}
	focus := strArg(args, "focusPlayer", "")
	force := boolArg(args, "force", false)
	m, err := s.ctx.LoadOrDecodeReplay(id, focus, force)
	if err != nil {
		return nil, err
	}
	if boolArg(args, "openInUI", true) {
		_, _ = s.ctx.DispatchUI("ui_configure", map[string]any{"activeView": "replay"})
		if m.Header.GameType == model.ModeNuclearEscalation && m.Header.MapID != "" {
			_, _ = s.ctx.DispatchUI("setMap", map[string]any{
				"mapId":  m.Header.MapID,
				"mirror": m.Header.IsMirror,
				"myTeam": m.Review.Team,
			})
		}
		_, _ = s.ctx.DispatchUI("ui_control_replay", map[string]any{
			"replayId":       m.Meta.ID,
			"focusPlayerId":  m.Review.PlayerID,
			"currentTimeSec": m.Header.DurationS,
		})
	}
	return map[string]any{
		"id":          m.Meta.ID,
		"fileName":    m.Meta.FileName,
		"header":      m.Header,
		"review":      m.Review,
		"enemy":       m.Enemy,
		"players":     m.Players,
		"trackCount":  len(m.Tracks),
		"killCount":   len(m.Kills),
		"ordnanceCnt": len(m.Ordnance),
		"nukes":       m.Nukes,
		"clientNotes": m.ClientNotes,
	}, nil
}

func (s *Server) toolReplayGetSummary(args map[string]any) (any, error) {
	id := strArg(args, "id", "latest")
	focus := strArg(args, "focusPlayer", "")
	m, err := s.ctx.LoadOrDecodeReplay(id, focus, false)
	if err != nil {
		return nil, err
	}
	resp := map[string]any{
		"id":          m.Meta.ID,
		"header":      m.Header,
		"review":      m.Review,
		"nukes":       m.Nukes,
		"chat":        m.Chat,
		"topPlayers":  m.Players[:min(12, len(m.Players))],
		"clientNotes": m.ClientNotes,
		"aiAnalysis":  m.AIAnalysis,
	}
	if boolArg(args, "includePacket", true) {
		if pkt, pErr := s.ctx.BuildReplayBriefingPacket(m.Meta.ID, focus, ""); pErr == nil {
			resp["aiBriefingPacket"] = pkt
		}
	}
	return resp, nil
}

func (s *Server) toolReplayPollPending(args map[string]any) (any, error) {
	pending := s.ctx.ListPendingAI()
	if s.ctx.BridgeURL != "" && len(pending) == 0 {
		client := &http.Client{Timeout: 2 * time.Second}
		if resp, err := client.Get(strings.TrimRight(s.ctx.BridgeURL, "/") + "/api/replays/pending"); err == nil {
			defer resp.Body.Close()
			_ = json.NewDecoder(resp.Body).Decode(&pending)
		}
	}
	out := map[string]any{
		"count":   len(pending),
		"pending": pending,
	}
	if len(pending) > 0 && boolArg(args, "includeTopPacket", true) {
		if pkt, err := s.ctx.BuildReplayBriefingPacket(pending[0].ReplayID, "", pending[0].UserPrompt); err == nil {
			out["newestPacket"] = pkt
		}
	}
	return out, nil
}

func (s *Server) toolReplayPublishAnalysis(args map[string]any) (any, error) {
	b, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	var analysis model.ReplayAIAnalysis
	if err := json.Unmarshal(b, &analysis); err != nil {
		return nil, fmt.Errorf("invalid replay_publish_analysis payload: %w", err)
	}
	if analysis.ReplayID == "" {
		analysis.ReplayID = strArg(args, "id", "latest")
	}
	openInUI := boolArg(args, "openInUI", true)

	if s.ctx.BridgeURL != "" {
		target := strings.TrimRight(s.ctx.BridgeURL, "/") + "/api/replays/" + analysis.ReplayID + "/ai-analysis"
		client := &http.Client{Timeout: 10 * time.Second}
		resp, postErr := client.Post(target, "application/json", bytes.NewReader(b))
		if postErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var res map[string]any
				if json.NewDecoder(resp.Body).Decode(&res) == nil {
					return res, nil
				}
			}
		}
	}

	m, err := s.ctx.PublishReplayAIAnalysis(&analysis, openInUI)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":       true,
		"replayId": m.Meta.ID,
		"grade":    analysis.Grade,
		"headline": analysis.Headline,
		"layers":   len(analysis.Layers),
		"notes":    len(analysis.Annotations),
	}, nil
}

func (s *Server) toolReplayQueryEvents(args map[string]any) (any, error) {
	id := strArg(args, "id", "latest")
	m, err := s.ctx.LoadOrDecodeReplay(id, "", false)
	if err != nil {
		return nil, err
	}
	kind := strings.ToLower(strArg(args, "kind", "kills")) // kills | ordnance | damages | awards | chat
	playerQ := strings.ToLower(strArg(args, "player", ""))
	wpnQ := strings.ToLower(strArg(args, "weapon", ""))
	catQ := strings.ToLower(strArg(args, "category", ""))
	tMin := floatArg(args, "startSec", 0)
	tMax := floatArg(args, "endSec", 1e9)
	limit := intArg(args, "limit", 80)

	switch kind {
	case "ordnance":
		out := []model.OrdnanceEvent{}
		for _, o := range m.Ordnance {
			if o.TimeSec < tMin || o.TimeSec > tMax {
				continue
			}
			if playerQ != "" && !strings.Contains(strings.ToLower(o.PlayerName), playerQ) {
				continue
			}
			if wpnQ != "" && !strings.Contains(strings.ToLower(o.EstWeapon+" "+o.Kind), wpnQ) {
				continue
			}
			out = append(out, o)
			if len(out) >= limit {
				break
			}
		}
		return map[string]any{"kind": kind, "count": len(out), "events": out}, nil
	case "damages":
		out := []model.DamageEvent{}
		for _, d := range m.Damages {
			if d.TimeSec < tMin || d.TimeSec > tMax {
				continue
			}
			if playerQ != "" && !strings.Contains(strings.ToLower(d.OffenderName+" "+d.OffendedName), playerQ) {
				continue
			}
			out = append(out, d)
			if len(out) >= limit {
				break
			}
		}
		return map[string]any{"kind": kind, "count": len(out), "events": out}, nil
	case "chat":
		return map[string]any{"kind": kind, "count": len(m.Chat), "events": m.Chat}, nil
	default:
		out := []model.KillEvent{}
		for _, k := range m.Kills {
			if k.TimeSec < tMin || k.TimeSec > tMax {
				continue
			}
			if playerQ != "" && !strings.Contains(strings.ToLower(k.KillerName+" "+k.VictimName), playerQ) {
				continue
			}
			if wpnQ != "" && !strings.Contains(strings.ToLower(k.Weapon), wpnQ) {
				continue
			}
			if catQ != "" && strings.ToLower(k.Category) != catQ {
				continue
			}
			out = append(out, k)
			if len(out) >= limit {
				break
			}
		}
		return map[string]any{"kind": "kills", "count": len(out), "events": out}, nil
	}
}

func (s *Server) toolReplayCompareTrends(args map[string]any) (any, error) {
	mode := strings.ToLower(strArg(args, "mode", "all"))
	limit := intArg(args, "limit", 12)
	list, err := s.ctx.GetReplays()
	if err != nil {
		return nil, err
	}
	decoded := make([]*model.DecodedMatch, 0, limit)
	for _, meta := range list {
		if mode != "" && mode != "all" && string(meta.GameType) != mode {
			continue
		}
		if meta.FileSizeMB < 1.5 {
			continue // Skip empty instant-leave lobbies unless explicitly decoded
		}
		m, err := s.ctx.LoadOrDecodeReplay(meta.ID, "", false)
		if err != nil {
			continue
		}
		decoded = append(decoded, m)
		if len(decoded) >= limit {
			break
		}
	}
	report := decoder.ComputeTrends(decoded)
	if boolArg(args, "openInUI", false) {
		_, _ = s.ctx.DispatchUI("ui_configure", map[string]any{"activeView": "trends"})
	}
	return report, nil
}

func (s *Server) toolReplayEnemyAnalysis(args map[string]any) (any, error) {
	id := strArg(args, "id", "latest")
	m, err := s.ctx.LoadOrDecodeReplay(id, "", false)
	if err != nil {
		return nil, err
	}
	if boolArg(args, "renderToMap", true) {
		shapes := make([]model.MapShape, 0, len(m.Enemy.FurballHotspots)+4)
		for i, hs := range m.Enemy.FurballHotspots {
			shapes = append(shapes, model.MapShape{
				ID:        fmt.Sprintf("hs_%d", i),
				Kind:      "heatmap",
				Label:     fmt.Sprintf("%s (%d kills)", hs.Label, hs.Count),
				Color:     "#ff5577",
				XKm:       hs.XKm,
				ZKm:       hs.ZKm,
				RadiusKm:  math.Max(4, hs.RadiusKm),
				Intensity: math.Max(0.45, hs.Intensity),
				Tooltip:   fmt.Sprintf("Hotspot #%d: %d kills", i+1, hs.Count),
			})
		}
		_, _ = s.ctx.DispatchUI("map_upsert_layer", map[string]any{
			"id":      "agent_enemy_hotspots",
			"name":    fmt.Sprintf("Enemy Hotspots (T%d)", m.Enemy.EnemyTeam),
			"visible": true,
			"opacity": 0.9,
			"zIndex":  25,
			"author":  "mcp-agent",
			"scope":   "replay",
			"shapes":  shapes,
		})
	}
	return m.Enemy, nil
}

func (s *Server) toolNEGetMapIntel(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	mapID := strArg(args, "mapId", "city")
	mirror := boolArg(args, "mirror", false)
	b, err := s.ctx.Strategy.GetMapBundle(mapID, mirror)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Server) toolNEGetUnitSpecs(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	q := strings.ToLower(strArg(args, "query", ""))
	all := s.ctx.Strategy.ListUnitSpecs()
	if q == "" {
		return map[string]any{"count": len(all), "specs": all}, nil
	}
	filtered := map[string]model.UnitSpec{}
	for k, v := range all {
		if strings.Contains(strings.ToLower(k+" "+v.DisplayName+" "+v.UnitType), q) {
			filtered[k] = v
		}
	}
	return map[string]any{"query": q, "count": len(filtered), "specs": filtered}, nil
}

func (s *Server) toolNEAuditThreatLOS(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	mapID := strArg(args, "mapId", "city")
	mirror := boolArg(args, "mirror", false)
	myTeam := intArg(args, "myTeam", 2)
	enemyTeam := 1
	if myTeam == 1 {
		enemyTeam = 2
	}
	altM := floatArg(args, "altM", 500)
	killed := strSliceArg(args, "killedIds")

	if len(killed) == 0 {
		if ui, err := s.ctx.GetUIState(); err == nil {
			killed = ui.KilledIDs
		}
	}

	// 1. Segment / weapon sightline raycast: from:[x,z,altM?], to:[x,z,altM?]
	if fromRaw, ok1 := args["from"].([]any); ok1 {
		if toRaw, ok2 := args["to"].([]any); ok2 && len(fromRaw) >= 2 && len(toRaw) >= 2 {
			x0, _ := asF(fromRaw[0])
			z0, _ := asF(fromRaw[1])
			a0 := altM
			if len(fromRaw) >= 3 {
				if v, ok := asF(fromRaw[2]); ok {
					a0 = v
				}
			}
			x1, _ := asF(toRaw[0])
			z1, _ := asF(toRaw[1])
			a1 := 0.0
			if len(toRaw) >= 3 {
				if v, ok := asF(toRaw[2]); ok {
					a1 = v
				}
			}
			return s.ctx.Strategy.ProbeMapPhysics(model.MapProbeRequest{
				MapID: mapID, Mirror: mirror, MyTeam: myTeam,
				XKm: x0, ZKm: z0, AltM: a0,
				X1Km: x1, Z1Km: z1, EndAltM: a1, HasEnd: true,
				KilledIDs: killed,
			})
		}
	}

	// 2. Waypoints multi-altitude or flat-altitude audit
	if ptsRaw, ok := args["waypoints"].([]any); ok && len(ptsRaw) >= 2 {
		hasAltObj := false
		wps := make([]model.RouteWaypoint, 0, len(ptsRaw))
		pts := make([][2]float64, 0, len(ptsRaw))
		for _, item := range ptsRaw {
			if m, isObj := item.(map[string]any); isObj {
				px, ok1 := asF(m["x"])
				pz, ok2 := asF(m["z"])
				if ok1 && ok2 {
					pa := altM
					if v, ok3 := asF(m["altM"]); ok3 && v > 0 {
						pa = v
						hasAltObj = true
					}
					wps = append(wps, model.RouteWaypoint{XKm: px, ZKm: pz, AltM: pa})
					pts = append(pts, [2]float64{px, pz})
					continue
				}
			}
			if pair, ok := toPoint2(item); ok {
				pts = append(pts, pair)
				wps = append(wps, model.RouteWaypoint{XKm: pair[0], ZKm: pair[1], AltM: altM})
			}
		}
		if hasAltObj && len(wps) >= 2 {
			audit := s.ctx.Strategy.AuditRouteMultiAlt(mapID, mirror, enemyTeam, wps, killed)
			return map[string]any{"mapId": mapID, "mode": "multi_alt", "audit": audit}, nil
		}
		audit := s.ctx.Strategy.AuditRoute(mapID, mirror, enemyTeam, altM, pts, killed)
		return map[string]any{"mapId": mapID, "altM": altM, "audit": audit}, nil
	}

	// 3. Single-point physics & emitter exposure probe
	if _, hasX := args["x"]; hasX {
		xKm := floatArg(args, "x", 0)
		zKm := floatArg(args, "z", 0)
		return s.ctx.Strategy.ProbeMapPhysics(model.MapProbeRequest{
			MapID: mapID, Mirror: mirror, MyTeam: myTeam,
			XKm: xKm, ZKm: zKm, AltM: altM, KilledIDs: killed,
		})
	}

	grid := s.ctx.Strategy.ComputeThreatLOS(mapID, mirror, enemyTeam, altM, killed, 128)
	clearCnt, lrCnt, shoradCnt, shipCnt, multiCnt := 0, 0, 0, 0, 0
	for _, c := range grid.Cells {
		switch c {
		case 0:
			clearCnt++
		case 1:
			lrCnt++
		case 2:
			shoradCnt++
		case 3:
			shipCnt++
		default:
			multiCnt++
		}
	}
	return map[string]any{
		"mapId": mapID, "altM": altM, "gridSize": grid.GridSize,
		"clearCells": clearCnt, "lrSamCells": lrCnt, "shoradCells": shoradCnt, "shipCells": shipCnt, "multiCells": multiCnt,
	}, nil
}

func (s *Server) toolAircraftCatalog(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	acID := strArg(args, "aircraftId", "")
	if acID != "" {
		pb, err := s.ctx.Strategy.BuildAircraftPlaybook(acID)
		if err != nil {
			return nil, err
		}
		if boolArg(args, "selectInUI", false) {
			_, _ = s.ctx.DispatchUI("selectAircraft", map[string]any{
				"selectedAircraftId": pb.Aircraft.ID,
				"selectedLoadout":    strArg(args, "loadoutKind", "auto"),
			})
		}
		return pb, nil
	}

	q := strArg(args, "query", "")
	nation := strArg(args, "nation", "")
	role := strArg(args, "role", "")
	capFilter := strArg(args, "capability", "")
	minBr := floatArg(args, "minBr", 9.7)
	maxBr := floatArg(args, "maxBr", 0)
	limit := intArg(args, "limit", 40)
	all := s.ctx.Strategy.ListAircraft(q, nation, role, capFilter, minBr, maxBr)
	truncated := false
	if limit > 0 && len(all) > limit {
		all = all[:limit]
		truncated = true
	}
	return map[string]any{
		"totalMatched": len(all),
		"truncated":    truncated,
		"aircraft":     all,
	}, nil
}

func (s *Server) toolMapPublishRoute(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	ui, _ := s.ctx.GetUIState()

	var wpInputs []model.AIWaypointInput
	if rawWps, ok := args["waypoints"]; ok && rawWps != nil {
		b, err := json.Marshal(rawWps)
		if err != nil {
			return nil, fmt.Errorf("invalid waypoints: %w", err)
		}
		if err := json.Unmarshal(b, &wpInputs); err != nil {
			return nil, fmt.Errorf("invalid waypoints schema: %w", err)
		}
	}

	req := model.AIRouteRequest{
		MapID:           strArg(args, "mapId", ui.MapID),
		Mirror:          boolArg(args, "mirror", ui.Mirror),
		MyTeam:          intArg(args, "myTeam", ui.MyTeam),
		Mission:         model.MissionType(strArg(args, "mission", string(model.MissionSead))),
		Title:           strArg(args, "title", ""),
		Summary:         strArg(args, "summary", ""),
		AircraftID:      strArg(args, "aircraftId", ui.SelectedAircraftID),
		AircraftName:    strArg(args, "aircraftName", ""),
		LoadoutLabel:    strArg(args, "loadoutLabel", ""),
		SpawnAfID:       strArg(args, "spawnAfId", ui.SelectedAfID),
		TargetKey:       strArg(args, "targetKey", ui.SelectedTargetKey),
		TargetLabel:     strArg(args, "targetLabel", ""),
		TargetXKm:       floatArg(args, "targetXKm", 0),
		TargetZKm:       floatArg(args, "targetZKm", 0),
		PartnerLabel:    strArg(args, "partnerLabel", ""),
		PartnerXKm:      floatArg(args, "partnerXKm", 0),
		PartnerZKm:      floatArg(args, "partnerZKm", 0),
		Waypoints:       wpInputs,
		WeaponSpeedMs:   floatArg(args, "weaponSpeedMs", 0),
		RecSpeedKmh:     floatArg(args, "recSpeedKmh", 0),
		Suitability:     strArg(args, "suitability", ""),
		SuitabilityNote: strArg(args, "suitabilityNote", ""),
		Checklist:       strSliceArg(args, "checklist"),
		KilledIDs:       strSliceArg(args, "killedIds"),
		Author:          strArg(args, "author", "External AI · MCP"),
	}
	if len(req.KilledIDs) == 0 {
		req.KilledIDs = ui.KilledIDs
	}

	plan, err := s.ctx.Strategy.BuildAIRoutePlan(req)
	if err != nil {
		return nil, err
	}

	if boolArg(args, "renderToMap", true) {
		_, _ = s.ctx.DispatchUI("setMap", map[string]any{
			"mapId":  plan.MapID,
			"mirror": plan.Mirror,
			"myTeam": plan.MyTeam,
		})
		_, _ = s.ctx.DispatchUI("ui_configure", map[string]any{
			"activeView": "tactical",
			"layers": map[string]any{
				"sams":  true,
				"ships": true,
				"aew":   true,
				"route": true,
			},
		})
		_, _ = s.ctx.DispatchUI("runPlan", map[string]any{
			"activeMission":      plan.Mission,
			"selectedAircraftId": plan.AircraftID,
			"activePlan":         plan,
		})
		if layer := strategy.PlanToCustomLayer(plan); layer != nil {
			layer.Author = "mcp-agent"
			_, _ = s.ctx.DispatchUI("map_upsert_layer", map[string]any{"layer": layer})
		}
		cx := (plan.SpawnAf.XKm + plan.TargetXKm) / 2
		cz := (plan.SpawnAf.ZKm + plan.TargetZKm) / 2
		_, _ = s.ctx.DispatchUI("ui_focus_camera", map[string]any{
			"cx":   cx,
			"cz":   cz,
			"zoom": 1.35,
		})
	}
	return plan, nil
}

func (s *Server) toolARBStrategize(args map[string]any) (any, error) {
	if s.ctx.Strategy == nil {
		return nil, fmt.Errorf("strategy engine not loaded")
	}
	id := strArg(args, "id", "latest_arb")
	m, err := s.ctx.LoadOrDecodeReplay(id, "", false)
	if err != nil {
		return nil, err
	}
	widgets, layers := strategy.AnalyzeAirRB(m)
	if boolArg(args, "renderToMap", true) {
		_, _ = s.ctx.DispatchUI("ui_configure", map[string]any{"activeView": "replay"})
		_, _ = s.ctx.DispatchUI("ui_control_replay", map[string]any{"replayId": m.Meta.ID})
		for _, l := range layers {
			_, _ = s.ctx.DispatchUI("map_upsert_layer", map[string]any{"layer": l})
		}
		for _, w := range widgets {
			_, _ = s.ctx.DispatchUI("ui_upsert_widget", map[string]any{"widget": w})
		}
	}
	return map[string]any{
		"replayId": m.Meta.ID,
		"map":      m.Header.Level,
		"enemy":    m.Enemy,
		"widgets":  widgets,
		"layers":   layers,
	}, nil
}

func (s *Server) toolNEMarkTargets(args map[string]any) (any, error) {
	op := strArg(args, "op", "kill")
	keys := strSliceArg(args, "targetKeys")
	if len(keys) == 0 {
		keys = strSliceArg(args, "killedIds")
	}
	return s.ctx.DispatchUI("ne_mark_targets", map[string]any{
		"op":         op,
		"targetKeys": keys,
	})
}

func (s *Server) toolUIConfigure(args map[string]any) (any, error) {
	return s.ctx.DispatchUI("ui_configure", args)
}

func (s *Server) toolUIFocusCamera(args map[string]any) (any, error) {
	if tKey := strArg(args, "targetKey", ""); tKey != "" && s.ctx.Strategy != nil {
		ui, _ := s.ctx.GetUIState()
		if b, err := s.ctx.Strategy.GetMapBundle(ui.MapID, ui.Mirror); err == nil {
			for _, sam := range b.SAMs {
				if sam.Key == tKey {
					args["cx"] = sam.XKm
					args["cz"] = sam.ZKm
					if _, has := args["zoom"]; !has {
						args["zoom"] = 18.0
					}
					break
				}
			}
			for _, base := range b.Bases {
				if base.Key == tKey {
					args["cx"] = base.XKm
					args["cz"] = base.ZKm
					if _, has := args["zoom"]; !has {
						args["zoom"] = 12.0
					}
					break
				}
			}
			for _, aew := range b.AEWs {
				if aew.Key == tKey {
					args["cx"] = aew.XKm
					args["cz"] = aew.ZKm
					if _, has := args["zoom"]; !has {
						args["zoom"] = 12.0
					}
					break
				}
			}
		}
	}
	return s.ctx.DispatchUI("ui_focus_camera", args)
}

func (s *Server) toolUIControlReplay(args map[string]any) (any, error) {
	if boolArg(args, "openView", true) {
		_, _ = s.ctx.DispatchUI("ui_configure", map[string]any{"activeView": "replay"})
	}
	return s.ctx.DispatchUI("ui_control_replay", args)
}

func (s *Server) toolMapUpsertLayer(args map[string]any) (any, error) {
	if strArg(args, "id", "") == "" {
		return nil, fmt.Errorf("layer id is required")
	}
	return s.ctx.DispatchUI("map_upsert_layer", args)
}

func (s *Server) toolMapManageLayers(args map[string]any) (any, error) {
	return s.ctx.DispatchUI("map_manage_layers", args)
}

func (s *Server) toolUIUpsertWidget(args map[string]any) (any, error) {
	if strArg(args, "id", "") == "" {
		return nil, fmt.Errorf("widget id is required")
	}
	return s.ctx.DispatchUI("ui_upsert_widget", args)
}

func (s *Server) toolUIRemoveWidget(args map[string]any) (any, error) {
	return s.ctx.DispatchUI("ui_remove_widget", args)
}

func (s *Server) toolUITimelineAnnotations(args map[string]any) (any, error) {
	return s.ctx.DispatchUI("ui_set_timeline_annotations", args)
}

func (s *Server) toolLiveGetTelemetry(args map[string]any) (any, error) {
	var snap model.LiveState
	if s.ctx.BridgeURL != "" {
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(strings.TrimRight(s.ctx.BridgeURL, "/") + "/api/live")
		if err == nil {
			defer resp.Body.Close()
			_ = json.NewDecoder(resp.Body).Decode(&snap)
		}
	} else if s.ctx.Live != nil {
		snap = s.ctx.Live.Snapshot()
	}
	if snap.InMatch && boolArg(args, "focusMap", false) {
		if snap.DetectedID != "" {
			_, _ = s.ctx.DispatchUI("setMap", map[string]any{"mapId": snap.DetectedID})
		}
		_, _ = s.ctx.DispatchUI("ui_focus_camera", map[string]any{
			"cx":   snap.PlayerXKm,
			"cz":   snap.PlayerZKm,
			"zoom": 2.4,
		})
	}
	if boolArg(args, "compact", false) {
		enemyAir := make([]model.LiveObj, 0)
		for _, o := range snap.Objects {
			if o.Side != "enemy" {
				continue
			}
			if o.Category == "air" || o.Category == "fighter" || o.Category == "bomber" || o.Category == "heli" || o.Category == "aircraft" || o.Type == "aircraft" {
				enemyAir = append(enemyAir, o)
			}
		}
		recentFeed := snap.HudFeed
		if len(recentFeed) > 20 {
			recentFeed = recentFeed[len(recentFeed)-20:]
		}
		return map[string]any{
			"connected":        snap.Connected,
			"inMatch":          snap.InMatch,
			"hudClockSec":      snap.HudClockSec,
			"detectedMapId":    snap.DetectedID,
			"detectedMapName":  snap.DetectedMapName,
			"detectedMirror":   snap.DetectedMirror,
			"detectedMyTeam":   snap.DetectedMyTeam,
			"playerCraft":      snap.PlayerCraft,
			"playerXKm":        snap.PlayerXKm,
			"playerZKm":        snap.PlayerZKm,
			"altM":             snap.AltM,
			"iasKmh":           snap.IASKmh,
			"tasKmh":           snap.TASKmh,
			"mach":             snap.Mach,
			"headingDeg":       snap.HeadingDeg,
			"climbMs":          snap.ClimbMs,
			"fuelKg":           snap.FuelKg,
			"spi":              snap.SPI,
			"samSystemSummary": snap.SamSystemSummary,
			"samStatuses":      snap.SamStatuses,
			"samRotations":     snap.SamRotations,
			"aewStatuses":      snap.AewStatuses,
			"aewKillsTotal":    snap.AewKillsTotal,
			"hotSams":          snap.HotSams,
			"recentHudFeed":    recentFeed,
			"liveDeaths":       snap.LiveDeaths,
			"nearestBandit":    snap.NearestBandit,
			"enemyCounts":      snap.EnemyCounts,
			"enemyAircraft":    enemyAir,
			"updatedAt":        snap.UpdatedAt,
			"logSessionId":     snap.LogSessionID,
			"resumedSession":   snap.ResumedSession,
		}, nil
	}
	return snap, nil
}

func (s *Server) toolLiveLogs(args map[string]any) (any, error) {
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action", "status")))
	if action == "" {
		action = "status"
	}

	if s.ctx.BridgeURL != "" {
		base := strings.TrimRight(s.ctx.BridgeURL, "/")
		client := &http.Client{Timeout: 5 * time.Second}
		doJSON := func(method, path string, body any) (any, error) {
			var rdr io.Reader
			if body != nil {
				b, err := json.Marshal(body)
				if err != nil {
					return nil, err
				}
				rdr = bytes.NewReader(b)
			}
			req, err := http.NewRequest(method, base+path, rdr)
			if err != nil {
				return nil, err
			}
			if body != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := client.Do(req)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
				return nil, fmt.Errorf("bridge %s %s failed (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(msg)))
			}
			var out any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return nil, err
			}
			return out, nil
		}

		switch action {
		case "status":
			return doJSON(http.MethodGet, "/api/live/logs", nil)
		case "configure":
			payload := map[string]any{}
			if _, ok := args["enabled"]; ok {
				payload["enabled"] = boolArg(args, "enabled", true)
			}
			if _, ok := args["maxMB"]; ok {
				payload["maxMB"] = intArg(args, "maxMB", live8111.DefaultLogMaxMB)
			}
			return doJSON(http.MethodPost, "/api/live/logs/config", payload)
		case "read":
			sessID := strArg(args, "sessionId", "active")
			if sessID == "" {
				sessID = "active"
			}
			q := url.Values{}
			if _, ok := args["limit"]; ok {
				q.Set("limit", fmt.Sprintf("%d", intArg(args, "limit", 100)))
			}
			if boolArg(args, "onlyHud", false) {
				q.Set("onlyHud", "true")
			}
			if _, ok := args["tail"]; ok {
				q.Set("tail", fmt.Sprintf("%v", boolArg(args, "tail", true)))
			}
			p := "/api/live/logs/sessions/" + url.PathEscape(sessID)
			if qs := q.Encode(); qs != "" {
				p += "?" + qs
			}
			return doJSON(http.MethodGet, p, nil)
		case "delete":
			sessID := strArg(args, "sessionId", "")
			if sessID == "" {
				return nil, fmt.Errorf("sessionId is required for delete")
			}
			return doJSON(http.MethodDelete, "/api/live/logs/sessions/"+url.PathEscape(sessID), nil)
		case "clear":
			return doJSON(http.MethodPost, "/api/live/logs/clear", map[string]any{})
		default:
			return nil, fmt.Errorf("unknown action %q (expected status|configure|read|delete|clear)", action)
		}
	}

	if s.ctx.Live == nil || s.ctx.Live.LogStore() == nil {
		return nil, fmt.Errorf("live 8111 log store unavailable")
	}
	ls := s.ctx.Live.LogStore()
	switch action {
	case "status":
		return ls.Status(), nil
	case "configure":
		var en *bool
		var maxMB *int
		if _, ok := args["enabled"]; ok {
			v := boolArg(args, "enabled", true)
			en = &v
		}
		if _, ok := args["maxMB"]; ok {
			v := intArg(args, "maxMB", live8111.DefaultLogMaxMB)
			maxMB = &v
		}
		return ls.UpdateConfig(en, maxMB, nil)
	case "read":
		sessID := strArg(args, "sessionId", "active")
		limit := intArg(args, "limit", 100)
		onlyHud := boolArg(args, "onlyHud", false)
		tail := boolArg(args, "tail", true)
		meta, records, err := ls.ReadSessionRecords(sessID, limit, onlyHud, tail)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"meta":    meta,
			"count":   len(records),
			"records": records,
		}, nil
	case "delete":
		sessID := strArg(args, "sessionId", "")
		if sessID == "" {
			return nil, fmt.Errorf("sessionId is required for delete")
		}
		if err := ls.DeleteSession(sessID); err != nil {
			return nil, err
		}
		return ls.Status(), nil
	case "clear":
		if err := ls.ClearAll(); err != nil {
			return nil, err
		}
		return ls.Status(), nil
	default:
		return nil, fmt.Errorf("unknown action %q (expected status|configure|read|delete|clear)", action)
	}
}

// --- Schema Definitions for All 26 MCP Tools ---

func (s *Server) toolDefinitions() []toolDef {
	return []toolDef{
		{
			Name:        "replays_discover",
			Description: "Auto-discover War Thunder replay folders (AppData, Steam, Documents, drives) and scan/list Air RB and Nuclear Escalation .wrpl files.",
			InputSchema: objSchema(map[string]any{
				"mode":        strProp("Filter by 'all', 'nuclear_escalation', 'air_rb', or 'other'"),
				"limit":       intProp("Maximum replays to return (default 30)"),
				"rescan":      boolProp("Force fresh filesystem rescan"),
				"pendingOnly": boolProp("Only return replays queued for AI analysis"),
			}),
		},
		{
			Name:        "replay_poll_pending",
			Description: "Poll newly finished or user-requested replays waiting for external AI debrief analysis, optionally returning the compact tactical briefing packet for the newest queued replay.",
			InputSchema: objSchema(map[string]any{
				"includeTopPacket": boolProp("Include aiBriefingPacket for newest pending replay (default true)"),
			}),
		},
		{
			Name:        "replay_publish_analysis",
			Description: "Publish a deep War Thunder tactical AI debrief for a replay (persisted to <id>.ai.json), automatically updating Replay Studio's AI Debrief tab, timeline annotations, and replay-scoped custom map overlays.",
			InputSchema: objSchema(map[string]any{
				"replayId":      strProp("Replay id (required)"),
				"author":        strProp("External AI label e.g. 'Claude Opus · MCP' or 'Gemini · MCP'"),
				"grade":         strProp("Short grade badge e.g. 'A-', 'B+', 'S'"),
				"headline":      strProp("Concise one-line tactical verdict"),
				"summary":       strProp("Detailed markdown tactical debrief"),
				"keyTakeaways":  arrProp("Bullet list of highest-impact lessons"),
				"phases":        arrProp("Chronological phases: [{title, startSec, endSec, summary, focusX, focusZ}]"),
				"deathReviews":  arrProp("Death audits: [{timeSec, killer, weapon, cause, fix, x, z}]"),
				"enemyIntel":    arrProp("Enemy MVPs: [{name, role, strategy, counter}]"),
				"nextMatchPlan": arrProp("Actionable checklist for the next sortie"),
				"annotations":   arrProp("Timeline pins: [{id, tSec, label, color, kind, x, z, note}]"),
				"layers":        arrProp("Custom replay-scoped map layers: [{id, name, visible, opacity, shapes:[...]}]"),
				"openInUI":      boolProp("Open Replay Studio with the published debrief live (default true)"),
			}),
		},
		{
			Name:        "replay_decode",
			Description: "Decode a War Thunder .wrpl replay (Air RB or Nuclear Escalation) extracting all 32 players, tracks, kills, ordnance releases, nukes, player coaching review, and enemy strategy analysis. Pass id='latest', 'latest_ne', 'latest_arb', an id, or file path.",
			InputSchema: objSchema(map[string]any{
				"id":          strProp("Replay id, file path, 'latest', 'latest_ne', or 'latest_arb'"),
				"focusPlayer": strProp("Optional player nickname override (auto-detects local replay author by default)"),
				"force":       boolProp("Bypass decoded JSON cache"),
				"openInUI":    boolProp("Automatically open the decoded replay in the live Replay Studio UI (default true)"),
			}),
		},
		{
			Name:        "replay_get_summary",
			Description: "Get player match summary, final stats, nukes, awards, chat, top scoreboard, coaching notes, persisted AI analysis, and a compact aiBriefingPacket (sorties, kills, deaths, enemy MVPs, hotspots) ready for deep AI analysis.",
			InputSchema: objSchema(map[string]any{
				"id":            strProp("Replay id, 'latest', 'latest_ne', or 'latest_arb'"),
				"focusPlayer":   strProp("Optional player nickname"),
				"includePacket": boolProp("Include compact aiBriefingPacket (default true)"),
			}),
		},
		{
			Name:        "replay_query_events",
			Description: "Query & filter replay kills, ordnance releases (bombs, LD-10, B61, Kh-59ME, JSOW, Fox-3), damage reports, or chat by player, weapon, category, or time window.",
			InputSchema: objSchema(map[string]any{
				"id":       strProp("Replay id or 'latest'"),
				"kind":     strProp("'kills' | 'ordnance' | 'damages' | 'chat'"),
				"player":   strProp("Filter substring on player name"),
				"weapon":   strProp("Filter substring on weapon identifier"),
				"category": strProp("For kills: 'air' | 'ground' | 'sam' | 'naval' | 'nuke'"),
				"startSec": numProp("Start timestamp seconds"),
				"endSec":   numProp("End timestamp seconds"),
				"limit":    intProp("Max events (default 80)"),
			}),
		},
		{
			Name:        "replay_compare_trends",
			Description: "Aggregate multi-match performance progression (win rate, score/min, death causes, altitude traps, weapon totals, BVR ranges) across recent matches.",
			InputSchema: objSchema(map[string]any{
				"mode":     strProp("'all' | 'nuclear_escalation' | 'air_rb'"),
				"limit":    intProp("Number of recent matches to compare (default 12)"),
				"openInUI": boolProp("Switch the live UI to the Trends view"),
			}),
		},
		{
			Name:        "replay_enemy_analysis",
			Description: "Analyze the enemy team's top air/ground killers, spawn/climb corridors, peak altitude, BVR range, furball hotspots, and counter-tactics. Can draw hotspots live on the map.",
			InputSchema: objSchema(map[string]any{
				"id":          strProp("Replay id, 'latest', 'latest_ne', or 'latest_arb'"),
				"renderToMap": boolProp("Push furball hotspot heatmap layer to live UI (default true)"),
			}),
		},
		{
			Name:        "ne_get_map_intel",
			Description: "Get complete Nuclear Escalation tactical intel (SAM sites with 1.2km sub-unit blueprints, Crotale/Pantsir offsets, EWRs, ships & patrol routes, convoy lanes, bases, runways) from majorlier's dataset.",
			InputSchema: objSchema(map[string]any{
				"mapId":  strProp("'city' | 'archipelago' | 'kamchatka' | 'northern_islands'"),
				"mirror": boolProp("Use mirror/swapped team variant"),
			}),
		},
		{
			Name:        "ne_get_unit_specs",
			Description: "Query datamined radar/weapon parameters (target_channels, nominal/max range, AI engagement range, reload seconds, max speed) from unit_specs.json.",
			InputSchema: objSchema(map[string]any{
				"query": strProp("Search substring e.g. 'pantsir', 'samp', 'halsey', 'crotale', 'fujian'"),
			}),
		},
		{
			Name:        "ne_audit_threat_los",
			Description: "Pure deterministic 16-bit terrain & SAM physics probe: pass (x, z, altM) for point elevation/AGL/Grid/emitter exposure; pass from:[x,z,altM] & to:[x,z,altM] for sightline LOS + peak ridge + SHORAD crossings; pass waypoints ([[x,z]] or [{x,z,altM}]) for full multi-altitude route audit; or omit coords for full-map Threat LOS summary.",
			InputSchema: objSchema(map[string]any{
				"mapId":     strProp("'city' | 'archipelago' | 'kamchatka' | 'northern_islands'"),
				"mirror":    boolProp("Mirror layout"),
				"myTeam":    intProp("Friendly team: 1 (REDFOR) or 2 (BLUFOR)"),
				"altM":      numProp("Flight altitude in meters MSL (default 500)"),
				"x":         numProp("Single point X coordinate in km"),
				"z":         numProp("Single point Z coordinate in km"),
				"from":      arrProp("Segment start [xKm, zKm, altM?] for direct LOS raycast"),
				"to":        arrProp("Segment end [xKm, zKm, altM?] for direct LOS raycast"),
				"waypoints": arrProp("Array of [xKm, zKm] or {x, z, altM} waypoints to audit against active SAMs/Ships"),
				"killedIds": arrProp("Optional list of killed site keys to exclude from active threats"),
			}),
		},
		{
			Name:        "map_publish_route",
			Description: "Publish a tactical route and briefing authored by YOU (the external AI) onto the live 4K Tactical Map. WT-TAC intentionally does NOT generate routes with static heuristics — it preserves your exact coordinates/altitudes, enriches them with 16-bit terrain elevation, WT Grid-KP, headings, and runs deterministic SHORAD/LR-SAM/Ship LOS physics auditing so you can verify and refine.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mapId":           strProp("'city' | 'archipelago' | 'kamchatka' | 'northern_islands'"),
					"mirror":          boolProp("Mirror layout"),
					"myTeam":          intProp("1 (REDFOR) or 2 (BLUFOR)"),
					"title":           strProp("Concise mission title"),
					"summary":         strProp("Tactical rationale explaining ingress mask, launch box, and egress"),
					"aircraftId":      strProp("Optional BR 9.7+ aircraft ID from aircraft_catalog"),
					"aircraftName":    strProp("Optional display name override"),
					"loadoutLabel":    strProp("Chosen ordnance/loadout summary e.g. '6x AGM-65D + 2x AIM-9L'"),
					"spawnAfId":       strProp("Optional spawn airfield ID"),
					"targetKey":       strProp("Optional primary target site key"),
					"targetLabel":     strProp("Optional primary target label"),
					"targetXKm":       numProp("Optional target X in km"),
					"targetZKm":       numProp("Optional target Z in km"),
					"partnerLabel":    strProp("Optional secondary target label (for multi-target sorties)"),
					"partnerXKm":      numProp("Optional secondary target X in km"),
					"partnerZKm":      numProp("Optional secondary target Z in km"),
					"waypoints":       arrProp("Required ordered array of >=2 waypoints: {name, phase ('takeoff'|'ingress'|'popup'|'launch'|'egress'|'rtb'|'patrol'), x, z, altM, note}"),
					"weaponSpeedMs":   numProp("Optional average weapon speed in m/s for TOF calculation"),
					"recSpeedKmh":     numProp("Recommended dash/cruise speed in km/h"),
					"suitability":     strProp("'optimal' | 'viable' | 'high_risk'"),
					"suitabilityNote": strProp("Optional risk/suitability explanation"),
					"checklist":       arrProp("Array of concise cockpit checklist steps"),
					"killedIds":       arrProp("Already destroyed site keys excluded from threat audit"),
					"author":          strProp("External AI label e.g. 'Claude Opus · MCP' or 'Gemini · MCP'"),
					"renderToMap":     boolProp("Render published route live onto Tactical Map (default true)"),
				},
				"required": []string{"title", "waypoints"},
			},
		},
		{
			Name:        "aircraft_catalog",
			Description: "Search all 300+ BR 9.7+ War Thunder aircraft (with datamined BR, speeds, sensors [Radar/RWR/TGP/CCRP/CM], and ordnance capabilities) OR generate a tailored BR-bracket Air RB & Nuclear Escalation playbook for any specific jet.",
			InputSchema: objSchema(map[string]any{
				"aircraftId":  strProp("Specific aircraft ID or name (e.g. 'su_25sm3', 'F-5C', 'J-16') to get full specs + Air RB/NE playbook"),
				"query":       strProp("Search filter substring across aircraft name, ID, nation, or weapon"),
				"nation":      strProp("Optional nation filter: usa|ussr|germany|britain|japan|china|italy|france|sweden|israel"),
				"role":        strProp("Optional class: fighter|strike|bomber"),
				"capability":  strProp("Optional weapon capability filter: glide_gps|standoff_cruise|arm|agm_tactical|lgb|ashm|nuke|dumb_bombs|rockets|aam_arh|aam_sarh|aam_ir"),
				"minBr":       numProp("Minimum Battle Rating (default 9.7)"),
				"maxBr":       numProp("Maximum Battle Rating"),
				"limit":       intProp("Max results when listing (default 40)"),
				"selectInUI":  boolProp("Select this aircraft in the live UI Planner (when aircraftId is set)"),
				"loadoutKind": strProp("Optional loadout class to select when selectInUI=true"),
			}),
		},
		{
			Name:        "arb_strategize",
			Description: "Analyze an Air RB match (climb vectors, furball hotspots, BVR launch ranges, counter-flank trajectories) and push interactive Air RB overlays + widgets into the Replay Studio.",
			InputSchema: objSchema(map[string]any{
				"id":          strProp("Air RB replay id or 'latest_arb'"),
				"renderToMap": boolProp("Push Air RB strategy layers & widgets into UI (default true)"),
			}),
		},
		{
			Name:        "ne_mark_targets",
			Description: "Mark or unmark Nuclear Escalation enemy SAMs/bases/EWRs as killed so live Threat LOS and future routes dynamically open safe corridors.",
			InputSchema: objSchema(map[string]any{
				"op":         strProp("'kill' | 'revive' | 'set' | 'reset'"),
				"targetKeys": arrProp("List of site keys e.g. ['sams:s5', 'aews:r3']"),
			}),
		},
		{
			Name:        "ui_get_state",
			Description: "Read the complete live UI state (activeView, theme, map, camera, built-in layer toggles, replay playback state, custom agent layers, custom widgets, timeline annotations).",
			InputSchema: objSchema(map[string]any{}),
		},
		{
			Name:        "ui_configure",
			Description: "Fundamentally control the live web UI: switch views (tactical|replay|library|trends|live), theme (tacview|dark|light), map (city|archipelago|kamchatka|northern_islands|live_wt), mirror, team, toggle ANY built-in map layer (wtImg, topo, topoAlpha, roads, los, losAltM, sams, friendly, bases, aew, ships, convoys, rings, grid, padSplash, route, live8111), and customize live 8111 symbology & AWACS behavior (liveEnemyAirColor, liveEnemyAirShape, liveFriendlyAirColor, liveGroundEnemyColor, liveGroundShape, liveShowVectors, liveVectorLenPx, liveShowFriendlyGround, liveAutoSync, liveFollowPlayer, liveOwnshipRings, liveShowAA, liveShowWarehouses, liveShowStrongholds, liveShowShips, liveShowArmor).",
			InputSchema: objSchema(map[string]any{
				"activeView": strProp("'tactical' | 'replay' | 'library' | 'trends' | 'live'"),
				"theme":      strProp("'tacview' | 'dark' | 'light'"),
				"mapId":      strProp("'city' | 'archipelago' | 'kamchatka' | 'northern_islands' | 'live_wt'"),
				"mirror":     boolProp("Mirror variant"),
				"myTeam":     intProp("1 (REDFOR) or 2 (BLUFOR)"),
				"layers":     map[string]any{"type": "object", "description": "Any subset of LayerToggles fields including live 8111 AWACS controls: liveEnemyAirColor, liveEnemyAirShape ('jet'|'chevron'|'triangle'|'diamond'), liveFriendlyAirColor, liveGroundEnemyColor, liveGroundShape ('square'|'diamond'|'circle'), liveShowVectors, liveVectorLenPx (12..120), liveShowFriendlyGround, liveAutoSync, liveFollowPlayer, liveOwnshipRings, liveShowAA, liveShowWarehouses, liveShowStrongholds, liveShowShips, liveShowArmor"},
			}),
		},
		{
			Name:        "ui_focus_camera",
			Description: "Pan/zoom the live Tactical Map or Replay Canvas to exact world coordinates (cx, cz, zoom), follow a player ID, or snap directly onto any Nuclear Escalation targetKey.",
			InputSchema: objSchema(map[string]any{
				"cx":             numProp("World X in km"),
				"cz":             numProp("World Z in km"),
				"zoom":           numProp("Zoom factor (1.0 to 140.0)"),
				"followPlayerId": intProp("Player ID to follow (0 to clear)"),
				"targetKey":      strProp("Optional NE site key to snap directly onto"),
			}),
		},
		{
			Name:        "ui_control_replay",
			Description: "Control the live 32-player Replay Studio: load any replayId, switch 2D/3D Tacview & camera mode (orbit/chase/iso), play/pause, scrub currentTimeSec, set playback speed, focus a player track, filter by team, customize missile/munition ballistics display (all, player, lethal_all, lethal_me, lethal_enemy, off) and weapon types (arh, ir, sam, agm, bomb, nuke), toggle trails, labels, SAMs/rings, or hide/show players.",
			InputSchema: objSchema(map[string]any{
				"replayId":           strProp("Replay id to display"),
				"viewMode":           strProp("Replay viewport mode: '2d' (High-DPI AWACS) or '3d' (Tacview 3D)"),
				"camera3DMode":       strProp("3D camera preset: 'orbit' | 'chase' | 'iso'"),
				"elevScale":          numProp("3D terrain vertical exaggeration multiplier (0.5 to 8.0, default 2.5)"),
				"playing":            boolProp("Play or pause playback"),
				"currentTimeSec":     numProp("Scrub timeline to seconds"),
				"speed":              numProp("Playback multiplier (e.g. 1, 3, 5, 15, 30, 60)"),
				"focusPlayerId":      intProp("Player ID to highlight (0 to clear)"),
				"filterTeam":         intProp("0=All, 1=Team 1, 2=Team 2"),
				"showFullTrail":      boolProp("Show full match trails instead of trailing window"),
				"trailWindowSec":     intProp("Trail window seconds: 0 (off), 60, 90, 180, or -1 (full)"),
				"showLabels":         boolProp("Show aircraft callsigns"),
				"labelMode":          strProp("Label density: 'smart' | 'focus' | 'all' | 'off'"),
				"showOrdnance":       boolProp("Show ordnance/missile ballistics (sets munitionMode='all' or 'off')"),
				"munitionMode":       strProp("Granular munition filter: 'all' | 'player' | 'lethal_all' | 'lethal_me' | 'lethal_enemy' | 'off'"),
				"munitionTypes":      arrProp("Optional weapon filter: broad classes ('arh','ir','sam','agm','bomb','nuke') and/or specific missile types (e.g. 'aim_120d','aim_120c','r_77_1','mica_em','pl12a','pl15','meteor','5v55r','agm_154a1'). Empty = all."),
				"showBallisticArcs":  boolProp("Render curved 3D/2D missile ballistic trajectories & live flying warheads"),
				"showMunitionLabels": boolProp("Show weapon callout tags on active/lethal missiles"),
				"showKills":          boolProp("Show kill impact markers & sightlines"),
				"showNukes":          boolProp("Show nuclear bursts & blast waves"),
				"showSams":           boolProp("Show SAM batteries"),
				"showRings":          boolProp("Show enemy SAM/SHORAD threat rings & 3D domes"),
				"showHotspots":       boolProp("Show furball hotspots"),
				"hiddenPlayers":      arrProp("Array of player IDs to hide"),
				"openView":           boolProp("Ensure UI switches to 'replay' view (default true)"),
			}),
		},
		{
			Name:        "map_upsert_layer",
			Description: "Create or update a rich custom visual layer rendered live on the Tactical Map and Replay Canvas. Supports 'polyline' (with directional arrows & dashes), 'polygon', 'circle', 'sector' (radar/WEZ cone with headingDeg & spreadDeg), 'marker' (custom icons & tooltips), and 'heatmap'.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":      strProp("Unique layer ID e.g. 'agent_sead_plan'"),
					"name":    strProp("Human-readable layer title"),
					"visible": boolProp("Layer visibility (default true)"),
					"opacity": numProp("0.0 - 1.0 (default 1.0)"),
					"zIndex":  intProp("Draw order (higher draws on top, default 20)"),
					"scope":   strProp("Where to display layer: 'tactical' (default, Tactical Map only), 'replay' (Replay Studio only), or 'both'"),
					"shapes":  arrProp("Array of MapShape objects: {id, kind, label, color, fillColor, lineWidth, dashed, arrows, points:[[x,z],...], x, z, radiusKm, headingDeg, spreadDeg, intensity, icon, tooltip, timestampSec, jumpOnClick}"),
				},
				"required": []string{"id", "shapes"},
			},
		},
		{
			Name:        "map_manage_layers",
			Description: "Toggle visibility, opacity, z-order, delete a custom layer, or clear all agent layers ('clear_agent' / 'clear_all').",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"op":      strProp("'update' | 'delete' | 'clear_agent' | 'clear_all'"),
					"id":      strProp("Custom layer id"),
					"visible": boolProp("Visibility toggle"),
					"opacity": numProp("Opacity 0.0 - 1.0"),
					"zIndex":  intProp("Z-order"),
				},
				"required": []string{"op"},
			},
		},
		{
			Name:        "ui_upsert_widget",
			Description: "Inject or update a custom UI card inside the live Replay Studio / Tactical UI ('kpi_grid', 'chart', 'table', or 'markdown'). Table rows with 'timestampSec' or 'x, z' jump the map & replay timeline on click!",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":        strProp("Unique widget ID"),
					"title":     strProp("Card header title"),
					"type":      strProp("'kpi_grid' | 'chart' | 'table' | 'markdown'"),
					"placement": strProp("'sidebar' | 'drawer' | 'bottom'"),
					"order":     intProp("Sort order"),
					"data":      map[string]any{"description": "Widget payload: items[] for kpi_grid; kind+series[] for chart; columns[]+rows[] for table; content string for markdown"},
				},
				"required": []string{"id", "title", "type", "data"},
			},
		},
		{
			Name:        "ui_remove_widget",
			Description: "Remove one custom widget by id or clear all custom widgets (clearAll: true).",
			InputSchema: objSchema(map[string]any{
				"id":       strProp("Widget ID to remove"),
				"clearAll": boolProp("Clear all custom widgets"),
			}),
		},
		{
			Name:        "ui_set_timeline_annotations",
			Description: "Set, append, or clear clickable event markers on the Replay Studio scrubber bar.",
			InputSchema: objSchema(map[string]any{
				"mode":        strProp("'replace' | 'append' | 'clear'"),
				"annotations": arrProp("Array of {id, tSec, label, color, kind, x, z, note}"),
			}),
		},
		{
			Name:        "live_get_telemetry",
			Description: "Read live War Thunder telemetry from http://127.0.0.1:8111 (connected, inMatch, hudClockSec, map/mirror/team, ownship pos/alt/IAS/TAS/Mach/heading/fuel, live SPI/POI with distance to target, enemy SAM system attrition & per-site liveness, enemy AEW statuses, hot SAM events, nearest bandit, enemy counts, and spotted objects). Set compact=true for fast mobile/LLM answers without static ground object spam.",
			InputSchema: objSchema(map[string]any{
				"compact":  boolProp("Return compact live sitrep (SAM/AEW/SPI/bandit/enemy aircraft only, omitting static ground objects)"),
				"focusMap": boolProp("Switch map/camera to live player position if in a match"),
			}),
		},
		{
			Name:        "live_logs",
			Description: "Inspect, configure (editable rolling maxMB cap, default 750 MB, oldest deleted first), read raw NDJSON records, delete, or clear saved Port 8111 live telemetry logs used for mid-match restart recovery.",
			InputSchema: objSchema(map[string]any{
				"action":    strProp("'status' | 'configure' | 'read' | 'delete' | 'clear' (default 'status')"),
				"maxMB":     intProp("Rolling storage limit in MB (10 - 51200) for action='configure'"),
				"enabled":   boolProp("Enable or pause raw 8111 recording for action='configure'"),
				"sessionId": strProp("Session ID, 'active', or 'latest' for action='read' / 'delete'"),
				"onlyHud":   boolProp("When reading, return only records containing /hudmsg events"),
				"limit":     intProp("Maximum records to return for action='read' (default 100)"),
				"tail":      boolProp("Read from end (newest first window) for action='read' (default true)"),
			}),
		},
	}
}

// --- Helpers ---

func objSchema(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props}
}
func strProp(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func boolProp(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
func intProp(desc string) map[string]any  { return map[string]any{"type": "integer", "description": desc} }
func numProp(desc string) map[string]any  { return map[string]any{"type": "number", "description": desc} }
func arrProp(desc string) map[string]any  { return map[string]any{"type": "array", "description": desc} }

func strArg(m map[string]any, key, def string) string {
	if v, ok := m[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return def
}

func boolArg(m map[string]any, key string, def bool) bool {
	if v, ok := m[key]; ok && v != nil {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func intArg(m map[string]any, key string, def int) int {
	if v, ok := m[key]; ok && v != nil {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return def
}

func floatArg(m map[string]any, key string, def float64) float64 {
	if v, ok := m[key]; ok && v != nil {
		switch n := v.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		}
	}
	return def
}

func strSliceArg(m map[string]any, key string) []string {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch arr := v.(type) {
	case []string:
		return arr
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func toPoint2(v any) ([2]float64, bool) {
	switch a := v.(type) {
	case []any:
		if len(a) >= 2 {
			x, ok1 := asF(a[0])
			z, ok2 := asF(a[1])
			if ok1 && ok2 {
				return [2]float64{x, z}, true
			}
		}
	case map[string]any:
		x, ok1 := asF(a["x"])
		z, ok2 := asF(a["z"])
		if ok1 && ok2 {
			return [2]float64{x, z}, true
		}
	}
	return [2]float64{}, false
}

func asF(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func toJSONText(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func summarizeCall(name string, args map[string]any) string {
	parts := []string{}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(parts) >= 3 {
			break
		}
		v := args[k]
		switch x := v.(type) {
		case string:
			parts = append(parts, fmt.Sprintf("%s=%s", k, x))
		case bool, float64, int:
			parts = append(parts, fmt.Sprintf("%s=%v", k, x))
		}
	}
	if len(parts) == 0 {
		return name
	}
	return strings.Join(parts, ", ")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// DefaultCacheDir returns %LOCALAPPDATA%\wt-tac\cache (or temp fallback).
func DefaultCacheDir() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "wt-tac", "cache")
	}
	return filepath.Join(os.TempDir(), "wt-tac", "cache")
}
