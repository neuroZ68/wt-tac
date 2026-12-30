package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wttac/wt-tac/internal/live8111"
	"github.com/wttac/wt-tac/internal/mcp"
	"github.com/wttac/wt-tac/internal/model"
	"github.com/wttac/wt-tac/internal/uistate"
)

func TestLiveLogsRESTAPI(t *testing.T) {
	dir := t.TempDir()
	ls, err := live8111.OpenLogStore(dir, 0)
	if err != nil {
		t.Fatalf("OpenLogStore failed: %v", err)
	}
	defer ls.Close()

	sessID, err := ls.StartSession(time.Now(), "city", "South Eastern City", false, 2, "f_15ex")
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if err := ls.AppendRecord(live8111.RawPollRecord{
		Seq:    1,
		TsMs:   time.Now().UnixMilli(),
		Kind:   "tick",
		MapID:  "city",
		HudMsg: json.RawMessage(`{"events":[],"damage":[{"id":1,"msg":"test","time":10}]}`),
	}, model.LiveLogSessionMeta{MapID: "city", Craft: "f_15ex"}); err != nil {
		t.Fatalf("AppendRecord failed: %v", err)
	}

	live := live8111.NewPoller("http://127.0.0.1:1")
	live.AttachLogStore(ls)
	appCtx := mcp.NewAppContext(t.TempDir(), "", nil, 8787, nil, uistate.NewStore(), live)
	handler := NewHandler(appCtx, mcp.NewServer(appCtx))

	// 1. GET /api/live/logs
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/live/logs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/live/logs status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var st model.LiveLogStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status failed: %v", err)
	}
	if st.MaxMB != 750 || st.SessionCount != 1 {
		t.Fatalf("unexpected status: %+v", st)
	}

	// 2. POST /api/live/logs/config (invalid)
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, httptest.NewRequest(http.MethodPost, "/api/live/logs/config", bytes.NewBufferString(`{"maxMB":1}`)))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for maxMB=1, got %d", badRec.Code)
	}

	// 3. POST /api/live/logs/config (valid)
	cfgRec := httptest.NewRecorder()
	handler.ServeHTTP(cfgRec, httptest.NewRequest(http.MethodPost, "/api/live/logs/config", bytes.NewBufferString(`{"maxMB":500,"enabled":true}`)))
	if cfgRec.Code != http.StatusOK || !strings.Contains(cfgRec.Body.String(), `"maxMB":500`) {
		t.Fatalf("config update failed: code=%d body=%s", cfgRec.Code, cfgRec.Body.String())
	}

	// 4. GET /api/live/logs/sessions/<id>
	readRec := httptest.NewRecorder()
	handler.ServeHTTP(readRec, httptest.NewRequest(http.MethodGet, "/api/live/logs/sessions/"+sessID+"?onlyHud=true&limit=10", nil))
	if readRec.Code != http.StatusOK || !strings.Contains(readRec.Body.String(), `"count":1`) {
		t.Fatalf("read session failed: code=%d body=%s", readRec.Code, readRec.Body.String())
	}

	// 5. GET /api/live/logs/sessions/<id>/download
	dlRec := httptest.NewRecorder()
	handler.ServeHTTP(dlRec, httptest.NewRequest(http.MethodGet, "/api/live/logs/sessions/"+sessID+"/download", nil))
	if dlRec.Code != http.StatusOK || !strings.Contains(dlRec.Header().Get("Content-Type"), "application/x-ndjson") || !strings.Contains(dlRec.Body.String(), `"seq":1`) {
		t.Fatalf("download failed: code=%d ct=%q body=%s", dlRec.Code, dlRec.Header().Get("Content-Type"), dlRec.Body.String())
	}

	// 6. Path traversal rejection
	travRec := httptest.NewRecorder()
	handler.ServeHTTP(travRec, httptest.NewRequest(http.MethodDelete, "/api/live/logs/sessions/..%2Fconfig.json", nil))
	if travRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on traversal delete, got %d", travRec.Code)
	}

	// 7. DELETE /api/live/logs/sessions/<id>
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/live/logs/sessions/"+sessID, nil))
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"sessionCount":0`) {
		t.Fatalf("delete session failed: code=%d body=%s", delRec.Code, delRec.Body.String())
	}
}
