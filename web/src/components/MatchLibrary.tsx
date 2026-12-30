import { translate, outcomeLabel } from '../i18n';
import React, { useMemo, useState } from 'react';
import {
  FileCode2,
  FolderSearch,
  Play,
  RefreshCw,
  Search,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { GameModeType, ReplayMeta } from '../types';
import { InfoTip } from './ui/InfoTip';
import { TacIntelIcon } from './ui/TacIcons';

type ModeFilter = 'all' | GameModeType;

export const MatchLibrary: React.FC = () => {
  const replays = useTacStore((s) => s.replays);
  const pendingAI = useTacStore((s) => s.pendingAI);
  const decodingId = useTacStore((s) => s.decodingId);
  const scanningReplays = useTacStore((s) => s.scanningReplays);
  const scanReplays = useTacStore((s) => s.scanReplays);
  const loadReplay = useTacStore((s) => s.loadReplay);
  const decodeReplay = useTacStore((s) => s.decodeReplay);
  const requestReplayAI = useTacStore((s) => s.requestReplayAI);
  const setView = useTacStore((s) => s.setView);
  const addToast = useTacStore((s) => s.addToast);

  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<ModeFilter>('all');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return [...replays]
      .sort((a, b) => b.modifiedUnix - a.modifiedUnix)
      .filter((r) => {
        if (filter !== 'all' && r.gameType !== filter) return false;
        if (!q) return true;
        return (
          r.fileName.toLowerCase().includes(q) ||
          r.mapLabel.toLowerCase().includes(q) ||
          r.level.toLowerCase().includes(q) ||
          r.author.toLowerCase().includes(q) ||
          (r.summary?.crafts ?? []).some((c) => c.toLowerCase().includes(q))
        );
      });
  }, [replays, query, filter]);

  const handleOpen = async (r: ReplayMeta) => {
    setView('replay');
    if (r.decoded) {
      await loadReplay(r.id);
    } else {
      await decodeReplay(r.id);
    }
  };

  const handleAnalyzeLatest = async () => {
    const latest = [...replays].sort((a, b) => b.modifiedUnix - a.modifiedUnix)[0];
    if (!latest) return;
    await handleOpen(latest);
  };

  return (
    <div className="flex-1 overflow-y-auto p-4 lg:p-6 space-y-4">
      {/* Header & Actions */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <h1 className="text-lg font-extrabold tracking-wide">{translate('Match Library')}</h1>
          <span
            className="px-2 py-0.5 rounded-full text-[11px] font-mono-tac font-bold border"
            style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--accent)' }}
          >
            {replays.length}
          </span>
          <InfoTip
            title={translate('Replay Match Library')}
            content={
              <div className="space-y-1">
                <div>
                  {replays.length} {translate('indexed')} <code className="font-mono-tac">.wrpl</code> {translate('replays · Auto-watched in real time')}
                </div>
                <div>{translate('Header indexed · Click Decode to extract 32-player tracks, ordnance & coaching')}</div>
              </div>
            }
          />
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={() => void scanReplays()}
            disabled={scanningReplays}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-xs font-semibold cursor-pointer hover:brightness-110 disabled:opacity-50"
            style={{
              backgroundColor: 'var(--surface)',
              borderColor: 'var(--border-strong)',
              color: 'var(--text)',
            }}
          >
            <FolderSearch className={`w-3.5 h-3.5 ${scanningReplays ? 'animate-spin' : ''}`} />
            <span>{scanningReplays ? translate('Scanning...') : translate('Scan Folders')}</span>
          </button>

          <button
            onClick={() => void handleAnalyzeLatest()}
            disabled={replays.length === 0 || decodingId !== null}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-bold cursor-pointer hover:brightness-110 disabled:opacity-50"
            style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
          >
            <TacIntelIcon className="w-3.5 h-3.5" />
            <span>{translate('Analyze Latest')}</span>
          </button>
        </div>
      </div>

      {/* Pending AI Replay Queue Banner */}
      {pendingAI.length > 0 && (
        <div
          className="px-3 py-2 rounded-xl border flex flex-wrap items-center justify-between gap-2 text-xs"
          style={{ backgroundColor: 'rgba(245, 158, 11, 0.12)', borderColor: 'var(--warn)' }}
        >
          <div className="flex items-center gap-2 min-w-0">
            <TacIntelIcon className="w-3.5 h-3.5 shrink-0" style={{ color: 'var(--tone-amber)' }} />
            <span className="truncate">
              <strong style={{ color: 'var(--tone-amber)' }}>{pendingAI.length} {translate('replay(s)')}</strong>{' '}
              {translate('queued for external AI debrief via MCP (newest:')}{' '}
              <span className="font-mono-tac text-[11px]" style={{ color: 'var(--muted)' }}>
                {pendingAI[0].mapLabel || pendingAI[0].fileName}
              </span>)
            </span>
            <InfoTip
              title="External AI Queue"
              content={
                <>
                  External AIs poll queued replays via MCP (<code className="font-mono-tac">replay_poll_pending</code>) and publish debriefs &amp; map layers.
                </>
              }
            />
          </div>
          <button
            onClick={() => {
              const p = `Analyze my queued War Thunder replay(s) via wt-tac MCP: call replay_poll_pending(), read newestPacket, and publish a full tactical debrief + annotations + replay map layers using replay_publish_analysis.`;
              void navigator.clipboard?.writeText(p);
              addToast({ title: translate('Copied Pending AI Prompt'), message: translate('Paste into Antigravity / Claude / Codex'), level: 'success' });
            }}
            className="px-3 py-1 rounded-md text-xs font-bold cursor-pointer shrink-0"
            style={{ backgroundColor: '#facc15', color: '#040810' }}
          >
            {translate('Copy Pending AI Prompt')}
          </button>
        </div>
      )}

      {/* Search + Mode Filter Pills */}
      <div className="flex flex-wrap items-center gap-3">
        <div
          className="flex items-center gap-2 px-3 py-1.5 rounded-lg border flex-1 min-w-[240px] max-w-md"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)' }}
        >
          <Search className="w-4 h-4 shrink-0" style={{ color: 'var(--muted)' }} />
          <input
            type="text"
            placeholder={translate('Search map, aircraft, player, filename...')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full bg-transparent text-xs outline-none"
          />
        </div>

        <div
          className="flex items-center gap-1 p-1 rounded-lg border text-xs"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
        >
          {(
            [
              { id: 'all', label: translate('All') },
              { id: 'nuclear_escalation', label: translate('Nuclear Escalation') },
              { id: 'air_rb', label: translate('Air RB') },
            ] as { id: ModeFilter; label: string }[]
          ).map((f) => (
            <button
              key={f.id}
              onClick={() => setFilter(f.id)}
              className="px-3 py-1 rounded-md font-semibold cursor-pointer transition"
              style={{
                backgroundColor: filter === f.id ? 'var(--accent-soft)' : 'transparent',
                color: filter === f.id ? 'var(--accent)' : 'var(--muted)',
              }}
            >
              {f.label}
            </button>
          ))}
        </div>
      </div>

      {/* Match List */}
      {filtered.length === 0 ? (
        <div
          className="p-8 rounded-xl border text-center text-xs"
          style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
        >
          {translate('No replays matched your filter. Click')} <strong>{translate('Scan Folders')}</strong> {translate('to index your War Thunder Replays directory.')}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3">
          {filtered.map((r) => {
            const isBusy = decodingId === r.id;
            const isNE = r.gameType === 'nuclear_escalation';
            const sum = r.summary;
            return (
              <div
                key={r.id}
                className="p-3.5 rounded-xl border flex flex-col justify-between gap-3 transition hover:border-cyan-400/60"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
              >
                <div className="space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5 flex-wrap">
                        <span
                          className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] font-bold uppercase border"
                          style={{
                            backgroundColor: isNE ? 'rgba(245, 158, 11, 0.14)' : 'var(--accent-soft)',
                            borderColor: isNE ? 'var(--warn)' : 'var(--accent)',
                            color: isNE ? 'var(--tone-amber)' : 'var(--accent)',
                          }}
                        >
                          {isNE ? translate('Nuke Esc') : r.gameType === 'air_rb' ? translate('Air RB') : r.gameType}
                        </span>
                        {r.isMirror && (
                          <span
                            className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] border font-semibold"
                            style={{ backgroundColor: 'rgba(168,85,247,0.14)', borderColor: 'rgba(168,85,247,0.45)', color: 'var(--tone-purple)' }}
                          >
                            {translate('MIRROR')}
                          </span>
                        )}
                        {r.aiStatus === 'analyzed' && (
                          <span
                            className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] font-bold border"
                            style={{ backgroundColor: 'rgba(16,185,129,0.14)', borderColor: 'rgba(16,185,129,0.45)', color: 'var(--tone-emerald)' }}
                          >
                            {translate('AI')} {r.aiGrade || translate('DONE')}
                          </span>
                        )}
                        {r.aiStatus === 'pending' && (
                          <span
                            className="px-1.5 py-0.5 rounded font-mono-tac text-[10px] font-bold border"
                            style={{ backgroundColor: 'rgba(245,158,11,0.14)', borderColor: 'rgba(245,158,11,0.45)', color: 'var(--tone-amber)' }}
                          >
                            {translate('AI QUEUED')}
                          </span>
                        )}
                      </div>
                      <h3 className="font-bold text-sm mt-1 truncate">
                        {r.mapLabel || r.level || r.fileName}
                      </h3>
                    </div>

                    {sum && (
                      <span
                        className="px-2 py-0.5 rounded font-mono-tac text-[10px] font-bold shrink-0"
                        style={{
                          backgroundColor:
                            sum.outcome === 'Victory'
                              ? 'rgba(52, 211, 153, 0.15)'
                              : 'rgba(239, 68, 68, 0.15)',
                          color: sum.outcome === 'Victory' ? '#34d399' : '#f87171',
                        }}
                      >
                        {outcomeLabel(sum.outcome)}
                      </span>
                    )}
                  </div>

                  <div className="text-[11px] font-mono-tac truncate" style={{ color: 'var(--muted)' }}>
                    {r.fileName} · {r.fileSizeMB.toFixed(1)} MB · {r.modifiedLocal}
                  </div>

                  {sum ? (
                    <div
                      className="grid grid-cols-4 gap-1.5 p-2 rounded-lg border font-mono-tac text-[11px]"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                    >
                      <div>
                        <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('RANK')}</div>
                        <div className="font-bold">#{sum.rank}/{sum.totalPlayers}</div>
                      </div>
                      <div>
                        <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('SCORE')}</div>
                        <div className="font-bold" style={{ color: 'var(--tone-cyan)' }}>{sum.score}</div>
                      </div>
                      <div>
                        <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('KILLS')}</div>
                        <div className="font-bold" style={{ color: 'var(--tone-emerald)' }}>
                          {sum.airKills}A/{sum.groundKills}G
                        </div>
                      </div>
                      <div>
                        <div className="text-[9px]" style={{ color: 'var(--muted)' }}>{translate('DEATHS')}</div>
                        <div className="font-bold" style={{ color: 'var(--tone-rose)' }}>{sum.deaths}</div>
                      </div>
                    </div>
                  ) : (
                    <div
                      className="px-2.5 py-2 rounded-lg border flex items-center gap-2 text-[11px]"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--muted)' }}
                    >
                      <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: 'var(--border-strong)' }} />
                      <span>{translate('Header indexed · Click Decode to extract 32-player tracks, ordnance & coaching')}</span>
                    </div>
                  )}
                </div>

                <div className="flex items-center justify-between gap-2 pt-1 border-t" style={{ borderColor: 'var(--border)' }}>
                  <div className="text-[10px] font-mono-tac truncate" style={{ color: 'var(--muted)' }}>
                    {sum?.crafts?.slice(0, 2).join(', ') || r.author || r.sessionHex}
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
                    {r.decoded && (
                      <button
                        onClick={() => {
                          void requestReplayAI(r.id).then((res) => {
                            if (res?.mcpPrompt) {
                              void navigator.clipboard?.writeText(res.mcpPrompt);
                              addToast({ title: translate('Queued for AI (MCP)'), message: translate('Prompt copied to clipboard'), level: 'success' });
                            }
                          });
                        }}
                        title={translate('Queue for AI Debrief via MCP')}
                        className="p-1.5 rounded border cursor-pointer hover:brightness-110"
                        style={{ borderColor: 'rgba(250,204,21,0.4)', color: '#facc15' }}
                      >
                        <TacIntelIcon className="w-3.5 h-3.5" />
                      </button>
                    )}

                    {r.decoded && (
                      <button
                        onClick={() => void decodeReplay(r.id)}
                        disabled={isBusy}
                        title={translate('Re-decode Replay')}
                        className="p-1.5 rounded border cursor-pointer"
                        style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}
                      >
                        <RefreshCw className={`w-3.5 h-3.5 ${isBusy ? 'animate-spin' : ''}`} />
                      </button>
                    )}

                    <button
                      onClick={() => void handleOpen(r)}
                      disabled={isBusy}
                      className="flex items-center gap-1.5 px-3 py-1 rounded-md text-xs font-bold cursor-pointer disabled:opacity-50"
                      style={{
                        backgroundColor: r.decoded ? 'var(--accent-soft)' : 'var(--accent)',
                        border: r.decoded ? '1px solid var(--accent)' : 'none',
                        color: r.decoded ? 'var(--accent)' : '#040810',
                      }}
                    >
                      {r.decoded ? <Play className="w-3.5 h-3.5" /> : <FileCode2 className="w-3.5 h-3.5" />}
                      <span>{isBusy ? translate('Decoding...') : r.decoded ? translate('Open Studio') : translate('Decode')}</span>
                    </button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
