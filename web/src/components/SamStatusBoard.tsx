import { translate } from '../i18n';
import React, { useMemo } from 'react';
import { Compass, Flame, ShieldAlert, Skull, Target, X } from 'lucide-react';
import { InfoTip } from './ui/InfoTip';
import { centerBesidePanel, isPhone } from '../utils/phone';
import { resolveMapAssetUrls } from '../utils/tactical';
import { useTacStore } from '../store/useTacStore';
import type { NEMapBundle, SamSite } from '../types';

interface SamStatusBoardProps {
  bundle: NEMapBundle;
}

const STATUS_RANK: Record<string, number> = {
  hot: 0,
  alive: 1,
  degraded: 2,
  unknown: 3,
  dead: 4,
};

function badgeForStatus(status: string) {
  switch (status) {
    case 'hot':
      return { lbl: translate('HOT'), bg: 'rgba(239,68,68,0.24)', border: '#ef4444', color: '#fecaca' };
    case 'alive':
      return { lbl: translate('LIVE'), bg: 'rgba(16,185,129,0.2)', border: '#10b981', color: '#a7f3d0' };
    case 'degraded':
      return { lbl: translate('DMG'), bg: 'rgba(245,158,11,0.2)', border: '#f59e0b', color: '#fde68a' };
    case 'dead':
      return { lbl: translate('DEAD'), bg: 'rgba(71,85,105,0.3)', border: '#64748b', color: '#94a3b8' };
    default:
      return { lbl: translate('UNCONF'), bg: 'rgba(15,23,42,0.8)', border: 'rgba(100,116,139,0.45)', color: '#94a3b8' };
  }
}

