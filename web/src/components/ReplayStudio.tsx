import { translate, type Message, useLanguage, categoryLabel, outcomeLabel } from '../i18n';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  Box,
  CheckCircle2,
  ClipboardCopy,
  Crosshair,
  Eye,
  EyeOff,
  HelpCircle,
  Layers,
  Map as MapIcon,
  Pause,
  Play,
  Radar,
  RotateCcw,
  Send,
  ShieldAlert,
  Skull,
  Trash2,
  Trophy,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import { canvasDpr } from '../utils/phone';
import { useTacStore } from '../store/useTacStore';
import { InfoTip, SectionHeader, ToggleSwitch } from './ui/InfoTip';
import { TacIntelIcon } from './ui/TacIcons';
import type { AirfieldSite, NEMapBundle, SamSite } from '../types';
import { renderCustomLayers, type CanvasHitItem } from '../utils/customLayers';
import {
  buildBallisticTrajectories,
  filterBallistics,
  listSpecificMunitionTypes,
  MUNITION_CLASS_META,
  sampleBallisticAtTime,
  type MunitionClass,
  type MunitionMode,
} from '../utils/ballistics';
import {
  computeRobustAirBounds,
  computeScaleBar,
  computeZoomIconScale,
  drawAewRadarSymbol,
  drawAircraftSymbol,
  drawAirfieldSymbol,
  drawBaseSymbol,
  drawGridAndKeypads,
  drawMovementVector,
  drawPillLabel,
  drawSamBatterySymbol,
  drawShipSymbol,
  formatCraftName,
  type LabelBox,
  type LabelQueueItem,
} from '../utils/mapRender';
import {
  buildNarratorScript,
  formatWeaponLabel,
  type NarratorCue,
  type SelectedReplayEntity,
} from '../utils/replayAnalytics';
import {
  formatClock,
  formatGridKeypad,
  kmToPx,
  resolveMapAssetUrls,
  sampleTrackAtTime,
  screenToWorld,
  worldToScreen,
  type MapViewport,
} from '../utils/tactical';
import { AgentWidgetDock } from './AgentWidgetDock';
import { Replay3DCanvas, type Camera3DMode } from './replay/Replay3DCanvas';
import {
  DeathAutopsyPanel,
  ScoreRackersPanel,
  UnitInspectorPanel,
} from './replay/ReplayInspectorPanels';
import { ReplayNarratorBar } from './replay/ReplayNarratorBar';

type RightTab = 'ai' | 'unit' | 'deaths' | 'leaders' | 'events' | 'layers';
type EventFilter = 'all' | 'mine' | 'kills' | 'nukes' | 'ordnance';
type ReplayHitItem = CanvasHitItem & { entity?: SelectedReplayEntity };

interface RoadEntry {
  name: string;
  surface: string;
  points: [number, number, number][];
}

interface CapturedMapMeta {
  key: string;
  mapId: string;
  minKm: number;
  minZKm: number;
  maxKm: number;
  maxZKm: number;
  spanKm: number;
}

const SPEED_OPTIONS = [1, 3, 5, 15, 30, 60, 120];
const TRAIL_PRESETS = [
  { v: 0, label: 'Off' },
  { v: 60, label: '60s' },
  { v: 90, label: '90s' },
  { v: 180, label: '3m' },
  { v: -1, label: 'Full' },
];
const LABEL_MODES = [
  { v: 'smart', label: 'Smart' },
  { v: 'focus', label: 'Focus' },
  { v: 'all', label: 'All' },
  { v: 'off', label: 'Off' },
] as const;
const MUNITION_MODES: { v: MunitionMode; label: Message; short: Message; title: Message }[] = [
  { v: 'all', label: 'All Munitions', short: 'All', title: 'Show all missiles, SAMs, bombs & nukes' },
  { v: 'player', label: 'My Shots', short: 'Me', title: 'Show only munitions fired by focused player' },
  { v: 'lethal_all', label: 'All Lethal', short: 'Lethal', title: 'Show only munitions that scored kills' },
  { v: 'lethal_me', label: 'Shot Me', short: 'Shot Me', title: 'Show only missiles/SAMs that shot YOU down' },
  { v: 'lethal_enemy', label: 'Shot Enemy', short: 'Enemy', title: 'Show only lethal munitions that killed enemies' },
  { v: 'off', label: 'Off', short: 'Off', title: 'Hide all munitions' },
];
const MUNITION_CLASSES: MunitionClass[] = ['arh', 'ir', 'sam', 'agm', 'bomb', 'nuke'];

const replayImgCache = new Map<string, HTMLImageElement>();
const replayRoadCache = new Map<string, RoadEntry[]>();

function loadCachedImg(url: string, onLoad: () => void): HTMLImageElement | null {
  if (!url) return null;
  const cached = replayImgCache.get(url);
  if (cached) {
    return cached.complete && cached.naturalWidth > 0 ? cached : null;
  }
  const img = new Image();
  img.crossOrigin = 'anonymous';
  img.onload = onLoad;
  img.onerror = () => {
    // Keep missing entry so we don't spam retries
  };
  img.src = url;
  replayImgCache.set(url, img);
  return null;
}

function renderMdLine(line: string): React.ReactNode {
  const parts = line.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return (
        <strong key={idx} className="font-bold text-cyan-300">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith('`') && part.endsWith('`')) {
      return (
        <code
          key={idx}
          className="px-1 py-0.5 rounded font-mono-tac text-[10px]"
          style={{ backgroundColor: 'var(--surface-2)', color: 'var(--accent)' }}
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return <React.Fragment key={idx}>{part}</React.Fragment>;
  });
}

