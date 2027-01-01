package uistate

import (
	"testing"

	"github.com/wttac/wt-tac/internal/model"
)

func TestDispatchStateMutationsAndCustomObjects(t *testing.T) {
	s := NewStore()
	snap := s.Snapshot()
	if snap.Theme != "tacview" || snap.MapID != "city" {
		t.Fatalf("unexpected defaults: %+v", snap)
	}

	snap, err := s.DispatchMap(map[string]any{
		"action":     "ui_configure",
		"activeView": "replay",
		"theme":      "dark",
		"mapId":      "kamchatka",
		"mirror":     true,
		"myTeam":     1,
		"layers": map[string]any{
			"los":     true,
			"losAltM": 450,
		},
	})
	if err != nil {
		t.Fatalf("ui_configure failed: %v", err)
	}
	if snap.ActiveView != "replay" || snap.Theme != "dark" || snap.MapID != "kamchatka" || !snap.Mirror || snap.MyTeam != 1 || !snap.Layers.LOS || snap.Layers.LOSAltM != 450 {
		t.Fatalf("unexpected ui_configure state: %+v", snap)
	}

	snap, err = s.DispatchMap(map[string]any{
		"action": "map_upsert_layer",
		"id":     "test_layer",
		"name":   "Agent Flanking Corridor",
		"shapes": []any{
			map[string]any{"id": "l1", "kind": "polyline", "color": "#22d3ee", "points": []any{[]float64{-20, 40}, []float64{30, 15}}},
		},
	})
	if err != nil || snap.CustomLayers["test_layer"] == nil || len(snap.CustomLayers["test_layer"].Shapes) != 1 {
		t.Fatalf("map_upsert_layer failed: err=%v layers=%+v", err, snap.CustomLayers)
	}

	// Verify typed struct wrapping under payload["layer"] and payload["widget"]
	snap, err = s.DispatchMap(map[string]any{
		"action": "map_upsert_layer",
		"payload": map[string]any{
			"layer": &model.CustomLayer{
				ID:      "typed_layer",
				Name:    "Typed Route Layer",
				Visible: false,
				Opacity: 0.85,
				Shapes: []model.MapShape{
					{ID: "s1", Kind: "circle", XKm: 10, ZKm: 20, RadiusKm: 12, Color: "#f43f5e"},
				},
			},
		},
	})
	if err != nil || snap.CustomLayers["typed_layer"] == nil || snap.CustomLayers["typed_layer"].Visible != false {
		t.Fatalf("typed struct map_upsert_layer failed: err=%v layers=%+v", err, snap.CustomLayers)
	}

	snap, err = s.DispatchMap(map[string]any{
		"action": "ui_upsert_widget",
		"id":     "w1",
		"title":  "Agent Scorecard",
		"type":   "kpi_grid",
		"data":   map[string]any{"items": []any{map[string]any{"label": "SPM", "value": "130"}}},
	})
	if err != nil || snap.CustomWidgets["w1"] == nil {
		t.Fatalf("ui_upsert_widget failed: err=%v widgets=%+v", err, snap.CustomWidgets)
	}

	snap, err = s.DispatchMap(map[string]any{
		"action": "ui_upsert_widget",
		"payload": map[string]any{
			"widget": &model.CustomWidget{
				ID:        "typed_widget",
				Title:     "Typed Brief",
				Type:      "markdown",
				Placement: "sidebar",
				Data:      map[string]any{"markdown": "Run complete"},
			},
		},
	})
	if err != nil || snap.CustomWidgets["typed_widget"] == nil {
		t.Fatalf("typed struct ui_upsert_widget failed: err=%v widgets=%+v", err, snap.CustomWidgets)
	}

	snap, err = s.DispatchMap(map[string]any{
		"action": "ui_set_timeline_annotations",
		"mode":   "replace",
		"annotations": []any{
			map[string]any{"id": "a1", "tSec": 2159, "label": "20-Kill Nuke", "kind": "nuke"},
		},
	})
	if err != nil || len(snap.TimelineAnnotations) != 1 {
		t.Fatalf("ui_set_timeline_annotations failed: err=%v ann=%+v", err, snap.TimelineAnnotations)
	}
}

