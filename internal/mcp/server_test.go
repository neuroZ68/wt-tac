package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/strategy"
	"github.com/wttac/wt-tac/internal/uistate"
)

func TestMCPInitializeToolsAndLiveDispatch(t *testing.T) {
	assets := filepath.Join("..", "..", "assets", "nt-map")
	eng, err := strategy.NewEngine(assets)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	store := uistate.NewStore()
	appCtx := NewAppContext(t.TempDir(), assets, nil, 8787, eng, store, live8111.NewPoller(""))
	srv := NewServer(appCtx)

	// 1. Initialize & list all 23 tools (confirm ne_plan_mission removed & map_publish_route present)
	reqInit := rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "initialize"}
	resp := srv.handleRequest(&reqInit)
	if resp == nil || resp.Error != nil {
		t.Fatalf("initialize error: %+v", resp)
	}
	defs := srv.toolDefinitions()
	if len(defs) != 25 {
		t.Fatalf("expected 25 MCP tools, got %d", len(defs))
	}
	foundPublish := false
	foundPollPending := false
	foundPublishAnalysis := false
	for _, d := range defs {
		if d.Name == "ne_plan_mission" {
			t.Fatalf("ne_plan_mission should be removed in favor of external-AI map_publish_route")
		}
		if d.Name == "map_publish_route" {
			foundPublish = true
		}
		if d.Name == "replay_poll_pending" {
			foundPollPending = true
		}
		if d.Name == "replay_publish_analysis" {
			foundPublishAnalysis = true
		}
	}
	if !foundPublish || !foundPollPending || !foundPublishAnalysis {
		t.Fatalf("missing expected tools: map_publish_route=%v replay_poll_pending=%v replay_publish_analysis=%v",
			foundPublish, foundPollPending, foundPublishAnalysis)
	}

	// 1b. Query aircraft_catalog for A-10A / BR 9.7+ playbook
	acRes, acErr := srv.dispatchTool("aircraft_catalog", map[string]any{
		"aircraftId": "a_10a_late",
	})
	if acErr {
		t.Fatalf("aircraft_catalog playbook failed: %+v", acRes)
	}

	// 1c. Verify upgraded ne_audit_threat_los segment raycast
	losRes, losErr := srv.dispatchTool("ne_audit_threat_los", map[string]any{
		"mapId":  "city",
		"myTeam": 2,
		"from":   []any{42.0, -18.0, 500.0},
		"to":     []any{-14.0, 28.0, 20.0},
	})
	if losErr {
		t.Fatalf("ne_audit_threat_los segment raycast failed: %+v", losRes)
	}

	// 2. Call map_publish_route with renderToMap=true and verify live UIState update!
	res, isErr := srv.dispatchTool("map_publish_route", map[string]any{
		"mapId":       "city",
		"myTeam":      1,
		"title":       "AI Test Route",
		"targetLabel": "TPS-59 AEW #01",
		"targetXKm":   32.24,
		"targetZKm":   15.72,
		"aircraftId":  "j_16",
		"waypoints": []any{
			map[string]any{"name": "Spawn", "phase": "takeoff", "x": -45.0, "z": -35.0, "altM": 200},
			map[string]any{"name": "Stand-Off Box", "phase": "launch", "x": -4.0, "z": 12.0, "altM": 2800},
			map[string]any{"name": "RTB", "phase": "rtb", "x": -45.0, "z": -35.0, "altM": 500},
		},
		"renderToMap": true,
	})
	if isErr {
		t.Fatalf("map_publish_route failed: %+v", res)
	}
	st := store.Snapshot()
	if st.ActivePlan == nil || st.ActivePlan.TargetLabel == "" {
		t.Fatalf("expected ActivePlan to be set on UIState")
	}
	if len(st.CustomLayers) == 0 {
		t.Fatalf("expected CustomLayer to be pushed onto UIState")
	}

	// 3. Verify Streamable HTTP /mcp POST endpoint
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	hReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	hRec := httptest.NewRecorder()
	srv.HandleHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK || !strings.Contains(hRec.Body.String(), "map_upsert_layer") {
		t.Fatalf("HTTP /mcp tools/list failed: code=%d body=%s", hRec.Code, hRec.Body.String())
	}
}
