import { translate } from '../i18n';
import React from 'react';
import {
  Check,
  CheckCircle2,
  Crosshair,
  Flame,
  Lock,
  MousePointerClick,
  SkipForward,
  Target,
  Volume2,
  VolumeX,
  X,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { LiveSamStatus, SamSite } from '../types';
import {
  formatNudge,
  getOrdnanceProfile,
  ORDNANCE_SPLASH_PROFILES,
  recommendOrdnanceForCraft,
  type PoiSubTarget,
} from '../utils/ordnanceSplash';

interface PoiGuideHUDProps {
  site: SamSite;
  subTargets: PoiSubTarget[];
  activeSub: PoiSubTarget;
  spiPos: { xKm: number; zKm: number; isSim: boolean } | null;
  samStatus?: LiveSamStatus;
  onMarkDeadAndNext?: () => void;
  nextAliveLabel?: string;
}

export const PoiGuideHUD: React.FC<PoiGuideHUDProps> = ({
  site,
  subTargets,
  activeSub,
  spiPos,
  samStatus,
  onMarkDeadAndNext,
  nextAliveLabel,
}) => {
  const poiGuide = useTacStore((s) => s.poiGuide);
  const live = useTacStore((s) => s.live);
  const aircraftCatalog = useTacStore((s) => s.aircraftCatalog);

  const stopPoiGuide = useTacStore((s) => s.stopPoiGuide);
  const setPoiGuideSub = useTacStore((s) => s.setPoiGuideSub);
  const completeAndAdvancePoiSub = useTacStore((s) => s.completeAndAdvancePoiSub);
  const setPoiGuideWeapon = useTacStore((s) => s.setPoiGuideWeapon);
  const setPoiGuideAutoZoom = useTacStore((s) => s.setPoiGuideAutoZoom);
  const setPoiGuideAudioTone = useTacStore((s) => s.setPoiGuideAudioTone);
  const setPoiGuideSimSpi = useTacStore((s) => s.setPoiGuideSimSpi);

  if (!poiGuide?.active) return null;

  const weapon = getOrdnanceProfile(poiGuide.weaponId);
  const lethalM = poiGuide.customRadiusM && poiGuide.customRadiusM > 0 ? poiGuide.customRadiusM : weapon.lethalM;
  const rec = recommendOrdnanceForCraft(live.playerCraft, aircraftCatalog);

  const orderedSubIds = subTargets.map((st) => st.id);
  const radarSubs = subTargets.filter((st) => st.isRadar);
  const allRadarsDone = radarSubs.length > 0 && radarSubs.every((r) => poiGuide.completedSubIds.includes(r.id));
  const doneSet = new Set(poiGuide.completedSubIds);

  const nudge = spiPos ? formatNudge(spiPos.xKm, spiPos.zKm, activeSub.xKm, activeSub.zKm) : null;
  const inKillZone = nudge !== null && nudge.distM <= lethalM;
  const isClose = nudge !== null && nudge.distM <= lethalM * 2.1;

  // Multi-kill detector: count ALL uncompleted sub-units inside the current blast circle!
  const inBlastSubs = spiPos
    ? subTargets.filter((st) => Math.hypot(st.xKm - spiPos.xKm, st.zKm - spiPos.zKm) * 1000 <= lethalM)
    : [];
  const inBlastCount = inBlastSubs.length;

  const progressPct = nudge
    ? Math.max(0, Math.min(100, Math.round((1 - Math.max(0, nudge.distM - lethalM) / 350) * 100)))
    : 0;

  const bannerColor = !nudge
    ? '#38bdf8'
    : inKillZone
      ? '#34d399'
      : isClose
        ? '#facc15'
        : '#fb923c';

  const bannerBg = !nudge
    ? 'rgba(14, 165, 233, 0.14)'
    : inKillZone
      ? 'rgba(16, 185, 129, 0.22)'
      : isClose
        ? 'rgba(250, 204, 21, 0.16)'
        : 'rgba(249, 115, 22, 0.16)';

  const statusPill = (() => {
    const st = samStatus?.status;
    if (st === 'hot') return { lbl: `${translate('HOT')} ☠${samStatus?.kills ?? 0}`, col: '#fecaca', bg: 'rgba(239,68,68,0.28)', bdr: '#ef4444' };
    if (st === 'degraded') return { lbl: `${translate('DMG')} ${samStatus?.radarsKilled ?? 0}/${samStatus?.radarsTotal ?? 1}R`, col: '#fde68a', bg: 'rgba(245,158,11,0.22)', bdr: '#f59e0b' };
    if (st === 'alive') return { lbl: translate('LIVE'), col: '#a7f3d0', bg: 'rgba(16,185,129,0.2)', bdr: '#10b981' };
    if (st === 'dead') return { lbl: translate('DEAD'), col: '#cbd5e1', bg: 'rgba(71,85,105,0.35)', bdr: '#64748b' };
    return { lbl: translate('UNCONF'), col: '#94a3b8', bg: 'rgba(15,23,42,0.75)', bdr: 'rgba(100,116,139,0.45)' };
  })();

  const sortedWeapons = [
    ...ORDNANCE_SPLASH_PROFILES.filter((p) => rec.recommendedIds.includes(p.id)),
    ...ORDNANCE_SPLASH_PROFILES.filter((p) => !rec.recommendedIds.includes(p.id)),
  ];

  const remainingRadars = radarSubs.filter((r) => !doneSet.has(r.id) && r.id !== activeSub.id);
  const nextBtnLabel = allRadarsDone
    ? activeSub.isRadar
      ? translate('Continue to TELs')
      : translate('Tasked → Next Unit')
    : remainingRadars.length > 0
      ? `Released → ${remainingRadars[0].shortLabel} (Space)`
      : translate('Mark {unit} Done (Space)', { unit: activeSub.shortLabel });

  return (
    <div
      className="absolute bottom-24 left-1/2 -translate-x-1/2 z-30 w-[min(740px,calc(100%-28px))] rounded-xl border shadow-2xl backdrop-blur-md p-2.5 space-y-2 pointer-events-auto"
      style={{
        backgroundColor: 'rgba(6, 12, 22, 0.96)',
        borderColor: inKillZone ? '#34d399' : '#38bdf8',
        boxShadow: inKillZone ? '0 0 28px rgba(52, 211, 153, 0.25)' : '0 10px 30px rgba(0, 0, 0, 0.6)',
      }}
    >
      {/* Header Row */}
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <div className="flex items-center gap-2 min-w-0">
          <span className="w-6 h-6 rounded-md flex items-center justify-center bg-emerald-500/20 border border-emerald-400/60 text-emerald-300 shrink-0">
            <Target className="w-3.5 h-3.5" />
          </span>
          <span className="text-xs font-extrabold text-white truncate">
            {translate('POI GUIDE:')} {site.lbl}
          </span>
          <span className="text-[10px] font-mono-tac text-amber-300 shrink-0">
            {site.g}-KP{site.kp}
          </span>
          <span
            className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold border shrink-0"
            style={{ backgroundColor: statusPill.bg, borderColor: statusPill.bdr, color: statusPill.col }}
          >
            {statusPill.lbl}
          </span>
          {spiPos?.isSim && (
            <span className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold bg-violet-500/25 border border-violet-400/60 text-violet-200 shrink-0">
              {translate('SIM MODE')}
            </span>
          )}
        </div>

        <div className="flex items-center gap-1 text-[10px]">
          {!(live.inMatch && live.detectedMode === 'nuclear_escalation' && live.spi) && (
            <button
              onClick={() => {
                if (poiGuide.simSpi !== undefined) {
                  setPoiGuideSimSpi(undefined);
                } else {
                  setPoiGuideSimSpi({
                    xKm: activeSub.xKm + 0.14,
                    zKm: activeSub.zKm - 0.11,
                  });
                }
              }}
              title={translate('Toggle offline click-to-place Simulated POI rehearsal mode')}
              className="inline-flex items-center gap-1 px-2 py-1 rounded border font-bold cursor-pointer hover:brightness-110"
              style={{
                backgroundColor: poiGuide.simSpi !== undefined ? 'rgba(139,92,246,0.28)' : 'rgba(15,23,42,0.85)',
                borderColor: poiGuide.simSpi !== undefined ? '#a78bfa' : 'var(--border)',
                color: poiGuide.simSpi !== undefined ? '#ddd6fe' : '#cbd5e1',
              }}
            >
              <MousePointerClick className="w-3 h-3" />
              <span>{poiGuide.simSpi !== undefined ? translate('Exit Sim') : translate('Sim POI')}</span>
            </button>
          )}
          <button
            onClick={() => setPoiGuideAutoZoom(!poiGuide.autoZoom)}
            title={translate('Auto-zoom tighter as your POI moves closer to the active radar')}
            className="inline-flex items-center gap-1 px-2 py-1 rounded border font-bold cursor-pointer hover:brightness-110"
            style={{
              backgroundColor: poiGuide.autoZoom ? 'rgba(16,185,129,0.22)' : 'rgba(15,23,42,0.85)',
              borderColor: poiGuide.autoZoom ? '#34d399' : 'var(--border)',
              color: poiGuide.autoZoom ? '#6ee7b7' : '#94a3b8',
            }}
          >
            <Lock className="w-3 h-3" />
            <span>{translate('Auto-Zoom')}</span>
          </button>
          <button
            onClick={() => setPoiGuideAudioTone(!poiGuide.audioTone)}
            title={translate('Play soft lock chime when POI enters lethal bomb blast radius')}
            className="p-1 rounded border cursor-pointer hover:brightness-110"
            style={{
              backgroundColor: poiGuide.audioTone ? 'rgba(56,189,248,0.18)' : 'rgba(15,23,42,0.85)',
              borderColor: poiGuide.audioTone ? '#38bdf8' : 'var(--border)',
              color: poiGuide.audioTone ? '#7dd3fc' : '#64748b',
            }}
          >
            {poiGuide.audioTone ? <Volume2 className="w-3.5 h-3.5" /> : <VolumeX className="w-3.5 h-3.5" />}
          </button>
          <button
            onClick={() => stopPoiGuide()}
            title={translate('Exit Precision POI Guidance (Esc)')}
            className="inline-flex items-center gap-0.5 px-2 py-1 rounded border font-bold cursor-pointer hover:brightness-110 text-slate-300"
            style={{ backgroundColor: 'rgba(15,23,42,0.85)', borderColor: 'var(--border)' }}
          >
            <X className="w-3 h-3" />
            <span>Esc</span>
          </button>
        </div>
      </div>

      {/* Kill-Solution Banner */}
      <div
        className="px-3 py-2 rounded-lg border flex flex-wrap items-center justify-between gap-2"
        style={{ backgroundColor: bannerBg, borderColor: bannerColor }}
      >
        <div className="flex items-center gap-2 min-w-0">
          {inKillZone ? (
            <CheckCircle2 className="w-4 h-4 shrink-0 text-emerald-300" />
          ) : (
            <Crosshair className="w-4 h-4 shrink-0" style={{ color: bannerColor }} />
          )}
          <div className="min-w-0">
            <div className="text-xs font-extrabold font-mono-tac tracking-wide" style={{ color: bannerColor }}>
              {!nudge
                ? poiGuide.simSpi !== undefined
                  ? translate('CLICK MAP NEAR {unit} TO PLACE SIMULATED POI', { unit: activeSub.label })
                  : translate('PLACE POI IN WAR THUNDER NEAR {grid}-KP{kp} ({unit})', { grid: site.g, kp: site.kp, unit: activeSub.label })
                : inKillZone
                  ? translate('KILL SOLUTION — RELEASE {weapon} ({dist}m ≤ {radius}m)', { weapon: weapon.shortName.toUpperCase(), dist: Math.round(nudge.distM), radius: lethalM })
                  : translate('{arrow} MOVE POI {dist}m {dir} ({delta})', { arrow: nudge.arrow, dist: Math.round(nudge.distM), dir: nudge.cardinal, delta: nudge.deltaText })}
            </div>
            {nudge && (
              <div className="flex items-center gap-2 mt-1">
                <div className="w-44 h-1.5 rounded-full bg-slate-800 overflow-hidden">
                  <div
                    className="h-full transition-all duration-150"
                    style={{ width: `${progressPct}%`, backgroundColor: bannerColor }}
                  />
                </div>
                <span className="text-[10px] font-mono-tac text-slate-300">
                  {translate('Target:')} <b className="text-amber-300">{activeSub.label}</b> {translate('· Lethal')} {lethalM}m
                </span>
              </div>
            )}
          </div>
        </div>

        {inBlastCount > 1 && (
          <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-emerald-500/25 border border-emerald-400 text-emerald-200 font-mono-tac text-[10px] font-extrabold shrink-0">
            <Flame className="w-3 h-3" />
            {inBlastCount} {translate('IN BLAST!')}
          </span>
        )}
      </div>

      {/* Dual-Radar-First Sub-Unit Queue Strip */}
      <div className="flex items-center gap-1 overflow-x-auto pb-0.5">
        {subTargets.map((st) => {
          const isActive = st.id === activeSub.id;
          const isDone = doneSet.has(st.id);
          const dM = spiPos ? Math.hypot(st.xKm - spiPos.xKm, st.zKm - spiPos.zKm) * 1000 : null;
          const willKill = dM !== null && dM <= lethalM;
          const borderCol = isActive
            ? willKill
              ? '#34d399'
              : '#facc15'
            : willKill
              ? '#10b981'
              : isDone
                ? 'rgba(52,211,153,0.4)'
                : st.isRadar
                  ? 'rgba(250,204,21,0.45)'
                  : 'var(--border)';
          const bgCol = isActive
            ? willKill
              ? 'rgba(16,185,129,0.28)'
              : 'rgba(250,204,21,0.2)'
            : isDone
              ? 'rgba(16,185,129,0.1)'
              : 'rgba(15,23,42,0.85)';

          return (
            <button
              key={st.id}
              onClick={() => setPoiGuideSub(st.id)}
              className="px-2 py-1 rounded border text-[10px] font-mono-tac flex items-center gap-1 shrink-0 cursor-pointer hover:brightness-115 transition"
              style={{
                backgroundColor: bgCol,
                borderColor: borderCol,
                color: isActive ? '#ffffff' : isDone ? '#6ee7b7' : st.isRadar ? '#fde68a' : '#cbd5e1',
                opacity: isDone && !isActive ? 0.72 : 1,
              }}
            >
              {isDone && <Check className="w-2.5 h-2.5 text-emerald-400" />}
              <span className="font-bold">{st.shortLabel}</span>
              {dM !== null && (
                <span className={willKill ? 'text-emerald-300 font-bold' : 'text-slate-400'}>
                  {willKill ? `★${Math.round(dM)}m` : `${Math.round(dM)}m`}
                </span>
              )}
            </button>
          );
        })}
      </div>

      {/* Weapon Splash Selector + Action Row (compact single row) */}
      <div className="flex items-center justify-between gap-2 pt-1 border-t border-slate-800 flex-nowrap overflow-x-auto">
        <div className="flex items-center gap-1 shrink-0">
          {sortedWeapons.slice(0, 4).map((wp) => {
            const active = wp.id === poiGuide.weaponId && !poiGuide.customRadiusM;
            const isRec = rec.recommendedIds.includes(wp.id);
            return (
              <button
                key={wp.id}
                onClick={() => setPoiGuideWeapon(wp.id, undefined)}
                title={`${wp.name} — ${translate('Lethal')} ${wp.lethalM}m / ${translate('Damage')} ${wp.damageM}m (${wp.note})`}
                className="px-1.5 py-0.5 rounded border text-[10px] font-mono-tac cursor-pointer hover:brightness-115 whitespace-nowrap"
                style={{
                  backgroundColor: active ? 'rgba(56,189,248,0.24)' : 'rgba(15,23,42,0.85)',
                  borderColor: active ? '#38bdf8' : isRec ? 'rgba(52,211,153,0.45)' : 'var(--border)',
                  color: active ? '#e0f2fe' : isRec ? '#a7f3d0' : '#94a3b8',
                }}
              >
                {wp.shortName} <span className="opacity-70">{wp.lethalM}m</span>
              </button>
            );
          })}
          <select
            value={poiGuide.weaponId}
            onChange={(e) => setPoiGuideWeapon(e.target.value, undefined)}
            title={translate('Select any SEAD ordnance splash preset')}
            className="px-1.5 py-0.5 rounded border text-[10px] font-mono-tac outline-none cursor-pointer max-w-[140px]"
            style={{ backgroundColor: 'rgba(15,23,42,0.95)', borderColor: 'var(--border)', color: '#cbd5e1' }}
          >
            {ORDNANCE_SPLASH_PROFILES.map((wp) => (
              <option key={wp.id} value={wp.id}>
                {wp.shortName} ({wp.lethalM}m)
              </option>
            ))}
          </select>
          <button
            onClick={() => setPoiGuideWeapon(poiGuide.weaponId, Math.max(5, lethalM - 5))}
            className="px-1 py-0.5 rounded border text-[10px] font-mono-tac cursor-pointer bg-slate-900 border-slate-700 text-slate-300"
            title={translate('Decrease custom lethal radius by 5m')}
          >
            -5
          </button>
          <button
            onClick={() => setPoiGuideWeapon(poiGuide.weaponId, Math.min(120, lethalM + 5))}
            className="px-1 py-0.5 rounded border text-[10px] font-mono-tac cursor-pointer bg-slate-900 border-slate-700 text-slate-300"
            title={translate('Increase custom lethal radius by 5m')}
          >
            +5
          </button>
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {allRadarsDone && onMarkDeadAndNext && (
            <button
              onClick={onMarkDeadAndNext}
              className="px-2 py-1 rounded-md border text-[10px] font-bold cursor-pointer hover:brightness-115 bg-red-500/20 border-red-400/70 text-red-200 whitespace-nowrap"
            >
              {translate('Mark Dead')}{nextAliveLabel ? ` → ${nextAliveLabel}` : ''}
            </button>
          )}
          <button
            onClick={() => completeAndAdvancePoiSub(orderedSubIds)}
            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-extrabold cursor-pointer hover:brightness-110 shadow whitespace-nowrap"
            style={{
              backgroundColor: inKillZone ? '#34d399' : '#38bdf8',
              color: '#040810',
            }}
          >
            <SkipForward className="w-3.5 h-3.5" />
            <span>{nextBtnLabel}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
