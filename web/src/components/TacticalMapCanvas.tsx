import { translate, categoryLabel, type Message, useLanguage } from '../i18n';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Compass,
  Crosshair,
  Eye,
  EyeOff,
  HelpCircle,
  Maximize2,
  PanelRightClose,
  PanelRightOpen,
  RotateCcw,
  Ruler,
  ShieldAlert,
  Target,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { AirfieldSite, LiveObj, MapProbeResponse, NEMapBundle, SamSite } from '../types';
import { PoiGuideHUD } from './PoiGuideHUD';
import { SamStatusBoard } from './SamStatusBoard';
import { canvasDpr, centerBesidePanel, useIsPhone } from '../utils/phone';
import { renderCustomLayers, type CanvasHitItem } from '../utils/customLayers';
import {
  abbreviateSpAA,
  buildPoiSubTargets,
  buildPoiSubTargetsForTarget,
  computeProgressivePoiCamera,
  formatNudge,
  getOrdnanceProfile,
  getSamOrbitGeometry,
  playKillSolutionTone,
  playSamRotationLockTone,
  resolveGuidedTarget,
  rotateSubUnitOffset,
  type GuidedTarget,
} from '../utils/ordnanceSplash';
import {
  classifyLiveObj,
  drawLiveRunway,
  drawLiveUnitSymbol,
  isAirCategory,
  isShipCategory,
  isWarehouseCategory,
  liveUnitDisplayName,
} from '../utils/liveSymbols';
import {
  computeZoomIconScale,
  drawAewRadarSymbol,
  drawAirfieldSymbol,
  drawBaseSymbol,
  drawGridAndKeypads,
  drawPillLabel,
  drawSamBatterySymbol,
  drawShipSymbol,
  type LabelBox,
} from '../utils/mapRender';
import {
  compassHeading,
  decodeLosCells,
  formatGridKeypad,
  keypadLabel,
  kmToPx,
  resolveMapAssetUrls,
  screenToWorld,
  worldToScreen,
  type MapViewport,
} from '../utils/tactical';

interface RoadEntry {
  name: string;
  surface: string;
  points: [number, number, number][]; // [xM, yM, zM]
}

interface ContextMenuState {
  sx: number;
  sy: number;
  wx: number;
  wz: number;
  targetKey?: string;
  targetLabel?: string;
  afId?: string;
}

const MAPS: { id: string; label: Message }[] = [
  { id: 'city', label: 'Southeastern City' },
  { id: 'archipelago', label: 'Archipelago' },
  { id: 'kamchatka', label: 'Kamchatka' },
  { id: 'northern_islands', label: 'Northern Islands' },
];

const LOS_ALT_PRESETS = [
  { m: 100, label: '100m' },
  { m: 500, label: '500m' },
  { m: 1500, label: '1.5k' },
  { m: 3000, label: '3k' },
  { m: 6000, label: '6k' },
];

const imageCache = new Map<string, HTMLImageElement>();
const roadCache = new Map<string, RoadEntry[]>();

function loadCachedImage(url: string, onLoad: () => void): HTMLImageElement | null {
  if (!url) return null;
  const cached = imageCache.get(url);
  if (cached) {
    return cached.complete && cached.naturalWidth > 0 ? cached : null;
  }
  const img = new Image();
  img.crossOrigin = 'anonymous';
  img.onload = onLoad;
  img.src = url;
  imageCache.set(url, img);
  return null;
}

function resolveLiveHeadingRad(obj: LiveObj): number | null {
  const dx = obj.dx ?? 0;
  const dy = obj.dy ?? 0;
  if (Math.hypot(dx, dy) > 1e-4) {
    // Check dx/dy first because Go omits hdgDeg when heading is exactly 0° (due North).
    return Math.atan2(dx, -dy);
  }
  if (typeof obj.hdgDeg === 'number' && Number.isFinite(obj.hdgDeg)) {
    return (obj.hdgDeg * Math.PI) / 180;
  }
  return null;
}

function drawMovementVector(
  ctx: CanvasRenderingContext2D,
  ox: number,
  oy: number,
  rad: number,
  lenPx: number,
  color: string,
  isEnemy: boolean,
) {
  const ux = Math.sin(rad);
  const uy = -Math.cos(rad);
  const startOffset = 8;
  const sx = ox + ux * startOffset;
  const sy = oy + uy * startOffset;
  const tx = ox + ux * (startOffset + lenPx);
  const ty = oy + uy * (startOffset + lenPx);

  ctx.save();
  // Dark casing stroke for readability over bright terrain or water
  ctx.strokeStyle = 'rgba(4, 8, 16, 0.85)';
  ctx.lineWidth = isEnemy ? 4.4 : 3.4;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.moveTo(sx, sy);
  ctx.lineTo(tx, ty);
  ctx.stroke();

  // Colored leader shaft
  ctx.strokeStyle = color;
  ctx.lineWidth = isEnemy ? 2.4 : 1.8;
  ctx.beginPath();
  ctx.moveTo(sx, sy);
  ctx.lineTo(tx, ty);
  ctx.stroke();

  // Perpendicular midpoint tick on enemy movement vectors
  if (isEnemy && lenPx >= 22) {
    const mx = ox + ux * (startOffset + lenPx * 0.5);
    const my = oy + uy * (startOffset + lenPx * 0.5);
    const px = -uy;
    const py = ux;
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.moveTo(mx - px * 3.5, my - py * 3.5);
    ctx.lineTo(mx + px * 3.5, my + py * 3.5);
    ctx.stroke();
  }

  // Directional arrowhead at tip
  const headLen = isEnemy ? 8.2 : 6.8;
  const headW = isEnemy ? 4.8 : 3.9;
  const bx = tx - ux * headLen;
  const by = ty - uy * headLen;
  const nx = -uy;
  const ny = ux;
  ctx.fillStyle = color;
  ctx.strokeStyle = 'rgba(4, 8, 16, 0.85)';
  ctx.lineWidth = 1.2;
  ctx.beginPath();
  ctx.moveTo(tx, ty);
  ctx.lineTo(bx + nx * headW, by + ny * headW);
  ctx.lineTo(bx - nx * headW, by - ny * headW);
  ctx.closePath();
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}

function pickScaleBarKm(pxPerKm: number): { km: number; px: number; label: string } {
  const ticks = [0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 25, 50];
  let best = ticks[0];
  for (const km of ticks) {
    const px = km * pxPerKm;
    if (px >= 56 && px <= 145) {
      best = km;
      break;
    }
    if (px < 56) best = km;
  }
  const px = Math.max(24, Math.min(180, best * pxPerKm));
  return {
    km: best,
    px,
    label: best < 1 ? `${Math.round(best * 1000)} m` : `${best} km`,
  };
}

