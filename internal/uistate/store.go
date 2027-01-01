package uistate

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/wttac/wt-tac/internal/model"
)

// Store maintains the live UIState, CustomLayers, CustomWidgets, and TimelineAnnotations
// with thread-safe mutations and real-time WebSocket fan-out to connected browsers.
type Store struct {
	mu      sync.RWMutex
	state   model.UIState
	clients map[*wsClient]struct{}
	cMu     sync.Mutex
}

type wsClient struct {
	conn *websocket.Conn
	send chan []byte
}

func NewStore() *Store {
	return &Store{
		state: model.UIState{
			Version:    1,
			ActiveView: "tactical",
			Theme:      "tacview",
			MapID:      "city",
			Mirror:     false,
			MyTeam:     2,
			Camera: model.CameraState{
				CxKm: 0,
				CzKm: 15,
				Zoom: 1.25,
			},
			Layers: model.LayerToggles{
				SAMs:                   true,
				Friendly:               false,
				Bases:                  true,
				AEW:                    true,
				Ships:                  true,
				Convoys:                true,
				SAMRings:               true,
				WTImg:                  true,
				Topo:                   true,
				TopoAlpha:              0.55,
				Roads:                  true,
				LOS:                    false,
				LOSAltM:                1500,
				Grid:                   true,
				PadSplash:              true,
				Route:                  true,
				Live8111:               true,
				LiveEnemyAirColor:      "#ff2e97",
				LiveEnemyAirShape:      "jet",
				LiveFriendlyAirColor:   "#38bdf8",
				LiveGroundEnemyColor:   "#ea580c",
				LiveGroundShape:        "square",
				LiveShowVectors:        true,
				LiveVectorLenPx:        38,
				LiveShowFriendlyGround: false,
				LiveAutoSync:           true,
				LiveFollowPlayer:       false,
				LiveOwnshipRings:       true,
				LiveShowAA:             true,
				LiveShowWarehouses:     true,
				LiveShowStrongholds:    true,
				LiveShowShips:          true,
				LiveShowArmor:          true,
			},
			KilledIDs:     []string{},
			ActiveMission: model.MissionSead,
			ReplayControl: model.ReplayControlState{
				Speed:              15,
				ShowLabels:         true,
				ShowOrdnance:       true,
				ShowHotspots:       true,
				LabelMode:          "smart",
				TrailWindowSec:     90,
				ShowVectors:        true,
				ShowKills:          true,
				ShowNukes:          true,
				ShowSAMs:           true,
				ShowRings:          true,
				ShowAirfields:      true,
				ShowBases:          true,
				ShowGrid:           true,
				ShowTopo:           true,
				TopoAlpha:          0.45,
				ShowRoads:          true,
				ShowAiLayers:       true,
				MunitionMode:       "all",
				ShowBallisticArcs:  true,
				ShowMunitionLabels: true,
				ViewMode:           "2d",
				Camera3DMode:       "orbit",
				ElevScale:          2.5,
			},
			CustomLayers:        map[string]*model.CustomLayer{},
			CustomWidgets:       map[string]*model.CustomWidget{},
			TimelineAnnotations: []model.TimelineAnnotation{},
			MCPLog:              []model.MCPEvent{},
		},
		clients: map[*wsClient]struct{}{},
	}
}

// Snapshot returns a deep copy of the current UIState safe for JSON serialization.
func (s *Store) Snapshot() model.UIState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cloneLocked()
}