func TestLive8111SymbologyConfigViaMCP(t *testing.T) {
	s := NewStore()
	def := s.Snapshot().Layers
	if def.LiveEnemyAirColor != "#ff2e97" || def.LiveEnemyAirShape != "jet" || def.LiveGroundShape != "square" || !def.LiveShowVectors || def.LiveVectorLenPx != 38 || def.LiveShowFriendlyGround {
		t.Fatalf("unexpected live 8111 defaults: %+v", def)
	}

	snap, err := s.DispatchMap(map[string]any{
		"action": "ui_configure",
		"layers": map[string]any{
			"liveEnemyAirColor":      "#f43f5e",
			"liveEnemyAirShape":      "chevron",
			"liveFriendlyAirColor":   "#22d3ee",
			"liveGroundEnemyColor":   "#d97706",
			"liveGroundShape":        "diamond",
			"liveShowVectors":        false,
			"liveVectorLenPx":        250, // clamped to 120
			"liveShowFriendlyGround": true,
		},
	})
	if err != nil {
		t.Fatalf("ui_configure live symbology failed: %v", err)
	}
	got := snap.Layers
	if got.LiveEnemyAirColor != "#f43f5e" || got.LiveEnemyAirShape != "chevron" || got.LiveFriendlyAirColor != "#22d3ee" || got.LiveGroundEnemyColor != "#d97706" || got.LiveGroundShape != "diamond" || got.LiveShowVectors || got.LiveVectorLenPx != 120 || !got.LiveShowFriendlyGround {
		t.Fatalf("unexpected live symbology after ui_configure: %+v", got)
	}

	// Verify invalid shapes are ignored and low vector lengths clamp to 12
	snap, err = s.DispatchMap(map[string]any{
		"action": "ui_configure",
		"layers": map[string]any{
			"liveEnemyAirShape": "invalid",
			"liveGroundShape":   "invalid",
			"liveVectorLenPx":   3,
		},
	})
	if err != nil {
		t.Fatalf("ui_configure invalid shape failed: %v", err)
	}
	got = snap.Layers
	if got.LiveEnemyAirShape != "chevron" || got.LiveGroundShape != "diamond" || got.LiveVectorLenPx != 12 {
		t.Fatalf("unexpected clamping/validation behavior: %+v", got)
	}
}

func TestReplayControlLayersAndLabels(t *testing.T) {
	s := NewStore()
	def := s.Snapshot().ReplayControl
	if def.LabelMode != "smart" || def.TrailWindowSec != 90 || !def.ShowVectors || !def.ShowRings || !def.ShowGrid || !def.ShowAiLayers {
		t.Fatalf("unexpected replay defaults: %+v", def)
	}

	snap, err := s.DispatchMap(map[string]any{
		"action":         "ui_control_replay",
		"labelMode":      "focus",
		"trailWindowSec": 180,
		"showVectors":    false,
		"showRings":      false,
		"showTopo":       true,
		"topoAlpha":      1.8, // clamps to 1
		"showRoads":      false,
		"showKills":      false,
		"showNukes":      false,
		"showSams":       false,
		"showAirfields":  false,
		"showBases":      false,
		"showGrid":       false,
		"showAiLayers":   false,
	})
	if err != nil {
		t.Fatalf("ui_control_replay failed: %v", err)
	}
	rc := snap.ReplayControl
	if rc.LabelMode != "focus" || !rc.ShowLabels || rc.TrailWindowSec != 180 || rc.ShowVectors || rc.ShowRings || rc.TopoAlpha != 1 || rc.ShowRoads || rc.ShowKills || rc.ShowNukes || rc.ShowSAMs || rc.ShowAirfields || rc.ShowBases || rc.ShowGrid || rc.ShowAiLayers {
		t.Fatalf("unexpected replay control state: %+v", rc)
	}
}