export const ReplayStudio: React.FC = () => {
  const language = useLanguage();
  const ui = useTacStore((s) => s.ui);
  const activeMatch = useTacStore((s) => s.activeMatch);
  const loadingMatch = useTacStore((s) => s.loadingMatch);
  const replays = useTacStore((s) => s.replays);
  const pendingAI = useTacStore((s) => s.pendingAI);
  const mapBundles = useTacStore((s) => s.mapBundles);
  const fetchMapBundle = useTacStore((s) => s.fetchMapBundle);
  const loadReplay = useTacStore((s) => s.loadReplay);
  const requestReplayAI = useTacStore((s) => s.requestReplayAI);
  const followPausedRef = useRef(false);
  const applyReplayControl = useTacStore((s) => s.setReplayControl);
  const setReplayControl = useCallback<typeof applyReplayControl>(
    (patch) => {
      if (patch.focusPlayerId) followPausedRef.current = false; // focusing a jet, even the same one, follows it again
      applyReplayControl(patch);
    },
    [applyReplayControl],
  );
  const toggleCustomLayer = useTacStore((s) => s.toggleCustomLayer);
  const removeCustomLayer = useTacStore((s) => s.removeCustomLayer);
  const setView = useTacStore((s) => s.setView);
  const addToast = useTacStore((s) => s.addToast);

  const [rightTab, setRightTab] = useState<RightTab>('ai');
  const [eventFilter, setEventFilter] = useState<EventFilter>('all');
  const [showCurtains, setShowCurtains] = useState<boolean>(true);
  const [showDomes, setShowDomes] = useState<boolean>(true);
  const [selectedEntity, setSelectedEntity] = useState<SelectedReplayEntity | null>(null);
  const [comparePlayerId, setComparePlayerId] = useState<number | null>(null);
  const [jumpTarget3D, setJumpTarget3D] = useState<{ x: number; z: number; altM?: number; seq: number } | null>(null);
  const [legendOpen, setLegendOpen] = useState(false);
  const [replayDrawerOpen, setReplayDrawerOpen] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth >= 1100 : true,
  );
  const [aiQuestion, setAiQuestion] = useState('');
  const [requestingAI, setRequestingAI] = useState(false);
  const [lastPrompt, setLastPrompt] = useState('');
  const [capturedMap, setCapturedMap] = useState<CapturedMapMeta | null>(null);
  const [cam, setCam] = useState({ cx: 0, cz: 0, zoom: 1.05 });
  const [size, setSize] = useState({ w: 800, h: 600 });
  const [dpr, setDpr] = useState(() => canvasDpr());
  const [assetTick, setAssetTick] = useState(0);
  const [cursorWorld, setCursorWorld] = useState<{ x: number; z: number } | null>(null);
  const [hovered, setHovered] = useState<{ x: number; y: number; item: ReplayHitItem } | null>(null);

  const containerRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const hitsRef = useRef<ReplayHitItem[]>([]);
  const dragRef = useRef<{ active: boolean; sx: number; sy: number; cx: number; cz: number; moved: boolean }>({
    active: false,
    sx: 0,
    sy: 0,
    cx: 0,
    cz: 0,
    moved: false,
  });
  const pointersRef = useRef<Map<number, { x: number; y: number }>>(new Map());
  const camRef = useRef(cam);
  camRef.current = cam;
  const pendingCamRef = useRef<typeof cam | null>(null);
  const camFrameRef = useRef(0);
  const pinchRef = useRef<{
    startDist: number;
    startZoom: number;
    anchorWx: number;
    anchorWz: number;
  } | null>(null);

  const rc = ui.replayControl;
  const viewMode = (rc.viewMode === '3d' ? '3d' : '2d') as '2d' | '3d';
  const camera3DMode = (
    rc.camera3DMode === 'chase' || rc.camera3DMode === 'iso' ? rc.camera3DMode : 'orbit'
  ) as Camera3DMode;
  const elevScale = typeof rc.elevScale === 'number' && rc.elevScale >= 1 ? rc.elevScale : 2.5;
  const setViewMode = useCallback((m: '2d' | '3d') => setReplayControl({ viewMode: m }), [setReplayControl]);
  const setCamera3DMode = useCallback(
    (m: Camera3DMode) => setReplayControl({ camera3DMode: m }),
    [setReplayControl],
  );
  const setElevScale = useCallback((sc: number) => setReplayControl({ elevScale: sc }), [setReplayControl]);

  const munitionMode = (
    rc.munitionMode || (rc.showOrdnance === false ? 'off' : 'all')
  ) as MunitionMode;
  const munitionTypes = rc.munitionTypes ?? [];
  const showBallisticArcs = rc.showBallisticArcs !== false;
  const showMunitionLabels = rc.showMunitionLabels !== false;

  const durationS = Math.max(1, activeMatch?.header.durationS || 1);
  const isNE = activeMatch?.header.gameType === 'nuclear_escalation';
  const isMirror = Boolean(activeMatch?.header.isMirror);
  const myTeam = activeMatch?.review?.team || 2;
  const showLabels = rc.showLabels !== false;
  const labelMode = (rc.labelMode || (showLabels ? 'smart' : 'off')) as 'smart' | 'focus' | 'all' | 'off';
  const trailWindowSec = rc.trailWindowSec ?? (rc.showFullTrail ? -1 : 90);
  const showVectors = rc.showVectors !== false;
  const showKills = rc.showKills !== false;
  const showNukes = rc.showNukes !== false;
  const showSams = rc.showSams !== false;
  const showRings = rc.showRings !== false;
  const showAirfields = rc.showAirfields !== false;
  const showBases = rc.showBases !== false;
  const showGrid = rc.showGrid !== false;
  const showTopo = rc.showTopo !== false;
  const topoAlpha = rc.topoAlpha ?? 0.45;
  const showRoads = rc.showRoads !== false;
  const showAiLayers = rc.showAiLayers !== false;

  // Ensure exact NE bundle (including Mirror variant!) is fetched whenever activeMatch changes
  useEffect(() => {
    if (!activeMatch || !isNE) return;
    const mapId = activeMatch.header.mapId || 'city';
    void fetchMapBundle(mapId, isMirror);
  }, [activeMatch?.meta.id, isNE, isMirror, fetchMapBundle]);

  // Attempt loading captured War Thunder /map.img metadata for non-NE maps (Air RB / Ground)
  useEffect(() => {
    setCapturedMap(null);
    if (!activeMatch || isNE || !activeMatch.header.mapId) return;
    let cancelled = false;
    fetch(`/api/maps/captured/${encodeURIComponent(activeMatch.header.mapId)}`)
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (!cancelled && data && data.available !== false && data.spanKm > 0) {
          setCapturedMap(data as CapturedMapMeta);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [activeMatch?.meta.id, activeMatch?.header.mapId, isNE]);

  // Auto-select AI Debrief tab & reset selection when switching matches
  useEffect(() => {
    if (!activeMatch) return;
    setSelectedEntity(null);
    setComparePlayerId(null);
    if (activeMatch.aiAnalysis) {
      setRightTab('ai');
    }
  }, [activeMatch?.meta.id, activeMatch?.aiAnalysis?.generatedAt]);

  // Compute earliest active track time (for join-in-progress shading & auto-seek)
  const firstActiveSec = useMemo(() => {
    if (!activeMatch) return 0;
    const focusTracks = (activeMatch.tracks ?? []).filter(
      (tr) => tr.playerId === activeMatch.review?.playerId && (tr.pts?.length ?? 0) > 0,
    );
    const pool =
      focusTracks.length > 0
        ? focusTracks
        : (activeMatch.tracks ?? []).filter((tr) => (tr.pts?.length ?? 0) > 0);
    if (pool.length === 0) return 0;
    return Math.min(...pool.map((tr) => tr.startSec));
  }, [activeMatch]);

  // Exact NE bundle matching activeMatch.header.isMirror
  const neBundle: NEMapBundle | undefined = useMemo(() => {
    if (!activeMatch || !isNE) return undefined;
    const mapId = activeMatch.header.mapId || 'city';
    return mapBundles[`${mapId}:${isMirror ? 'mirror' : 'std'}`];
  }, [activeMatch, isNE, isMirror, mapBundles]);

  // Load vector road network for NE maps
  useEffect(() => {
    if (!activeMatch || !isNE) return;
    const mapId = activeMatch.header.mapId || 'city';
    const assets = resolveMapAssetUrls(neBundle, mapId);
    if (!assets.roadsUrl || replayRoadCache.has(assets.roadsUrl)) return;
    fetch(assets.roadsUrl)
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (Array.isArray(data)) {
          replayRoadCache.set(assets.roadsUrl, data as RoadEntry[]);
          setAssetTick((t) => t + 1);
        } else if (data && Array.isArray((data as { roads?: RoadEntry[] }).roads)) {
          replayRoadCache.set(assets.roadsUrl, (data as { roads: RoadEntry[] }).roads);
          setAssetTick((t) => t + 1);
        }
      })
      .catch(() => {});
  }, [activeMatch, isNE, neBundle]);

  // Compute battle bounds (4K terrain for NE, outlier-resistant tactical bounds for Air RB)
  const bounds = useMemo(() => {
    if (!activeMatch) {
      return { minKm: -65.536, spanKm: 131.072, cx: 0, cz: 0 };
    }
    if (isNE) {
      const mapId = activeMatch.header.mapId || 'city';
      const assets = resolveMapAssetUrls(neBundle, mapId);
      // Center around actual battle/focus area if mirror or huge map
      return { minKm: assets.minKm, spanKm: assets.spanKm, cx: 0, cz: 0 };
    }
    if (capturedMap && capturedMap.spanKm > 0) {
      const cx = capturedMap.minKm + capturedMap.spanKm / 2;
      const cz = capturedMap.maxZKm - capturedMap.spanKm / 2;
      return { minKm: capturedMap.minKm, spanKm: capturedMap.spanKm, cx, cz };
    }
    return computeRobustAirBounds(activeMatch.tracks, activeMatch.kills, activeMatch.header.mapSpanKm);
  }, [activeMatch, isNE, neBundle, capturedMap]);

  // Reset camera when match switches
  useEffect(() => {
    if (!activeMatch) return;
    if (isNE && (activeMatch.tracks?.length ?? 0) > 0) {
      const focusTracks = activeMatch.tracks.filter(
        (tr) => tr.playerId === activeMatch.review?.playerId && tr.pts?.length,
      );
      if (focusTracks.length > 0) {
        const rb = computeRobustAirBounds(focusTracks, activeMatch.kills, bounds.spanKm);
        setCam({ cx: rb.cx, cz: rb.cz, zoom: Math.max(1.25, Math.min(3.5, bounds.spanKm / Math.max(40, rb.spanKm))) });
        return;
      }
    }
    setCam({ cx: bounds.cx, cz: bounds.cz, zoom: 1.05 });
  }, [activeMatch?.meta.id]);

  // Bulletproof ResizeObserver + DPR sync (re-attaches once activeMatch mounts containerRef!)
  const hasActiveMatch = Boolean(activeMatch);
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const syncDims = () => {
      const rect = el.getBoundingClientRect();
      const nw = Math.round(rect.width);
      const nh = Math.round(rect.height);
      if (nw > 0 && nh > 0) {
        setSize((prev) => (prev.w === nw && prev.h === nh ? prev : { w: nw, h: nh }));
      }
      const nextDpr = canvasDpr();
      setDpr((prev) => (Math.abs(prev - nextDpr) < 0.01 ? prev : nextDpr));
    };
    syncDims();
    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) {
        const nw = Math.round(entry.contentRect.width);
        const nh = Math.round(entry.contentRect.height);
        if (nw > 0 && nh > 0) {
          setSize((prev) => (prev.w === nw && prev.h === nh ? prev : { w: nw, h: nh }));
        }
      }
      const nextDpr = canvasDpr();
      setDpr((prev) => (Math.abs(prev - nextDpr) < 0.01 ? prev : nextDpr));
    });
    ro.observe(el);
    window.addEventListener('resize', syncDims);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncDims);
    };
  }, [hasActiveMatch, viewMode]);

  // Keyboard shortcuts: Space = Play/Pause, Left/Right = +/-5s, 0 = Fit
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;
      if (!activeMatch) return;
      if (e.code === 'Space') {
        e.preventDefault();
        setReplayControl({ playing: !useTacStore.getState().ui.replayControl.playing });
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        const cur = useTacStore.getState().ui.replayControl.currentTimeSec;
        setReplayControl({ currentTimeSec: Math.max(0, cur - (e.shiftKey ? 30 : 5)), playing: false });
      } else if (e.key === 'ArrowRight') {
        e.preventDefault();
        const cur = useTacStore.getState().ui.replayControl.currentTimeSec;
        setReplayControl({ currentTimeSec: Math.min(durationS, cur + (e.shiftKey ? 30 : 5)), playing: false });
      } else if (e.key === '0') {
        setReplayControl({ focusPlayerId: undefined });
        setCam({ cx: bounds.cx, cz: bounds.cz, zoom: 1.05 });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [activeMatch, durationS, bounds, setReplayControl]);

  // Playback loop
  const curTimeRef = useRef(rc.currentTimeSec);
  curTimeRef.current = rc.currentTimeSec;

  useEffect(() => {
    if (!rc.playing || !activeMatch) return;
    let raf = 0;
    let last = performance.now();

    const step = (now: number) => {
      const dt = (now - last) / 1000;
      last = now;
      const nextT = curTimeRef.current + dt * (rc.speed || 15);
      if (nextT >= durationS) {
        setReplayControl({ currentTimeSec: durationS, playing: false });
        return;
      }
      curTimeRef.current = nextT;
      setReplayControl({ currentTimeSec: nextT });
      raf = requestAnimationFrame(step);
    };

    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [rc.playing, rc.speed, activeMatch, durationS, setReplayControl]);

  // Active sampled aircraft positions for follow camera
  const activePositions = useMemo(() => {
    if (!activeMatch) return [];
    const hidden = new Set(rc.hiddenPlayers ?? []);
    return (activeMatch.tracks ?? [])
      .filter((tr) => !hidden.has(tr.playerId))
      .filter((tr) => rc.filterTeam === 0 || tr.team === rc.filterTeam)
      .map((tr) => ({
        track: tr,
        sample: sampleTrackAtTime(tr, rc.currentTimeSec),
      }))
      .filter((x) => x.sample !== null);
  }, [activeMatch, rc.currentTimeSec, rc.filterTeam, rc.hiddenPlayers]);

  useEffect(() => {
    followPausedRef.current = false;
  }, [rc.focusPlayerId]);

  useEffect(() => () => window.cancelAnimationFrame(camFrameRef.current), []);

  useEffect(() => {
    if (!rc.focusPlayerId || !rc.playing) return;
    if (followPausedRef.current || pinchRef.current) return;
    const found = activePositions.find((p) => p.track.playerId === rc.focusPlayerId);
    if (found?.sample) {
      setCam((c) => ({ ...c, cx: found.sample!.x, cz: found.sample!.z }));
    }
  }, [rc.focusPlayerId, rc.playing, activePositions]);

  // Replay-scoped custom agent layers
  const replayScopedLayers = useMemo(() => {
    if (!activeMatch) return {};
    return Object.fromEntries(
      Object.entries(ui.customLayers).filter(([, layer]) => {
        if (layer.id.startsWith('strategy_')) return false;
        return (
          layer.scope === 'replay' ||
          layer.scope === 'both' ||
          layer.author === 'arb' ||
          layer.author === 'replay'
        );
      }),
    );
  }, [activeMatch, ui.customLayers]);

  const replayLayerList = useMemo(
    () => Object.values(replayScopedLayers).sort((a, b) => (b.zIndex ?? 0) - (a.zIndex ?? 0)),
    [replayScopedLayers],
  );

  // Inferred Air RB spawn clusters (used when no NE bundle is present)
  const inferredSpawns = useMemo(() => {
    if (!activeMatch || isNE) return [];
    const sums: Record<number, { sx: number; sz: number; n: number }> = {};
    for (const tr of activeMatch.tracks ?? []) {
      const p0 = tr.pts?.[0];
      if (!p0 || p0.j || Math.abs(p0.x) > 200 || Math.abs(p0.z) > 200) continue;
      if (!sums[tr.team]) sums[tr.team] = { sx: 0, sz: 0, n: 0 };
      sums[tr.team].sx += p0.x;
      sums[tr.team].sz += p0.z;
      sums[tr.team].n += 1;
    }
    return Object.entries(sums).map(([teamStr, v]) => ({
      team: Number(teamStr),
      x: v.sx / v.n,
      z: v.sz / v.n,
      count: v.n,
    }));
  }, [activeMatch, isNE]);

  const pendingForCurrent = useMemo(
    () => pendingAI.find((p) => p.replayId === activeMatch?.meta.id) ?? null,
    [pendingAI, activeMatch?.meta.id],
  );

  const scaleBar = useMemo(
    () => computeScaleBar(bounds.spanKm, size.w, size.h, cam.zoom),
    [bounds.spanKm, size.w, size.h, cam.zoom],
  );

  // Timed Ace Combat AWACS / AI Narration Script
  const narratorCues = useMemo(
    () => (activeMatch ? buildNarratorScript(activeMatch, neBundle) : []),
    [activeMatch, neBundle, language],
  );

  // Full 3D/2D Missile & Munition Ballistics + Granular Mode/Class Filtering
  const allBallistics = useMemo(
    () => (activeMatch ? buildBallisticTrajectories(activeMatch, neBundle) : []),
    [activeMatch, neBundle, language],
  );

  const specificMunitionTypes = useMemo(
    () => listSpecificMunitionTypes(allBallistics),
    [allBallistics],
  );

  const filteredBallistics = useMemo(
    () =>
      filterBallistics(allBallistics, {
        mode: munitionMode,
        types: munitionTypes,
        focusPlayerId: rc.focusPlayerId ?? activeMatch?.review?.playerId,
        focusTeam: myTeam,
      }),
    [allBallistics, munitionMode, munitionTypes, rc.focusPlayerId, activeMatch?.review?.playerId, myTeam],
  );

  const toggleMunitionFilter = useCallback(
    (token: string) => {
      const cur = rc.munitionTypes ?? [];
      const next = cur.includes(token) ? cur.filter((c) => c !== token) : [...cur, token];
      setReplayControl({ munitionTypes: next });
    },
    [rc.munitionTypes, setReplayControl],
  );

  // Live telemetry for the Ace Combat Top-Left Flight HUD
  const hudFlight = useMemo(() => {
    if (!activeMatch) return null;
    const pid =
      selectedEntity?.kind === 'player'
        ? selectedEntity.playerId
        : rc.focusPlayerId ?? activeMatch.review?.playerId;
    if (!pid) return null;
    const trs = (activeMatch.tracks ?? []).filter((t) => t.playerId === pid);
    for (const tr of trs) {
      const s = sampleTrackAtTime(tr, rc.currentTimeSec);
      if (s) {
        return {
          name: tr.playerName,
          craft: formatCraftName(tr.modelName),
          isFriendly: tr.team === myTeam,
          isFocus: tr.playerId === activeMatch.review?.playerId,
          ...s,
        };
      }
    }
    return null;
  }, [activeMatch, selectedEntity, rc.focusPlayerId, rc.currentTimeSec, myTeam]);

  // Main Replay Canvas Renderer (High-DPI Ace Combat 2D AWACS Mode)
  useEffect(() => {
    if (viewMode !== '2d') return;
    const canvas = canvasRef.current;
    if (!canvas) return;
    const curDpr = canvasDpr();
    const cssW = Math.max(1, Math.round(canvas.clientWidth || size.w));
    const cssH = Math.max(1, Math.round(canvas.clientHeight || size.h));
    canvas.width = Math.max(1, Math.round(cssW * curDpr));
    canvas.height = Math.max(1, Math.round(cssH * curDpr));
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';

    const isLight = ui.theme === 'light';
    const pillBg = isLight ? 'rgba(248, 250, 252, 0.92)' : 'rgba(4, 10, 20, 0.84)';
    const iconScale = computeZoomIconScale(cam.zoom);
    const vp: MapViewport = {
      minKm: bounds.minKm,
      spanKm: bounds.spanKm,
      w: cssW,
      h: cssH,
      cam,
    };

    const hits: ReplayHitItem[] = [];
    const labelQueue: LabelQueueItem[] = [];
    const placedLabels: LabelBox[] = [];
    const onAsset = () => setAssetTick((t) => t + 1);

    ctx.save();
    ctx.scale(curDpr, curDpr);

    // Background
    ctx.fillStyle = isLight ? '#dbe4ee' : '#040912';
    ctx.fillRect(0, 0, cssW, cssH);

    if (isNE && activeMatch) {
      const mapId = activeMatch.header.mapId || 'city';
      const assets = resolveMapAssetUrls(neBundle, mapId);
      const maxKm = assets.minKm + assets.spanKm;
      const [x0, y0] = worldToScreen(assets.minKm, maxKm, vp);
      const [x1, y1] = worldToScreen(maxKm, assets.minKm, vp);

      // 1. 4K Base Map
      const baseImg = loadCachedImg(assets.imageUrl, onAsset);
      if (baseImg) ctx.drawImage(baseImg, x0, y0, x1 - x0, y1 - y0);

      // 2. 4K Topo Contours
      if (showTopo && topoAlpha > 0.01) {
        const topoImg = loadCachedImg(assets.topoUrl, onAsset);
        if (topoImg) {
          ctx.save();
          ctx.globalAlpha = topoAlpha;
          ctx.drawImage(topoImg, x0, y0, x1 - x0, y1 - y0);
          ctx.restore();
        }
      }

      // 3. Vector Road Network
      if (showRoads) {
        const roads = replayRoadCache.get(assets.roadsUrl);
        if (roads) {
          ctx.save();
          ctx.strokeStyle = isLight ? 'rgba(71, 85, 105, 0.45)' : 'rgba(226, 232, 240, 0.24)';
          ctx.lineWidth = cam.zoom >= 3 ? 1.4 : 0.9;
          for (const road of roads) {
            if (!road.points || road.points.length < 2) continue;
            ctx.beginPath();
            road.points.forEach(([rx, , rz], idx) => {
              const [sx, sy] = worldToScreen(rx / 1000, rz / 1000, vp);
              if (idx === 0) ctx.moveTo(sx, sy);
              else ctx.lineTo(sx, sy);
            });
            ctx.stroke();
          }
          ctx.restore();
        }
      }

      // 4. Grid & Keypads
      if (showGrid) {
        drawGridAndKeypads(ctx, assets.minKm, assets.spanKm, vp, isLight, cam.zoom);
      }

      // 5. NE Tactical Reference Layers (Mirror-aware!)
      if (neBundle) {
        // SAM Threat Rings (plus prominent highlight for selected SAM)
        if (neBundle.sams) {
          ctx.save();
          for (const s of neBundle.sams as SamSite[]) {
            const isEnemy = s.team !== myTeam;
            const isSelectedSam = selectedEntity?.kind === 'sam' && selectedEntity.sam.key === s.key;
            if (!isSelectedSam && (!showRings || !isEnemy)) continue;
            const [sx, sy] = worldToScreen(s.x, s.z, vp);
            const rShPx = kmToPx(12, vp);
            ctx.strokeStyle = isSelectedSam ? 'rgba(250, 204, 21, 0.85)' : 'rgba(248, 113, 113, 0.30)';
            ctx.lineWidth = isSelectedSam ? 2 : 1;
            ctx.setLineDash([4, 4]);
            ctx.beginPath();
            ctx.arc(sx, sy, rShPx, 0, Math.PI * 2);
            ctx.stroke();
            if (s.isLong && s.rangeKm > 14) {
              const rLrPx = kmToPx(s.rangeKm, vp);
              ctx.strokeStyle = isSelectedSam ? 'rgba(251, 146, 60, 0.85)' : 'rgba(251, 146, 60, 0.24)';
              ctx.lineWidth = isSelectedSam ? 2 : 1;
              ctx.setLineDash([6, 6]);
              ctx.beginPath();
              ctx.arc(sx, sy, rLrPx, 0, Math.PI * 2);
              ctx.stroke();
            }
          }
          ctx.setLineDash([]);
          ctx.restore();
        }

        // Bases, Coastal ASM, AEW Radars & Naval Ships (Zoom-Adaptive Bespoke Vector Glyphs)
        if (showBases) {
          for (const b of neBundle.bases ?? []) {
            const isEnemy = b.team !== myTeam;
            const isCoastal = b.kind === 'Coastal ASM';
            const isSel = selectedEntity?.kind === 'base' && selectedEntity.base.key === b.key;
            if (!isEnemy && !isCoastal && !isSel && cam.zoom < 2.2) continue;
            const [bx, by] = worldToScreen(b.x, b.z, vp);
            drawBaseSymbol(ctx, bx, by, iconScale, {
              kind: b.kind,
              isEnemy,
              isFocus: isSel,
              dead: false,
            });
            if (
              isSel ||
              (labelMode === 'all' && cam.zoom >= 2.2) ||
              (labelMode === 'smart' && (isCoastal ? cam.zoom >= 3.6 : cam.zoom >= 5.2))
            ) {
              labelQueue.push({
                priority: isSel ? 97 : isCoastal ? 46 : 34,
                ax: bx, ay: by,
                text: b.lbl,
                color: isLight ? '#0f172a' : isCoastal ? (isEnemy ? '#fda4af' : '#5eead4') : '#fed7aa',
                border: isSel ? '#ffffff' : isCoastal ? (isEnemy ? '#f43f5e' : '#2dd4bf') : '#fb923c',
                force: isSel,
              });
            }
            hits.push({
              x: bx, y: by, r: Math.max(10, Math.round(11 * iconScale)),
              title: b.lbl,
              subtitle: `${categoryLabel(b.kind)} · ${b.g}-KP${b.kp}`,
              body: translate('Team {team} · {aa} · Click to inspect', { team: b.team, aa: b.aa }),
              worldX: b.x, worldZ: b.z,
              entity: { kind: 'base', base: b },
            });
          }

          for (const r of neBundle.aews ?? []) {
            const isEnemy = r.team !== myTeam;
            const isSel = selectedEntity?.kind === 'aew' && selectedEntity.aew.key === r.key;
            const [rx, ry] = worldToScreen(r.x, r.z, vp);
            drawAewRadarSymbol(ctx, rx, ry, iconScale, {
              isEnemy,
              isFocus: isSel,
              dead: false,
            });
            if (isSel || (labelMode === 'all' && cam.zoom >= 2.0) || (labelMode === 'smart' && cam.zoom >= 3.6)) {
              labelQueue.push({
                priority: isSel ? 97 : 52,
                ax: rx, ay: ry,
                text: r.lbl,
                color: isLight ? '#0f172a' : '#e9d5ff',
                border: isSel ? '#facc15' : '#c084fc',
                force: isSel,
              });
            }
            hits.push({
              x: rx, y: ry, r: Math.max(10, Math.round(11 * iconScale)),
              title: r.lbl,
              subtitle: `${r.cls} · ${r.g}-KP${r.kp}`,
              body: translate('Team {team} EWR / AEW Radar · Click to inspect', { team: r.team }),
              worldX: r.x, worldZ: r.z,
              entity: { kind: 'aew', aew: r },
            });
          }

          for (const sh of neBundle.ships ?? []) {
            const isEnemy = sh.team !== myTeam;
            const isSel = selectedEntity?.kind === 'ship' && selectedEntity.ship.key === sh.key;
            // Skip duplicate carrier icon/label when airfield carrier is already at the same spot
            const dupCarrier =
              showAirfields &&
              sh.role === 'Carrier' &&
              (neBundle.airfields ?? []).some((af) => af.car && Math.hypot(af.x - sh.x, af.z - sh.z) < 1.2);
            if (sh.route && sh.route.length >= 2) {
              ctx.save();
              ctx.strokeStyle = isEnemy ? 'rgba(244, 63, 94, 0.28)' : 'rgba(56, 189, 248, 0.28)';
              ctx.setLineDash([4, 4]);
              ctx.lineWidth = 1.1;
              ctx.beginPath();
              sh.route.forEach(([px, pz], idx) => {
                const [sx, sy] = worldToScreen(px, pz, vp);
                if (idx === 0) ctx.moveTo(sx, sy);
                else ctx.lineTo(sx, sy);
              });
              ctx.stroke();
              ctx.restore();
            }
            if (dupCarrier && !isSel) continue;
            const [sx, sy] = worldToScreen(sh.x, sh.z, vp);
            drawShipSymbol(ctx, sx, sy, iconScale, {
              role: sh.role,
              isEnemy,
              isFocus: isSel,
              dead: false,
            });
            if (isSel || (labelMode === 'all' && cam.zoom >= 2.0) || (labelMode === 'smart' && cam.zoom >= 3.6)) {
              labelQueue.push({
                priority: isSel ? 97 : 44,
                ax: sx, ay: sy,
                text: sh.name,
                color: isLight ? '#0f172a' : isEnemy ? '#fda4af' : '#7dd3fc',
                border: isSel ? '#facc15' : isEnemy ? '#fb7185' : '#38bdf8',
                force: isSel,
              });
            }
            hits.push({
              x: sx, y: sy, r: Math.max(10, Math.round(11 * iconScale)),
              title: sh.name,
              subtitle: `${sh.role} · ${sh.g}-KP${sh.kp}`,
              body: translate('Team {team} · Max {range} km · Click to inspect', { team: sh.team, range: sh.rangeKm }),
              worldX: sh.x, worldZ: sh.z,
              entity: { kind: 'ship', ship: sh },
            });
          }
        }

        // SAM Batteries + Deep Pad Blueprint Zoom (>=14x)
        if (showSams) {
          const showBlueprint = cam.zoom >= 14;
          for (const s of neBundle.sams as SamSite[]) {
            const isEnemy = s.team !== myTeam;
            const isSel = selectedEntity?.kind === 'sam' && selectedEntity.sam.key === s.key;
            const [sx, sy] = worldToScreen(s.x, s.z, vp);
            if (showBlueprint && s.subs && s.subs.length > 0) {
              ctx.save();
              let covIdx = 0;
              for (const sub of s.subs) {
                const [ux, uy] = worldToScreen(s.x + sub.dxM / 1000, s.z + sub.dzM / 1000, vp);
                if (sub.role === 'C') {
                  covIdx++;
                  ctx.fillStyle = '#e879f9'; ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.4;
                  ctx.beginPath(); ctx.moveTo(ux, uy - 6.5); ctx.lineTo(ux + 6.5, uy); ctx.lineTo(ux, uy + 6.5); ctx.lineTo(ux - 6.5, uy); ctx.closePath();
                  ctx.fill(); ctx.stroke();
                  ctx.font = '700 10.5px "Segoe UI", sans-serif'; ctx.fillStyle = '#f5d0fe'; ctx.fillText(`C${covIdx}`, ux + 9, uy + 3.5);
                } else if (sub.role === 'T' || sub.role === 'S') {
                  ctx.fillStyle = sub.role === 'T' ? '#facc15' : '#38bdf8'; ctx.strokeStyle = '#0f172a'; ctx.lineWidth = 1.4;
                  ctx.beginPath(); ctx.moveTo(ux, uy - 7); ctx.lineTo(ux + 6.5, uy + 5.5); ctx.lineTo(ux - 6.5, uy + 5.5); ctx.closePath();
                  ctx.fill(); ctx.stroke();
                  ctx.font = '700 10.5px "Segoe UI", sans-serif'; ctx.fillStyle = sub.role === 'T' ? '#fef08a' : '#bae6fd';
                  ctx.fillText(sub.role === 'T' ? 'T (TRK)' : 'S (SRC)', ux + 9, uy + 3.5);
                } else {
                  ctx.fillStyle = isEnemy ? '#ef4444' : '#38bdf8'; ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.1;
                  ctx.fillRect(ux - 4.5, uy - 4.5, 9, 9); ctx.strokeRect(ux - 4.5, uy - 4.5, 9, 9);
                }
              }
              ctx.restore();
            } else {
              drawSamBatterySymbol(ctx, sx, sy, iconScale, {
                isEnemy,
                isLong: s.isLong,
                isFocus: isSel,
                dead: false,
              });
            }
            if (
              isSel ||
              (isEnemy &&
                ((labelMode === 'all' && cam.zoom >= 1.6) ||
                  (labelMode === 'smart' && (s.isLong ? cam.zoom >= 2.6 : cam.zoom >= 4.2))))
            ) {
              labelQueue.push({
                priority: isSel ? 98 : s.isLong ? 56 : 44,
                ax: sx, ay: sy,
                text: s.lbl,
                color: isSel ? '#fef08a' : '#fdba74',
                border: isSel ? '#facc15' : s.isLong ? '#f97316' : '#ef4444',
                force: isSel,
              });
            }
            hits.push({
              x: sx, y: sy, r: Math.max(11, Math.round(12 * iconScale)),
              title: `${s.lbl} (${s.sys})`,
              subtitle: translate('Team {team} · {grid}-KP{kp}', { team: s.team, grid: s.g, kp: s.kp }),
              body: translate('Cover: {cover} · Click to inspect SAM lethality & pad', { cover: s.cov }),
              worldX: s.x, worldZ: s.z,
              entity: { kind: 'sam', sam: s },
            });
          }
        }

        // Airfields & Carriers
        if (showAirfields) {
          for (const af of neBundle.airfields as AirfieldSite[]) {
            const isFriendly = af.team === myTeam;
            const isSel = selectedEntity?.kind === 'airfield' && selectedEntity.airfield.id === af.id;
            const [ax, ay] = worldToScreen(af.x, af.z, vp);
            ctx.save();
            if (af.runway && af.runway.length >= 2) {
              const [r0x, r0y] = worldToScreen(af.runway[0][0], af.runway[0][1], vp);
              const [r1x, r1y] = worldToScreen(af.runway[1][0], af.runway[1][1], vp);
              ctx.strokeStyle = isSel ? '#facc15' : isFriendly ? '#22d3ee' : '#fb7185';
              ctx.lineWidth = Math.max(2.2, Math.min(5.5, cam.zoom * 0.85));
              ctx.beginPath();
              ctx.moveTo(r0x, r0y);
              ctx.lineTo(r1x, r1y);
              ctx.stroke();
            }
            ctx.restore();

            drawAirfieldSymbol(ctx, ax, ay, iconScale, {
              isFriendly,
              isCarrier: af.car,
              isFocus: isSel,
            });

            const isMain = af.lbl.toLowerCase().includes('main') || af.car;
            if (
              isSel ||
              (labelMode === 'all' && cam.zoom >= 1.5) ||
              (labelMode === 'smart' && (isMain ? cam.zoom >= 1.6 : cam.zoom >= 3.2))
            ) {
              labelQueue.push({
                priority: isSel ? 96 : isMain ? 58 : 42,
                ax, ay,
                text: af.lbl,
                color: isFriendly ? '#67e8f9' : '#fda4af',
                border: isSel ? '#facc15' : isFriendly ? '#22d3ee' : '#fb7185',
                force: isSel,
              });
            }
            hits.push({
              x: ax, y: ay, r: Math.max(11, Math.round(12 * iconScale)),
              title: `${isFriendly ? translate('Friendly') : translate('Enemy')} ${af.lbl}`,
              subtitle: `${af.g}-KP${af.kp}`,
              body: translate('Team {team} · Click to inspect', { team: af.team }),
              worldX: af.x, worldZ: af.z,
              entity: { kind: 'airfield', airfield: af },
            });
          }
        }
      }
    } else {
      // Air RB / Other: Real captured WT map image if available, plus crisp AWACS chart & 8x8 grid
      if (capturedMap) {
        const imgUrl = `/api/maps/captured/${encodeURIComponent(capturedMap.key)}.png`;
        const capImg = loadCachedImg(imgUrl, onAsset);
        if (capImg) {
          const [x0, y0] = worldToScreen(capturedMap.minKm, capturedMap.maxZKm, vp);
          const [x1, y1] = worldToScreen(capturedMap.maxKm, capturedMap.minZKm, vp);
          ctx.drawImage(capImg, x0, y0, x1 - x0, y1 - y0);
        }
      } else {
        // Subtle radial AWACS scope backdrop
        const [rcx, rcy] = worldToScreen(bounds.cx, bounds.cz, vp);
        const bgGrad = ctx.createRadialGradient(rcx, rcy, 10, rcx, rcy, Math.max(cssW, cssH) * 0.65);
        bgGrad.addColorStop(0, isLight ? '#e2ebf4' : '#081526');
        bgGrad.addColorStop(1, isLight ? '#cfdbe8' : '#03070f');
        ctx.fillStyle = bgGrad;
        ctx.fillRect(0, 0, cssW, cssH);
      }

      if (showGrid) {
        drawGridAndKeypads(ctx, bounds.minKm, bounds.spanKm, vp, isLight, cam.zoom);
      }

      // Concentric range rings around combat center
      const [rcx, rcy] = worldToScreen(bounds.cx, bounds.cz, vp);
      ctx.save();
      ctx.strokeStyle = isLight ? 'rgba(2, 132, 199, 0.22)' : 'rgba(0, 229, 255, 0.16)';
      ctx.setLineDash([4, 6]);
      for (const rKm of [10, 20, 35, 50]) {
        const rPx = kmToPx(rKm, vp);
        if (rPx < 25 || rPx > Math.max(cssW, cssH)) continue;
        ctx.beginPath();
        ctx.arc(rcx, rcy, rPx, 0, Math.PI * 2);
        ctx.stroke();
        ctx.font = '600 9.5px monospace';
        ctx.fillStyle = isLight ? '#0369a1' : 'rgba(0, 229, 255, 0.48)';
        ctx.fillText(`${rKm} km`, rcx + 4, rcy - rPx + 11);
      }
      ctx.restore();

      // Inferred T1/T2 spawn clusters
      for (const sp of inferredSpawns) {
        const isFriendly = sp.team === myTeam;
        const [sx, sy] = worldToScreen(sp.x, sp.z, vp);
        ctx.save();
        ctx.strokeStyle = isFriendly ? '#38bdf8' : '#ff2e97';
        ctx.fillStyle = isFriendly ? 'rgba(56,189,248,0.12)' : 'rgba(255,46,151,0.12)';
        ctx.lineWidth = 1.4;
        ctx.setLineDash([3, 3]);
        ctx.beginPath();
        ctx.arc(sx, sy, 14, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
        ctx.restore();
        if (labelMode !== 'off' && labelMode !== 'focus') {
          labelQueue.push({
            priority: 48,
            ax: sx, ay: sy,
            text: translate('T{team} Spawn ({count})', { team: sp.team, count: sp.count }),
            color: isFriendly ? '#7dd3fc' : '#f9a8d4',
          });
        }
      }
    }

    if (activeMatch) {
      const t = rc.currentTimeSec;
      const pxPerKm = ((Math.min(cssW, cssH) * 0.94) / Math.max(bounds.spanKm, 1)) * cam.zoom;

      // Custom MCP Replay Layers (under active aircraft so jets always stay sharp!)
      if (showAiLayers && replayLayerList.length > 0) {
        renderCustomLayers(ctx, replayScopedLayers, vp, hits, isLight);
      }

      // Furball Hotspots (subtle translucent thermal glow + lightweight ghost text so it never crowds aircraft!)
      if (rc.showHotspots && activeMatch.enemy?.furballHotspots) {
        for (const hs of activeMatch.enemy.furballHotspots) {
          const [hx, hy] = worldToScreen(hs.x, hs.z, vp);
          const rPx = Math.max(18, (hs.r || 6) * pxPerKm);
          ctx.save();
          if (!isLight) ctx.globalCompositeOperation = 'lighter';
          const grad = ctx.createRadialGradient(hx, hy, 0, hx, hy, rPx);
          grad.addColorStop(0, `rgba(255, 95, 45, ${(0.34 * Math.max(0.2, hs.intensity)).toFixed(2)})`);
          grad.addColorStop(1, 'rgba(255, 95, 45, 0)');
          ctx.fillStyle = grad;
          ctx.beginPath();
          ctx.arc(hx, hy, rPx, 0, Math.PI * 2);
          ctx.fill();
          ctx.restore();

          if (labelMode !== 'off' && labelMode !== 'focus' && cam.zoom <= 3.6) {
            ctx.save();
            ctx.font = '600 9.5px "Segoe UI", system-ui, sans-serif';
            ctx.textAlign = 'center';
            ctx.textBaseline = 'middle';
            ctx.fillStyle = 'rgba(4, 10, 20, 0.72)';
            ctx.fillText(hs.label, Math.round(hx) + 1, Math.round(hy) + 1);
            ctx.fillStyle = 'rgba(253, 186, 116, 0.78)';
            ctx.fillText(hs.label, Math.round(hx), Math.round(hy));
            ctx.restore();
          }
        }
      }

      // Nuke Bursts (clickable)
      if (showNukes) {
        (activeMatch.nukes ?? []).forEach((nb, nbIdx) => {
          if (nb.timeSec > t || t - nb.timeSec > 45) return;
          if (nb.x === undefined || nb.z === undefined) return;
          const [nx, ny] = worldToScreen(nb.x, nb.z, vp);
          const age = t - nb.timeSec;
          const radius = Math.min(48, 10 + age * 1.1);
          ctx.save();
          ctx.globalAlpha = Math.max(0.22, 1 - age / 45);
          ctx.strokeStyle = '#facc15';
          ctx.fillStyle = 'rgba(250, 204, 21, 0.22)';
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.arc(nx, ny, radius, 0, Math.PI * 2);
          ctx.fill();
          ctx.stroke();
          ctx.restore();
          hits.push({
            x: nx, y: ny, r: Math.max(12, Math.min(26, radius)),
            title: translate('NUKE · {name} ({count} kills)', { name: nb.killer, count: nb.kills }),
            subtitle: `${nb.weapon} @ ${nb.timeFmt}`,
            body: translate('Click to inspect & replay detonation'),
            timestampSec: nb.timeSec,
            worldX: nb.x, worldZ: nb.z,
            entity: { kind: 'nuke', nuke: nb, index: nbIdx + 1 },
          });
          if (labelMode !== 'off') {
            labelQueue.push({
              priority: 94,
              ax: nx, ay: ny,
              text: translate('NUKE {name} ({count})', { name: nb.killer, count: nb.kills }),
              color: '#fef08a',
              border: '#facc15',
              force: true,
            });
          }
        });
      }

      // Clickable Focus Player Death Markers (so every death can be inspected right on the map!)
      (activeMatch.review?.deathsDetail ?? []).forEach((d, dIdx) => {
        if (typeof d.x !== 'number' || typeof d.z !== 'number') return;
        const [dx, dy] = worldToScreen(d.x, d.z, vp);
        const isSel = selectedEntity?.kind === 'death' && selectedEntity.index === dIdx + 1;
        const isNearTime = Math.abs(t - d.timeSec) <= 18;
        ctx.save();
        ctx.globalAlpha = isSel || isNearTime ? 1 : 0.65;
        ctx.strokeStyle = isSel ? '#facc15' : '#ef4444';
        ctx.fillStyle = 'rgba(239, 68, 68, 0.22)';
        ctx.lineWidth = isSel ? 2.4 : 1.7;
        ctx.beginPath();
        ctx.arc(dx, dy, isSel || isNearTime ? 9 : 6, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
        const rX = isSel || isNearTime ? 4.5 : 3;
        ctx.beginPath();
        ctx.moveTo(dx - rX, dy - rX);
        ctx.lineTo(dx + rX, dy + rX);
        ctx.moveTo(dx + rX, dy - rX);
        ctx.lineTo(dx - rX, dy + rX);
        ctx.stroke();
        ctx.restore();

        if (isSel || isNearTime) {
          labelQueue.push({
            priority: isSel ? 99 : 91,
            ax: dx, ay: dy,
            text: translate('✕ DEATH #{index} ({cat})', { index: dIdx + 1, cat: categoryLabel(d.cat) }),
            color: '#fda4af',
            border: '#ef4444',
            force: isSel,
          });
        }
        hits.push({
          x: dx, y: dy, r: 11,
          title: translate('Death #{index} · {killer} ({cat})', { index: dIdx + 1, killer: d.killer, cat: categoryLabel(d.cat) }),
          subtitle: `${d.timeFmt} · ${Math.round(d.altM)}m`,
          body: translate('{weapon} · Click to inspect & replay last 12s', { weapon: d.weapon || translate('Terrain') }),
          worldX: d.x, worldZ: d.z,
          entity: { kind: 'death', death: d, index: dIdx + 1 },
        });
      });

      // Curved 2D Missile / Munition Ballistics + Live Flying Warheads + Impact Rings
      const renderedKillIds = new Set<string>();
      if (munitionMode !== 'off') {
        for (const traj of filteredBallistics) {
          if (t < traj.launchSec || t > traj.fadeSec) continue;
          const sample = sampleBallisticAtTime(traj, t);
          if (!sample) continue;
          if (traj.id.startsWith('kill_')) renderedKillIds.add(traj.id.slice(5));

          const isSelMun = selectedEntity?.kind === 'munition' && selectedEntity.trajectory.id === traj.id;
          const col = isSelMun ? '#ffffff' : traj.color;
          const alpha = sample.fadeAlpha * (traj.isLethal || traj.firedByFocus || isSelMun ? 1 : 0.72);
          const [curX, curY] = worldToScreen(sample.x, sample.z, vp);

          // 1. Curved ballistic trail behind the missile
          if (showBallisticArcs || isSelMun) {
            ctx.save();
            ctx.lineCap = 'round';
            ctx.lineJoin = 'round';
            ctx.beginPath();
            let started = false;
            for (const p of traj.pts) {
              if (p.t > t) break;
              const [px, py] = worldToScreen(p.x, p.z, vp);
              if (!started) {
                ctx.moveTo(px, py);
                started = true;
              } else {
                ctx.lineTo(px, py);
              }
            }
            if (started) {
              ctx.lineTo(curX, curY);
            } else {
              const [s0x, s0y] = worldToScreen(traj.pts[0].x, traj.pts[0].z, vp);
              ctx.moveTo(s0x, s0y);
              ctx.lineTo(curX, curY);
            }

            if (traj.killedFocus || isSelMun) {
              ctx.strokeStyle = traj.killedFocus ? '#ff2e55' : '#facc15';
              ctx.globalAlpha = alpha * 0.34;
              ctx.lineWidth = 6.5;
              ctx.stroke();
            }

            ctx.strokeStyle = col;
            ctx.globalAlpha = sample.phase === 'flight' ? alpha * 0.92 : alpha * 0.72;
            ctx.lineWidth = isSelMun ? 2.8 : traj.killedFocus ? 2.4 : traj.isLethal ? 1.9 : 1.35;
            if (sample.phase === 'fade') ctx.setLineDash([5, 4]);
            ctx.stroke();
            ctx.setLineDash([]);

            // Faint projected intercept curve ahead of active lethal / selected missiles
            if (sample.phase === 'flight' && (traj.isLethal || isSelMun)) {
              ctx.beginPath();
              ctx.moveTo(curX, curY);
              for (const p of traj.pts) {
                if (p.t <= t) continue;
                const [px, py] = worldToScreen(p.x, p.z, vp);
                ctx.lineTo(px, py);
              }
              ctx.strokeStyle = col;
              ctx.globalAlpha = isSelMun ? 0.45 : 0.25;
              ctx.lineWidth = 1.1;
              ctx.setLineDash([3, 4]);
              ctx.stroke();
              ctx.setLineDash([]);
            }
            ctx.restore();
          }

          // 2. Live flying missile warhead dart + glowing rocket exhaust OR impact ring
          if (sample.phase === 'flight') {
            const mRad = (sample.headingDeg * Math.PI) / 180;
            const mScale = iconScale * (isSelMun ? 1.35 : traj.isLethal ? 1.1 : 0.88);
            ctx.save();
            ctx.translate(curX, curY);
            ctx.rotate(mRad);
            ctx.scale(mScale, mScale);

            // White-hot rocket motor exhaust plume behind tail
            const exhaustGrad = ctx.createRadialGradient(0, 6.5, 0.5, 0, 7.5, 6.5);
            exhaustGrad.addColorStop(0, '#ffffff');
            exhaustGrad.addColorStop(0.4, col);
            exhaustGrad.addColorStop(1, 'rgba(0,0,0,0)');
            ctx.fillStyle = exhaustGrad;
            ctx.beginPath();
            ctx.arc(0, 7.2, 6.2, 0, Math.PI * 2);
            ctx.fill();

            // Slender pointed missile dart body
            ctx.shadowColor = 'rgba(0, 0, 0, 0.85)';
            ctx.shadowBlur = 4;
            ctx.fillStyle = '#ffffff';
            ctx.strokeStyle = col;
            ctx.lineWidth = 1.25;
            ctx.beginPath();
            ctx.moveTo(0, -7.2);
            ctx.lineTo(2.4, 2.2);
            ctx.lineTo(3.8, 5.2);
            ctx.lineTo(0, 3.6);
            ctx.lineTo(-3.8, 5.2);
            ctx.lineTo(-2.4, 2.2);
            ctx.closePath();
            ctx.fill();
            ctx.shadowColor = 'transparent';
            ctx.stroke();
            ctx.restore();
          } else if (traj.isLethal) {
            const impactAge = Math.max(0, t - traj.impactSec);
            const ringR = Math.min(24, (5 + impactAge * 2.2) * iconScale);
            ctx.save();
            ctx.globalAlpha = sample.fadeAlpha * 0.85;
            ctx.strokeStyle = traj.killedFocus ? '#ff2e55' : col;
            ctx.lineWidth = traj.killedFocus ? 2.1 : 1.5;
            ctx.beginPath();
            ctx.arc(curX, curY, ringR, 0, Math.PI * 2);
            ctx.stroke();
            ctx.beginPath();
            ctx.moveTo(curX - 4.5, curY - 4.5);
            ctx.lineTo(curX + 4.5, curY + 4.5);
            ctx.moveTo(curX + 4.5, curY - 4.5);
            ctx.lineTo(curX - 4.5, curY + 4.5);
            ctx.stroke();
            ctx.restore();
          }

          // Clickable munition target (inspects Munition Ballistic Dossier!)
          hits.push({
            x: curX,
            y: curY,
            r: Math.max(10, Math.round(11 * iconScale)),
            title: `${traj.weaponLabel}${traj.isLethal ? ' ' + translate('[LETHAL]') : ''}`,
            subtitle: `${traj.killerName} → ${traj.victimName} · ${traj.slantRangeKm.toFixed(1)} km`,
            body: translate('Apex {alt}m · Click to inspect ballistic profile', { alt: Math.round(traj.maxAltM) }),
            worldX: sample.x,
            worldZ: sample.z,
            entity: { kind: 'munition', trajectory: traj },
          });

          // Crisp zoom-adaptive missile callout tag
          const shouldTag =
            showMunitionLabels &&
            labelMode !== 'off' &&
            (isSelMun ||
              traj.killedFocus ||
              (traj.isLethal && (sample.phase === 'flight' || t - traj.impactSec <= 12)) ||
              (traj.firedByFocus && sample.phase === 'flight') ||
              (labelMode === 'all' && sample.phase === 'flight'));
          if (shouldTag) {
            const altBit = sample.phase === 'flight' && sample.y >= 1000 ? ` · ${(sample.y / 1000).toFixed(1)}k` : '';
            const rngBit = traj.isLethal && traj.slantRangeKm >= 1.5 ? ` · ${traj.slantRangeKm.toFixed(1)}km` : '';
            labelQueue.push({
              priority: isSelMun ? 103 : traj.killedFocus ? 99 : traj.isLethal ? 90 : 76,
              ax: curX,
              ay: curY,
              text: `${traj.weaponLabel}${sample.phase === 'flight' ? altBit : rngBit}`,
              color: traj.killedFocus ? '#fecdd3' : '#fef08a',
              border: col,
              force: isSelMun || traj.killedFocus,
            });
          }
        }
      }

      // Fallback Kill Impact Markers for non-missile kills (guns / crashes / when munitions off)
      if (showKills) {
        for (const k of activeMatch.kills ?? []) {
          if (k.timeSec > t || t - k.timeSec > 25) continue;
          if (renderedKillIds.has(k.id)) continue;
          if (!k.hasVPos || k.vx === undefined || k.vz === undefined) continue;
          const [vx, vy] = worldToScreen(k.vx, k.vz, vp);
          const alpha = Math.max(0.25, 1 - (t - k.timeSec) / 25);
          ctx.save();
          ctx.globalAlpha = alpha;
          if (k.hasKPos && k.kx !== undefined && k.kz !== undefined) {
            const [kx, ky] = worldToScreen(k.kx, k.kz, vp);
            ctx.strokeStyle = k.killerTeam === myTeam ? '#39ff88' : '#ff4757';
            ctx.lineWidth = 1.6;
            ctx.setLineDash([4, 4]);
            ctx.beginPath();
            ctx.moveTo(kx, ky);
            ctx.lineTo(vx, vy);
            ctx.stroke();
            ctx.setLineDash([]);
          }
          ctx.strokeStyle = '#ef4444';
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.moveTo(vx - 5, vy - 5);
          ctx.lineTo(vx + 5, vy + 5);
          ctx.moveTo(vx + 5, vy - 5);
          ctx.lineTo(vx - 5, vy + 5);
          ctx.stroke();
          ctx.restore();
        }
      }

      // Flight Trails + Swept-Wing Aircraft Silhouettes + Movement Vectors (two-pass: trails then icons)
      const hidden = new Set(rc.hiddenPlayers ?? []);
      const visibleTracks = (activeMatch.tracks ?? []).filter(
        (tr) => !hidden.has(tr.playerId) && (rc.filterTeam === 0 || tr.team === rc.filterTeam),
      );

      // Trail pass (Ace Combat glowing ribbons + Compare Player emerald track)
      if (trailWindowSec !== 0) {
        for (const tr of visibleTracks) {
          const isFriendly = tr.team === myTeam;
          const isFocus = rc.focusPlayerId === tr.playerId;
          const isCompare = comparePlayerId != null && tr.playerId === comparePlayerId && !isFocus;
          const isSelPlayer = selectedEntity?.kind === 'player' && selectedEntity.playerId === tr.playerId;
          const col = isFocus ? '#facc15' : isCompare ? '#34d399' : isFriendly ? '#38bdf8' : '#ff2e97';
          const trailStart = trailWindowSec < 0 ? tr.startSec : Math.max(tr.startSec, t - trailWindowSec);

          ctx.save();
          ctx.strokeStyle = col;
          ctx.lineCap = 'round';
          ctx.lineJoin = 'round';
          ctx.beginPath();
          let drawing = false;
          for (const p of tr.pts ?? []) {
            if (p.t < trailStart) continue;
            if (p.t > t) break;
            if (p.j) {
              drawing = false;
              continue;
            }
            const [px, py] = worldToScreen(p.x, p.z, vp);
            if (!drawing) {
              ctx.moveTo(px, py);
              drawing = true;
            } else {
              ctx.lineTo(px, py);
            }
          }
          if (isFocus || isCompare || isSelPlayer) {
            // Soft outer Ace Combat glow ribbon
            ctx.globalAlpha = 0.28;
            ctx.lineWidth = 6.5;
            ctx.stroke();
            ctx.globalAlpha = 0.96;
            ctx.lineWidth = 2.6;
            ctx.stroke();
          } else {
            ctx.globalAlpha = 0.48;
            ctx.lineWidth = 1.4;
            ctx.stroke();
          }
          ctx.restore();
        }
      }

      // Aircraft pass (friendly first, enemy second, compared/selected/focused always on top)
      const ordered = visibleTracks
        .map((tr) => ({ tr, sample: sampleTrackAtTime(tr, t) }))
        .filter((x) => x.sample !== null)
        .sort((a, b) => {
          const rank = (tr: typeof a.tr) =>
            tr.playerId === rc.focusPlayerId
              ? 4
              : selectedEntity?.kind === 'player' && tr.playerId === selectedEntity.playerId
                ? 3
                : comparePlayerId != null && tr.playerId === comparePlayerId
                  ? 2
                  : tr.team !== myTeam
                    ? 1
                    : 0;
          return rank(a.tr) - rank(b.tr);
        });

      for (const { tr, sample } of ordered) {
        if (!sample) continue;
        const isFriendly = tr.team === myTeam;
        const isFocus = tr.playerId === rc.focusPlayerId;
        const isCompare = comparePlayerId != null && tr.playerId === comparePlayerId && !isFocus;
        const isSelPlayer = selectedEntity?.kind === 'player' && selectedEntity.playerId === tr.playerId;
        const col = isFocus ? '#facc15' : isCompare ? '#34d399' : isFriendly ? '#38bdf8' : '#ff2e97';
        const [ax, ay] = worldToScreen(sample.x, sample.z, vp);
        const rad = (sample.headingDeg * Math.PI) / 180;

        if (showVectors && sample.spd > 40) {
          const baseLen = Math.max(18, Math.min(44, (sample.spd / 1200) * 30));
          const vecLen = Math.round(Math.min(54, baseLen * (0.86 + iconScale * 0.18)));
          drawMovementVector(ctx, ax, ay, rad, vecLen, col, !isFriendly && !isFocus && !isCompare);
        }

        const jetScale = (isFocus || isSelPlayer ? 1.15 : isCompare ? 1.05 : isFriendly ? 0.90 : 1.0) * iconScale;
        drawAircraftSymbol(
          ctx,
          ax,
          ay,
          rad,
          'jet',
          col,
          isFocus || isCompare ? '#040912' : isFriendly ? '#04111f' : '#ffffff',
          jetScale,
          !isFriendly || isFocus || isCompare,
        );

        // Ace Combat Target-Lock Corner Brackets around focused/selected unit
        if (isSelPlayer || isFocus) {
          const b = Math.round(14 * iconScale);
          const l = Math.round(5 * iconScale);
          ctx.save();
          ctx.strokeStyle = isSelPlayer ? '#ffffff' : '#facc15';
          ctx.lineWidth = 1.65;
          ctx.beginPath();
          ctx.moveTo(ax - b, ay - b + l); ctx.lineTo(ax - b, ay - b); ctx.lineTo(ax - b + l, ay - b);
          ctx.moveTo(ax + b - l, ay - b); ctx.lineTo(ax + b, ay - b); ctx.lineTo(ax + b, ay - b + l);
          ctx.moveTo(ax - b, ay + b - l); ctx.lineTo(ax - b, ay + b); ctx.lineTo(ax - b + l, ay + b);
          ctx.moveTo(ax + b - l, ay + b); ctx.lineTo(ax + b, ay + b); ctx.lineTo(ax + b, ay + b - l);
          ctx.stroke();
          ctx.restore();
        }

        const shortAlt = sample.y >= 1000 ? `${(sample.y / 1000).toFixed(1)}k` : `${Math.round(sample.y)}m`;
        const hdgStr = String(Math.round(sample.headingDeg)).padStart(3, '0');
        if (
          labelMode === 'all' ||
          isSelPlayer ||
          isCompare ||
          (labelMode === 'focus' && isFocus) ||
          (labelMode === 'smart' && (isFocus || !isFriendly || cam.zoom >= 1.35))
        ) {
          labelQueue.push({
            priority: isSelPlayer ? 102 : isFocus ? 100 : isCompare ? 96 : !isFriendly ? 82 : 72,
            ax, ay,
            text:
              isFocus || isSelPlayer || isCompare
                ? `${tr.playerName} · ${shortAlt} · ${Math.round(sample.spd)}km/h`
                : `${tr.playerName} · ${shortAlt}`,
            color: isFocus ? '#fef08a' : isCompare ? '#6ee7b7' : isFriendly ? '#e0f2fe' : '#fdf2f8',
            border: isSelPlayer ? '#ffffff' : col,
            force: isFocus || isSelPlayer || isCompare || labelMode === 'all',
          });
        }

        hits.push({
          x: ax, y: ay, r: 14,
          title: `${tr.playerName} · ${formatCraftName(tr.modelName)}`,
          subtitle: `${isFriendly ? translate('Friendly') : translate('Enemy')} T${tr.team} · ${Math.round(sample.y)}m · ${Math.round(sample.spd)} km/h · HDG ${hdgStr}°`,
          body: translate('Climb {sign}{rate} m/s · Click to inspect dossier', { sign: sample.clmb >= 0 ? '+' : '', rate: sample.clmb.toFixed(1) }),
          playerId: tr.playerId,
          entity: { kind: 'player', playerId: tr.playerId },
        });
      }
    }

    // Priority-ranked de-conflicted zoom-adaptive pill labels drawn last on top
    labelQueue.sort((a, b) => b.priority - a.priority);
    for (const lbl of labelQueue) {
      drawPillLabel(ctx, placedLabels, lbl.ax, lbl.ay, lbl.text, {
        color: lbl.color,
        bg: pillBg,
        border: lbl.border,
        accentBar: lbl.border || lbl.color,
        font: lbl.font,
        force: lbl.force,
        maxW: cssW,
        maxH: cssH,
        zoom: cam.zoom,
      });
    }

    // Subtle dark Ace Combat AWACS edge vignette for crisp visual polish
    if (!isLight) {
      const vig = ctx.createRadialGradient(
        cssW / 2,
        cssH / 2,
        Math.min(cssW, cssH) * 0.38,
        cssW / 2,
        cssH / 2,
        Math.max(cssW, cssH) * 0.74,
      );
      vig.addColorStop(0, 'rgba(0, 0, 0, 0)');
      vig.addColorStop(1, 'rgba(2, 6, 14, 0.34)');
      ctx.fillStyle = vig;
      ctx.fillRect(0, 0, cssW, cssH);
    }

    ctx.restore();
    hitsRef.current = hits;
  }, [
    language, viewMode, activeMatch, bounds, cam, size, dpr, isNE, neBundle, capturedMap, inferredSpawns, rc, ui.theme,
    replayScopedLayers, replayLayerList.length, assetTick, myTeam, labelMode, trailWindowSec,
    showVectors, showKills, showNukes, showSams, showRings, showAirfields, showBases, showGrid,
    showTopo, topoAlpha, showRoads, showAiLayers, selectedEntity, comparePlayerId,
    filteredBallistics, munitionMode, showBallisticArcs, showMunitionLabels,
  ]);

  // Synchronized Altitude / Speed Energy Chart
  const energyData = useMemo(() => {
    if (!activeMatch) return { pts: [], maxAlt: 10000 };
    const targetPid = rc.focusPlayerId || activeMatch.review?.playerId || activeMatch.tracks[0]?.playerId;
    const pts = (activeMatch.tracks ?? [])
      .filter((tr) => tr.playerId === targetPid)
      .flatMap((tr) => tr.pts ?? [])
      .sort((a, b) => a.t - b.t);
    const maxAlt = Math.max(3000, ...pts.map((p) => p.y));
    return { pts, maxAlt };
  }, [activeMatch, rc.focusPlayerId]);

  // Unified Event Timeline Feed
  const unifiedEvents = useMemo(() => {
    if (!activeMatch) return [];
    const pid = activeMatch.review?.playerId;
    type Item = { id: string; tSec: number; tFmt: string; kind: 'kill' | 'death' | 'nuke' | 'ordnance'; title: string; sub: string; x?: number; z?: number; mine: boolean; color: string };
    const out: Item[] = [];
    for (const k of activeMatch.kills ?? []) {
      const mine = k.killerId === pid || k.victimId === pid;
      const isDeath = k.victimId === pid;
      if (k.category === 'nuke') continue;
      out.push({
        id: k.id,
        tSec: k.timeSec,
        tFmt: k.timeFmt,
        kind: isDeath ? 'death' : 'kill',
        title: isDeath
          ? translate('SHOT DOWN by {killer}', { killer: k.killerName || k.killerModel })
          : `${k.killerName || k.killerModel} → ${k.victimName || k.victimModel}`,
        sub: `${formatWeaponLabel(k.weapon || '')}${k.slantRangeKm ? ` · ${k.slantRangeKm.toFixed(1)} km` : ''} [${k.category}]`,
        x: k.hasVPos ? k.vx : k.hasKPos ? k.kx : undefined,
        z: k.hasVPos ? k.vz : k.hasKPos ? k.kz : undefined,
        mine,
        color: isDeath ? '#fb7185' : k.killerTeam === myTeam ? '#34d399' : '#f87171',
      });
    }
    for (const nb of activeMatch.nukes ?? []) {
      out.push({
        id: `nuke_${nb.timeSec}_${nb.killer}`,
        tSec: nb.timeSec,
        tFmt: nb.timeFmt,
        kind: 'nuke',
        title: translate('NUKE · {name} ({count} kills)', { name: nb.killer, count: nb.kills }),
        sub: nb.weapon,
        x: nb.x,
        z: nb.z,
        mine: nb.killer === activeMatch.review?.playerName,
        color: '#facc15',
      });
    }
    for (const o of activeMatch.ordnance ?? []) {
      out.push({
        id: o.id,
        tSec: o.timeSec,
        tFmt: o.timeFmt,
        kind: 'ordnance',
        title: `[${o.estWeapon ? formatWeaponLabel(o.estWeapon) : o.kind.toUpperCase()}] ${o.playerName}`,
        sub: `${formatCraftName(o.craft)} · ${Math.round(o.altM)}m · ${Math.round(o.spdKmh)} km/h`,
        x: o.x,
        z: o.z,
        mine: o.playerId === pid,
        color: o.kind === 'arh' ? '#f59e0b' : o.kind === 'bomb' ? '#c084fc' : '#22d3ee',
      });
    }
    return out
      .filter((it) => {
        if (eventFilter === 'mine') return it.mine;
        if (eventFilter === 'kills') return it.kind === 'kill' || it.kind === 'death';
        if (eventFilter === 'nukes') return it.kind === 'nuke';
        if (eventFilter === 'ordnance') return it.kind === 'ordnance';
        return true;
      })
      .sort((a, b) => a.tSec - b.tSec)
      .slice(0, 180);
  }, [activeMatch, eventFilter, myTeam, language]);

  // Several finger movements can arrive before React redraws, so gestures work from the newest camera and move it once a frame.
  const latestCam = () => pendingCamRef.current ?? camRef.current;
  const moveCam = (next: { cx: number; cz: number; zoom: number }) => {
    pendingCamRef.current = next;
    if (camFrameRef.current !== 0) return;
    camFrameRef.current = window.requestAnimationFrame(() => {
      camFrameRef.current = 0;
      const pending = pendingCamRef.current;
      pendingCamRef.current = null;
      if (!pending) return;
      camRef.current = pending;
      setCam(pending);
    });
  };
  const startPinch = (canvas: HTMLCanvasElement) => {
    const [p0, p1] = Array.from(pointersRef.current.values());
    const rect = canvas.getBoundingClientRect();
    const start = latestCam();
    const vp: MapViewport = {
      minKm: bounds.minKm,
      spanKm: bounds.spanKm,
      w: Math.max(1, Math.round(rect.width)),
      h: Math.max(1, Math.round(rect.height)),
      cam: start,
    };
    const [anchorWx, anchorWz] = screenToWorld((p0.x + p1.x) / 2, (p0.y + p1.y) / 2, vp);
    pinchRef.current = { startDist: Math.max(10, Math.hypot(p1.x - p0.x, p1.y - p0.y)), startZoom: start.zoom, anchorWx, anchorWz };
    dragRef.current.active = false;
  };

  const handleWheel: React.WheelEventHandler<HTMLCanvasElement> = (e) => {
    e.preventDefault();
    const rect = e.currentTarget.getBoundingClientRect();
    const cw = Math.max(1, Math.round(rect.width));
    const ch = Math.max(1, Math.round(rect.height));
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const vp: MapViewport = { minKm: bounds.minKm, spanKm: bounds.spanKm, w: cw, h: ch, cam };
    const [wx, wz] = screenToWorld(sx, sy, vp);
    const factor = e.deltaY < 0 ? 1.18 : 1 / 1.18;
    const nextZoom = Math.max(0.7, Math.min(80, cam.zoom * factor));
    const pxPerKm = ((Math.min(cw, ch) * 0.94) / bounds.spanKm) * nextZoom;
    setCam({
      cx: wx - (sx - cw / 2) / pxPerKm,
      cz: wz + (sy - ch / 2) / pxPerKm,
      zoom: nextZoom,
    });
  };

  const handleRequestAI = async () => {
    if (!activeMatch) return;
    setRequestingAI(true);
    try {
      const res = await requestReplayAI(activeMatch.meta.id, aiQuestion);
      if (res?.mcpPrompt) {
        setLastPrompt(res.mcpPrompt);
        void navigator.clipboard?.writeText(res.mcpPrompt);
        addToast({
          title: translate('Queued for AI Analysis (MCP)'),
          message: translate('Prompt copied! Paste into Antigravity / Claude / Codex to generate debrief.'),
          level: 'success',
        });
      }
    } finally {
      setRequestingAI(false);
    }
  };

  const jumpToMoment = useCallback(
    (tSec: number, x?: number, z?: number, altM?: number) => {
      setReplayControl({ currentTimeSec: Math.max(0, Math.min(durationS, tSec)), playing: false });
      if (typeof x === 'number' && typeof z === 'number' && Number.isFinite(x) && Number.isFinite(z)) {
        setCam((c) => ({ ...c, cx: x, cz: z, zoom: Math.max(c.zoom, isNE ? 2.2 : 1.5) }));
        setJumpTarget3D((prev) => ({ x, z, altM, seq: (prev?.seq ?? 0) + 1 }));
      }
    },
    [durationS, isNE, setReplayControl],
  );

  const watchLast12s = useCallback(
    (tSec: number, x?: number, z?: number, playerId?: number) => {
      const start = Math.max(0, tSec - 12);
      setReplayControl({
        currentTimeSec: start,
        speed: 3,
        playing: true,
        ...(playerId ? { focusPlayerId: playerId } : {}),
      });
      if (typeof x === 'number' && typeof z === 'number' && Number.isFinite(x) && Number.isFinite(z)) {
        setCam((c) => ({ ...c, cx: x, cz: z, zoom: Math.max(c.zoom, isNE ? 2.8 : 1.8) }));
        setJumpTarget3D((prev) => ({ x, z, seq: (prev?.seq ?? 0) + 1 }));
      }
    },
    [isNE, setReplayControl],
  );

  const handleSelectEntity = useCallback(
    (entity: SelectedReplayEntity | null) => {
      setSelectedEntity(entity);
      if (!entity) return;
      setRightTab('unit');
      if (entity.kind === 'player') {
        setReplayControl({ focusPlayerId: entity.playerId });
      }
    },
    [setReplayControl],
  );

  const handleJumpToCue = useCallback(
    (cue: NarratorCue) => {
      jumpToMoment(cue.tSec, cue.focusX, cue.focusZ);
      if (cue.playerId) {
        setReplayControl({ focusPlayerId: cue.playerId });
      }
    },
    [jumpToMoment, setReplayControl],
  );

  const togglePlayerHidden = (pid: number) => {
    const cur = rc.hiddenPlayers ?? [];
    const next = cur.includes(pid) ? cur.filter((id) => id !== pid) : [...cur, pid];
    setReplayControl({ hiddenPlayers: next });
  };

  const isolatePlayer = (pid: number) => {
    if (!activeMatch) return;
    const curHidden = new Set(rc.hiddenPlayers ?? []);
    const others = (activeMatch.players ?? []).map((p) => p.playerId).filter((id) => id !== pid);
    const alreadyIsolated = others.length > 0 && others.every((id) => curHidden.has(id));
    setReplayControl({ hiddenPlayers: alreadyIsolated ? [] : others, focusPlayerId: pid });
  };

  if (!activeMatch) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center p-8 text-center space-y-4">
        <div
          className="p-6 rounded-xl border max-w-lg space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <Activity className="w-8 h-8 mx-auto" style={{ color: 'var(--accent)' }} />
          <h2 className="text-base font-bold">
            {loadingMatch ? translate('Decoding & Loading Replay...') : translate('No Replay Loaded in Studio')}
          </h2>
          {replays.length > 0 && (
            <div className="space-y-1.5 text-left max-h-60 overflow-y-auto pt-2">
              {replays.slice(0, 8).map((r) => (
                <button
                  key={r.id}
                  onClick={() => void loadReplay(r.id)}
                  className="w-full p-2 rounded border flex items-center justify-between gap-2 text-xs hover:brightness-110 cursor-pointer"
                  style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                >
                  <div className="truncate min-w-0 flex-1 text-left">
                    <span className="font-bold">{r.mapLabel || r.fileName}</span>
                    <span className="ml-2 text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                      {r.modifiedLocal}
                    </span>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    {r.aiStatus === 'analyzed' && r.aiGrade && (
                      <span className="px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 font-mono-tac text-[10px] font-bold">
                        {translate('AI')} {r.aiGrade}
                      </span>
                    )}
                    <span
                      className="text-[10px] font-mono-tac px-1.5 py-0.5 rounded"
                      style={{
                        backgroundColor: r.decoded ? 'rgba(56,189,248,0.16)' : 'var(--surface-2)',
                        color: r.decoded ? '#7dd3fc' : 'var(--accent)',
                      }}
                    >
                      {r.decoded ? translate('OPEN') : translate('DECODE')}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
          <button
            onClick={() => setView('library')}
            className="px-4 py-2 rounded-md text-xs font-bold cursor-pointer"
            style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
          >
            {translate('Browse Match Library')}
          </button>
        </div>
      </div>
    );
  }

  const cursorGrid = cursorWorld ? formatGridKeypad(cursorWorld.x, cursorWorld.z, bounds.minKm, bounds.spanKm) : null;
  const ai = activeMatch.aiAnalysis;

  return (
    <div className="flex-1 flex min-h-0 overflow-hidden">
      {/* Left: Canvas + Timeline + Energy Chart */}
      <div className="flex-1 flex flex-col min-w-0 min-h-0">
        {/* Compact Header Strip */}
        <div
          className="phone-replay-head px-3 py-1.5 border-b flex flex-wrap items-center justify-between gap-2 text-xs"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center gap-2 min-w-0">
            <span
              className="px-2 py-0.5 rounded font-mono-tac text-[10px] font-bold uppercase border shrink-0"
              style={{
                backgroundColor: isNE ? 'rgba(250, 204, 21, 0.14)' : 'var(--accent-soft)',
                borderColor: isNE ? '#facc15' : 'var(--accent)',
                color: isNE ? '#fef08a' : 'var(--accent)',
              }}
            >
              {isNE ? 'NE' : translate('Air RB')}
            </span>
            {isMirror && (
              <span className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] bg-purple-500/20 text-purple-300 border border-purple-500/40 shrink-0">
                {translate('MIRROR')}
              </span>
            )}
            <span className="font-bold truncate">{activeMatch.meta.mapLabel || activeMatch.header.level}</span>
            <span className="font-mono-tac text-[11px] shrink-0" style={{ color: 'var(--muted)' }}>
              {outcomeLabel(activeMatch.review.outcome)} · {activeMatch.review.airKills}A / {activeMatch.review.groundKills}G / {activeMatch.review.deaths}D
            </span>
            {ai?.grade && (
              <button
                onClick={() => setRightTab('ai')}
                className="px-1.5 py-0.5 rounded bg-emerald-500/20 border border-emerald-500/40 text-emerald-300 font-mono-tac text-[10px] font-bold cursor-pointer shrink-0"
              >
                {translate('AI')} {ai.grade}
              </button>
            )}
          </div>

          <div className="touch-bar flex items-center gap-1.5 flex-wrap">
            {/* Prominent 2D AWACS / 3D TACVIEW Switcher */}
            <div className="flex rounded-lg border p-0.5 text-[10px] font-bold" style={{ borderColor: 'var(--accent)', backgroundColor: 'var(--surface)' }}>
              <button
                onClick={() => setViewMode('2d')}
                className="px-2 py-0.5 rounded flex items-center gap-1 cursor-pointer transition"
                style={{
                  backgroundColor: viewMode === '2d' ? 'var(--accent-soft)' : 'transparent',
                  color: viewMode === '2d' ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                <MapIcon className="w-3 h-3" />
                <span>2D AWACS</span>
              </button>
              <button
                onClick={() => setViewMode('3d')}
                className="px-2 py-0.5 rounded flex items-center gap-1 cursor-pointer transition"
                style={{
                  backgroundColor: viewMode === '3d' ? 'rgba(56, 189, 248, 0.25)' : 'transparent',
                  color: viewMode === '3d' ? '#7dd3fc' : 'var(--muted)',
                }}
              >
                <Box className="w-3 h-3" />
                <span>3D TACVIEW</span>
              </button>
            </div>

            {viewMode === '3d' && (
              <>
                <div className="flex rounded border p-0.5 text-[10px]" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
                  {([
                    { v: 'orbit', l: translate('Orbit') },
                    { v: 'chase', l: translate('Chase') },
                    { v: 'iso', l: translate('Iso 45°') },
                  ] as { v: Camera3DMode; l: string }[]).map((cm) => (
                    <button
                      key={cm.v}
                      onClick={() => setCamera3DMode(cm.v)}
                      className="px-1.5 py-0.5 rounded cursor-pointer font-semibold"
                      style={{
                        backgroundColor: camera3DMode === cm.v ? 'rgba(56, 189, 248, 0.22)' : 'transparent',
                        color: camera3DMode === cm.v ? '#7dd3fc' : 'var(--muted)',
                      }}
                    >
                      {cm.l}
                    </button>
                  ))}
                </div>
                <div className="flex rounded border p-0.5 text-[10px] font-mono-tac" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }} title={translate('3D Terrain Vertical Relief Scale')}>
                  {[1.5, 2.5, 4].map((sc) => (
                    <button
                      key={sc}
                      onClick={() => setElevScale(sc)}
                      className="px-1.5 py-0.5 rounded cursor-pointer"
                      style={{
                        backgroundColor: elevScale === sc ? 'rgba(250, 204, 21, 0.2)' : 'transparent',
                        color: elevScale === sc ? '#fef08a' : 'var(--muted)',
                      }}
                    >
                      {sc}×
                    </button>
                  ))}
                </div>
              </>
            )}

            <div className="flex rounded border p-0.5 text-[10px]" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
              {[{ v: 0, l: translate('All') }, { v: 1, l: 'T1' }, { v: 2, l: 'T2' }].map((t) => (
                <button
                  key={t.v}
                  onClick={() => setReplayControl({ filterTeam: t.v })}
                  className="px-2 py-0.5 rounded cursor-pointer font-semibold"
                  style={{
                    backgroundColor: rc.filterTeam === t.v ? 'var(--accent-soft)' : 'transparent',
                    color: rc.filterTeam === t.v ? 'var(--accent)' : 'var(--muted)',
                  }}
                >
                  {t.l}
                </button>
              ))}
            </div>

            <div className="flex rounded border p-0.5 text-[10px]" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
              {LABEL_MODES.map((m) => (
                <button
                  key={m.v}
                  onClick={() => setReplayControl({ labelMode: m.v, showLabels: m.v !== 'off' })}
                  className="px-1.5 py-0.5 rounded cursor-pointer font-semibold"
                  style={{
                    backgroundColor: labelMode === m.v ? 'var(--accent-soft)' : 'transparent',
                    color: labelMode === m.v ? 'var(--accent)' : 'var(--muted)',
                  }}
                >
                  {translate(m.label)}
                </button>
              ))}
            </div>

            <button
              onClick={() => {
                const pid = activeMatch.review.playerId;
                setReplayControl({ focusPlayerId: pid });
                setSelectedEntity({ kind: 'player', playerId: pid });
                const tr = activeMatch.tracks.find((x) => x.playerId === pid);
                const s = tr ? sampleTrackAtTime(tr, rc.currentTimeSec) : null;
                if (s) {
                  setCam((c) => ({ ...c, cx: s.x, cz: s.z, zoom: Math.max(c.zoom, 1.8) }));
                  setJumpTarget3D((prev) => ({ x: s.x, z: s.z, altM: s.y, seq: (prev?.seq ?? 0) + 1 }));
                }
              }}
              className="px-2 py-1 rounded border text-[10px] font-semibold cursor-pointer text-amber-300 border-amber-500/40 bg-amber-500/10"
            >
              {translate('Focus Me')}
            </button>

            <button
              onClick={() => setReplayDrawerOpen((o) => !o)}
              className="phone:-order-1 px-2 py-1 rounded border text-[10px] font-semibold cursor-pointer xl:hidden"
              style={{
                backgroundColor: replayDrawerOpen ? 'var(--accent-soft)' : 'var(--surface)',
                borderColor: replayDrawerOpen ? 'var(--accent)' : 'var(--border)',
                color: replayDrawerOpen ? 'var(--accent)' : 'var(--text)',
              }}
            >
              {replayDrawerOpen ? 'Hide Panel' : 'Panel'}
            </button>
          </div>
        </div>

        {/* Replay Viewport: 2D High-DPI AWACS OR 3D WebGL Tacview + Floating HUD + Narrator */}
        <div ref={containerRef} className="relative flex-1 min-h-0 overflow-hidden">
          {viewMode === '3d' ? (
            <Replay3DCanvas
              match={activeMatch}
              bundle={neBundle}
              isNE={isNE}
              myTeam={myTeam}
              bounds={bounds}
              capturedMapKey={capturedMap?.key ?? null}
              rc={rc}
              cameraMode={camera3DMode}
              elevScale={elevScale}
              showCurtains={showCurtains}
              showDomes={showDomes}
              comparePlayerId={comparePlayerId}
              selectedEntity={selectedEntity}
              replayLayers={replayLayerList}
              ballistics={filteredBallistics}
              showBallisticArcs={showBallisticArcs}
              showMunitionLabels={showMunitionLabels}
              jumpTarget={jumpTarget3D}
              onSelectEntity={(ent) => handleSelectEntity(ent)}
            />
          ) : (
            <canvas
              ref={canvasRef}
              className="w-full h-full block touch-canvas cursor-grab active:cursor-grabbing"
              onWheel={handleWheel}
              onPointerDown={(e) => {
                try {
                  e.currentTarget.setPointerCapture(e.pointerId);
                } catch {
                  // Ignore
                }
                const rect = e.currentTarget.getBoundingClientRect();
                const sx = e.clientX - rect.left;
                const sy = e.clientY - rect.top;
                pointersRef.current.set(e.pointerId, { x: sx, y: sy });
                if (pointersRef.current.size === 2) {
                  startPinch(e.currentTarget);
                  return;
                }
                if (pointersRef.current.size > 2) return;
                dragRef.current = {
                  active: true,
                  sx: e.clientX,
                  sy: e.clientY,
                  cx: latestCam().cx,
                  cz: latestCam().cz,
                  moved: false,
                };
              }}
              onPointerMove={(e) => {
                const rect = e.currentTarget.getBoundingClientRect();
                const cw = Math.max(1, Math.round(rect.width));
                const ch = Math.max(1, Math.round(rect.height));
                const sx = e.clientX - rect.left;
                const sy = e.clientY - rect.top;
                const isTouch = e.pointerType === 'touch';

                if (pointersRef.current.has(e.pointerId)) {
                  pointersRef.current.set(e.pointerId, { x: sx, y: sy });
                }
                if (pointersRef.current.size >= 2 && pinchRef.current) {
                  const pts = Array.from(pointersRef.current.values());
                  const dist = Math.max(10, Math.hypot(pts[1].x - pts[0].x, pts[1].y - pts[0].y));
                  const midX = (pts[0].x + pts[1].x) / 2;
                  const midY = (pts[0].y + pts[1].y) / 2;
                  const nextZoom = Math.max(0.7, Math.min(80, pinchRef.current.startZoom * (dist / pinchRef.current.startDist)));
                  const pxPerKm = ((Math.min(cw, ch) * 0.94) / bounds.spanKm) * nextZoom;
                  moveCam({
                    cx: pinchRef.current.anchorWx - (midX - cw / 2) / pxPerKm,
                    cz: pinchRef.current.anchorWz + (midY - ch / 2) / pxPerKm,
                    zoom: nextZoom,
                  });
                  return;
                }

                const vp: MapViewport = { minKm: bounds.minKm, spanKm: bounds.spanKm, w: cw, h: ch, cam: latestCam() };
                const [wx, wz] = screenToWorld(sx, sy, vp);
                if (!isTouch || pointersRef.current.size === 1) {
                  setCursorWorld({ x: wx, z: wz });
                }

                if (dragRef.current.active) {
                  const dx = e.clientX - dragRef.current.sx;
                  const dy = e.clientY - dragRef.current.sy;
                  const threshold = isTouch ? 10 : 3;
                  if (!dragRef.current.moved && Math.hypot(dx, dy) > threshold) {
                    dragRef.current.moved = true;
                    if (isTouch) {
                      // Start the pan from here so the map doesn't jump, and stop following the jet until it is focused again
                      followPausedRef.current = true;
                      dragRef.current.sx = e.clientX;
                      dragRef.current.sy = e.clientY;
                      return;
                    }
                  }
                  if (dragRef.current.moved || !isTouch) {
                    const pxPerKm = ((Math.min(cw, ch) * 0.94) / bounds.spanKm) * latestCam().zoom;
                    moveCam({
                      zoom: latestCam().zoom,
                      cx: dragRef.current.cx - dx / pxPerKm,
                      cz: dragRef.current.cz + dy / pxPerKm,
                    });
                  }
                  return;
                }

                if (!isTouch) {
                  let found: ReplayHitItem | null = null;
                  for (let i = hitsRef.current.length - 1; i >= 0; i--) {
                    const h = hitsRef.current[i];
                    if (Math.hypot(sx - h.x, sy - h.y) <= h.r) {
                      found = h;
                      break;
                    }
                  }
                  setHovered(found ? { x: sx, y: sy, item: found } : null);
                }
              }}
              onPointerUp={(e) => {
                const isTouch = e.pointerType === 'touch';
                pointersRef.current.delete(e.pointerId);
                if (pointersRef.current.size >= 2) {
                  startPinch(e.currentTarget);
                  return;
                }
                pinchRef.current = null;
                if (pointersRef.current.size > 0) {
                  const rem = Array.from(pointersRef.current.values())[0];
                  const rect = e.currentTarget.getBoundingClientRect();
                  dragRef.current = {
                    active: true,
                    sx: rem.x + rect.left,
                    sy: rem.y + rect.top,
                    cx: latestCam().cx,
                    cz: latestCam().cz,
                    moved: true,
                  };
                  return;
                }
                const wasClick = dragRef.current.active && !dragRef.current.moved;
                dragRef.current.active = false;
                if (wasClick) {
                  const rect = e.currentTarget.getBoundingClientRect();
                  const sx = e.clientX - rect.left;
                  const sy = e.clientY - rect.top;
                  const extraR = isTouch ? 10 : 0;
                  for (let i = hitsRef.current.length - 1; i >= 0; i--) {
                    const h = hitsRef.current[i];
                    if (Math.hypot(sx - h.x, sy - h.y) <= h.r + extraR) {
                      if (h.entity) {
                        handleSelectEntity(h.entity);
                      } else if (h.playerId) {
                        handleSelectEntity({ kind: 'player', playerId: h.playerId });
                      }
                      if (h.timestampSec !== undefined) jumpToMoment(h.timestampSec, h.worldX, h.worldZ);
                      break;
                    }
                  }
                }
              }}
              onPointerCancel={(e) => {
                pointersRef.current.delete(e.pointerId);
                if (pointersRef.current.size < 2) pinchRef.current = null;
                if (pointersRef.current.size === 0) dragRef.current.active = false;
              }}
              onLostPointerCapture={(e) => {
                pointersRef.current.delete(e.pointerId);
                if (pointersRef.current.size < 2) pinchRef.current = null;
                if (pointersRef.current.size === 0) dragRef.current.active = false;
              }}
              onMouseLeave={() => {
                setHovered(null);
              }}
            />
          )}

          {/* Top-Left Ace Combat Tactical Flight Telemetry HUD */}
          {hudFlight && (
            <div
              className="absolute top-2.5 left-2.5 z-10 px-2.5 py-1.5 rounded-lg border backdrop-blur-md pointer-events-none shadow-lg space-y-0.5"
              style={{
                backgroundColor: 'rgba(5, 12, 24, 0.86)',
                borderColor: hudFlight.isFocus ? 'rgba(250,204,21,0.55)' : hudFlight.isFriendly ? 'rgba(56,189,248,0.5)' : 'rgba(255,46,151,0.55)',
              }}
            >
              <div className="flex items-center gap-2 text-[10px] font-mono-tac">
                <span className="font-extrabold" style={{ color: hudFlight.isFocus ? '#fef08a' : hudFlight.isFriendly ? '#7dd3fc' : '#f9a8d4' }}>
                  {hudFlight.name}
                </span>
                <span className="text-slate-400">{hudFlight.craft}</span>
              </div>
              <div className="flex items-center gap-2.5 text-[10px] font-mono-tac text-slate-200">
                <span>ALT <b className="text-sky-300">{Math.round(hudFlight.y)}m</b></span>
                <span>SPD <b className="text-emerald-300">{Math.round(hudFlight.spd)}</b> <span className="text-slate-400">M{(hudFlight.spd / 1225).toFixed(2)}</span></span>
                <span>CLB <b className={hudFlight.clmb >= 0 ? 'text-cyan-300' : 'text-amber-300'}>{hudFlight.clmb >= 0 ? '+' : ''}{hudFlight.clmb.toFixed(0)}m/s</b></span>
                <span>HDG <b className="text-amber-300">{String(Math.round(hudFlight.headingDeg)).padStart(3, '0')}°</b></span>
              </div>
            </div>
          )}

          {/* Ace Combat AWACS / AI Live Radio Narrator + Plug-In TTS Bar */}
          <ReplayNarratorBar
            cues={narratorCues}
            currentTimeSec={rc.currentTimeSec}
            playing={rc.playing}
            speed={rc.speed || 15}
            onJumpToCue={handleJumpToCue}
          />

          {/* Top-Right Zoom / Fit Controls (2D Mode) */}
          {viewMode === '2d' && (
            <div className="absolute top-2.5 right-2.5 flex items-center gap-1 z-10">
              <button
                onClick={() => setCam((c) => ({ ...c, zoom: Math.min(80, c.zoom * 1.4) }))}
                className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
                style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
                title={translate('Zoom In')}
              >
                <ZoomIn className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={() => setCam((c) => ({ ...c, zoom: Math.max(0.7, c.zoom / 1.4) }))}
                className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
                style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
                title={translate('Zoom Out')}
              >
                <ZoomOut className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={() => {
                  setReplayControl({ focusPlayerId: undefined });
                  setCam({ cx: bounds.cx, cz: bounds.cz, zoom: 1.05 });
                }}
                className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
                style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
                title={translate('Fit Full Map (0)')}
              >
                <RotateCcw className="w-3.5 h-3.5" />
              </button>
            </div>
          )}

          {/* Bottom-Left Quick Layer Bar + Scale Bar + Legend */}
          <div className="phone-replay-dock absolute bottom-8 left-2.5 right-2.5 flex items-end justify-between gap-2 pointer-events-none z-10">
            <div
              className="touch-bar flex flex-wrap items-center gap-0.5 p-1 rounded-lg border backdrop-blur-md text-[9.5px] pointer-events-auto shadow-lg min-w-0 max-w-full"
              style={{ backgroundColor: 'rgba(8, 16, 28, 0.90)', borderColor: 'var(--border-strong)' }}
            >
              {[
                { label: translate('Grid'), on: showGrid, click: () => setReplayControl({ showGrid: !showGrid }) },
                ...(isNE
                  ? [
                      { label: translate('Topo'), on: showTopo, click: () => setReplayControl({ showTopo: !showTopo }) },
                      { label: translate('SAMs'), on: showSams, click: () => setReplayControl({ showSams: !showSams }) },
                      { label: translate('Rings'), on: showRings, click: () => setReplayControl({ showRings: !showRings }) },
                    ]
                  : []),
                { label: translate('Vec'), on: showVectors, click: () => setReplayControl({ showVectors: !showVectors }) },
                { label: translate('Kills'), on: showKills, click: () => setReplayControl({ showKills: !showKills }) },
                { label: translate('Hot'), on: rc.showHotspots, click: () => setReplayControl({ showHotspots: !rc.showHotspots }) },
                ...(viewMode === '3d'
                  ? [
                      { label: translate('Curt'), on: showCurtains, click: () => setShowCurtains((v) => !v) },
                      { label: translate('Domes'), on: showDomes, click: () => setShowDomes((v) => !v) },
                    ]
                  : []),
                ...(replayLayerList.length > 0
                  ? [{ label: translate('AI ({count})', { count: replayLayerList.length }), on: showAiLayers, click: () => setReplayControl({ showAiLayers: !showAiLayers }) }]
                  : []),
              ].map((b) => (
                <button
                  key={b.label}
                  onClick={b.click}
                  className="px-1 py-0.5 rounded font-semibold cursor-pointer border"
                  style={{
                    backgroundColor: b.on ? 'rgba(56, 189, 248, 0.18)' : 'transparent',
                    borderColor: b.on ? 'rgba(56, 189, 248, 0.48)' : 'transparent',
                    color: b.on ? '#bae6fd' : '#64748b',
                  }}
                >
                  {b.label}
                </button>
              ))}
              <span className="h-3 w-px bg-slate-700 mx-0.5" />
              <span className="text-[9px] font-mono-tac uppercase text-amber-400/90 px-0.5 font-bold">MSL</span>
              {MUNITION_MODES.map((mm) => (
                <button
                  key={mm.v}
                  title={translate(mm.title)}
                  onClick={() =>
                    setReplayControl({
                      munitionMode: mm.v,
                      showOrdnance: mm.v !== 'off',
                    })
                  }
                  className="px-1 py-0.5 rounded font-semibold cursor-pointer border"
                  style={{
                    backgroundColor:
                      munitionMode === mm.v
                        ? mm.v === 'lethal_me'
                          ? 'rgba(244, 63, 94, 0.25)'
                          : mm.v === 'off'
                            ? 'rgba(100, 116, 139, 0.22)'
                            : 'rgba(245, 158, 11, 0.22)'
                        : 'transparent',
                    borderColor:
                      munitionMode === mm.v
                        ? mm.v === 'lethal_me'
                          ? 'rgba(244, 63, 94, 0.55)'
                          : mm.v === 'off'
                            ? 'rgba(148, 163, 184, 0.35)'
                            : 'rgba(245, 158, 11, 0.55)'
                        : 'transparent',
                    color:
                      munitionMode === mm.v
                        ? mm.v === 'lethal_me'
                          ? '#fda4af'
                          : mm.v === 'off'
                            ? '#cbd5e1'
                            : '#fde68a'
                        : '#64748b',
                  }}
                >
                  {translate(mm.short)}
                </button>
              ))}
              <span className="h-3 w-px bg-slate-700 mx-0.5" />
              {TRAIL_PRESETS.map((tp) => (
                <button
                  key={tp.v}
                  onClick={() => setReplayControl({ trailWindowSec: tp.v, showFullTrail: tp.v === -1 })}
                  className="px-1 py-0.5 rounded font-mono-tac cursor-pointer"
                  style={{
                    backgroundColor: trailWindowSec === tp.v ? 'rgba(250, 204, 21, 0.22)' : 'transparent',
                    color: trailWindowSec === tp.v ? '#fef08a' : '#64748b',
                  }}
                >
                  {tp.v === 0 ? translate('Off') : tp.v === -1 ? translate('Full') : tp.label}
                </button>
              ))}
            </div>

            <div className="flex items-center gap-1.5 pointer-events-auto shrink-0">
              <div
                className="px-2 py-1 rounded-lg border backdrop-blur-md text-[10px] font-mono-tac flex items-center gap-2"
                style={{ backgroundColor: 'rgba(8, 16, 28, 0.86)', borderColor: 'var(--border)', color: '#cbd5e1' }}
              >
                <div className="h-1.5 border-b-2 border-l-2 border-r-2 border-cyan-300" style={{ width: scaleBar.px }} />
                <span>{scaleBar.label}</span>
              </div>
              <button
                onClick={() => setLegendOpen((o) => !o)}
                className="p-1.5 rounded-lg border backdrop-blur-md cursor-pointer"
                style={{
                  backgroundColor: legendOpen ? 'var(--accent-soft)' : 'rgba(8, 16, 28, 0.86)',
                  borderColor: legendOpen ? 'var(--accent)' : 'var(--border)',
                  color: legendOpen ? 'var(--accent)' : '#cbd5e1',
                }}
              >
                <HelpCircle className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>

          {/* Symbol Legend Popover */}
          {legendOpen && (
            <div
              className="phone-sheet absolute bottom-20 right-3 w-64 p-3 rounded-xl border shadow-2xl text-[10px] space-y-2 z-20 backdrop-blur-md"
              style={{ backgroundColor: 'rgba(8, 16, 28, 0.96)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
            >
              <div className="flex items-center justify-between font-bold text-xs text-cyan-300">
                <span>{translate('Replay Legend & Shortcuts')}</span>
                <button onClick={() => setLegendOpen(false)} className="cursor-pointer"><X className="w-3.5 h-3.5" /></button>
              </div>
              <div className="grid grid-cols-2 gap-1">
                <span className="flex items-center gap-1.5"><i className="w-2.5 h-2.5 rounded-full bg-yellow-400 inline-block" />{translate('Focused Player')}</span>
                <span className="flex items-center gap-1.5"><i className="w-2.5 h-2.5 rounded-full bg-sky-400 inline-block" />{translate('Friendly Jet')}</span>
                <span className="flex items-center gap-1.5"><i className="w-2.5 h-2.5 rounded-full inline-block" style={{ backgroundColor: '#ff2e97' }} />{translate('Enemy Jet + Vec')}</span>
                <span className="flex items-center gap-1.5"><i className="w-2.5 h-2.5 rounded-full bg-orange-500 inline-block" />{translate('LR-SAM / Ring')}</span>
              </div>
              <div className="pt-1.5 border-t border-slate-700 font-mono-tac space-y-0.5 text-slate-300">
                <div><b className="text-amber-300">Space</b> {translate('Play/Pause ·')} <b className="text-amber-300">←/→</b> ±5s</div>
                <div><b className="text-amber-300">Shift+←/→</b> ±30s · <b className="text-amber-300">0</b> {translate('Fit Map')}</div>
              </div>
            </div>
          )}

          {/* Bottom Cursor Telemetry Strip */}
          <div
            className="phone:hidden absolute bottom-1.5 left-2.5 right-2.5 flex items-center justify-between px-2.5 py-1 rounded border text-[10px] font-mono-tac pointer-events-none"
            style={{ backgroundColor: 'rgba(8, 16, 28, 0.84)', borderColor: 'var(--border)', color: '#cbd5e1' }}
          >
            <div className="flex items-center gap-3">
              <span className="text-cyan-300 font-bold">{cursorGrid ? cursorGrid.full : '---'}</span>
              <span>
                X {cursorWorld ? cursorWorld.x.toFixed(1) : '0.0'} · Z {cursorWorld ? cursorWorld.z.toFixed(1) : '0.0'} km
              </span>
              <span className="text-amber-300">{cam.zoom.toFixed(1)}×</span>
              {!isNE && !capturedMap && (
                <span className="inline-flex items-center gap-1 text-slate-400 pointer-events-auto">
                  <span>AWACS {translate('Grid')}</span>
                  <InfoTip
                    title={translate('Live WT Map (8111)')}
                    content={translate('AWACS Chart (play once live to cache WT map image)')}
                    iconSize={11}
                  />
                </span>
              )}
            </div>
            <span className="text-slate-400 truncate max-w-xs">
              {hovered ? hovered.item.title : translate('{count} active aircraft @ {time}', { count: activePositions.length, time: formatClock(rc.currentTimeSec) })}
            </span>
          </div>

          {hovered && (
            <div
              className="absolute pointer-events-none z-20 px-2.5 py-1.5 rounded-lg border text-xs shadow-lg"
              style={{
                left: Math.min(size.w - 250, hovered.x + 12),
                top: Math.max(8, hovered.y - 10),
                backgroundColor: 'rgba(8, 16, 28, 0.94)',
                borderColor: 'var(--accent)',
                color: '#f8fafc',
              }}
            >
              <div className="font-bold text-cyan-300">{hovered.item.title}</div>
              {hovered.item.subtitle && <div className="text-[10px] font-mono-tac text-amber-300">{hovered.item.subtitle}</div>}
              {hovered.item.body && <div className="text-[10px] text-slate-300">{hovered.item.body}</div>}
            </div>
          )}
        </div>

        {/* Bottom Scrubber + Synchronized Energy Chart */}
        <div
          className="phone-replay-time border-t p-2 space-y-1.5 shrink-0"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center gap-2 phone:portrait:flex-wrap">
            <button
              onClick={() => setReplayControl({ playing: !rc.playing })}
              className="w-8 h-8 phone:w-11 phone:h-11 rounded-lg flex items-center justify-center border cursor-pointer shrink-0"
              style={{ backgroundColor: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
            >
              {rc.playing ? <Pause className="w-4 h-4" /> : <Play className="w-4 h-4" />}
            </button>
            <span className="font-mono-tac text-xs font-bold w-24 phone:w-auto phone:whitespace-nowrap shrink-0">
              {formatClock(rc.currentTimeSec)} / {formatClock(durationS)}
            </span>

            {/* Scrubber Track with Pre-Join Shading + Event Ticks + Agent Annotations */}
            <div className="relative flex-1 h-7 phone:h-11 phone:portrait:order-last phone:portrait:basis-full flex items-center">
              {firstActiveSec > 15 && (
                <div
                  className="absolute left-0 top-1 bottom-1 rounded-l pointer-events-none"
                  style={{
                    width: `${Math.min(95, (firstActiveSec / durationS) * 100)}%`,
                    background: 'repeating-linear-gradient(45deg, rgba(100,116,139,0.22), rgba(100,116,139,0.22) 4px, rgba(15,23,42,0.2) 4px, rgba(15,23,42,0.2) 8px)',
                  }}
                  title={translate('Join-in-progress: no packets before {time}', { time: formatClock(firstActiveSec) })}
                />
              )}
              <div className="absolute inset-x-0 top-0 h-2 pointer-events-none">
                {activeMatch.kills
                  .filter((k) => k.category === 'air' || k.category === 'nuke')
                  .slice(0, 120)
                  .map((k) => (
                    <span
                      key={k.id}
                      className="absolute top-0 w-0.5 h-2"
                      style={{
                        left: `${Math.min(100, (k.timeSec / durationS) * 100)}%`,
                        backgroundColor: k.category === 'nuke' ? '#facc15' : k.killerTeam === myTeam ? '#39ff88' : '#ef4444',
                      }}
                    />
                  ))}
              </div>
              <div className="absolute inset-x-0 bottom-0 h-2.5 z-10">
                {ui.timelineAnnotations
                  .filter((ann) => ann.tSec >= 0 && ann.tSec <= durationS)
                  .map((ann) => (
                    <button
                      key={ann.id}
                      title={`${formatClock(ann.tSec)} — ${ann.label}${ann.note ? `: ${ann.note}` : ''}`}
                      onClick={() => jumpToMoment(ann.tSec, ann.x, ann.z)}
                      className="absolute bottom-0 -translate-x-1/2 w-2.5 h-2.5 rotate-45 border border-white cursor-pointer"
                      style={{
                        left: `${Math.min(100, (ann.tSec / durationS) * 100)}%`,
                        backgroundColor: ann.color || '#00e5ff',
                      }}
                    />
                  ))}
              </div>
              <input
                type="range"
                min={0}
                max={durationS}
                step={0.5}
                value={rc.currentTimeSec}
                onChange={(e) => setReplayControl({ currentTimeSec: Number(e.target.value), playing: false })}
                className="w-full accent-cyan-400 cursor-pointer relative z-0"
              />
            </div>

            <div className="touch-bar phone:min-w-0 phone:portrait:flex-1 flex items-center gap-0.5 rounded border p-0.5 text-[10px] font-mono-tac shrink-0" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
              {SPEED_OPTIONS.map((sp) => (
                <button
                  key={sp}
                  onClick={() => setReplayControl({ speed: sp })}
                  className="px-1.5 py-0.5 rounded cursor-pointer"
                  style={{
                    backgroundColor: rc.speed === sp ? 'var(--accent-soft)' : 'transparent',
                    color: rc.speed === sp ? 'var(--accent)' : 'var(--muted)',
                  }}
                >
                  {sp}×
                </button>
              ))}
            </div>
          </div>

          <div
            className="relative h-14 phone:h-10 phone:landscape:hidden rounded border overflow-hidden cursor-pointer"
            style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
            onClick={(e) => {
              const rect = e.currentTarget.getBoundingClientRect();
              const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
              setReplayControl({ currentTimeSec: ratio * durationS, playing: false });
            }}
          >
            <svg viewBox="0 0 1000 60" preserveAspectRatio="none" className="w-full h-full block">
              {energyData.pts.length > 1 && (
                <>
                  <polyline
                    fill="none"
                    stroke="#38bdf8"
                    strokeWidth="1.6"
                    points={energyData.pts.map((p) => `${(p.t / durationS) * 1000},${56 - (p.y / energyData.maxAlt) * 50}`).join(' ')}
                  />
                  <polyline
                    fill="none"
                    stroke="#34d399"
                    strokeWidth="1.2"
                    strokeDasharray="4,3"
                    points={energyData.pts.map((p) => `${(p.t / durationS) * 1000},${56 - Math.min(1, p.spd / 2400) * 50}`).join(' ')}
                  />
                </>
              )}
              <line x1={(rc.currentTimeSec / durationS) * 1000} y1="0" x2={(rc.currentTimeSec / durationS) * 1000} y2="60" stroke="#facc15" strokeWidth="2" />
            </svg>
            <div className="absolute top-1 left-2 text-[10px] font-mono-tac flex gap-3 pointer-events-none">
              <span className="text-sky-400">{translate('ALT (m)')}</span>
              <span className="text-emerald-400">{translate('SPD (km/h)')}</span>
              {firstActiveSec > 15 && <span className="text-slate-400">{translate('JOIN')} {formatClock(firstActiveSec)}</span>}
            </div>
          </div>
        </div>
      </div>

      {/* Right Dock: AI Debrief / Unit Inspector / Death Autopsy / Top Score Rackers / Events / Layers */}
      {replayDrawerOpen && (
        <div
          onClick={() => setReplayDrawerOpen(false)}
          className="phone:hidden fixed inset-0 bg-black/45 z-20 xl:hidden"
        />
      )}
      <aside
        className={`${replayDrawerOpen ? 'flex' : 'hidden xl:flex'} phone-drawer fixed inset-y-12 right-0 w-[min(380px,92vw)] shadow-2xl border-l flex-col overflow-hidden z-30 xl:static xl:inset-auto xl:w-96 xl:shrink-0 xl:shadow-none xl:z-auto`}
        style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
      >
        <div
          className="p-1.5 border-b flex items-center gap-1 text-[9.5px]"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          <div className="grid grid-cols-6 gap-1 flex-1">
          {(
            [
              { id: 'ai', label: ai?.grade ? translate('AI {grade}', { grade: ai.grade }) : pendingForCurrent ? translate('AI •') : translate('AI'), icon: <TacIntelIcon className="w-3 h-3" /> },
              { id: 'unit', label: selectedEntity ? translate('Unit •') : translate('Unit'), icon: <Radar className="w-3 h-3" /> },
              { id: 'deaths', label: translate('Dth ({count})', { count: activeMatch.review.deaths }), icon: <Skull className="w-3 h-3" /> },
              { id: 'leaders', label: translate('Top'), icon: <Trophy className="w-3 h-3" /> },
              { id: 'events', label: translate('Events'), icon: <Crosshair className="w-3 h-3" /> },
              { id: 'layers', label: translate('Layers'), icon: <Layers className="w-3 h-3" /> },
            ] as { id: RightTab; label: string; icon: React.ReactNode }[]
          ).map((t) => {
            const active = rightTab === t.id;
            return (
              <button
                key={t.id}
                onClick={() => setRightTab(t.id)}
                className="flex flex-col items-center justify-center py-1 rounded border font-semibold cursor-pointer"
                style={{
                  backgroundColor: active ? 'var(--accent-soft)' : 'var(--panel)',
                  borderColor: active ? 'var(--accent)' : 'var(--border)',
                  color: active ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {t.icon}
                <span className="mt-0.5 truncate">{t.label}</span>
              </button>
            );
          })}
          </div>
          <button
            onClick={() => setReplayDrawerOpen(false)}
            title="Close Panel"
            className="xl:hidden p-1.5 rounded border shrink-0 cursor-pointer"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
          {/* TAB 1: AI DEBRIEF (MCP) */}
          {rightTab === 'ai' && (
            <div className="space-y-3">
              <div
                className="p-3 rounded-lg border space-y-2"
                style={{ backgroundColor: 'var(--surface)', borderColor: pendingForCurrent ? '#facc15' : 'var(--border)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-bold text-cyan-300 flex items-center gap-1.5">
                    <TacIntelIcon className="w-3.5 h-3.5" />
                    <span>{translate('AI Replay Analyst (MCP)')}</span>
                    <InfoTip
                      title={translate('AI Replay Analyst (MCP)')}
                      content={
                        <>
                          {translate('New replays auto-queue when decoded. External AIs call')}{' '}
                          <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>replay_poll_pending</code>{' '}
                          →{' '}
                          <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>replay_get_summary</code>{' '}
                          →{' '}
                          <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>replay_publish_analysis</code>{' '}
                          {translate('(or auto-run via')} <code className="font-mono-tac">WT_TAC_AI_CMD</code>).
                        </>
                      }
                    />
                  </span>
                  {pendingForCurrent && (
                    <span className="px-1.5 py-0.5 rounded bg-amber-500/20 text-amber-300 font-mono-tac text-[9px] font-bold">
                      {translate('QUEUED')}
                    </span>
                  )}
                </div>
                <input
                  type="text"
                  placeholder={translate('Optional question (e.g. why did I die at 1:11?)')}
                  value={aiQuestion}
                  onChange={(e) => setAiQuestion(e.target.value)}
                  className="w-full px-2.5 py-1.5 rounded border text-[11px] outline-none"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <button
                  onClick={() => void handleRequestAI()}
                  disabled={requestingAI}
                  className="w-full flex items-center justify-center gap-1.5 py-1.5 rounded-md font-bold text-xs cursor-pointer disabled:opacity-50"
                  style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
                >
                  <Send className="w-3.5 h-3.5" />
                  <span>{requestingAI ? translate('Queueing...') : ai ? translate('Re-Analyze via MCP & Copy Prompt') : translate('Queue for AI & Copy MCP Prompt')}</span>
                </button>
                {lastPrompt && (
                  <button
                    onClick={() => {
                      void navigator.clipboard?.writeText(lastPrompt);
                      addToast({ title: translate('Copied MCP Prompt'), message: translate('Ready to paste into your AI agent'), level: 'info' });
                    }}
                    className="w-full flex items-center justify-center gap-1 text-[10px] text-cyan-300 hover:underline cursor-pointer"
                  >
                    <ClipboardCopy className="w-3 h-3" />
                    <span>{translate('Copy Prompt Again')}</span>
                  </button>
                )}
              </div>

              {ai ? (
                <>
                  <div
                    className="p-3 rounded-lg border space-y-2"
                    style={{ backgroundColor: 'var(--surface)', borderColor: '#34d399' }}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="text-[10px] font-mono-tac text-emerald-300 uppercase">{ai.author}</div>
                        <div className="font-extrabold text-sm leading-snug mt-0.5">{ai.headline}</div>
                      </div>
                      {ai.grade && (
                        <span className="px-2.5 py-1 rounded-lg bg-emerald-500/20 border border-emerald-400 text-emerald-200 font-mono-tac font-black text-base shrink-0">
                          {ai.grade}
                        </span>
                      )}
                    </div>
                    <div className="text-[11px] leading-relaxed space-y-1 text-slate-200">
                      {ai.summary.split('\n').filter(Boolean).map((line, idx) => (
                        <p key={idx}>{renderMdLine(line)}</p>
                      ))}
                    </div>
                  </div>

                  {ai.keyTakeaways && ai.keyTakeaways.length > 0 && (
                    <div className="p-3 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                      <div className="font-bold uppercase tracking-wider text-[10px] text-cyan-300">{translate('Key Takeaways')}</div>
                      {ai.keyTakeaways.map((kt, i) => (
                        <div key={i} className="flex gap-1.5 leading-snug">
                          <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400 shrink-0 mt-0.5" />
                          <span>{renderMdLine(kt)}</span>
                        </div>
                      ))}
                    </div>
                  )}

                  {ai.phases && ai.phases.length > 0 && (
                    <div className="p-3 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                      <div className="font-bold uppercase tracking-wider text-[10px]" style={{ color: 'var(--muted)' }}>
                        {translate('Sortie Phases (Click to Jump)')}
                      </div>
                      {ai.phases.map((ph, i) => (
                        <button
                          key={i}
                          onClick={() => jumpToMoment(ph.startSec, ph.focusX, ph.focusZ)}
                          className="w-full text-left p-2 rounded border hover:brightness-110 cursor-pointer space-y-0.5"
                          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                        >
                          <div className="flex justify-between font-bold text-cyan-300">
                            <span>{ph.title}</span>
                            <span className="font-mono-tac text-[10px] text-amber-300">
                              {formatClock(ph.startSec)}–{formatClock(ph.endSec)}
                            </span>
                          </div>
                          <div className="text-[11px] text-slate-300 leading-snug">{ph.summary}</div>
                        </button>
                      ))}
                    </div>
                  )}

                  {ai.deathReviews && ai.deathReviews.length > 0 && (
                    <div className="p-3 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                      <div className="font-bold uppercase tracking-wider text-[10px] text-rose-400">{translate('Death Root-Cause Audits')}</div>
                      {ai.deathReviews.map((dr, i) => (
                        <button
                          key={i}
                          onClick={() => jumpToMoment(Math.max(0, dr.timeSec - 5), dr.x, dr.z)}
                          className="w-full text-left p-2 rounded border hover:brightness-110 cursor-pointer space-y-1"
                          style={{ backgroundColor: 'var(--panel)', borderColor: 'rgba(244,63,94,0.35)' }}
                        >
                          <div className="flex justify-between font-bold text-rose-300">
                            <span>{dr.killer} ({dr.weapon})</span>
                            <span className="font-mono-tac text-[10px]">{dr.timeFmt || formatClock(dr.timeSec)}</span>
                          </div>
                          <div className="text-[11px] text-slate-300"><b className="text-amber-300">{translate('Cause:')}</b> {dr.cause}</div>
                          <div className="text-[11px] text-emerald-300"><b>{translate('Fix:')}</b> {dr.fix}</div>
                        </button>
                      ))}
                    </div>
                  )}

                  {ai.enemyIntel && ai.enemyIntel.length > 0 && (
                    <div className="p-3 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                      <div className="font-bold uppercase tracking-wider text-[10px] text-fuchsia-300">{translate('Enemy MVP Counter-Intel')}</div>
                      {ai.enemyIntel.map((ei, i) => (
                        <div key={i} className="p-2 rounded border space-y-0.5" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                          <div className="font-bold flex justify-between">
                            <span className="text-fuchsia-300">{ei.name}</span>
                            {ei.role && <span className="text-[10px] font-mono-tac text-slate-400">{ei.role}</span>}
                          </div>
                          <div className="text-[11px] text-slate-300">{ei.strategy}</div>
                          <div className="text-[11px] text-emerald-300"><b>{translate('Counter:')}</b> {ei.counter}</div>
                        </div>
                      ))}
                    </div>
                  )}

                  {ai.nextMatchPlan && ai.nextMatchPlan.length > 0 && (
                    <div className="p-3 rounded-lg border space-y-1" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                      <div className="font-bold uppercase tracking-wider text-[10px] text-amber-300">{translate('Next Sortie Gameplan')}</div>
                      {ai.nextMatchPlan.map((step, i) => (
                        <div key={i} className="flex gap-1.5 text-[11px]">
                          <span className="font-mono-tac text-amber-300">{i + 1}.</span>
                          <span>{step}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              ) : (
                <div className="p-3 rounded-lg border flex items-center justify-center gap-1.5 text-[11px]" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--muted)' }}>
                  <span>{translate('No AI debrief published for this replay yet.')}</span>
                  <InfoTip
                    title={translate('AI Brief')}
                    content={
                      <>
                        {translate('Click')} <strong>{translate('Queue for AI & Copy MCP Prompt')}</strong>{' '}
                        {translate('above so an external AI with deep War Thunder knowledge analyzes your match and pushes custom layers directly onto the map.')}
                      </>
                    }
                  />
                </div>
              )}

              {Object.keys(ui.customWidgets).length > 0 && <AgentWidgetDock />}
            </div>
          )}

          {/* TAB 2: CLICKED UNIT INSPECTOR */}
          {rightTab === 'unit' && (
            <UnitInspectorPanel
              match={activeMatch}
              bundle={neBundle}
              myTeam={myTeam}
              currentTimeSec={rc.currentTimeSec}
              focusPlayerId={rc.focusPlayerId}
              comparePlayerId={comparePlayerId}
              hiddenPlayers={rc.hiddenPlayers ?? []}
              selectedEntity={selectedEntity}
              onSelectEntity={handleSelectEntity}
              onFollowPlayer={(pid) => {
                setReplayControl({ focusPlayerId: pid });
                const tr = activeMatch.tracks.find((x) => x.playerId === pid);
                const s = tr ? sampleTrackAtTime(tr, rc.currentTimeSec) : null;
                if (s) {
                  setCam((c) => ({ ...c, cx: s.x, cz: s.z, zoom: Math.max(c.zoom, 1.8) }));
                  setJumpTarget3D((prev) => ({ x: s.x, z: s.z, altM: s.y, seq: (prev?.seq ?? 0) + 1 }));
                }
              }}
              onChasePlayer3D={(pid) => {
                setReplayControl({ focusPlayerId: pid });
                setViewMode('3d');
                setCamera3DMode('chase');
              }}
              onToggleCompare={(pid) => setComparePlayerId((cur) => (cur === pid ? null : pid))}
              onIsolatePlayer={isolatePlayer}
              onToggleHidePlayer={togglePlayerHidden}
              onJumpToMoment={jumpToMoment}
              onWatchLast12s={watchLast12s}
            />
          )}

          {/* TAB 3: DEATH AUTOPSY (WHICH AA / PLAYER KILLED YOU) */}
          {rightTab === 'deaths' && (
            <DeathAutopsyPanel
              match={activeMatch}
              bundle={neBundle}
              onSelectDeath={(idx) => {
                const d = activeMatch.review?.deathsDetail?.[idx - 1];
                if (d) {
                  handleSelectEntity({ kind: 'death', death: d, index: idx });
                  jumpToMoment(Math.max(0, d.timeSec - 3), d.x, d.z, d.altM);
                }
              }}
              onWatchLast12s={watchLast12s}
            />
          )}

          {/* TAB 4: TOP SCORE RACKERS + FULL ROSTER */}
          {rightTab === 'leaders' && (
            <ScoreRackersPanel
              match={activeMatch}
              bundle={neBundle}
              myTeam={myTeam}
              focusPlayerId={rc.focusPlayerId}
              comparePlayerId={comparePlayerId}
              hiddenPlayers={rc.hiddenPlayers ?? []}
              onInspectPlayer={(pid) => handleSelectEntity({ kind: 'player', playerId: pid })}
              onFollowPlayer={(pid, startSec, pos) => {
                setReplayControl({ focusPlayerId: pid });
                handleSelectEntity({ kind: 'player', playerId: pid });
                if (typeof startSec === 'number') {
                  jumpToMoment(startSec + 10, pos?.[0], pos?.[1]);
                }
              }}
              onToggleCompare={(pid) => setComparePlayerId((cur) => (cur === pid ? null : pid))}
              onToggleHide={togglePlayerHidden}
            />
          )}

          {/* TAB 3: UNIFIED EVENTS FEED */}
          {rightTab === 'events' && (
            <div className="space-y-2">
              <div className="flex gap-1 text-[10px] font-mono-tac">
                {([{ id: 'all', l: translate('All') }, { id: 'mine', l: translate('Mine') }, { id: 'kills', l: translate('Kills') }, { id: 'nukes', l: translate('Nukes') }, { id: 'ordnance', l: translate('Ord') }] as { id: EventFilter; l: string }[]).map((f) => (
                  <button
                    key={f.id}
                    onClick={() => setEventFilter(f.id)}
                    className="flex-1 py-1 rounded border cursor-pointer font-semibold"
                    style={{
                      backgroundColor: eventFilter === f.id ? 'var(--accent-soft)' : 'var(--surface)',
                      borderColor: eventFilter === f.id ? 'var(--accent)' : 'var(--border)',
                      color: eventFilter === f.id ? 'var(--accent)' : 'var(--muted)',
                    }}
                  >
                    {f.l}
                  </button>
                ))}
              </div>
              {unifiedEvents.length === 0 ? (
                <div className="text-[11px] text-center py-6" style={{ color: 'var(--muted)' }}>
                  {translate('No events match this filter.')}
                </div>
              ) : (
                <div className="space-y-1">
                  {unifiedEvents.map((ev) => (
                    <button
                      key={ev.id}
                      onClick={() => jumpToMoment(Math.max(0, ev.tSec - 3), ev.x, ev.z)}
                      className="w-full text-left p-2 rounded border flex items-center justify-between gap-2 hover:brightness-110 cursor-pointer"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                    >
                      <div className="min-w-0">
                        <div className="font-semibold truncate" style={{ color: ev.color }}>{ev.title}</div>
                        <div className="text-[10px] font-mono-tac truncate" style={{ color: 'var(--muted)' }}>{ev.sub}</div>
                      </div>
                      <span className="font-mono-tac text-[10px] shrink-0 text-slate-300">{ev.tFmt}</span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          {/* TAB 4: REPLAY LAYER MANAGER */}
          {rightTab === 'layers' && (
            <div className="space-y-3">
              <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                <SectionHeader title={translate('Map Reference Layers')} accentClass="text-cyan-300" />
                <div className="space-y-0.5">
                  {[
                    { label: translate('8×8 Grid & Keypads'), on: showGrid, set: () => setReplayControl({ showGrid: !showGrid }) },
                    ...(isNE
                      ? [
                          { label: translate('4K Topo Contours'), on: showTopo, set: () => setReplayControl({ showTopo: !showTopo }) },
                          { label: translate('Vector Road Network'), on: showRoads, set: () => setReplayControl({ showRoads: !showRoads }) },
                          { label: translate('SAM Batteries'), on: showSams, set: () => setReplayControl({ showSams: !showSams }) },
                          { label: translate('Enemy Threat Rings'), on: showRings, set: () => setReplayControl({ showRings: !showRings }) },
                          { label: translate('Airfields & Carriers'), on: showAirfields, set: () => setReplayControl({ showAirfields: !showAirfields }) },
                          { label: translate('Bases / AEW / Ships'), on: showBases, set: () => setReplayControl({ showBases: !showBases }) },
                        ]
                      : []),
                  ].map((item) => (
                    <div
                      key={item.label}
                      onClick={item.set}
                      className="flex items-center justify-between py-1 px-1 rounded hover:bg-white/5 cursor-pointer select-none"
                    >
                      <span style={{ color: item.on ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
                      <ToggleSwitch size="xs" checked={item.on} onChange={item.set} label={item.label} />
                    </div>
                  ))}
                </div>
                {isNE && showTopo && (
                  <div className="space-y-1 pt-1">
                    <div className="flex justify-between text-[10px]" style={{ color: 'var(--muted)' }}>
                      <span>{translate('Topo Opacity')}</span>
                      <span className="font-mono-tac">{Math.round(topoAlpha * 100)}%</span>
                    </div>
                    <input
                      type="range"
                      min={0}
                      max={1}
                      step={0.05}
                      value={topoAlpha}
                      onChange={(e) => setReplayControl({ topoAlpha: Number(e.target.value) })}
                      className="w-full cursor-pointer"
                    />
                  </div>
                )}
              </div>

              <div className="p-3 rounded-lg border space-y-2.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                <SectionHeader
                  title={translate('Munitions & Ballistics (MCP Synced)')}
                  accentClass="text-amber-300"
                  tipTitle={translate('Munitions & Ballistics (MCP Synced)')}
                  tip="Filter 2D/3D weapon arcs by shooter/lethality or click specific missiles to isolate. Synced with MCP."
                  right={
                    <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-200 font-mono-tac text-[9px] font-bold">
                      {filteredBallistics.length}/{allBallistics.length}
                    </span>
                  }
                />
                <div className="grid grid-cols-3 gap-1 text-[10px]">
                  {MUNITION_MODES.map((mm) => (
                    <button
                      key={mm.v}
                      title={translate(mm.title)}
                      onClick={() =>
                        setReplayControl({
                          munitionMode: mm.v,
                          showOrdnance: mm.v !== 'off',
                        })
                      }
                      className="py-1 px-1.5 rounded border font-bold cursor-pointer truncate"
                      style={{
                        backgroundColor:
                          munitionMode === mm.v
                            ? mm.v === 'lethal_me'
                              ? 'rgba(244,63,94,0.22)'
                              : 'rgba(245,158,11,0.22)'
                            : 'var(--panel)',
                        borderColor:
                          munitionMode === mm.v
                            ? mm.v === 'lethal_me'
                              ? '#fb7185'
                              : '#f59e0b'
                            : 'var(--border)',
                        color:
                          munitionMode === mm.v
                            ? mm.v === 'lethal_me'
                              ? '#fecdd3'
                              : '#fde68a'
                            : 'var(--muted)',
                      }}
                    >
                      {translate(mm.label)}
                    </button>
                  ))}
                </div>
                <div className="space-y-1">
                  <div className="flex items-center justify-between text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                    <span>{translate('WEAPON CLASS FILTER')}</span>
                    {munitionTypes.length > 0 && (
                      <button
                        onClick={() => setReplayControl({ munitionTypes: [] })}
                        className="text-cyan-300 hover:underline cursor-pointer"
                      >
                        {translate('Reset All')}
                      </button>
                    )}
                  </div>
                  <div className="grid grid-cols-3 gap-1 text-[10px] font-mono-tac">
                    {MUNITION_CLASSES.map((cls) => {
                      const meta = MUNITION_CLASS_META[cls];
                      const active = munitionTypes.length === 0 || munitionTypes.includes(cls);
                      const explicit = munitionTypes.includes(cls);
                      return (
                        <button
                          key={cls}
                          onClick={() => toggleMunitionFilter(cls)}
                          className="py-1 px-1.5 rounded border font-bold cursor-pointer flex items-center justify-center gap-1"
                          style={{
                            backgroundColor: explicit ? `${meta.color}28` : active ? 'var(--panel)' : 'transparent',
                            borderColor: explicit ? meta.color : active ? 'var(--border)' : 'rgba(100,116,139,0.2)',
                            color: active ? meta.color : '#64748b',
                            opacity: active ? 1 : 0.45,
                          }}
                        >
                          <span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: meta.color }} />
                          <span>{meta.short}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
                {specificMunitionTypes.length > 0 && (
                  <div className="space-y-1">
                    <div className="flex items-center justify-between text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                      <span>{translate('SPECIFIC MISSILES (')}{specificMunitionTypes.length})</span>
                    </div>
                    <div className="flex flex-wrap gap-1 max-h-32 overflow-y-auto pr-0.5 text-[9.5px] font-mono-tac">
                      {specificMunitionTypes.map((sp) => {
                        const explicit = munitionTypes.includes(sp.key);
                        const active = munitionTypes.length === 0 || explicit || munitionTypes.includes(sp.mClass);
                        return (
                          <button
                            key={sp.key}
                            title={translate('{name} ({total} total, {kills} lethal) — Click to isolate', { name: sp.label, total: sp.count, kills: sp.lethalCount })}
                            onClick={() => toggleMunitionFilter(sp.key)}
                            className="py-0.5 px-1.5 rounded border font-bold cursor-pointer flex items-center gap-1 transition"
                            style={{
                              backgroundColor: explicit ? `${sp.color}2e` : active ? 'var(--panel)' : 'transparent',
                              borderColor: explicit ? sp.color : active ? 'var(--border)' : 'rgba(100,116,139,0.22)',
                              color: explicit ? '#ffffff' : active ? sp.color : '#64748b',
                              opacity: active ? 1 : 0.42,
                            }}
                          >
                            <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: sp.color }} />
                            <span>{sp.label}</span>
                            <span className="text-[8.5px] opacity-75">({sp.count})</span>
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}
                <div className="space-y-0.5">
                  <div
                    onClick={() => setReplayControl({ showBallisticArcs: !showBallisticArcs })}
                    className="flex items-center justify-between py-1 px-1 rounded hover:bg-white/5 cursor-pointer select-none"
                  >
                    <span style={{ color: showBallisticArcs ? 'var(--text)' : 'var(--muted)' }}>{translate('3D/2D Ballistic Trajectory Arcs')}</span>
                    <ToggleSwitch
                      size="xs"
                      accent="amber"
                      checked={showBallisticArcs}
                      onChange={(next) => setReplayControl({ showBallisticArcs: next })}
                      label={translate('3D/2D Ballistic Trajectory Arcs')}
                    />
                  </div>
                  <div
                    onClick={() => setReplayControl({ showMunitionLabels: !showMunitionLabels })}
                    className="flex items-center justify-between py-1 px-1 rounded hover:bg-white/5 cursor-pointer select-none"
                  >
                    <span style={{ color: showMunitionLabels ? 'var(--text)' : 'var(--muted)' }}>{translate('Missile Weapon Callout Tags')}</span>
                    <ToggleSwitch
                      size="xs"
                      accent="amber"
                      checked={showMunitionLabels}
                      onChange={(next) => setReplayControl({ showMunitionLabels: next })}
                      label={translate('Missile Weapon Callout Tags')}
                    />
                  </div>
                </div>
              </div>

              <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                <SectionHeader title={translate('Tracks, Vectors & Labels')} accentClass="text-amber-300" />
                <div className="grid grid-cols-4 gap-1 text-[10px]">
                  {LABEL_MODES.map((m) => (
                    <button
                      key={m.v}
                      onClick={() => setReplayControl({ labelMode: m.v, showLabels: m.v !== 'off' })}
                      className="py-1 rounded border font-bold cursor-pointer"
                      style={{
                        backgroundColor: labelMode === m.v ? 'var(--accent-soft)' : 'var(--panel)',
                        borderColor: labelMode === m.v ? 'var(--accent)' : 'var(--border)',
                        color: labelMode === m.v ? 'var(--accent)' : 'var(--muted)',
                      }}
                    >
                      {translate(m.label)}
                    </button>
                  ))}
                </div>
                <div className="grid grid-cols-5 gap-1 text-[10px] font-mono-tac">
                  {TRAIL_PRESETS.map((tp) => (
                    <button
                      key={tp.v}
                      onClick={() => setReplayControl({ trailWindowSec: tp.v, showFullTrail: tp.v === -1 })}
                      className="py-1 rounded border cursor-pointer"
                      style={{
                        backgroundColor: trailWindowSec === tp.v ? 'rgba(250,204,21,0.18)' : 'var(--panel)',
                        borderColor: trailWindowSec === tp.v ? '#facc15' : 'var(--border)',
                        color: trailWindowSec === tp.v ? '#fef08a' : 'var(--muted)',
                      }}
                    >
                      {tp.v === 0 ? translate('Off') : tp.v === -1 ? translate('Full') : tp.label}
                    </button>
                  ))}
                </div>
                <div className="space-y-0.5">
                  {[
                    { label: translate('Movement Vectors'), on: showVectors, set: () => setReplayControl({ showVectors: !showVectors }) },
                    { label: translate('Kill Vectors & BVR Ranges'), on: showKills, set: () => setReplayControl({ showKills: !showKills }) },
                    { label: translate('Nuke Bursts'), on: showNukes, set: () => setReplayControl({ showNukes: !showNukes }) },
                    { label: translate('Ordnance Launches'), on: rc.showOrdnance, set: () => setReplayControl({ showOrdnance: !rc.showOrdnance }) },
                    { label: translate('Furball Hotspots'), on: rc.showHotspots, set: () => setReplayControl({ showHotspots: !rc.showHotspots }) },
                  ].map((item) => (
                    <div
                      key={item.label}
                      onClick={item.set}
                      className="flex items-center justify-between py-1 px-1 rounded hover:bg-white/5 cursor-pointer select-none"
                    >
                      <span style={{ color: item.on ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
                      <ToggleSwitch size="xs" checked={item.on} onChange={item.set} label={item.label} />
                    </div>
                  ))}
                </div>
              </div>

              <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                <SectionHeader
                  title={translate('MCP Replay Layers (').replace(/\s*\($/, '')}
                  count={replayLayerList.length}
                  accentClass="text-emerald-300"
                  tip={
                    <>
                      {translate('No AI overlays attached to this replay yet. Publish via')}{' '}
                      <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>replay_publish_analysis</code>{' '}
                      {translate('or')}{' '}
                      <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>map_upsert_layer</code>.
                    </>
                  }
                  right={
                    <ToggleSwitch
                      size="xs"
                      checked={showAiLayers}
                      onChange={(next) => setReplayControl({ showAiLayers: next })}
                      label={translate('MCP Replay Layers (').replace(/\s*\($/, '')}
                    />
                  }
                />
                {replayLayerList.length === 0 ? (
                  <div className="text-[11px]" style={{ color: 'var(--muted)' }}>
                    {translate('None')}
                  </div>
                ) : (
                  replayLayerList.map((l) => (
                    <div key={l.id} className="p-2 rounded border space-y-1" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                      <div className="flex items-center justify-between gap-2">
                        <button
                          onClick={() => toggleCustomLayer(l.id)}
                          className="flex items-center gap-1.5 font-semibold truncate cursor-pointer"
                          style={{ color: l.visible ? 'var(--text)' : 'var(--muted)' }}
                        >
                          {l.visible ? <Eye className="w-3.5 h-3.5 text-cyan-300" /> : <EyeOff className="w-3.5 h-3.5" />}
                          <span className="truncate">{l.name}</span>
                        </button>
                        <button onClick={() => removeCustomLayer(l.id)} className="text-slate-400 hover:text-rose-400 cursor-pointer">
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                      <input
                        type="range"
                        min={0}
                        max={1}
                        step={0.05}
                        value={l.opacity ?? 1}
                        onChange={(e) => toggleCustomLayer(l.id, l.visible, Number(e.target.value))}
                        className="w-full accent-cyan-400 cursor-pointer"
                      />
                    </div>
                  ))
                )}
              </div>
              {activeMatch.clientNotes?.length > 0 && (
                <details className="p-2.5 rounded-lg border" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                  <summary className="font-bold uppercase tracking-wider text-[10px] flex items-center gap-1.5 text-amber-300 cursor-pointer select-none">
                    <ShieldAlert className="w-3 h-3" />
                    <span>{translate('Client Replay Notes')} ({activeMatch.clientNotes.length})</span>
                  </summary>
                  <div className="space-y-1 mt-2">
                    {activeMatch.clientNotes.map((n, i) => (
                      <div key={i} className="text-[10px] leading-snug" style={{ color: 'var(--muted)' }}>• {n}</div>
                    ))}
                  </div>
                </details>
              )}
            </div>
          )}
        </div>
      </aside>
    </div>
  );
};