func (s *Store) cloneLocked() model.UIState {
	cp := s.state
	cp.KilledIDs = append([]string(nil), s.state.KilledIDs...)
	cp.TimelineAnnotations = append([]model.TimelineAnnotation(nil), s.state.TimelineAnnotations...)
	cp.MCPLog = append([]model.MCPEvent(nil), s.state.MCPLog...)
	if s.state.ReplayControl.HiddenPlayers != nil {
		cp.ReplayControl.HiddenPlayers = append([]uint64(nil), s.state.ReplayControl.HiddenPlayers...)
	}
	cp.CustomLayers = make(map[string]*model.CustomLayer, len(s.state.CustomLayers))
	for k, v := range s.state.CustomLayers {
		if v == nil {
			continue
		}
		vc := *v
		vc.Shapes = append([]model.MapShape(nil), v.Shapes...)
		cp.CustomLayers[k] = &vc
	}
	cp.CustomWidgets = make(map[string]*model.CustomWidget, len(s.state.CustomWidgets))
	maps.Copy(cp.CustomWidgets, s.state.CustomWidgets)
	return cp
}

// Mutate applies an atomic update to UIState, increments Version, and broadcasts state_sync.
func (s *Store) Mutate(fn func(*model.UIState)) model.UIState {
	s.mu.Lock()
	fn(&s.state)
	if s.state.CustomLayers == nil {
		s.state.CustomLayers = map[string]*model.CustomLayer{}
	}
	if s.state.CustomWidgets == nil {
		s.state.CustomWidgets = map[string]*model.CustomWidget{}
	}
	if s.state.KilledIDs == nil {
		s.state.KilledIDs = []string{}
	}
	if s.state.TimelineAnnotations == nil {
		s.state.TimelineAnnotations = []model.TimelineAnnotation{}
	}
	s.state.Version++
	snap := s.cloneLocked()
	s.mu.Unlock()

	s.Broadcast("state_sync", snap)
	return snap
}

func (s *Store) LogMCP(tool, summary string) {
	s.mu.Lock()
	ev := model.MCPEvent{
		Timestamp: time.Now().UnixMilli(),
		Tool:      tool,
		Summary:   summary,
	}
	s.state.MCPLog = append([]model.MCPEvent{ev}, s.state.MCPLog...)
	if len(s.state.MCPLog) > 40 {
		s.state.MCPLog = s.state.MCPLog[:40]
	}
	s.state.Version++
	snap := s.cloneLocked()
	s.mu.Unlock()
	s.Broadcast("state_sync", snap)
}

