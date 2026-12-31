package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wttac/wt-tac/internal/mcp"
	"github.com/wttac/wt-tac/internal/model"
)

// AIConfig persists the PC-side LLM provider settings for the in-app iPad/desktop AI Co-Pilot.
type AIConfig struct {
	Provider string `json:"provider"` // "openrouter" | "openai" | "anthropic" | "ollama" | "custom"
	BaseURL  string `json:"baseUrl"`
	Model    string `json:"model"`
	APIKey   string `json:"apiKey,omitempty"`
}

// AIConfigPublic is returned to clients with the API key masked.
type AIConfigPublic struct {
	Provider      string `json:"provider"`
	BaseURL       string `json:"baseUrl"`
	Model         string `json:"model"`
	HasAPIKey     bool   `json:"hasApiKey"`
	APIKeyPreview string `json:"apiKeyPreview,omitempty"`
	Source        string `json:"source"` // "saved" | "env" | "none"
}

type aiConfigUpdate struct {
	Provider    *string `json:"provider"`
	BaseURL     *string `json:"baseUrl"`
	Model       *string `json:"model"`
	APIKey      *string `json:"apiKey"`
	ClearAPIKey bool    `json:"clearApiKey"`
}

type aiChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiChatToolCallLog struct {
	Tool    string `json:"tool"`
	Summary string `json:"summary"`
	IsError bool   `json:"isError"`
}

type aiChatRequest struct {
	Messages           []aiChatMessage `json:"messages"`
	IncludeLiveContext *bool           `json:"includeLiveContext"`
}

type aiChatResponse struct {
	Reply     string              `json:"reply"`
	ToolCalls []aiChatToolCallLog `json:"toolCalls"`
	Model     string              `json:"model"`
	Provider  string              `json:"provider"`
}

var (
	aiCfgMu sync.Mutex

	curatedCoPilotTools = map[string]bool{
		"live_get_telemetry":  true,
		"ne_get_map_intel":    true,
		"ne_audit_threat_los": true,
		"ne_get_unit_specs":   true,
		"aircraft_catalog":    true,
		"map_publish_route":   true,
		"map_upsert_layer":    true,
		"ne_mark_targets":     true,
		"ui_focus_camera":     true,
		"ui_configure":        true,
		"replays_discover":    true,
		"replay_get_summary":  true,
	}
)

func aiConfigPath(ctx *mcp.AppContext) string {
	if ctx == nil || strings.TrimSpace(ctx.CacheDir) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(ctx.CacheDir), "ai_config.json")
}

func defaultProviderSettings(provider string) (baseURL, modelName string) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "openai":
		return "https://api.openai.com/v1", "gpt-4.1-mini"
	case "anthropic":
		return "https://api.anthropic.com/v1", "claude-sonnet-4-20250514"
	case "ollama":
		return "http://127.0.0.1:11434/v1", "qwen2.5:14b"
	case "openrouter":
		return "https://openrouter.ai/api/v1", "google/gemini-2.5-flash"
	default:
		return "https://openrouter.ai/api/v1", "google/gemini-2.5-flash"
	}
}

