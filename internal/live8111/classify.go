package live8111

import (
	"strconv"
	"strings"
)

// ClassifyLiveSide classifies a War Thunder map_obj.json entry into
// "player", "friendly", "squad", or "enemy" using icon and hex RGB color.
func ClassifyLiveSide(color, icon string) string {
	if strings.EqualFold(strings.TrimSpace(icon), "Player") {
		return "player"
	}
	if r, g, b, ok := parseHexRGB(color); ok {
		if b > 150 && b > r+40 {
			return "friendly"
		}
		if g > 150 && g > r+35 && g > b+35 {
			return "squad"
		}
		if r > 150 && r > b+40 {
			return "enemy"
		}
		if r > g && r > b {
			return "enemy"
		}
	}
	return "friendly"
}

// ClassifyLiveCategory maps War Thunder's raw map_obj.json type + icon into a
// canonical tactical symbology class.
func ClassifyLiveCategory(objType, icon string) string {
	t := strings.ToLower(strings.TrimSpace(objType))
	ic := strings.ToLower(strings.TrimSpace(icon))

	if ic == "player" {
		return "player"
	}
	if t == "point_of_interest" || ic == "point_of_interest" {
		return "spi"
	}
	switch t {
	case "airfield":
		return "airfield"
	case "bombing_point", "defending_point", "capture_zone":
		return "stronghold"
	case "aircraft":
		switch {
		case strings.Contains(ic, "bomb"):
			return "air_bomber"
		case strings.Contains(ic, "assault"), strings.Contains(ic, "attack"), strings.Contains(ic, "strike"):
			return "air_attacker"
		case strings.Contains(ic, "heli"):
			return "air_heli"
		default:
			return "air_fighter"
		}
	}

	switch {
	// Ground vehicle icons containing "destroyer"/"carrier" MUST be checked before naval ships.
	case strings.Contains(ic, "tankdestroyer"), ic == "spg":
		return "armor"
	case strings.Contains(ic, "ammocarrier"), strings.Contains(ic, "personnelcarrier"):
		return "wheeled"
	case strings.Contains(ic, "aircraftcarrier"), ic == "carrier":
		return "ship_carrier"
	case strings.Contains(ic, "destroyer"), strings.Contains(ic, "cruiser"),
		strings.Contains(ic, "frigate"), strings.Contains(ic, "battleship"),
		strings.Contains(ic, "corvette"), strings.Contains(ic, "gunboat"),
		strings.Contains(ic, "torpedo"), strings.Contains(ic, "boat"),
		strings.Contains(ic, "vessel"), strings.Contains(ic, "ship"):
		return "ship_warship"
	case strings.Contains(ic, "radar"), strings.Contains(ic, "ewr"), strings.Contains(ic, "aew"):
		return "radar"
	case strings.Contains(ic, "sam"), strings.Contains(ic, "spaa"),
		strings.Contains(ic, "airdef"), strings.Contains(ic, "aaa"),
		strings.Contains(ic, "flak"), strings.Contains(ic, "pantsir"),
		strings.Contains(ic, "crotale"):
		return "aa"
	case strings.Contains(ic, "fuelstorage"), strings.Contains(ic, "fuel"):
		return "warehouse_fuel"
	case strings.Contains(ic, "ammostorage"), strings.Contains(ic, "ammo"),
		strings.Contains(ic, "warehouse"), strings.Contains(ic, "depot"),
		strings.Contains(ic, "supply"):
		return "warehouse_ammo"
	case strings.Contains(ic, "tankstorage"), strings.Contains(ic, "hangar"),
		strings.Contains(ic, "motorpool"):
		return "warehouse_tank"
	case strings.Contains(ic, "stronghold"), strings.Contains(ic, "strongpoint"),
		strings.Contains(ic, "bunker"), strings.Contains(ic, "pillbox"),
		strings.Contains(ic, "fortif"), strings.Contains(ic, "base"),
		strings.Contains(ic, "command"), ic == "hq":
		return "stronghold"
	case strings.Contains(ic, "mlrs"), strings.Contains(ic, "artillery"),
		strings.Contains(ic, "howitzer"), strings.Contains(ic, "spg"),
		strings.Contains(ic, "rocket"):
		return "artillery"
	case strings.Contains(ic, "wheeled"), strings.Contains(ic, "truck"),
		strings.Contains(ic, "car"), strings.Contains(ic, "convoy"),
		strings.Contains(ic, "apc"):
		return "wheeled"
	case strings.Contains(ic, "tank"), strings.Contains(ic, "ifv"),
		strings.Contains(ic, "mbt"), strings.Contains(ic, "tracked"),
		strings.Contains(ic, "armored"):
		return "armor"
	}
	return "other"
}

func parseHexRGB(color string) (r, g, b int, ok bool) {
	h := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(h) == 3 {
		rv, e1 := strconv.ParseInt(string([]byte{h[0], h[0]}), 16, 32)
		gv, e2 := strconv.ParseInt(string([]byte{h[1], h[1]}), 16, 32)
		bv, e3 := strconv.ParseInt(string([]byte{h[2], h[2]}), 16, 32)
		if e1 != nil || e2 != nil || e3 != nil {
			return 0, 0, 0, false
		}
		return int(rv), int(gv), int(bv), true
	}
	if len(h) >= 6 {
		rv, e1 := strconv.ParseInt(h[0:2], 16, 32)
		gv, e2 := strconv.ParseInt(h[2:4], 16, 32)
		bv, e3 := strconv.ParseInt(h[4:6], 16, 32)
		if e1 != nil || e2 != nil || e3 != nil {
			return 0, 0, 0, false
		}
		return int(rv), int(gv), int(bv), true
	}
	return 0, 0, 0, false
}
