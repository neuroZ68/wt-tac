<div align="center">

# WT-TAC

### War Thunder AWACS Tactical Map, Ace Combat × Tacview 3D Replay Studio & Full-Power MCP Server

[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B%20Zero%20CGO-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/neuroZ68/wt-tac?style=flat-square&color=10B981&label=Download)](https://github.com/neuroZ68/wt-tac/releases/latest)
[![YouTube Walkthrough](https://img.shields.io/badge/YouTube-Nuclear%20Escalation%20S300%20Guide-FF0000?style=flat-square&logo=youtube&logoColor=white)](https://youtu.be/iwPNuGbS6sw)
[![Platforms](https://img.shields.io/badge/Desktop-Windows%20WebView2%20%2B%20Linux%20WebKitGTK%20%2B%20iPad%20PWA-6366F1?style=flat-square)](#download--install)
[![Auto-Update](https://img.shields.io/badge/Updates-SHA--256%20Verified%20In--App-10B981?style=flat-square)](#download--install)
[![Safety](https://img.shields.io/badge/EAC%20%2F%20BattlEye-100%25%20Read--Only-38BDF8?style=flat-square)](#)
[![React + Three.js](https://img.shields.io/badge/Frontend-React%20%2B%20Three.js-61DAFB?style=flat-square&logo=react&logoColor=black)](https://react.dev/)
[![MCP Server](https://img.shields.io/badge/MCP-26%20Tools%20%7C%20HTTP%20%2B%20STDIO-10B981?style=flat-square)](https://modelcontextprotocol.io/)
[![War Thunder 2.63+](https://img.shields.io/badge/War%20Thunder-2.63%2B%20WRPL%2FECS-F59E0B?style=flat-square)](#)
[![Live 8111](https://img.shields.io/badge/Live%20Telemetry-127.0.0.1%3A8111-38BDF8?style=flat-square)](#live-1270018111-awacs-mode)

**Single-binary Windows & Linux suite (`wt-tac`)** that turns local War Thunder `.wrpl` replays, 4K Nuclear Escalation tactical maps, 16-bit terrain elevation heightmaps, and official read-only `127.0.0.1:8111` telemetry into an interactive 2D/3D air combat debriefing and mission-planning studio — directly controllable by **Antigravity**, **Claude Code**, and **OpenAI Codex** over **MCP**.

<br/>

![WT-TAC 3D Tacview Replay Studio](docs/screenshots/replay-3d-tacview.png)

*Ace Combat × Tacview 3D Replay Studio — 16-bit terrain relief, glowing altitude curtains, translucent SAM engagement domes, curved 3D `AIM-120D` / `VT-1` / `9M311` ballistic trajectories, and clickable unit dossiers.*

</div>

---

## Video Walkthrough: Dominate War Thunder Nuclear Escalation (5/5 S300 Sites in 5 Min)

<div align="center">

[![How to Kill Every S300 in War Thunder Nuclear Escalation — WT-TAC Guide](https://img.youtube.com/vi/iwPNuGbS6sw/maxresdefault.jpg)](https://youtu.be/iwPNuGbS6sw)

**[Watch on YouTube: How to Kill Every S300 (S-300) in War Thunder Nuclear Escalation with WT-TAC (5:30)](https://youtu.be/iwPNuGbS6sw)**

</div>

- **Live Guided POI Demo (PC + iPad):** Drop a yellow Target Point, slave your POI, left-click drag while watching WT-TAC walk your POI into the green blast ring, and right-click to assign JSOWs.
- **3-Step Air Dominance Blueprint:** Wipe all 5 enemy `S300` / `S-300` / `SAMP-T` batteries in your first 2 sorties, knock out enemy `AEW` radars so enemy fighters lose long-range early warning, and clear `Buk` / `Type 03` sites to control high altitude with `AMRAAM`s.
- **100% Read-Only & ToS-Safe:** Reads War Thunder's official built-in `localhost:8111` browser map API on **Windows, Linux, and iPad** (1-click QR sync).

---

## Interface Language

Use the language selector in the top bar to switch between **English**, **简体中文 (Simplified Chinese)**, **Русский**, **Español**, and **Français**. WT-TAC starts with the first supported browser language and falls back to English. Your choice is saved locally and applies immediately, including during replay playback.

Translations ship with the web interface and work offline. Player names, game data, MCP commands, and text supplied by external agents keep their original language. Automatic browser narration uses a matching voice when available, or you can pick one in the narrator settings.

---

## Visual Tour

### 1. High-DPI 2D AWACS Replay Studio & Exact Specific Missile Ballistics

WT-TAC embeds a pure-Go `wrpl-inspector` parser patched for **War Thunder `2.63+` FM radar-target bitstream alignment** (eliminating track dropouts & frozen airfield launches) and decodes each jet's ECS `unit_storage__aircraft` pylon loadout + server kill-verified `PropID` votes.

![WT-TAC 2D AWACS Replay Studio & Specific Missile Filters](docs/screenshots/replay-2d-awacs.png)

- **Zero generic `"ARH Missile"` labels:** Every launch resolves to its exact variant (`AIM-120D`, `AIM-120C-5`, `AIM-120B`, `AIM-120A`, `R-77-1`, `R-77`, `R-27ER`, `PL-15`, `PL-12A`, `MICA-EM`, `MICA-IR`, `Meteor`, `AAM-4`, `AIM-9X`, `R-74M2`, `AGM-154A1/C1 JSOW`, `AGM-88C/G`, `Kh-38MT`, `5V55R`, `95Ya6`, `Aster 30`, `VT-1`, `9M311`, `B61-30kt/5kt`, etc.).
- **Granular Munition Filtering (UI + MCP Synced):** Switch between `All Munitions`, `My Shots`, `All Lethal`, `Shot Me`, and `Shot Enemy`, filter by broad weapon class (`ARH / IR / SAM / AGM / BOMB / NUKE`), or isolate any **individual specific missile chip** (`SPECIFIC MISSILES`).
- **Interactive Inspection:** Click any jet, missile arc, SAM battery, carrier, death marker, or nuke detonation for instant dossiers, **3D Chase Cam**, **Compare vs Me**, and one-click **Watch Last 12s** replay.

---

### 2. AI Replay Analyst (MCP) & Synchronized AWACS Narrator

New replays auto-queue when decoded so any external AI agent (Antigravity, Claude Code, Codex) can pull the match briefing packet over MCP and publish a graded tactical debrief, timeline annotations, and custom vector map layers directly into the live UI.

![WT-TAC AI Replay Analyst & AWACS Narrator](docs/screenshots/replay-ai-debrief.png)

- **Graded Tactical Debrief:** Match verdict, root-cause **Death Autopsy** (`SHORAD` vs `LR-SAM` vs `AI Ship` vs `Player Air`), **Enemy MVP Counter-Intel**, clickable **Sortie Phases**, and **Next Sortie Gameplan**.
- **AWACS / AI Radio Narrator:** Synchronized Ace Combat-style caption strip with optional browser **TTS** voiceover that calls out sortie phases, BVR splashes, SAM deaths, and nuclear detonations as you scrub or play the match.
- **Live MCP Map Overlays:** Agents draw SHORAD trap zones, nuke corridors, intercept boxes, and annotated death callouts directly onto both the 2D AWACS and 3D Tacview canvases.

---

### 3. 4K Nuclear Escalation Tactical Map, 16-bit Radar LOS & AI Mission Planning

Covers all 4 Nuclear Escalation theaters in **Standard & Mirror** layouts (`Southeastern City`, `Archipelago`, `Kamchatka`, `Northern Islands`) with 4K satellite/topo tiles, vector roads, SAM sub-unit blueprints (`L/T/S/C` deep pad zoom), AEW orbits, ship lanes, and Coastal ASM batteries.

![WT-TAC 4K Tactical Map & Terrain-Masked Radar LOS](docs/screenshots/tactical-map-los.png)

- **Real-Time `128×128` Terrain-Masked Radar LOS:** Instant altitude-aware (`100m`, `500m`, `1.5k`, `3k`, `6k`) radar coverage overlay distinguishing `SHORAD`, `LR-SAM`, `Ship`, and `Multi-SAM` zones vs. terrain-masked valleys.
- **BR `9.7+` Aircraft Context Catalog:** Select any modern fighter/striker (`F-15EX`, `F/A-18F`, `Su-30SM2`, `J-16`, `Rafale`, etc.) to inspect verified ordnance capabilities and Air RB / NE playbooks.
- **AI-First Route Authoring:** External AI agents audit terrain ridges and SAM LOS via MCP (`ne_get_map_intel`, `ne_audit_threat_los`) and publish precision ingress/launch/egress routes via `map_publish_route`.

---

### 4. Multi-Match Performance & Lethality Trends

Automatically aggregates every decoded Nuclear Escalation and Air RB `.wrpl` match into an interactive cross-match telemetry dashboard.

![WT-TAC Multi-Match Performance & Lethality Trends](docs/screenshots/trends-dashboard.png)

- **Score-Per-Min (SPM) & Win/Loss Progression:** Click any match bar to jump straight into Replay Studio.
- **Death-Cause & Altitude-Trap Scatter:** Instantly spot recurring altitude traps (e.g., dipping into `SHORAD` belts vs. getting caught high by `LR-SAM` or `Player Air`).
- **Weapon Kill Share & BVR Kill Range Distribution:** Track lethality by exact weapon system and engagement range bracket (`0–5 km` through `30+ km`).

---

## Live `127.0.0.1:8111` AWACS Mode

When War Thunder is running, WT-TAC polls the game's official read-only localhost telemetry API (`/state`, `/indicators`, `/map_info.json`, `/map_obj.json`, `/map.img`, `/hudmsg`) every `250 ms`:
- **Debounced Map / Mirror / Team Auto-Sync:** Automatically locks onto the active map, Standard/Mirror orientation, and REDFOR/BLUFOR side (via airfields + `/indicators` aircraft type, with loading-screen stability and automatic `live_wt` fallback for Air RB maps).
- **Live Enemy SAM Liveness Tracker (`/hudmsg` + blip-vanish attribution):** Tracks `HOT`, `LIVE`, `DMG`, and `DEAD` status per enemy SAM site with component attrition (`RDR`/`TEL`/`COV`) and a toggleable floating SAM Liveness Board.
- **Precision POI Guidance Mode (Right-Click SAM → `Guide Accurate POI`):** Reads your live `8111` `point_of_interest` crosshair, queues both radars first (`RDR 1` → `RDR 2` → `TELs` → `COVs`), progressively auto-zooms up to `320×`, draws true-scale weapon splash rings (`JSOW`, `Cluster`, `SDB`, `JDAM`, `Kh-38/59`, `FAB-1500/3000`, `ARM`) + directional nudge vectors, and flashes **`KILL SOLUTION`** with an optional lock tone.
- **Customizable Symbology:** Renders bespoke military unit symbols (enemy/friendly aircraft with live movement vectors, AA/SAM, warehouses, strongholds, ships, armor) and ownship range rings — colors, shapes, and vector lengths are also customizable live via MCP `ui_configure`.

---

## Download & Install

> **100% Read-Only & EAC / BattlEye Safe:** WT-TAC never injects into War Thunder, never touches game memory, and only reads local `.wrpl` replay files + Gaijin's official `127.0.0.1:8111` localhost telemetry API.

Grab the latest build from **[GitHub Releases](https://github.com/neuroZ68/wt-tac/releases/latest)** — launches directly as a **native dark-mode desktop app** (no browser tab required, and **Open in Browser** / `--web` is always one click away):

| Platform | Best Download | How to Install |
| :--- | :--- | :--- |
| **Windows 10/11** | **`WT-TAC-Setup-1.2.0-windows-amd64.exe`** | Double-click installer → Done! Auto-updates in-app. |
| **Windows Portable** | `wt-tac-v1.2.0-windows-amd64.zip` | Extract → double-click `wt-tac.exe` (or `setup-windows.bat`). |
| **Linux / Steam Deck (Any Distro)** | **`WT-TAC-v1.2.0-x86_64.AppImage`** | Run 1-liner below or mark executable & double-click. |
| **Debian / Ubuntu / Mint / Pop!_OS** | `wt-tac_1.2.0_amd64.deb` | `sudo apt install ./wt-tac_1.2.0_amd64.deb` |
| **Fedora / RHEL / Bazzite** | `wt-tac-1.2.0-1.x86_64.rpm` | `sudo dnf install ./wt-tac-1.2.0-1.x86_64.rpm` |
| **Arch / SteamOS / Manjaro** | `wt-tac-1.2.0-1-x86_64.pkg.tar.zst` | `sudo pacman -U ./wt-tac-1.2.0-1-x86_64.pkg.tar.zst` |
| **iPad / Phone (Same Wi-Fi)** | Built-in Web App (PWA) | Click **iPad & MCP** in the app → scan QR code → *Add to Home Screen*. |

### Linux / Steam Deck One-Line Installer
```bash
curl -fsSL https://raw.githubusercontent.com/neuroZ68/wt-tac/main/scripts/install-linux.sh | bash
```
Downloads the latest AppImage, verifies its `SHA-256` checksum, adds **WT-TAC** to your app menu, and launches immediately (no `sudo` required).

### Built-In Auto-Updates & One-Click iPad LAN Setup
- **Automatic In-App Updates:** Checks GitHub Releases in the background on startup. When a new version ships, click the pulsing green **`vX.Y.Z`** pill in the top bar → **Update & Restart** (every download is SHA-256 verified against `SHA256SUMS.txt` before replacing anything).
- **One-Click iPad / LAN Access:** Open **iPad & MCP** in the top bar → click **Enable iPad / LAN Access (1-Click)** (triggers a single standard Windows UAC or Linux PolicyKit prompt to open port `8787` on Private Wi-Fi only — zero PowerShell typing), then scan the QR code with your iPad camera.
- **Native Desktop OR Web Page:** Double-clicking `wt-tac.exe` (or **WT-TAC** in your Linux app menu) opens the native software window. Prefer a browser tab? Run `wt-tac serve --web` or click **Browser** inside the app.

### One-Click Setup (Legacy ZIP Archives)

No Go or Node.js required on `x86_64` — download the pre-packaged archive from **[GitHub Releases](https://github.com/neuroZ68/wt-tac/releases/latest)** *(or click **Code → Download ZIP**)*, extract the folder, and run your OS launcher:

- **Windows:** `wt-tac-v1.1.0-windows-amd64.zip` → extract → double-click **`setup-windows.bat`**
- **Debian / Ubuntu / Mint / Pop!_OS (`.deb`):** `wt-tac_1.1.0_amd64.deb` → `sudo apt install ./wt-tac_1.1.0_amd64.deb` → `wt-tac serve`
- **Fedora / RHEL / openSUSE / Bazzite (`.rpm`):** `wt-tac-1.1.0-1.x86_64.rpm` → `sudo dnf install ./wt-tac-1.1.0-1.x86_64.rpm` → `wt-tac serve`
- **Arch Linux / SteamOS / Manjaro (`.pkg.tar.zst`):** `wt-tac-1.1.0-1-x86_64.pkg.tar.zst` → `sudo pacman -U ./wt-tac-1.1.0-1-x86_64.pkg.tar.zst` → `wt-tac serve`
- **Portable Linux / Steam Deck (No Root):** `wt-tac-v1.1.0-linux-amd64.tar.gz` → extract → `bash setup-linux.sh`

### Windows (One-Click)
1. Extract `wt-tac-v1.1.0-windows-amd64.zip` *(or `wt-tac-main.zip`)*.
2. **Double-click `setup-windows.bat`** in the extracted folder.
   - Automatically verifies `dist\wt-tac.exe`, creates a **`WT-TAC`** Desktop shortcut, scans your War Thunder `Replays` folders, starts the local HTTP/WS/MCP server on port `8787`, and opens `http://127.0.0.1:8787` in your browser.

### Linux / Steam Deck

#### Native System Package (Recommended — installs `/usr/bin/wt-tac`, icon, desktop entry & 4K maps)
```bash
# Debian / Ubuntu / Linux Mint / Pop!_OS
sudo apt install ./wt-tac_1.1.0_amd64.deb
wt-tac serve

# Fedora / RHEL / openSUSE / Bazzite
sudo dnf install ./wt-tac-1.1.0-1.x86_64.rpm
wt-tac serve

# Arch Linux / SteamOS / Manjaro
sudo pacman -U ./wt-tac-1.1.0-1-x86_64.pkg.tar.zst
wt-tac serve
```
All native packages install assets to `/usr/share/wt-tac/assets/nt-map` (auto-discovered by `wt-tac`) and add **WT-TAC** to your app menu.

#### Portable Tarball (No Root Required)
1. Extract `wt-tac-v1.1.0-linux-amd64.tar.gz` *(or `wt-tac-main.zip`)*.
2. Run **`bash setup-linux.sh`** inside the extracted folder *(or double-click `setup-linux.sh` → Run in Terminal)*:
   ```bash
   bash setup-linux.sh
   ```
   - Automatically marks `dist/wt-tac-linux-amd64` executable (or auto-compiles via Go on ARM64), installs a user-local `~/.local/bin/wt-tac` command and `~/.local/share/applications/wt-tac.desktop` app launcher (**no `sudo` required**), scans Native / Steam / Flatpak / Snap / Proton (`compatdata/236390`) War Thunder replay folders, starts port `8787`, and opens `http://127.0.0.1:8787` via `xdg-open`.

### CLI Quick Commands

```powershell
# Windows (PowerShell)
.\dist\wt-tac.exe serve               # Start UI + HTTP MCP server on http://127.0.0.1:8787
.\dist\wt-tac.exe scan                # Scan & classify discovered .wrpl replays
.\dist\wt-tac.exe analyze latest_ne   # Terminal debrief on newest Nuclear Escalation replay
.\dist\wt-tac.exe analyze latest_arb  # Terminal debrief on newest Air RB replay
.\dist\wt-tac.exe setup-mcp           # Print exact Antigravity / Claude Code / Codex MCP config
.\dist\wt-tac.exe sync-assets         # Refresh 4K Nuclear Escalation map assets from upstream
```

```bash
# Linux (after running setup-linux.sh, or directly via ./dist/wt-tac-linux-amd64)
wt-tac serve
wt-tac scan
wt-tac analyze latest_ne
wt-tac setup-mcp
```

> **Automatic Replay Folder Discovery:**
> - **Windows:** `%LOCALAPPDATA%\WarThunder\Replays`, `%USERPROFILE%\Documents\My Games\WarThunder\Replays`, Steam `libraryfolders.vdf`, Windows Registry, and fixed drives.
> - **Linux:** `~/.config/WarThunder/Replays`, `~/.local/share/WarThunder/Replays`, Steam (`~/.local/share/Steam`, `~/.steam/steam`, Flatpak, Snap, Steam Deck SD cards via `libraryfolders.vdf`), and Proton (`compatdata/236390/...`).
> - **Custom path override (any OS):** Set `WT_REPLAY_DIR=/path/to/Replays` or pass `--replay-dir`.

---

## MCP Server Integration (26 Tools · HTTP & STDIO)

WT-TAC exposes both **Streamable HTTP** (`http://127.0.0.1:8787/mcp`) and **STDIO** (`wt-tac.exe mcp`, which automatically bridges UI updates over HTTP to a running `wt-tac.exe serve` window or hosts its own embedded UI).

### Antigravity (`~/.gemini/antigravity/mcp_config.json`)
```json
{
  "mcpServers": {
    "wt-tac": {
      "serverUrl": "http://127.0.0.1:8787/mcp"
    }
  }
}
```

### Claude Code
```bash
# Streamable HTTP (connects to running `wt-tac.exe serve`)
claude mcp add --transport http wt-tac http://127.0.0.1:8787/mcp

# Or STDIO transport
claude mcp add wt-tac -- "C:\path\to\wt-tac.exe" mcp
```

### OpenAI Codex (`~/.codex/config.toml`)
```toml
[mcp_servers.wt_tac]
url = "http://127.0.0.1:8787/mcp"
```

### Key MCP Tools

| Category | Tools | Capabilities |
| :--- | :--- | :--- |
| **Replay & Debrief** | `replays_discover`, `replay_poll_pending`, `replay_decode`, `replay_get_summary`, `replay_query_events`, `replay_enemy_analysis`, `replay_compare_trends`, `replay_publish_analysis` | Auto-discover & decode `.wrpl` files, inspect kills/tracks/ordnance, analyze enemy MVPs, and publish graded AI debriefs + annotations + map overlays. |
| **Replay 2D/3D Control** | `ui_control_replay`, `ui_set_timeline_annotations` | Load matches, scrub/play/pause, switch `2d`/`3d` Tacview & Orbit/Chase/Iso cameras, focus players, and filter munitions by mode, class, or specific missile slug (`aim_120d`, `r_77_1`, `5v55r`, etc.). |
| **NE & Air RB Strategy** | `ne_get_map_intel`, `ne_get_unit_specs`, `ne_audit_threat_los`, `map_publish_route`, `ne_mark_targets`, `aircraft_catalog`, `arb_strategize` | Query 4K map units & SAM pads, run 16-bit terrain LOS audits, publish custom SEAD/EWR/Nuke/Naval routes, mark dead SAMs, and plan BR 9.7+ Air RB openings. |
| **Live UI & Telemetry** | `ui_get_state`, `ui_configure`, `ui_focus_camera`, `map_upsert_layer`, `map_manage_layers`, `ui_upsert_widget`, `ui_remove_widget`, `live_get_telemetry` | Control views/themes/cameras, customize Live 8111 symbology, draw arbitrary vector/sector/heatmap layers, inject custom sidebar KPI/table/markdown widgets, and read live `8111` telemetry. |

---

## Building From Source

Requires **Go 1.25+** and **Node.js 20+**:

```powershell
# 1. Build the embedded React + TypeScript + Three.js web app
cd web
npm ci
npm run build
cd ..

# 2. Build standalone zero-CGO executables (embeds web/dist/)
$env:CGO_ENABLED = "0"
go build -ldflags="-s -w" -o dist/wt-tac.exe ./cmd/wt-tac

# Or cross-compile for Linux amd64 (from Windows or Linux):
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o dist/wt-tac-linux-amd64 ./cmd/wt-tac

# 3. Run the full Go test suite
go test -count=1 ./internal/...
```

---

## Project Architecture

```text
wt-tac/
├── setup-windows.bat        # One-click Windows ZIP setup, Desktop shortcut & launcher
├── setup-linux.sh           # One-click Linux/Steam Deck ZIP setup, ~/.local/bin + .desktop launcher
├── dist/
│   ├── wt-tac.exe           # Prebuilt Windows amd64 standalone executable (zero CGO)
│   └── wt-tac-linux-amd64   # Prebuilt Linux amd64 standalone binary (zero CGO)
├── cmd/wt-tac/              # CLI entry point (serve, mcp, scan, analyze, setup-mcp, sync-assets)
├── internal/
│   ├── decoder/             # Pure-Go WRPL/ECS replay decoder, pylon loadout parser, trends & AI packet builder
│   ├── discovery/           # Automatic War Thunder Replays folder discovery & live file watcher
│   ├── live8111/            # 127.0.0.1:8111 localhost telemetry poller, unit classifier & map matcher
│   ├── mcp/                 # Dual HTTP + STDIO Model Context Protocol server (26 tools, 4 resources, 4 prompts)
│   ├── server/              # Embedded HTTP API, static asset server & WebSocket live state hub
│   ├── strategy/            # 16-bit DEM elevation sampler, Radar LOS engine, BR 9.7+ aircraft catalog & route audit
│   └── uistate/             # Thread-safe live UI state store synced between Web UI and MCP agents
├── third_party/wrpl-inspector/  # Vendored Go WRPL parser patched for War Thunder 2.63+ FM bitstream
├── web/                     # React + Vite + Tailwind + Three.js (2D AWACS, 3D Tacview, Tactical Map, Trends)
├── assets/nt-map/           # 4K Nuclear Escalation imagery, topo overlays, 16-bit heightmaps & unit specs
└── docs/screenshots/        # README visual tour captures
```

---

## Credits

- **4K Nuclear Escalation map imagery, 16-bit heightmaps, `unit_specs.json`, and mission data:** [majorlier/nuclear-thunder-interactive-map](https://github.com/majorlier/nuclear-thunder-interactive-map)
- **Pure-Go War Thunder `.wrpl` & ECS replay parser foundation:** [maxsupermanhd/wrpl-inspector](https://github.com/maxsupermanhd/wrpl-inspector)