// AddWSClient registers a WebSocket connection and sends the initial state snapshot.
func (s *Store) AddWSClient(conn *websocket.Conn) {
	cl := &wsClient{
		conn: conn,
		send: make(chan []byte, 64),
	}
	s.cMu.Lock()
	s.clients[cl] = struct{}{}
	s.cMu.Unlock()

	// Send initial snapshot
	if b, err := json.Marshal(model.WSMessage{Type: "state_sync", Payload: s.Snapshot()}); err == nil {
		select {
		case cl.send <- b:
		default:
		}
	}

	// Writer goroutine
	go func() {
		defer func() {
			s.cMu.Lock()
			delete(s.clients, cl)
			s.cMu.Unlock()
			_ = conn.Close()
		}()
		for msg := range cl.send {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	// Reader goroutine handles client dispatches
	go func() {
		defer close(cl.send)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env struct {
				Type    string         `json:"type"`
				Payload map[string]any `json:"payload"`
			}
			if err := json.Unmarshal(data, &env); err != nil {
				continue
			}
			if env.Type == "dispatch" && env.Payload != nil {
				_, _ = s.DispatchMap(env.Payload)
			}
		}
	}()
}

// Broadcast sends a typed WSMessage to all connected browser clients.
func (s *Store) Broadcast(msgType string, payload any) {
	b, err := json.Marshal(model.WSMessage{Type: msgType, Payload: payload})
	if err != nil {
		return
	}
	s.cMu.Lock()
	defer s.cMu.Unlock()
	for cl := range s.clients {
		select {
		case cl.send <- b:
		default:
			// Drop slow client backlog rather than stalling server
		}
	}
}

// DispatchMap applies a generic action payload (from REST /api/ui/dispatch, WebSocket, or remote MCP bridge).
func (s *Store) DispatchMap(raw map[string]any) (model.UIState, error) {
	action, _ := raw["action"].(string)
	if action == "" {
		action, _ = raw["type"].(string)
	}
	payload := raw
	if sub, ok := raw["payload"].(map[string]any); ok && len(sub) > 0 {
		// Merge top-level and payload so both conventions work seamlessly
		merged := map[string]any{}
		maps.Copy(merged, raw)
		maps.Copy(merged, sub)
		payload = merged
	}

	if action == "" {
		return s.Snapshot(), fmt.Errorf("missing dispatch action")
	}

	snap := s.Mutate(func(st *model.UIState) {
		switch action {
		case "setView", "ui_configure":
			if v, ok := strField(payload, "activeView", "view"); ok {
				st.ActiveView = v
			}
			if v, ok := strField(payload, "theme"); ok {
				st.Theme = v
			}
			if v, ok := strField(payload, "mapId"); ok && v != "" {
				if v != st.MapID {
					st.SelectedAfID = ""
					st.SelectedTargetKey = ""
					st.ActivePlan = nil
				}
				st.MapID = v
			}
			if v, ok := boolField(payload, "mirror"); ok {
				if v != st.Mirror {
					st.SelectedAfID = ""
					st.SelectedTargetKey = ""
					st.ActivePlan = nil
				}
				st.Mirror = v
			}
			if v, ok := intField(payload, "myTeam"); ok && (v == 1 || v == 2) {
				if v != st.MyTeam {
					st.SelectedAfID = ""
					st.SelectedTargetKey = ""
					st.ActivePlan = nil
				}
				st.MyTeam = v
			}
			if lm, ok := payload["layers"].(map[string]any); ok {
				applyLayerMap(&st.Layers, lm)
			}
			if v, ok := strField(payload, "selectedAircraftId", "aircraftId"); ok {
				st.SelectedAircraftID = v
			}
			if v, ok := strField(payload, "selectedLoadout", "loadoutKind"); ok {
				st.SelectedLoadout = v
			}

		case "setTheme":
			if v, ok := strField(payload, "theme"); ok {
				st.Theme = v
			}

		case "setMap":
			prevMapID := st.MapID
			if v, ok := strField(payload, "mapId"); ok && v != "" {
				st.MapID = v
			}
			if v, ok := boolField(payload, "mirror"); ok {
				st.Mirror = v
			}
			if v, ok := intField(payload, "myTeam"); ok && (v == 1 || v == 2) {
				st.MyTeam = v
			}
			if rk, ok := boolField(payload, "resetKilled"); ok && rk {
				st.KilledIDs = []string{}
			}
			if rc, _ := boolField(payload, "resetCamera"); rc || (prevMapID != "" && st.MapID != prevMapID) {
				st.Camera = model.CameraState{CxKm: 0, CzKm: 0, Zoom: 1.05}
			}
			st.SelectedAfID = ""
			st.SelectedTargetKey = ""
			st.ActivePlan = nil

		case "toggleLayer":
			if lm, ok := payload["layers"].(map[string]any); ok {
				applyLayerMap(&st.Layers, lm)
			}
			if v, ok := strField(payload, "selectedAircraftId", "aircraftId"); ok {
				st.SelectedAircraftID = v
			}
			if v, ok := strField(payload, "selectedLoadout", "loadoutKind"); ok {
				st.SelectedLoadout = v
			} else if k, ok := strField(payload, "key"); ok {
				applyLayerMap(&st.Layers, map[string]any{k: payload["value"]})
			}

		case "setCamera", "ui_focus_camera":
			if v, ok := floatField(payload, "cx"); ok {
				st.Camera.CxKm = v
			}
			if v, ok := floatField(payload, "cz"); ok {
				st.Camera.CzKm = v
			}
			if v, ok := floatField(payload, "zoom"); ok && v > 0 {
				st.Camera.Zoom = v
			}
			if _, has := payload["followPlayerId"]; has {
				if v, ok := uintField(payload, "followPlayerId"); ok {
					st.Camera.FollowPlayerID = v
				} else {
					st.Camera.FollowPlayerID = 0
				}
			}

		case "toggleKilled":
			list, hasList := strSliceField(payload, "killedIds")
			k, _ := strField(payload, "key")
			if k == "" {
				if hasList {
					st.KilledIDs = list
				}
				break
			}
			// Change only this site: the sender's list may miss marks made on another device.
			dead, ok := boolField(payload, "dead")
			if !ok {
				if hasList {
					dead = slices.Contains(list, k)
				} else {
					dead = !slices.Contains(st.KilledIDs, k)
				}
			}
			out := make([]string, 0, len(st.KilledIDs)+1)
			for _, x := range st.KilledIDs {
				if x != k {
					out = append(out, x)
				}
			}
			if dead {
				out = append(out, k)
			}
			st.KilledIDs = out

		case "ne_mark_targets":
			act, _ := strField(payload, "op", "mode")
			if act == "" {
				act = "kill"
			}
			keys, _ := strSliceField(payload, "targetKeys", "killedIds", "keys")
			switch act {
			case "reset":
				st.KilledIDs = []string{}
			case "revive":
				drop := map[string]bool{}
				for _, k := range keys {
					drop[k] = true
				}
				out := make([]string, 0, len(st.KilledIDs))
				for _, k := range st.KilledIDs {
					if !drop[k] {
						out = append(out, k)
					}
				}
				st.KilledIDs = out
			case "set":
				st.KilledIDs = keys
			default: // "kill"
				have := map[string]bool{}
				for _, k := range st.KilledIDs {
					have[k] = true
				}
				for _, k := range keys {
					if !have[k] {
						st.KilledIDs = append(st.KilledIDs, k)
						have[k] = true
					}
				}
			}

		case "selectAirfield":
			if v, ok := strField(payload, "selectedAfId", "afId"); ok {
				st.SelectedAfID = v
			}

		case "selectTarget":
			if v, ok := strField(payload, "selectedTargetKey", "targetKey"); ok {
				st.SelectedTargetKey = v
			}

		case "selectAircraft":
			if v, ok := strField(payload, "selectedAircraftId", "aircraftId"); ok {
				st.SelectedAircraftID = v
			}
			if v, ok := strField(payload, "selectedLoadout", "loadoutKind"); ok {
				st.SelectedLoadout = v
			}

		case "setActiveMission":
			if v, ok := strField(payload, "activeMission", "mission"); ok {
				st.ActiveMission = model.MissionType(v)
			}

		case "runPlan", "setActivePlan":
			if v, ok := strField(payload, "activeMission", "mission"); ok {
				st.ActiveMission = model.MissionType(v)
			}
			if v, ok := strField(payload, "selectedAircraftId", "aircraftId"); ok {
				st.SelectedAircraftID = v
			}
			if v, ok := strField(payload, "selectedLoadout", "loadoutKind"); ok {
				st.SelectedLoadout = v
			}
			if rawPlan, ok := payload["activePlan"]; ok {
				if rawPlan == nil {
					st.ActivePlan = nil
				} else if b, err := json.Marshal(rawPlan); err == nil {
					var plan model.RoutePlan
					if json.Unmarshal(b, &plan) == nil && plan.ID != "" {
						st.ActivePlan = &plan
						st.ActiveMission = plan.Mission
					}
				}
			}

		case "map_upsert_layer":
			var layer model.CustomLayer
			var raw any = payload
			hasExplicitVis := false
			if v, ok := payload["layer"]; ok && v != nil {
				raw = v
				if lmap, isMap := v.(map[string]any); isMap {
					_, hasExplicitVis = lmap["visible"]
				} else {
					hasExplicitVis = true
				}
			} else {
				_, hasExplicitVis = payload["visible"]
			}
			if b, err := json.Marshal(raw); err == nil {
				if json.Unmarshal(b, &layer) == nil && layer.ID != "" {
					if layer.Name == "" {
						layer.Name = layer.ID
					}
					if !hasExplicitVis {
						layer.Visible = true
					}
					if layer.Opacity <= 0 {
						layer.Opacity = 1.0
					}
					if layer.Author == "" {
						layer.Author = "mcp-agent"
					}
					layer.UpdatedAt = time.Now().UnixMilli()
					st.CustomLayers[layer.ID] = &layer
				}
			}

		case "toggleCustomLayer":
			if id, ok := strField(payload, "id"); ok {
				if l, exists := st.CustomLayers[id]; exists {
					if v, ok := boolField(payload, "visible"); ok {
						l.Visible = v
					}
					if v, ok := floatField(payload, "opacity"); ok {
						l.Opacity = v
					}
					l.UpdatedAt = time.Now().UnixMilli()
				}
			}

		case "removeCustomLayer":
			if id, ok := strField(payload, "id"); ok {
				delete(st.CustomLayers, id)
			}

		case "map_manage_layers":
			op, _ := strField(payload, "op", "mode")
			id, _ := strField(payload, "id", "layerId")
			switch op {
			case "clear_all", "clear_agent":
				for k, l := range st.CustomLayers {
					if op == "clear_all" || l.Author != "system" {
						delete(st.CustomLayers, k)
					}
				}
			case "clear_replay":
				for k, l := range st.CustomLayers {
					if l.Scope == "replay" {
						delete(st.CustomLayers, k)
					}
				}
			case "delete", "remove":
				delete(st.CustomLayers, id)
			default: // update
				if l, exists := st.CustomLayers[id]; exists {
					if v, ok := boolField(payload, "visible"); ok {
						l.Visible = v
					}
					if v, ok := floatField(payload, "opacity"); ok {
						l.Opacity = v
					}
					if v, ok := intField(payload, "zIndex"); ok {
						l.ZIndex = v
					}
					l.UpdatedAt = time.Now().UnixMilli()
				}
			}

		case "ui_upsert_widget":
			var w model.CustomWidget
			var raw any = payload
			if v, ok := payload["widget"]; ok && v != nil {
				raw = v
			}
			if b, err := json.Marshal(raw); err == nil {
				if json.Unmarshal(b, &w) == nil && w.ID != "" {
					if w.Placement == "" {
						w.Placement = "sidebar"
					}
					if w.Type == "" {
						w.Type = "markdown"
					}
					w.UpdatedAt = time.Now().UnixMilli()
					st.CustomWidgets[w.ID] = &w
				}
			}

		case "ui_remove_widget":
			if all, ok := boolField(payload, "clearAll"); ok && all {
				st.CustomWidgets = map[string]*model.CustomWidget{}
			} else if id, ok := strField(payload, "id", "widgetId"); ok {
				delete(st.CustomWidgets, id)
			}

		case "clearPlan":
			st.ActivePlan = nil
			for k := range st.CustomLayers {
				if strings.HasPrefix(k, "strategy_") {
					delete(st.CustomLayers, k)
				}
			}

		case "clearAllWidgets":
			st.CustomWidgets = map[string]*model.CustomWidget{}

		case "ui_set_timeline_annotations":
			mode, _ := strField(payload, "mode")
			if mode == "clear" {
				st.TimelineAnnotations = []model.TimelineAnnotation{}
				break
			}
			if b, err := json.Marshal(payload["annotations"]); err == nil {
				var items []model.TimelineAnnotation
				if json.Unmarshal(b, &items) == nil {
					if mode == "append" {
						st.TimelineAnnotations = append(st.TimelineAnnotations, items...)
					} else {
						st.TimelineAnnotations = items
					}
				}
			}

		case "loadReplay", "setReplayControl", "ui_control_replay":
			rc := &st.ReplayControl
			if v, ok := strField(payload, "replayId"); ok {
				if v != "" && v != rc.ReplayID && action == "loadReplay" {
					for k, l := range st.CustomLayers {
						if l.Scope == "replay" {
							delete(st.CustomLayers, k)
						}
					}
					st.TimelineAnnotations = []model.TimelineAnnotation{}
				}
				rc.ReplayID = v
			}
			if v, ok := boolField(payload, "playing"); ok {
				rc.Playing = v
			}
			if v, ok := floatField(payload, "currentTimeSec"); ok {
				rc.CurrentTimeSec = v
			}
			if v, ok := floatField(payload, "speed"); ok && v > 0 {
				rc.Speed = v
			}
			if _, has := payload["focusPlayerId"]; has {
				if v, ok := uintField(payload, "focusPlayerId"); ok {
					rc.FocusPlayerID = v
				} else {
					rc.FocusPlayerID = 0
				}
			}
			if v, ok := intField(payload, "filterTeam"); ok {
				rc.FilterTeam = v
			}
			if v, ok := boolField(payload, "showFullTrail"); ok {
				rc.ShowFullTrail = v
				if v {
					rc.TrailWindowSec = -1
				} else if rc.TrailWindowSec == -1 {
					rc.TrailWindowSec = 90
				}
			}
			if v, ok := boolField(payload, "showLabels"); ok {
				rc.ShowLabels = v
				if !v {
					rc.LabelMode = "off"
				} else if rc.LabelMode == "off" || rc.LabelMode == "" {
					rc.LabelMode = "smart"
				}
			}
			if v, ok := strField(payload, "labelMode"); ok {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "smart", "focus", "all", "off":
					rc.LabelMode = strings.ToLower(strings.TrimSpace(v))
					rc.ShowLabels = rc.LabelMode != "off"
				}
			}
			if v, ok := intField(payload, "trailWindowSec"); ok {
				if v < -1 {
					v = -1
				}
				rc.TrailWindowSec = v
				rc.ShowFullTrail = v == -1
			}
			if v, ok := boolField(payload, "showVectors"); ok {
				rc.ShowVectors = v
			}
			if v, ok := boolField(payload, "showKills"); ok {
				rc.ShowKills = v
			}
			if v, ok := boolField(payload, "showNukes"); ok {
				rc.ShowNukes = v
			}
			if v, ok := boolField(payload, "showSams"); ok {
				rc.ShowSAMs = v
			}
			if v, ok := boolField(payload, "showRings"); ok {
				rc.ShowRings = v
			}
			if v, ok := boolField(payload, "showAirfields"); ok {
				rc.ShowAirfields = v
			}
			if v, ok := boolField(payload, "showBases"); ok {
				rc.ShowBases = v
			}
			if v, ok := boolField(payload, "showGrid"); ok {
				rc.ShowGrid = v
			}
			if v, ok := boolField(payload, "showTopo"); ok {
				rc.ShowTopo = v
			}
			if v, ok := floatField(payload, "topoAlpha"); ok {
				if v < 0 {
					v = 0
				} else if v > 1 {
					v = 1
				}
				rc.TopoAlpha = v
			}
			if v, ok := boolField(payload, "showRoads"); ok {
				rc.ShowRoads = v
			}
			if v, ok := boolField(payload, "showAiLayers"); ok {
				rc.ShowAiLayers = v
			}
			if v, ok := boolField(payload, "showOrdnance"); ok {
				rc.ShowOrdnance = v
				if !v {
					rc.MunitionMode = "off"
				} else if rc.MunitionMode == "" || rc.MunitionMode == "off" {
					rc.MunitionMode = "all"
				}
			}
			if v, ok := strField(payload, "munitionMode"); ok {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "all", "player", "lethal_all", "lethal_me", "lethal_enemy", "off":
					rc.MunitionMode = strings.ToLower(strings.TrimSpace(v))
					rc.ShowOrdnance = rc.MunitionMode != "off"
				}
			}
			if rawTypes, has := payload["munitionTypes"]; has {
				if b, err := json.Marshal(rawTypes); err == nil {
					var arr []string
					if json.Unmarshal(b, &arr) == nil {
						cleaned := make([]string, 0, len(arr))
						seen := make(map[string]bool, len(arr))
						for _, t := range arr {
							lt := strings.ToLower(strings.TrimSpace(t))
							if lt == "" || len(lt) > 48 || seen[lt] {
								continue
							}
							// Accept broad classes (arh/ir/sam/agm/bomb/nuke) AND specific missile slugs (aim_120d, r_77_1, mica_em, pl15, 5v55r, etc.)
							valid := true
							for _, ch := range lt {
								if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' || ch == ' ') {
									valid = false
									break
								}
							}
							if valid {
								seen[lt] = true
								cleaned = append(cleaned, lt)
							}
						}
						rc.MunitionTypes = cleaned
					}
				}
			}
			if v, ok := boolField(payload, "showBallisticArcs"); ok {
				rc.ShowBallisticArcs = v
			}
			if v, ok := boolField(payload, "showMunitionLabels"); ok {
				rc.ShowMunitionLabels = v
			}
			if v, ok := strField(payload, "viewMode"); ok {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "2d", "3d":
					rc.ViewMode = strings.ToLower(strings.TrimSpace(v))
				}
			}
			if v, ok := strField(payload, "camera3DMode"); ok {
				switch strings.ToLower(strings.TrimSpace(v)) {
				case "orbit", "chase", "iso":
					rc.Camera3DMode = strings.ToLower(strings.TrimSpace(v))
				}
			}
			if v, ok := floatField(payload, "elevScale"); ok {
				if v >= 0.5 && v <= 8.0 {
					rc.ElevScale = v
				}
			}
			if v, ok := boolField(payload, "showHotspots"); ok {
				rc.ShowHotspots = v
			}
			if rawHidden, has := payload["hiddenPlayers"]; has {
				if b, err := json.Marshal(rawHidden); err == nil {
					var ids []uint64
					if json.Unmarshal(b, &ids) == nil {
						rc.HiddenPlayers = ids
					}
				}
			}

		case "log_mcp":
			tool, _ := strField(payload, "tool")
			sum, _ := strField(payload, "summary")
			if tool != "" {
				ev := model.MCPEvent{Timestamp: time.Now().UnixMilli(), Tool: tool, Summary: sum}
				st.MCPLog = append([]model.MCPEvent{ev}, st.MCPLog...)
				if len(st.MCPLog) > 40 {
					st.MCPLog = st.MCPLog[:40]
				}
			}
		}
	})
	if toast, ok := payload["toast"].(map[string]any); ok {
		s.Broadcast("toast", toast)
	}
	return snap, nil
}