func TestLive8111AWACSTogglesAndResetKilled(t *testing.T) {
	s := NewStore()
	def := s.Snapshot().Layers
	if !def.LiveAutoSync || def.LiveFollowPlayer || !def.LiveOwnshipRings || !def.LiveShowAA || !def.LiveShowWarehouses || !def.LiveShowStrongholds || !def.LiveShowShips || !def.LiveShowArmor {
		t.Fatalf("unexpected live AWACS defaults: %+v", def)
	}
	snap, err := s.DispatchMap(map[string]any{
		"action": "ui_configure",
		"layers": map[string]any{
			"liveAutoSync":        false,
			"liveFollowPlayer":    true,
			"liveOwnshipRings":    false,
			"liveShowAA":          false,
			"liveShowWarehouses":  false,
			"liveShowStrongholds": false,
			"liveShowShips":       false,
			"liveShowArmor":       false,
		},
	})
	if err != nil {
		t.Fatalf("ui_configure live AWACS failed: %v", err)
	}
	got := snap.Layers
	if got.LiveAutoSync || !got.LiveFollowPlayer || got.LiveOwnshipRings || got.LiveShowAA || got.LiveShowWarehouses || got.LiveShowStrongholds || got.LiveShowShips || got.LiveShowArmor {
		t.Fatalf("unexpected live AWACS state: %+v", got)
	}

	// Verify setMap with resetKilled clears killedIds and accepts live_wt
	_, _ = s.DispatchMap(map[string]any{"action": "toggleKilled", "key": "sams:s1"})
	snap, _ = s.DispatchMap(map[string]any{"action": "setMap", "mapId": "live_wt", "resetKilled": true})
	if snap.MapID != "live_wt" || len(snap.KilledIDs) != 0 {
		t.Fatalf("expected live_wt and empty killedIds, got mapId=%q killed=%v", snap.MapID, snap.KilledIDs)
	}
}

func TestReplayControlMunitionsAnd3D(t *testing.T) {
	s := NewStore()
	def := s.Snapshot().ReplayControl
	if def.MunitionMode != "all" || !def.ShowBallisticArcs || !def.ShowMunitionLabels || def.ViewMode != "2d" || def.Camera3DMode != "orbit" || def.ElevScale != 2.5 {
		t.Fatalf("unexpected munition/3D defaults: %+v", def)
	}

	snap, err := s.DispatchMap(map[string]any{
		"action":             "ui_control_replay",
		"munitionMode":       "lethal_me",
		"munitionTypes":      []string{"sam", "arh", "AIM_120D", "r_77_1", "bad/script<>"},
		"showBallisticArcs":  true,
		"showMunitionLabels": false,
		"viewMode":           "3d",
		"camera3DMode":       "chase",
		"elevScale":          4.0,
	})
	if err != nil {
		t.Fatalf("ui_control_replay munition/3D failed: %v", err)
	}
	rc := snap.ReplayControl
	if rc.MunitionMode != "lethal_me" || !rc.ShowOrdnance || len(rc.MunitionTypes) != 4 || rc.MunitionTypes[2] != "aim_120d" || rc.MunitionTypes[3] != "r_77_1" || rc.ShowMunitionLabels || rc.ViewMode != "3d" || rc.Camera3DMode != "chase" || rc.ElevScale != 4.0 {
		t.Fatalf("unexpected munition/3D state: %+v", rc)
	}

	snap, _ = s.DispatchMap(map[string]any{"action": "ui_control_replay", "munitionMode": "off"})
	if snap.ReplayControl.ShowOrdnance || snap.ReplayControl.MunitionMode != "off" {
		t.Fatalf("expected showOrdnance=false when munitionMode=off, got %+v", snap.ReplayControl)
	}
}

func TestToggleKilledKeepsOtherDevicesMarks(t *testing.T) {
	s := NewStore()
	mark := func(p map[string]any) []string {
		p["action"] = "toggleKilled"
		snap, _ := s.DispatchMap(p)
		return snap.KilledIDs
	}
	mark(map[string]any{"key": "mac", "dead": true})
	// An older page still sends its whole list, here without the Mac's mark.
	if got := mark(map[string]any{"key": "phone", "killedIds": []any{"phone"}}); len(got) != 2 {
		t.Fatalf("phone overwrote the Mac's mark: %v", got)
	}
	if got := mark(map[string]any{"key": "mac", "dead": true}); len(got) != 2 {
		t.Fatalf("marking a dead site again changed it: %v", got)
	}
	if got := mark(map[string]any{"key": "phone", "killedIds": []any{}}); len(got) != 1 || got[0] != "mac" {
		t.Fatalf("unmark removed the wrong site: %v", got)
	}
	if got := mark(map[string]any{"key": "mac", "dead": false}); len(got) != 0 {
		t.Fatalf("unmark failed: %v", got)
	}
}
