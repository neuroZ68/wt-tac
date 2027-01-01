import { translate } from '../i18n';
import { create } from 'zustand';
import type {
  ActiveViewType,
  AircraftPlaybook,
  AircraftProfile,
  DecodedMatch,
  LOSGridResponse,
  LayerToggles,
  LiveState,
  MapProbeRequest,
  MapProbeResponse,
  MissionType,
  NEMapBundle,
  PendingAIReplay,
  PoiGuideState,
  ReplayControlState,
  ReplayMeta,
  ThemeType,
  ToastItem,
  TrendsReport,
  UIState,
  UnitSpec,
  UpdateStatus,
  WSMessage,
} from '../types';
import {
  buildPoiSubTargetsForTarget,
  recommendOrdnanceForCraft,
  resolveGuidedTarget,
} from '../utils/ordnanceSplash';

const DEFAULT_UI_STATE: UIState = {
  version: 0,
  activeView: 'tactical',
  theme: 'tacview',
  mapId: 'city',
  mirror: false,
  myTeam: 2,
  camera: { cx: 0, cz: 15, zoom: 1.25 },
  layers: {
    sams: true,
    friendly: false,
    bases: true,
    aew: true,
    ships: true,
    convoys: true,
    rings: true,
    wtImg: true,
    topo: true,
    topoAlpha: 0.55,
    roads: true,
    los: false,
    losAltM: 1500,
    grid: true,
    padSplash: true,
    route: true,
    live8111: true,
    liveEnemyAirColor: '#ff2e97',
    liveEnemyAirShape: 'jet',
    liveFriendlyAirColor: '#38bdf8',
    liveGroundEnemyColor: '#ea580c',
    liveGroundShape: 'square',
    liveShowVectors: true,
    liveVectorLenPx: 38,
    liveShowFriendlyGround: false,
    liveAutoSync: true,
    liveFollowPlayer: false,
    liveOwnshipRings: true,
    liveShowAA: true,
    liveShowWarehouses: true,
    liveShowStrongholds: true,
    liveShowShips: true,
    liveShowArmor: true,
  },
  killedIds: [],
  activeMission: 'sead',
  activePlan: null,
  replayControl: {
    playing: false,
    currentTimeSec: 0,
    speed: 15,
    filterTeam: 0,
    showFullTrail: false,
    showLabels: true,
    showOrdnance: true,
    showHotspots: true,
    labelMode: 'smart',
    trailWindowSec: 90,
    showVectors: true,
    showKills: true,
    showNukes: true,
    showSams: true,
    showRings: true,
    showAirfields: true,
    showBases: true,
    showGrid: true,
    showTopo: true,
    topoAlpha: 0.45,
    showRoads: true,
    showAiLayers: true,
    munitionMode: 'all',
    munitionTypes: [],
    showBallisticArcs: true,
    showMunitionLabels: true,
    viewMode: '2d',
    camera3DMode: 'orbit',
    elevScale: 2.5,
  },
  customLayers: {},
  customWidgets: {},
  timelineAnnotations: [],
  mcpLog: [],
};

const DEFAULT_LIVE_STATE: LiveState = {
  connected: false,
  inMatch: false,
  mapMinKm: -65.536,
  mapMaxKm: 65.536,
  mapSpanKm: 131.072,
  playerXKm: 0,
  playerZKm: 0,
  altM: 0,
  iasKmh: 0,
  tasKmh: 0,
  mach: 0,
  headingDeg: 0,
  climbMs: 0,
  fuelKg: 0,
  objects: [],
  updatedAt: 0,
};

interface TacStore {
  ui: UIState;
  wsConnected: boolean;
  replays: ReplayMeta[];
  pendingAI: PendingAIReplay[];
  activeMatch: DecodedMatch | null;
  loadingMatch: boolean;
  decodingId: string | null;
  scanningReplays: boolean;
  mapBundles: Record<string, NEMapBundle>;
  specs: Record<string, UnitSpec>;
  aircraftCatalog: AircraftProfile[];
  aircraftPlaybook: AircraftPlaybook | null;
  live: LiveState;
  trends: TrendsReport | null;
  loadingTrends: boolean;
  losGrid: LOSGridResponse | null;
  loadingLos: boolean;
  toasts: ToastItem[];
  mcpModalOpen: boolean;
  mcpModalTab: 'mcp' | 'mobile';
  updateModalOpen: boolean;
  updateStatus: UpdateStatus | null;
  appVersion: string;
  launchMode: string;
  aiCopilotOpen: boolean;
  deviceSyncMode: 'independent' | 'mirror';
  rulerMode: boolean;
  rulerCoords: { x0: number; z0: number; x1: number; z1: number } | null;
  inspectorTab: 'inspect' | 'ai' | 'layers' | 'specs';
  drawerOpen: boolean;
  hoveredTargetKey: string | null;
  lastMcpPulseAt: number;
  poiGuide: PoiGuideState | null;
  lastPoiWeaponId: string | null;
  samBoardOpen: boolean;

  // Lifecycle
  init: () => Promise<void>;
  connectWS: () => void;
  fetchMaps: () => Promise<void>;
  fetchMapBundle: (mapId: string, mirror: boolean, force?: boolean) => Promise<NEMapBundle | null>;
  fetchReplays: () => Promise<void>;
  fetchPendingAI: () => Promise<void>;
  requestReplayAI: (id: string, userPrompt?: string) => Promise<{ mcpPrompt: string } | null>;
  fetchSpecs: () => Promise<void>;
  fetchAircraft: () => Promise<void>;
  fetchAircraftPlaybook: (id: string) => Promise<void>;
  fetchLive: () => Promise<void>;
  fetchTrends: (mode?: string) => Promise<void>;
  fetchLOS: () => Promise<void>;
  fetchUpdateStatus: () => Promise<void>;
  checkForUpdates: () => Promise<void>;
  applyUpdate: () => Promise<void>;
  openInBrowser: () => Promise<void>;