func applyLayerMap(dst *model.LayerToggles, lm map[string]any) {
	if v, ok := boolField(lm, "sams"); ok {
		dst.SAMs = v
	}
	if v, ok := boolField(lm, "friendly"); ok {
		dst.Friendly = v
	}
	if v, ok := boolField(lm, "bases"); ok {
		dst.Bases = v
	}
	if v, ok := boolField(lm, "aew"); ok {
		dst.AEW = v
	}
	if v, ok := boolField(lm, "ships"); ok {
		dst.Ships = v
	}
	if v, ok := boolField(lm, "convoys"); ok {
		dst.Convoys = v
	}
	if v, ok := boolField(lm, "rings"); ok {
		dst.SAMRings = v
	}
	if v, ok := boolField(lm, "wtImg"); ok {
		dst.WTImg = v
	}
	if v, ok := boolField(lm, "topo"); ok {
		dst.Topo = v
	}
	if v, ok := floatField(lm, "topoAlpha"); ok {
		dst.TopoAlpha = v
	}
	if v, ok := boolField(lm, "roads"); ok {
		dst.Roads = v
	}
	if v, ok := boolField(lm, "los"); ok {
		dst.LOS = v
	}
	if v, ok := floatField(lm, "losAltM"); ok {
		dst.LOSAltM = v
	}
	if v, ok := boolField(lm, "grid"); ok {
		dst.Grid = v
	}
	if v, ok := boolField(lm, "padSplash"); ok {
		dst.PadSplash = v
	}
	if v, ok := boolField(lm, "route"); ok {
		dst.Route = v
	}
	if v, ok := boolField(lm, "live8111"); ok {
		dst.Live8111 = v
	}
	if v, ok := strField(lm, "liveEnemyAirColor"); ok && strings.TrimSpace(v) != "" {
		dst.LiveEnemyAirColor = strings.TrimSpace(v)
	}
	if v, ok := strField(lm, "liveEnemyAirShape"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "jet", "chevron", "triangle", "diamond":
			dst.LiveEnemyAirShape = strings.ToLower(strings.TrimSpace(v))
		}
	}
	if v, ok := strField(lm, "liveFriendlyAirColor"); ok && strings.TrimSpace(v) != "" {
		dst.LiveFriendlyAirColor = strings.TrimSpace(v)
	}
	if v, ok := strField(lm, "liveGroundEnemyColor"); ok && strings.TrimSpace(v) != "" {
		dst.LiveGroundEnemyColor = strings.TrimSpace(v)
	}
	if v, ok := strField(lm, "liveGroundShape"); ok {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "square", "diamond", "circle":
			dst.LiveGroundShape = strings.ToLower(strings.TrimSpace(v))
		}
	}
	if v, ok := boolField(lm, "liveShowVectors"); ok {
		dst.LiveShowVectors = v
	}
	if v, ok := floatField(lm, "liveVectorLenPx"); ok {
		if v < 12 {
			v = 12
		} else if v > 120 {
			v = 120
		}
		dst.LiveVectorLenPx = v
	}
	if v, ok := boolField(lm, "liveShowFriendlyGround"); ok {
		dst.LiveShowFriendlyGround = v
	}
	if v, ok := boolField(lm, "liveAutoSync"); ok {
		dst.LiveAutoSync = v
	}
	if v, ok := boolField(lm, "liveFollowPlayer"); ok {
		dst.LiveFollowPlayer = v
	}
	if v, ok := boolField(lm, "liveOwnshipRings"); ok {
		dst.LiveOwnshipRings = v
	}
	if v, ok := boolField(lm, "liveShowAA"); ok {
		dst.LiveShowAA = v
	}
	if v, ok := boolField(lm, "liveShowWarehouses"); ok {
		dst.LiveShowWarehouses = v
	}
	if v, ok := boolField(lm, "liveShowStrongholds"); ok {
		dst.LiveShowStrongholds = v
	}
	if v, ok := boolField(lm, "liveShowShips"); ok {
		dst.LiveShowShips = v
	}
	if v, ok := boolField(lm, "liveShowArmor"); ok {
		dst.LiveShowArmor = v
	}
}

func strField(m map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				return s, true
			}
		}
	}
	return "", false
}

func boolField(m map[string]any, keys ...string) (bool, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if b, ok := v.(bool); ok {
				return b, true
			}
		}
	}
	return false, false
}

func intField(m map[string]any, keys ...string) (int, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				return int(n), true
			case int:
				return n, true
			case int64:
				return int(n), true
			}
		}
	}
	return 0, false
}

func uintField(m map[string]any, keys ...string) (uint64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				return uint64(n), true
			case int:
				return uint64(n), true
			case uint64:
				return n, true
			}
		}
	}
	return 0, false
}

func floatField(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				return n, true
			case int:
				return float64(n), true
			}
		}
	}
	return 0, false
}

func strSliceField(m map[string]any, keys ...string) ([]string, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch arr := v.(type) {
			case []string:
				return arr, true
			case []any:
				out := make([]string, 0, len(arr))
				for _, x := range arr {
					if s, ok := x.(string); ok {
						out = append(out, s)
					}
				}
				return out, true
			}
		}
	}
	return nil, false
}