export const TacticalMapCanvas: React.FC = () => {
  const language = useLanguage();
  const ui = useTacStore((s) => s.ui);
  const mapBundles = useTacStore((s) => s.mapBundles);
  const losGrid = useTacStore((s) => s.losGrid);
  const loadingLos = useTacStore((s) => s.loadingLos);
  const live = useTacStore((s) => s.live);
  const aircraftCatalog = useTacStore((s) => s.aircraftCatalog);
  const rulerMode = useTacStore((s) => s.rulerMode);
  const rulerCoords = useTacStore((s) => s.rulerCoords);
  const drawerOpen = useTacStore((s) => s.drawerOpen);
  const hoveredTargetKey = useTacStore((s) => s.hoveredTargetKey);
  const poiGuide = useTacStore((s) => s.poiGuide);
  const samBoardOpen = useTacStore((s) => s.samBoardOpen);

  const setCamera = useTacStore((s) => s.setCamera);
  const setCameraLocal = useTacStore((s) => s.setCameraLocal);
  const setMap = useTacStore((s) => s.setMap);
  const toggleLayer = useTacStore((s) => s.toggleLayer);
  const toggleKilled = useTacStore((s) => s.toggleKilled);
  const clearPlan = useTacStore((s) => s.clearPlan);
  const selectAirfield = useTacStore((s) => s.selectAirfield);
  const selectTarget = useTacStore((s) => s.selectTarget);
  const setRulerMode = useTacStore((s) => s.setRulerMode);
  const setRulerCoords = useTacStore((s) => s.setRulerCoords);
  const setDrawerOpen = useTacStore((s) => s.setDrawerOpen);
  const setInspectorTab = useTacStore((s) => s.setInspectorTab);
  const setHoveredTargetKey = useTacStore((s) => s.setHoveredTargetKey);
  const startPoiGuide = useTacStore((s) => s.startPoiGuide);
  const stopPoiGuide = useTacStore((s) => s.stopPoiGuide);
  const setPoiGuideSub = useTacStore((s) => s.setPoiGuideSub);
  const completeAndAdvancePoiSub = useTacStore((s) => s.completeAndAdvancePoiSub);
  const setPoiGuideAutoZoom = useTacStore((s) => s.setPoiGuideAutoZoom);
  const setPoiGuideSimSpi = useTacStore((s) => s.setPoiGuideSimSpi);
  const setSamBoardOpen = useTacStore((s) => s.setSamBoardOpen);
  const probeMapPhysics = useTacStore((s) => s.probeMapPhysics);
  const setReplayControl = useTacStore((s) => s.setReplayControl);
  const setView = useTacStore((s) => s.setView);
  const addToast = useTacStore((s) => s.addToast);

  const isLiveWTMode = ui.mapId === 'live_wt';
  const bundle: NEMapBundle | undefined = isLiveWTMode
    ? undefined
    : mapBundles[`${ui.mapId}:${ui.mirror ? 'mirror' : 'std'}`] ??
      mapBundles[`${ui.mapId}:std`];

  const assets = useMemo(() => {
    if (isLiveWTMode) {
      const span = live.mapSpanKm > 0 ? live.mapSpanKm : 131.072;
      const min = live.mapSpanKm > 0 ? live.mapMinKm : -65.536;
      const sig = encodeURIComponent(live.matchSignature || 'live');
      return {
        minKm: min,
        spanKm: span,
        imageUrl: `/api/live/map.img?sig=${sig}`,
        topoUrl: '',
        roadsUrl: '',
      };
    }
    return resolveMapAssetUrls(bundle, ui.mapId);
  }, [isLiveWTMode, live.mapMinKm, live.mapSpanKm, live.matchSignature, bundle, ui.mapId]);

  const selectedAircraft = useMemo(
    () => aircraftCatalog.find((a) => a.id === ui.selectedAircraftId) ?? null,
    [aircraftCatalog, ui.selectedAircraftId],
  );

  const containerRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const hitsRef = useRef<CanvasHitItem[]>([]);
  const dragRef = useRef<{
    mode: 'pan' | 'ruler' | null;
    startX: number;
    startY: number;
    startCx: number;
    startCz: number;
    moved: boolean;
  }>({ mode: null, startX: 0, startY: 0, startCx: 0, startCz: 0, moved: false });
  const pointersRef = useRef<Map<number, { x: number; y: number }>>(new Map());
  const pendingCameraRef = useRef<{ cx: number; cz: number; zoom: number } | null>(null);
  const cameraFrameRef = useRef(0);
  const lastPointerTypeRef = useRef('mouse');
  const pinchRef = useRef<{
    startDist: number;
    startZoom: number;
    anchorWx: number;
    anchorWz: number;
  } | null>(null);
  const longPressTimerRef = useRef<number | null>(null);
  const longPressFiredRef = useRef(false);
  const lastTouchTapRef = useRef<{ t: number; x: number; y: number } | null>(null);
  const cursorProbeTimerRef = useRef<number | null>(null);
  const rulerProbeTimerRef = useRef<number | null>(null);
  const enemyTrailsRef = useRef<{ x: number; z: number; pts: [number, number][]; seenAt: number }[]>([]);
  const lastLiveSigRef = useRef<string>('');
  const wasInKillZoneRef = useRef<{ key: string; inZone: boolean }>({ key: '', inZone: false });
  const lastHudKillToastIdRef = useRef<number>(0);
  const prevLockedSamKeysRef = useRef<Set<string>>(new Set());
  const lockMatchRef = useRef(0);
  const lockedPulseMapRef = useRef<Map<string, number>>(new Map());

  // Derived Universal Precision POI Guidance context (SAM, AEW, Base/Depot/TBM/ASM, Airfield)
  const guidedTarget = useMemo<GuidedTarget | null>(() => {
    if (!poiGuide?.active) return null;
    return resolveGuidedTarget(bundle, poiGuide.siteKey);
  }, [poiGuide?.active, poiGuide?.siteKey, bundle]);

  const guidedSamRotation = useMemo(() => {
    if (!guidedTarget || guidedTarget.kind !== 'sam') return undefined;
    return live.samRotations?.[guidedTarget.key] ?? live.samStatuses?.[guidedTarget.key]?.rotation;
  }, [guidedTarget, live.samRotations, live.samStatuses]);

  const guidedSubTargets = useMemo(
    () => (guidedTarget ? buildPoiSubTargetsForTarget(guidedTarget, guidedSamRotation) : []),
    [guidedTarget, guidedSamRotation],
  );

  const activePoiSub = useMemo(() => {
    if (!guidedSubTargets.length) return null;
    return guidedSubTargets.find((st) => st.id === poiGuide?.activeSubId) ?? guidedSubTargets[0];
  }, [guidedSubTargets, poiGuide?.activeSubId]);

  const activePoiWeapon = useMemo(() => getOrdnanceProfile(poiGuide?.weaponId), [poiGuide?.weaponId]);
  const activePoiLethalM =
    poiGuide?.customRadiusM && poiGuide.customRadiusM > 0
      ? poiGuide.customRadiusM
      : activePoiWeapon.lethalM;

  const activeSpiPos = useMemo<{ xKm: number; zKm: number; isSim: boolean } | null>(() => {
    if (!poiGuide?.active) return null;
    if (live.inMatch && live.spi) {
      return { xKm: live.spi.xKm, zKm: live.spi.zKm, isSim: false };
    }
    if (poiGuide.simSpi) {
      return { xKm: poiGuide.simSpi.xKm, zKm: poiGuide.simSpi.zKm, isSim: true };
    }
    return null;
  }, [poiGuide?.active, poiGuide?.simSpi, live.inMatch, live.spi]);

  const samCountsSummary = useMemo(() => {
    const enemySams = (bundle?.sams ?? []).filter((s) => s.team !== ui.myTeam);
    let hot = 0;
    let alive = 0;
    let dead = 0;
    let locked = 0;
    let firstLockedKey: string | null = null;
    const kSet = new Set(ui.killedIds);
    for (const s of enemySams) {
      const st = live.inMatch ? live.samStatuses?.[s.key] : undefined;
      const rot = live.samRotations?.[s.key] ?? st?.rotation;
      const isDead = kSet.has(s.key) || st?.status === 'dead';
      if (isDead) dead++;
      else if (st?.status === 'hot') hot++;
      else if (st?.status === 'alive' || st?.status === 'degraded') alive++;
      if (!isDead && rot?.locked) {
        locked++;
        if (!firstLockedKey) firstLockedKey = s.key;
      }
    }
    return { total: enemySams.length, hot, alive, dead, locked, firstLockedKey };
  }, [bundle?.sams, ui.myTeam, ui.killedIds, live.inMatch, live.samStatuses, live.samRotations]);

  const nextAliveTarget = useMemo<{ key: string; lbl: string } | null>(() => {
    if (!bundle || !guidedTarget) return null;
    const kSet = new Set(ui.killedIds);
    if (guidedTarget.kind === 'sam') {
      const s = bundle.sams?.find((x) => {
        if (x.team === ui.myTeam || x.key === guidedTarget.key) return false;
        const st = live.inMatch ? live.samStatuses?.[x.key] : undefined;
        return !kSet.has(x.key) && st?.status !== 'dead';
      });
      return s ? { key: s.key, lbl: s.lbl } : null;
    }
    if (guidedTarget.kind === 'aew') {
      const a = bundle.aews?.find((x) => {
        if (x.team === ui.myTeam || x.key === guidedTarget.key) return false;
        const st = live.inMatch ? live.aewStatuses?.[x.key] : undefined;
        return !kSet.has(x.key) && st?.status !== 'dead';
      });
      return a ? { key: a.key, lbl: a.lbl } : null;
    }
    if (guidedTarget.kind === 'base') {
      const sameKind = bundle.bases?.find(
        (b) => b.team !== ui.myTeam && b.key !== guidedTarget.key && b.kind === guidedTarget.subKind && !kSet.has(b.key),
      );
      if (sameKind) return { key: sameKind.key, lbl: sameKind.lbl };
      const anyBase = bundle.bases?.find((b) => b.team !== ui.myTeam && b.key !== guidedTarget.key && !kSet.has(b.key));
      return anyBase ? { key: anyBase.key, lbl: anyBase.lbl } : null;
    }
    return null;
  }, [bundle, guidedTarget, ui.myTeam, ui.killedIds, live.inMatch, live.samStatuses, live.aewStatuses]);

  const [size, setSize] = useState({ w: 900, h: 700 });
  const [dpr, setDpr] = useState(() => canvasDpr());
  const [assetTick, setAssetTick] = useState(0);
  const [cursorWorld, setCursorWorld] = useState<{ x: number; z: number } | null>(null);
  const [cursorElevM, setCursorElevM] = useState<number | null>(null);
  const [rulerProbe, setRulerProbe] = useState<MapProbeResponse | null>(null);
  const [hovered, setHovered] = useState<{ x: number; y: number; item: CanvasHitItem } | null>(null);
  const [legendOpen, setLegendOpen] = useState(false);
  const [ctxMenu, setCtxMenu] = useState<ContextMenuState | null>(null);
  const [tapCard, setTapCard] = useState<CanvasHitItem | null>(null);
  const phone = useIsPhone();

  useEffect(() => () => window.cancelAnimationFrame(cameraFrameRef.current), []);

  // A phone has room for one panel at a time: opening one puts the others away
  const guideActive = Boolean(poiGuide?.active);
  useEffect(() => {
    if (!phone || !guideActive) return;
    setSamBoardOpen(false);
    setDrawerOpen(false);
    setTapCard(null);
  }, [phone, guideActive, poiGuide?.siteKey]);
  useEffect(() => {
    if (!phone || !samBoardOpen) return;
    setDrawerOpen(false);
    setTapCard(null);
  }, [phone, samBoardOpen]);
  useEffect(() => {
    if (!phone || !drawerOpen) return;
    setSamBoardOpen(false);
    setTapCard(null);
  }, [phone, drawerOpen]);
  const phoneSheetOpen = phone && (guideActive || samBoardOpen || drawerOpen);

  // Smooth Follow-Ownship camera when liveFollowPlayer is ON (paused during POI Guidance)
  useEffect(() => {
    if (!live.inMatch || !ui.layers.liveFollowPlayer || poiGuide?.active) return;
    if (!Number.isFinite(live.playerXKm) || !Number.isFinite(live.playerZKm)) return;
    if (live.playerXKm === 0 && live.playerZKm === 0) return;
    setCamera(live.playerXKm, live.playerZKm, Math.max(1.5, ui.camera.zoom));
  }, [live.inMatch, live.playerXKm, live.playerZKm, ui.layers.liveFollowPlayer, poiGuide?.active]);

  // Smooth Progressive Auto-Zoom Director for Precision POI Guidance Mode
  useEffect(() => {
    if (!poiGuide?.active || !poiGuide.autoZoom || !activePoiSub) return;
    const targetCam = computeProgressivePoiCamera(
      activePoiSub.xKm,
      activePoiSub.zKm,
      activeSpiPos ? activeSpiPos.xKm : null,
      activeSpiPos ? activeSpiPos.zKm : null,
      assets.spanKm,
      size.w,
      size.h,
      activePoiLethalM,
    );

    let rafId = 0;
    const tick = () => {
      const cur = useTacStore.getState().ui.camera;
      const g = useTacStore.getState().poiGuide;
      if (!g?.active || !g.autoZoom) return;
      const [goalX, goalZ] = centerBesidePanel(targetCam.cx, targetCam.cz, targetCam.zoom, assets.spanKm);
      const dx = goalX - cur.cx;
      const dz = goalZ - cur.cz;
      const dzoom = targetCam.zoom - cur.zoom;
      const zoomRelErr = Math.abs(dzoom) / Math.max(targetCam.zoom, 1);
      if (Math.hypot(dx, dz) < 0.002 && zoomRelErr < 0.005) {
        setCameraLocal(goalX, goalZ, targetCam.zoom);
        return;
      }
      const alpha = 0.22;
      setCameraLocal(cur.cx + dx * alpha, cur.cz + dz * alpha, cur.zoom + dzoom * alpha);
      rafId = window.requestAnimationFrame(tick);
    };
    rafId = window.requestAnimationFrame(tick);
    return () => window.cancelAnimationFrame(rafId);
  }, [
    poiGuide?.active,
    poiGuide?.autoZoom,
    activePoiSub?.id,
    activePoiSub?.xKm,
    activePoiSub?.zKm,
    activeSpiPos?.xKm,
    activeSpiPos?.zKm,
    assets.spanKm,
    size.w,
    size.h,
    activePoiLethalM,
    setCameraLocal,
  ]);

  // Subtle WebAudio lock tone when POI enters the lethal blast circle
  useEffect(() => {
    if (!poiGuide?.active || !activePoiSub || !activeSpiPos) {
      wasInKillZoneRef.current = { key: '', inZone: false };
      return;
    }
    const key = `${poiGuide.siteKey}:${activePoiSub.id}`;
    const distM = Math.hypot(activeSpiPos.xKm - activePoiSub.xKm, activeSpiPos.zKm - activePoiSub.zKm) * 1000;
    const inZone = distM <= activePoiLethalM;
    const prev = wasInKillZoneRef.current;
    if (inZone && (prev.key !== key || !prev.inZone) && poiGuide.audioTone) {
      playKillSolutionTone();
    }
    wasInKillZoneRef.current = { key, inZone };
  }, [poiGuide?.active, poiGuide?.siteKey, poiGuide?.audioTone, activePoiSub, activeSpiPos, activePoiLethalM]);

  // Global Wild Weasel Alert: fire chime + emerald toast + shockwave pulse whenever a randomly rotated
  // SAM pad newly locks orientation via port 8111 (and auto-snap active Guide POI from PAD CTR to RDR 1!).
  useEffect(() => {
    // Each lock is announced once per match: after a dropout the same locks come back one by one.
    if (!live.inMatch || !live.matchSeq) return;
    if (lockMatchRef.current !== live.matchSeq) {
      lockMatchRef.current = live.matchSeq;
      prevLockedSamKeysRef.current = new Set();
    }
    const rots = live.samRotations ?? {};
    const killed = useTacStore.getState().ui.killedIds;
    const announced = prevLockedSamKeysRef.current;
    for (const [key, rot] of Object.entries(rots)) {
      if (!rot?.locked) continue;
      const isNew = !announced.has(key);
      announced.add(key);
      if (isNew && rot.source === 'auto_8111' && !killed.includes(key) && live.samStatuses?.[key]?.status !== 'dead') {
        lockedPulseMapRef.current.set(key, Date.now());
        playSamRotationLockTone();
        const siteObj = bundle?.sams?.find((s) => s.key === key);
        const lbl = rot.siteLabel || siteObj?.lbl || key;
        const gridStr = siteObj ? ` (${siteObj.g}-KP${siteObj.kp})` : '';
        addToast({
          title: `SAM LOCKED · ${lbl}${gridStr}`,
          message: `Pad orientation ${Math.round(rot.deltaDeg)}° solved from ${rot.matchedObs} spotted unit(s) (±${rot.errorM.toFixed(1)}m) — exact radar coordinates ready!`,
          level: 'success',
        });
        const curGuide = useTacStore.getState().poiGuide;
        if (curGuide?.active && curGuide.siteKey === key && curGuide.activeSubId.endsWith(':pad:0')) {
          setPoiGuideSub(`${key}:T:0`);
        }
      }
    }
  }, [live.inMatch, live.matchSeq, live.samRotations, live.samStatuses, bundle?.sams, addToast, setPoiGuideSub]);

  // Live confirmation toast when a radar on the guided SAM or AEW site is destroyed via /hudmsg
  useEffect(() => {
    if (!poiGuide?.active || !guidedTarget || !live.hudFeed?.length) return;
    const latest = live.hudFeed.find(
      (ev) =>
        ev.siteKey === guidedTarget.key &&
        ((ev.kind === 'sam_destroyed' && ev.component === 'radar') || ev.kind === 'aew_destroyed'),
    );
    if (latest && latest.id > lastHudKillToastIdRef.current) {
      lastHudKillToastIdRef.current = latest.id;
      addToast({
        title:
          latest.kind === 'aew_destroyed'
            ? `AEW DESTROYED · ${guidedTarget.lbl}`
            : translate('RADAR DESTROYED · {site}', { site: guidedTarget.lbl }),
        message: latest.msg,
        level: 'success',
      });
    }
  }, [poiGuide?.active, guidedTarget, live.hudFeed, addToast]);

  // Update 3-second fading breadcrumb trails for enemy aircraft on live updates
  useEffect(() => {
    if (!live.inMatch) {
      enemyTrailsRef.current = [];
      lastLiveSigRef.current = '';
      return;
    }
    if (live.matchSignature && live.matchSignature !== lastLiveSigRef.current) {
      enemyTrailsRef.current = [];
      lastLiveSigRef.current = live.matchSignature;
    }
    const now = Date.now();
    const prev = enemyTrailsRef.current.filter((t) => now - t.seenAt < 6000);
    const used = new Set<number>();
    const next: { x: number; z: number; pts: [number, number][]; seenAt: number }[] = [];
    for (const obj of live.objects ?? []) {
      const { cat, side } = classifyLiveObj(obj);
      if (side !== 'enemy' || !isAirCategory(cat)) continue;
      const ox = typeof obj.xKm === 'number' ? obj.xKm : live.mapMinKm + obj.x * (live.mapSpanKm || 131.072);
      const oz = typeof obj.zKm === 'number' ? obj.zKm : (live.mapMaxKm || 65.536) - obj.y * (live.mapSpanKm || 131.072);
      let bestIdx = -1;
      let bestD = 2.2;
      for (let i = 0; i < prev.length; i++) {
        if (used.has(i)) continue;
        const d = Math.hypot(prev[i].x - ox, prev[i].z - oz);
        if (d < bestD) {
          bestD = d;
          bestIdx = i;
        }
      }
      if (bestIdx >= 0) {
        used.add(bestIdx);
        const pts = [...prev[bestIdx].pts];
        const lastPt = pts[pts.length - 1];
        if (!lastPt || Math.hypot(lastPt[0] - ox, lastPt[1] - oz) > 0.08) {
          pts.push([ox, oz]);
          if (pts.length > 14) pts.shift();
        }
        next.push({ x: ox, z: oz, pts, seenAt: now });
      } else {
        next.push({ x: ox, z: oz, pts: [[ox, oz]], seenAt: now });
      }
    }
    enemyTrailsRef.current = next;
  }, [live.updatedAt, live.inMatch, live.matchSignature]);

  // Bulletproof ResizeObserver + DPR sync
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
        const cr = entry.contentRect;
        const nw = Math.round(cr.width);
        const nh = Math.round(cr.height);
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
  }, []);

  // Keyboard shortcuts (ignored when focused inside inputs/selects/textareas)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName?.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const k = e.key.toLowerCase();
      if (k === 'escape') {
        if (useTacStore.getState().poiGuide?.active) {
          stopPoiGuide();
          return;
        }
        setCtxMenu(null);
        setLegendOpen(false);
        setRulerMode(false);
        setRulerCoords(null);
        setRulerProbe(null);
      } else if (k === ' ' && useTacStore.getState().poiGuide?.active) {
        e.preventDefault();
        if (guidedSubTargets.length <= 1 && guidedTarget) {
          if (!useTacStore.getState().ui.killedIds.includes(guidedTarget.key)) toggleKilled(guidedTarget.key);
          if (nextAliveTarget) startPoiGuide(nextAliveTarget.key);
          else stopPoiGuide();
        } else if (guidedSubTargets.length > 0) {
          completeAndAdvancePoiSub(guidedSubTargets.map((st) => st.id));
        }
      } else if (k === 'r') {
        const next = !useTacStore.getState().rulerMode;
        setRulerMode(next);
        if (!next) {
          setRulerCoords(null);
          setRulerProbe(null);
        }
      } else if (k === 'l') {
        toggleLayer('los');
      } else if (k === 's') {
        toggleLayer('rings');
      } else if (k === 't') {
        toggleLayer('topo');
      } else if (k === 'g') {
        toggleLayer('grid');
      } else if (k === 'f') {
        toggleLayer('liveFollowPlayer');
      } else if (k === '0') {
        setCamera(0, 0, 1.05);
      } else if (k === '+' || k === '=') {
        const c = useTacStore.getState().ui.camera;
        setCamera(c.cx, c.cz, Math.min(320, c.zoom * 1.35));
      } else if (k === '-') {
        const c = useTacStore.getState().ui.camera;
        setCamera(c.cx, c.cz, Math.max(1, c.zoom / 1.35));
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [setCamera, setRulerCoords, setRulerMode, toggleLayer, stopPoiGuide, completeAndAdvancePoiSub, guidedSubTargets, guidedTarget, nextAliveTarget, startPoiGuide, toggleKilled]);

  // Load vector roads JSON once per URL
  useEffect(() => {
    if (!ui.layers.roads || !assets.roadsUrl) return;
    if (roadCache.has(assets.roadsUrl)) return;
    fetch(assets.roadsUrl)
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (Array.isArray(data)) {
          roadCache.set(assets.roadsUrl, data as RoadEntry[]);
          setAssetTick((t) => t + 1);
        }
      })
      .catch(() => {});
  }, [ui.layers.roads, assets.roadsUrl]);

  // Physics probe for active Ruler segment
  useEffect(() => {
    if (!rulerCoords) {
      setRulerProbe(null);
      return;
    }
    const dist = Math.hypot(rulerCoords.x1 - rulerCoords.x0, rulerCoords.z1 - rulerCoords.z0);
    if (dist < 0.25) return;
    if (rulerProbeTimerRef.current !== null) window.clearTimeout(rulerProbeTimerRef.current);
    rulerProbeTimerRef.current = window.setTimeout(() => {
      void probeMapPhysics({
        mapId: ui.mapId,
        mirror: ui.mirror,
        myTeam: ui.myTeam,
        altM: ui.layers.losAltM || 1500,
        endAltM: 5,
        x: rulerCoords.x0,
        z: rulerCoords.z0,
        x1: rulerCoords.x1,
        z1: rulerCoords.z1,
        hasEnd: true,
        killedIds: ui.killedIds,
      }).then((res) => {
        if (res) setRulerProbe(res);
      });
    }, 120);
    return () => {
      if (rulerProbeTimerRef.current !== null) window.clearTimeout(rulerProbeTimerRef.current);
    };
  }, [rulerCoords, ui.mapId, ui.mirror, ui.myTeam, ui.layers.losAltM, ui.killedIds, probeMapPhysics]);

  // Build offscreen LOS raster canvas whenever losGrid changes
  const losCanvas = useMemo(() => {
    if (!ui.layers.los || !losGrid || !losGrid.gridSize) return null;
    const bytes = decodeLosCells(losGrid.cells);
    if (bytes.length < losGrid.gridSize * losGrid.gridSize) return null;

    const n = losGrid.gridSize;
    const c = document.createElement('canvas');
    c.width = n;
    c.height = n;
    const octx = c.getContext('2d');
    if (!octx) return null;
    const imgData = octx.createImageData(n, n);
    const d = imgData.data;

    for (let i = 0; i < n * n; i++) {
      const val = bytes[i];
      const p = i * 4;
      if (val === 0) {
        d[p + 3] = 0;
      } else if (val === 1) {
        d[p] = 249; d[p + 1] = 115; d[p + 2] = 22; d[p + 3] = 88;
      } else if (val === 2) {
        d[p] = 239; d[p + 1] = 68; d[p + 2] = 68; d[p + 3] = 122;
      } else if (val === 3) {
        d[p] = 56; d[p + 1] = 189; d[p + 2] = 248; d[p + 3] = 112;
      } else {
        d[p] = 217; d[p + 1] = 70; d[p + 2] = 239; d[p + 3] = 142;
      }
    }
    octx.putImageData(imgData, 0, 0);
    return c;
  }, [ui.layers.los, losGrid]);

  // Main Canvas Render Effect
  useEffect(() => {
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
    const isTacview = ui.theme === 'tacview';
    const iconScale = computeZoomIconScale(ui.camera.zoom);
    const vp: MapViewport = {
      minKm: assets.minKm,
      spanKm: assets.spanKm,
      w: cssW,
      h: cssH,
      cam: ui.camera,
    };

    const hits: CanvasHitItem[] = [];
    const placedLabels: LabelBox[] = [];
    const killedSet = new Set(ui.killedIds);
    const activeFocusKey = hoveredTargetKey || hovered?.item?.targetKey || ui.selectedTargetKey;
    const pillBg = isLight ? 'rgba(255,255,255,0.92)' : 'rgba(4,10,20,0.84)';

    ctx.save();
    ctx.scale(curDpr, curDpr);

    // Background
    ctx.fillStyle = isLight ? '#dbe4ee' : isTacview ? '#03070e' : '#070b12';
    ctx.fillRect(0, 0, cssW, cssH);

    const maxKm = assets.minKm + assets.spanKm;
    const [mapX0, mapY0] = worldToScreen(assets.minKm, maxKm, vp);
    const [mapX1, mapY1] = worldToScreen(maxKm, assets.minKm, vp);
    const mapW = mapX1 - mapX0;
    const mapH = mapY1 - mapY0;

    // 1. Native 4K Map Image
    if (ui.layers.wtImg) {
      const img = loadCachedImage(assets.imageUrl, () => setAssetTick((t) => t + 1));
      if (img) {
        ctx.drawImage(img, mapX0, mapY0, mapW, mapH);
      } else {
        ctx.fillStyle = isLight ? '#cbd5e1' : '#0d1524';
        ctx.fillRect(mapX0, mapY0, mapW, mapH);
      }
    }

    // 2. 4K Shaded Topo Contours
    if (ui.layers.topo && ui.layers.topoAlpha > 0.01) {
      const topoImg = loadCachedImage(assets.topoUrl, () => setAssetTick((t) => t + 1));
      if (topoImg) {
        ctx.save();
        ctx.globalAlpha = Math.max(0, Math.min(1, ui.layers.topoAlpha));
        ctx.drawImage(topoImg, mapX0, mapY0, mapW, mapH);
        ctx.restore();
      }
    }

    // 3. Vector Roads
    if (ui.layers.roads) {
      const roads = roadCache.get(assets.roadsUrl);
      if (roads && roads.length > 0) {
        ctx.save();
        ctx.strokeStyle = isLight ? 'rgba(71, 85, 105, 0.50)' : 'rgba(226, 232, 240, 0.22)';
        ctx.lineWidth = Math.max(0.7, Math.min(2.2, ui.camera.zoom * 0.26));
        ctx.beginPath();
        for (const road of roads) {
          const pts = road.points;
          if (!pts || pts.length < 2) continue;
          const step = ui.camera.zoom > 4 ? 1 : 3;
          for (let i = 0; i < pts.length; i += step) {
            const [sx, sy] = worldToScreen(pts[i][0] / 1000, pts[i][2] / 1000, vp);
            if (i === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
          }
          const last = pts[pts.length - 1];
          const [lx, ly] = worldToScreen(last[0] / 1000, last[2] / 1000, vp);
          ctx.lineTo(lx, ly);
        }
        ctx.stroke();
        ctx.restore();
      }
    }

    // 4. Backend Terrain-Masked Threat LOS Raster
    if (ui.layers.los && losCanvas) {
      ctx.save();
      ctx.imageSmoothingEnabled = false;
      ctx.drawImage(losCanvas, mapX0, mapY0, mapW, mapH);
      ctx.restore();
    }

    // 5. 8x8 Grid + 3x3 Keypad Highlight
    if (ui.layers.grid) {
      drawGridAndKeypads(ctx, assets.minKm, assets.spanKm, vp, isLight, ui.camera.zoom);
    }

    // Highlight selected cell with 3x3 keypad
    const findSel = () => {
      if (!bundle || !ui.selectedTargetKey) return null;
      const rawAf = ui.selectedTargetKey.startsWith('af:') ? ui.selectedTargetKey.slice(3) : ui.selectedTargetKey;
      return (
        bundle.sams?.find((s) => s.key === ui.selectedTargetKey) ??
        bundle.bases?.find((b) => b.key === ui.selectedTargetKey) ??
        bundle.aews?.find((a) => a.key === ui.selectedTargetKey) ??
        bundle.airfields?.find((af) => af.id === rawAf) ??
        bundle.ships?.find((sh) => sh.key === ui.selectedTargetKey) ??
        null
      );
    };
    const selEntity = findSel();
    if (selEntity) {
      const cellKm = assets.spanKm / 8;
      const row = selEntity.g.charCodeAt(0) - 65;
      const col = parseInt(selEntity.g.slice(1), 10) - 1;
      if (row >= 0 && row <= 7 && col >= 0 && col <= 7) {
        const gx0 = assets.minKm + col * cellKm;
        const gz0 = maxKm - row * cellKm;
        const [x0, y0] = worldToScreen(gx0, gz0, vp);
        const [x1, y1] = worldToScreen(gx0 + cellKm, gz0 - cellKm, vp);
        const cw = x1 - x0;
        const ch = y1 - y0;
        ctx.save();
        ctx.fillStyle = 'rgba(250, 204, 21, 0.08)';
        ctx.fillRect(x0, y0, cw, ch);
        ctx.strokeStyle = 'rgba(250, 204, 21, 0.85)';
        ctx.lineWidth = 1.6;
        ctx.strokeRect(x0, y0, cw, ch);
        ctx.setLineDash([3, 3]);
        ctx.lineWidth = 0.9;
        ctx.strokeStyle = 'rgba(250, 204, 21, 0.35)';
        for (let k = 1; k <= 2; k++) {
          ctx.beginPath(); ctx.moveTo(x0 + (cw * k) / 3, y0); ctx.lineTo(x0 + (cw * k) / 3, y1); ctx.stroke();
          ctx.beginPath(); ctx.moveTo(x0, y0 + (ch * k) / 3); ctx.lineTo(x1, y0 + (ch * k) / 3); ctx.stroke();
        }
        ctx.setLineDash([]);
        if (cw > 66) {
          ctx.font = '700 10px monospace';
          for (let ky = 0; ky < 3; ky++) {
            for (let kx = 0; kx < 3; kx++) {
              const kp = (2 - ky) * 3 + kx + 1;
              if (kp === selEntity.kp) {
                ctx.fillStyle = 'rgba(250, 204, 21, 0.18)';
                ctx.fillRect(x0 + (cw * kx) / 3, y0 + (ch * ky) / 3, cw / 3, ch / 3);
              }
              ctx.fillStyle = kp === selEntity.kp ? '#fef08a' : 'rgba(254,240,138,0.5)';
              ctx.fillText(String(kp), x0 + (cw * kx) / 3 + 4, y0 + (ch * ky) / 3 + 12);
            }
          }
        }
        ctx.restore();
      }
    }

    // Queue labels by priority and render with collision avoidance after all symbols are drawn
    interface PendingLabel {
      priority: number;
      ax: number;
      ay: number;
      text: string;
      color: string;
      border?: string;
      force?: boolean;
    }
    const labelQueue: PendingLabel[] = [];

    if (bundle) {
      // 6. Convoy Lanes
      if (ui.layers.convoys && bundle.convoys) {
        for (const lane of bundle.convoys) {
          const isEnemy = lane.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          if (!lane.pts || lane.pts.length < 2) continue;
          ctx.save();
          ctx.strokeStyle = isEnemy ? 'rgba(251, 146, 60, 0.45)' : 'rgba(56, 189, 248, 0.4)';
          ctx.lineWidth = 1.6;
          ctx.setLineDash([4, 4]);
          ctx.beginPath();
          lane.pts.forEach(([x, z], i) => {
            const [sx, sy] = worldToScreen(x, z, vp);
            if (i === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
          });
          ctx.stroke();
          ctx.restore();
        }
      }

      // 7. Smart Decluttered SAM Threat Rings (faint LR at low zoom, sharp on hover/select)
      if (ui.layers.rings && bundle.sams) {
        for (const s of bundle.sams) {
          const isEnemy = s.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          if (killedSet.has(s.key)) continue;
          const [sx, sy] = worldToScreen(s.x, s.z, vp);
          const isFocus = activeFocusKey === s.key;
          const rShorad = kmToPx(12, vp);
          const nomKm = s.rangeKm > 0 ? s.rangeKm : s.isLong ? 35 : 18;
          const rNom = kmToPx(nomKm, vp);

          ctx.save();
          if (isEnemy) {
            ctx.strokeStyle = isFocus ? 'rgba(232, 121, 249, 0.95)' : 'rgba(239, 68, 68, 0.34)';
            ctx.fillStyle = isFocus ? 'rgba(232, 121, 249, 0.14)' : 'rgba(239, 68, 68, 0.03)';
          } else {
            ctx.strokeStyle = isFocus ? 'rgba(56, 189, 248, 0.9)' : 'rgba(56, 189, 248, 0.25)';
            ctx.fillStyle = 'rgba(56, 189, 248, 0.03)';
          }
          ctx.lineWidth = isFocus ? 2.2 : 1.05;
          ctx.setLineDash([4, 4]);
          ctx.beginPath();
          ctx.arc(sx, sy, rShorad, 0, Math.PI * 2);
          ctx.fill();
          ctx.stroke();

          if (rNom > rShorad + 5) {
            const lrAlpha = isFocus ? 0.85 : ui.camera.zoom >= 2.2 ? 0.24 : 0.11;
            ctx.strokeStyle = isEnemy ? `rgba(249, 115, 22, ${lrAlpha})` : `rgba(56, 189, 248, ${lrAlpha})`;
            ctx.lineWidth = isFocus ? 1.9 : 0.9;
            ctx.setLineDash([7, 6]);
            ctx.beginPath();
            ctx.arc(sx, sy, rNom, 0, Math.PI * 2);
            ctx.stroke();
          }

          if (isFocus && rShorad > 16) {
            ctx.setLineDash([]);
            ctx.font = '700 9px monospace';
            ctx.fillStyle = isEnemy ? '#f5d0fe' : '#bae6fd';
            ctx.fillText('12 km SHORAD', sx - 32, sy - rShorad - 4);
            if (rNom > rShorad + 18) {
              ctx.fillStyle = isEnemy ? '#fdba74' : '#7dd3fc';
              ctx.fillText(`${Math.round(nomKm)} km LR-SAM`, sx - 34, sy - rNom - 4);
            }
          }
          ctx.restore();
        }
      }

      // 8. Ships & Patrol Routes
      if (ui.layers.ships && bundle.ships) {
        for (const sh of bundle.ships) {
          const isEnemy = sh.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          const dead = killedSet.has(sh.key);
          const isFocus = activeFocusKey === sh.key;
          const dupCarrier =
            sh.role === 'Carrier' &&
            (bundle.airfields ?? []).some((af) => af.car && Math.hypot(af.x - sh.x, af.z - sh.z) < 1.2);
          const [sx, sy] = worldToScreen(sh.x, sh.z, vp);

          if (sh.route && sh.route.length >= 2 && !dead) {
            ctx.save();
            ctx.strokeStyle = isEnemy ? 'rgba(244, 63, 94, 0.30)' : 'rgba(56, 189, 248, 0.28)';
            ctx.lineWidth = isFocus ? 2 : 1.1;
            ctx.setLineDash([3, 4]);
            ctx.beginPath();
            sh.route.forEach(([rx, rz], idx) => {
              const [px, py] = worldToScreen(rx, rz, vp);
              if (idx === 0) ctx.moveTo(px, py);
              else ctx.lineTo(px, py);
            });
            ctx.stroke();
            ctx.restore();
          }

          if (ui.layers.rings && !dead && sh.rangeKm > 0) {
            const sr = kmToPx(sh.rangeKm, vp);
            ctx.save();
            ctx.strokeStyle = isFocus
              ? isEnemy ? 'rgba(251, 113, 133, 0.9)' : 'rgba(56, 189, 248, 0.9)'
              : isEnemy ? 'rgba(244, 63, 94, 0.16)' : 'rgba(56, 189, 248, 0.14)';
            ctx.lineWidth = isFocus ? 2 : 0.9;
            ctx.setLineDash([6, 5]);
            ctx.beginPath();
            ctx.arc(sx, sy, sr, 0, Math.PI * 2);
            ctx.stroke();
            if (isFocus && sr > 18) {
              ctx.setLineDash([]);
              ctx.font = '700 9px monospace';
              ctx.fillStyle = isEnemy ? '#fecdd3' : '#bae6fd';
              ctx.fillText(`${Math.round(sh.rangeKm)} km AA`, sx - 24, sy - sr - 4);
            }
            ctx.restore();
          }

          if (!dupCarrier || isFocus) {
            drawShipSymbol(ctx, sx, sy, iconScale, {
              role: sh.role,
              isEnemy,
              isFocus,
              dead,
            });
          }

          if (isFocus || (!dupCarrier && ui.camera.zoom >= 2.8)) {
            labelQueue.push({
              priority: isFocus ? 98 : 42,
              ax: sx, ay: sy,
              text: sh.name,
              color: isLight ? '#0f172a' : isEnemy ? '#fda4af' : '#7dd3fc',
              border: isFocus ? '#facc15' : isEnemy ? '#fb7185' : '#38bdf8',
              force: isFocus,
            });
          }

          hits.push({
            x: sx, y: sy, r: Math.max(10, Math.round(11 * iconScale)),
            title: `${sh.name} (${sh.role})${dead ? ' ' + translate('[DESTROYED]') : ''}`,
            subtitle: `${sh.cls} · ${sh.g}-KP${sh.kp}`,
            body: translate('AA Range: {range} km · Click to inspect', { range: sh.rangeKm.toFixed(0) }),
            targetKey: sh.key,
            worldX: sh.x, worldZ: sh.z,
          });
        }
      }

      // 9. Bases / Depots / Strongpoints / Coastal ASM Batteries
      if (ui.layers.bases && bundle.bases) {
        for (const b of bundle.bases) {
          const isEnemy = b.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          const [bx, by] = worldToScreen(b.x, b.z, vp);
          const isFocus = activeFocusKey === b.key;
          const dead = killedSet.has(b.key);
          const isCoastal = b.kind === 'Coastal ASM';
          drawBaseSymbol(ctx, bx, by, iconScale, {
            kind: b.kind,
            isEnemy,
            isFocus,
            dead,
          });

          if (isFocus || (isCoastal ? ui.camera.zoom >= 2.1 : ui.camera.zoom >= 3.2)) {
            labelQueue.push({
              priority: isFocus ? 96 : isCoastal ? 44 : 32,
              ax: bx, ay: by,
              text: b.lbl,
              color: isLight ? '#0f172a' : isCoastal ? (isEnemy ? '#fda4af' : '#5eead4') : '#fed7aa',
              border: isFocus ? '#facc15' : isCoastal ? (isEnemy ? '#f43f5e' : '#2dd4bf') : '#fb923c',
              force: isFocus,
            });
          }

          hits.push({
            x: bx, y: by, r: Math.max(9, Math.round((isCoastal ? 11 : 9.5) * iconScale)),
            title: `${b.lbl}${isCoastal ? '' : ` (${categoryLabel(b.kind)})`}${dead ? ' ' + translate('[DESTROYED]') : ''}`,
            subtitle: `${b.g}-KP${b.kp} (${keypadLabel(b.kp)})`,
            body: `${translate('AA Defenses: {aa}', { aa: b.aa })} · ${translate('Guide POI')}${b.subs?.length ? ` (${b.subs.length} SPAA)` : ''}`,
            targetKey: b.key,
            worldX: b.x, worldZ: b.z,
          });

          // 24x Pad Blueprint: render exact stationary base SPAA escorts when zoomed in (not active POI site)
          const isGuidedBase = Boolean(poiGuide?.active && poiGuide.siteKey === b.key);
          if (ui.camera.zoom >= 14 && !isGuidedBase && !dead && b.subs && b.subs.length > 0) {
            for (const sub of b.subs) {
              const [ux, uy] = worldToScreen(b.x + sub.dxM / 1000, b.z + sub.dzM / 1000, vp);
              const isHighThreat = (sub.rangeKm ?? 0) >= 20;
              ctx.save();
              ctx.fillStyle = isHighThreat ? '#fb923c' : '#e879f9';
              ctx.strokeStyle = '#ffffff';
              ctx.lineWidth = 1.3;
              ctx.beginPath();
              ctx.moveTo(ux, uy - 6); ctx.lineTo(ux + 6, uy); ctx.lineTo(ux, uy + 6); ctx.lineTo(ux - 6, uy);
              ctx.closePath();
              ctx.fill(); ctx.stroke();
              ctx.font = '700 9.5px monospace';
              ctx.fillStyle = isHighThreat ? '#fed7aa' : '#f5d0fe';
              ctx.fillText(abbreviateSpAA(sub.name), ux + 8, uy + 3);
              ctx.restore();
            }
          }
        }
      }

      // 10. AEW Radars
      if (ui.layers.aew && bundle.aews) {
        for (const r of bundle.aews) {
          const isEnemy = r.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          const [rx, ry] = worldToScreen(r.x, r.z, vp);
          const isFocus = activeFocusKey === r.key;
          const aewSt = ui.layers.live8111 && live.inMatch && isEnemy ? live.aewStatuses?.[r.key] : undefined;
          const dead = killedSet.has(r.key) || aewSt?.status === 'dead';
          drawAewRadarSymbol(ctx, rx, ry, iconScale, {
            isEnemy,
            isFocus,
            dead,
          });

          if (isFocus || ui.camera.zoom >= 1.9) {
            labelQueue.push({
              priority: isFocus ? 97 : 54,
              ax: rx, ay: ry,
              text: r.lbl,
              color: isLight ? '#0f172a' : '#e9d5ff',
              border: isFocus ? '#facc15' : '#c084fc',
              force: isFocus,
            });
          }

          hits.push({
            x: rx, y: ry, r: Math.max(10, Math.round(11 * iconScale)),
            title: `${r.lbl} (${r.cls})${dead ? ' ' + translate('[DESTROYED]') : ''}`,
            subtitle: translate('{grid}-KP{kp} · Early Warning Radar', { grid: r.g, kp: r.kp }),
            body: translate('150–200 km detection · Click to inspect'),
            targetKey: r.key,
            worldX: r.x, worldZ: r.z,
          });
        }
      }

      // 11. SAM Sites + Live Liveness Badges + Deep Pad & Precision POI Blueprint
      if (ui.layers.sams && bundle.sams) {
        const showBlueprint = ui.camera.zoom >= 14;
        const doneSubSet = new Set(poiGuide?.completedSubIds ?? []);
        for (const s of bundle.sams as SamSite[]) {
          const isEnemy = s.team !== ui.myTeam;
          if (!isEnemy && !ui.layers.friendly) continue;
          const [sx, sy] = worldToScreen(s.x, s.z, vp);
          const isFocus = activeFocusKey === s.key;
          const isGuidedSite = Boolean(poiGuide?.active && poiGuide.siteKey === s.key);
          const samSt = ui.layers.live8111 && live.inMatch && isEnemy ? live.samStatuses?.[s.key] : undefined;
          const samRot = isEnemy ? (live.samRotations?.[s.key] ?? samSt?.rotation) : undefined;
          const isRandomUnlocked = Boolean(s.randRot) && !samRot?.locked;
          const isRotLocked = Boolean(s.randRot && samRot?.locked);
          const dead = killedSet.has(s.key) || samSt?.status === 'dead';
          const hotSam = ui.layers.live8111 && live.inMatch && isEnemy && !dead ? live.hotSams?.[s.key] : undefined;
          const effStatus = dead ? 'dead' : hotSam || samSt?.status === 'hot' ? 'hot' : samSt?.status || 'unknown';

          ctx.save();
          ctx.globalAlpha = dead && !isGuidedSite ? 0.44 : 1;

          // Unmistakable Wild Weasel Rotation-Lock Indicator on Overview Map (zoomed out)
          if (isRotLocked && !dead && !showBlueprint && !isGuidedSite) {
            const nowMs = Date.now();
            const pulseStart = lockedPulseMapRef.current.get(s.key) ?? samRot?.lockedAtMs ?? 0;
            const pulseAge = pulseStart > 0 ? nowMs - pulseStart : 99999;
            const rBase = Math.max(12, 13 * iconScale);

            // Fresh-lock expanding shockwave (6s after locking)
            if (pulseAge >= 0 && pulseAge < 6000) {
              const pPhase = (pulseAge % 1200) / 1200;
              ctx.save();
              ctx.strokeStyle = '#34d399';
              ctx.globalAlpha = Math.max(0.12, 0.92 - pPhase * 0.8);
              ctx.lineWidth = 2.4;
              ctx.beginPath();
              ctx.arc(sx, sy, rBase + pPhase * 24, 0, Math.PI * 2);
              ctx.stroke();
              ctx.restore();
            }

            // Crisp emerald target-lock corner brackets [ ⌖ ] + halo so locked SAMs pop across the whole map!
            ctx.save();
            ctx.strokeStyle = samRot?.source === 'auto_8111' ? '#34d399' : '#38bdf8';
            ctx.lineWidth = 2.1;
            const bR = rBase + 2;
            const cLen = Math.max(5, Math.round(bR * 0.45));
            ctx.beginPath();
            // Top-left bracket
            ctx.moveTo(sx - bR, sy - bR + cLen); ctx.lineTo(sx - bR, sy - bR); ctx.lineTo(sx - bR + cLen, sy - bR);
            // Top-right bracket
            ctx.moveTo(sx + bR - cLen, sy - bR); ctx.lineTo(sx + bR, sy - bR); ctx.lineTo(sx + bR, sy - bR + cLen);
            // Bottom-right bracket
            ctx.moveTo(sx + bR, sy + bR - cLen); ctx.lineTo(sx + bR, sy + bR); ctx.lineTo(sx + bR - cLen, sy + bR);
            // Bottom-left bracket
            ctx.moveTo(sx - bR + cLen, sy + bR); ctx.lineTo(sx - bR, sy + bR); ctx.lineTo(sx - bR, sy + bR - cLen);
            ctx.stroke();
            ctx.restore();
          }

          if ((effStatus === 'hot') && (hotSam || samSt)) {
            const pPhase = (Date.now() % 1800) / 1800;
            const hr = (showBlueprint || isGuidedSite ? 28 : 13) + pPhase * (showBlueprint || isGuidedSite ? 12 : 11);
            ctx.save();
            ctx.strokeStyle = '#ef4444';
            ctx.globalAlpha = Math.max(0.18, 0.85 - pPhase * 0.65);
            ctx.lineWidth = showBlueprint || isGuidedSite ? 1.8 : 2.2;
            ctx.beginPath();
            ctx.arc(sx, sy, hr, 0, Math.PI * 2);
            ctx.stroke();
            ctx.restore();
          } else if (effStatus === 'alive' && !showBlueprint && !isGuidedSite) {
            ctx.save();
            ctx.strokeStyle = '#10b981';
            ctx.lineWidth = 1.8;
            ctx.beginPath();
            ctx.arc(sx, sy, Math.max(10, 11 * iconScale), 0, Math.PI * 2);
            ctx.stroke();
            ctx.restore();
          } else if (effStatus === 'degraded' && !showBlueprint && !isGuidedSite) {
            ctx.save();
            ctx.strokeStyle = '#f59e0b';
            ctx.lineWidth = 1.8;
            ctx.setLineDash([4, 3]);
            ctx.beginPath();
            ctx.arc(sx, sy, Math.max(10, 11 * iconScale), 0, Math.PI * 2);
            ctx.stroke();
            ctx.setLineDash([]);
            ctx.restore();
          }

          if (isGuidedSite) {
            // Precision POI Guidance Blueprint: metric rings + rotation-aware sub-unit callouts
            const siteSubs = buildPoiSubTargets(s, samRot);
            const activeSub = siteSubs.find((st) => st.id === poiGuide?.activeSubId) ?? siteSubs[0];
            const [padCx, padCy] = worldToScreen(s.x, s.z, vp);

            // When SAM pad has random rotation (2.63.0.54+) and is UNLOCKED, render exact Radar Probability Orbit Rings
            if (isRandomUnlocked) {
              const orbit = getSamOrbitGeometry(s);
              const rMinPx = kmToPx(orbit.radarMinM / 1000, vp);
              const rMaxPx = kmToPx(orbit.radarMaxM / 1000, vp);
              const lMaxPx = kmToPx(orbit.launcherMaxM / 1000, vp);

              // Shaded Radar Probability Annulus (55m - 95m)
              if (rMaxPx >= 8 && rMaxPx <= Math.max(cssW, cssH) * 1.5) {
                ctx.save();
                ctx.fillStyle = 'rgba(245, 158, 11, 0.10)';
                ctx.beginPath();
                ctx.arc(padCx, padCy, rMaxPx, 0, Math.PI * 2);
                if (rMinPx > 2) {
                  ctx.arc(padCx, padCy, rMinPx, 0, Math.PI * 2, true);
                }
                ctx.fill();

                // Individual exact radar orbit rings (55m S1, 68m T2, 80m S2, 95m T1)
                for (let ri = 0; ri < orbit.radarRings.length; ri++) {
                  const rr = orbit.radarRings[ri];
                  const rPx = kmToPx(rr.rM / 1000, vp);
                  if (rPx < 6) continue;
                  ctx.strokeStyle = rr.role === 'T' ? 'rgba(250, 204, 21, 0.72)' : 'rgba(56, 189, 248, 0.65)';
                  ctx.lineWidth = rr.role === 'T' ? 1.5 : 1.25;
                  ctx.setLineDash([5, 4]);
                  ctx.beginPath();
                  ctx.arc(padCx, padCy, rPx, 0, Math.PI * 2);
                  ctx.stroke();
                  if (rPx >= 24) {
                    ctx.setLineDash([]);
                    ctx.font = '700 9px monospace';
                    ctx.fillStyle = rr.role === 'T' ? '#fef08a' : '#bae6fd';
                    const lblAng = -Math.PI / 2 + ri * 0.45;
                    ctx.fillText(rr.label, padCx + Math.cos(lblAng) * rPx + 4, padCy + Math.sin(lblAng) * rPx - 2);
                  }
                }
                // Outer TEL launcher perimeter (130-160m)
                if (lMaxPx >= 12) {
                  ctx.strokeStyle = 'rgba(239, 68, 68, 0.36)';
                  ctx.lineWidth = 1.1;
                  ctx.setLineDash([3, 6]);
                  ctx.beginPath();
                  ctx.arc(padCx, padCy, lMaxPx, 0, Math.PI * 2);
                  ctx.stroke();
                  if (lMaxPx >= 40) {
                    ctx.setLineDash([]);
                    ctx.font = '700 9px monospace';
                    ctx.fillStyle = 'rgba(252, 165, 165, 0.75)';
                    ctx.fillText(`TEL ${Math.round(orbit.launcherMinM)}–${Math.round(orbit.launcherMaxM)}m`, padCx + 6, padCy + lMaxPx - 4);
                  }
                }
                ctx.restore();
              }
            } else if (isRotLocked && samRot) {
              // Subtle emerald lock perimeter ring around locked pad
              const lockPx = kmToPx(0.168, vp);
              if (lockPx >= 12 && lockPx <= Math.max(cssW, cssH) * 1.5) {
                ctx.save();
                ctx.strokeStyle = samRot.source === 'auto_8111' ? 'rgba(52, 211, 153, 0.55)' : 'rgba(56, 189, 248, 0.55)';
                ctx.lineWidth = 1.4;
                ctx.setLineDash([7, 4]);
                ctx.beginPath();
                ctx.arc(padCx, padCy, lockPx, 0, Math.PI * 2);
                ctx.stroke();
                ctx.setLineDash([]);
                ctx.font = '700 10px monospace';
                ctx.fillStyle = samRot.source === 'auto_8111' ? '#6ee7b7' : '#bae6fd';
                ctx.fillText(
                  `${samRot.source === 'auto_8111' ? 'LOCKED' : 'MANUAL'} ${Math.round(samRot.deltaDeg)}°`,
                  padCx - 38,
                  padCy - lockPx - 6,
                );
                ctx.restore();
              }
            }

            if (activeSub) {
              const [atx, aty] = worldToScreen(activeSub.xKm, activeSub.zKm, vp);
              // Subtle 50m and 100m concentric metric rings around active target radar
              for (const ringM of [50, 100]) {
                const rPx = kmToPx(ringM / 1000, vp);
                if (rPx >= 14 && rPx <= Math.max(cssW, cssH) * 1.4) {
                  ctx.save();
                  ctx.strokeStyle = 'rgba(148, 163, 184, 0.28)';
                  ctx.lineWidth = 1;
                  ctx.setLineDash([3, 4]);
                  ctx.beginPath(); ctx.arc(atx, aty, rPx, 0, Math.PI * 2); ctx.stroke();
                  ctx.setLineDash([]);
                  ctx.font = '700 9px monospace';
                  ctx.fillStyle = 'rgba(203, 213, 225, 0.65)';
                  ctx.fillText(`${ringM}m`, atx + 4, aty - rPx + 10);
                  ctx.restore();
                }
              }

              // Bold lethal kill-zone ring around active target radar
              const lethalPx = Math.max(8, kmToPx(activePoiLethalM / 1000, vp));
              const inZone = activeSpiPos
                ? Math.hypot(activeSpiPos.xKm - activeSub.xKm, activeSpiPos.zKm - activeSub.zKm) * 1000 <= activePoiLethalM
                : false;
              ctx.save();
              ctx.fillStyle = inZone ? 'rgba(52, 211, 153, 0.14)' : 'rgba(250, 204, 21, 0.08)';
              ctx.strokeStyle = inZone ? '#34d399' : '#facc15';
              ctx.lineWidth = 2;
              ctx.beginPath(); ctx.arc(atx, aty, lethalPx, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
              ctx.restore();
            }

            // Collect sub-unit labels and draw with radial leader lines + collision avoidance so ZERO labels overlap!
            interface SubLbl {
              ux: number;
              uy: number;
              bx: number;
              by: number;
              tw: number;
              th: number;
              txt: string;
              stroke: string;
              fill: string;
              priority: number;
            }
            const subLabels: SubLbl[] = [];

            for (const sub of siteSubs) {
              const [ux, uy] = worldToScreen(sub.xKm, sub.zKm, vp);
              const isAct = sub.id === activeSub?.id;
              const isDone = doneSubSet.has(sub.id);
              const dM = activeSpiPos
                ? Math.hypot(sub.xKm - activeSpiPos.xKm, sub.zKm - activeSpiPos.zKm) * 1000
                : null;
              const willKill = dM !== null && dM <= activePoiLethalM;

              ctx.save();
              if (willKill) {
                ctx.fillStyle = 'rgba(52, 211, 153, 0.25)';
                ctx.strokeStyle = '#34d399';
                ctx.lineWidth = 2;
                ctx.beginPath(); ctx.arc(ux, uy, isAct ? 13 : 10, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
              } else if (isAct) {
                ctx.strokeStyle = '#facc15';
                ctx.lineWidth = 2;
                ctx.beginPath(); ctx.arc(ux, uy, 12, 0, Math.PI * 2); ctx.stroke();
              }

              if (sub.role === 'PAD') {
                ctx.strokeStyle = isDone ? '#475569' : '#f59e0b';
                ctx.lineWidth = 2;
                ctx.beginPath();
                ctx.arc(ux, uy, 7, 0, Math.PI * 2);
                ctx.moveTo(ux - 11, uy); ctx.lineTo(ux + 11, uy);
                ctx.moveTo(ux, uy - 11); ctx.lineTo(ux, uy + 11);
                ctx.stroke();
              } else if (sub.role === 'C') {
                ctx.fillStyle = isDone ? '#475569' : '#e879f9';
                ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.4;
                ctx.beginPath(); ctx.moveTo(ux, uy - 7); ctx.lineTo(ux + 7, uy); ctx.lineTo(ux, uy + 7); ctx.lineTo(ux - 7, uy); ctx.closePath();
                ctx.fill(); ctx.stroke();
              } else if (sub.isRadar) {
                ctx.fillStyle = isDone ? '#475569' : sub.role === 'T' ? '#facc15' : '#38bdf8';
                ctx.strokeStyle = '#0f172a'; ctx.lineWidth = 1.6;
                ctx.beginPath(); ctx.moveTo(ux, uy - 8.5); ctx.lineTo(ux + 7.5, uy + 6.5); ctx.lineTo(ux - 7.5, uy + 6.5); ctx.closePath();
                ctx.fill(); ctx.stroke();
              } else {
                ctx.fillStyle = isDone ? '#475569' : '#ef4444';
                ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.3;
                ctx.fillRect(ux - 5, uy - 5, 10, 10); ctx.strokeRect(ux - 5, uy - 5, 10, 10);
              }
              ctx.restore();

              const parts = [sub.label];
              if (isDone) parts.push(translate('✓ DONE'));
              else if (willKill && dM !== null) parts.push(translate('✓ KILL {dist}m', { dist: Math.round(dM) }));
              else if (dM !== null && dM <= 1500) parts.push(`${Math.round(dM)}m`);
              const lblTxt = parts.join(' · ');
              ctx.font = '700 10px monospace';
              const tw = ctx.measureText(lblTxt).width + 8;
              const th = 16;

              // Push label radially outward away from pad center
              let rdx = ux - padCx;
              let rdy = uy - padCy;
              const rlen = Math.hypot(rdx, rdy);
              if (rlen < 1) {
                rdx = sub.isRadar ? 0 : 1;
                rdy = sub.isRadar ? -1 : 0;
              } else {
                rdx /= rlen;
                rdy /= rlen;
              }
              const offsetDist = isAct ? 30 : 22;
              const bx = ux + rdx * offsetDist - (rdx < -0.25 ? tw : rdx > 0.25 ? 0 : tw / 2);
              const by = uy + rdy * offsetDist - th / 2;

              subLabels.push({
                ux,
                uy,
                bx,
                by,
                tw,
                th,
                txt: lblTxt,
                stroke: willKill ? '#34d399' : isAct ? '#facc15' : isDone ? '#64748b' : sub.isRadar ? '#facc15' : 'rgba(255,255,255,0.45)',
                fill: willKill ? '#6ee7b7' : isAct ? '#fef08a' : isDone ? '#94a3b8' : '#f8fafc',
                priority: isAct ? 100 : willKill ? 90 : sub.isRadar ? 80 : isDone ? 20 : 50,
              });

              hits.push({
                x: ux,
                y: uy,
                r: 13,
                title: `${s.lbl} — ${sub.label}`,
                subtitle: dM !== null ? translate('{dist} m from SPI', { dist: Math.round(dM) }) : translate('Offset ({east}m E, {north}m N)', { east: Math.round(sub.dxM), north: Math.round(sub.dzM) }),
                body: isDone ? translate('Tasked (click to re-select)') : translate('Click to lock POI Guidance onto this unit'),
                targetKey: s.key,
                subId: sub.id,
                worldX: sub.xKm,
                worldZ: sub.zKm,
              });
            }

            // Iterative de-overlap pass for crisp zero-collision blueprint labels
            subLabels.sort((a, b) => b.priority - a.priority);
            const settledBoxes: { x0: number; y0: number; x1: number; y1: number }[] = [];
            for (const sl of subLabels) {
              let x = sl.bx;
              let y = sl.by;
              for (let iter = 0; iter < 12; iter++) {
                const hit = settledBoxes.find(
                  (b) => x < b.x1 + 3 && x + sl.tw + 3 > b.x0 && y < b.y1 + 3 && y + sl.th + 3 > b.y0,
                );
                if (!hit) break;
                const pushUp = sl.uy <= (hit.y0 + hit.y1) / 2;
                y = pushUp ? hit.y0 - sl.th - 4 : hit.y1 + 4;
              }
              settledBoxes.push({ x0: x, y0: y, x1: x + sl.tw, y1: y + sl.th });

              // Draw crisp leader line from sub-unit marker to label box edge
              const lx = Math.max(x, Math.min(x + sl.tw, sl.ux));
              const ly = Math.max(y, Math.min(y + sl.th, sl.uy));
              ctx.save();
              ctx.strokeStyle = sl.stroke;
              ctx.globalAlpha = 0.72;
              ctx.lineWidth = 1;
              ctx.beginPath(); ctx.moveTo(sl.ux, sl.uy); ctx.lineTo(lx, ly); ctx.stroke();
              ctx.globalAlpha = 1;
              ctx.fillStyle = 'rgba(4, 10, 20, 0.94)';
              ctx.strokeStyle = sl.stroke;
              ctx.lineWidth = 1.25;
              ctx.beginPath(); ctx.roundRect(x, y, sl.tw, sl.th, 4); ctx.fill(); ctx.stroke();
              ctx.font = '700 10px monospace';
              ctx.fillStyle = sl.fill;
              ctx.fillText(sl.txt, x + 4, y + 11);
              ctx.restore();
            }
          } else if (showBlueprint && s.subs && s.subs.length > 0) {
            if (isRandomUnlocked) {
              // Unlocked randomly rotated SAM pad (2.63.0.54+): render verified Pad Center + exact Radar Orbit Rings + static SHORAD covers
              const orbit = getSamOrbitGeometry(s);
              const rMinPx = kmToPx(orbit.radarMinM / 1000, vp);
              const rMaxPx = kmToPx(orbit.radarMaxM / 1000, vp);
              const lMaxPx = kmToPx(orbit.launcherMaxM / 1000, vp);

              ctx.save();
              ctx.fillStyle = 'rgba(245, 158, 11, 0.11)';
              ctx.beginPath();
              ctx.arc(sx, sy, rMaxPx, 0, Math.PI * 2);
              if (rMinPx > 2) ctx.arc(sx, sy, rMinPx, 0, Math.PI * 2, true);
              ctx.fill();

              for (let ri = 0; ri < orbit.radarRings.length; ri++) {
                const rr = orbit.radarRings[ri];
                const rPx = kmToPx(rr.rM / 1000, vp);
                ctx.strokeStyle = rr.role === 'T' ? 'rgba(250, 204, 21, 0.72)' : 'rgba(56, 189, 248, 0.65)';
                ctx.lineWidth = rr.role === 'T' ? 1.4 : 1.15;
                ctx.setLineDash([4, 4]);
                ctx.beginPath(); ctx.arc(sx, sy, rPx, 0, Math.PI * 2); ctx.stroke();
                if (rPx >= 24) {
                  ctx.setLineDash([]);
                  ctx.font = '700 9px monospace';
                  ctx.fillStyle = rr.role === 'T' ? '#fef08a' : '#bae6fd';
                  const ang = -Math.PI / 2 + ri * 0.5;
                  ctx.fillText(rr.label, sx + Math.cos(ang) * rPx + 4, sy + Math.sin(ang) * rPx - 2);
                }
              }
              if (lMaxPx >= 10) {
                ctx.strokeStyle = 'rgba(239, 68, 68, 0.35)';
                ctx.lineWidth = 1;
                ctx.setLineDash([3, 6]);
                ctx.beginPath(); ctx.arc(sx, sy, lMaxPx, 0, Math.PI * 2); ctx.stroke();
              }
              // Verified Static Pad Center crosshair
              ctx.setLineDash([]);
              ctx.strokeStyle = '#f59e0b';
              ctx.lineWidth = 1.8;
              ctx.beginPath();
              ctx.arc(sx, sy, 6, 0, Math.PI * 2);
              ctx.moveTo(sx - 10, sy); ctx.lineTo(sx + 10, sy);
              ctx.moveTo(sx, sy - 10); ctx.lineTo(sx, sy + 10);
              ctx.stroke();

              // Compact tag explaining unlocked status
              ctx.font = '700 9.5px monospace';
              const tagTxt = `${s.lbl} · ROT UNLOCKED`;
              const tw = ctx.measureText(tagTxt).width + 10;
              ctx.fillStyle = 'rgba(15, 23, 42, 0.92)';
              ctx.strokeStyle = '#f59e0b';
              ctx.lineWidth = 1.1;
              ctx.beginPath(); ctx.roundRect(sx - tw / 2, sy + Math.max(18, rMaxPx + 6), tw, 15, 4); ctx.fill(); ctx.stroke();
              ctx.fillStyle = '#fde68a';
              ctx.fillText(tagTxt, sx - tw / 2 + 5, sy + Math.max(18, rMaxPx + 6) + 10.5);
              ctx.restore();

              // Static SHORAD Cover foundations (C) NEVER rotate — draw at true fixed positions!
              let covIdx = 0;
              for (const sub of s.subs) {
                if (sub.role.toUpperCase() !== 'C') continue;
                covIdx++;
                const [ux, uy] = worldToScreen(s.x + sub.dxM / 1000, s.z + sub.dzM / 1000, vp);
                ctx.fillStyle = '#e879f9'; ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.3;
                ctx.beginPath(); ctx.moveTo(ux, uy - 6); ctx.lineTo(ux + 6, uy); ctx.lineTo(ux, uy + 6); ctx.lineTo(ux - 6, uy); ctx.closePath();
                ctx.fill(); ctx.stroke();
                ctx.font = '700 10px monospace'; ctx.fillStyle = '#f5d0fe'; ctx.fillText(`C${covIdx}`, ux + 8, uy + 3);
              }
            } else {
              // Locked (or non-rotating) SAM pad blueprint: render rotated exact vehicle pins + emerald lock ring
              if (isRotLocked && samRot) {
                const lockPx = kmToPx(0.168, vp);
                ctx.save();
                ctx.strokeStyle = samRot.source === 'auto_8111' ? 'rgba(52, 211, 153, 0.65)' : 'rgba(56, 189, 248, 0.65)';
                ctx.lineWidth = 1.6;
                ctx.setLineDash([6, 4]);
                ctx.beginPath(); ctx.arc(sx, sy, lockPx, 0, Math.PI * 2); ctx.stroke();
                ctx.setLineDash([]);
                ctx.font = '700 10px monospace';
                const tagTxt = `${s.lbl} · ${samRot.source === 'auto_8111' ? 'LOCKED' : 'MANUAL'} ${Math.round(samRot.deltaDeg)}°`;
                const tw = ctx.measureText(tagTxt).width + 10;
                ctx.fillStyle = 'rgba(4, 14, 24, 0.94)';
                ctx.strokeStyle = samRot.source === 'auto_8111' ? '#34d399' : '#38bdf8';
                ctx.lineWidth = 1.2;
                ctx.beginPath(); ctx.roundRect(sx - tw / 2, sy - lockPx - 20, tw, 16, 4); ctx.fill(); ctx.stroke();
                ctx.fillStyle = samRot.source === 'auto_8111' ? '#6ee7b7' : '#bae6fd';
                ctx.fillText(tagTxt, sx - tw / 2 + 5, sy - lockPx - 9);
                ctx.restore();
              }

              if (isEnemy && ui.layers.padSplash && ui.camera.zoom >= 16) {
                const splashPx = kmToPx(0.065, vp);
                const dice: [number, number][] = [[0, 0], [-0.085, 0.085], [0.085, 0.085], [-0.085, -0.085], [0.085, -0.085]];
                ctx.save();
                ctx.fillStyle = 'rgba(52, 211, 153, 0.14)';
                ctx.strokeStyle = 'rgba(52, 211, 153, 0.78)';
                ctx.lineWidth = 1.2;
                ctx.setLineDash([3, 3]);
                for (const [ox, oz] of dice) {
                  const [dx, dy] = worldToScreen(s.x + ox, s.z + oz, vp);
                  ctx.beginPath(); ctx.arc(dx, dy, splashPx, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
                }
                ctx.restore();
              }

              const deltaDeg = isRotLocked && samRot ? samRot.deltaDeg : 0;
              let covIdx = 0;
              for (const rawSub of s.subs) {
                const sub = deltaDeg !== 0 ? rotateSubUnitOffset(rawSub, deltaDeg) : rawSub;
                const [ux, uy] = worldToScreen(s.x + sub.dxM / 1000, s.z + sub.dzM / 1000, vp);
                if (sub.role === 'C') {
                  covIdx++;
                  ctx.fillStyle = '#e879f9'; ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1.3;
                  ctx.beginPath(); ctx.moveTo(ux, uy - 6); ctx.lineTo(ux + 6, uy); ctx.lineTo(ux, uy + 6); ctx.lineTo(ux - 6, uy); ctx.closePath();
                  ctx.fill(); ctx.stroke();
                  ctx.font = '700 10px monospace'; ctx.fillStyle = '#f5d0fe'; ctx.fillText(`C${covIdx}`, ux + 8, uy + 3);
                } else if (sub.role === 'T' || sub.role === 'S') {
                  ctx.fillStyle = sub.role === 'T' ? '#facc15' : '#38bdf8'; ctx.strokeStyle = '#0f172a'; ctx.lineWidth = 1.3;
                  ctx.beginPath(); ctx.moveTo(ux, uy - 6.5); ctx.lineTo(ux + 6, uy + 5); ctx.lineTo(ux - 6, uy + 5); ctx.closePath();
                  ctx.fill(); ctx.stroke();
                  ctx.font = '700 10px monospace'; ctx.fillStyle = sub.role === 'T' ? '#fef08a' : '#bae6fd';
                  ctx.fillText(sub.role === 'T' ? 'T (TRK)' : 'S (SRC)', ux + 8, uy + 3);
                } else {
                  ctx.fillStyle = isEnemy ? '#ef4444' : '#38bdf8'; ctx.strokeStyle = '#ffffff'; ctx.lineWidth = 1;
                  ctx.fillRect(ux - 4, uy - 4, 8, 8); ctx.strokeRect(ux - 4, uy - 4, 8, 8);
                }
              }
            }
          } else {
            drawSamBatterySymbol(ctx, sx, sy, iconScale, {
              isEnemy,
              isLong: s.isLong,
              isFocus,
              dead,
            });

            if (isFocus || isRotLocked || effStatus === 'hot' || effStatus === 'alive' || effStatus === 'degraded' || ui.camera.zoom >= 1.8) {
              const statusSuffix =
                effStatus === 'hot'
                  ? ` · ${translate('HOT')} ☠${hotSam?.kills ?? samSt?.kills ?? 0}${(hotSam?.intercepts ?? samSt?.intercepts ?? 0) > 0 ? ` ⚡${hotSam?.intercepts ?? samSt?.intercepts}` : ''}`
                  : effStatus === 'degraded' && samSt
                    ? ` · ${translate('DMG')} ${samSt.radarsKilled}/${samSt.radarsTotal}R`
                    : effStatus === 'alive'
                      ? ' ' + translate('· LIVE')
                      : '';
              const lockSuffix =
                isRotLocked && !dead && samRot
                  ? ` · ⌖ ${Math.round(samRot.deltaDeg)}°`
                  : '';
              labelQueue.push({
                priority: isRotLocked && !dead ? 99 : effStatus === 'hot' ? 98 : isFocus ? 100 : effStatus === 'degraded' ? 90 : effStatus === 'alive' ? 84 : s.isLong ? 66 : 58,
                ax: sx, ay: sy,
                text: dead ? translate('{site} ✕ DEAD', { site: s.lbl }) : `${s.lbl}${statusSuffix}${lockSuffix}`,
                color: dead ? '#94a3b8' : isRotLocked ? '#6ee7b7' : effStatus === 'hot' ? '#fecaca' : effStatus === 'degraded' ? '#fde68a' : effStatus === 'alive' ? '#a7f3d0' : isLight ? '#0f172a' : '#f8fafc',
                border: isRotLocked && !dead ? '#34d399' : effStatus === 'hot' ? '#ef4444' : effStatus === 'degraded' ? '#f59e0b' : effStatus === 'alive' ? '#10b981' : isFocus ? '#facc15' : isEnemy ? (s.isLong ? '#f97316' : '#ef4444') : '#38bdf8',
                force: isFocus || (isRotLocked && !dead) || effStatus === 'hot' || effStatus === 'degraded',
              });
            }
          }
          ctx.restore();

          if (!isGuidedSite) {
            const rotLine = isRotLocked && samRot
              ? `ORIENTATION LOCKED (${Math.round(samRot.deltaDeg)}°, ${samRot.source === 'auto_8111' ? `8111 ±${samRot.errorM.toFixed(1)}m` : 'Manual'}) — Exact radar coords ready!\n`
              : s.randRot
                ? '2.63.0.54 Random Rotation: Pad center fixed; spot 1 unit on 8111 (or T-Pod dial) to auto-lock all radars.\n'
                : '';
            hits.push({
              x: sx, y: sy, r: Math.max(11, Math.round(12 * iconScale)),
              title: `${s.lbl} (${s.sys})${dead ? ' ' + translate('[DEAD]') : isRotLocked && samRot ? ` [⌖ LOCKED ${Math.round(samRot.deltaDeg)}°]` : effStatus === 'hot' ? ` [${translate('HOT')} · ${hotSam?.kills ?? samSt?.kills ?? 0}K]` : effStatus === 'degraded' && samSt ? ` [${translate('DMG')} ${samSt.radarsKilled}/${samSt.radarsTotal}R]` : effStatus === 'alive' ? ' ' + translate('[LIVE SPOTTED]') : ''}`,
              subtitle: translate('{grid}-KP{kp} · Cover: {cover}', { grid: s.g, kp: s.kp, cover: s.cov }),
              body: `${rotLine}${hotSam ? `${translate('ACTIVE FIRE: {kills} air kill(s), {intercepts} intercept(s)', { kills: hotSam.kills, intercepts: hotSam.intercepts })}${hotSam.lastVictim ? ` · ${translate('Last:')} ${hotSam.lastVictim}` : ''}\n` : ''}${translate('Right-click → Guide Accurate POI (Radars First)')}`,
              targetKey: s.key,
              worldX: s.x, worldZ: s.z,
            });
          }
        }
      }

      // 12. Airfields & Carriers
      if (bundle.airfields) {
        for (const af of bundle.airfields as AirfieldSite[]) {
          const isFriendly = af.team === ui.myTeam;
          const [ax, ay] = worldToScreen(af.x, af.z, vp);
          const isSel = ui.selectedAfId === af.id;

          ctx.save();
          if (af.runway && af.runway.length >= 2) {
            const [r0x, r0y] = worldToScreen(af.runway[0][0], af.runway[0][1], vp);
            const [r1x, r1y] = worldToScreen(af.runway[1][0], af.runway[1][1], vp);
            ctx.strokeStyle = isFriendly ? '#22d3ee' : '#fb7185';
            ctx.lineWidth = Math.max(2.5, Math.min(6, ui.camera.zoom * 0.9));
            ctx.beginPath(); ctx.moveTo(r0x, r0y); ctx.lineTo(r1x, r1y); ctx.stroke();
          }
          ctx.restore();

          drawAirfieldSymbol(ctx, ax, ay, iconScale, {
            isFriendly,
            isCarrier: af.car,
            isFocus: isSel,
          });

          const isMain = af.lbl.toLowerCase().includes('main');
          if (isSel || isMain || ui.camera.zoom >= 1.55) {
            labelQueue.push({
              priority: isSel ? 82 : isFriendly && isMain ? 76 : isMain ? 62 : 44,
              ax, ay,
              text: af.lbl,
              color: isLight ? '#0f172a' : isFriendly ? '#67e8f9' : '#fda4af',
              border: isSel ? '#facc15' : isFriendly ? '#22d3ee' : '#fb7185',
              force: isSel || (isFriendly && isMain),
            });
          }

          hits.push({
            x: ax, y: ay, r: Math.max(11, Math.round(12 * iconScale)),
            title: `${isFriendly ? translate('Friendly') : translate('Enemy')} ${af.lbl}${af.car ? ` (${translate('Aircraft Carrier')})` : ''}`,
            subtitle: `${af.g}-KP${af.kp}${af.aa && af.aa !== 'None' ? ` · ${translate('AA Defenses: {aa}', { aa: af.aa })}` : ''}`,
            body: !af.car && af.subs?.length
              ? `(${af.x.toFixed(1)}, ${af.z.toFixed(1)} km) · ${translate('Guide POI')} (${af.subs.length} SPAA)`
              : `(${af.x.toFixed(1)}, ${af.z.toFixed(1)} km)`,
            afId: af.id,
            targetKey: !isFriendly && !af.car ? `af:${af.id}` : undefined,
            worldX: af.x, worldZ: af.z,
          });

          // 24x Airfield AA Blueprint: plot exact stationary HQ-11 / SPYDER AIO / Pantsir / Crotale / 2S6 units around runway
          const isGuidedAf = Boolean(poiGuide?.active && (poiGuide.siteKey === `af:${af.id}` || poiGuide.siteKey === af.id));
          if (ui.camera.zoom >= 14 && !af.car && !isGuidedAf && af.subs && af.subs.length > 0 && (!isFriendly || ui.layers.friendly)) {
            const perType = new Map<string, number>();
            for (const sub of af.subs) {
              const [ux, uy] = worldToScreen(af.x + sub.dxM / 1000, af.z + sub.dzM / 1000, vp);
              const abbr = abbreviateSpAA(sub.name);
              const idx = (perType.get(abbr) ?? 0) + 1;
              perType.set(abbr, idx);
              const isLR = (sub.rangeKm ?? 0) >= 25;
              const isMid = (sub.rangeKm ?? 0) >= 20;
              ctx.save();
              if (isLR) {
                // High-threat 30 km Airfield SAM (HQ-11 / SPYDER AIO)
                ctx.fillStyle = isFriendly ? '#38bdf8' : '#ef4444';
                ctx.strokeStyle = '#fef08a';
                ctx.lineWidth = 1.6;
                ctx.beginPath();
                ctx.moveTo(ux, uy - 7.5); ctx.lineTo(ux + 7, uy + 5.5); ctx.lineTo(ux - 7, uy + 5.5);
                ctx.closePath();
                ctx.fill(); ctx.stroke();
              } else {
                // SHORAD / Medium Airfield AA (Pantsir-S1 / Crotale NG / 2S6)
                ctx.fillStyle = isFriendly ? '#22d3ee' : isMid ? '#fb923c' : '#e879f9';
                ctx.strokeStyle = '#ffffff';
                ctx.lineWidth = 1.3;
                ctx.beginPath();
                ctx.moveTo(ux, uy - 6); ctx.lineTo(ux + 6, uy); ctx.lineTo(ux, uy + 6); ctx.lineTo(ux - 6, uy);
                ctx.closePath();
                ctx.fill(); ctx.stroke();
              }
              ctx.font = '700 9.5px monospace';
              ctx.fillStyle = isLR ? '#fef08a' : isMid ? '#fed7aa' : '#f5d0fe';
              ctx.fillText(`${abbr}#${idx}`, ux + 8, uy + 3);
              ctx.restore();

              hits.push({
                x: ux,
                y: uy,
                r: 11,
                title: `${af.lbl} — ${sub.name || 'Airfield AA'} #${idx}`,
                subtitle: `${sub.rangeKm ? `${Math.round(sub.rangeKm)} km threat` : 'Airfield AA'} · Offset (${Math.round(sub.dxM)}m E, ${Math.round(sub.dzM)}m N)`,
                body: 'Right-click airfield → Guide Airfield AA POI',
                afId: af.id,
                targetKey: !isFriendly ? `af:${af.id}` : undefined,
                worldX: af.x + sub.dxM / 1000,
                worldZ: af.z + sub.dzM / 1000,
              });
            }
          }
        }
      }
    }

    // 13. External-AI-Authored RoutePlan
    const plan = ui.activePlan;
    if (plan && ui.layers.route !== false && plan.waypoints && plan.waypoints.length > 0) {
      ctx.save();
      const phaseColor = (phase: string) => {
        switch (phase) {
          case 'takeoff': return '#38bdf8';
          case 'ingress': return '#22d3ee';
          case 'popup': return '#facc15';
          case 'launch': return '#fb923c';
          case 'egress':
          case 'rtb': return '#34d399';
          case 'patrol': return '#a78bfa';
          default: return '#22d3ee';
        }
      };

      for (let i = 0; i < plan.waypoints.length - 1; i++) {
        const w0 = plan.waypoints[i];
        const w1 = plan.waypoints[i + 1];
        const [x0, y0] = worldToScreen(w0.x, w0.z, vp);
        const [x1, y1] = worldToScreen(w1.x, w1.z, vp);
        ctx.strokeStyle = phaseColor(w1.phase);
        ctx.lineWidth = 3;
        ctx.setLineDash(w1.phase === 'egress' || w1.phase === 'rtb' ? [7, 4] : []);
        ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke();
      }
      ctx.setLineDash([]);

      const [lx, ly] = worldToScreen(plan.launchX, plan.launchZ, vp);
      const [tx, ty] = worldToScreen(plan.tx, plan.tz, vp);
      ctx.strokeStyle = '#34d399';
      ctx.lineWidth = 2.2;
      ctx.setLineDash([6, 4]);
      ctx.beginPath(); ctx.moveTo(lx, ly); ctx.lineTo(tx, ty); ctx.stroke();

      if (plan.px !== undefined && plan.pz !== undefined && (plan.px !== 0 || plan.pz !== 0)) {
        const [px, py] = worldToScreen(plan.px, plan.pz, vp);
        ctx.strokeStyle = '#a3e635';
        ctx.beginPath(); ctx.moveTo(lx, ly); ctx.lineTo(px, py); ctx.stroke();
        ctx.setLineDash([]);
        ctx.strokeStyle = '#22d3ee';
        ctx.lineWidth = 2;
        ctx.beginPath(); ctx.arc(px, py, 12, 0, Math.PI * 2); ctx.stroke();
      }
      ctx.setLineDash([]);

      if (plan.standoffKm > 0) {
        const sr = kmToPx(plan.standoffKm, vp);
        ctx.strokeStyle = 'rgba(52, 211, 153, 0.30)';
        ctx.lineWidth = 1.2;
        ctx.setLineDash([4, 6]);
        ctx.beginPath(); ctx.arc(tx, ty, sr, 0, Math.PI * 2); ctx.stroke();
        ctx.setLineDash([]);
      }

      for (const wp of plan.waypoints) {
        const [wx, wy] = worldToScreen(wp.x, wp.z, vp);
        const col = phaseColor(wp.phase);
        const isLaunch = wp.phase === 'launch';
        ctx.fillStyle = col;
        ctx.strokeStyle = '#ffffff';
        ctx.lineWidth = 1.6;
        ctx.beginPath(); ctx.arc(wx, wy, isLaunch ? 6 : 4.2, 0, Math.PI * 2); ctx.fill(); ctx.stroke();

        const isKeyWp = wp.phase === 'takeoff' || wp.phase === 'launch' || wp.phase === 'popup' || wp.phase === 'rtb' || ui.camera.zoom >= 3.2;
        if (isKeyWp) {
          labelQueue.push({
            priority: isLaunch ? 95 : 88,
            ax: wx, ay: wy,
            text: `${wp.index}. ${wp.name} (${Math.round(wp.altM)}m)`,
            color: isLight ? '#0f172a' : col,
            border: col,
            force: isLaunch,
          });
        }

        hits.push({
          x: wx, y: wy, r: 10,
          title: `WP${wp.index}: ${wp.name} [${wp.phase.toUpperCase()}]`,
          subtitle: `${wp.grid} · HDG ${Math.round(wp.hdgDeg)}° · Alt ${Math.round(wp.altM)}m`,
          body: wp.note || translate('Min SAM clear: {dist} km', { dist: wp.minSamKm.toFixed(1) }),
          worldX: wp.x, worldZ: wp.z,
        });
      }
      ctx.restore();
    }

    // 14. Dynamic Agent Custom Layers (skip replay-only & redundant strategy_*)
    const filteredCustomLayers = Object.fromEntries(
      Object.entries(ui.customLayers).filter(([id, l]) => {
        if (ui.activePlan && id.startsWith('strategy_')) return false;
        if (l.scope === 'replay') return false;
        if (!l.scope && (l.author === 'arb' || l.author === 'replay')) return false;
        return true;
      }),
    );
    renderCustomLayers(ctx, filteredCustomLayers, vp, hits, isLight);

    // 15. De-conflicted Zoom-Adaptive Labels (drawn in priority order after icons)
    labelQueue.sort((a, b) => b.priority - a.priority);
    for (const lbl of labelQueue) {
      drawPillLabel(ctx, placedLabels, lbl.ax, lbl.ay, lbl.text, {
        color: lbl.color,
        bg: pillBg,
        border: lbl.border,
        accentBar: lbl.border || lbl.color,
        force: lbl.force,
        maxW: cssW,
        maxH: cssH,
        zoom: ui.camera.zoom,
      });
    }

    // 16. Live 8111 AWACS Multi-Class Tactical Overlay (Aircraft, AA, Radar, Warehouses, Strongholds, Ships, Armor)
    if (ui.layers.live8111 && live.inMatch) {
      ctx.save();
      const enemyAirColor = ui.layers.liveEnemyAirColor || '#ff2e97';
      const enemyAirShape = ui.layers.liveEnemyAirShape || 'jet';
      const friendlyAirColor = ui.layers.liveFriendlyAirColor || '#38bdf8';
      const groundEnemyColor = ui.layers.liveGroundEnemyColor || '#ea580c';
      const showVectors = ui.layers.liveShowVectors !== false;
      const vectorLenPx = Math.max(12, Math.min(120, ui.layers.liveVectorLenPx || 38));
      const showFriendlyGround = Boolean(ui.layers.liveShowFriendlyGround);
      const showOwnshipRings = ui.layers.liveOwnshipRings !== false;
      const showAA = ui.layers.liveShowAA !== false;
      const showWarehouses = ui.layers.liveShowWarehouses !== false;
      const showStrongholds = ui.layers.liveShowStrongholds !== false;
      const showShips = ui.layers.liveShowShips !== false;
      const showArmor = ui.layers.liveShowArmor !== false;
      const pulsePhase = (Date.now() % 2000) / 2000;

      const liveMinKm = typeof live.mapMinKm === 'number' && live.mapSpanKm > 0 ? live.mapMinKm : assets.minKm;
      const liveSpanKm = live.mapSpanKm > 0 ? live.mapSpanKm : assets.spanKm;
      const liveMaxKm = live.mapSpanKm > 0 ? live.mapMaxKm : maxKm;

      const toLiveWorld = (obj: LiveObj): [number, number] => [
        typeof obj.xKm === 'number' ? obj.xKm : liveMinKm + obj.x * liveSpanKm,
        typeof obj.zKm === 'number' ? obj.zKm : liveMaxKm - obj.y * liveSpanKm,
      ];

      const liveLabelQueue: { priority: number; ax: number; ay: number; text: string; color: string; border?: string; force?: boolean }[] = [];

      // 16a. Ownship Tactical Range Rings (10 / 20 / 40 km)
      const [playerSX, playerSY] = worldToScreen(live.playerXKm, live.playerZKm, vp);
      if (showOwnshipRings && (live.playerXKm !== 0 || live.playerZKm !== 0)) {
        ctx.save();
        ctx.strokeStyle = 'rgba(57, 255, 136, 0.22)';
        ctx.lineWidth = 1;
        ctx.setLineDash([4, 6]);
        ctx.font = '700 9px monospace';
        ctx.fillStyle = 'rgba(57, 255, 136, 0.62)';
        for (const rKm of [10, 20, 40]) {
          const rPx = kmToPx(rKm, vp);
          if (rPx < 24 || rPx > Math.max(size.w, size.h) * 1.4) continue;
          ctx.beginPath();
          ctx.arc(playerSX, playerSY, rPx, 0, Math.PI * 2);
          ctx.stroke();
          ctx.fillText(`${rKm}k`, playerSX + 4, playerSY - rPx + 10);
        }
        ctx.setLineDash([]);
        ctx.restore();
      }

      // Bucket objects by tactical Z-layer so critical threats & aircraft always sit cleanly on top
      interface LiveItem {
        obj: LiveObj;
        cat: ReturnType<typeof classifyLiveObj>['cat'];
        side: ReturnType<typeof classifyLiveObj>['side'];
        oxKm: number;
        ozKm: number;
        ox: number;
        oy: number;
      }
      const runways: LiveItem[] = [];
      const armorLayer: LiveItem[] = [];
      const warehouseLayer: LiveItem[] = [];
      const strongholdLayer: LiveItem[] = [];
      const aaRadarLayer: LiveItem[] = [];
      const shipLayer: LiveItem[] = [];
      const friendlyAir: LiveItem[] = [];
      const enemyAir: LiveItem[] = [];

      for (const obj of live.objects ?? []) {
        const { cat, side } = classifyLiveObj(obj);
        if (side === 'player' || cat === 'spi') continue;
        const [oxKm, ozKm] = toLiveWorld(obj);
        const [ox, oy] = worldToScreen(oxKm, ozKm, vp);
        const item: LiveItem = { obj, cat, side, oxKm, ozKm, ox, oy };

        if (cat === 'airfield') {
          if (isLiveWTMode || !bundle || (obj.blink ?? 0) > 0) runways.push(item);
          continue;
        }
        if (isAirCategory(cat)) {
          if (side === 'enemy') enemyAir.push(item);
          else friendlyAir.push(item);
          continue;
        }
        if (side !== 'enemy' && !showFriendlyGround) continue;

        if (isShipCategory(cat)) {
          if (showShips) shipLayer.push(item);
        } else if (cat === 'aa' || cat === 'radar') {
          if (showAA) aaRadarLayer.push(item);
        } else if (cat === 'stronghold') {
          if (showStrongholds) strongholdLayer.push(item);
        } else if (isWarehouseCategory(cat)) {
          if (showWarehouses) warehouseLayer.push(item);
        } else {
          if (showArmor) armorLayer.push(item);
        }
      }

      const pushLiveHit = (it: LiveItem, r: number) => {
        const info = liveUnitDisplayName(it.obj);
        const g = formatGridKeypad(it.oxKm, it.ozKm, assets.minKm, assets.spanKm);
        const distKm = Math.hypot(it.oxKm - live.playerXKm, it.ozKm - live.playerZKm);
        const brgDeg = Math.round(compassHeading(it.oxKm - live.playerXKm, it.ozKm - live.playerZKm));
        const rad = resolveLiveHeadingRad(it.obj);
        const hdgStr = rad !== null ? ` · HDG ${String(Math.round(((rad * 180) / Math.PI + 360) % 360)).padStart(3, '0')}°` : '';
        hits.push({
          x: it.ox,
          y: it.oy,
          r,
          title: `${it.side === 'enemy' ? translate('Enemy') : it.side === 'squad' ? translate('Squad') : translate('Friendly')} ${info.title}`,
          subtitle: `${g.full}${hdgStr}`,
          body: translate('BRA {bearing}° / {dist} km from YOU', { bearing: String(brgDeg).padStart(3, '0'), dist: distKm.toFixed(1) }),
          worldX: it.oxKm,
          worldZ: it.ozKm,
        });
      };

      // Pass 1: Live Runways (always on live_wt, or blinking airfields on NE maps)
      for (const it of runways) {
        const [rx0, ry0] = typeof it.obj.sxKm === 'number' && typeof it.obj.szKm === 'number'
          ? worldToScreen(it.obj.sxKm, it.obj.szKm, vp)
          : [it.ox, it.oy];
        const [rx1, ry1] = typeof it.obj.exKm === 'number' && typeof it.obj.ezKm === 'number'
          ? worldToScreen(it.obj.exKm, it.obj.ezKm, vp)
          : [it.ox, it.oy];
        drawLiveRunway(ctx, rx0, ry0, rx1, ry1, it.side, it.obj.blink ?? 0, pulsePhase);
        pushLiveHit(it, 10);
      }

      // Pass 2: Distinct Ground & Naval Units (Z-ordered: Armor -> Warehouses -> Strongholds -> AA/Radar -> Ships)
      const renderGroundList = (list: LiveItem[], priority: number, minZoomForLabel: number) => {
        for (const it of list) {
          const rad = resolveLiveHeadingRad(it.obj);
          const isEnemy = it.side === 'enemy';
          if (isShipCategory(it.cat) && showVectors && rad !== null) {
            drawMovementVector(ctx, it.ox, it.oy, rad, 20, isEnemy ? '#ff3b6b' : '#22d3ee', isEnemy);
          }
          drawLiveUnitSymbol(ctx, it.ox, it.oy, it.cat, it.side, rad, {
            enemyAirColor,
            enemyAirShape,
            friendlyAirColor,
            groundEnemyColor,
            scale: (isEnemy ? (isShipCategory(it.cat) || it.cat === 'stronghold' ? 1.1 : 0.96) : 0.72) * iconScale,
            blink: it.obj.blink,
            pulsePhase,
            icon: it.obj.icon,
          });
          if (isEnemy) {
            pushLiveHit(it, isShipCategory(it.cat) ? 12 : 9);
            if (ui.camera.zoom >= minZoomForLabel || (it.obj.blink ?? 0) > 0) {
              const info = liveUnitDisplayName(it.obj);
              liveLabelQueue.push({
                priority: (it.obj.blink ?? 0) > 0 ? 94 : priority,
                ax: it.ox,
                ay: it.oy,
                text: info.shortTag,
                color: '#f8fafc',
                border: info.badgeColor,
              });
            }
          }
        }
      };

      renderGroundList(armorLayer, 62, 5.0);
      renderGroundList(warehouseLayer, 74, 2.2);
      renderGroundList(strongholdLayer, 82, 1.0);
      renderGroundList(aaRadarLayer, 80, 1.9);
      renderGroundList(shipLayer, 88, 1.0);

      // Pass 3: Enemy Fading Breadcrumb Trails (last 3s of live polls)
      const trails = enemyTrailsRef.current;
      if (trails.length > 0) {
        ctx.save();
        ctx.strokeStyle = enemyAirColor;
        ctx.lineWidth = 1.6;
        ctx.globalAlpha = 0.42;
        for (const tr of trails) {
          if (tr.pts.length < 2) continue;
          ctx.beginPath();
          tr.pts.forEach(([tx, tz], idx) => {
            const [sx, sy] = worldToScreen(tx, tz, vp);
            if (idx === 0) ctx.moveTo(sx, sy);
            else ctx.lineTo(sx, sy);
          });
          ctx.stroke();
        }
        ctx.restore();
      }

      // Pass 4a: Friendly & Squad Aircraft
      for (const it of friendlyAir) {
        const rad = resolveLiveHeadingRad(it.obj);
        const col = it.side === 'squad' ? '#4ade80' : friendlyAirColor;
        if (showVectors && rad !== null) {
          drawMovementVector(ctx, it.ox, it.oy, rad, Math.round(vectorLenPx * 0.72), col, false);
        }
        drawLiveUnitSymbol(ctx, it.ox, it.oy, it.cat, it.side, rad, {
          friendlyAirColor,
          scale: 0.85 * iconScale,
          blink: it.obj.blink,
          pulsePhase,
        });
        pushLiveHit(it, 12);
      }

      // Pass 4b: Enemy Aircraft (ALWAYS on top with halo, movement vector & de-conflicted heading pill!)
      for (const it of enemyAir) {
        const rad = resolveLiveHeadingRad(it.obj);
        const hdgDeg = rad !== null ? Math.round(((rad * 180) / Math.PI + 360) % 360) : null;
        if (showVectors && rad !== null) {
          drawMovementVector(ctx, it.ox, it.oy, rad, vectorLenPx, enemyAirColor, true);
        }
        drawLiveUnitSymbol(ctx, it.ox, it.oy, it.cat, it.side, rad, {
          enemyAirColor,
          enemyAirShape,
          scale: 1.06 * iconScale,
          blink: it.obj.blink,
          pulsePhase,
        });
        const info = liveUnitDisplayName(it.obj);
        const hdgStr = hdgDeg !== null ? ` ${String(hdgDeg).padStart(3, '0')}°` : '';
        liveLabelQueue.push({
          priority: 96,
          ax: it.ox,
          ay: it.oy,
          text: `${info.shortTag}${hdgStr}`,
          color: '#fdf2f8',
          border: enemyAirColor,
          force: true,
        });
        pushLiveHit(it, 14);
      }

      // Pass 5: Player Aircraft + Movement Vector
      const playerRad = ((live.headingDeg || 0) * Math.PI) / 180;
      if (showVectors) {
        drawMovementVector(ctx, playerSX, playerSY, playerRad, vectorLenPx, '#39ff88', false);
      }
      drawLiveUnitSymbol(ctx, playerSX, playerSY, 'player', 'player', playerRad, { scale: 1.1 * iconScale });
      liveLabelQueue.push({
        priority: 100,
        ax: playerSX,
        ay: playerSY,
        text: translate('YOU {alt}m · M{mach} · {hdg}°', { alt: Math.round(live.altM), mach: live.mach.toFixed(2), hdg: String(Math.round(live.headingDeg || 0)).padStart(3, '0') }),
        color: '#39ff88',
        border: '#39ff88',
        force: true,
      });

      // Pass 5b: Live Attributed Friendly/Player SAM Death Markers (/hudmsg + vanished blip)
      if (live.liveDeaths && live.liveDeaths.length > 0) {
        ctx.save();
        for (const d of live.liveDeaths) {
          if (!d.hasPos || typeof d.xKm !== 'number' || typeof d.zKm !== 'number') continue;
          const [dx, dy] = worldToScreen(d.xKm, d.zKm, vp);
          const hot = d.siteKey ? live.hotSams?.[d.siteKey] : undefined;
          if (hot && ui.camera.zoom >= 1.5) {
            const [hx, hy] = worldToScreen(hot.xKm, hot.zKm, vp);
            ctx.strokeStyle = 'rgba(239, 68, 68, 0.42)';
            ctx.lineWidth = 1.2;
            ctx.setLineDash([4, 4]);
            ctx.beginPath();
            ctx.moveTo(hx, hy);
            ctx.lineTo(dx, dy);
            ctx.stroke();
            ctx.setLineDash([]);
          }
          const r = d.isPlayer ? 7.5 : 5.5;
          ctx.strokeStyle = 'rgba(6, 12, 22, 0.92)';
          ctx.lineWidth = 4.2;
          ctx.beginPath();
          ctx.moveTo(dx - r, dy - r); ctx.lineTo(dx + r, dy + r);
          ctx.moveTo(dx + r, dy - r); ctx.lineTo(dx - r, dy + r);
          ctx.stroke();
          ctx.strokeStyle = d.isPlayer ? '#facc15' : '#ef4444';
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.moveTo(dx - r, dy - r); ctx.lineTo(dx + r, dy + r);
          ctx.moveTo(dx + r, dy - r); ctx.lineTo(dx - r, dy + r);
          ctx.stroke();

          const mm = String(Math.floor(d.timeSec / 60)).padStart(2, '0');
          const ss = String(d.timeSec % 60).padStart(2, '0');
          hits.push({
            x: dx,
            y: dy,
            r: 10,
            title: translate('SAM Kill ({mm}:{ss}): {system}', { mm, ss, system: d.killerSystem }),
            subtitle: `${d.victim}${d.craft ? ` (${d.craft})` : ''}`,
            body: d.siteLabel
              ? translate('Attributed to {site} ({dist} km · {conf} conf)', { site: d.siteLabel, dist: d.distKm?.toFixed(1) ?? '?', conf: d.confidence })
              : d.msg,
            targetKey: d.siteKey,
            worldX: d.xKm,
            worldZ: d.zKm,
          });
        }
        ctx.restore();
      }

      // Pass 5c: Live point_of_interest (SPI) Precision Crosshair & Exact Meter-Offset Vector
      if (live.spi) {
        const spi = live.spi;
        const [spix, spiy] = worldToScreen(spi.xKm, spi.zKm, vp);
        const spiCol =
          spi.quality === 'dead_on'
            ? '#34d399'
            : spi.quality === 'close'
              ? '#facc15'
              : spi.quality === 'offset'
                ? '#fb923c'
                : '#38bdf8';

        ctx.save();
        // Vector from SPI crosshair to exact matched enemy SAM / radar sub-unit
        const refX = typeof spi.subXKm === 'number' && spi.subXKm !== 0 ? spi.subXKm : spi.targetXKm;
        const refZ = typeof spi.subZKm === 'number' && spi.subZKm !== 0 ? spi.subZKm : spi.targetZKm;
        if (spi.targetKey && typeof refX === 'number' && typeof refZ === 'number' && spi.distM <= 1500) {
          const [rx, ry] = worldToScreen(refX, refZ, vp);
          ctx.strokeStyle = spiCol;
          ctx.lineWidth = 1.8;
          ctx.setLineDash([4, 3]);
          ctx.beginPath();
          ctx.moveTo(spix, spiy);
          ctx.lineTo(rx, ry);
          ctx.stroke();
          ctx.setLineDash([]);

          // Highlight ring on matched sub-unit radar / pad center
          ctx.strokeStyle = spiCol;
          ctx.lineWidth = 1.6;
          ctx.beginPath();
          ctx.arc(rx, ry, ui.camera.zoom >= 14 ? 9 : 6, 0, Math.PI * 2);
          ctx.stroke();
        }

        // Precision Military SPI Reticle (outer diamond + crosshair ticks + hollow center pixel)
        const arm = 12;
        const gap = 4;
        ctx.strokeStyle = 'rgba(4, 8, 16, 0.9)';
        ctx.lineWidth = 3.8;
        ctx.beginPath();
        ctx.moveTo(spix, spiy - arm); ctx.lineTo(spix, spiy - gap);
        ctx.moveTo(spix, spiy + gap); ctx.lineTo(spix, spiy + arm);
        ctx.moveTo(spix - arm, spiy); ctx.lineTo(spix - gap, spiy);
        ctx.moveTo(spix + gap, spiy); ctx.lineTo(spix + arm, spiy);
        ctx.stroke();

        ctx.strokeStyle = spiCol;
        ctx.lineWidth = 1.8;
        ctx.beginPath();
        ctx.moveTo(spix, spiy - 8); ctx.lineTo(spix + 8, spiy); ctx.lineTo(spix, spiy + 8); ctx.lineTo(spix - 8, spiy); ctx.closePath();
        ctx.stroke();

        ctx.beginPath();
        ctx.moveTo(spix, spiy - arm); ctx.lineTo(spix, spiy - gap);
        ctx.moveTo(spix, spiy + gap); ctx.lineTo(spix, spiy + arm);
        ctx.moveTo(spix - arm, spiy); ctx.lineTo(spix - gap, spiy);
        ctx.moveTo(spix + gap, spiy); ctx.lineTo(spix + arm, spiy);
        ctx.stroke();
        ctx.restore();

        const spiTag = spi.targetLabel && spi.distM <= 1500
          ? `SPI ${Math.round(spi.distM)}m ${spi.bearingCard || ''} → ${spi.targetLabel}${spi.subLabel ? ` ${spi.subLabel}` : ''}`
          : `SPI ${spi.grid || ''}`;
        liveLabelQueue.push({
          priority: 99,
          ax: spix,
          ay: spiy,
          text: spiTag.trim(),
          color: spiCol,
          border: spiCol,
          force: true,
        });

        hits.push({
          x: spix,
          y: spiy,
          r: 14,
          title: translate('Live SPI ({grid})', { grid: spi.grid || `${spi.xKm.toFixed(2)}, ${spi.zKm.toFixed(2)}` }),
          subtitle: spi.targetLabel
            ? `${spi.targetLabel}${spi.subLabel ? ` · ${spi.subLabel}` : ''} · ${Math.round(spi.distM)} m ${spi.bearingCard || ''}`
            : translate('Open-terrain SPI'),
          body: spi.quality === 'dead_on'
            ? translate('DEAD ON (< 25 m) — Clear for JSOW / GBU / LD-10 release')
            : spi.quality === 'close'
              ? translate('CLOSE ({dist} m, ΔE {east}m / ΔN {north}m) — Zoom 24× to verify', { dist: Math.round(spi.distM), east: Math.round(spi.dxM), north: Math.round(spi.dzM) })
              : translate('Offset {dist} m {dir} from nearest enemy site', { dist: Math.round(spi.distM), dir: spi.bearingCard || '' }),
          targetKey: spi.targetKey,
          worldX: spi.xKm,
          worldZ: spi.zKm,
        });
      }

      // Render all live labels using collision-free zoom-adaptive pill placement!
      liveLabelQueue.sort((a, b) => b.priority - a.priority);
      for (const lbl of liveLabelQueue) {
        drawPillLabel(ctx, placedLabels, lbl.ax, lbl.ay, lbl.text, {
          color: lbl.color,
          bg: 'rgba(6, 12, 22, 0.92)',
          border: lbl.border,
          accentBar: lbl.border || lbl.color,
          force: lbl.force,
          maxW: cssW,
          maxH: cssH,
          zoom: ui.camera.zoom,
        });
      }

      ctx.restore();
    }

    // 16b. Stationary Non-SAM Target Precision POI Blueprint & Rings (Airfield AA, Base SPAA, AEW, Depots, TBMs, Coastal ASM)
    if (poiGuide?.active && guidedTarget && guidedTarget.kind !== 'sam' && activePoiSub) {
      const [atx, aty] = worldToScreen(activePoiSub.xKm, activePoiSub.zKm, vp);
      for (const ringM of [50, 100]) {
        const rPx = kmToPx(ringM / 1000, vp);
        if (rPx >= 14 && rPx <= Math.max(cssW, cssH) * 1.4) {
          ctx.save();
          ctx.strokeStyle = 'rgba(148, 163, 184, 0.32)';
          ctx.lineWidth = 1;
          ctx.setLineDash([3, 4]);
          ctx.beginPath(); ctx.arc(atx, aty, rPx, 0, Math.PI * 2); ctx.stroke();
          ctx.setLineDash([]);
          ctx.font = '700 9px monospace';
          ctx.fillStyle = 'rgba(203, 213, 225, 0.7)';
          ctx.fillText(`${ringM}m`, atx + 4, aty - rPx + 10);
          ctx.restore();
        }
      }
      const lethalPx = Math.max(8, kmToPx(activePoiLethalM / 1000, vp));
      const inZone = activeSpiPos
        ? Math.hypot(activeSpiPos.xKm - activePoiSub.xKm, activeSpiPos.zKm - activePoiSub.zKm) * 1000 <= activePoiLethalM
        : false;
      ctx.save();
      ctx.fillStyle = inZone ? 'rgba(52, 211, 153, 0.14)' : 'rgba(250, 204, 21, 0.08)';
      ctx.strokeStyle = inZone ? '#34d399' : '#facc15';
      ctx.lineWidth = 2.2;
      ctx.beginPath(); ctx.arc(atx, aty, lethalPx, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
      ctx.strokeStyle = '#ffffff';
      ctx.lineWidth = 1.6;
      ctx.beginPath(); ctx.arc(atx, aty, 5, 0, Math.PI * 2); ctx.stroke();
      ctx.restore();

      // Multi-unit blueprint overlay for Airfield AA (6x SPAA + RWY) and Base SPAA escorts
      if (guidedSubTargets.length > 1) {
        const doneSubSet = new Set(poiGuide.completedSubIds ?? []);
        const [padCx, padCy] = worldToScreen(guidedTarget.x, guidedTarget.z, vp);
        interface NonSamSubLbl {
          ux: number;
          uy: number;
          bx: number;
          by: number;
          tw: number;
          th: number;
          txt: string;
          stroke: string;
          fill: string;
          priority: number;
        }
        const subLabels: NonSamSubLbl[] = [];

        for (const sub of guidedSubTargets) {
          const [ux, uy] = worldToScreen(sub.xKm, sub.zKm, vp);
          const isAct = sub.id === activePoiSub.id;
          const isDone = doneSubSet.has(sub.id);
          const dM = activeSpiPos
            ? Math.hypot(sub.xKm - activeSpiPos.xKm, sub.zKm - activeSpiPos.zKm) * 1000
            : null;
          const willKill = dM !== null && dM <= activePoiLethalM;
          const isLR = (sub.rangeKm ?? 0) >= 25;

          ctx.save();
          if (willKill) {
            ctx.fillStyle = 'rgba(52, 211, 153, 0.25)';
            ctx.strokeStyle = '#34d399';
            ctx.lineWidth = 2;
            ctx.beginPath(); ctx.arc(ux, uy, isAct ? 13 : 10, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
          } else if (isAct) {
            ctx.strokeStyle = '#facc15';
            ctx.lineWidth = 2;
            ctx.beginPath(); ctx.arc(ux, uy, 12, 0, Math.PI * 2); ctx.stroke();
          }

          if (sub.role === 'A') {
            if (isLR) {
              ctx.fillStyle = isDone ? '#475569' : '#ef4444';
              ctx.strokeStyle = '#fef08a';
              ctx.lineWidth = 1.6;
              ctx.beginPath();
              ctx.moveTo(ux, uy - 8.5); ctx.lineTo(ux + 7.5, uy + 6.5); ctx.lineTo(ux - 7.5, uy + 6.5);
              ctx.closePath();
              ctx.fill(); ctx.stroke();
            } else {
              ctx.fillStyle = isDone ? '#475569' : sub.isRadar ? '#fb923c' : '#e879f9';
              ctx.strokeStyle = '#ffffff';
              ctx.lineWidth = 1.4;
              ctx.beginPath();
              ctx.moveTo(ux, uy - 7); ctx.lineTo(ux + 7, uy); ctx.lineTo(ux, uy + 7); ctx.lineTo(ux - 7, uy);
              ctx.closePath();
              ctx.fill(); ctx.stroke();
            }
          } else {
            ctx.fillStyle = isDone ? '#475569' : '#38bdf8';
            ctx.strokeStyle = '#ffffff';
            ctx.lineWidth = 1.5;
            ctx.beginPath(); ctx.arc(ux, uy, 6, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
          }
          ctx.restore();

          const parts = [sub.label];
          if (isDone) parts.push('✓ DONE');
          else if (willKill && dM !== null) parts.push(`✓ KILL ${Math.round(dM)}m`);
          else if (dM !== null && dM <= 1800) parts.push(`${Math.round(dM)}m`);
          const lblTxt = parts.join(' · ');
          ctx.font = '700 10px monospace';
          const tw = ctx.measureText(lblTxt).width + 8;
          const th = 16;

          let rdx = ux - padCx;
          let rdy = uy - padCy;
          const rlen = Math.hypot(rdx, rdy);
          if (rlen < 1) {
            rdx = 0;
            rdy = -1;
          } else {
            rdx /= rlen;
            rdy /= rlen;
          }
          const offsetDist = isAct ? 30 : 22;
          const bx = ux + rdx * offsetDist - (rdx < -0.25 ? tw : rdx > 0.25 ? 0 : tw / 2);
          const by = uy + rdy * offsetDist - th / 2;

          subLabels.push({
            ux,
            uy,
            bx,
            by,
            tw,
            th,
            txt: lblTxt,
            stroke: willKill ? '#34d399' : isAct ? '#facc15' : isDone ? '#64748b' : isLR ? '#ef4444' : sub.isRadar ? '#fb923c' : '#e879f9',
            fill: willKill ? '#6ee7b7' : isAct ? '#fef08a' : isDone ? '#94a3b8' : '#f8fafc',
            priority: isAct ? 100 : willKill ? 90 : isLR ? 82 : sub.isRadar ? 72 : isDone ? 20 : 50,
          });

          hits.push({
            x: ux,
            y: uy,
            r: 13,
            title: `${guidedTarget.lbl} — ${sub.label}`,
            subtitle: dM !== null ? `${Math.round(dM)} m from SPI` : `Offset (${Math.round(sub.dxM)}m E, ${Math.round(sub.dzM)}m N)`,
            body: isDone ? 'Tasked (click to re-select)' : 'Click/tap to lock POI Guidance onto this unit',
            targetKey: guidedTarget.key,
            subId: sub.id,
            worldX: sub.xKm,
            worldZ: sub.zKm,
          });
        }

        subLabels.sort((a, b) => b.priority - a.priority);
        const settledBoxes: { x0: number; y0: number; x1: number; y1: number }[] = [];
        for (const sl of subLabels) {
          let x = sl.bx;
          let y = sl.by;
          for (let iter = 0; iter < 12; iter++) {
            const hit = settledBoxes.find(
              (b) => x < b.x1 + 3 && x + sl.tw + 3 > b.x0 && y < b.y1 + 3 && y + sl.th + 3 > b.y0,
            );
            if (!hit) break;
            const pushUp = sl.uy <= (hit.y0 + hit.y1) / 2;
            y = pushUp ? hit.y0 - sl.th - 4 : hit.y1 + 4;
          }
          settledBoxes.push({ x0: x, y0: y, x1: x + sl.tw, y1: y + sl.th });

          const lx = Math.max(x, Math.min(x + sl.tw, sl.ux));
          const ly = Math.max(y, Math.min(y + sl.th, sl.uy));
          ctx.save();
          ctx.strokeStyle = sl.stroke;
          ctx.globalAlpha = 0.72;
          ctx.lineWidth = 1;
          ctx.beginPath(); ctx.moveTo(sl.ux, sl.uy); ctx.lineTo(lx, ly); ctx.stroke();
          ctx.globalAlpha = 1;
          ctx.fillStyle = 'rgba(4, 10, 20, 0.94)';
          ctx.strokeStyle = sl.stroke;
          ctx.lineWidth = 1.25;
          ctx.beginPath(); ctx.roundRect(x, y, sl.tw, sl.th, 4); ctx.fill(); ctx.stroke();
          ctx.font = '700 10px monospace';
          ctx.fillStyle = sl.fill;
          ctx.fillText(sl.txt, x + 4, y + 11);
          ctx.restore();
        }
      }
    }

    // 17. Precision POI True-Scale Bomb Splash Overlay & Correction Arrow (works both live & Sim POI!)
    if (poiGuide?.active && activePoiSub && activeSpiPos) {
      const [spix, spiy] = worldToScreen(activeSpiPos.xKm, activeSpiPos.zKm, vp);
      const [tx, ty] = worldToScreen(activePoiSub.xKm, activePoiSub.zKm, vp);
      const nudge = formatNudge(activeSpiPos.xKm, activeSpiPos.zKm, activePoiSub.xKm, activePoiSub.zKm);
      const inZone = nudge.distM <= activePoiLethalM;
      const isClose = nudge.distM <= activePoiLethalM * 2.1;
      const col = inZone ? '#34d399' : isClose ? '#facc15' : '#fb923c';

      const lethalPx = Math.max(6, kmToPx(activePoiLethalM / 1000, vp));
      const dmgPx = Math.max(10, kmToPx(activePoiWeapon.damageM / 1000, vp));

      ctx.save();
      // Outer damage radius (dashed)
      ctx.strokeStyle = inZone ? 'rgba(52, 211, 153, 0.55)' : 'rgba(250, 204, 21, 0.42)';
      ctx.lineWidth = 1.4;
      ctx.setLineDash([5, 4]);
      ctx.beginPath(); ctx.arc(spix, spiy, dmgPx, 0, Math.PI * 2); ctx.stroke();
      ctx.setLineDash([]);

      // Inner lethal blast zone (filled + solid)
      ctx.fillStyle = inZone ? 'rgba(52, 211, 153, 0.22)' : isClose ? 'rgba(250, 204, 21, 0.16)' : 'rgba(249, 115, 22, 0.14)';
      ctx.strokeStyle = col;
      ctx.lineWidth = 2.2;
      ctx.beginPath(); ctx.arc(spix, spiy, lethalPx, 0, Math.PI * 2); ctx.fill(); ctx.stroke();

      // Arrow vector FROM SPI TO active target radar
      const dx = tx - spix;
      const dy = ty - spiy;
      const pxLen = Math.hypot(dx, dy);
      if (pxLen >= 8) {
        ctx.strokeStyle = col;
        ctx.lineWidth = 2.2;
        ctx.beginPath(); ctx.moveTo(spix, spiy); ctx.lineTo(tx, ty); ctx.stroke();

        const ux = dx / pxLen;
        const uy = dy / pxLen;
        const headLen = 9;
        ctx.fillStyle = col;
        ctx.beginPath();
        ctx.moveTo(tx, ty);
        ctx.lineTo(tx - ux * headLen - uy * 5, ty - uy * headLen + ux * 5);
        ctx.lineTo(tx - ux * headLen + uy * 5, ty - uy * headLen - ux * 5);
        ctx.closePath();
        ctx.fill();
      }

      // Draw crisp crosshair on SPI (especially needed in Sim mode when live.spi is absent)
      const arm = 12;
      const gap = 4;
      ctx.strokeStyle = 'rgba(4, 8, 16, 0.9)';
      ctx.lineWidth = 3.8;
      ctx.beginPath();
      ctx.moveTo(spix, spiy - arm); ctx.lineTo(spix, spiy - gap);
      ctx.moveTo(spix, spiy + gap); ctx.lineTo(spix, spiy + arm);
      ctx.moveTo(spix - arm, spiy); ctx.lineTo(spix - gap, spiy);
      ctx.moveTo(spix + gap, spiy); ctx.lineTo(spix + arm, spiy);
      ctx.stroke();

      ctx.strokeStyle = col;
      ctx.lineWidth = 1.9;
      ctx.beginPath();
      ctx.moveTo(spix, spiy - arm); ctx.lineTo(spix, spiy - gap);
      ctx.moveTo(spix, spiy + gap); ctx.lineTo(spix, spiy + arm);
      ctx.moveTo(spix - arm, spiy); ctx.lineTo(spix - gap, spiy);
      ctx.moveTo(spix + gap, spiy); ctx.lineTo(spix + arm, spiy);
      ctx.stroke();

      // Floating midpoint callout pill
      const midTxt = inZone
        ? translate('✓ IN BLAST ({dist}m / {radius}m)', { dist: Math.round(nudge.distM), radius: activePoiLethalM })
        : translate('{arrow} MOVE {dist}m {dir}', { arrow: nudge.arrow, dist: Math.round(nudge.distM), dir: nudge.cardinal });
      ctx.font = '700 11px monospace';
      const mw = ctx.measureText(midTxt).width;
      const mx = (spix + tx) / 2;
      const my = (spiy + ty) / 2 - 14;
      ctx.fillStyle = 'rgba(4, 10, 20, 0.94)';
      ctx.strokeStyle = col;
      ctx.lineWidth = 1.5;
      ctx.beginPath(); ctx.roundRect(mx - mw / 2 - 7, my - 12, mw + 14, 20, 5); ctx.fill(); ctx.stroke();
      ctx.fillStyle = col;
      ctx.fillText(midTxt, mx - mw / 2, my + 2);
      ctx.restore();
    }

    // 18. Smart Physics Ruler Overlay (aircraft-aware speed + live LOS probe!)
    if (rulerCoords) {
      const [x0, y0] = worldToScreen(rulerCoords.x0, rulerCoords.z0, vp);
      const [x1, y1] = worldToScreen(rulerCoords.x1, rulerCoords.z1, vp);
      const distKm = Math.hypot(rulerCoords.x1 - rulerCoords.x0, rulerCoords.z1 - rulerCoords.z0);
      const deg = Math.round(compassHeading(rulerCoords.x1 - rulerCoords.x0, rulerCoords.z1 - rulerCoords.z0));
      const cruiseKmh = selectedAircraft?.cruiseSpeedKmh || 1000;
      const jetSec = Math.round((distKm / Math.max(cruiseKmh / 3600, 0.05)));

      const losColor =
        rulerProbe?.directLos === false ? '#f87171' : rulerProbe?.directLos === true ? '#34d399' : '#facc15';

      ctx.save();
      ctx.strokeStyle = losColor;
      ctx.lineWidth = 2.4;
      ctx.setLineDash([6, 4]);
      ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke();
      ctx.setLineDash([]);

      // Peak ridge marker if LOS blocked
      if (rulerProbe?.directLos === false && rulerProbe.peakXKm !== undefined && rulerProbe.peakZKm !== undefined) {
        const [pkx, pky] = worldToScreen(rulerProbe.peakXKm, rulerProbe.peakZKm, vp);
        ctx.fillStyle = '#ef4444';
        ctx.strokeStyle = '#fff';
        ctx.lineWidth = 1.4;
        ctx.beginPath(); ctx.moveTo(pkx, pky - 7); ctx.lineTo(pkx + 6, pky + 5); ctx.lineTo(pkx - 6, pky + 5); ctx.closePath();
        ctx.fill(); ctx.stroke();
      }

      ctx.fillStyle = losColor;
      ctx.beginPath(); ctx.arc(x0, y0, 4.5, 0, Math.PI * 2); ctx.arc(x1, y1, 4.5, 0, Math.PI * 2); ctx.fill();

      const parts = [
        `${distKm.toFixed(1)} km`,
        `${String(deg).padStart(3, '0')}°`,
        `${selectedAircraft ? selectedAircraft.shortName : 'Jet'} ~${jetSec}s`,
      ];
      if (rulerProbe) {
        if (rulerProbe.directLos === true) parts.push(translate('LOS CLEAR'));
        else if (rulerProbe.directLos === false) parts.push(translate('BLOCKED (Ridge {alt}m)', { alt: Math.round(rulerProbe.peakTerrainM ?? 0) }));
        parts.push(`${rulerProbe.shoradCrossings ?? 0} SHORAD`);
      }
      const label = parts.join(' · ');
      ctx.font = '700 11px monospace';
      const lw = ctx.measureText(label).width;
      const mx = Math.max(lw / 2 + 12, Math.min(size.w - lw / 2 - 12, (x0 + x1) / 2));
      const my = Math.max(40, Math.min(size.h - 46, (y0 + y1) / 2));
      ctx.fillStyle = 'rgba(8, 16, 28, 0.95)';
      ctx.strokeStyle = losColor;
      ctx.lineWidth = 1.4;
      ctx.beginPath(); ctx.roundRect(mx - lw / 2 - 8, my - 25, lw + 16, 22, 5); ctx.fill(); ctx.stroke();
      ctx.fillStyle = '#f8fafc';
      ctx.fillText(label, mx - lw / 2, my - 10);
      ctx.restore();
    }

    ctx.restore();
    hitsRef.current = hits;
  }, [language, ui, bundle, assets, size, dpr, assetTick, losCanvas, live, rulerCoords, rulerProbe, hoveredTargetKey, hovered, selectedAircraft, poiGuide, activePoiSub, activeSpiPos, activePoiLethalM, activePoiWeapon]);

  // Several finger movements can arrive before React redraws, so gestures work from the newest camera and move it once a frame.
  const latestCamera = () => pendingCameraRef.current ?? useTacStore.getState().ui.camera;
  const moveCamera = (cx: number, cz: number, zoom: number) => {
    pendingCameraRef.current = { cx, cz, zoom };
    if (cameraFrameRef.current !== 0) return;
    cameraFrameRef.current = window.requestAnimationFrame(() => {
      cameraFrameRef.current = 0;
      const next = pendingCameraRef.current;
      pendingCameraRef.current = null;
      if (next) setCamera(next.cx, next.cz, next.zoom);
    });
  };
  const zoomAround = (sx: number, sy: number, zoom: number) => {
    const [wx, wz] = screenToWorld(sx, sy, makeVp());
    const nextPxPerKm = ((Math.min(size.w, size.h) * 0.94) / Math.max(assets.spanKm, 1)) * zoom;
    moveCamera(wx - (sx - size.w / 2) / nextPxPerKm, wz + (sy - size.h / 2) / nextPxPerKm, zoom);
  };

  const makeVp = (): MapViewport => ({
    minKm: assets.minKm,
    spanKm: assets.spanKm,
    w: size.w,
    h: size.h,
    cam: latestCamera(),
  });

  const findHitAt = (sx: number, sy: number, extraR = 0): CanvasHitItem | null => {
    for (let i = hitsRef.current.length - 1; i >= 0; i--) {
      const h = hitsRef.current[i];
      if (Math.hypot(sx - h.x, sy - h.y) <= h.r + extraR) return h;
    }
    return null;
  };

  const cancelLongPress = () => {
    if (longPressTimerRef.current !== null) {
      window.clearTimeout(longPressTimerRef.current);
      longPressTimerRef.current = null;
    }
  };

  const handleWheel: React.WheelEventHandler<HTMLCanvasElement> = (e) => {
    e.preventDefault();
    setCtxMenu(null);
    const rect = e.currentTarget.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const factor = e.deltaY < 0 ? 1.18 : 1 / 1.18;
    const nextZoom = Math.max(1, Math.min(320, latestCamera().zoom * factor));
    if (poiGuide?.active && poiGuide.autoZoom) {
      setPoiGuideAutoZoom(false);
    }
    zoomAround(sx, sy, nextZoom);
  };

  const startPinchFromPointers = () => {
    const pts = Array.from(pointersRef.current.values());
    if (pts.length < 2) return;
    const p0 = pts[0];
    const p1 = pts[1];
    const dist = Math.max(10, Math.hypot(p1.x - p0.x, p1.y - p0.y));
    const midX = (p0.x + p1.x) / 2;
    const midY = (p0.y + p1.y) / 2;
    const [anchorWx, anchorWz] = screenToWorld(midX, midY, makeVp());
    pinchRef.current = {
      startDist: dist,
      startZoom: latestCamera().zoom,
      anchorWx,
      anchorWz,
    };
    dragRef.current.mode = null;
    cancelLongPress();
    if (ui.layers.liveFollowPlayer) toggleLayer('liveFollowPlayer', false);
    if (poiGuide?.active && poiGuide.autoZoom) setPoiGuideAutoZoom(false);
  };

  const handlePointerDown: React.PointerEventHandler<HTMLCanvasElement> = (e) => {
    if (e.pointerType === 'mouse' && e.button === 2) return; // handled by onContextMenu
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      // Ignore capture errors on synthetic events
    }
    setCtxMenu(null);
    longPressFiredRef.current = false;
    lastPointerTypeRef.current = e.pointerType;

    const rect = e.currentTarget.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    pointersRef.current.set(e.pointerId, { x: sx, y: sy });

    if (pointersRef.current.size === 2) {
      startPinchFromPointers();
      return;
    }
    if (pointersRef.current.size > 2) return;

    const cam = latestCamera();
    if (e.shiftKey || rulerMode) {
      const [wx, wz] = screenToWorld(sx, sy, makeVp());
      dragRef.current = { mode: 'ruler', startX: sx, startY: sy, startCx: wx, startCz: wz, moved: false };
      setRulerCoords({ x0: wx, z0: wz, x1: wx, z1: wz });
    } else {
      dragRef.current = { mode: 'pan', startX: sx, startY: sy, startCx: cam.cx, startCz: cam.cz, moved: false };
      if (e.pointerType === 'touch') {
        cancelLongPress();
        longPressTimerRef.current = window.setTimeout(() => {
          longPressTimerRef.current = null;
          if (pointersRef.current.size !== 1 || dragRef.current.moved) return;
          longPressFiredRef.current = true;
          dragRef.current.mode = null;
          const [wx, wz] = screenToWorld(sx, sy, makeVp());
          const found = findHitAt(sx, sy, 12);
          setCtxMenu({
            sx,
            sy,
            wx: found?.worldX ?? wx,
            wz: found?.worldZ ?? wz,
            targetKey: found?.targetKey,
            targetLabel: found?.title,
            afId: found?.afId,
          });
        }, 450);
      }
    }
  };

  const handlePointerMove: React.PointerEventHandler<HTMLCanvasElement> = (e) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const isTouch = e.pointerType === 'touch';

    if (pointersRef.current.has(e.pointerId)) {
      pointersRef.current.set(e.pointerId, { x: sx, y: sy });
    }

    // 2-finger pinch + pan anchored at midpoint
    if (pointersRef.current.size >= 2 && pinchRef.current) {
      const pts = Array.from(pointersRef.current.values());
      const p0 = pts[0];
      const p1 = pts[1];
      const dist = Math.max(10, Math.hypot(p1.x - p0.x, p1.y - p0.y));
      const midX = (p0.x + p1.x) / 2;
      const midY = (p0.y + p1.y) / 2;
      const nextZoom = Math.max(1, Math.min(320, pinchRef.current.startZoom * (dist / pinchRef.current.startDist)));
      const baseScale = (Math.min(size.w, size.h) * 0.94) / Math.max(assets.spanKm, 1);
      const nextPxPerKm = baseScale * nextZoom;
      moveCamera(
        pinchRef.current.anchorWx - (midX - size.w / 2) / nextPxPerKm,
        pinchRef.current.anchorWz + (midY - size.h / 2) / nextPxPerKm,
        nextZoom,
      );
      return;
    }

    const [wx, wz] = screenToWorld(sx, sy, makeVp());
    if (!isTouch || pointersRef.current.size === 1) {
      setCursorWorld({ x: wx, z: wz });
    }

    // Debounced live cursor elevation (skip during active touch drag)
    if (!isTouch) {
      if (cursorProbeTimerRef.current !== null) window.clearTimeout(cursorProbeTimerRef.current);
      cursorProbeTimerRef.current = window.setTimeout(() => {
        void probeMapPhysics({
          mapId: ui.mapId,
          mirror: ui.mirror,
          myTeam: ui.myTeam,
          altM: ui.layers.losAltM || 1500,
          x: wx,
          z: wz,
          killedIds: ui.killedIds,
        }).then((res) => {
          if (res) setCursorElevM(res.elevM);
        });
      }, 140);
    }

    const d = dragRef.current;
    if (d.mode === 'ruler') {
      d.moved = true;
      cancelLongPress();
      setRulerCoords({ x0: d.startCx, z0: d.startCz, x1: wx, z1: wz });
      return;
    }
    if (d.mode === 'pan') {
      const dx = sx - d.startX;
      const dy = sy - d.startY;
      const threshold = isTouch ? 10 : 3;
      if (!d.moved && Math.hypot(dx, dy) > threshold) {
        d.moved = true;
        cancelLongPress();
        if (ui.layers.liveFollowPlayer) {
          toggleLayer('liveFollowPlayer', false);
        }
        if (poiGuide?.active && poiGuide.autoZoom) {
          setPoiGuideAutoZoom(false);
        }
        if (isTouch) {
          // Start the pan from here so the map doesn't jump by the distance that was needed to tell a drag from a tap.
          d.startX = sx;
          d.startY = sy;
          return;
        }
      }
      if (d.moved || !isTouch) {
        const baseScale = (Math.min(size.w, size.h) * 0.94) / Math.max(assets.spanKm, 1);
        const { zoom } = latestCamera();
        const pxPerKm = baseScale * zoom;
        moveCamera(d.startCx - dx / pxPerKm, d.startCz + dy / pxPerKm, zoom);
      }
      return;
    }

    if (!isTouch) {
      const found = findHitAt(sx, sy);
      setHovered(found ? { x: sx, y: sy, item: found } : null);
      setHoveredTargetKey(found?.targetKey ?? null);
    }
  };

  const handlePointerUp: React.PointerEventHandler<HTMLCanvasElement> = (e) => {
    cancelLongPress();
    const isTouch = e.pointerType === 'touch';
    pointersRef.current.delete(e.pointerId);
    if (pointersRef.current.size >= 2) {
      // A third finger lifted: restart the pinch from the two that are left
      startPinchFromPointers();
      return;
    }
    pinchRef.current = null;
    if (pointersRef.current.size > 0) {
      // Transition cleanly back to 1-finger pan if another finger remains down
      setCursorWorld(null);
      const rem = Array.from(pointersRef.current.values())[0];
      dragRef.current = {
        mode: 'pan',
        startX: rem.x,
        startY: rem.y,
        startCx: latestCamera().cx,
        startCz: latestCamera().cz,
        moved: true,
      };
      return;
    }

    const d = dragRef.current;
    const wasClick = d.mode === 'pan' && !d.moved && !longPressFiredRef.current;
    dragRef.current.mode = null;

    if (wasClick) {
      const rect = e.currentTarget.getBoundingClientRect();
      const sx = e.clientX - rect.left;
      const sy = e.clientY - rect.top;
      const found = findHitAt(sx, sy, isTouch ? 10 : 0);

      // Touch double-tap zoom
      if (isTouch) {
        const now = Date.now();
        const prevTap = lastTouchTapRef.current;
        if (prevTap && now - prevTap.t < 320 && Math.hypot(sx - prevTap.x, sy - prevTap.y) < 28) {
          lastTouchTapRef.current = null;
          if (found?.worldX !== undefined && found?.worldZ !== undefined) {
            if (found.targetKey) selectTarget(found.targetKey);
            setCamera(found.worldX, found.worldZ, 24);
            if (!phone) {
              setInspectorTab('inspect');
              if (!drawerOpen) setDrawerOpen(true);
            }
            return;
          }
          zoomAround(sx, sy, Math.min(140, latestCamera().zoom * 2.2));
          return;
        }
        lastTouchTapRef.current = { t: now, x: sx, y: sy };
      }

      // Clicking a sub-unit inside active POI Guidance locks onto it immediately
      if (found?.subId && poiGuide?.active) {
        setPoiGuideSub(found.subId);
        return;
      }

      // In offline/non-NE Sim POI rehearsal mode, left-click anywhere places the simulated POI crosshair!
      if (poiGuide?.active && !(live.inMatch && live.spi) && poiGuide.simSpi !== undefined) {
        const [wx, wz] = screenToWorld(sx, sy, makeVp());
        setPoiGuideSimSpi({ xKm: wx, zKm: wz });
        if (!poiGuide.autoZoom) setPoiGuideAutoZoom(true);
        return;
      }

      // On a phone the full inspector would cover the map, so a tap shows a small card that can open it
      if (phone && !found?.shape) {
        setTapCard(found);
        if (found?.targetKey) selectTarget(found.targetKey);
        else if (found?.afId) selectAirfield(found.afId);
        return;
      }

      if (found) {
        if (found.targetKey) {
          selectTarget(found.targetKey);
          setInspectorTab('inspect');
          if (!drawerOpen) setDrawerOpen(true);
        } else if (found.afId) {
          selectAirfield(found.afId);
          setInspectorTab('inspect');
          if (!drawerOpen) setDrawerOpen(true);
        } else if (found.shape) {
          if (found.timestampSec !== undefined) {
            setReplayControl({ currentTimeSec: found.timestampSec, playing: false });
            setView('replay');
          } else if (found.shape.jumpOnClick && found.worldX !== undefined && found.worldZ !== undefined) {
            setCamera(found.worldX, found.worldZ, Math.max(4, ui.camera.zoom));
          }
        }
      }
    }
  };

  const handlePointerCancel: React.PointerEventHandler<HTMLCanvasElement> = (e) => {
    cancelLongPress();
    pointersRef.current.delete(e.pointerId);
    if (pointersRef.current.size < 2) pinchRef.current = null;
    if (pointersRef.current.size === 0) dragRef.current.mode = null;
  };

  const handleDoubleClick: React.MouseEventHandler<HTMLCanvasElement> = (e) => {
    if (lastPointerTypeRef.current === 'touch') return; // Safari also sends this after a double tap, which is already handled
    const rect = e.currentTarget.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const found = findHitAt(sx, sy);
    if (found?.worldX !== undefined && found?.worldZ !== undefined) {
      if (found.targetKey) selectTarget(found.targetKey);
      setCamera(found.worldX, found.worldZ, 24);
      setInspectorTab('inspect');
      if (!drawerOpen) setDrawerOpen(true);
      return;
    }
    const [wx, wz] = screenToWorld(sx, sy, makeVp());
    setCamera(wx, wz, Math.min(140, ui.camera.zoom * 2.2));
  };

  const handleContextMenu: React.MouseEventHandler<HTMLCanvasElement> = (e) => {
    e.preventDefault();
    const rect = e.currentTarget.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const [wx, wz] = screenToWorld(sx, sy, makeVp());
    const found = findHitAt(sx, sy);
    setCtxMenu({
      sx,
      sy,
      wx: found?.worldX ?? wx,
      wz: found?.worldZ ?? wz,
      targetKey: found?.targetKey,
      targetLabel: found?.title,
      afId: found?.afId,
    });
  };

  const cursorGrid = cursorWorld
    ? formatGridKeypad(cursorWorld.x, cursorWorld.z, assets.minKm, assets.spanKm)
    : null;
  const pxPerKm = ((Math.min(size.w, size.h) * 0.94) / Math.max(assets.spanKm, 1)) * ui.camera.zoom;
  const scaleBar = pickScaleBarKm(pxPerKm);
  const killedSet = new Set(ui.killedIds);

  const quickLayers: { key: keyof typeof ui.layers; label: string; hotkey?: string }[] = [
    { key: 'rings', label: translate('Rings'), hotkey: 'S' },
    { key: 'topo', label: translate('Topo'), hotkey: 'T' },
    { key: 'roads', label: translate('Roads') },
    { key: 'grid', label: translate('Grid'), hotkey: 'G' },
    { key: 'ships', label: translate('Ships') },
    { key: 'convoys', label: translate('Convoys') },
    { key: 'friendly', label: translate('Friendly') },
  ];

  return (
    <div
      ref={containerRef}
      className="relative flex-1 h-full overflow-hidden select-none"
      style={{ backgroundColor: 'var(--canvas-bg)' }}
    >
      <canvas
        ref={canvasRef}
        className={`w-full h-full block touch-canvas ${rulerMode ? 'cursor-crosshair' : 'cursor-grab active:cursor-grabbing'}`}
        onWheel={handleWheel}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        onPointerCancel={handlePointerCancel}
        onLostPointerCapture={handlePointerCancel}
        onDoubleClick={handleDoubleClick}
        onContextMenu={handleContextMenu}
        onMouseLeave={() => {
          setHovered(null);
          setHoveredTargetKey(null);
        }}
      />

      {/* Top-Left Floating Integrated Map Bar */}
      <div className="phone-map-top absolute top-3 left-3 flex flex-col gap-1.5 pointer-events-none z-10 max-w-[calc(100%-240px)]">
        <div
          className="touch-bar flex flex-wrap items-center gap-1.5 px-2 py-1.5 rounded-lg border backdrop-blur-md text-xs pointer-events-auto shadow-lg"
          style={{
            backgroundColor: 'var(--glass)',
            borderColor: 'var(--border-strong)',
            color: '#e2e8f0',
          }}
        >
          <select
            value={ui.mapId}
            onChange={(e) => setMap(e.target.value, ui.mirror, ui.myTeam)}
            className="px-2 py-1 rounded border text-xs font-bold outline-none cursor-pointer"
            style={{
              backgroundColor: 'rgba(15, 23, 42, 0.9)',
              borderColor: 'var(--border-strong)',
              color: '#f8fafc',
            }}
          >
            {MAPS.map((m) => (
              <option key={m.id} value={m.id}>{translate(m.label)}</option>
            ))}
            {(ui.mapId === 'live_wt' || (live.inMatch && live.detectedMapId === 'live_wt')) && (
              <option value="live_wt">{translate('Live WT Map (8111)')}</option>
            )}
          </select>

          <button
            onClick={() => setMap(ui.mapId, !ui.mirror, ui.myTeam)}
            className="px-2 py-1 rounded border text-[11px] font-bold cursor-pointer hover:brightness-110"
            style={{
              backgroundColor: ui.mirror ? 'rgba(56, 189, 248, 0.18)' : 'rgba(15, 23, 42, 0.9)',
              borderColor: ui.mirror ? '#38bdf8' : 'var(--border)',
              color: ui.mirror ? '#7dd3fc' : '#94a3b8',
            }}
          >
            {ui.mirror ? translate('Mirror') : translate('Std')}
          </button>

          <div className="flex rounded border overflow-hidden text-[11px] font-bold" style={{ borderColor: 'var(--border)' }}>
            <button
              onClick={() => setMap(ui.mapId, ui.mirror, 2)}
              className="px-2 py-1 cursor-pointer transition"
              style={{
                backgroundColor: ui.myTeam === 2 ? 'rgba(56, 189, 248, 0.25)' : 'rgba(15, 23, 42, 0.8)',
                color: ui.myTeam === 2 ? '#38bdf8' : '#64748b',
              }}
            >
              {translate('BLU')}
            </button>
            <button
              onClick={() => setMap(ui.mapId, ui.mirror, 1)}
              className="px-2 py-1 cursor-pointer transition"
              style={{
                backgroundColor: ui.myTeam === 1 ? 'rgba(248, 113, 113, 0.25)' : 'rgba(15, 23, 42, 0.8)',
                color: ui.myTeam === 1 ? '#f87171' : '#64748b',
              }}
            >
              {translate('RED')}
            </button>
          </div>

          {!isLiveWTMode && bundle?.dataVersion && (
            <span
              title={translate('Nuclear Escalation map dataset version')}
              className="hidden sm:inline-block px-1.5 py-0.5 rounded border text-[10px] font-mono-tac"
              style={{
                backgroundColor: 'rgba(15, 23, 42, 0.85)',
                borderColor: 'var(--border)',
                color: 'var(--muted)',
              }}
            >
              v{bundle.dataVersion}
            </span>
          )}

          {live.inMatch && live.detectedMapId && (live.detectedMapId !== ui.mapId || (live.detectedMapId !== 'live_wt' && (Boolean(live.detectedMirror) !== ui.mirror || (live.detectedMyTeam && live.detectedMyTeam !== ui.myTeam)))) && (
            <button
              onClick={() => setMap(live.detectedMapId!, Boolean(live.detectedMirror), live.detectedMyTeam || ui.myTeam)}
              title={translate('Switch tactical map, mirror, and team to match your live War Thunder battle')}
              className="px-2 py-1 rounded border text-[11px] font-bold cursor-pointer hover:brightness-110"
              style={{
                backgroundColor: 'rgba(16, 185, 129, 0.2)',
                borderColor: '#34d399',
                color: '#6ee7b7',
              }}
            >
              {translate('Sync:')} {live.detectedMapName || live.detectedMapId}
            </button>
          )}

          <button
            onClick={() => setDrawerOpen(!drawerOpen)}
            title={drawerOpen ? translate('Hide Inspector Panel') : translate('Show Inspector Panel')}
            className="phone:-order-1 flex items-center gap-1 px-2 py-1 rounded border text-[11px] font-semibold cursor-pointer hover:brightness-110"
            style={{
              backgroundColor: drawerOpen ? 'rgba(15, 23, 42, 0.9)' : 'var(--accent-soft)',
              borderColor: drawerOpen ? 'var(--border)' : 'var(--accent)',
              color: drawerOpen ? '#cbd5e1' : 'var(--accent)',
            }}
          >
            {drawerOpen ? <PanelRightClose className="w-3.5 h-3.5" /> : <PanelRightOpen className="w-3.5 h-3.5" />}
            <span className="hidden sm:inline">{drawerOpen ? translate('Hide') : translate('Panel')}</span>
          </button>

          {!isLiveWTMode && bundle && samCountsSummary.total > 0 && (
            <button
              onClick={() => setSamBoardOpen(!samBoardOpen)}
              title={translate('Toggle Enemy SAM Liveness & Quick POI Guidance Board')}
              className="phone:-order-2 flex items-center gap-1 px-2 py-1 rounded border text-[11px] font-bold font-mono-tac cursor-pointer hover:brightness-110"
              style={{
                backgroundColor: samBoardOpen
                  ? 'rgba(239, 68, 68, 0.25)'
                  : samCountsSummary.hot > 0
                    ? 'rgba(239, 68, 68, 0.16)'
                    : 'rgba(15, 23, 42, 0.9)',
                borderColor: samCountsSummary.hot > 0 ? '#ef4444' : samBoardOpen ? '#facc15' : 'var(--border-strong)',
                color: samCountsSummary.hot > 0 ? '#fecaca' : '#e2e8f0',
              }}
            >
              <ShieldAlert className="w-3.5 h-3.5 text-red-400" />
              <span>
                {translate('SAMs:')}{samCountsSummary.alive + samCountsSummary.hot}/{samCountsSummary.total}
                {samCountsSummary.hot > 0 ? ` · ${samCountsSummary.hot}H` : ''}
                {samCountsSummary.dead > 0 ? ` · ${samCountsSummary.dead}D` : ''}
              </span>
            </button>
          )}
          {!isLiveWTMode && samCountsSummary.locked > 0 && (
            <button
              onClick={() => {
                if (samCountsSummary.firstLockedKey) {
                  startPoiGuide(samCountsSummary.firstLockedKey);
                } else {
                  setSamBoardOpen(true);
                }
              }}
              title="Enemy SAM pads whose exact radar coordinates are LOCKED — Click to launch pinpoint Guide POI!"
              className="phone:-order-3 flex items-center gap-1 px-2 py-1 rounded border text-[11px] font-extrabold font-mono-tac cursor-pointer hover:brightness-125 animate-pulse"
              style={{
                backgroundColor: 'rgba(16, 185, 129, 0.24)',
                borderColor: '#34d399',
                color: '#6ee7b7',
                boxShadow: '0 0 12px rgba(52, 211, 153, 0.35)',
              }}
            >
              <Compass className="w-3.5 h-3.5 text-emerald-300" />
              <span>{samCountsSummary.locked} LOCKED</span>
            </button>
          )}
        </div>

        {/* Toggleable Floating Enemy SAM Liveness Board */}
        {!isLiveWTMode && bundle && <SamStatusBoard bundle={bundle} />}

        {/* Live 8111 AWACS Telemetry & Threat Strip (only visible when in-match) */}
        {live.inMatch && ui.layers.live8111 && (
          <div
            className="touch-bar flex flex-wrap items-center gap-1.5 px-2.5 py-1.5 rounded-lg border backdrop-blur-md text-[10px] font-mono-tac pointer-events-auto shadow-lg w-fit"
            style={{ backgroundColor: 'var(--glass-strong)', borderColor: '#34d399', color: '#e2e8f0' }}
          >
            <span className="inline-flex items-center gap-1 text-emerald-300 font-bold">
              <i className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse inline-block" />
              {live.detectedMapName || translate('LIVE')}
            </span>
            {live.playerCraft && (
              <span className="px-1.5 py-0.5 rounded bg-slate-800/90 border border-slate-700 text-sky-300 font-bold uppercase">
                {live.playerCraft.replace(/_/g, '-')}
              </span>
            )}
            <span className="text-slate-600">|</span>
            <span className="text-cyan-300 font-bold">{Math.round(live.altM)}m</span>
            <span className="text-emerald-300">M{live.mach.toFixed(2)}</span>
            <span className="text-amber-300">{String(Math.round(live.headingDeg || 0)).padStart(3, '0')}°</span>
            {live.fuelKg > 0 && <span className="text-slate-300">{Math.round(live.fuelKg)}kg</span>}

            {live.spi && (() => {
              const spi = live.spi!;
              const col = spi.quality === 'dead_on' ? '#34d399' : spi.quality === 'close' ? '#facc15' : spi.quality === 'offset' ? '#fb923c' : '#38bdf8';
              const bg = spi.quality === 'dead_on' ? 'rgba(16,185,129,0.2)' : spi.quality === 'close' ? 'rgba(250,204,21,0.18)' : 'rgba(249,115,22,0.18)';
              const focusX = (typeof spi.subXKm === 'number' && spi.subXKm !== 0) ? spi.subXKm : (spi.targetXKm || spi.xKm);
              const focusZ = (typeof spi.subZKm === 'number' && spi.subZKm !== 0) ? spi.subZKm : (spi.targetZKm || spi.zKm);
              const label = spi.targetLabel && spi.distM <= 1500
                ? `SPI ${spi.targetLabel}${spi.subLabel ? ` ${spi.subLabel}` : ''} · ${Math.round(spi.distM)}m ${spi.bearingCard || ''}`
                : `SPI ${spi.grid || ''}`;
              return (
                <button
                  onClick={() => {
                    if (spi.targetKey) selectTarget(spi.targetKey);
                    setCamera(focusX, focusZ, spi.targetKey && spi.distM <= 1500 ? 24 : Math.max(ui.camera.zoom, 6));
                  }}
                  title={translate('Click to zoom directly onto your live SPI / 24× SAM Pad Blueprint')}
                  className="px-1.5 py-0.5 rounded border font-bold cursor-pointer hover:brightness-125"
                  style={{ backgroundColor: bg, borderColor: col, color: col }}
                >
                  {label} [24×]
                </button>
              );
            })()}

            {live.hotSams && Object.keys(live.hotSams).length > 0 && (() => {
              const hotList = Object.values(live.hotSams!).sort((a, b) => (b.kills * 10 + b.intercepts) - (a.kills * 10 + a.intercepts));
              const top = hotList[0];
              if (!top) return null;
              return (
                <button
                  onClick={() => {
                    selectTarget(top.siteKey);
                    setCamera(top.xKm, top.zKm, Math.max(ui.camera.zoom, 6));
                  }}
                  title={translate('Confirmed active enemy SAMs ({count} hot) — Click to focus {site}', { count: hotList.length, site: top.siteLabel })}
                  className="px-1.5 py-0.5 rounded border font-bold cursor-pointer hover:brightness-125"
                  style={{ backgroundColor: 'rgba(239,68,68,0.22)', borderColor: '#ef4444', color: '#fecaca' }}
                >
                  {translate('HOT')} {top.siteLabel} {top.kills > 0 ? `☠${top.kills}` : `⚡${top.intercepts}`}{hotList.length > 1 ? ` +${hotList.length - 1}` : ''}
                </button>
              );
            })()}

            {live.nearestBandit && (
              <button
                onClick={() => setCamera(live.nearestBandit!.xKm, live.nearestBandit!.zKm, Math.max(ui.camera.zoom, 2.5))}
                title={translate('Click to snap camera to nearest enemy aircraft')}
                className="px-1.5 py-0.5 rounded border font-bold cursor-pointer hover:brightness-125"
                style={{ backgroundColor: 'rgba(255,46,151,0.2)', borderColor: '#ff2e97', color: '#fbcfe8' }}
              >
                {translate('BANDIT')} {String(Math.round(live.nearestBandit.bearingDeg)).padStart(3, '0')}°/{live.nearestBandit.rangeKm.toFixed(1)}k
              </button>
            )}

            <span className="text-slate-600">|</span>
            {[
              { k: 'air', lbl: translate('AIR'), count: live.enemyCounts?.air ?? 0, col: '#ff2e97', on: true, click: undefined },
              { k: 'aa', lbl: 'AA', count: (live.enemyCounts?.aa ?? 0) + (live.enemyCounts?.radar ?? 0), col: '#ef4444', on: ui.layers.liveShowAA !== false, click: () => toggleLayer('liveShowAA', ui.layers.liveShowAA === false) },
              { k: 'ship', lbl: translate('SHIP'), count: live.enemyCounts?.ship ?? 0, col: '#ff3b6b', on: ui.layers.liveShowShips !== false, click: () => toggleLayer('liveShowShips', ui.layers.liveShowShips === false) },
              { k: 'wh', lbl: 'WH', count: live.enemyCounts?.warehouse ?? 0, col: '#facc15', on: ui.layers.liveShowWarehouses !== false, click: () => toggleLayer('liveShowWarehouses', ui.layers.liveShowWarehouses === false) },
              { k: 'str', lbl: translate('STR'), count: live.enemyCounts?.stronghold ?? 0, col: '#f43f5e', on: ui.layers.liveShowStrongholds !== false, click: () => toggleLayer('liveShowStrongholds', ui.layers.liveShowStrongholds === false) },
              { k: 'arm', lbl: translate('ARM'), count: live.enemyCounts?.armor ?? 0, col: '#ea580c', on: ui.layers.liveShowArmor !== false, click: () => toggleLayer('liveShowArmor', ui.layers.liveShowArmor === false) },
            ]
              .filter((b) => b.count > 0)
              .map((b) => (
                <button
                  key={b.k}
                  onClick={b.click}
                  className="px-1.5 py-0.5 rounded border cursor-pointer font-bold"
                  style={{
                    backgroundColor: b.on ? 'rgba(15,23,42,0.85)' : 'transparent',
                    borderColor: b.on ? b.col : 'rgba(100,116,139,0.4)',
                    color: b.on ? b.col : '#64748b',
                  }}
                >
                  {b.lbl}:{b.count}
                </button>
              ))}

            <span className="text-slate-600">|</span>
            <button
              onClick={() => toggleLayer('liveFollowPlayer', !ui.layers.liveFollowPlayer)}
              className="phone:-order-1 px-1.5 py-0.5 rounded border cursor-pointer font-bold"
              style={{
                backgroundColor: ui.layers.liveFollowPlayer ? 'rgba(57,255,136,0.2)' : 'transparent',
                borderColor: ui.layers.liveFollowPlayer ? '#39ff88' : 'var(--border)',
                color: ui.layers.liveFollowPlayer ? '#39ff88' : '#94a3b8',
              }}
              title={translate('Toggle Follow Ownship Camera (F)')}
            >
              {translate('Follow F')}
            </button>
            <button
              onClick={() => toggleLayer('liveOwnshipRings', ui.layers.liveOwnshipRings === false)}
              className="px-1.5 py-0.5 rounded border cursor-pointer font-bold"
              style={{
                backgroundColor: ui.layers.liveOwnshipRings !== false ? 'rgba(56,189,248,0.18)' : 'transparent',
                borderColor: ui.layers.liveOwnshipRings !== false ? '#38bdf8' : 'var(--border)',
                color: ui.layers.liveOwnshipRings !== false ? '#bae6fd' : '#64748b',
              }}
            >
              {translate('Rings')}
            </button>
            <button
              onClick={() => toggleLayer('liveAutoSync', ui.layers.liveAutoSync === false)}
              className="px-1.5 py-0.5 rounded border cursor-pointer font-bold"
              style={{
                backgroundColor: ui.layers.liveAutoSync !== false ? 'rgba(52,211,153,0.18)' : 'transparent',
                borderColor: ui.layers.liveAutoSync !== false ? '#34d399' : 'var(--border)',
                color: ui.layers.liveAutoSync !== false ? '#6ee7b7' : '#64748b',
              }}
              title={translate('Auto-switch map, mirror, and team from live 8111')}
            >
              {translate('Auto')}
            </button>
          </div>
        )}

        {/* Active External-AI Route Pill (only shown when AI published a route) */}
        {ui.activePlan && (
          <div
            className="touch-bar inline-flex items-center gap-2 px-2.5 py-1 rounded-lg border backdrop-blur-md text-[11px] pointer-events-auto shadow-lg flex-wrap w-fit"
            style={{
              backgroundColor: 'rgba(8, 16, 28, 0.9)',
              borderColor: ui.layers.route === false ? 'var(--border)' : '#34d399',
              color: '#e2e8f0',
            }}
          >
            <span className="px-1.5 py-0.2 rounded bg-emerald-500/20 text-emerald-300 font-bold text-[9px] uppercase">
              {ui.activePlan.author ? translate('AI Route') : translate('Route')}
            </span>
            <span
              className="font-mono-tac truncate max-w-[260px]"
              style={{
                color: ui.layers.route === false ? '#94a3b8' : '#a7f3d0',
                textDecoration: ui.layers.route === false ? 'line-through' : 'none',
              }}
            >
              {ui.activePlan.title} · {ui.activePlan.launchGrid}
            </span>
            <button
              onClick={() => toggleLayer('route')}
              className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[10px] cursor-pointer hover:brightness-110"
              style={{ backgroundColor: 'rgba(15,23,42,0.85)', borderColor: 'var(--border-strong)', color: '#38bdf8' }}
            >
              {ui.layers.route === false ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
              <span>{ui.layers.route === false ? translate('Show') : translate('Hide')}</span>
            </button>
            <button
              onClick={() => clearPlan()}
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded border text-[10px] cursor-pointer hover:brightness-110"
              style={{ backgroundColor: 'rgba(127,29,29,0.45)', borderColor: 'rgba(248,113,113,0.5)', color: '#fca5a5' }}
            >
              <X className="w-3 h-3" />
              <span>{translate('Clear')}</span>
            </button>
          </div>
        )}
      </div>

      {/* Top-Right Tactical Tool Strip */}
      <div className={`phone-map-tools absolute top-3 right-3 flex items-center gap-1.5 z-10 ${phoneSheetOpen ? 'hidden' : ''}`}>
        <button
          onClick={() => {
            if (rulerMode) {
              setRulerMode(false);
              setRulerCoords(null);
              setRulerProbe(null);
            } else {
              setRulerMode(true);
            }
          }}
          title={translate('Physics Ruler & LOS Probe (R or Shift+Drag)')}
          className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border text-xs font-semibold cursor-pointer backdrop-blur-md shadow"
          style={{
            backgroundColor: rulerMode ? 'rgba(250, 204, 21, 0.22)' : 'rgba(8, 16, 28, 0.88)',
            borderColor: rulerMode ? '#facc15' : 'var(--border-strong)',
            color: rulerMode ? '#fef08a' : '#e2e8f0',
          }}
        >
          <Ruler className="w-3.5 h-3.5" />
          <span className="hidden md:inline phone:hidden">{translate('Ruler')}</span>
        </button>

        {rulerCoords && (
          <button
            onClick={() => { setRulerCoords(null); setRulerProbe(null); }}
            className="px-2 py-1.5 rounded-lg border text-xs cursor-pointer backdrop-blur-md"
            style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#fef08a' }}
          >
            {translate('Clear')}
          </button>
        )}

        <button
          onClick={() => setCamera(ui.camera.cx, ui.camera.cz, Math.min(320, ui.camera.zoom * 1.4))}
          title={translate('Zoom In (+)')}
          className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
          style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
        >
          <ZoomIn className="w-4 h-4" />
        </button>
        <button
          onClick={() => setCamera(ui.camera.cx, ui.camera.cz, Math.max(1, ui.camera.zoom / 1.4))}
          title={translate('Zoom Out (-)')}
          className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
          style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
        >
          <ZoomOut className="w-4 h-4" />
        </button>
        <button
          onClick={() => setCamera(0, 0, 1.05)}
          title={translate('Fit Full Map (0)')}
          className="p-1.5 rounded-lg border cursor-pointer backdrop-blur-md"
          style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
        >
          <RotateCcw className="w-4 h-4" />
        </button>
        {ui.camera.zoom < 14 && ui.selectedTargetKey && (
          <button
            onClick={() => {
              const rawAf = ui.selectedTargetKey!.startsWith('af:') ? ui.selectedTargetKey!.slice(3) : ui.selectedTargetKey!;
              const s =
                bundle?.sams?.find((x) => x.key === ui.selectedTargetKey) ??
                bundle?.bases?.find((x) => x.key === ui.selectedTargetKey) ??
                bundle?.aews?.find((x) => x.key === ui.selectedTargetKey) ??
                bundle?.airfields?.find((x) => x.id === rawAf);
              if (s) setCamera(s.x, s.z, 24);
            }}
            title={translate('Zoom to Pad Blueprint (24×)')}
            className="flex items-center gap-1 px-2 py-1.5 rounded-lg border text-xs font-semibold cursor-pointer backdrop-blur-md"
            style={{ backgroundColor: 'rgba(8, 16, 28, 0.88)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
          >
            <Maximize2 className="w-3.5 h-3.5" />
            <span>24×</span>
          </button>
        )}
      </div>

      {/* Bottom-Left Quick Layer & Threat LOS Dock + Scale Bar */}
      <div className={`phone-map-dock absolute bottom-12 left-3 right-3 flex flex-wrap items-end justify-between gap-2 pointer-events-none z-10 ${phoneSheetOpen ? 'hidden' : ''}`}>
        <div className="flex flex-col gap-1.5 pointer-events-auto phone:w-full phone:pointer-events-none">
          {/* Expanded Threat LOS Altitude Pills & Color Key */}
          {ui.layers.los && (
            <div
              className="touch-bar phone-los-bar phone:pointer-events-auto flex flex-wrap items-center gap-1.5 px-2.5 py-1.5 rounded-lg border backdrop-blur-md text-[10px] font-mono-tac shadow-lg w-fit"
              style={{ backgroundColor: 'rgba(8, 16, 28, 0.92)', borderColor: '#f97316', color: '#e2e8f0' }}
            >
              <span className="text-orange-300 font-bold uppercase mr-0.5">
                {loadingLos ? translate('LOS...') : translate('LOS Alt:')}
              </span>
              {LOS_ALT_PRESETS.map((p) => {
                const active = Math.round(ui.layers.losAltM) === p.m;
                return (
                  <button
                    key={p.m}
                    onClick={() => toggleLayer('losAltM', p.m)}
                    className="px-1.5 py-0.5 rounded border cursor-pointer font-bold"
                    style={{
                      backgroundColor: active ? 'rgba(249, 115, 22, 0.28)' : 'rgba(15, 23, 42, 0.9)',
                      borderColor: active ? '#f97316' : 'var(--border)',
                      color: active ? '#fed7aa' : '#94a3b8',
                    }}
                  >
                    {p.label}
                  </button>
                );
              })}
              <span className="h-3 w-px bg-slate-700 mx-0.5" />
              <span className="inline-flex items-center gap-1"><i className="w-2 h-2 rounded-sm bg-red-500 inline-block" />SHORAD</span>
              <span className="inline-flex items-center gap-1"><i className="w-2 h-2 rounded-sm bg-orange-500 inline-block" />{translate('LR')}</span>
              <span className="inline-flex items-center gap-1"><i className="w-2 h-2 rounded-sm bg-sky-400 inline-block" />{translate('Ship')}</span>
              <span className="inline-flex items-center gap-1"><i className="w-2 h-2 rounded-sm bg-fuchsia-500 inline-block" />{translate('Multi')}</span>
            </div>
          )}

          {/* 1-Click Quick Layer Pills */}
          <div
            className="touch-bar phone:pointer-events-auto flex flex-wrap items-center gap-1 p-1 rounded-lg border backdrop-blur-md text-[10px] shadow-lg w-fit"
            style={{ backgroundColor: 'var(--glass)', borderColor: 'var(--border-strong)' }}
          >
            <button
              onClick={() => toggleLayer('los')}
              title={translate('Toggle Terrain-Masked Threat LOS (L)')}
              className="px-2 py-1 rounded font-bold cursor-pointer border"
              style={{
                backgroundColor: ui.layers.los ? 'rgba(249, 115, 22, 0.24)' : 'transparent',
                borderColor: ui.layers.los ? '#f97316' : 'transparent',
                color: ui.layers.los ? '#fdba74' : '#94a3b8',
              }}
            >
              {translate('Threat LOS')} <span className="opacity-50 font-mono-tac phone:hidden">L</span>
            </button>
            <span className="h-3.5 w-px bg-slate-700" />
            {quickLayers.map((ql) => {
              const on = Boolean(ui.layers[ql.key]);
              return (
                <button
                  key={ql.key}
                  onClick={() => toggleLayer(ql.key)}
                  className="px-1.5 py-1 rounded font-semibold cursor-pointer border transition"
                  style={{
                    backgroundColor: on ? 'rgba(56, 189, 248, 0.16)' : 'transparent',
                    borderColor: on ? 'rgba(56, 189, 248, 0.45)' : 'transparent',
                    color: on ? '#bae6fd' : '#64748b',
                  }}
                >
                  {ql.label}
                  {ql.hotkey && <span className="ml-1 opacity-50 font-mono-tac phone:hidden">{ql.hotkey}</span>}
                </button>
              );
            })}
          </div>
        </div>

        {/* Scale Bar + Legend Toggle */}
        <div className="flex items-center gap-2 pointer-events-auto">
          <div
            className="px-2.5 py-1 rounded-lg border backdrop-blur-md text-[10px] font-mono-tac flex items-center gap-2"
            style={{ backgroundColor: 'rgba(8, 16, 28, 0.86)', borderColor: 'var(--border)', color: '#cbd5e1' }}
          >
            <div className="h-1.5 border-b-2 border-l-2 border-r-2 border-cyan-300" style={{ width: scaleBar.px }} />
            <span>{scaleBar.label}</span>
            {cursorGrid && <span className="hidden phone:inline text-cyan-300 font-bold">{cursorGrid.full}</span>}
          </div>
          <button
            onClick={() => setLegendOpen((o) => !o)}
            title={translate('Map Symbol Legend & Hotkeys')}
            className="p-1.5 phone:p-3 rounded-lg border backdrop-blur-md cursor-pointer"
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
          className="phone-sheet absolute bottom-24 right-3 w-64 p-3 rounded-xl border shadow-2xl text-[11px] space-y-2 z-20 backdrop-blur-md"
          style={{ backgroundColor: 'rgba(8, 16, 28, 0.96)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
        >
          <div className="flex items-center justify-between font-bold text-xs text-cyan-300">
            <span>{translate('Symbol Legend & Shortcuts')}</span>
            <button onClick={() => setLegendOpen(false)} className="cursor-pointer text-slate-400 hover:text-white"><X className="w-3.5 h-3.5" /></button>
          </div>
          <div className="grid grid-cols-2 gap-y-1 text-[10px]">
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block border border-white" style={{ backgroundColor: ui.layers.liveEnemyAirColor || '#ff2e97', clipPath: 'polygon(50% 0%, 100% 100%, 50% 72%, 0% 100%)' }} />
              {translate('Enemy Jet + Vec')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block rounded-t-full bg-red-500 border border-white" />
              {translate('AA / SAM Dome')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block bg-purple-400 border border-white" style={{ clipPath: 'polygon(50% 0%, 100% 100%, 0% 100%)' }} />
              {translate('Radar Emitter')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block bg-yellow-400 border border-slate-900" style={{ clipPath: 'polygon(50% 0%, 100% 42%, 88% 100%, 12% 100%, 0% 42%)' }} />
              {translate('Ammo Warehouse')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block rounded-sm bg-orange-400 border border-slate-900" />
              {translate('Fuel / Tank Depot')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block bg-rose-500 border border-yellow-200" style={{ clipPath: 'polygon(50% 0%, 100% 38%, 81% 100%, 19% 100%, 0% 38%)' }} />
              {translate('Stronghold / Base')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block bg-rose-500 border border-white" style={{ clipPath: 'polygon(50% 0%, 95% 35%, 80% 100%, 20% 100%, 5% 35%)' }} />
              {translate('Warship / Carrier')}
            </span>
            <span className="flex items-center gap-1.5">
              <i className="w-2.5 h-2.5 inline-block bg-orange-600 border border-slate-900" />
              {translate('Armor / Convoy')}
            </span>
          </div>
          <div className="pt-1.5 border-t border-slate-700 text-[10px] space-y-0.5 font-mono-tac text-slate-300">
            <div><b className="text-amber-300">R</b> {translate('Ruler/LOS ·')} <b className="text-amber-300">F</b> {translate('Follow Live ·')} <b className="text-amber-300">L</b> {translate('Threat LOS')}</div>
            <div><b className="text-amber-300">S</b> {translate('Rings ·')} <b className="text-amber-300">T</b> {translate('Topo ·')} <b className="text-amber-300">G</b> {translate('Grid ·')} <b className="text-amber-300">0</b> {translate('Fit')}</div>
          </div>
        </div>
      )}

      {/* Right-Click Context Menu */}
      {ctxMenu && (
        <div
          className="phone-context-menu fixed z-40 w-60 py-1 rounded-lg border shadow-2xl text-xs backdrop-blur-md"
          style={{
            left: Math.max(8, Math.min(window.innerWidth - 252, ctxMenu.sx + (containerRef.current?.getBoundingClientRect().left ?? 0))),
            top: Math.max(8, Math.min(window.innerHeight - (phone ? 310 : 230), ctxMenu.sy + (containerRef.current?.getBoundingClientRect().top ?? 0))),
            backgroundColor: 'rgba(8, 16, 28, 0.97)',
            borderColor: 'var(--border-strong)',
            color: '#f1f5f9',
          }}
        >
          {(() => {
            const ctxKey = ctxMenu.targetKey ?? (ctxMenu.afId ? `af:${ctxMenu.afId}` : '');
            const ctxGuided = ctxKey ? resolveGuidedTarget(bundle, ctxKey) : null;
            if (!ctxGuided) return null;
            const isSam = ctxGuided.kind === 'sam';
            const isAfWithAA = ctxGuided.kind === 'airfield' && (ctxGuided.subs?.length ?? 0) > 0;
            const isBaseWithAA = ctxGuided.kind === 'base' && (ctxGuided.subs?.length ?? 0) > 0;
            return (
              <button
                onClick={() => {
                  startPoiGuide(ctxGuided.key);
                  setCtxMenu(null);
                }}
                className="w-full text-left px-3 py-2 hover:bg-emerald-500/20 cursor-pointer font-extrabold text-emerald-300 flex items-center gap-1.5 border-b border-emerald-500/30"
              >
                <Target className="w-3.5 h-3.5 shrink-0" />
                <span>
                  {isSam
                    ? translate('Guide Accurate POI (Radars First)')
                    : isAfWithAA
                      ? `${translate('Guide POI')} (${translate('Airfield')} AA · ${ctxGuided.subs?.length})`
                      : isBaseWithAA
                        ? `${translate('Guide POI')} (+${ctxGuided.subs?.length} AA)`
                        : translate('Guide POI')}
                </span>
              </button>
            );
          })()}
          {ctxMenu.targetKey && (
            <>
              <button
                onClick={() => {
                  selectTarget(ctxMenu.targetKey!);
                  setCamera(ctxMenu.wx, ctxMenu.wz, 24);
                  setInspectorTab('inspect');
                  setDrawerOpen(true);
                  setCtxMenu(null);
                }}
                className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer font-semibold text-cyan-300"
              >
                {translate('Inspect & 24× Blueprint')}
              </button>
              <button
                onClick={() => {
                  toggleKilled(ctxMenu.targetKey!);
                  setCtxMenu(null);
                }}
                className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer"
              >
                {killedSet.has(ctxMenu.targetKey) ? translate('Restore Active Site') : translate('Mark Site Destroyed')}
              </button>
              <div className="my-1 border-t border-slate-700" />
            </>
          )}
          <button
            onClick={() => {
              setRulerMode(true);
              setRulerCoords({ x0: ctxMenu.wx, z0: ctxMenu.wz, x1: ctxMenu.wx, z1: ctxMenu.wz });
              setCtxMenu(null);
            }}
            className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer"
          >
            {translate('Measure LOS From Here')}
          </button>
          <button
            onClick={() => {
              void probeMapPhysics({
                mapId: ui.mapId,
                mirror: ui.mirror,
                myTeam: ui.myTeam,
                altM: ui.layers.losAltM || 1500,
                x: ctxMenu.wx,
                z: ctxMenu.wz,
                killedIds: ui.killedIds,
              }).then((res) => {
                if (res) {
                  addToast({
                    title: translate('{grid}-KP{kp} · Elev {alt} m', { grid: res.grid, kp: res.kp, alt: Math.round(res.elevM) }),
                    message: res.exposedBy?.length
                      ? translate('Exposed @ {alt}m to: {sites}', { alt: Math.round(ui.layers.losAltM), sites: res.exposedBy.slice(0, 2).join(', ') })
                      : translate('Clear / Masked @ {alt}m (nearest: {site} {dist}km)', { alt: Math.round(ui.layers.losAltM), site: res.nearestThreat ?? translate('None'), dist: res.nearestThreatKm ?? 0 }),
                    level: res.inShorad ? 'error' : res.lrSamLosCount > 0 ? 'warn' : 'success',
                  });
                }
              });
              setCtxMenu(null);
            }}
            className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer"
          >
            {translate('Probe Elev & Threat LOS')}
          </button>
          <button
            onClick={() => {
              const g = formatGridKeypad(ctxMenu.wx, ctxMenu.wz, assets.minKm, assets.spanKm);
              void navigator.clipboard?.writeText(`${g.full} (${ctxMenu.wx.toFixed(2)}, ${ctxMenu.wz.toFixed(2)} km)`);
              addToast({ title: translate('Copied Grid-KP'), message: g.full, level: 'info' });
              setCtxMenu(null);
            }}
            className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer"
          >
            {translate('Copy WT Grid-KP')}
          </button>
          <button
            onClick={() => { setCamera(0, 0, 1.05); setCtxMenu(null); }}
            className="w-full text-left px-3 py-1.5 hover:bg-white/10 cursor-pointer text-slate-400"
          >
            {translate('Reset View (0)')}
          </button>
        </div>
      )}

      {/* Precision POI Guidance Director HUD (All Stationary Targets) */}
      {guidedTarget && activePoiSub && !(phone && (drawerOpen || samBoardOpen)) && (
        <PoiGuideHUD
          target={guidedTarget}
          subTargets={guidedSubTargets}
          activeSub={activePoiSub}
          spiPos={activeSpiPos}
          samStatus={live.inMatch && guidedTarget.kind === 'sam' ? live.samStatuses?.[guidedTarget.key] : undefined}
          samRotation={guidedSamRotation}
          aewStatus={live.inMatch && guidedTarget.kind === 'aew' ? live.aewStatuses?.[guidedTarget.key] : undefined}
          nextAliveLabel={nextAliveTarget?.lbl}
          onMarkDeadAndNext={() => {
            if (!killedSet.has(guidedTarget.key)) toggleKilled(guidedTarget.key);
            if (nextAliveTarget) {
              startPoiGuide(nextAliveTarget.key);
            } else {
              stopPoiGuide();
            }
          }}
        />
      )}

      {/* Phone: what was tapped, with the map still in view */}
      {phone && tapCard && !phoneSheetOpen && (
        <div
          className="phone-tap-card absolute z-20 p-2.5 rounded-xl border shadow-2xl backdrop-blur-md"
          style={{ backgroundColor: 'var(--glass-strong)', borderColor: 'var(--accent)', color: '#f8fafc' }}
        >
          <div className="flex items-start gap-2">
            <div className="min-w-0 flex-1">
              <div className="font-bold text-sm text-cyan-300 truncate">{tapCard.title}</div>
              {tapCard.subtitle && <div className="text-xs font-mono-tac text-amber-300">{tapCard.subtitle}</div>}
              {tapCard.body && <div className="text-xs text-slate-300 line-clamp-2">{tapCard.body}</div>}
            </div>
            <button
              onClick={() => setTapCard(null)}
              aria-label={translate('Close')}
              className="w-10 h-10 -mt-1 -mr-1 flex items-center justify-center shrink-0 text-slate-400"
            >
              <X className="w-5 h-5" />
            </button>
          </div>
          {(tapCard.targetKey || tapCard.afId) && (() => {
            const key = tapCard.targetKey ?? `af:${tapCard.afId}`;
            return (
              <div className="flex gap-2 mt-2">
                {resolveGuidedTarget(bundle, key) && (
                  <button
                    onClick={() => startPoiGuide(key)}
                    className="flex-1 h-10 rounded-lg border text-xs font-bold"
                    style={{ backgroundColor: 'rgba(16,185,129,0.2)', borderColor: '#34d399', color: '#6ee7b7' }}
                  >
                    {translate('Guide POI')}
                  </button>
                )}
                <button
                  onClick={() => {
                    setInspectorTab('inspect');
                    setDrawerOpen(true);
                  }}
                  className="flex-1 h-10 rounded-lg border text-xs font-bold"
                  style={{ backgroundColor: 'rgba(15,23,42,0.9)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
                >
                  {translate('Inspect')}
                </button>
              </div>
            );
          })()}
        </div>
      )}

      {/* Hover Tooltip */}
      {hovered && !ctxMenu && (
        <div
          className="absolute pointer-events-none z-20 max-w-xs px-3 py-2 rounded-lg border shadow-xl text-xs"
          style={{
            left: Math.min(size.w - 260, hovered.x + 14),
            top: Math.max(10, hovered.y - 12),
            backgroundColor: 'rgba(8, 16, 28, 0.94)',
            borderColor: 'var(--accent)',
            color: '#f8fafc',
          }}
        >
          <div className="font-bold text-cyan-300">{hovered.item.title}</div>
          {hovered.item.subtitle && <div className="text-[11px] font-mono-tac text-amber-300">{hovered.item.subtitle}</div>}
          {hovered.item.body && <div className="text-[11px] text-slate-300 mt-1 whitespace-pre-wrap">{hovered.item.body}</div>}
        </div>
      )}

      {/* Bottom Live Cursor Telemetry Bar */}
      <div
        className="phone:hidden absolute bottom-2.5 left-3 right-3 flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 rounded-lg border backdrop-blur-md text-[11px] font-mono-tac pointer-events-none"
        style={{ backgroundColor: 'var(--glass)', borderColor: 'var(--border)', color: '#cbd5e1' }}
      >
        <div className="flex items-center gap-3.5">
          <span className="flex items-center gap-1.5 text-cyan-300 font-bold">
            <Crosshair className="w-3.5 h-3.5" />
            {cursorGrid ? `${cursorGrid.full} (${keypadLabel(cursorGrid.kp)})` : '---'}
          </span>
          {cursorElevM !== null && (
            <span className="text-emerald-300 font-bold">{translate('Elev')} {Math.round(cursorElevM)}m</span>
          )}
          <span className="hidden sm:inline">
            X {cursorWorld ? cursorWorld.x.toFixed(1) : '0.0'} · Z {cursorWorld ? cursorWorld.z.toFixed(1) : '0.0'} km
          </span>
          <span className="text-amber-300">{ui.camera.zoom.toFixed(1)}×</span>
          {ui.camera.zoom >= 14 && (
            <span className="text-emerald-300 font-semibold">{translate('PAD BLUEPRINT')}</span>
          )}
        </div>
        {hovered ? (
          <div className="text-slate-300 truncate max-w-sm">
            {hovered.item.title}
          </div>
        ) : (
          <div className="hidden md:block text-slate-400 truncate max-w-sm">
            {translate('Right-click menu · R Ruler/LOS · L Threat LOS')}
          </div>
        )}
      </div>
    </div>
  );
};
