package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/mcp"
	"github.com/wttac/wt-tac/internal/uistate"
)

func TestRankNetworkCandidatesPrioritizesLAN(t *testing.T) {
	ranked := RankNetworkCandidates([]ifaceCandidate{
		{iface: "vEthernet (WSL (Hyper-V firewall))", ip: "172.27.16.1"},
		{iface: "Radmin VPN", ip: "26.70.109.104"},
		{iface: "Ethernet", ip: "10.0.0.78"},
		{iface: "Tailscale", ip: "100.88.12.34"},
	}, 8787)

	if len(ranked) != 4 {
		t.Fatalf("expected 4 addresses, got %d", len(ranked))
	}
	if ranked[0].IP != "10.0.0.78" || ranked[0].Kind != "lan" || !ranked[0].Recommended {
		t.Fatalf("expected Ethernet LAN 10.0.0.78 to rank #1, got %+v", ranked[0])
	}
	if ranked[0].McpURL != "http://10.0.0.78:8787/mcp" || ranked[0].SseURL != "http://10.0.0.78:8787/sse" {
		t.Fatalf("unexpected MCP/SSE URLs: %+v", ranked[0])
	}
	if ranked[len(ranked)-1].Kind != "virtual" {
		t.Fatalf("expected virtual WSL switch to rank last, got %+v", ranked[len(ranked)-1])
	}
}

func TestNetworkAndBriefingAndAIConfigHandlers(t *testing.T) {
	store := uistate.NewStore()
	appCtx := mcp.NewAppContext(t.TempDir(), "", nil, 8787, nil, store, live8111.NewPoller(""))
	appCtx.BindHost = "0.0.0.0"
	mcpSrv := mcp.NewServer(appCtx)
	h := NewHandler(appCtx, mcpSrv)

	// /api/network
	nReq := httptest.NewRequest(http.MethodGet, "/api/network", nil)
	nRec := httptest.NewRecorder()
	h.ServeHTTP(nRec, nReq)
	if nRec.Code != http.StatusOK {
		t.Fatalf("/api/network status=%d body=%s", nRec.Code, nRec.Body.String())
	}
	var ni NetworkInfo
	if err := json.Unmarshal(nRec.Body.Bytes(), &ni); err != nil {
		t.Fatalf("decode NetworkInfo: %v", err)
	}
	if !ni.LanEnabled || ni.Port != 8787 {
		t.Fatalf("unexpected NetworkInfo: %+v", ni)
	}

	// /api/live/briefing
	bReq := httptest.NewRequest(http.MethodGet, "/api/live/briefing", nil)
	bRec := httptest.NewRecorder()
	h.ServeHTTP(bRec, bReq)
	if bRec.Code != http.StatusOK {
		t.Fatalf("/api/live/briefing status=%d", bRec.Code)
	}
	var br map[string]any
	if err := json.Unmarshal(bRec.Body.Bytes(), &br); err != nil {
		t.Fatalf("decode briefing: %v", err)
	}
	if txt, _ := br["summaryText"].(string); txt == "" {
		t.Fatalf("expected non-empty summaryText in briefing: %+v", br)
	}

	// CORS preflight on /api/network
	oReq := httptest.NewRequest(http.MethodOptions, "/api/network", nil)
	oRec := httptest.NewRecorder()
	h.ServeHTTP(oRec, oReq)
	if oRec.Code != http.StatusNoContent || oRec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("CORS preflight failed: code=%d allow=%q", oRec.Code, oRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// /api/ai/config masks saved key
	_, err := saveAIConfig(appCtx, aiConfigUpdate{
		Provider: strPtr("openrouter"),
		APIKey:   strPtr("sk-or-v1-supersecret1234"),
	})
	if err != nil {
		t.Fatalf("saveAIConfig: %v", err)
	}
	cReq := httptest.NewRequest(http.MethodGet, "/api/ai/config", nil)
	cRec := httptest.NewRecorder()
	h.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusOK {
		t.Fatalf("/api/ai/config status=%d", cRec.Code)
	}
	body := cRec.Body.String()
	if !containsStr(body, `"hasApiKey":true`) || containsStr(body, "supersecret") {
		t.Fatalf("expected masked key without plaintext secret, got %s", body)
	}
}

func strPtr(s string) *string { return &s }

func containsStr(hay, needle string) bool {
	return len(hay) >= len(needle) && (hay == needle || indexStr(hay, needle) >= 0)
}

func indexStr(hay, needle string) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		if hay[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