func loadAIConfig(ctx *mcp.AppContext) (AIConfig, string) {
	aiCfgMu.Lock()
	defer aiCfgMu.Unlock()

	var cfg AIConfig
	source := "none"
	if p := aiConfigPath(ctx); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			if json.Unmarshal(raw, &cfg) == nil && (cfg.Provider != "" || cfg.BaseURL != "" || cfg.APIKey != "") {
				source = "saved"
			}
		}
	}

	if cfg.Provider == "" {
		if envP := strings.TrimSpace(os.Getenv("WT_TAC_AI_PROVIDER")); envP != "" {
			cfg.Provider = strings.ToLower(envP)
		} else if os.Getenv("OPENROUTER_API_KEY") != "" {
			cfg.Provider = "openrouter"
		} else if os.Getenv("OPENAI_API_KEY") != "" {
			cfg.Provider = "openai"
		} else if os.Getenv("ANTHROPIC_API_KEY") != "" {
			cfg.Provider = "anthropic"
		} else {
			cfg.Provider = "openrouter"
		}
	}

	defBase, defModel := defaultProviderSettings(cfg.Provider)
	if cfg.BaseURL == "" {
		if envBase := strings.TrimSpace(os.Getenv("WT_TAC_AI_BASE_URL")); envBase != "" {
			cfg.BaseURL = envBase
		} else {
			cfg.BaseURL = defBase
		}
	}
	if cfg.Model == "" {
		if envModel := strings.TrimSpace(os.Getenv("WT_TAC_AI_MODEL")); envModel != "" {
			cfg.Model = envModel
		} else {
			cfg.Model = defModel
		}
	}
	if cfg.APIKey == "" {
		for _, envKey := range []string{"OPENROUTER_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY"} {
			if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
				// Match preferred env key for chosen provider when possible
				if (cfg.Provider == "openrouter" && envKey == "OPENROUTER_API_KEY") ||
					(cfg.Provider == "openai" && envKey == "OPENAI_API_KEY") ||
					(cfg.Provider == "anthropic" && envKey == "ANTHROPIC_API_KEY") {
					cfg.APIKey = v
					if source == "none" {
						source = "env"
					}
					break
				}
			}
		}
		if cfg.APIKey == "" && cfg.Provider != "ollama" {
			for _, envKey := range []string{"OPENROUTER_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY"} {
				if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
					cfg.APIKey = v
					if source == "none" {
						source = "env"
					}
					break
				}
			}
		}
	}
	return cfg, source
}

func saveAIConfig(ctx *mcp.AppContext, upd aiConfigUpdate) (AIConfigPublic, error) {
	cur, _ := loadAIConfig(ctx)

	aiCfgMu.Lock()
	defer aiCfgMu.Unlock()

	p := aiConfigPath(ctx)
	if p == "" {
		return AIConfigPublic{}, fmt.Errorf("cache directory not configured")
	}

	var disk AIConfig
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &disk)
	}
	if disk.Provider == "" {
		disk.Provider = cur.Provider
	}
	if upd.Provider != nil && strings.TrimSpace(*upd.Provider) != "" {
		disk.Provider = strings.ToLower(strings.TrimSpace(*upd.Provider))
		defBase, defModel := defaultProviderSettings(disk.Provider)
		if upd.BaseURL == nil {
			disk.BaseURL = defBase
		}
		if upd.Model == nil {
			disk.Model = defModel
		}
	}
	if upd.BaseURL != nil {
		disk.BaseURL = strings.TrimSpace(*upd.BaseURL)
	}
	if upd.Model != nil {
		disk.Model = strings.TrimSpace(*upd.Model)
	}
	if upd.ClearAPIKey {
		disk.APIKey = ""
	} else if upd.APIKey != nil && strings.TrimSpace(*upd.APIKey) != "" {
		disk.APIKey = strings.TrimSpace(*upd.APIKey)
	}

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return AIConfigPublic{}, err
	}
	b, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return AIConfigPublic{}, err
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return AIConfigPublic{}, err
	}
	return maskAIConfig(disk, "saved"), nil
}

func maskAIConfig(cfg AIConfig, source string) AIConfigPublic {
	preview := ""
	if cfg.APIKey != "" {
		if len(cfg.APIKey) > 8 {
			preview = cfg.APIKey[:4] + "..." + cfg.APIKey[len(cfg.APIKey)-4:]
		} else {
			preview = "****"
		}
	}
	defBase, defModel := defaultProviderSettings(cfg.Provider)
	base := cfg.BaseURL
	if base == "" {
		base = defBase
	}
	mdl := cfg.Model
	if mdl == "" {
		mdl = defModel
	}
	return AIConfigPublic{
		Provider:      cfg.Provider,
		BaseURL:       base,
		Model:         mdl,
		HasAPIKey:     cfg.APIKey != "",
		APIKeyPreview: preview,
		Source:        source,
	}
}

