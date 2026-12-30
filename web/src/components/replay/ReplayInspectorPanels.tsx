import { translate, useLanguage, categoryLabel } from '../../i18n';
import React, { useMemo, useState } from 'react';
import {
  Crosshair,
  Eye,
  EyeOff,
  Flame,
  GitCompare,
  Play,
  Radar,
  ShieldAlert,
  Skull,
  Target,
  Trophy,
  Video,
} from 'lucide-react';
import type { DecodedMatch, NEMapBundle, PlayerStat, SamSite } from '../../types';
import {
  buildDeathAutopsy,
  buildPlayerDossier,
  buildSamSiteAudit,
  buildScoreRackersReport,
  deathCatColor,
  formatUnitKillerLabel,
  formatWeaponLabel,
  type SelectedReplayEntity,
} from '../../utils/replayAnalytics';
import { MUNITION_CLASS_META } from '../../utils/ballistics';
import { formatCraftName } from '../../utils/mapRender';
import { formatClock, formatGridKeypad, sampleTrackAtTime } from '../../utils/tactical';
import { InfoTip } from '../ui/InfoTip';

interface UnitInspectorProps {
  match: DecodedMatch;
  bundle?: NEMapBundle;
  myTeam: number;
  currentTimeSec: number;
  focusPlayerId?: number;
  comparePlayerId?: number | null;
  hiddenPlayers: number[];
  selectedEntity: SelectedReplayEntity | null;
  onSelectEntity: (e: SelectedReplayEntity | null) => void;
  onFollowPlayer: (pid: number) => void;
  onChasePlayer3D: (pid: number) => void;
  onToggleCompare: (pid: number) => void;
  onIsolatePlayer: (pid: number) => void;
  onToggleHidePlayer: (pid: number) => void;
  onJumpToMoment: (tSec: number, x?: number, z?: number) => void;
  onWatchLast12s: (tSec: number, x?: number, z?: number, playerId?: number) => void;
}

const SamPadBlueprintMini: React.FC<{ sam: SamSite }> = ({ sam }) => {
  const maxR = Math.max(250, ...((sam.subs ?? []).map((s) => Math.hypot(s.dxM, s.dzM)) || [250])) * 1.2;
  const roleColor = (r: string) =>
    r === 'S' ? '#38bdf8' : r === 'T' ? '#facc15' : r === 'C' ? '#e879f9' : '#f97316';
  return (
    <div className="p-2 rounded border space-y-1" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
      <div className="flex justify-between text-[10px] font-mono-tac">
        <span className="text-cyan-300 font-bold">{translate('SAM PAD LAYOUT')}</span>
        <span style={{ color: 'var(--muted)' }}>±{Math.round(maxR)}m</span>
      </div>
      <svg viewBox="-100 -100 200 200" className="w-full h-28 rounded bg-[#050c17] border border-slate-800">
        <circle cx="0" cy="0" r="85" fill="none" stroke="rgba(56,189,248,0.16)" strokeDasharray="3,3" />
        <circle cx="0" cy="0" r="42" fill="none" stroke="rgba(56,189,248,0.12)" strokeDasharray="2,3" />
        <line x1="-95" y1="0" x2="95" y2="0" stroke="rgba(148,163,184,0.14)" />
        <line x1="0" y1="-95" x2="0" y2="95" stroke="rgba(148,163,184,0.14)" />
        {(sam.subs ?? []).map((sub, i) => {
          const sx = (sub.dxM / maxR) * 85;
          const sy = (-sub.dzM / maxR) * 85;
          const col = roleColor(sub.role);
          return (
            <g key={i} transform={`translate(${sx.toFixed(1)}, ${sy.toFixed(1)})`}>
              <circle r="5.5" fill={col} stroke="#040912" strokeWidth="1.2" />
              <text y="3" textAnchor="middle" fill="#040912" fontSize="7" fontWeight="bold" fontFamily="monospace">
                {sub.role}
              </text>
            </g>
          );
        })}
      </svg>
      <div className="flex items-center justify-between text-[9px] font-mono-tac text-slate-400">
        <span><b className="text-sky-400">S</b> {translate('Search ·')} <b className="text-yellow-400">T</b> {translate('Track')}</span>
        <span><b className="text-orange-400">L</b> TEL · <b className="text-fuchsia-400">C</b> {translate('Cover')}</span>
      </div>
    </div>
  );
};