export const SamStatusBoard: React.FC<SamStatusBoardProps> = ({ bundle }) => {
  const ui = useTacStore((s) => s.ui);
  const live = useTacStore((s) => s.live);
  const samBoardOpen = useTacStore((s) => s.samBoardOpen);
  const setSamBoardOpen = useTacStore((s) => s.setSamBoardOpen);
  const startPoiGuide = useTacStore((s) => s.startPoiGuide);
  const toggleKilled = useTacStore((s) => s.toggleKilled);
  const setCamera = useTacStore((s) => s.setCamera);
  const focusMap = (x: number, z: number, zoom: number) =>
    setCamera(...centerBesidePanel(x, z, zoom, resolveMapAssetUrls(bundle, ui.mapId).spanKm), zoom);
  const selectTarget = useTacStore((s) => s.selectTarget);

  const guide = (key: string) => {
    startPoiGuide(key);
    if (isPhone()) setSamBoardOpen(false); // both panels use the same spot
  };
  const killedSet = useMemo(() => new Set(ui.killedIds), [ui.killedIds]);

  const rows = useMemo(() => {
    const enemySams = (bundle.sams ?? []).filter((s: SamSite) => s.team !== ui.myTeam);
    return enemySams
      .map((s) => {
        const st = live.inMatch ? live.samStatuses?.[s.key] : undefined;
        const rot = live.samRotations?.[s.key] ?? st?.rotation;
        const manualDead = killedSet.has(s.key);
        const effStatus = manualDead ? 'dead' : st?.status || 'unknown';
        const radTot = st?.radarsTotal ?? Math.max(1, (s.subs ?? []).filter((u) => u.role === 'T' || u.role === 'S').length);
        const radDead = st?.radarsKilled ?? (manualDead ? radTot : 0);
        const telTot = st?.launchersTotal ?? (s.subs ?? []).filter((u) => u.role === 'L').length;
        const telDead = st?.launchersKilled ?? 0;
        return {
          site: s,
          st,
          rot,
          effStatus,
          manualDead,
          radTot,
          radDead,
          telTot,
          telDead,
        };
      })
      .sort((a, b) => {
        const ra = STATUS_RANK[a.effStatus] ?? 3;
        const rb = STATUS_RANK[b.effStatus] ?? 3;
        if (ra !== rb) return ra - rb;
        const la = a.rot?.locked && a.effStatus !== 'dead' ? 1 : 0;
        const lb = b.rot?.locked && b.effStatus !== 'dead' ? 1 : 0;
        if (lb !== la) return lb - la;
        if ((b.st?.kills ?? 0) !== (a.st?.kills ?? 0)) return (b.st?.kills ?? 0) - (a.st?.kills ?? 0);
        return a.site.lbl.localeCompare(b.site.lbl);
      });
  }, [bundle.sams, ui.myTeam, live.inMatch, live.samStatuses, live.samRotations, killedSet]);

  const lockedAliveCount = useMemo(
    () => rows.filter((r) => r.rot?.locked && r.effStatus !== 'dead').length,
    [rows],
  );

  const enemyAews = useMemo(
    () => (bundle.aews ?? []).filter((a) => a.team !== ui.myTeam),
    [bundle.aews, ui.myTeam],
  );

  if (!samBoardOpen) return null;

  const sysSummary = live.inMatch ? live.samSystemSummary ?? [] : [];

  const fmtAge = (sec?: number) => {
    if (!sec || sec < 5) return '';
    if (sec < 60) return `${Math.round(sec)}s ago`;
    return `${Math.round(sec / 60)}m ago`;
  };

  return (
    <div
      className="phone-sheet mt-1.5 w-[332px] max-w-[calc(100vw-24px)] rounded-xl border shadow-2xl backdrop-blur-md p-2.5 space-y-2 pointer-events-auto z-20"
      style={{ backgroundColor: 'var(--glass-strong)', borderColor: 'var(--border-strong)', color: '#f1f5f9' }}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-extrabold text-rose-300">
          <ShieldAlert className="w-3.5 h-3.5 text-red-400" />
          <span>{translate('Enemy SAM Liveness (')}{rows.length})</span>
          {lockedAliveCount > 0 && (
            <span
              title="Enemy SAM pads whose exact radar orientation is LOCKED and ready for pinpoint Guide POI"
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-extrabold border bg-emerald-500/20 border-emerald-400/70 text-emerald-200"
            >
              <Compass className="w-2.5 h-2.5" />
              {lockedAliveCount} LOCKED
            </span>
          )}
          <InfoTip
            title="SAM Liveness Key"
            content={
              <div className="space-y-0.5 text-[10.5px]">
                <div><b className="text-red-400">{translate('HOT')}</b> — Confirmed recent kills or intercepts</div>
                <div><b className="text-emerald-400">{translate('LIVE')}</b> — Active emitter or spotted</div>
                <div><b className="text-amber-300">{translate('DMG')}</b> — Partial radars destroyed</div>
                <div><b className="text-slate-300">{translate('DEAD')}</b> — All radars or site destroyed</div>
                <div><b className="text-slate-400">{translate('UNCONF')}</b> — No recent contact</div>
                <div><b className="text-orange-300">(N?)</b> — Unattributed teammate radar kills</div>
              </div>
            }
          />
        </div>
        <button
          onClick={() => setSamBoardOpen(false)}
          className="p-1.5 min-h-[28px] min-w-[28px] flex items-center justify-center rounded hover:bg-white/10 text-slate-400 hover:text-white cursor-pointer"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>

      {/* System Attrition Chips */}
      {sysSummary.length > 0 && (
        <div className="flex phone:hidden flex-wrap gap-1">
          {sysSummary.map((sy) => {
            const hasTot = (sy.radarsTotal ?? 0) > 0;
            const rem = sy.radarsRemaining ?? Math.max(0, (sy.radarsTotal ?? 0) - sy.radarsKilled);
            const allDead = hasTot && rem === 0;
            return (
              <span
                key={sy.system}
                title={
                  sy.unattributedRadarsKilled
                    ? `${sy.unattributedRadarsKilled} radar kill(s) by teammates not pinned to a specific pad`
                    : undefined
                }
                className="px-1.5 py-0.5 rounded border text-[9px] font-mono-tac"
                style={{
                  backgroundColor: allDead ? 'rgba(30,41,59,0.7)' : 'rgba(15,23,42,0.88)',
                  borderColor: allDead ? '#475569' : sy.hotCount > 0 ? '#ef4444' : 'var(--border)',
                  color: allDead ? '#94a3b8' : '#cbd5e1',
                }}
              >
                <b className={allDead ? 'text-slate-300 line-through' : 'text-white'}>{sy.system}</b>{' '}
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
                    {sy.deadCount > 0 && <span className="text-slate-400">{sy.deadCount}D </span>}
                    {sy.radarsKilled > 0 && <span className="text-amber-300">-{sy.radarsKilled}R</span>}
                  </>
                )}
                {sy.coverKilled > 0 && <span className="text-fuchsia-300"> -{sy.coverKilled}C</span>}
              </span>
            );
          })}
        </div>
      )}

      {/* Scrollable Enemy SAM Rows */}
      <div className="max-h-72 phone:max-h-none overflow-y-auto space-y-1 pr-0.5">
        {rows.map(({ site, st, rot, effStatus, manualDead, radTot, radDead, telTot, telDead }) => {
          const b = badgeForStatus(effStatus);
          const isSel = ui.selectedTargetKey === site.key;
          const isRotLocked = Boolean(rot?.locked && effStatus !== 'dead');
          return (
            <div
              key={site.key}
              className="p-1.5 rounded-lg border flex items-center justify-between gap-1.5 text-[10px]"
              style={{
                backgroundColor: isSel
                  ? 'rgba(56,189,248,0.14)'
                  : isRotLocked
                    ? 'rgba(16,185,129,0.1)'
                    : 'rgba(15,23,42,0.82)',
                borderColor: isSel
                  ? '#38bdf8'
                  : isRotLocked
                    ? 'rgba(52,211,153,0.75)'
                    : effStatus === 'hot'
                      ? 'rgba(239,68,68,0.65)'
                      : 'var(--border)',
                opacity: effStatus === 'dead' ? 0.58 : 1,
              }}
            >
              <button
                onClick={() => {
                  selectTarget(site.key);
                  focusMap(site.x, site.z, Math.max(ui.camera.zoom, 5));
                }}
                className="flex-1 min-w-0 text-left cursor-pointer"
              >
                <div className="flex items-center gap-1.5">
                  <span
                    className="px-1 py-0.2 rounded font-mono-tac text-[8px] font-bold border shrink-0"
                    style={{ backgroundColor: b.bg, borderColor: b.border, color: b.color }}
                  >
                    {b.lbl}
                  </span>
                  <span className={`font-bold truncate ${effStatus === 'dead' ? 'line-through text-slate-400' : 'text-white'}`}>
                    {site.lbl}
                  </span>
                  {isRotLocked && rot && (
                    <span
                      title={
                        rot.source === 'auto_8111'
                          ? `Exact radar coords LOCKED via 8111 (${rot.matchedObs} unit, ±${rot.errorM.toFixed(1)}m)`
                          : `Manual T-Pod lock (${Math.round(rot.deltaDeg)}°)`
                      }
                      className="inline-flex items-center gap-0.5 px-1 py-0.2 rounded font-mono-tac text-[8px] font-extrabold border shrink-0"
                      style={{
                        backgroundColor: rot.source === 'auto_8111' ? 'rgba(16,185,129,0.25)' : 'rgba(56,189,248,0.2)',
                        borderColor: rot.source === 'auto_8111' ? '#34d399' : '#38bdf8',
                        color: rot.source === 'auto_8111' ? '#6ee7b7' : '#bae6fd',
                      }}
                    >
                      <Compass className="w-2.5 h-2.5" />
                      {Math.round(rot.deltaDeg)}°
                    </span>
                  )}
                  {effStatus === 'dead' && st?.coverHot && (
                    <span
                      className="px-1 py-0.2 rounded font-mono-tac text-[8px] font-bold border shrink-0"
                      style={{ backgroundColor: 'rgba(249,115,22,0.2)', borderColor: '#f97316', color: '#fed7aa' }}
                    >
                      SHORAD
                    </span>
                  )}
                  {effStatus === 'hot' && st && st.kills > 0 && (
                    <span className="inline-flex items-center text-red-400 font-mono-tac font-bold shrink-0">
                      <Flame className="w-2.5 h-2.5" />
                      {st.kills}
                    </span>
                  )}
                </div>
                <div className="font-mono-tac text-[9px] text-slate-400 mt-0.5 truncate">
                  {site.g}-KP{site.kp} · RDR {Math.max(0, radTot - radDead)}/{radTot}
                  {telTot > 0 && ` · TEL ${Math.max(0, telTot - telDead)}/${telTot}`}
                  {st?.lastActiveAgeSec ? ` · ${fmtAge(st.lastActiveAgeSec)}` : ''}
                </div>
              </button>

              <div className="flex items-center gap-1 shrink-0">
                <button
                  onClick={() => guide(site.key)}
                  title={translate('Guide accurate POI on {site} (Radars First)', { site: site.lbl })}
                  className="inline-flex items-center gap-0.5 px-1.5 py-1 rounded border font-bold cursor-pointer hover:brightness-125"
                  style={{ backgroundColor: 'rgba(16,185,129,0.2)', borderColor: '#34d399', color: '#6ee7b7' }}
                >
                  <Target className="w-2.5 h-2.5" />
                  <span>POI</span>
                </button>
                <button
                  onClick={() => toggleKilled(site.key)}
                  title={manualDead ? translate('Restore active') : translate('Mark site destroyed')}
                  className="p-1 rounded border cursor-pointer hover:brightness-125"
                  style={{
                    backgroundColor: manualDead ? 'rgba(16,185,129,0.14)' : 'rgba(239,68,68,0.14)',
                    borderColor: manualDead ? '#10b981' : 'rgba(239,68,68,0.45)',
                    color: manualDead ? '#6ee7b7' : '#fca5a5',
                  }}
                >
                  <Skull className="w-2.5 h-2.5" />
                </button>
              </div>
            </div>
          );
        })}
      </div>
      {/* Enemy AEW Radars Subsection */}
      {enemyAews.length > 0 && (
        <div className="pt-1.5 border-t border-slate-800 space-y-1">
          <div className="text-[10px] font-bold uppercase tracking-wider text-purple-300">
            Enemy AEWs ({enemyAews.length})
          </div>
          <div className="space-y-1">
            {enemyAews.map((aew) => {
              const ast = live.inMatch ? live.aewStatuses?.[aew.key] : undefined;
              const manualDead = killedSet.has(aew.key);
              const eff = manualDead ? 'dead' : ast?.status || 'unknown';
              const b = badgeForStatus(eff);
              return (
                <div
                  key={aew.key}
                  className="p-1.5 rounded-lg border flex items-center justify-between gap-1.5 text-[10px]"
                  style={{
                    backgroundColor: 'rgba(15,23,42,0.82)',
                    borderColor: eff === 'alive' ? 'rgba(192,132,252,0.5)' : 'var(--border)',
                    opacity: eff === 'dead' ? 0.58 : 1,
                  }}
                >
                  <button
                    onClick={() => {
                      selectTarget(aew.key);
                      focusMap(aew.x, aew.z, Math.max(ui.camera.zoom, 6));
                    }}
                    className="flex-1 min-w-0 text-left cursor-pointer"
                  >
                    <div className="flex items-center gap-1.5">
                      <span
                        className="px-1 py-0.2 rounded font-mono-tac text-[8px] font-bold border shrink-0"
                        style={{ backgroundColor: b.bg, borderColor: b.border, color: b.color }}
                      >
                        {b.lbl}
                      </span>
                      <span className={`font-bold truncate ${eff === 'dead' ? 'line-through text-slate-400' : 'text-purple-100'}`}>
                        {aew.lbl}
                      </span>
                    </div>
                    <div className="font-mono-tac text-[9px] text-slate-400 mt-0.5 truncate">
                      {aew.g}-KP{aew.kp}
                    </div>
                  </button>
                  <div className="flex items-center gap-1 shrink-0">
                    <button
                      onClick={() => guide(aew.key)}
                      title={`Guide accurate POI on ${aew.lbl}`}
                      className="inline-flex items-center gap-0.5 px-1.5 py-1 rounded border font-bold cursor-pointer hover:brightness-125"
                      style={{ backgroundColor: 'rgba(16,185,129,0.2)', borderColor: '#34d399', color: '#6ee7b7' }}
                    >
                      <Target className="w-2.5 h-2.5" />
                      <span>POI</span>
                    </button>
                    <button
                      onClick={() => toggleKilled(aew.key)}
                      title={manualDead ? 'Restore active' : 'Mark AEW destroyed'}
                      className="p-1 rounded border cursor-pointer hover:brightness-125"
                      style={{
                        backgroundColor: manualDead ? 'rgba(16,185,129,0.14)' : 'rgba(239,68,68,0.14)',
                        borderColor: manualDead ? '#10b981' : 'rgba(239,68,68,0.45)',
                        color: manualDead ? '#6ee7b7' : '#fca5a5',
                      }}
                    >
                      <Skull className="w-2.5 h-2.5" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
};