// BuildLiveBriefing produces a zero-key deterministic tactical sitrep suitable for iPad quick-tap and Siri/Apple Shortcuts.
func BuildLiveBriefing(ctx *mcp.AppContext) map[string]any {
	var snap model.LiveState
	if ctx != nil && ctx.Live != nil {
		snap = ctx.Live.Snapshot()
	}
	uiMap := ""
	uiTeam := 0
	if ctx != nil && ctx.Store != nil {
		u := ctx.Store.Snapshot()
		uiMap = u.MapID
		uiTeam = u.MyTeam
	}

	if !snap.Connected {
		return map[string]any{
			"connected":   false,
			"inMatch":     false,
			"summaryText": "War Thunder port 8111 is offline. Launch a match on your PC to enable live telemetry, SAM liveness tracking, and SPI guidance.",
			"updatedAt":   snap.UpdatedAt,
		}
	}
	if !snap.InMatch {
		return map[string]any{
			"connected":   true,
			"inMatch":     false,
			"summaryText": "Connected to War Thunder (currently in Hangar). Live sitrep will populate automatically once you spawn into a match.",
			"updatedAt":   snap.UpdatedAt,
		}
	}

	mapName := snap.DetectedMapName
	if mapName == "" {
		mapName = snap.DetectedID
	}
	if mapName == "" {
		mapName = uiMap
	}
	teamStr := "Team ?"
	if snap.DetectedMyTeam == 1 || (snap.DetectedMyTeam == 0 && uiTeam == 1) {
		teamStr = "REDFOR"
	} else if snap.DetectedMyTeam == 2 || (snap.DetectedMyTeam == 0 && uiTeam == 2) {
		teamStr = "BLUFOR"
	}

	lines := []string{}
	clockStr := ""
	if snap.HudClockSec > 0 {
		clockStr = fmt.Sprintf(" @ %02d:%02d", snap.HudClockSec/60, snap.HudClockSec%60)
	}
	craft := strings.ReplaceAll(snap.PlayerCraft, "_", "-")
	if craft == "" {
		craft = "Aircraft"
	}
	lines = append(lines, fmt.Sprintf("%s (%s)%s — %s at %.0fm, Mach %.2f, HDG %03d°.",
		mapName, teamStr, clockStr, craft, snap.AltM, snap.Mach, int(snap.HeadingDeg)))

	if len(snap.SamSystemSummary) > 0 {
		parts := make([]string, 0, len(snap.SamSystemSummary))
		for _, sy := range snap.SamSystemSummary {
			if sy.RadarsTotal > 0 {
				if sy.RadarsRemaining == 0 {
					parts = append(parts, fmt.Sprintf("%s 0/%dR ALL DEAD", sy.System, sy.RadarsTotal))
				} else {
					extra := ""
					if sy.UnattributedRadarsKilled > 0 {
						extra = fmt.Sprintf(" (%d unpinned)", sy.UnattributedRadarsKilled)
					}
					parts = append(parts, fmt.Sprintf("%s %d/%dR alive%s", sy.System, sy.RadarsRemaining, sy.RadarsTotal, extra))
				}
			} else {
				parts = append(parts, fmt.Sprintf("%s (%dH/%dD)", sy.System, sy.HotCount, sy.DeadCount))
			}
		}
		lines = append(lines, "Enemy SAMs: "+strings.Join(parts, "; ")+".")
	}

	hotSites := make([]model.LiveSamStatus, 0)
	for _, st := range snap.SamStatuses {
		if st.Status == "hot" {
			hotSites = append(hotSites, st)
		}
	}
	sort.Slice(hotSites, func(i, j int) bool {
		if hotSites[i].Kills != hotSites[j].Kills {
			return hotSites[i].Kills > hotSites[j].Kills
		}
		return hotSites[i].SiteLabel < hotSites[j].SiteLabel
	})
	if len(hotSites) > 0 {
		top := hotSites[0]
		lbl := fmt.Sprintf("%s (%s, %d kills)", top.SiteLabel, top.Grid, top.Kills)
		if len(hotSites) > 1 {
			lbl += fmt.Sprintf(" +%d more hot", len(hotSites)-1)
		}
		lines = append(lines, "HOT threat: "+lbl+".")
	}

	if len(snap.SamRotations) > 0 {
		lockedNames := make([]string, 0, len(snap.SamRotations))
		for _, rot := range snap.SamRotations {
			if rot.Locked {
				lbl := rot.SiteLabel
				if lbl == "" {
					lbl = rot.SiteKey
				}
				lockedNames = append(lockedNames, fmt.Sprintf("%s (%.0f°)", lbl, rot.DeltaDeg))
			}
		}
		sort.Strings(lockedNames)
		if len(lockedNames) > 0 {
			lines = append(lines, "Rotation-locked SAM pads (exact radar coords ready): "+strings.Join(lockedNames, ", ")+".")
		}
	}

	if len(snap.AewStatuses) > 0 {
		alive, dead := 0, 0
		for _, a := range snap.AewStatuses {
			if a.Status == "dead" {
				dead++
			} else {
				alive++
			}
		}
		lines = append(lines, fmt.Sprintf("Enemy AEW radars: %d active, %d destroyed.", alive, dead))
	}

	if snap.NearestBandit != nil {
		b := snap.NearestBandit
		lines = append(lines, fmt.Sprintf("Nearest bandit: BRG %03d° / %.1f km.", int(b.BearingDeg), b.RangeKm))
	}

	if snap.SPI != nil {
		spi := snap.SPI
		if spi.TargetLabel != "" && spi.DistM <= 1500 {
			lines = append(lines, fmt.Sprintf("SPI locked near %s %s: %.0fm %s (%s).",
				spi.TargetLabel, spi.SubLabel, spi.DistM, spi.BearingCard, spi.Quality))
		} else if spi.Grid != "" {
			lines = append(lines, fmt.Sprintf("SPI placed at %s.", spi.Grid))
		}
	}

	return map[string]any{
		"connected":        true,
		"inMatch":          true,
		"detectedMapId":    snap.DetectedID,
		"detectedMapName":  mapName,
		"detectedMyTeam":   snap.DetectedMyTeam,
		"hudClockSec":      snap.HudClockSec,
		"playerCraft":      snap.PlayerCraft,
		"altM":             snap.AltM,
		"mach":             snap.Mach,
		"headingDeg":       snap.HeadingDeg,
		"samSystemSummary": snap.SamSystemSummary,
		"hotSams":          hotSites,
		"aewStatuses":      snap.AewStatuses,
		"nearestBandit":    snap.NearestBandit,
		"spi":              snap.SPI,
		"enemyCounts":      snap.EnemyCounts,
		"summaryText":      strings.Join(lines, " "),
		"updatedAt":        snap.UpdatedAt,
	}
}

