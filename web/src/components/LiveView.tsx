import { translate, useLanguage } from '../i18n';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Compass,
  Crosshair,
  Database,
  Download,
  Flame,
  Fuel,
  Gauge,
  Map as MapIcon,
  Pause,
  Play,
  Radio,
  ShieldAlert,
  Target,
  Trash2,
  TrendingUp,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { LiveLogStatus } from '../types';
import { classifyLiveObj, isAirCategory, isShipCategory, isWarehouseCategory, liveUnitDisplayName } from '../utils/liveSymbols';
import { compassHeading, formatGridKeypad } from '../utils/tactical';
import { InfoTip } from './ui/InfoTip';

function formatBytesCompact(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function formatSessionTime(ms: number): string {
  if (!ms) return '';
  const d = new Date(ms);
  return d.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function formatMatchClock(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  const mm = String(Math.floor(s / 60)).padStart(2, '0');
  const ss = String(s % 60).padStart(2, '0');
  return `${mm}:${ss}`;
}

function oppositeCardinal(card?: string): string {
  const opp: Record<string, string> = { N: 'S', NE: 'SW', E: 'W', SE: 'NW', S: 'N', SW: 'NE', W: 'E', NW: 'SE' };
  return (card && opp[card]) || '';
}

export const LiveView: React.FC = () => {
  const language = useLanguage();
  const live = useTacStore((s) => s.live);
  const fetchLive = useTacStore((s) => s.fetchLive);
  const setView = useTacStore((s) => s.setView);
  const setMap = useTacStore((s) => s.setMap);
  const setCamera = useTacStore((s) => s.setCamera);
  const selectTarget = useTacStore((s) => s.selectTarget);
  const startPoiGuide = useTacStore((s) => s.startPoiGuide);
  const toggleLayer = useTacStore((s) => s.toggleLayer);
  const ui = useTacStore((s) => s.ui);
  const addToast = useTacStore((s) => s.addToast);

  const [logStatus, setLogStatus] = useState<LiveLogStatus | null>(null);
  const [maxMBInput, setMaxMBInput] = useState<string>('750');
  const [savingLogCfg, setSavingLogCfg] = useState(false);

  const fetchLogStatus = useCallback(async () => {
    try {
      const res = await fetch('/api/live/logs');
      if (!res.ok) return;
      const data = (await res.json()) as LiveLogStatus;
      setLogStatus(data);
      setMaxMBInput((prev) => (prev === '' ? String(data.maxMB || 750) : prev));
    } catch {
      // ignore transient network errors
    }
  }, []);

  useEffect(() => {
    void fetchLive();
    void fetchLogStatus().then(() => {
      // sync input once on mount
    });
    const id = window.setInterval(() => {
      void fetchLive();
    }, 1000);
    const logId = window.setInterval(() => {
      void fetchLogStatus();
    }, 5000);
    return () => {
      window.clearInterval(id);
      window.clearInterval(logId);
    };
  }, [fetchLive, fetchLogStatus]);

  useEffect(() => {
    if (logStatus?.maxMB && document.activeElement?.id !== 'live-log-max-mb-input') {
      setMaxMBInput(String(logStatus.maxMB));
    }
  }, [logStatus?.maxMB]);

  const updateLogConfig = async (patch: { enabled?: boolean; maxMB?: number }) => {
    setSavingLogCfg(true);
    try {
      const res = await fetch('/api/live/logs/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(patch),
      });
      if (!res.ok) {
        const msg = await res.text();
        addToast({ title: 'Log Config Error', message: msg || `HTTP ${res.status}`, level: 'error' });
        return;
      }
      const data = (await res.json()) as LiveLogStatus;
      setLogStatus(data);
      setMaxMBInput(String(data.maxMB));
      addToast({
        title: '8111 Logs Updated',
        message: `${data.enabled ? 'Recording ON' : 'Recording PAUSED'} · Cap ${data.maxMB} MB`,
        level: 'success',
      });
    } catch {
      addToast({ title: 'Log Config Error', message: 'Failed to reach server', level: 'error' });
    } finally {
      setSavingLogCfg(false);
    }
  };

  const handleSaveMaxMB = () => {
    const parsed = parseInt(maxMBInput, 10);
    if (!Number.isFinite(parsed) || parsed < 10 || parsed > 51200) {
      addToast({ title: 'Invalid Limit', message: 'Max storage must be between 10 and 51200 MB.', level: 'warn' });
      return;
    }
    void updateLogConfig({ maxMB: parsed });
  };

  const handleDeleteSession = async (sessionId: string) => {
    try {
      const res = await fetch(`/api/live/logs/sessions/${encodeURIComponent(sessionId)}`, { method: 'DELETE' });
      if (!res.ok) return;
      const data = (await res.json()) as LiveLogStatus;
      setLogStatus(data);
    } catch {
      // ignore
    }
  };

  const handleClearAllLogs = async () => {
    try {
      const res = await fetch('/api/live/logs/clear', { method: 'POST' });
      if (!res.ok) return;
      const data = (await res.json()) as LiveLogStatus;
      setLogStatus(data);
      addToast({ title: '8111 Logs Cleared', message: 'Removed all saved telemetry sessions.', level: 'info' });
    } catch {
      // ignore
    }
  };

  const grid = live.inMatch
    ? formatGridKeypad(live.playerXKm, live.playerZKm, live.mapMinKm, live.mapSpanKm || 131.072)
    : null;

  const openOnTacticalMap = (cx?: number, cz?: number, zoom?: number, targetKey?: string) => {
    if (live.detectedMapId) {
      setMap(live.detectedMapId, Boolean(live.detectedMirror), live.detectedMyTeam || ui.myTeam);
    }
    if (!ui.layers.live8111) {
      toggleLayer('live8111', true);
    }
    if (targetKey) {
      selectTarget(targetKey);
    }
    if (typeof cx === 'number' && typeof cz === 'number') {
      setCamera(cx, cz, zoom ?? 3.5);
    }
    setView('tactical');
  };

  const hotSamList = useMemo(() => {
    if (!live.hotSams) return [];
    return Object.values(live.hotSams).sort(
      (a, b) => b.kills * 10 + b.intercepts - (a.kills * 10 + a.intercepts) || b.lastTimeSec - a.lastTimeSec,
    );
  }, [live.hotSams]);

  const samStatusList = useMemo(() => {
    if (!live.samStatuses) return [];
    const rank: Record<string, number> = { hot: 0, alive: 1, degraded: 2, unknown: 3, dead: 4 };
    return Object.values(live.samStatuses).sort((a, b) => {
      const ra = rank[a.status] ?? 3;
      const rb = rank[b.status] ?? 3;
      if (ra !== rb) return ra - rb;
      return a.siteLabel.localeCompare(b.siteLabel);
    });
  }, [live.samStatuses]);

  const enemyTargets = useMemo(() => {
    if (!live.inMatch || !live.objects) return [];
    const groups: { key: string; title: string; items: { title: string; tag: string; color: string; brg: number; rng: number; grid: string; x: number; z: number }[] }[] = [
      { key: 'air', title: translate('Enemy Aircraft'), items: [] },
      { key: 'ship', title: translate('Enemy Warships & Carriers'), items: [] },
      { key: 'aa', title: translate('Enemy AA / SAM & Radars'), items: [] },
      { key: 'warehouse', title: translate('Enemy Warehouses (Fuel / Ammo / Tank)'), items: [] },
      { key: 'stronghold', title: translate('Enemy Strongholds & Bases'), items: [] },
      { key: 'armor', title: translate('Enemy Armor, Artillery & Convoys'), items: [] },
    ];
    const mapByKey = Object.fromEntries(groups.map((g) => [g.key, g]));

    for (const obj of live.objects) {
      const { cat, side } = classifyLiveObj(obj);
      if (side !== 'enemy' || cat === 'airfield' || cat === 'spi') continue;
      const x = typeof obj.xKm === 'number' ? obj.xKm : live.mapMinKm + obj.x * (live.mapSpanKm || 131.072);
      const z = typeof obj.zKm === 'number' ? obj.zKm : (live.mapMaxKm || 65.536) - obj.y * (live.mapSpanKm || 131.072);
      const rng = Math.hypot(x - live.playerXKm, z - live.playerZKm);
      const brg = Math.round(compassHeading(x - live.playerXKm, z - live.playerZKm));
      const g = formatGridKeypad(x, z, live.mapMinKm, live.mapSpanKm || 131.072);
      const info = liveUnitDisplayName(obj);
      const bucketKey = isAirCategory(cat)
        ? 'air'
        : isShipCategory(cat)
          ? 'ship'
          : cat === 'aa' || cat === 'radar'
            ? 'aa'
            : isWarehouseCategory(cat)
              ? 'warehouse'
              : cat === 'stronghold'
                ? 'stronghold'
                : 'armor';
      mapByKey[bucketKey].items.push({
        title: info.title,
        tag: info.shortTag,
        color: info.badgeColor,
        brg,
        rng,
        grid: g.full,
        x,
        z,
      });
    }
    for (const grp of groups) {
      grp.items.sort((a, b) => a.rng - b.rng);
    }
    return groups.filter((g) => g.items.length > 0);
  }, [live, language]);

  return (
    <div className="flex-1 overflow-y-auto p-4 lg:p-6 flex flex-col items-center">
      <div className="w-full max-w-5xl space-y-4">
        {/* Status Banner */}
        <div
          className="p-4 rounded-xl border flex flex-wrap items-center justify-between gap-4"
          style={{
            backgroundColor: 'var(--panel)',
            borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
          }}
        >
          <div className="flex items-center gap-3">
            <div
              className="w-10 h-10 rounded-lg flex items-center justify-center border"
              style={{
                backgroundColor: live.inMatch ? 'rgba(57, 255, 136, 0.14)' : 'var(--surface)',
                borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
                color: live.inMatch ? 'var(--accent-2)' : 'var(--muted)',
              }}
            >
              <Radio className={`w-5 h-5 ${live.inMatch ? 'animate-pulse' : ''}`} />
            </div>
            <div>
              <h1 className="text-base font-extrabold flex items-center gap-2 flex-wrap">
                <span>{translate('Live 8111')}</span>
                <span
                  className="px-1.5 py-0.5 rounded-md text-[10px] font-mono-tac font-bold border"
                  style={{
                    backgroundColor: live.inMatch ? 'rgba(57, 255, 136, 0.14)' : 'var(--surface)',
                    borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
                    color: live.inMatch ? 'var(--accent-2)' : 'var(--muted)',
                  }}
                >
                  {live.inMatch ? translate('IN-MATCH') : live.connected ? translate('HANGAR') : translate('OFF')}
                </span>
                <InfoTip
                  title={translate('How to Enable Live 8111 Cockpit & Map Overlay')}
                  content={
                    <ol className="list-decimal list-inside space-y-1 text-[10.5px]">
                      <li>
                        {translate('Launch War Thunder on this machine (exposes local tactical telemetry on port')}{' '}
                        <code className="font-mono-tac">8111</code> {translate('automatically).')}
                      </li>
                      <li>
                        {translate('Join any Nuclear Escalation, Air RB, Ground, or Naval match — WT-TAC auto-detects the map, Mirror variant, and team side.')}
                      </li>
                      <li>
                        {translate('All aircraft, AA/SAM, radars, fuel/ammo/tank warehouses, strongholds, warships, and armor render with distinct military vector symbols.')}
                      </li>
                    </ol>
                  }
                />
                {live.inMatch && live.detectedMapName && (
                  <span className="px-2 py-0.5 rounded-md text-[11px] font-mono-tac bg-emerald-500/20 border border-emerald-400/50 text-emerald-300">
                    {live.detectedMapName}
                  </span>
                )}
                {live.inMatch && live.playerCraft && (
                  <span className="px-2 py-0.5 rounded-md text-[11px] font-mono-tac bg-sky-500/20 border border-sky-400/50 text-sky-300 uppercase">
                    {live.playerCraft.replace(/_/g, '-')}
                  </span>
                )}
                {live.inMatch && live.resumedSession && (
                  <span className="px-2 py-0.5 rounded-md text-[10px] font-mono-tac bg-amber-500/20 border border-amber-400/50 text-amber-300 uppercase">
                    RESUMED
                  </span>
                )}
              </h1>
              <p className="text-[11px] font-mono-tac mt-0.5" style={{ color: 'var(--muted)' }}>
                {live.inMatch
                  ? translate('CONNECTED · IN MATCH · {count} tracked objects · Auto-sync {sync}', { count: live.objects?.length ?? 0, sync: ui.layers.liveAutoSync !== false ? translate('ON') : translate('OFF') })
                  : live.connected
                    ? translate('CONNECTED (HANGAR) · Waiting for battle spawn')
                    : translate('OFFLINE · Polling http://127.0.0.1:8111')}
              </p>
            </div>
          </div>

          <button
            onClick={() => openOnTacticalMap()}
            className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-xs font-bold cursor-pointer"
            style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
          >
            <MapIcon className="w-4 h-4" />
            <span>{translate('Open Live AWACS Map')}</span>
          </button>
        </div>

        {/* Live SPI (point_of_interest) Precision Target Offset Card */}
        {live.inMatch && live.spi && (() => {
          const spi = live.spi!;
          const isDeadOn = spi.quality === 'dead_on';
          const isClose = spi.quality === 'close';
          const isOffset = spi.quality === 'offset';
          const accent = isDeadOn ? '#34d399' : isClose ? '#facc15' : isOffset ? '#fb923c' : '#38bdf8';
          const bg = isDeadOn
            ? 'rgba(16, 185, 129, 0.12)'
            : isClose
              ? 'rgba(250, 204, 21, 0.12)'
              : isOffset
                ? 'rgba(249, 115, 22, 0.12)'
                : 'rgba(56, 189, 248, 0.10)';
          const focusX = typeof spi.subXKm === 'number' && spi.subXKm !== 0 ? spi.subXKm : (spi.targetXKm || spi.xKm);
          const focusZ = typeof spi.subZKm === 'number' && spi.subZKm !== 0 ? spi.subZKm : (spi.targetZKm || spi.zKm);
          const nudge = oppositeCardinal(spi.bearingCard);
          return (
            <div
              className="p-3.5 rounded-xl border flex flex-wrap items-center justify-between gap-3"
              style={{ backgroundColor: bg, borderColor: accent }}
            >
              <div className="space-y-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <Target className="w-4 h-4" style={{ color: accent }} />
                  <span className="text-xs font-extrabold uppercase tracking-wide" style={{ color: accent }}>
                    {translate('Live SPI Crosshair (')}{spi.grid || `${spi.xKm.toFixed(2)}, ${spi.zKm.toFixed(2)} km`})
                  </span>
                  <span
                    className="px-2 py-0.5 rounded font-mono-tac text-[10px] font-bold uppercase"
                    style={{ backgroundColor: 'rgba(6, 12, 22, 0.78)', color: accent, border: `1px solid ${accent}` }}
                  >
                    {isDeadOn
                      ? translate('DEAD ON (<25m) · CLEAR TO RELEASE')
                      : isClose
                        ? translate('CLOSE · NUDGE {dir} ~{dist}m', { dir: nudge, dist: Math.round(spi.distM) })
                        : isOffset
                          ? translate('OFFSET · RE-CLICK {dir} {dist}m', { dir: nudge, dist: Math.round(spi.distM) })
                          : translate('FREE TERRAIN SPI')}
                  </span>
                </div>
                <div className="text-xs font-mono-tac" style={{ color: 'var(--text)' }}>
                  {spi.targetLabel ? (
                    <>
                      {translate('Target:')} <b>{spi.targetLabel}</b>
                      {spi.subLabel && <> {translate('· Sub-Unit:')} <b className="text-amber-400">{spi.subLabel}</b></>}
                      {' · '}{translate('Offset:')} <b style={{ color: accent }}>{Math.round(spi.distM)} m {spi.bearingCard || ''}</b>
                      {' '}(ΔE {spi.dxM >= 0 ? '+' : ''}{Math.round(spi.dxM)}m, ΔN {spi.dzM >= 0 ? '+' : ''}{Math.round(spi.dzM)}m)
                    </>
                  ) : (
                    <>{translate('Coords: (')}{spi.xKm.toFixed(3)}, {spi.zKm.toFixed(3)} km)</>
                  )}
                </div>
              </div>
              <button
                onClick={() => openOnTacticalMap(focusX, focusZ, spi.targetKey && spi.distM <= 1500 ? 24 : 6, spi.targetKey)}
                className="px-3 py-1.5 rounded-lg text-xs font-bold cursor-pointer hover:brightness-110 shrink-0"
                style={{ backgroundColor: accent, color: '#040810' }}
              >
                {translate('Zoom 24× Pad Blueprint →')}
              </button>
            </div>
          );
        })()}

        {/* Nearest Bandit BRA Alert */}
        {live.inMatch && live.nearestBandit && (
          <button
            onClick={() => openOnTacticalMap(live.nearestBandit!.xKm, live.nearestBandit!.zKm, 2.8)}
            className="w-full p-3 rounded-xl border flex flex-wrap items-center justify-between gap-3 text-left cursor-pointer hover:brightness-110"
            style={{ backgroundColor: 'rgba(255,46,151,0.12)', borderColor: '#ff2e97' }}
          >
            <div className="flex items-center gap-2.5 text-sm font-bold text-pink-200">
              <Crosshair className="w-4 h-4 text-pink-400" />
              <span>
                {translate('NEAREST BANDIT (')}{live.nearestBandit.icon}): BRA{' '}
                <span className="font-mono-tac text-white">{String(Math.round(live.nearestBandit.bearingDeg)).padStart(3, '0')}°</span> /{' '}
                <span className="font-mono-tac text-white">{live.nearestBandit.rangeKm.toFixed(1)} km</span> · HDG{' '}
                <span className="font-mono-tac text-white">{String(Math.round(live.nearestBandit.headingDeg)).padStart(3, '0')}°</span>
              </span>
            </div>
            <span className="text-[11px] font-mono-tac text-pink-300">{translate('Click to focus on map →')}</span>
          </button>
        )}

        {!live.connected ? (
          <div
            className="p-8 rounded-xl border flex flex-col items-center justify-center gap-2 text-center"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
          >
            <Radio className="w-7 h-7" style={{ color: 'var(--muted)' }} />
            <div className="flex items-center gap-1.5 text-sm font-bold">
              <span>{translate('War Thunder Port 8111 Offline')}</span>
              <InfoTip
                title={translate('How to Enable Live 8111 Cockpit & Map Overlay')}
                content={
                  <ol className="list-decimal list-inside space-y-1 text-[10.5px]">
                    <li>
                      {translate('Launch War Thunder on this machine (exposes local tactical telemetry on port')}{' '}
                      <code className="font-mono-tac">8111</code> {translate('automatically).')}
                    </li>
                    <li>
                      {translate('Join any Nuclear Escalation, Air RB, Ground, or Naval match — WT-TAC auto-detects the map, Mirror variant, and team side.')}
                    </li>
                    <li>
                      {translate('All aircraft, AA/SAM, radars, fuel/ammo/tank warehouses, strongholds, warships, and armor render with distinct military vector symbols.')}
                    </li>
                  </ol>
                }
              />
            </div>
            <span className="text-[11px] font-mono-tac" style={{ color: 'var(--muted)' }}>
              {translate('OFFLINE · Polling http://127.0.0.1:8111')}
            </span>
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <TrendingUp className="w-3.5 h-3.5 text-cyan-400" />
                  {translate('Altitude')}
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-cyan-300">
                  {Math.round(live.altM)} <span className="text-xs font-normal">m</span>
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Gauge className="w-3.5 h-3.5 text-emerald-400" />
                  IAS / TAS
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-emerald-300">
                  {Math.round(live.iasKmh)} <span className="text-xs font-normal">/ {Math.round(live.tasKmh)}</span>
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>Mach</div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-amber-300">
                  M {live.mach.toFixed(2)}
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Compass className="w-3.5 h-3.5 text-sky-400" />
                  {translate('Heading')}
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1">
                  {String(Math.round(live.headingDeg)).padStart(3, '0')}°
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>{translate('Climb Rate')}</div>
                <div className="text-xl font-bold font-mono-tac mt-1">
                  {live.climbMs >= 0 ? '+' : ''}{live.climbMs.toFixed(1)} m/s
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Fuel className="w-3.5 h-3.5 text-amber-400" />
                  {translate('Fuel')}
                </div>
                <div className="text-xl font-bold font-mono-tac mt-1">{Math.round(live.fuelKg)} kg</div>
              </div>
              <div className="p-3.5 rounded-xl border col-span-2" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>{translate('Ownship Grid & Coords')}</div>
                <div className="text-xl font-bold font-mono-tac mt-1 text-cyan-300">
                  {grid ? `${grid.full} · ` : ''}({live.playerXKm.toFixed(2)}, {live.playerZKm.toFixed(2)} km)
                </div>
              </div>
            </div>

            {/* Live Enemy SAM Liveness Grid (with 1-click Precision POI launch!) */}
            {live.inMatch && samStatusList.length > 0 && (
              <div
                className="p-3.5 rounded-xl border space-y-3"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)' }}
              >
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <div className="flex items-center gap-1.5 text-xs font-extrabold text-cyan-400">
                    <ShieldAlert className="w-4 h-4 text-emerald-400" />
                    <span>{translate('Live Enemy SAM Liveness Tracker')}</span>
                    <InfoTip
                      title="SAM Liveness Key"
                      content="HOT = confirmed kills/intercepts · LIVE = active/spotted · DMG = partial radars down · DEAD = destroyed · (N?) = unattributed teammate radar kills."
                    />
                  </div>
                  <div className="flex flex-wrap gap-1.5 text-[10px] font-mono-tac">
                    {(live.samSystemSummary ?? []).map((sy) => {
                      const hasTot = (sy.radarsTotal ?? 0) > 0;
                      const rem = sy.radarsRemaining ?? Math.max(0, (sy.radarsTotal ?? 0) - sy.radarsKilled);
                      const allDead = hasTot && rem === 0;
                      return (
                        <span
                          key={sy.system}
                          title={
                            sy.unattributedRadarsKilled
                              ? `${sy.unattributedRadarsKilled} radar kill(s) unattributed to specific sites`
                              : undefined
                          }
                          className="px-2 py-0.5 rounded border"
                          style={{
                            backgroundColor: 'var(--surface)',
                            borderColor: allDead ? '#475569' : sy.hotCount > 0 ? '#ef4444' : 'var(--border)',
                          }}
                        >
                          <b className={allDead ? 'text-slate-300 line-through' : 'text-white'}>{sy.system}</b>:{' '}
                          {hasTot ? (
                            allDead ? (
                              <span className="text-emerald-300 font-bold">0/{sy.radarsTotal}R ALL DEAD</span>
                            ) : (
                              <>
                                <span className="text-amber-300">{rem}/{sy.radarsTotal}R</span>
                                {(sy.unattributedRadarsKilled ?? 0) > 0 && (
                                  <span className="text-orange-300"> ({sy.unattributedRadarsKilled}?)</span>
                                )}
                              </>
                            )
                          ) : (
                            <>
                              {sy.hotCount > 0 && <span className="text-red-400">{sy.hotCount}H </span>}
                              {sy.aliveCount > 0 && <span className="text-emerald-300">{sy.aliveCount}L </span>}
                              {sy.deadCount > 0 && <span className="text-slate-400">{sy.deadCount}D </span>}
                              {sy.radarsKilled > 0 && <span className="text-amber-300">-{sy.radarsKilled}R</span>}
                            </>
                          )}
                          {sy.coverKilled > 0 && <span className="text-fuchsia-300"> -{sy.coverKilled}C</span>}
                        </span>
                      );
                    })}
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2">
                  {samStatusList.map((ss) => {
                    const col =
                      ss.status === 'hot'
                        ? { bdr: '#ef4444', bg: 'rgba(239,68,68,0.12)', lbl: translate('HOT'), txt: '#fecaca' }
                        : ss.status === 'alive'
                          ? { bdr: '#10b981', bg: 'rgba(16,185,129,0.12)', lbl: translate('LIVE'), txt: '#a7f3d0' }
                          : ss.status === 'degraded'
                            ? { bdr: '#f59e0b', bg: 'rgba(245,158,11,0.12)', lbl: translate('DMG'), txt: '#fde68a' }
                            : ss.status === 'dead'
                              ? { bdr: '#475569', bg: 'rgba(30,41,59,0.55)', lbl: translate('DEAD'), txt: '#94a3b8' }
                              : { bdr: 'var(--border)', bg: 'var(--surface)', lbl: translate('UNCONF'), txt: '#94a3b8' };
                    return (
                      <div
                        key={ss.siteKey}
                        className="p-2.5 rounded-lg border flex flex-col gap-1.5"
                        style={{ backgroundColor: col.bg, borderColor: col.bdr, opacity: ss.status === 'dead' ? 0.62 : 1 }}
                      >
                        <div className="flex items-center justify-between gap-1">
                          <span className={`text-xs font-extrabold truncate ${ss.status === 'dead' ? 'line-through text-slate-400' : 'text-white'}`}>
                            {ss.siteLabel}
                          </span>
                          <span
                            className="px-1.5 py-0.2 rounded font-mono-tac text-[9px] font-bold border shrink-0"
                            style={{ backgroundColor: 'rgba(6,12,22,0.8)', borderColor: col.bdr, color: col.txt }}
                          >
                            {col.lbl}{ss.kills > 0 ? ` ☠${ss.kills}` : ''}
                          </span>
                        </div>
                        <div className="text-[10px] font-mono-tac text-slate-300">
                          {ss.grid} · RDR {Math.max(0, ss.radarsTotal - ss.radarsKilled)}/{ss.radarsTotal}
                          {ss.launchersTotal > 0 && ` · TEL ${Math.max(0, ss.launchersTotal - ss.launchersKilled)}/${ss.launchersTotal}`}
                        </div>
                        <button
                          onClick={() => {
                            if (live.detectedMapId) {
                              setMap(live.detectedMapId, Boolean(live.detectedMirror), live.detectedMyTeam || ui.myTeam);
                            }
                            if (!ui.layers.live8111) toggleLayer('live8111', true);
                            startPoiGuide(ss.siteKey);
                          }}
                          className="mt-0.5 py-1 rounded border text-[10px] font-bold flex items-center justify-center gap-1 cursor-pointer hover:brightness-125"
                          style={{ backgroundColor: 'rgba(16,185,129,0.2)', borderColor: '#34d399', color: '#6ee7b7' }}
                        >
                          <Target className="w-3 h-3" />
                          <span>{translate('Guide POI →')}</span>
                        </button>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}

            {/* Live /hudmsg SAM Battle Feed & Confirmed HOT SAM Sites */}
            {live.inMatch && (hotSamList.length > 0 || (live.hudFeed && live.hudFeed.length > 0)) && (
              <div
                className="p-3.5 rounded-xl border space-y-3"
                style={{ backgroundColor: 'var(--panel)', borderColor: hotSamList.length > 0 ? '#ef4444' : 'var(--border)' }}
              >
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <div className="flex items-center gap-1.5 text-xs font-extrabold text-rose-400">
                    <Flame className="w-4 h-4 text-red-400" />
                    <span>{translate('Live SAM Activity & Battle Feed (/hudmsg)')}</span>
                    <InfoTip
                      title="Live /hudmsg Attribution"
                      content="Tracks confirmed SAM air kills, missile intercepts, and radar destructions from War Thunder's live /hudmsg battle log."
                    />
                  </div>
                  <span className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                    {hotSamList.length} {translate('HOT site(s) ·')} {live.hudFeed?.length ?? 0} {translate('SAM event(s)')}
                  </span>
                </div>

                {hotSamList.length > 0 && (
                  <div className="flex flex-wrap gap-2">
                    {hotSamList.map((hs) => (
                      <button
                        key={hs.siteKey}
                        onClick={() => openOnTacticalMap(hs.xKm, hs.zKm, 6, hs.siteKey)}
                        className="px-2.5 py-1.5 rounded-lg border text-left cursor-pointer hover:brightness-115 flex items-center gap-2 text-[11px]"
                        style={{ backgroundColor: 'rgba(239, 68, 68, 0.14)', borderColor: '#ef4444' }}
                      >
                        <ShieldAlert className="w-3.5 h-3.5 text-red-400 shrink-0" />
                        <div>
                          <div className="font-bold text-red-200">
                            {hs.siteLabel} <span className="font-mono-tac text-white">{hs.kills > 0 ? `☠${hs.kills}` : ''}{hs.intercepts > 0 ? ` ⚡${hs.intercepts}` : ''}</span>
                          </div>
                          <div className="text-[10px] font-mono-tac text-red-300/80">
                            {hs.system} · {hs.confidence} {translate('conf')}{hs.lastVictim ? ` · Last: ${hs.lastVictim}` : ''}
                          </div>
                        </div>
                      </button>
                    ))}
                  </div>
                )}

                {live.hudFeed && live.hudFeed.length > 0 && (
                  <div className="space-y-1 max-h-52 overflow-y-auto pr-1">
                    {live.hudFeed.slice(0, 20).map((ev) => {
                      const isKill = ev.kind === 'sam_kill_air';
                      const isDestroyed = ev.kind === 'sam_destroyed';
                      const badgeCol = isKill ? '#ef4444' : isDestroyed ? '#34d399' : '#facc15';
                      const badgeLbl = isKill ? translate('SAM KILL') : isDestroyed ? translate('SAM DEAD') : translate('INTERCEPT');
                      const hotTarget = ev.siteKey ? live.hotSams?.[ev.siteKey] : undefined;
                      return (
                        <div
                          key={ev.id}
                          className="px-2 py-1.5 rounded border flex items-center justify-between gap-2 text-[11px]"
                          style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                        >
                          <div className="flex items-center gap-2 min-w-0">
                            <span className="font-mono-tac text-[10px] text-slate-400 shrink-0">
                              {formatMatchClock(ev.timeSec)}
                            </span>
                            <span
                              className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold shrink-0"
                              style={{ backgroundColor: 'rgba(15,23,42,0.9)', color: badgeCol, border: `1px solid ${badgeCol}` }}
                            >
                              {badgeLbl}
                            </span>
                            <span className="truncate" style={{ color: 'var(--text)' }}>{ev.msg}</span>
                          </div>
                          {ev.siteLabel && (
                            <button
                              onClick={() => hotTarget && openOnTacticalMap(hotTarget.xKm, hotTarget.zKm, 6, ev.siteKey)}
                              className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] font-bold shrink-0 cursor-pointer hover:brightness-125"
                              style={{ backgroundColor: 'rgba(239,68,68,0.2)', color: '#fca5a5', border: '1px solid rgba(239,68,68,0.5)' }}
                            >
                              {ev.siteLabel} →
                            </button>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            )}

            {/* Live Spotted Enemy Targets Tactical Board */}
            {enemyTargets.length > 0 && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                {enemyTargets.map((grp) => (
                  <div
                    key={grp.key}
                    className="p-3.5 rounded-xl border space-y-2"
                    style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                  >
                    <div className="flex items-center justify-between text-xs font-bold">
                      <span>{grp.title}</span>
                      <span className="font-mono-tac text-cyan-300">{grp.items.length}</span>
                    </div>
                    <div className="space-y-1 max-h-56 overflow-y-auto">
                      {grp.items.slice(0, 15).map((it, idx) => (
                        <button
                          key={idx}
                          onClick={() => openOnTacticalMap(it.x, it.z, 4.0)}
                          className="w-full p-1.5 rounded border flex items-center justify-between gap-2 text-[11px] hover:brightness-110 cursor-pointer text-left"
                          style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                        >
                          <div className="flex items-center gap-2 min-w-0">
                            <span
                              className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold shrink-0"
                              style={{ backgroundColor: 'rgba(15,23,42,0.9)', color: it.color, border: `1px solid ${it.color}` }}
                            >
                              {it.tag}
                            </span>
                            <span className="truncate font-semibold">{it.title}</span>
                          </div>
                          <span className="font-mono-tac text-[10px] shrink-0 text-amber-300">
                            {it.grid} · {String(it.brg).padStart(3, '0')}°/{it.rng.toFixed(1)}k
                          </span>
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </>
        )}

        {/* Persistent Rolling 8111 Logs & Mid-Match Recovery Panel */}
        <div
          className="p-4 rounded-xl border space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              <Database className="w-4 h-4 text-cyan-400 shrink-0" />
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <h2 className="text-xs font-extrabold uppercase tracking-wide">
                    8111 Telemetry Logs &amp; Mid-Match Recovery
                  </h2>
                  {logStatus && (
                    <span
                      className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold border"
                      style={{
                        backgroundColor: !logStatus.enabled
                          ? 'rgba(148,163,184,0.14)'
                          : logStatus.activeSessionId
                            ? 'rgba(239,68,68,0.18)'
                            : 'rgba(56,189,248,0.14)',
                        borderColor: !logStatus.enabled
                          ? '#64748b'
                          : logStatus.activeSessionId
                            ? '#ef4444'
                            : '#38bdf8',
                        color: !logStatus.enabled
                          ? '#cbd5e1'
                          : logStatus.activeSessionId
                            ? '#fca5a5'
                            : '#7dd3fc',
                      }}
                    >
                      {!logStatus.enabled ? 'PAUSED' : logStatus.activeSessionId ? 'REC' : 'STANDBY'}
                    </span>
                  )}
                  {logStatus?.hasCheckpoint && (
                    <span className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold border border-emerald-400/50 bg-emerald-500/15 text-emerald-300">
                      CHECKPOINT READY
                    </span>
                  )}
                </div>
                <p className="text-[10px] font-mono-tac truncate" style={{ color: 'var(--muted)' }}>
                  {logStatus?.logDir || 'Rolling NDJSON storage (oldest deleted automatically when full)'}
                </p>
              </div>
            </div>

            {logStatus && (
              <div className="flex items-center gap-2 flex-wrap">
                <button
                  disabled={savingLogCfg}
                  onClick={() => void updateLogConfig({ enabled: !logStatus.enabled })}
                  className="px-2.5 py-1 rounded-lg border text-[11px] font-bold flex items-center gap-1 cursor-pointer hover:brightness-110 disabled:opacity-50"
                  style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                >
                  {logStatus.enabled ? <Pause className="w-3 h-3" /> : <Play className="w-3 h-3" />}
                  <span>{logStatus.enabled ? 'Pause' : 'Resume'}</span>
                </button>
                {logStatus.sessionCount > 0 && (
                  <button
                    onClick={() => void handleClearAllLogs()}
                    className="px-2.5 py-1 rounded-lg border border-rose-500/40 bg-rose-500/10 text-rose-300 text-[11px] font-bold flex items-center gap-1 cursor-pointer hover:brightness-115"
                  >
                    <Trash2 className="w-3 h-3" />
                    <span>Clear All</span>
                  </button>
                )}
              </div>
            )}
          </div>

          {logStatus && (
            <>
              {/* Usage bar + rolling quota editor */}
              <div className="space-y-2">
                <div className="flex items-center justify-between text-[11px] font-mono-tac gap-2 flex-wrap">
                  <span>
                    Used: <b className="text-cyan-300">{logStatus.usedMB.toFixed(2)} MB</b> / <b>{logStatus.maxMB} MB</b>{' '}
                    ({logStatus.usagePct.toFixed(1)}%) · {logStatus.sessionCount} session(s)
                  </span>
                  {logStatus.prunedFiles > 0 && (
                    <span className="text-amber-300">
                      Rolled: {logStatus.prunedFiles} file(s) ({formatBytesCompact(logStatus.prunedBytes)})
                    </span>
                  )}
                </div>
                <div
                  className="h-2 w-full rounded-full overflow-hidden border"
                  style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                >
                  <div
                    className="h-full transition-all"
                    style={{
                      width: `${Math.min(100, Math.max(0, logStatus.usagePct))}%`,
                      backgroundColor: logStatus.usagePct >= 90 ? '#f59e0b' : '#22d3ee',
                    }}
                  />
                </div>

                <div className="flex flex-wrap items-center gap-2 pt-1">
                  <label htmlFor="live-log-max-mb-input" className="text-[11px]" style={{ color: 'var(--muted)' }}>
                    Max Storage (MB):
                  </label>
                  <input
                    id="live-log-max-mb-input"
                    type="number"
                    min={10}
                    max={51200}
                    value={maxMBInput}
                    onChange={(e) => setMaxMBInput(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') handleSaveMaxMB();
                    }}
                    className="w-24 px-2 py-1 rounded border text-xs font-mono-tac"
                    style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                  />
                  <button
                    disabled={savingLogCfg}
                    onClick={handleSaveMaxMB}
                    className="px-2.5 py-1 rounded text-[11px] font-bold cursor-pointer hover:brightness-110 disabled:opacity-50"
                    style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
                  >
                    Save
                  </button>
                  <div className="flex items-center gap-1 ml-1">
                    {[250, 750, 1500, 3000].map((preset) => (
                      <button
                        key={preset}
                        disabled={savingLogCfg}
                        onClick={() => void updateLogConfig({ maxMB: preset })}
                        className="px-2 py-0.5 rounded border text-[10px] font-mono-tac cursor-pointer hover:brightness-120 disabled:opacity-50"
                        style={{
                          backgroundColor: logStatus.maxMB === preset ? 'var(--accent-soft)' : 'var(--surface)',
                          borderColor: logStatus.maxMB === preset ? 'var(--accent)' : 'var(--border)',
                          color: logStatus.maxMB === preset ? 'var(--accent)' : 'var(--muted)',
                        }}
                      >
                        {preset}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              {/* Session List */}
              {logStatus.sessions.length > 0 ? (
                <div className="space-y-1.5 max-h-60 overflow-y-auto pr-1 pt-1">
                  {logStatus.sessions.map((sess) => (
                    <div
                      key={sess.id}
                      className="px-2.5 py-2 rounded-lg border flex flex-wrap items-center justify-between gap-2 text-[11px]"
                      style={{ backgroundColor: 'var(--surface)', borderColor: sess.active ? '#ef4444' : 'var(--border)' }}
                    >
                      <div className="min-w-0 space-y-0.5">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <span className="font-mono-tac font-bold text-slate-100">{sess.mapName || sess.mapId || 'Live Match'}</span>
                          {sess.craft && (
                            <span className="px-1.5 py-0.2 rounded font-mono-tac text-[9px] uppercase bg-sky-500/15 border border-sky-400/40 text-sky-300">
                              {sess.craft.replace(/_/g, '-')}
                            </span>
                          )}
                          {sess.active && (
                            <span className="px-1.5 py-0.2 rounded font-mono-tac text-[9px] bg-red-500/20 border border-red-400/50 text-red-300">
                              ACTIVE
                            </span>
                          )}
                          {(sess.resumedCount ?? 0) > 0 && (
                            <span className="px-1.5 py-0.2 rounded font-mono-tac text-[9px] bg-amber-500/20 border border-amber-400/50 text-amber-300">
                              RESUMED ×{sess.resumedCount}
                            </span>
                          )}
                        </div>
                        <div className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                          {formatSessionTime(sess.startedAtMs)} · {formatMatchClock(sess.hudClockSec ?? 0)} · {sess.tickCount} ticks · {sess.hudEventCount} hud · {sess.segments} seg · {formatBytesCompact(sess.sizeBytes)}
                          {(sess.prunedSegments ?? 0) > 0 ? ` (${sess.prunedSegments} rolled)` : ''}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <a
                          href={`/api/live/logs/sessions/${encodeURIComponent(sess.id)}/download`}
                          download={`wt8111_${sess.id}.jsonl`}
                          className="px-2 py-1 rounded border text-[10px] font-bold flex items-center gap-1 hover:brightness-120"
                          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                        >
                          <Download className="w-3 h-3" />
                          <span>.jsonl</span>
                        </a>
                        <button
                          onClick={() => void handleDeleteSession(sess.id)}
                          title="Delete session"
                          className="p-1 rounded border border-rose-500/30 bg-rose-500/10 text-rose-300 cursor-pointer hover:brightness-125"
                        >
                          <Trash2 className="w-3 h-3" />
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="text-[11px] font-mono-tac pt-1" style={{ color: 'var(--muted)' }}>
                  No saved 8111 sessions yet. Sessions start automatically whenever you enter a match.
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
};
