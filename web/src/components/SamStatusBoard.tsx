import { translate } from '../i18n';
import React, { useMemo } from 'react';
import { Flame, ShieldAlert, Skull, Target, X } from 'lucide-react';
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
  const selectTarget = useTacStore((s) => s.selectTarget);

  const killedSet = useMemo(() => new Set(ui.killedIds), [ui.killedIds]);

  const rows = useMemo(() => {
    const enemySams = (bundle.sams ?? []).filter((s: SamSite) => s.team !== ui.myTeam);
    return enemySams
      .map((s) => {
        const st = live.inMatch ? live.samStatuses?.[s.key] : undefined;
        const manualDead = killedSet.has(s.key);
        const effStatus = manualDead ? 'dead' : st?.status || 'unknown';
        const radTot = st?.radarsTotal ?? Math.max(1, (s.subs ?? []).filter((u) => u.role === 'T' || u.role === 'S').length);
        const radDead = st?.radarsKilled ?? (manualDead ? radTot : 0);
        const telTot = st?.launchersTotal ?? (s.subs ?? []).filter((u) => u.role === 'L').length;
        const telDead = st?.launchersKilled ?? 0;
        return {
          site: s,
          st,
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
        if ((b.st?.kills ?? 0) !== (a.st?.kills ?? 0)) return (b.st?.kills ?? 0) - (a.st?.kills ?? 0);
        return a.site.lbl.localeCompare(b.site.lbl);
      });
  }, [bundle.sams, ui.myTeam, live.inMatch, live.samStatuses, killedSet]);

  if (!samBoardOpen) return null;

  const sysSummary = live.inMatch ? live.samSystemSummary ?? [] : [];

  return (
    <div
      className="mt-1.5 w-[332px] max-w-[calc(100vw-24px)] rounded-xl border shadow-2xl backdrop-blur-md p-2.5 space-y-2 pointer-events-auto z-20"
      style={{ backgroundColor: 'rgba(6, 12, 22, 0.96)', borderColor: 'var(--border-strong)', color: '#f1f5f9' }}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-extrabold text-rose-300">
          <ShieldAlert className="w-3.5 h-3.5 text-red-400" />
          <span>{translate('Enemy SAM Liveness (')}{rows.length})</span>
        </div>
        <button
          onClick={() => setSamBoardOpen(false)}
          className="p-0.5 rounded hover:bg-white/10 text-slate-400 hover:text-white cursor-pointer"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>

      {/* System Attrition Chips */}
      {sysSummary.length > 0 && (
        <div className="flex flex-wrap gap-1">
          {sysSummary.map((sy) => (
            <span
              key={sy.system}
              className="px-1.5 py-0.5 rounded border text-[9px] font-mono-tac"
              style={{ backgroundColor: 'rgba(15,23,42,0.88)', borderColor: sy.hotCount > 0 ? '#ef4444' : 'var(--border)', color: '#cbd5e1' }}
            >
              <b className="text-white">{sy.system}</b>{' '}
              {sy.hotCount > 0 && <span className="text-red-400">{sy.hotCount}H </span>}
              {sy.deadCount > 0 && <span className="text-slate-400">{sy.deadCount}D </span>}
              {sy.radarsKilled > 0 && <span className="text-amber-300">-{sy.radarsKilled}R</span>}
              {sy.coverKilled > 0 && <span className="text-fuchsia-300"> -{sy.coverKilled}C</span>}
            </span>
          ))}
        </div>
      )}

      {/* Scrollable Enemy SAM Rows */}
      <div className="max-h-72 overflow-y-auto space-y-1 pr-0.5">
        {rows.map(({ site, st, effStatus, manualDead, radTot, radDead, telTot, telDead }) => {
          const b = badgeForStatus(effStatus);
          const isSel = ui.selectedTargetKey === site.key;
          return (
            <div
              key={site.key}
              className="p-1.5 rounded-lg border flex items-center justify-between gap-1.5 text-[10px]"
              style={{
                backgroundColor: isSel ? 'rgba(56,189,248,0.14)' : 'rgba(15,23,42,0.82)',
                borderColor: isSel ? '#38bdf8' : effStatus === 'hot' ? 'rgba(239,68,68,0.65)' : 'var(--border)',
                opacity: effStatus === 'dead' ? 0.58 : 1,
              }}
            >
              <button
                onClick={() => {
                  selectTarget(site.key);
                  setCamera(site.x, site.z, Math.max(ui.camera.zoom, 5));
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
                </div>
              </button>

              <div className="flex items-center gap-1 shrink-0">
                <button
                  onClick={() => startPoiGuide(site.key)}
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
    </div>
  );
};