export const UnitInspectorPanel: React.FC<UnitInspectorProps> = ({
  match,
  bundle,
  myTeam,
  currentTimeSec,
  focusPlayerId,
  comparePlayerId,
  hiddenPlayers,
  selectedEntity,
  onSelectEntity,
  onFollowPlayer,
  onChasePlayer3D,
  onToggleCompare,
  onIsolatePlayer,
  onToggleHidePlayer,
  onJumpToMoment,
  onWatchLast12s,
}) => {
  const focusSample = useMemo(() => {
    const pid = focusPlayerId ?? match.review?.playerId;
    const tracks = (match.tracks ?? []).filter((t) => t.playerId === pid);
    for (const tr of tracks) {
      const s = sampleTrackAtTime(tr, currentTimeSec);
      if (s) return s;
    }
    return null;
  }, [match, focusPlayerId, currentTimeSec]);

  if (!selectedEntity) {
    return (
      <div
        className="p-5 rounded-lg border flex flex-col items-center justify-center gap-1.5 text-[11px]"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--muted)' }}
      >
        <Radar className="w-6 h-6 text-cyan-400 opacity-75" />
        <div className="flex items-center gap-1 font-bold" style={{ color: 'var(--text)' }}>
          <span>{translate('Click Any Unit on the 2D or 3D Map')}</span>
          <InfoTip
            title={translate('Inspect')}
            content={
              <>
                {translate('Inspect any')} <b>{translate('Aircraft')}</b>, <b>{translate('SAM Site')}</b>,{' '}
                <b>{translate('Coastal ASM')}</b>, <b>{translate('Ship')}</b>, <b>{translate('Base')}</b>,{' '}
                <b>{translate('Airfield')}</b>, <b>{translate('Death Marker')}</b>
                {translate(', or')} <b>{translate('Nuke Burst')}</b>{' '}
                {translate('to view live telemetry, weapon breakdown, pad blueprint, and match kill history.')}
              </>
            }
          />
        </div>
      </div>
    );
  }

  // 1. PLAYER / AIRCRAFT DOSSIER
  if (selectedEntity.kind === 'player') {
    const dossier = buildPlayerDossier(match, selectedEntity.playerId, bundle);
    if (!dossier) {
      return <div className="text-[11px] text-slate-400 p-3">{translate('Player telemetry unavailable.')}</div>;
    }
    const pTracks = (match.tracks ?? []).filter((t) => t.playerId === selectedEntity.playerId);
    let liveSample: (ReturnType<typeof sampleTrackAtTime> & { craft?: string }) | null = null;
    for (const tr of pTracks) {
      const s = sampleTrackAtTime(tr, currentTimeSec);
      if (s) {
        liveSample = { ...s, craft: formatCraftName(tr.modelName) };
        break;
      }
    }
    const isHidden = hiddenPlayers.includes(dossier.player.playerId);
    const isFollowing = focusPlayerId === dossier.player.playerId;
    const isComparing = comparePlayerId === dossier.player.playerId;
    const mach = liveSample ? (liveSample.spd / 1225).toFixed(2) : '--';
    const grid = liveSample && bundle ? formatGridKeypad(liveSample.x, liveSample.z, bundle.minKm, bundle.spanKm).full : null;

    return (
      <div className="space-y-2.5">
        <div
          className="p-3 rounded-lg border space-y-2"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: dossier.isFocus ? '#facc15' : dossier.isFriendly ? '#38bdf8' : '#ff2e97',
          }}
        >
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <span
                  className="px-1.5 py-0.5 rounded text-[9px] font-mono-tac font-bold uppercase"
                  style={{
                    backgroundColor: dossier.isFriendly ? 'rgba(56,189,248,0.18)' : 'rgba(255,46,151,0.18)',
                    color: dossier.isFriendly ? '#7dd3fc' : '#f9a8d4',
                  }}
                >
                  {dossier.isFocus ? translate('YOU') : dossier.isFriendly ? translate('ALLY') : translate('HOSTILE')} · #{dossier.rank}
                </span>
                <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 font-mono-tac text-[9px] font-bold">
                  {dossier.playstyle}
                </span>
              </div>
              <div className="font-extrabold text-sm truncate mt-1">
                {dossier.player.clanTag ? `${dossier.player.clanTag} ` : ''}
                {dossier.player.name}
              </div>
              <div className="text-[10px] font-mono-tac text-slate-400 truncate">
                {liveSample?.craft || dossier.player.crafts?.map(formatCraftName).join(', ') || translate('Unknown')}
              </div>
            </div>
            <div className="text-right font-mono-tac shrink-0">
              <div className="text-sm font-black text-cyan-300">{dossier.player.score}</div>
              <div className="text-[9px] text-slate-400">{Math.round(dossier.spm)} {translate('pts/m')}</div>
            </div>
          </div>

          {/* Live Aircraft HUD Readout */}
          <div className="grid grid-cols-3 gap-1 font-mono-tac text-[10px]">
            <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
              <div className="text-[9px]" style={{ color: 'var(--muted)' }}>ALT</div>
              <div className="font-bold text-sky-400">{liveSample ? `${Math.round(liveSample.y)}m` : translate('OFF')}</div>
            </div>
            <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
              <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('SPD / M')}</div>
              <div className="font-bold text-emerald-400">{liveSample ? `${Math.round(liveSample.spd)} · M${mach}` : translate('OFF')}</div>
            </div>
            <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
              <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('HDG / GRID')}</div>
              <div className="font-bold text-amber-400">
                {liveSample ? `${String(Math.round(liveSample.headingDeg)).padStart(3, '0')}°${grid ? ` ${grid}` : ''}` : '---'}
              </div>
            </div>
          </div>

          {/* Interactive Actions */}
          <div className="grid grid-cols-2 gap-1.5 text-[10px]">
            <button
              onClick={() => onFollowPlayer(dossier.player.playerId)}
              className="py-1.5 px-2 rounded border font-bold flex items-center justify-center gap-1 cursor-pointer"
              style={{
                backgroundColor: isFollowing ? 'rgba(250,204,21,0.2)' : 'var(--panel)',
                borderColor: isFollowing ? '#facc15' : 'var(--border)',
                color: isFollowing ? '#fef08a' : 'var(--text)',
              }}
            >
              <Crosshair className="w-3 h-3" />
              <span>{isFollowing ? translate('Following') : translate('Follow Track')}</span>
            </button>
            <button
              onClick={() => onChasePlayer3D(dossier.player.playerId)}
              className="py-1.5 px-2 rounded border font-bold flex items-center justify-center gap-1 cursor-pointer bg-cyan-500/15 border-cyan-500/40 text-cyan-200 hover:brightness-110"
            >
              <Video className="w-3 h-3" />
              <span>{translate('3D Chase Cam')}</span>
            </button>
            {!dossier.isFocus && (
              <button
                onClick={() => onToggleCompare(dossier.player.playerId)}
                className="py-1 px-2 rounded border font-semibold flex items-center justify-center gap-1 cursor-pointer"
                style={{
                  backgroundColor: isComparing ? 'rgba(52,211,153,0.2)' : 'var(--panel)',
                  borderColor: isComparing ? '#34d399' : 'var(--border)',
                  color: isComparing ? '#6ee7b7' : 'var(--muted)',
                }}
              >
                <GitCompare className="w-3 h-3" />
                <span>{isComparing ? translate('Comparing ✓') : translate('Compare vs Me')}</span>
              </button>
            )}
            <button
              onClick={() => onIsolatePlayer(dossier.player.playerId)}
              className="py-1 px-2 rounded border font-semibold flex items-center justify-center gap-1 cursor-pointer"
              style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
            >
              <Target className="w-3 h-3" />
              <span>{translate('Isolate Only')}</span>
            </button>
            <button
              onClick={() => onToggleHidePlayer(dossier.player.playerId)}
              className="py-1 px-2 rounded border font-semibold flex items-center justify-center gap-1 cursor-pointer col-span-2"
              style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
            >
              {isHidden ? <Eye className="w-3 h-3" /> : <EyeOff className="w-3 h-3" />}
              <span>{isHidden ? translate('Unhide Track') : translate('Hide Track')}</span>
            </button>
          </div>
        </div>

        {/* Combat Scorecard */}
        <div className="p-2.5 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
          <div className="grid grid-cols-5 gap-1 text-center font-mono-tac text-[10px]">
            <div className="p-1 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}><div className="text-[8px]" style={{ color: 'var(--muted)' }}>{translate('AIR')}</div><div className="font-bold text-emerald-400">{dossier.player.airKills}</div></div>
            <div className="p-1 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}><div className="text-[8px]" style={{ color: 'var(--muted)' }}>{translate('GND')}</div><div className="font-bold text-amber-400">{dossier.player.groundKills}</div></div>
            <div className="p-1 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}><div className="text-[8px]" style={{ color: 'var(--muted)' }}>SAM</div><div className="font-bold text-orange-400">{dossier.player.samKills}</div></div>
            <div className="p-1 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}><div className="text-[8px]" style={{ color: 'var(--muted)' }}>{translate('NUKE')}</div><div className="font-bold text-yellow-400">{dossier.nukeCount}</div></div>
            <div className="p-1 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}><div className="text-[8px]" style={{ color: 'var(--muted)' }}>{translate('DTH')}</div><div className="font-bold text-rose-400">{dossier.player.deaths}</div></div>
          </div>
          <div className="text-[11px] text-slate-300 leading-snug">{dossier.strategySummary}</div>
          {dossier.weaponKills.length > 0 && (
            <div className="space-y-1 pt-1 border-t border-slate-800">
              <div className="text-[9px] font-bold uppercase tracking-wider text-slate-400">{translate('Lethal Ordnance')}</div>
              {dossier.weaponKills.slice(0, 5).map((w) => {
                const maxC = dossier.weaponKills[0].count || 1;
                return (
                  <div key={w.weapon} className="space-y-0.5">
                    <div className="flex justify-between text-[10px] font-mono-tac">
                      <span className="truncate text-slate-200">{w.weapon}</span>
                      <span className="text-cyan-300 font-bold">{w.count}</span>
                    </div>
                    <div className="h-1 rounded bg-slate-800 overflow-hidden">
                      <div className="h-full bg-cyan-400" style={{ width: `${(w.count / maxC) * 100}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Clickable Player Event Timeline */}
        <div className="p-2.5 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
          <div className="flex justify-between items-center text-[10px] font-bold uppercase tracking-wider text-cyan-300">
            <span>{translate('Combat Log (')}{dossier.timeline.length})</span>
            <span className="font-normal text-slate-400">{translate('Click to Jump')}</span>
          </div>
          <div className="space-y-1 max-h-60 overflow-y-auto pr-0.5">
            {dossier.timeline.length === 0 ? (
              <div className="text-[10px] text-slate-400 py-2">{translate('No logged kills/deaths for this player.')}</div>
            ) : (
              dossier.timeline.map((ev) => (
                <button
                  key={ev.id}
                  onClick={() => onJumpToMoment(Math.max(0, ev.tSec - 4), ev.x, ev.z)}
                  className="w-full text-left p-1.5 rounded border hover:brightness-115 cursor-pointer flex justify-between gap-2"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                >
                  <div className="min-w-0">
                    <div className="text-[11px] font-semibold truncate" style={{ color: ev.color }}>{ev.title}</div>
                    <div className="text-[9px] font-mono-tac text-slate-400 truncate">{ev.detail}</div>
                  </div>
                  <span className="text-[9px] font-mono-tac text-slate-300 shrink-0">{ev.tFmt}</span>
                </button>
              ))
            )}
          </div>
        </div>
      </div>
    );
  }

  // 2. SAM SITE DOSSIER + LETHALITY AUDIT
  if (selectedEntity.kind === 'sam') {
    const sam = selectedEntity.sam;
    const isEnemy = sam.team !== myTeam;
    const audit = buildSamSiteAudit(match, sam, myTeam);
    const distKm = focusSample ? Math.hypot(focusSample.x - sam.x, focusSample.z - sam.z) : null;

    return (
      <div className="space-y-2.5">
        <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: isEnemy ? '#f97316' : '#38bdf8' }}>
          <div className="flex justify-between items-start gap-2">
            <div>
              <div className="text-[9px] font-mono-tac font-bold uppercase" style={{ color: isEnemy ? '#fdba74' : '#7dd3fc' }}>
                {isEnemy ? translate('HOSTILE SAM SITE') : translate('FRIENDLY SAM SITE')} · {sam.g}-KP{sam.kp}
              </div>
              <div className="font-extrabold text-sm mt-0.5">{sam.lbl}</div>
              <div className="text-[10px] font-mono-tac text-slate-400">
                {sam.sys} {translate('· Range')} {sam.rangeKm} {translate('km · Elev')} {Math.round(sam.y)}m
              </div>
            </div>
            {distKm !== null && (
              <div className="text-right font-mono-tac shrink-0">
                <div className="text-xs font-black" style={{ color: distKm <= sam.rangeKm ? '#fb7185' : '#34d399' }}>
                  {distKm.toFixed(1)} km
                </div>
                <div className="text-[9px] text-slate-400">{translate('from focus')}</div>
              </div>
            )}
          </div>
          <div className="text-[11px] p-2 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
            <b className="text-fuchsia-400">{translate('SHORAD Escort:')}</b> {sam.cov}
          </div>
          <SamPadBlueprintMini sam={sam} />
        </div>

        {/* Focus deaths attributed near/by this SAM */}
        <div className="p-2.5 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
          <div className="text-[10px] font-bold uppercase tracking-wider text-rose-400 flex items-center gap-1">
            <Skull className="w-3.5 h-3.5" />
            <span>{translate('Your Deaths Near This Site (')}{audit.focusDeathsHere.length})</span>
          </div>
          {audit.focusDeathsHere.length === 0 ? (
            <div className="text-[10px]" style={{ color: 'var(--muted)' }}>{translate('No focus player SAM/SHORAD deaths recorded inside this site\'s envelope.')}</div>
          ) : (
            audit.focusDeathsHere.map((d) => (
              <button
                key={d.index}
                onClick={() => onWatchLast12s(d.timeSec, d.x, d.z, match.review?.playerId)}
                className="w-full text-left p-2 rounded border hover:brightness-115 cursor-pointer space-y-0.5"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'rgba(244,63,94,0.4)' }}
              >
                <div className="flex justify-between text-[11px] font-bold text-rose-300">
                  <span>{d.killerLabel} ({d.weaponLabel})</span>
                  <span className="font-mono-tac text-[10px]">{d.timeFmt}</span>
                </div>
                <div className="text-[10px] text-amber-300">{translate('Alt')} {Math.round(d.altM)}{translate('m · Click to replay last 12s')}</div>
              </button>
            ))
          )}
        </div>

        {/* Match kills by this SAM class */}
        <div className="p-2.5 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
          <div className="text-[10px] font-bold uppercase tracking-wider text-orange-300">
            {sam.sys} {translate('/ Escort Kills This Match (')}{audit.systemKills.length})
          </div>
          <div className="space-y-1 max-h-44 overflow-y-auto">
            {audit.systemKills.length === 0 ? (
              <div className="text-[10px]" style={{ color: 'var(--muted)' }}>{translate('No air kills logged by this SAM system family.')}</div>
            ) : (
              audit.systemKills.map((k) => (
                <button
                  key={k.id}
                  onClick={() => onJumpToMoment(Math.max(0, k.timeSec - 5), k.vx ?? sam.x, k.vz ?? sam.z)}
                  className="w-full text-left p-1.5 rounded border hover:brightness-115 cursor-pointer flex justify-between gap-2 text-[10px]"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                >
                  <span className="truncate text-slate-200">
                    {formatUnitKillerLabel(k.killerModel)} → <b className="text-rose-300">{k.victimName || k.victimModel}</b>
                  </span>
                  <span className="font-mono-tac text-slate-400 shrink-0">{k.timeFmt}</span>
                </button>
              ))
            )}
          </div>
        </div>
      </div>
    );
  }

  // 3. DEATH MARKER DOSSIER
  if (selectedEntity.kind === 'death') {
    const autopsy = buildDeathAutopsy(match, bundle);
    const d = autopsy.deaths.find((x) => x.index === selectedEntity.index) ?? autopsy.deaths[selectedEntity.index - 1];
    if (!d) return null;
    return (
      <div className="p-3 rounded-lg border space-y-2.5" style={{ backgroundColor: 'var(--surface)', borderColor: '#fb7185' }}>
        <div className="flex justify-between items-start">
          <div>
            <div className="text-[10px] font-mono-tac text-rose-400 font-bold uppercase">{translate('DEATH #')}{d.index} · {categoryLabel(d.cat)}</div>
            <div className="font-extrabold text-sm text-rose-200 mt-0.5">{d.killerLabel}</div>
            <div className="text-[10px] font-mono-tac text-amber-300">{d.weaponLabel} · {d.timeFmt}</div>
          </div>
          <span className="px-2 py-0.5 rounded bg-rose-500/20 text-rose-300 font-mono-tac text-[10px] font-bold">
            {Math.round(d.altM)}m
          </span>
        </div>
        {d.nearestSam && (
          <div className="text-[11px] p-2 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
            {translate('Near')} <b className="text-orange-400">{d.nearestSam.sam.lbl}</b> ({d.nearestSam.distKm.toFixed(1)} km)
          </div>
        )}
        {d.aiCause && <div className="text-[11px]"><b className="text-amber-400">{translate('Cause:')}</b> {d.aiCause}</div>}
        {d.aiFix && <div className="text-[11px] text-emerald-400"><b>{translate('Fix:')}</b> {d.aiFix}</div>}
        <button
          onClick={() => onWatchLast12s(d.timeSec, d.x, d.z, match.review?.playerId)}
          className="w-full py-2 rounded-md font-bold text-xs flex items-center justify-center gap-1.5 cursor-pointer bg-rose-500/20 border border-rose-400/50 text-rose-200 hover:brightness-115"
        >
          <Play className="w-3.5 h-3.5" />
          <span>{translate('Watch Last 12s (Slow-Mo 3×)')}</span>
        </button>
      </div>
    );
  }

  // 4. NUKE BURST DOSSIER
  if (selectedEntity.kind === 'nuke') {
    const nb = selectedEntity.nuke;
    return (
      <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: '#facc15' }}>
        <div className="text-[10px] font-mono-tac font-bold text-yellow-300 uppercase">{translate('NUCLEAR DETONATION #')}{selectedEntity.index}</div>
        <div className="font-extrabold text-sm">{nb.killer} · {nb.kills} {translate('Kills')}</div>
        <div className="text-[11px] font-mono-tac text-amber-300">{formatWeaponLabel(nb.weapon)} @ {nb.timeFmt}</div>
        <button
          onClick={() => onWatchLast12s(nb.timeSec, nb.x, nb.z)}
          className="w-full py-1.5 rounded border font-bold text-xs cursor-pointer bg-yellow-500/20 border-yellow-400/50 text-yellow-200"
        >
          {translate('▶ Replay Strike Impact (Slow-Mo)')}
        </button>
      </div>
    );
  }

  // 4b. MUNITION / MISSILE BALLISTIC DOSSIER
  if (selectedEntity.kind === 'munition') {
    const m = selectedEntity.trajectory;
    const meta = MUNITION_CLASS_META[m.mClass];
    const tof = Math.max(0.5, m.impactSec - m.launchSec);
    const pStart = m.pts[0];
    const pEnd = m.pts[m.pts.length - 1];
    const avgMach = (m.slantRangeKm * 1000) / tof / 340;
    return (
      <div className="p-3 rounded-lg border space-y-2.5" style={{ backgroundColor: 'var(--surface)', borderColor: m.color }}>
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="text-[10px] font-mono-tac font-bold uppercase flex items-center gap-1.5" style={{ color: m.color }}>
              <span>{meta.label}</span>
              {m.isLethal && (
                <span className="px-1.5 py-0.2 rounded bg-rose-500/25 text-rose-200 border border-rose-400/40">
                  {m.killedFocus ? translate('KILLED YOU') : translate('LETHAL')}
                </span>
              )}
            </div>
            <div className="font-extrabold text-sm mt-0.5 truncate">{m.weaponLabel}</div>
            <div className="text-[10px] font-mono-tac text-slate-300 truncate">
              {m.killerName} → {m.victimName}
            </div>
          </div>
          <div className="text-right font-mono-tac shrink-0">
            <div className="text-xs font-bold text-amber-300">{m.slantRangeKm.toFixed(1)} km</div>
            <div className="text-[9px] text-slate-400">{translate('TOF')} {tof.toFixed(1)}s</div>
          </div>
        </div>

        <div className="grid grid-cols-3 gap-1.5 text-[10px] font-mono-tac">
          <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('LAUNCH')}</div>
            <div className="font-bold text-cyan-400">{formatClock(m.launchSec)}</div>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{Math.round(pStart?.y ?? 0)}m</div>
          </div>
          <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('APEX LOFT')}</div>
            <div className="font-bold text-amber-400">{Math.round(m.maxAltM)}m</div>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>~M{avgMach.toFixed(1)} {translate('avg')}</div>
          </div>
          <div className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('IMPACT')}</div>
            <div className="font-bold text-rose-400">{formatClock(m.impactSec)}</div>
            <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{Math.round(pEnd?.y ?? 0)}m</div>
          </div>
        </div>

        <div className="flex gap-1.5">
          <button
            onClick={() => onWatchLast12s(m.impactSec, pEnd?.x, pEnd?.z, m.victimId ?? m.killerId)}
            className="flex-1 py-1.5 rounded border font-bold text-[11px] flex items-center justify-center gap-1 cursor-pointer bg-amber-500/20 border-amber-400/50 text-amber-200 hover:brightness-115"
          >
            <Play className="w-3 h-3" />
            <span>{translate('Replay Launch → Hit')}</span>
          </button>
          {m.killerId && m.killerId > 0 && (
            <button
              onClick={() => onSelectEntity({ kind: 'player', playerId: m.killerId! })}
              className="px-2.5 py-1.5 rounded border text-[10px] font-bold cursor-pointer bg-sky-500/15 border-sky-400/40 text-sky-200"
            >
              {translate('Shooter')}
            </button>
          )}
          {m.victimId && m.victimId > 0 && (
            <button
              onClick={() => onSelectEntity({ kind: 'player', playerId: m.victimId! })}
              className="px-2.5 py-1.5 rounded border text-[10px] font-bold cursor-pointer bg-rose-500/15 border-rose-400/40 text-rose-200"
            >
              {translate('Target')}
            </button>
          )}
        </div>
      </div>
    );
  }

  // 5. GENERIC GROUND / NAVAL / AIRFIELD / AEW UNIT DOSSIER
  const info =
    selectedEntity.kind === 'base'
      ? {
          tag: `${categoryLabel(selectedEntity.base.kind)} · ${translate('Team {team}', { team: selectedEntity.base.team })}`,
          title: selectedEntity.base.lbl,
          grid: `${selectedEntity.base.g}-KP${selectedEntity.base.kp}`,
          x: selectedEntity.base.x,
          z: selectedEntity.base.z,
          details: [translate('AA Defenses: {aa}', { aa: selectedEntity.base.aa }), translate('Elevation: {alt}m', { alt: Math.round(selectedEntity.base.y) })],
          color: selectedEntity.base.kind === 'Coastal ASM' ? '#f43f5e' : '#facc15',
        }
      : selectedEntity.kind === 'ship'
        ? {
            tag: `${selectedEntity.ship.role} · Team ${selectedEntity.ship.team}`,
            title: selectedEntity.ship.name,
            grid: `${selectedEntity.ship.g}-KP${selectedEntity.ship.kp}`,
            x: selectedEntity.ship.x,
            z: selectedEntity.ship.z,
            details: [translate('Class: {type}', { type: selectedEntity.ship.cls }), translate('Air-Defense Range: {range} km', { range: selectedEntity.ship.rangeKm })],
            color: '#fb7185',
          }
        : selectedEntity.kind === 'airfield'
          ? {
              tag: translate('{type} · Team {team}', { type: selectedEntity.airfield.car ? translate('Aircraft Carrier') : translate('Airfield'), team: selectedEntity.airfield.team }),
              title: selectedEntity.airfield.lbl,
              grid: `${selectedEntity.airfield.g}-KP${selectedEntity.airfield.kp}`,
              x: selectedEntity.airfield.x,
              z: selectedEntity.airfield.z,
              details: [translate('Coords: ({x}, {z} km)', { x: selectedEntity.airfield.x.toFixed(1), z: selectedEntity.airfield.z.toFixed(1) })],
              color: selectedEntity.airfield.team === myTeam ? '#22d3ee' : '#fb7185',
            }
          : {
              tag: translate('AEW / EWR Radar · Team {team}', { team: selectedEntity.aew.team }),
              title: selectedEntity.aew.lbl,
              grid: `${selectedEntity.aew.g}-KP${selectedEntity.aew.kp}`,
              x: selectedEntity.aew.x,
              z: selectedEntity.aew.z,
              details: [translate('Class: {type}', { type: selectedEntity.aew.cls }), translate('Elevation: {alt}m', { alt: Math.round(selectedEntity.aew.y) })],
              color: '#c084fc',
            };

  const distKm = focusSample ? Math.hypot(focusSample.x - info.x, focusSample.z - info.z) : null;
  return (
    <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: info.color }}>
      <div className="flex justify-between items-start gap-2">
        <div>
          <div className="text-[10px] font-mono-tac font-bold uppercase" style={{ color: info.color }}>{info.tag}</div>
          <div className="font-extrabold text-sm mt-0.5">{info.title}</div>
          <div className="text-[10px] font-mono-tac text-amber-300">{info.grid}</div>
        </div>
        {distKm !== null && (
          <div className="text-right font-mono-tac">
            <div className="text-xs font-bold text-cyan-300">{distKm.toFixed(1)} km</div>
            <div className="text-[9px] text-slate-400">{translate('from focus')}</div>
          </div>
        )}
      </div>
      <div className="space-y-1 text-[11px]">
        {info.details.map((line, i) => (
          <div key={i} className="p-1.5 rounded border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{line}</div>
        ))}
      </div>
    </div>
  );
};

/* ==========================================================================
   DEATH AUTOPSY PANEL — Exact AA / SAM / Player Killers + Watch Last 12s
   ========================================================================== */

interface DeathAutopsyPanelProps {
  match: DecodedMatch;
  bundle?: NEMapBundle;
  onSelectDeath: (idx: number) => void;
  onWatchLast12s: (tSec: number, x?: number, z?: number, playerId?: number) => void;
}

export const DeathAutopsyPanel: React.FC<DeathAutopsyPanelProps> = ({
  match,
  bundle,
  onSelectDeath,
  onWatchLast12s,
}) => {
  const language = useLanguage();
  const autopsy = useMemo(() => buildDeathAutopsy(match, bundle), [match, bundle, language]);

  if (autopsy.totalDeaths === 0) {
    return (
      <div className="p-4 rounded-lg border text-center text-xs text-emerald-300" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
        {translate('Flawless sortie — 0 deaths recorded!')}
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {/* Category Share Bars */}
      <div className="p-3 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
        <div className="flex items-center justify-between">
          <span className="font-bold uppercase tracking-wider text-[10px] text-rose-400 flex items-center gap-1.5">
            <ShieldAlert className="w-3.5 h-3.5" />
            {translate('Death Cause Breakdown (')}{autopsy.totalDeaths})
          </span>
          <span className="font-mono-tac text-[10px] text-amber-300">
            {translate('Avg Alt')} {Math.round(autopsy.avgDeathAltM)}m
          </span>
        </div>
        <div className="space-y-1.5">
          {autopsy.byCategory.map((row) => (
            <div key={row.cat} className="space-y-0.5">
              <div className="flex justify-between text-[10px] font-mono-tac">
                <span className="font-bold" style={{ color: row.color }}>{categoryLabel(row.cat)}</span>
                <span>{row.count} ({row.pct}%)</span>
              </div>
              <div className="h-1.5 rounded bg-slate-800 overflow-hidden">
                <div className="h-full rounded" style={{ width: `${row.pct}%`, backgroundColor: row.color }} />
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Exact AA / Player Killer Leaderboard */}
      <div className="p-3 rounded-lg border space-y-1.5" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
        <div className="font-bold uppercase tracking-wider text-[10px] text-orange-300">
          {translate('What Killed You (AA / Weapon Matrix)')}
        </div>
        {autopsy.byKiller.map((row) => (
          <button
            key={row.key}
            onClick={() => onWatchLast12s(row.sampleTimeSec, row.sampleX, row.sampleZ, match.review?.playerId)}
            className="w-full text-left p-2 rounded border hover:brightness-115 cursor-pointer flex items-center justify-between gap-2"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
          >
            <div className="min-w-0">
              <div className="font-bold text-[11px] truncate" style={{ color: deathCatColor(row.cat) }}>
                {row.killerLabel}
              </div>
              <div className="text-[10px] font-mono-tac text-slate-400 truncate">
                {row.weaponLabel}{row.avgAltM > 0 ? ` · avg ${Math.round(row.avgAltM)}m` : ''}
              </div>
            </div>
            <span className="px-2 py-0.5 rounded font-mono-tac font-black text-xs shrink-0 bg-rose-500/20 text-rose-300">
              ×{row.count}
            </span>
          </button>
        ))}
      </div>

      {/* Chronological Death Cards with 1-Click Watch Last 12s */}
      <div className="space-y-1.5">
        <div className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-0.5">
          {translate('Every Death — Replay Final 12 Seconds')}
        </div>
        {autopsy.deaths.map((d) => (
          <div
            key={d.index}
            className="p-2.5 rounded-lg border space-y-1.5"
            style={{ backgroundColor: 'var(--surface)', borderColor: 'rgba(244,63,94,0.3)' }}
          >
            <div className="flex items-start justify-between gap-2">
              <button
                onClick={() => onSelectDeath(d.index)}
                className="text-left min-w-0 cursor-pointer"
              >
                <div className="flex items-center gap-1.5">
                  <span className="px-1.5 py-0.5 rounded text-[9px] font-mono-tac font-bold" style={{ backgroundColor: `${deathCatColor(d.cat)}28`, color: deathCatColor(d.cat) }}>
                    #{d.index} {categoryLabel(d.cat)}
                  </span>
                  <span className="font-bold text-xs truncate text-rose-200">{d.killerLabel}</span>
                </div>
                <div className="text-[10px] font-mono-tac text-slate-400 mt-0.5">
                  {d.weaponLabel} · {Math.round(d.altM)}m{d.gridLabel ? ` · ${d.gridLabel}` : ''}
                </div>
              </button>
              <span className="font-mono-tac text-[10px] text-amber-300 shrink-0">{d.timeFmt}</span>
            </div>
            {d.nearestSam && (
              <div className="text-[10px] text-slate-400">
                {translate('Near')} <b className="text-orange-300">{d.nearestSam.sam.lbl}</b> ({d.nearestSam.distKm.toFixed(1)} km)
              </div>
            )}
            {d.aiCause && <div className="text-[10px] text-slate-300 leading-snug"><b className="text-amber-300">{translate('Cause:')}</b> {d.aiCause}</div>}
            {d.aiFix && <div className="text-[10px] text-emerald-300 leading-snug"><b>{translate('Fix:')}</b> {d.aiFix}</div>}
            <button
              onClick={() => onWatchLast12s(d.timeSec, d.x, d.z, match.review?.playerId)}
              className="w-full py-1 rounded border text-[10px] font-bold flex items-center justify-center gap-1 cursor-pointer bg-rose-500/15 border-rose-500/40 text-rose-200 hover:brightness-115"
            >
              <Play className="w-3 h-3" />
              <span>{translate('Watch Last 12s (')}{formatClock(Math.max(0, d.timeSec - 12))} → {d.timeFmt})</span>
            </button>
          </div>
        ))}
      </div>
    </div>
  );
};

/* ==========================================================================
   SCORE RACKERS PANEL — What Top Scorers Are Doing + Full 32-Player Roster
   ========================================================================== */

interface ScoreRackersPanelProps {
  match: DecodedMatch;
  bundle?: NEMapBundle;
  myTeam: number;
  focusPlayerId?: number;
  comparePlayerId?: number | null;
  hiddenPlayers: number[];
  onInspectPlayer: (pid: number) => void;
  onFollowPlayer: (pid: number, startSec?: number, pos?: [number, number]) => void;
  onToggleCompare: (pid: number) => void;
  onToggleHide: (pid: number) => void;
}

export const ScoreRackersPanel: React.FC<ScoreRackersPanelProps> = ({
  match,
  bundle,
  myTeam,
  focusPlayerId,
  comparePlayerId,
  hiddenPlayers,
  onInspectPlayer,
  onFollowPlayer,
  onToggleCompare,
  onToggleHide,
}) => {
  const [subMode, setSubMode] = useState<'leaders' | 'roster'>('leaders');
  const [sideFilter, setSideFilter] = useState<'all' | 'friendly' | 'enemy'>('all');
  const [sortCol, setSortCol] = useState<'score' | 'airKills' | 'groundKills' | 'deaths'>('score');

  const language = useLanguage();
  const rackers = useMemo(() => buildScoreRackersReport(match, bundle), [match, bundle, language]);
  const filteredRackers = useMemo(
    () =>
      rackers.filter((r) => {
        if (sideFilter === 'friendly') return r.isFriendly;
        if (sideFilter === 'enemy') return !r.isFriendly;
        return true;
      }),
    [rackers, sideFilter],
  );

  const sortedRoster = useMemo(() => {
    const list = [...(match.players ?? [])];
    list.sort((a, b) => {
      if (sortCol === 'airKills') return b.airKills - a.airKills;
      if (sortCol === 'groundKills') return b.groundKills + b.samKills - (a.groundKills + a.samKills);
      if (sortCol === 'deaths') return b.deaths - a.deaths;
      return b.score - a.score;
    });
    return list;
  }, [match.players, sortCol]);

  return (
    <div className="space-y-2.5">
      <div className="grid grid-cols-2 gap-1 p-0.5 rounded-lg border text-[10px]" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
        <button
          onClick={() => setSubMode('leaders')}
          className="py-1 rounded font-bold flex items-center justify-center gap-1 cursor-pointer"
          style={{
            backgroundColor: subMode === 'leaders' ? 'var(--accent-soft)' : 'transparent',
            color: subMode === 'leaders' ? 'var(--accent)' : 'var(--muted)',
          }}
        >
          <Trophy className="w-3 h-3" />
          <span>{translate('Top Score Rackers')}</span>
          <InfoTip
            title={translate('Top Score Rackers')}
            content="Ranks top-scoring pilots, classifies playstyle & farming zones, and lets you Compare tracks against yours."
            iconSize={11}
          />
        </button>
        <button
          onClick={() => setSubMode('roster')}
          className="py-1 rounded font-bold flex items-center justify-center gap-1 cursor-pointer"
          style={{
            backgroundColor: subMode === 'roster' ? 'var(--accent-soft)' : 'transparent',
            color: subMode === 'roster' ? 'var(--accent)' : 'var(--muted)',
          }}
        >
          <Flame className="w-3 h-3" />
          <span>{translate('Full Roster (')}{sortedRoster.length})</span>
        </button>
      </div>

      {subMode === 'leaders' ? (
        <>
          <div className="grid grid-cols-3 gap-1 text-[10px] font-mono-tac">
            {([
              { id: 'all', l: translate('All') },
              { id: 'friendly', l: translate('Friendly') },
              { id: 'enemy', l: translate('Enemy') },
            ] as const).map((f) => (
              <button
                key={f.id}
                onClick={() => setSideFilter(f.id)}
                className="py-1 rounded border font-semibold cursor-pointer"
                style={{
                  backgroundColor: sideFilter === f.id ? 'var(--accent-soft)' : 'var(--surface)',
                  borderColor: sideFilter === f.id ? 'var(--accent)' : 'var(--border)',
                  color: sideFilter === f.id ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {f.l}
              </button>
            ))}
          </div>

          <div className="space-y-2">
            {filteredRackers.map((r) => {
              const isComparing = comparePlayerId === r.player.playerId;
              const isFocused = focusPlayerId === r.player.playerId;
              return (
                <div
                  key={r.player.playerId}
                  className="p-2.5 rounded-lg border space-y-1.5"
                  style={{
                    backgroundColor: 'var(--surface)',
                    borderColor: isComparing ? '#34d399' : isFocused ? '#facc15' : 'var(--border)',
                  }}
                >
                  <div className="flex items-start justify-between gap-2">
                    <button onClick={() => onInspectPlayer(r.player.playerId)} className="text-left min-w-0 cursor-pointer">
                      <div className="flex items-center gap-1.5">
                        <span
                          className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-black"
                          style={{
                            backgroundColor: r.isFriendly ? 'rgba(56,189,248,0.18)' : 'rgba(255,46,151,0.18)',
                            color: r.isFriendly ? '#7dd3fc' : '#f9a8d4',
                          }}
                        >
                          #{r.rank}
                        </span>
                        <span className="font-bold text-xs truncate">
                          {r.player.name}
                          {r.isFocus ? ' ' + translate('(YOU)') : ''}
                        </span>
                      </div>
                      <div className="flex flex-wrap gap-1 mt-1">
                        <span className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 font-mono-tac text-[9px] font-bold">
                          {r.playstyle}
                        </span>
                        {r.topGrids.length > 0 && (
                          <span className="px-1.5 py-0.5 rounded bg-slate-800 text-cyan-300 font-mono-tac text-[9px]">
                            {r.topGrids.join(' · ')}
                          </span>
                        )}
                      </div>
                    </button>
                    <div className="text-right font-mono-tac shrink-0">
                      <div className="text-sm font-black text-cyan-300">{r.player.score}</div>
                      <div className="text-[9px] text-slate-400">{Math.round(r.spm)}/min</div>
                    </div>
                  </div>

                  {/* Score Source Pills */}
                  <div className="flex flex-wrap gap-1 font-mono-tac text-[9px]">
                    <span className="px-1.5 py-0.5 rounded border text-emerald-400" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{r.player.airKills}A</span>
                    <span className="px-1.5 py-0.5 rounded border text-amber-400" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{r.player.groundKills}G</span>
                    {r.player.samKills > 0 && <span className="px-1.5 py-0.5 rounded border text-orange-400" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{r.player.samKills} SAM</span>}
                    {r.player.navalKills > 0 && <span className="px-1.5 py-0.5 rounded border text-sky-400" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{r.player.navalKills} {translate('Ship')}</span>}
                    {r.nukeCount > 0 && <span className="px-1.5 py-0.5 rounded bg-yellow-500/20 text-yellow-400 font-bold">{r.nukeCount}☢ ({r.nukeKills}k)</span>}
                    <span className="px-1.5 py-0.5 rounded border text-rose-400" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>{r.player.deaths}D</span>
                  </div>

                  {/* What They're Doing */}
                  <div className="text-[10px] text-slate-300 leading-snug">{r.whatTheyreDoing}</div>
                  {r.topWeapons.length > 0 && (
                    <div className="text-[9px] font-mono-tac text-slate-400 truncate">
                      {translate('Ordnance:')} {r.topWeapons.join(' · ')}
                    </div>
                  )}

                  <div className="grid grid-cols-3 gap-1 pt-0.5 text-[10px]">
                    <button
                      onClick={() => onInspectPlayer(r.player.playerId)}
                      className="py-1 rounded border font-semibold cursor-pointer"
                      style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                    >
                      {translate('Inspect')}
                    </button>
                    <button
                      onClick={() => onFollowPlayer(r.player.playerId, r.primaryTrackStartSec, r.primaryPos)}
                      className="py-1 rounded border font-semibold cursor-pointer bg-cyan-500/15 border-cyan-500/40 text-cyan-200"
                    >
                      {translate('Watch')}
                    </button>
                    {!r.isFocus ? (
                      <button
                        onClick={() => onToggleCompare(r.player.playerId)}
                        className="py-1 rounded border font-semibold cursor-pointer"
                        style={{
                          backgroundColor: isComparing ? 'rgba(52,211,153,0.22)' : 'var(--panel)',
                          borderColor: isComparing ? '#34d399' : 'var(--border)',
                          color: isComparing ? '#6ee7b7' : 'var(--muted)',
                        }}
                      >
                        {isComparing ? translate('Diff ✓') : translate('Compare')}
                      </button>
                    ) : (
                      <span className="py-1 rounded border text-center font-mono-tac text-amber-300 border-amber-500/30 bg-amber-500/10">
                        {translate('YOU')}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </>
      ) : (
        <div className="space-y-2">
          <div className="grid grid-cols-4 gap-1 text-[10px] font-mono-tac">
            {([
              { k: 'score', l: translate('PTS') },
              { k: 'airKills', l: translate('AIR') },
              { k: 'groundKills', l: translate('GND') },
              { k: 'deaths', l: translate('DTH') },
            ] as const).map((s) => (
              <button
                key={s.k}
                onClick={() => setSortCol(s.k)}
                className="py-1 rounded border cursor-pointer font-semibold"
                style={{
                  backgroundColor: sortCol === s.k ? 'var(--accent-soft)' : 'var(--surface)',
                  borderColor: sortCol === s.k ? 'var(--accent)' : 'var(--border)',
                  color: sortCol === s.k ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {s.l}
              </button>
            ))}
          </div>
          <div className="space-y-1">
            {sortedRoster.map((p: PlayerStat) => {
              const isFocus = focusPlayerId === p.playerId;
              const isHidden = hiddenPlayers.includes(p.playerId);
              const isFriendly = p.team === myTeam;
              return (
                <div
                  key={p.playerId}
                  className="p-2 rounded border flex items-center justify-between gap-2"
                  style={{
                    backgroundColor: isFocus ? 'var(--accent-soft)' : 'var(--surface)',
                    borderColor: isFocus ? 'var(--accent)' : 'var(--border)',
                    opacity: isHidden ? 0.45 : 1,
                  }}
                >
                  <button onClick={() => onInspectPlayer(p.playerId)} className="flex-1 text-left min-w-0 cursor-pointer">
                    <div className="flex items-center gap-1.5">
                      <span className="w-1.5 h-3.5 rounded-full shrink-0" style={{ backgroundColor: isFriendly ? '#38bdf8' : '#ff2e97' }} />
                      <span className="font-bold truncate">{p.clanTag ? `${p.clanTag} ` : ''}{p.name}</span>
                    </div>
                    <div className="text-[10px] font-mono-tac truncate text-slate-400">
                      {(p.crafts ?? []).slice(0, 2).map(formatCraftName).join(', ') || '—'} · {p.airKills}A {p.groundKills + p.samKills}G {p.deaths}D
                    </div>
                  </button>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <span className="font-mono-tac font-bold text-cyan-300">{p.score}</span>
                    <button onClick={() => onToggleHide(p.playerId)} className="p-1 rounded hover:bg-white/10 cursor-pointer text-slate-400">
                      {isHidden ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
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
