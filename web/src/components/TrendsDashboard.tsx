import { translate, categoryLabel } from '../i18n';
import React, { useEffect, useMemo, useState } from 'react';
import { BarChart3, Crosshair, RefreshCw, Skull, Trophy } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import { InfoTip } from './ui/InfoTip';

const DEATH_COLORS: Record<string, string> = {
  SHORAD: '#ef4444',
  'LR-SAM': '#f97316',
  'AI Ship': '#38bdf8',
  'Player Air': '#e879f9',
  Crash: '#94a3b8',
};

export const TrendsDashboard: React.FC = () => {
  const trends = useTacStore((s) => s.trends);
  const loadingTrends = useTacStore((s) => s.loadingTrends);
  const fetchTrends = useTacStore((s) => s.fetchTrends);
  const loadReplay = useTacStore((s) => s.loadReplay);
  const setView = useTacStore((s) => s.setView);

  const [mode, setMode] = useState<'all' | 'nuclear_escalation' | 'air_rb'>('all');

  useEffect(() => {
    void fetchTrends(mode);
  }, [mode, fetchTrends]);

  const points = trends?.points ?? [];
  const maxSpm = Math.max(100, ...points.map((p) => p.spm || 0));

  // Weapon share sorted
  const weapons = useMemo(() => {
    const entries = Object.entries(trends?.weaponTotals ?? {});
    entries.sort((a, b) => b[1] - a[1]);
    return entries.slice(0, 10);
  }, [trends]);
  const maxWpn = Math.max(1, ...weapons.map((w) => w[1]));

  // Death causes sorted
  const deathCats = useMemo(() => {
    const entries = Object.entries(trends?.deathTotals ?? {});
    entries.sort((a, b) => b[1] - a[1]);
    return entries;
  }, [trends]);

  // BVR Kill Range histogram bins (0-5, 5-10, 10-15, 15-20, 20-30, 30+)
  const rangeBins = useMemo(() => {
    const bins = [
      { label: '0–5 km', count: 0 },
      { label: '5–10 km', count: 0 },
      { label: '10–15 km', count: 0 },
      { label: '15–20 km', count: 0 },
      { label: '20–30 km', count: 0 },
      { label: '30+ km', count: 0 },
    ];
    for (const r of trends?.killRangesKm ?? []) {
      if (r < 5) bins[0].count++;
      else if (r < 10) bins[1].count++;
      else if (r < 15) bins[2].count++;
      else if (r < 20) bins[3].count++;
      else if (r < 30) bins[4].count++;
      else bins[5].count++;
    }
    return bins;
  }, [trends]);
  const maxRangeBin = Math.max(1, ...rangeBins.map((b) => b.count));

  // Death altitude scatter bounds
  const deathAlts = trends?.deathAlts ?? [];
  const maxDeathTime = Math.max(600, ...deathAlts.map((d) => d.timeSec || 0));
  const maxDeathAlt = Math.max(6000, ...deathAlts.map((d) => d.altM || 0));

  return (
    <div className="flex-1 overflow-y-auto p-4 lg:p-6 space-y-5">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <BarChart3 className="w-5 h-5" style={{ color: 'var(--accent)' }} />
          <h1 className="text-lg font-extrabold tracking-wide">{translate('Trends')}</h1>
          <InfoTip
            title={translate('Multi-Match Performance & Lethality Trends')}
            content={
              <>
                {translate('Aggregated across decoded')} <code className="font-mono-tac">.wrpl</code> {translate('matches · Click any bar to inspect match in Replay Studio')}
              </>
            }
          />
        </div>

        <div className="flex items-center gap-2">
          <div
            className="flex items-center gap-1 p-1 rounded-lg border text-xs"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
          >
            {(
              [
                { id: 'all', label: translate('All Modes') },
                { id: 'nuclear_escalation', label: translate('Nuclear Escalation') },
                { id: 'air_rb', label: translate('Air RB') },
              ] as const
            ).map((m) => (
              <button
                key={m.id}
                onClick={() => setMode(m.id)}
                className="px-3 py-1 rounded-md font-semibold cursor-pointer"
                style={{
                  backgroundColor: mode === m.id ? 'var(--accent-soft)' : 'transparent',
                  color: mode === m.id ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {m.label}
              </button>
            ))}
          </div>

          <button
            onClick={() => void fetchTrends(mode)}
            className="p-2 rounded-lg border cursor-pointer"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
            title={translate('Refresh Trends')}
          >
            <RefreshCw className={`w-4 h-4 ${loadingTrends ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* KPI Row */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <div
          className="p-3.5 rounded-xl border"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="text-[11px] uppercase tracking-wider" style={{ color: 'var(--muted)' }}>
            {translate('Decoded Matches')}
          </div>
          <div className="text-2xl font-extrabold font-mono-tac mt-1">
            {trends?.matchCount ?? 0}
          </div>
        </div>
        <div
          className="p-3.5 rounded-xl border"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="text-[11px] uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
            <Trophy className="w-3.5 h-3.5 text-amber-400" />
            {translate('Win Rate')}
          </div>
          <div className="text-2xl font-extrabold font-mono-tac mt-1 text-emerald-400">
            {(trends?.winRatePct ?? 0).toFixed(1)}%
          </div>
        </div>
        <div
          className="p-3.5 rounded-xl border"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="text-[11px] uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
            <Crosshair className="w-3.5 h-3.5 text-cyan-400" />
            {translate('Total Kills')}
          </div>
          <div className="text-2xl font-extrabold font-mono-tac mt-1" style={{ color: 'var(--tone-cyan)' }}>
            {trends?.totalKills ?? 0}
          </div>
        </div>
        <div
          className="p-3.5 rounded-xl border"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="text-[11px] uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
            <Skull className="w-3.5 h-3.5 text-rose-400" />
            {translate('Total Deaths / K/D')}
          </div>
          <div className="text-2xl font-extrabold font-mono-tac mt-1 text-rose-400">
            {trends?.totalDeaths ?? 0}{' '}
            <span className="text-sm text-slate-400">
              ({((trends?.totalKills ?? 0) / Math.max(1, trends?.totalDeaths ?? 1)).toFixed(2)})
            </span>
          </div>
        </div>
      </div>

      {/* Main Charts Grid */}
      <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
        {/* Score-Per-Min & Win Progression */}
        <div
          className="p-4 rounded-xl border space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center gap-1.5">
            <h2 className="text-sm font-bold">{translate('Score-Per-Min (SPM) & Outcome Progression')}</h2>
            <InfoTip
              title={translate('Score-Per-Min (SPM) & Outcome Progression')}
              content={
                <>
                  <div>{translate('Green = Win · Red = Loss')}</div>
                  <div>
                    {translate('Aggregated across decoded')} <code className="font-mono-tac">.wrpl</code> {translate('matches · Click any bar to inspect match in Replay Studio')}
                  </div>
                </>
              }
            />
          </div>

          {points.length === 0 ? (
            <div className="h-44 flex items-center justify-center text-xs" style={{ color: 'var(--muted)' }}>
              {loadingTrends
                ? translate('Analyzing decoded replays...')
                : translate('Decode one or more matches in Match Library to plot progression.')}
            </div>
          ) : (
            <div className="h-48 flex items-end gap-2.5 pt-4 pb-1 px-1 overflow-x-auto">
              {points.map((pt) => {
                const hPct = Math.max(8, Math.round((pt.spm / maxSpm) * 100));
                const isWin = pt.outcome === 'Victory';
                return (
                  <button
                    key={pt.id}
                    onClick={() => {
                      void loadReplay(pt.id);
                      setView('replay');
                    }}
                    title={`${pt.mapLabel} (${pt.startLocal}) — ${Math.round(pt.spm)} SPM · ${pt.airKills}A/${pt.groundKills}G/${pt.deaths}D`}
                    className="flex-1 min-w-[34px] max-w-[54px] h-full flex flex-col items-center justify-end gap-1 group cursor-pointer"
                  >
                    <span className="text-[10px] font-mono-tac opacity-80 group-hover:opacity-100">
                      {Math.round(pt.spm)}
                    </span>
                    <div
                      className="w-full rounded-t transition-all group-hover:brightness-125"
                      style={{
                        height: `${hPct}%`,
                        backgroundColor: isWin ? '#34d399' : '#f87171',
                      }}
                    />
                    <span className="text-[9px] font-mono-tac truncate w-full text-center" style={{ color: 'var(--muted)' }}>
                      {pt.mapLabel.slice(0, 5)}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {/* Death-Cause & Altitude-Trap Scatter Chart */}
        <div
          className="p-4 rounded-xl border space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center justify-between flex-wrap gap-2">
            <div className="flex items-center gap-1.5">
              <h2 className="text-sm font-bold">{translate('Death-Cause & Altitude-Trap Scatter')}</h2>
              <InfoTip
                title={translate('Death-Cause & Altitude-Trap Scatter')}
                content="Death altitude vs. match time. Hover any dot for killer & weapon."
              />
            </div>
            <div className="flex items-center gap-2 text-[10px] font-mono-tac">
              {Object.entries(DEATH_COLORS).map(([cat, col]) => (
                <span key={cat} className="flex items-center gap-1">
                  <span className="w-2 h-2 rounded-full" style={{ backgroundColor: col }} />
                  {categoryLabel(cat)}
                </span>
              ))}
            </div>
          </div>

          <div
            className="rounded-lg border p-2"
            style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
          >
            <svg viewBox="0 0 520 175" className="w-full h-44 block">
              {/* Grid lines */}
              {[0.25, 0.5, 0.75].map((f) => (
                <line
                  key={f}
                  x1="36"
                  y1={15 + f * 135}
                  x2="508"
                  y2={15 + f * 135}
                  stroke="rgba(148,163,184,0.18)"
                  strokeDasharray="3,3"
                />
              ))}
              <text x="4" y="22" fontSize="9" fill="#94a3b8" fontFamily="monospace">
                {Math.round(maxDeathAlt / 1000)}km
              </text>
              <text x="4" y="88" fontSize="9" fill="#94a3b8" fontFamily="monospace">
                {Math.round(maxDeathAlt / 2000)}km
              </text>
              <text x="4" y="152" fontSize="9" fill="#94a3b8" fontFamily="monospace">
                0m
              </text>

              {deathAlts.map((d, i) => {
                const x = 38 + (d.timeSec / maxDeathTime) * 465;
                const y = 150 - (d.altM / maxDeathAlt) * 135;
                const col = DEATH_COLORS[d.cat] ?? '#facc15';
                return (
                  <g key={i}>
                    <circle cx={x} cy={y} r="4.5" fill={col} fillOpacity="0.85" stroke="#ffffff" strokeWidth="0.8">
                      <title>{`${categoryLabel(d.cat)} · ${d.killer} (${d.weapon}) @ ${d.timeFmt} · ${Math.round(d.altM)}m`}</title>
                    </circle>
                  </g>
                );
              })}
            </svg>
          </div>

          <div className="flex flex-wrap gap-2 text-[11px] font-mono-tac">
            {deathCats.map(([cat, cnt]) => (
              <span
                key={cat}
                className="px-2 py-0.5 rounded border"
                style={{
                  borderColor: DEATH_COLORS[cat] ?? 'var(--border)',
                  color: DEATH_COLORS[cat] ?? 'var(--text)',
                  backgroundColor: 'var(--surface)',
                }}
              >
                {categoryLabel(cat)}: {cnt}
              </span>
            ))}
          </div>
        </div>

        {/* Weapon Kill Share */}
        <div
          className="p-4 rounded-xl border space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center gap-1.5">
            <h2 className="text-sm font-bold">{translate('Weapon Kill Share')}</h2>
            <InfoTip
              title={translate('Weapon Kill Share')}
              content="Total air & ground kills by weapon across filtered replays."
            />
          </div>
          {weapons.length === 0 ? (
            <div className="text-xs" style={{ color: 'var(--muted)' }}>
              {translate('No weapon kill records yet.')}
            </div>
          ) : (
            <div className="space-y-2">
              {weapons.map(([name, count]) => (
                <div key={name} className="space-y-0.5 text-xs">
                  <div className="flex justify-between font-mono-tac">
                    <span className="truncate">{name}</span>
                    <span className="font-bold" style={{ color: 'var(--tone-cyan)' }}>{count}</span>
                  </div>
                  <div className="h-2 rounded-full overflow-hidden" style={{ backgroundColor: 'var(--surface)' }}>
                    <div
                      className="h-full rounded-full"
                      style={{
                        width: `${Math.max(4, (count / maxWpn) * 100)}%`,
                        backgroundColor: 'var(--accent)',
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* BVR Kill Range Distribution */}
        <div
          className="p-4 rounded-xl border space-y-3"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          <div className="flex items-center gap-1.5">
            <h2 className="text-sm font-bold">{translate('Air-to-Air BVR Kill Range Distribution')}</h2>
            <InfoTip
              title={translate('Air-to-Air BVR Kill Range Distribution')}
              content="Air-to-air kill distance distribution in kilometers."
            />
          </div>
          <div className="h-44 flex items-end gap-3 pt-4 px-2">
            {rangeBins.map((b) => {
              const hPct = b.count === 0 ? 3 : Math.max(8, Math.round((b.count / maxRangeBin) * 100));
              return (
                <div key={b.label} className="flex-1 h-full flex flex-col items-center justify-end gap-1">
                  <span className="text-[11px] font-mono-tac font-bold" style={{ color: 'var(--tone-amber)' }}>{b.count}</span>
                  <div
                    className="w-full rounded-t"
                    style={{
                      height: `${hPct}%`,
                      backgroundColor: b.count > 0 ? '#f59e0b' : 'var(--surface-2)',
                    }}
                  />
                  <span className="text-[10px] font-mono-tac text-center" style={{ color: 'var(--muted)' }}>
                    {b.label}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
};