  // Dispatches (optimistic + backend sync)
  dispatch: (action: string, payload?: Record<string, unknown>) => Promise<void>;
  setView: (view: ActiveViewType) => void;
  setTheme: (theme: ThemeType) => void;
  setMap: (mapId: string, mirror?: boolean, myTeam?: number) => void;
  toggleLayer: (key: keyof LayerToggles, value?: boolean | number | string) => void;
  setCamera: (cx: number, cz: number, zoom: number, followPlayerId?: number) => void;
  setCameraLocal: (cx: number, cz: number, zoom: number) => void;
  toggleKilled: (key: string) => void;
  selectAirfield: (afId: string) => void;
  selectTarget: (targetKey: string) => void;
  selectAircraft: (aircraftId: string, loadout?: string) => void;
  setActiveMission: (mission: MissionType) => void;
  probeMapPhysics: (req: MapProbeRequest) => Promise<MapProbeResponse | null>;
  clearPlan: () => void;
  clearAllCustomLayers: () => void;
  clearAllWidgets: () => void;
  toggleCustomLayer: (id: string, visible?: boolean, opacity?: number) => void;
  removeCustomLayer: (id: string) => void;
  loadReplay: (id: string) => Promise<void>;
  decodeReplay: (id: string) => Promise<void>;
  scanReplays: () => Promise<void>;
  setReplayControl: (patch: Partial<ReplayControlState>) => void;

  // Local UI helpers
  setMcpModalOpen: (open: boolean) => void;
  openMcpModal: (tab?: 'mcp' | 'mobile') => void;
  setUpdateModalOpen: (open: boolean) => void;
  setAiCopilotOpen: (open: boolean) => void;
  setDeviceSyncMode: (mode: 'independent' | 'mirror') => void;
  setRulerMode: (on: boolean) => void;
  setRulerCoords: (coords: { x0: number; z0: number; x1: number; z1: number } | null) => void;
  setInspectorTab: (tab: 'inspect' | 'ai' | 'layers' | 'specs') => void;
  setDrawerOpen: (open: boolean) => void;
  setHoveredTargetKey: (key: string | null) => void;
  startPoiGuide: (siteKey: string, initialSubId?: string) => void;
  stopPoiGuide: () => void;
  setPoiGuideSub: (subId: string) => void;
  completeAndAdvancePoiSub: (orderedSubIds: string[]) => void;
  setPoiGuideWeapon: (weaponId: string, customRadiusM?: number) => void;
  setPoiGuideAutoZoom: (on: boolean) => void;
  setPoiGuideAudioTone: (on: boolean) => void;
  setPoiGuideSimSpi: (pos: { xKm: number; zKm: number } | null | undefined) => void;
  setSamManualRotation: (siteKey: string, siteLabel: string, deltaDeg: number, clear?: boolean) => Promise<void>;
  setSamBoardOpen: (open: boolean) => void;
  addToast: (toast: Omit<ToastItem, 'id' | 'ts'>) => void;
  dismissToast: (id: string) => void;
}

let wsInstance: WebSocket | null = null;
let hasConnectedWS = false;
let reconnectTimer: number | null = null;
let cameraSyncTimer: number | null = null;
// While this device is moving the map, answers from the server still carry an older camera and must not pull it back.
let cameraHeldUntil = 0;
const cameraHeld = () => Date.now() < cameraHeldUntil;
let initialized = false;

function bundleCacheKey(mapId: string, mirror: boolean): string {
  return `${mapId}:${mirror ? 'mirror' : 'std'}`;
}

function applyThemeClass(theme: string) {
  const root = document.documentElement;
  root.classList.remove('theme-tacview', 'theme-dark', 'theme-light');
  if (theme === 'light') root.classList.add('theme-light');
  else if (theme === 'dark') root.classList.add('theme-dark');
  else root.classList.add('theme-tacview');
}

function normalizeUIState(raw: Partial<UIState> | null | undefined): UIState {
  if (!raw) return DEFAULT_UI_STATE;
  return {
    ...DEFAULT_UI_STATE,
    ...raw,
    camera: { ...DEFAULT_UI_STATE.camera, ...(raw.camera ?? {}) },
    layers: { ...DEFAULT_UI_STATE.layers, ...(raw.layers ?? {}) },
    replayControl: { ...DEFAULT_UI_STATE.replayControl, ...(raw.replayControl ?? {}) },
    killedIds: Array.isArray(raw.killedIds) ? raw.killedIds : [],
    customLayers: raw.customLayers ?? {},
    customWidgets: raw.customWidgets ?? {},
    timelineAnnotations: Array.isArray(raw.timelineAnnotations) ? raw.timelineAnnotations : [],
    mcpLog: Array.isArray(raw.mcpLog) ? raw.mcpLog : [],
  };
}

function detectDefaultSyncMode(): 'independent' | 'mirror' {
  if (typeof window === 'undefined') return 'mirror';
  try {
    const saved = window.localStorage?.getItem('wt_tac_sync_mode');
    if (saved === 'independent' || saved === 'mirror') return saved;
  } catch {
    // Ignore storage errors
  }
  const host = window.location.hostname;
  const isRemote = host !== '127.0.0.1' && host !== 'localhost' && host !== '::1';
  const isCoarse = typeof window.matchMedia === 'function' && window.matchMedia('(pointer: coarse)').matches;
  return isRemote || isCoarse ? 'independent' : 'mirror';
}

