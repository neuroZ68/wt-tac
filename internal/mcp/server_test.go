package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/model"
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
	if len(defs) != 26 {
		t.Fatalf("expected 26 MCP tools, got %d", len(defs))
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

	// 4. Verify live_get_telemetry compact mode
	cRes, cErr := srv.CallTool("live_get_telemetry", map[string]any{"compact": true})
	if cErr {
		t.Fatalf("live_get_telemetry compact failed: %+v", cRes)
	}
	cMap, ok := cRes.(map[string]any)
	if !ok {
		t.Fatalf("expected map for compact live telemetry, got %T", cRes)
	}
	if _, has := cMap["enemyAircraft"]; !has {
		t.Fatalf("expected enemyAircraft key in compact live telemetry")
	}
	if _, has := cMap["objects"]; has {
		t.Fatalf("compact live telemetry must omit raw objects array")
	}

	// 5. Verify live_logs tool (status & configure)
	ls, lsErr := live8111.OpenLogStore(t.TempDir(), 0)
	if lsErr != nil {
		t.Fatalf("OpenLogStore failed: %v", lsErr)
	}
	defer ls.Close()
	appCtx.Live.AttachLogStore(ls)

	lRes, lErr := srv.CallTool("live_logs", map[string]any{"action": "status"})
	if lErr {
		t.Fatalf("live_logs status failed: %+v", lRes)
	}
	lSt, ok := lRes.(model.LiveLogStatus)
	if !ok || lSt.MaxMB != 750 {
		t.Fatalf("expected default 750 MB live log status, got %#v", lRes)
	}
	cfgRes, cfgErr := srv.CallTool("live_logs", map[string]any{"action": "configure", "maxMB": 500, "enabled": true})
	if cfgErr {
		t.Fatalf("live_logs configure failed: %+v", cfgRes)
	}
	if cfgSt, ok := cfgRes.(model.LiveLogStatus); !ok || cfgSt.MaxMB != 500 {
		t.Fatalf("expected updated 500 MB cap, got %#v", cfgRes)
	}
}

func TestMCPTransportsBatchAuthAndSSE(t *testing.T) {
	store := uistate.NewStore()
	appCtx := NewAppContext(t.TempDir(), "", nil, 8787, nil, store, live8111.NewPoller(""))
	srv := NewServer(appCtx)

	// Batch JSON-RPC POST
	batchBody := `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`
	bReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(batchBody))
	bRec := httptest.NewRecorder()
	srv.HandleHTTP(bRec, bReq)
	if bRec.Code != http.StatusOK {
		t.Fatalf("batch POST failed: code=%d body=%s", bRec.Code, bRec.Body.String())
	}
	var batchOut []map[string]any
	if err := json.Unmarshal(bRec.Body.Bytes(), &batchOut); err != nil || len(batchOut) != 2 {
		t.Fatalf("expected 2 batch responses, got err=%v body=%s", err, bRec.Body.String())
	}

	// GET /mcp with Accept: text/event-stream returns SSE stream
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer sseCancel()
	gReq := httptest.NewRequest(http.MethodGet, "/mcp", nil).WithContext(sseCtx)
	gReq.Header.Set("Accept", "text/event-stream")
	gRec := httptest.NewRecorder()
	srv.HandleHTTP(gRec, gReq)
	if gRec.Code != http.StatusOK || !strings.Contains(gRec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("GET /mcp SSE failed: code=%d ct=%q", gRec.Code, gRec.Header().Get("Content-Type"))
	}

	// Legacy /sse + /messages round-trip over real httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", srv.HandleSSE)
	mux.HandleFunc("/messages", srv.HandleSSEMessage)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	streamCtx, streamCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer streamCancel()
	sReq, _ := http.NewRequestWithContext(streamCtx, http.MethodGet, ts.URL+"/sse", nil)
	sResp, err := http.DefaultClient.Do(sReq)
	if err != nil {
		t.Fatalf("GET /sse failed: %v", err)
	}
	defer sResp.Body.Close()

	reader := bufio.NewReader(sResp.Body)
	var endpoint string
	for {
		line, rErr := reader.ReadString('\n')
		if rErr != nil {
			t.Fatalf("reading /sse endpoint event failed: %v", rErr)
		}
		if strings.HasPrefix(line, "data: ") {
			endpoint = strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			break
		}
	}
	if !strings.HasPrefix(endpoint, "/messages?sessionId=") {
		t.Fatalf("unexpected SSE endpoint: %q", endpoint)
	}

	pResp, err := http.Post(ts.URL+endpoint, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"ping"}`))
	if err != nil {
		t.Fatalf("POST /messages failed: %v", err)
	}
	_ = pResp.Body.Close()
	if pResp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted from /messages, got %d", pResp.StatusCode)
	}

	var gotMsg string
	for {
		line, rErr := reader.ReadString('\n')
		if rErr != nil {
			t.Fatalf("reading /sse message event failed: %v", rErr)
		}
		if strings.HasPrefix(line, "data: ") {
			gotMsg = strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			break
		}
	}
	if !strings.Contains(gotMsg, `"id":7`) {
		t.Fatalf("expected ping response id=7 on SSE stream, got %s", gotMsg)
	}

	// Optional Bearer token enforcement
	appCtx.AuthToken = "secret-ipad-token"
	unauthReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	unauthRec := httptest.NewRecorder()
	srv.HandleHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthRec.Code)
	}

	authReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	authReq.Header.Set("Authorization", "Bearer secret-ipad-token")
	authRec := httptest.NewRecorder()
	srv.HandleHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid bearer token, got %d", authRec.Code)
	}

	qReq := httptest.NewRequest(http.MethodPost, "/mcp?token=secret-ipad-token", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	qRec := httptest.NewRecorder()
	srv.HandleHTTP(qRec, qReq)
	if qRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid query token, got %d", qRec.Code)
	}
}