func buildCoPilotSystemPrompt(ctx *mcp.AppContext, includeLive bool) string {
	var sb strings.Builder
	sb.WriteString("You are WT-TAC Co-Pilot, a concise tactical War Thunder AWACS assistant running directly inside the player's PC-hosted WT-TAC suite (often viewed on a mobile device or second screen beside the cockpit).\n")
	sb.WriteString("You have direct access to WT-TAC's live MCP tools to inspect port 8111 telemetry, Nuclear Escalation maps, SAM blueprints, 16-bit terrain LOS, unit specs, BR 9.7+ aircraft, replays, and to draw routes/layers or move the tactical map camera.\n")
	sb.WriteString("Keep answers crisp, scannable, and tactical for fast mid-flight reading. When asked about SAM liveness, be honest about global radar counts vs unpinned teammate kills. Never invent coordinates — always query tools first.\n")
	if includeLive && ctx != nil && ctx.Live != nil {
		brief := BuildLiveBriefing(ctx)
		if b, err := json.Marshal(brief); err == nil {
			sb.WriteString("\nCurrent live telemetry snapshot:\n")
			sb.Write(b)
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func runAIChat(rCtx context.Context, appCtx *mcp.AppContext, mcpSrv *mcp.Server, req aiChatRequest) (aiChatResponse, error) {
	cfg, _ := loadAIConfig(appCtx)
	if cfg.Provider != "ollama" && strings.TrimSpace(cfg.APIKey) == "" {
		return aiChatResponse{}, fmt.Errorf("no AI API key configured. Open Co-Pilot Settings to add an OpenRouter, OpenAI, Anthropic, or local Ollama configuration (or use Instant Sitrep with zero API keys)")
	}
	if len(req.Messages) == 0 {
		return aiChatResponse{}, fmt.Errorf("at least one message is required")
	}

	includeLive := true
	if req.IncludeLiveContext != nil {
		includeLive = *req.IncludeLiveContext
	}
	systemPrompt := buildCoPilotSystemPrompt(appCtx, includeLive)

	rawTools := mcpSrv.ToolDefinitionsForLLM()
	tools := make([]map[string]any, 0, len(curatedCoPilotTools))
	for _, t := range rawTools {
		if name, _ := t["name"].(string); curatedCoPilotTools[name] {
			tools = append(tools, t)
		}
	}

	if cfg.Provider == "anthropic" {
		return runAnthropicChat(rCtx, cfg, systemPrompt, req.Messages, tools, mcpSrv)
	}
	return runOpenAICompatChat(rCtx, cfg, systemPrompt, req.Messages, tools, mcpSrv)
}

func summarizeToolArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, 3)
	for _, k := range keys {
		if len(parts) >= 3 {
			break
		}
		v := args[k]
		switch x := v.(type) {
		case string, bool, float64, int:
			parts = append(parts, fmt.Sprintf("%s=%v", k, x))
		}
	}
	return strings.Join(parts, ", ")
}

func marshalCompactToolResult(res any) string {
	b, err := json.Marshal(res)
	if err != nil {
		return fmt.Sprintf("%v", res)
	}
	const maxLen = 14000
	if len(b) > maxLen {
		return string(b[:maxLen]) + "...(truncated)"
	}
	return string(b)
}

func runOpenAICompatChat(rCtx context.Context, cfg AIConfig, systemPrompt string, userMsgs []aiChatMessage, tools []map[string]any, mcpSrv *mcp.Server) (aiChatResponse, error) {
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	oaiTools := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		oaiTools = append(oaiTools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        t["name"],
				"description": t["description"],
				"parameters":  t["inputSchema"],
			},
		})
	}

	msgs := make([]map[string]any, 0, len(userMsgs)+12)
	msgs = append(msgs, map[string]any{"role": "system", "content": systemPrompt})
	for _, m := range userMsgs {
		role := m.Role
		if role != "user" && role != "assistant" {
			continue
		}
		msgs = append(msgs, map[string]any{"role": role, "content": m.Content})
	}

	client := &http.Client{Timeout: 60 * time.Second}
	logs := []aiChatToolCallLog{}

	for round := 0; round < 6; round++ {
		payload := map[string]any{
			"model":    cfg.Model,
			"messages": msgs,
			"tools":    oaiTools,
		}
		bodyBytes, _ := json.Marshal(payload)
		httpReq, err := http.NewRequestWithContext(rCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return aiChatResponse{}, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		}
		if cfg.Provider == "openrouter" {
			httpReq.Header.Set("HTTP-Referer", "https://github.com/neuroZ68/wt-tac")
			httpReq.Header.Set("X-Title", "WT-TAC Tactical Co-Pilot")
		}

		resp, err := client.Do(httpReq)
		if err != nil {
			return aiChatResponse{}, fmt.Errorf("AI upstream error: %w", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		_ = resp.Body.Close()

		if resp.StatusCode >= 400 {
			return aiChatResponse{}, fmt.Errorf("AI provider HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}

		var parsed struct {
			Choices []struct {
				Message struct {
					Role      string `json:"role"`
					Content   any    `json:"content"`
					ToolCalls []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return aiChatResponse{}, fmt.Errorf("invalid AI response JSON: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return aiChatResponse{}, fmt.Errorf("AI provider returned no choices")
		}

		msg := parsed.Choices[0].Message
		if len(msg.ToolCalls) == 0 {
			replyText := ""
			if s, ok := msg.Content.(string); ok {
				replyText = s
			}
			return aiChatResponse{
				Reply:     strings.TrimSpace(replyText),
				ToolCalls: logs,
				Model:     cfg.Model,
				Provider:  cfg.Provider,
			}, nil
		}

		msgs = append(msgs, map[string]any{
			"role":       "assistant",
			"content":    msg.Content,
			"tool_calls": msg.ToolCalls,
		})

		for _, tc := range msg.ToolCalls {
			var args map[string]any
			if strings.TrimSpace(tc.Function.Arguments) != "" {
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			}
			if args == nil {
				args = map[string]any{}
			}
			res, isErr := mcpSrv.CallTool(tc.Function.Name, args)
			logs = append(logs, aiChatToolCallLog{
				Tool:    tc.Function.Name,
				Summary: summarizeToolArgs(args),
				IsError: isErr,
			})
			msgs = append(msgs, map[string]any{
				"role":         "tool",
				"tool_call_id": tc.ID,
				"content":      marshalCompactToolResult(res),
			})
		}
	}

	return aiChatResponse{
		Reply:     "Completed tactical tool lookups, but reached the maximum reasoning round limit. Try asking a more specific follow-up.",
		ToolCalls: logs,
		Model:     cfg.Model,
		Provider:  cfg.Provider,
	}, nil
}

func runAnthropicChat(rCtx context.Context, cfg AIConfig, systemPrompt string, userMsgs []aiChatMessage, tools []map[string]any, mcpSrv *mcp.Server) (aiChatResponse, error) {
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/messages"
	antTools := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		antTools = append(antTools, map[string]any{
			"name":         t["name"],
			"description":  t["description"],
			"input_schema": t["inputSchema"],
		})
	}

	msgs := make([]map[string]any, 0, len(userMsgs)+12)
	for _, m := range userMsgs {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		msgs = append(msgs, map[string]any{"role": m.Role, "content": m.Content})
	}

	client := &http.Client{Timeout: 60 * time.Second}
	logs := []aiChatToolCallLog{}

	for round := 0; round < 6; round++ {
		payload := map[string]any{
			"model":      cfg.Model,
			"max_tokens": 1200,
			"system":     systemPrompt,
			"messages":   msgs,
			"tools":      antTools,
		}
		bodyBytes, _ := json.Marshal(payload)
		httpReq, err := http.NewRequestWithContext(rCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return aiChatResponse{}, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("x-api-key", cfg.APIKey)
		httpReq.Header.Set("anthropic-version", "2023-06-01")

		resp, err := client.Do(httpReq)
		if err != nil {
			return aiChatResponse{}, fmt.Errorf("Anthropic upstream error: %w", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		_ = resp.Body.Close()

		if resp.StatusCode >= 400 {
			return aiChatResponse{}, fmt.Errorf("Anthropic HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}

		var parsed struct {
			Content []struct {
				Type  string         `json:"type"`
				Text  string         `json:"text,omitempty"`
				ID    string         `json:"id,omitempty"`
				Name  string         `json:"name,omitempty"`
				Input map[string]any `json:"input,omitempty"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return aiChatResponse{}, fmt.Errorf("invalid Anthropic response JSON: %w", err)
		}

		var textParts []string
		var toolResults []map[string]any
		for _, block := range parsed.Content {
			if block.Type == "text" && block.Text != "" {
				textParts = append(textParts, block.Text)
			}
			if block.Type == "tool_use" {
				args := block.Input
				if args == nil {
					args = map[string]any{}
				}
				res, isErr := mcpSrv.CallTool(block.Name, args)
				logs = append(logs, aiChatToolCallLog{
					Tool:    block.Name,
					Summary: summarizeToolArgs(args),
					IsError: isErr,
				})
				toolResults = append(toolResults, map[string]any{
					"type":        "tool_result",
					"tool_use_id": block.ID,
					"content":     marshalCompactToolResult(res),
					"is_error":    isErr,
				})
			}
		}

		if len(toolResults) == 0 {
			return aiChatResponse{
				Reply:     strings.TrimSpace(strings.Join(textParts, "\n")),
				ToolCalls: logs,
				Model:     cfg.Model,
				Provider:  cfg.Provider,
			}, nil
		}

		msgs = append(msgs, map[string]any{"role": "assistant", "content": parsed.Content})
		msgs = append(msgs, map[string]any{"role": "user", "content": toolResults})
	}

	return aiChatResponse{
		Reply:     "Completed tactical tool lookups, but reached the maximum reasoning round limit.",
		ToolCalls: logs,
		Model:     cfg.Model,
		Provider:  cfg.Provider,
	}, nil
}