export const useTacStore = create<TacStore>((set, get) => ({
  ui: DEFAULT_UI_STATE,
  wsConnected: false,
  replays: [],
  pendingAI: [],
  activeMatch: null,
  loadingMatch: false,
  decodingId: null,
  scanningReplays: false,
  mapBundles: {},
  specs: {},
  aircraftCatalog: [],
  aircraftPlaybook: null,
  live: DEFAULT_LIVE_STATE,
  trends: null,
  loadingTrends: false,
  losGrid: null,
  loadingLos: false,
  toasts: [],
  mcpModalOpen: false,
  mcpModalTab: 'mcp',
  updateModalOpen: false,
  updateStatus: null,
  appVersion: '1.2.0',
  launchMode: 'web',
  aiCopilotOpen: false,
  deviceSyncMode: detectDefaultSyncMode(),
  rulerMode: false,
  rulerCoords: null,
  inspectorTab: 'inspect',
  drawerOpen: typeof window !== 'undefined' ? window.innerWidth >= 1180 : true,
  hoveredTargetKey: null,
  lastMcpPulseAt: 0,
  poiGuide: null,
  lastPoiWeaponId: null,
  samBoardOpen: false,

  init: async () => {
    if (initialized) return;
    initialized = true;
    applyThemeClass(get().ui.theme);

    get().connectWS();

    await Promise.allSettled([
      fetch('/api/ui/state')
        .then((r) => (r.ok ? r.json() : null))
        .then((data) => {
          if (data) {
            const next = normalizeUIState(data);
            if ((next.version ?? 0) >= (get().ui.version ?? 0)) {
              applyThemeClass(next.theme);
              set({ ui: next });
              if (next.mapId && next.mapId !== 'live_wt') {
                void get().fetchMapBundle(next.mapId, next.mirror);
              }
              if (next.replayControl.replayId) {
                void get().loadReplay(next.replayControl.replayId);
              }
            }
          }
        }),
      fetch('/api/health')
        .then((r) => (r.ok ? r.json() : null))
        .then((h: { version?: string; launchMode?: string } | null) => {
          if (h) {
            const isNativeDesktop =
              typeof window !== 'undefined' &&
              (Boolean((window as unknown as { chrome?: { webview?: unknown } }).chrome?.webview) ||
                new URLSearchParams(window.location.search).get('desktop') === 'native');
            set({
              ...(h.version ? { appVersion: h.version } : {}),
              launchMode: isNativeDesktop ? 'native' : h.launchMode || 'web',
            });
          }
        }),
      get().fetchUpdateStatus(),
      get().fetchReplays(),
      get().fetchPendingAI(),
      get().fetchMaps(),
      get().fetchSpecs(),
      get().fetchAircraft(),
      get().fetchLive(),
    ]);

    const { ui } = get();
    await get().fetchMapBundle(ui.mapId, ui.mirror);
    if (ui.layers.los) {
      void get().fetchLOS();
    }
  },

  connectWS: () => {
    if (wsInstance && (wsInstance.readyState === WebSocket.OPEN || wsInstance.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${proto}//${window.location.host}/ws`;

    try {
      const ws = new WebSocket(url);
      wsInstance = ws;

      ws.onopen = () => {
        set({ wsConnected: true });
        if (hasConnectedWS) {
          // Server likely restarted — flush cached map bundles & refetch latest dataset
          set({ mapBundles: {} });
          void get().fetchMaps();
          const { ui } = get();
          void get().fetchMapBundle(ui.mapId, ui.mirror, true);
          if (ui.layers.los) {
            void get().fetchLOS();
          }
        }
        hasConnectedWS = true;
      };

      ws.onclose = () => {
        set({ wsConnected: false });
        wsInstance = null;
        if (reconnectTimer !== null) window.clearTimeout(reconnectTimer);
        reconnectTimer = window.setTimeout(() => {
          get().connectWS();
        }, 2000);
      };

      ws.onerror = () => {
        ws.close();
      };

      ws.onmessage = (evt) => {
        try {
          const msg = JSON.parse(evt.data) as WSMessage;
          if (!msg || !msg.type) return;

          if (msg.type === 'state_sync') {
            const prev = get().ui;
            const next = normalizeUIState(msg.payload as UIState);
            applyThemeClass(next.theme);
            const mcpUpdated =
              next.mcpLog.length !== prev.mcpLog.length ||
              (next.mcpLog[0]?.ts && next.mcpLog[0]?.ts !== prev.mcpLog[0]?.ts);
            set((state) => {
              const keepLocalCam =
                cameraHeld() ||
                Boolean(state.poiGuide?.active && state.poiGuide.autoZoom) ||
                (state.deviceSyncMode === 'independent' && !mcpUpdated);
              const keepLocalView = state.deviceSyncMode === 'independent' && !mcpUpdated;
              return {
                ui: {
                  ...next,
                  camera: keepLocalCam ? state.ui.camera : next.camera,
                  activeView: keepLocalView ? state.ui.activeView : next.activeView,
                },
                lastMcpPulseAt: mcpUpdated ? Date.now() : state.lastMcpPulseAt,
              };
            });

            if (
              next.mapId !== 'live_wt' &&
              (next.mapId !== prev.mapId ||
                next.mirror !== prev.mirror ||
                !get().mapBundles[bundleCacheKey(next.mapId, next.mirror)])
            ) {
              void get().fetchMapBundle(next.mapId, next.mirror);
            }
            if (
              next.layers.los &&
              (!prev.layers.los ||
                next.layers.losAltM !== prev.layers.losAltM ||
                next.mapId !== prev.mapId ||
                next.mirror !== prev.mirror ||
                next.myTeam !== prev.myTeam ||
                next.killedIds.length !== prev.killedIds.length)
            ) {
              void get().fetchLOS();
            }
            if (
              next.replayControl.replayId &&
              next.replayControl.replayId !== get().activeMatch?.meta.id
            ) {
              void get().loadReplay(next.replayControl.replayId);
            }
          } else if (msg.type === 'replay_indexed') {
            const p = (msg.payload ?? {}) as { fileName?: string; mapLabel?: string; id?: string; aiStatus?: string };
            get().addToast({
              title: p.aiStatus === 'pending' ? translate('New Replay Queued for AI') : translate('New Replay Indexed'),
              message: p.fileName ? `${p.fileName}${p.mapLabel ? ` (${p.mapLabel})` : ''}` : translate('Replay detected & indexed'),
              level: 'success',
            });
            void get().fetchReplays();
            void get().fetchPendingAI();
          } else if (msg.type === 'pending_ai_updated') {
            if (Array.isArray(msg.payload)) {
              set({ pendingAI: msg.payload as PendingAIReplay[] });
            } else {
              void get().fetchPendingAI();
            }
          } else if (msg.type === 'ai_analysis_ready') {
            const p = (msg.payload ?? {}) as { replayId?: string; mapLabel?: string; grade?: string; headline?: string };
            get().addToast({
              title: `${translate('AI Debrief Ready')}${p.grade ? ` [${p.grade}]` : ''}`,
              message: p.headline || p.mapLabel || translate('Replay debrief published via MCP'),
              level: 'success',
            });
            void get().fetchReplays();
            void get().fetchPendingAI();
            if (p.replayId && get().activeMatch?.meta.id === p.replayId) {
              void get().loadReplay(p.replayId);
            }
          } else if (msg.type === 'update_status') {
            if (msg.payload && typeof msg.payload === 'object') {
              const prevAvail = Boolean(get().updateStatus?.updateAvailable);
              const nextSt = msg.payload as UpdateStatus;
              set({ updateStatus: nextSt });
              if (nextSt.updateAvailable && !prevAvail && nextSt.latestVersion) {
                get().addToast({
                  title: `WT-TAC v${nextSt.latestVersion} Available`,
                  message: nextSt.canAutoInstall
                    ? 'Click the green Update pill in the top bar to install & restart.'
                    : 'Click the green Update pill to open the release download.',
                  level: 'success',
                });
              }
            }
          } else if (msg.type === 'live_update') {
            if (msg.payload && typeof msg.payload === 'object') {
              set({ live: { ...DEFAULT_LIVE_STATE, ...(msg.payload as LiveState) } });
            }
          } else if (msg.type === 'toast') {
            const p = (msg.payload ?? {}) as Partial<ToastItem>;
            get().addToast({
              title: p.title ?? 'WT-TAC',
              message: p.message ?? '',
              level: p.level ?? 'info',
            });
          }
        } catch {
          // Ignore malformed frames
        }
      };
    } catch {
      set({ wsConnected: false });
    }
  },

  fetchMaps: async () => {
    try {
      const res = await fetch('/api/ne/maps', { cache: 'no-store' });
      if (!res.ok) return;
      const data = await res.json();
      const next: Record<string, NEMapBundle> = { ...get().mapBundles };
      const ingest = (b: NEMapBundle) => {
        if (b && b.mapId) {
          next[bundleCacheKey(b.mapId, !!b.mirror)] = b;
        }
      };
      if (Array.isArray(data)) {
        data.forEach(ingest);
      } else if (data && typeof data === 'object') {
        if (Array.isArray((data as { maps?: NEMapBundle[] }).maps)) {
          (data as { maps: NEMapBundle[] }).maps.forEach(ingest);
        } else if ('mapId' in data) {
          ingest(data as NEMapBundle);
        } else {
          Object.values(data as Record<string, NEMapBundle>).forEach(ingest);
        }
      }
      set({ mapBundles: next });
    } catch {
      // Backend might still be booting
    }
  },

  fetchMapBundle: async (mapId: string, mirror: boolean, force?: boolean) => {
    if (!mapId || mapId === 'live_wt') return null;
    const key = bundleCacheKey(mapId, mirror);
    const existing = get().mapBundles[key];
    if (existing && !force) return existing;

    try {
      const res = await fetch(`/api/ne/maps?mapId=${encodeURIComponent(mapId)}&mirror=${mirror}`, {
        cache: 'no-store',
      });
      if (!res.ok) return null;
      const data = await res.json();
      let found: NEMapBundle | null = null;
      const next = { ...get().mapBundles };

      const ingest = (b: NEMapBundle) => {
        if (b && b.mapId) {
          next[bundleCacheKey(b.mapId, !!b.mirror)] = b;
          if (b.mapId === mapId && !!b.mirror === mirror) found = b;
        }
      };

      if (Array.isArray(data)) data.forEach(ingest);
      else if (data && typeof data === 'object') {
        if (Array.isArray((data as { maps?: NEMapBundle[] }).maps)) {
          (data as { maps: NEMapBundle[] }).maps.forEach(ingest);
        } else if ('mapId' in data) {
          ingest(data as NEMapBundle);
        } else {
          Object.values(data as Record<string, NEMapBundle>).forEach(ingest);
        }
      }
      set({ mapBundles: next });
      return found ?? next[key] ?? null;
    } catch {
      return null;
    }
  },

  fetchReplays: async () => {
    try {
      const res = await fetch('/api/replays');
      if (!res.ok) return;
      const data = await res.json();
      const list: ReplayMeta[] = Array.isArray(data)
        ? data
        : Array.isArray((data as { replays?: ReplayMeta[] }).replays)
          ? (data as { replays: ReplayMeta[] }).replays
          : [];
      set({ replays: list });
    } catch {
      // Ignore
    }
  },

  fetchPendingAI: async () => {
    try {
      const res = await fetch('/api/replays/pending');
      if (!res.ok) return;
      const data = await res.json();
      if (Array.isArray(data)) {
        set({ pendingAI: data as PendingAIReplay[] });
      }
    } catch {
      // Ignore
    }
  },

  requestReplayAI: async (id: string, userPrompt?: string) => {
    try {
      const res = await fetch(`/api/replays/${encodeURIComponent(id)}/request-ai`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ userPrompt: userPrompt ?? '' }),
      });
      if (!res.ok) return null;
      const data = (await res.json()) as { mcpPrompt: string };
      await get().fetchPendingAI();
      await get().fetchReplays();
      return data;
    } catch {
      return null;
    }
  },

  fetchSpecs: async () => {
    try {
      const res = await fetch('/api/ne/specs');
      if (!res.ok) return;
      const data = await res.json();
      if (Array.isArray(data)) {
        const rec: Record<string, UnitSpec> = {};
        for (const item of data as UnitSpec[]) {
          if (item?.unit_class) rec[item.unit_class] = item;
        }
        set({ specs: rec });
      } else if (data && typeof data === 'object') {
        const obj = (data as { specs?: Record<string, UnitSpec> }).specs ?? (data as Record<string, UnitSpec>);
        set({ specs: obj });
      }
    } catch {
      // Ignore
    }
  },

  fetchAircraft: async () => {
    try {
      const res = await fetch('/api/aircraft');
      if (!res.ok) return;
      const data = await res.json();
      if (Array.isArray(data)) {
        set({ aircraftCatalog: data as AircraftProfile[] });
        const sel = get().ui.selectedAircraftId;
        if (sel) {
          void get().fetchAircraftPlaybook(sel);
        }
      }
    } catch {
      // Ignore
    }
  },

  fetchAircraftPlaybook: async (id: string) => {
    if (!id) {
      set({ aircraftPlaybook: null });
      return;
    }
    try {
      const res = await fetch(`/api/aircraft/playbook?id=${encodeURIComponent(id)}`);
      if (!res.ok) {
        set({ aircraftPlaybook: null });
        return;
      }
      const data = (await res.json()) as AircraftPlaybook;
      set({ aircraftPlaybook: data });
    } catch {
      set({ aircraftPlaybook: null });
    }
  },

  fetchLive: async () => {
    try {
      const res = await fetch('/api/live');
      if (!res.ok) return;
      const data = await res.json();
      if (data && typeof data === 'object') {
        set({ live: { ...DEFAULT_LIVE_STATE, ...data } });
      }
    } catch {
      // Ignore
    }
  },

  fetchTrends: async (mode?: string) => {
    set({ loadingTrends: true });
    try {
      const qs = mode && mode !== 'all' ? `?mode=${encodeURIComponent(mode)}` : '';
      const res = await fetch(`/api/trends${qs}`);
      if (res.ok) {
        const data = (await res.json()) as TrendsReport;
        set({ trends: data });
      }
    } catch {
      // Ignore
    } finally {
      set({ loadingTrends: false });
    }
  },

  fetchLOS: async () => {
    const { ui } = get();
    set({ loadingLos: true });
    try {
      const params = new URLSearchParams({
        mapId: ui.mapId,
        mirror: String(ui.mirror),
        myTeam: String(ui.myTeam),
        altM: String(Math.round(ui.layers.losAltM)),
        killedIds: ui.killedIds.join(','),
      });
      const res = await fetch(`/api/ne/los?${params.toString()}`);
      if (res.ok) {
        const data = (await res.json()) as LOSGridResponse;
        set({ losGrid: data });
      }
    } catch {
      // Ignore
    } finally {
      set({ loadingLos: false });
    }
  },

  dispatch: async (action: string, payload: Record<string, unknown> = {}) => {
    const msg = { action, type: action, payload, ...payload };
    try {
      const res = await fetch('/api/ui/dispatch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(msg),
      });
      if (res.ok) {
        const updated = await res.json();
        if (updated && typeof updated === 'object' && 'activeView' in updated) {
          const next = normalizeUIState(updated as UIState);
          if ((next.version ?? 0) >= (get().ui.version ?? 0)) {
            applyThemeClass(next.theme);
            // Solo mode keeps this device's own tab and camera: the server's copy still holds the other devices' view.
            set((state) => ({
              ui:
                state.deviceSyncMode === 'independent'
                  ? { ...next, camera: state.ui.camera, activeView: state.ui.activeView }
                  : cameraHeld()
                    ? { ...next, camera: state.ui.camera }
                    : next,
            }));
          }
        }
      }
    } catch {
      // Optimistic state already applied
    }
  },

  setView: (view: ActiveViewType) => {
    set((s) => ({ ui: { ...s.ui, activeView: view } }));
    if (get().deviceSyncMode === 'mirror') {
      void get().dispatch('setView', { activeView: view, view });
    }
  },

  setTheme: (theme: ThemeType) => {
    applyThemeClass(theme);
    set((s) => ({ ui: { ...s.ui, theme } }));
    void get().dispatch('setTheme', { theme });
  },

  setMap: (mapId: string, mirror?: boolean, myTeam?: number) => {
    const cur = get().ui;
    const nextMirror = mirror ?? cur.mirror;
    const nextTeam = myTeam ?? cur.myTeam;
    set((s) => ({
      ui: {
        ...s.ui,
        mapId,
        mirror: nextMirror,
        myTeam: nextTeam,
        selectedAfId: undefined,
        selectedTargetKey: undefined,
        activePlan: null,
      },
    }));
    void get().fetchMapBundle(mapId, nextMirror);
    void get().dispatch('setMap', { mapId, mirror: nextMirror, myTeam: nextTeam });
    if (get().ui.layers.los) {
      void get().fetchLOS();
    }
  },

  toggleLayer: (key: keyof LayerToggles, value?: boolean | number | string) => {
    const cur = get().ui.layers[key];
    const nextVal = value !== undefined ? value : typeof cur === 'boolean' ? !cur : cur;
    set((s) => ({
      ui: {
        ...s.ui,
        layers: {
          ...s.ui.layers,
          [key]: nextVal,
        },
      },
    }));
    void get().dispatch('toggleLayer', { key, value: nextVal, layers: { [key]: nextVal } });
    if (key === 'liveAutoSync' && nextVal === true) {
      const lv = get().live;
      if (lv.inMatch && lv.detectedMapId) {
        get().setMap(lv.detectedMapId, Boolean(lv.detectedMirror), lv.detectedMyTeam || get().ui.myTeam);
      }
    }
    if (key === 'los' || key === 'losAltM') {
      if (get().ui.layers.los) {
        void get().fetchLOS();
      }
    }
  },

  setCamera: (cx: number, cz: number, zoom: number, followPlayerId?: number) => {
    set((s) => ({
      ui: {
        ...s.ui,
        camera: { cx, cz, zoom, followPlayerId },
      },
    }));
    if (get().deviceSyncMode !== 'mirror') return;
    cameraHeldUntil = Date.now() + 600;
    if (cameraSyncTimer !== null) window.clearTimeout(cameraSyncTimer);
    cameraSyncTimer = window.setTimeout(() => {
      void get().dispatch('setCamera', { cx, cz, zoom, followPlayerId });
    }, 180);
  },

  setCameraLocal: (cx: number, cz: number, zoom: number) => {
    set((s) => ({
      ui: {
        ...s.ui,
        camera: { ...s.ui.camera, cx, cz, zoom },
      },
    }));
  },

  toggleKilled: (key: string) => {
    const prev = get().ui.killedIds;
    const exists = prev.includes(key);
    const next = exists ? prev.filter((k) => k !== key) : [...prev, key];
    set((s) => ({ ui: { ...s.ui, killedIds: next } }));
    void get().dispatch('toggleKilled', { key, dead: !exists });
    if (get().ui.layers.los) {
      void get().fetchLOS();
    }
  },

  selectAirfield: (afId: string) => {
    set((s) => ({ ui: { ...s.ui, selectedAfId: afId } }));
    void get().dispatch('selectAirfield', { selectedAfId: afId });
  },

  selectTarget: (targetKey: string) => {
    set((s) => ({ ui: { ...s.ui, selectedTargetKey: targetKey } }));
    void get().dispatch('selectTarget', { selectedTargetKey: targetKey });
  },

  selectAircraft: (aircraftId: string, loadout = 'auto') => {
    set((s) => ({
      ui: {
        ...s.ui,
        selectedAircraftId: aircraftId,
        selectedLoadout: loadout,
      },
      ...(aircraftId ? {} : { aircraftPlaybook: null }),
    }));
    void get().dispatch('selectAircraft', {
      selectedAircraftId: aircraftId,
      selectedLoadout: loadout,
    });
    if (aircraftId) {
      void get().fetchAircraftPlaybook(aircraftId);
    }
  },

  setActiveMission: (mission: MissionType) => {
    set((s) => ({ ui: { ...s.ui, activeMission: mission } }));
    void get().dispatch('setActiveMission', { activeMission: mission });
  },

  probeMapPhysics: async (req: MapProbeRequest) => {
    try {
      const res = await fetch('/api/map/probe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(req),
      });
      if (!res.ok) return null;
      return (await res.json()) as MapProbeResponse;
    } catch {
      return null;
    }
  },

  clearPlan: () => {
    set((s) => {
      const nextLayers = { ...s.ui.customLayers };
      for (const k of Object.keys(nextLayers)) {
        if (k.startsWith('strategy_')) delete nextLayers[k];
      }
      return {
        ui: {
          ...s.ui,
          activePlan: null,
          customLayers: nextLayers,
        },
      };
    });
    void get().dispatch('clearPlan', {});
  },

  clearAllCustomLayers: () => {
    set((s) => ({ ui: { ...s.ui, customLayers: {} } }));
    void get().dispatch('map_manage_layers', { op: 'clear_all' });
  },

  clearAllWidgets: () => {
    set((s) => ({ ui: { ...s.ui, customWidgets: {} } }));
    void get().dispatch('clearAllWidgets', {});
  },

  toggleCustomLayer: (id: string, visible?: boolean, opacity?: number) => {
    const layer = get().ui.customLayers[id];
    if (!layer) return;
    const nextLayer = {
      ...layer,
      visible: visible !== undefined ? visible : !layer.visible,
      opacity: opacity !== undefined ? opacity : layer.opacity,
    };
    set((s) => ({
      ui: {
        ...s.ui,
        customLayers: {
          ...s.ui.customLayers,
          [id]: nextLayer,
        },
      },
    }));
    void get().dispatch('toggleCustomLayer', {
      id,
      visible: nextLayer.visible,
      opacity: nextLayer.opacity,
    });
  },

  removeCustomLayer: (id: string) => {
    set((s) => {
      const copy = { ...s.ui.customLayers };
      delete copy[id];
      return { ui: { ...s.ui, customLayers: copy } };
    });
    void get().dispatch('removeCustomLayer', { id });
  },

  loadReplay: async (id: string) => {
    set({ loadingMatch: true });
    try {
      const res = await fetch(`/api/replays/${encodeURIComponent(id)}`);
      if (!res.ok) {
        if (res.status === 404 || res.status === 400) {
          await get().decodeReplay(id);
          return;
        }
        throw new Error(`HTTP ${res.status}`);
      }
      const match = (await res.json()) as DecodedMatch;
      const isNewReplay = get().activeMatch?.meta.id !== id;
      if (match.header.gameType === 'nuclear_escalation' && match.header.mapId) {
        void get().fetchMapBundle(match.header.mapId, !!match.header.isMirror);
      }

      // Preserve MCP/server-set timestamp when hydrating the same replayId; otherwise jump to first active track time
      const rcCur = get().ui.replayControl;
      const hasPresetTime = rcCur.replayId === id && rcCur.currentTimeSec > 0;
      let startSec = rcCur.currentTimeSec;
      if (isNewReplay && !hasPresetTime) {
        const focusTracks = (match.tracks ?? []).filter((tr) => tr.playerId === match.review?.playerId && tr.pts?.length);
        const pool = focusTracks.length > 0 ? focusTracks : (match.tracks ?? []).filter((tr) => tr.pts?.length);
        if (pool.length > 0) {
          const earliest = Math.min(...pool.map((tr) => tr.startSec));
          const dur = Math.max(1, match.header.durationS || 1);
          startSec = Math.min(dur, earliest > 10 ? earliest + 5 : Math.min(20, dur));
        } else {
          startSec = 0;
        }
      }

      set((s) => {
        // Hydrate persisted AI analysis layers & annotations cleanly when switching replays
        let nextCustom = s.ui.customLayers;
        let nextAnns = s.ui.timelineAnnotations;
        if (isNewReplay) {
          nextCustom = Object.fromEntries(
            Object.entries(s.ui.customLayers).filter(([, l]) => l.scope !== 'replay'),
          );
          if (match.aiAnalysis?.layers) {
            for (const l of match.aiAnalysis.layers) {
              nextCustom[l.id] = { ...l, scope: 'replay' };
            }
          }
          nextAnns = match.aiAnalysis?.annotations ?? [];
        }
        return {
          activeMatch: match,
          ui: {
            ...s.ui,
            customLayers: nextCustom,
            timelineAnnotations: nextAnns,
            replayControl: {
              ...s.ui.replayControl,
              replayId: id,
              playing: isNewReplay ? false : s.ui.replayControl.playing,
              currentTimeSec: startSec,
              focusPlayerId: isNewReplay ? match.review?.playerId : s.ui.replayControl.focusPlayerId,
            },
          },
        };
      });
      void get().dispatch('loadReplay', { replayId: id, currentTimeSec: startSec }).then(() => {
        if (isNewReplay && match.aiAnalysis) {
          for (const l of match.aiAnalysis.layers ?? []) {
            void get().dispatch('map_upsert_layer', { layer: { ...l, scope: 'replay' } });
          }
          if (match.aiAnalysis.annotations?.length) {
            void get().dispatch('ui_set_timeline_annotations', {
              mode: 'replace',
              annotations: match.aiAnalysis.annotations,
            });
          }
        }
      });
    } catch (err) {
      get().addToast({
        title: translate('Failed to Load Replay'),
        message: err instanceof Error ? err.message : translate('Unable to fetch replay'),
        level: 'error',
      });
    } finally {
      set({ loadingMatch: false });
    }
  },

  decodeReplay: async (id: string) => {
    set({ decodingId: id, loadingMatch: true });
    try {
      let res = await fetch(`/api/replays/${encodeURIComponent(id)}/decode`, {
        method: 'POST',
      });
      if (res.status === 404) {
        res = await fetch('/api/replays/decode', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ id }),
        });
      }
      if (!res.ok) {
        throw new Error(await res.text() || `HTTP ${res.status}`);
      }
      const data = await res.json();
      if (data && typeof data === 'object' && 'header' in data && 'tracks' in data) {
        const match = data as DecodedMatch;
        if (match.header.gameType === 'nuclear_escalation' && match.header.mapId) {
          void get().fetchMapBundle(match.header.mapId, !!match.header.isMirror);
        }
        const focusTracks = (match.tracks ?? []).filter((tr) => tr.playerId === match.review?.playerId && tr.pts?.length);
        const pool = focusTracks.length > 0 ? focusTracks : (match.tracks ?? []).filter((tr) => tr.pts?.length);
        let startSec = 0;
        if (pool.length > 0) {
          const earliest = Math.min(...pool.map((tr) => tr.startSec));
          const dur = Math.max(1, match.header.durationS || 1);
          startSec = Math.min(dur, earliest > 10 ? earliest + 5 : Math.min(20, dur));
        }
        set((s) => ({
          activeMatch: match,
          ui: {
            ...s.ui,
            replayControl: {
              ...s.ui.replayControl,
              replayId: match.meta.id,
              playing: false,
              currentTimeSec: startSec,
              focusPlayerId: match.review?.playerId,
            },
          },
        }));
      }
      get().addToast({
        title: translate('Replay Decoded'),
        message: translate('Carved full telemetry & weapon stats for {id}', { id }),
        level: 'success',
      });
      await get().fetchReplays();
      if (!data || !('tracks' in data)) {
        await get().loadReplay(id);
      }
    } catch (err) {
      get().addToast({
        title: translate('Decode Failed'),
        message: err instanceof Error ? err.message : translate('Error decoding .wrpl'),
        level: 'error',
      });
    } finally {
      set({ decodingId: null, loadingMatch: false });
    }
  },

  scanReplays: async () => {
    set({ scanningReplays: true });
    try {
      const res = await fetch('/api/replays/scan', { method: 'POST' });
      if (res.ok) {
        await get().fetchReplays();
        get().addToast({
          title: translate('Replay Folder Scanned'),
          message: translate('Indexed {count} replay(s)', { count: get().replays.length }),
          level: 'info',
        });
      }
    } catch {
      // Ignore
    } finally {
      set({ scanningReplays: false });
    }
  },

  setReplayControl: (patch: Partial<ReplayControlState>) => {
    set((s) => ({
      ui: {
        ...s.ui,
        replayControl: {
          ...s.ui.replayControl,
          ...patch,
        },
      },
    }));
    // Only dispatch structural control updates (avoid flooding WS on every animation frame tick)
    const keys = Object.keys(patch);
    if (!(keys.length === 1 && keys[0] === 'currentTimeSec' && get().ui.replayControl.playing)) {
      void get().dispatch('setReplayControl', patch as Record<string, unknown>);
    }
  },

  setMcpModalOpen: (open: boolean) =>
    set((s) => ({ mcpModalOpen: open, mcpModalTab: open ? 'mcp' : s.mcpModalTab })),
  openMcpModal: (tab = 'mcp') => set({ mcpModalOpen: true, mcpModalTab: tab }),
  setRulerMode: (on: boolean) => set({ rulerMode: on }),
  setRulerCoords: (coords) => set({ rulerCoords: coords }),
  setInspectorTab: (tab) => set({ inspectorTab: tab }),
  setDrawerOpen: (open) => set({ drawerOpen: open }),
  setHoveredTargetKey: (key) => set({ hoveredTargetKey: key }),

  startPoiGuide: (siteKey: string, initialSubId?: string) => {
    const state = get();
    const { ui, mapBundles, live, aircraftCatalog, lastPoiWeaponId } = state;
    const bundle =
      mapBundles[`${ui.mapId}:${ui.mirror ? 'mirror' : 'std'}`] ??
      mapBundles[`${ui.mapId}:std`];
    const target = resolveGuidedTarget(bundle, siteKey);
    const resolvedKey = target ? target.key : siteKey;
    const rot = target?.kind === 'sam' ? live.samRotations?.[resolvedKey] ?? live.samStatuses?.[resolvedKey]?.rotation : undefined;
    const ordered = target ? buildPoiSubTargetsForTarget(target, rot) : [];
    const firstSubId = initialSubId ?? ordered[0]?.id ?? `${resolvedKey}:pad:0`;
    const rec = recommendOrdnanceForCraft(live.playerCraft, aircraftCatalog);
    const weaponId = lastPoiWeaponId || rec.defaultId;

    if (ui.layers.liveFollowPlayer) {
      get().toggleLayer('liveFollowPlayer', false);
    }
    if (ui.activeView !== 'tactical') {
      get().setView('tactical');
    }
    if (target?.kind === 'airfield') {
      get().selectAirfield(resolvedKey.replace(/^af:/, ''));
      get().selectTarget(resolvedKey);
    } else {
      get().selectTarget(resolvedKey);
    }
    set({
      poiGuide: {
        active: true,
        siteKey: resolvedKey,
        activeSubId: firstSubId,
        completedSubIds: [],
        weaponId,
        autoZoom: true,
        audioTone: true,
        simSpi: undefined,
      },
    });
  },

  stopPoiGuide: () => set({ poiGuide: null }),

  setPoiGuideSub: (subId: string) => {
    set((s) =>
      s.poiGuide
        ? { poiGuide: { ...s.poiGuide, activeSubId: subId, autoZoom: true } }
        : s,
    );
  },

  completeAndAdvancePoiSub: (orderedSubIds: string[]) => {
    set((s) => {
      if (!s.poiGuide) return s;
      const done = s.poiGuide.completedSubIds.includes(s.poiGuide.activeSubId)
        ? s.poiGuide.completedSubIds
        : [...s.poiGuide.completedSubIds, s.poiGuide.activeSubId];
      const curIdx = orderedSubIds.indexOf(s.poiGuide.activeSubId);
      let nextSubId = s.poiGuide.activeSubId;
      for (let step = 1; step <= orderedSubIds.length; step++) {
        const cand = orderedSubIds[(Math.max(curIdx, 0) + step) % orderedSubIds.length];
        if (!done.includes(cand)) {
          nextSubId = cand;
          break;
        }
      }
      return {
        poiGuide: {
          ...s.poiGuide,
          completedSubIds: done,
          activeSubId: nextSubId,
          autoZoom: true,
        },
      };
    });
  },

  setPoiGuideWeapon: (weaponId: string, customRadiusM?: number) => {
    set((s) => ({
      lastPoiWeaponId: weaponId,
      poiGuide: s.poiGuide
        ? { ...s.poiGuide, weaponId, customRadiusM }
        : null,
    }));
  },

  setPoiGuideAutoZoom: (on: boolean) => {
    set((s) => (s.poiGuide ? { poiGuide: { ...s.poiGuide, autoZoom: on } } : s));
  },

  setPoiGuideAudioTone: (on: boolean) => {
    set((s) => (s.poiGuide ? { poiGuide: { ...s.poiGuide, audioTone: on } } : s));
  },

  setPoiGuideSimSpi: (pos) => {
    set((s) => (s.poiGuide ? { poiGuide: { ...s.poiGuide, simSpi: pos } } : s));
  },

  setSamManualRotation: async (siteKey: string, siteLabel: string, deltaDeg: number, clear = false) => {
    const normDeg = Math.round((((deltaDeg % 360) + 360) % 360) * 10) / 10;
    const nowMs = Date.now();
    // Optimistically update local LiveState so dial rotation feels instantaneous at 60fps
    set((s) => {
      const nextRots = { ...(s.live.samRotations ?? {}) };
      if (clear) {
        delete nextRots[siteKey];
      } else {
        nextRots[siteKey] = {
          siteKey,
          siteLabel,
          locked: true,
          source: 'manual',
          confidence: 'manual',
          deltaDeg: normDeg,
          errorM: 0,
          matchedObs: nextRots[siteKey]?.matchedObs ?? 0,
          lockedAtMs: nextRots[siteKey]?.lockedAtMs ?? nowMs,
          updatedAtMs: nowMs,
        };
      }
      const nextStatuses = s.live.samStatuses ? { ...s.live.samStatuses } : undefined;
      if (nextStatuses && nextStatuses[siteKey]) {
        nextStatuses[siteKey] = {
          ...nextStatuses[siteKey],
          rotation: clear ? undefined : nextRots[siteKey],
        };
      }
      // If POI Guide is active on this site, auto-switch PAD CTR <-> RDR 1 cleanly
      let nextPoi = s.poiGuide;
      if (nextPoi?.active && nextPoi.siteKey === siteKey) {
        if (!clear && nextPoi.activeSubId.endsWith(':pad:0')) {
          nextPoi = { ...nextPoi, activeSubId: `${siteKey}:T:0` };
        } else if (clear && !nextPoi.activeSubId.includes(':C:')) {
          nextPoi = { ...nextPoi, activeSubId: `${siteKey}:pad:0` };
        }
      }
      return {
        live: {
          ...s.live,
          samRotations: nextRots,
          ...(nextStatuses ? { samStatuses: nextStatuses } : {}),
        },
        poiGuide: nextPoi,
      };
    });

    try {
      await fetch('/api/live/sam-rotation', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ siteKey, siteLabel, deltaDeg: normDeg, clear }),
      });
    } catch {
      // Optimistic local state remains usable offline
    }
  },

  setSamBoardOpen: (open: boolean) => set({ samBoardOpen: open }),

  setAiCopilotOpen: (open: boolean) => set({ aiCopilotOpen: open }),
  setUpdateModalOpen: (open: boolean) => set({ updateModalOpen: open }),

  fetchUpdateStatus: async () => {
    try {
      const res = await fetch('/api/update/status');
      if (res.ok) {
        const data = (await res.json()) as UpdateStatus;
        set({ updateStatus: data });
      }
    } catch {
      // Ignore
    }
  },

  checkForUpdates: async () => {
    set((s) =>
      s.updateStatus ? { updateStatus: { ...s.updateStatus, state: 'checking', error: '' } } : s,
    );
    try {
      const res = await fetch('/api/update/check', { method: 'POST' });
      if (res.ok) {
        const data = (await res.json()) as UpdateStatus;
        set({ updateStatus: data });
      }
    } catch (err) {
      get().addToast({
        title: 'Update check failed',
        message: err instanceof Error ? err.message : 'Network error',
        level: 'error',
      });
    }
  },

  applyUpdate: async () => {
    try {
      const res = await fetch('/api/update/apply', { method: 'POST' });
      const data = await res.json();
      if (!res.ok) {
        get().addToast({
          title: 'Cannot auto-update',
          message: (data as { error?: string })?.error || `HTTP ${res.status}`,
          level: 'error',
        });
        return;
      }
      set({ updateStatus: data as UpdateStatus });
    } catch (err) {
      get().addToast({
        title: 'Update failed',
        message: err instanceof Error ? err.message : 'Network error',
        level: 'error',
      });
    }
  },

  openInBrowser: async () => {
    try {
      await fetch('/api/system/open-browser', { method: 'POST' });
      get().addToast({
        title: 'Opened in Browser',
        message: 'WT-TAC web page opened in your default browser.',
        level: 'info',
      });
    } catch {
      // Ignore
    }
  },

  setDeviceSyncMode: (mode: 'independent' | 'mirror') => {
    try {
      window.localStorage?.setItem('wt_tac_sync_mode', mode);
    } catch {
      // Ignore storage errors
    }
    set({ deviceSyncMode: mode });
  },

  addToast: (toast) => {
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    const item: ToastItem = { ...toast, id, ts: Date.now() };
    set((s) => ({ toasts: [item, ...s.toasts].slice(0, 5) }));
    window.setTimeout(() => {
      get().dismissToast(id);
    }, 5500);
  },

  dismissToast: (id: string) => {
    set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
  },
}));
