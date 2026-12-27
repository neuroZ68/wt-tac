import { translate, languages, setLanguage, useLanguage, type Message, type Language } from '../i18n';
import React, { useEffect, useState } from 'react';
import {
  Activity,
  BarChart3,
  Cpu,
  FolderGit2,
  Map as MapIcon,
  PlaySquare,
  Radio,
  Radar,
  Terminal,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { ActiveViewType, ThemeType } from '../types';

const NAV_ITEMS: { id: ActiveViewType; label: Message; short: Message; icon: React.ReactNode }[] = [
  { id: 'tactical', label: 'Tactical Map', short: 'Map', icon: <MapIcon className="w-3.5 h-3.5" /> },
  { id: 'replay', label: 'Replay Studio', short: 'Replay', icon: <PlaySquare className="w-3.5 h-3.5" /> },
  { id: 'library', label: 'Match Library', short: 'Library', icon: <FolderGit2 className="w-3.5 h-3.5" /> },
  { id: 'trends', label: 'Trends', short: 'Trends', icon: <BarChart3 className="w-3.5 h-3.5" /> },
  { id: 'live', label: 'Live 8111', short: 'Live', icon: <Radio className="w-3.5 h-3.5" /> },
];

const THEMES: { id: ThemeType; label: Message }[] = [
  { id: 'tacview', label: 'Tacview' },
  { id: 'dark', label: 'Dark' },
  { id: 'light', label: 'Light' },
];

export const TopBar: React.FC = () => {
  const language = useLanguage();
  const activeView = useTacStore((s) => s.ui.activeView);
  const theme = useTacStore((s) => s.ui.theme);
  const wsConnected = useTacStore((s) => s.wsConnected);
  const live = useTacStore((s) => s.live);
  const mcpLog = useTacStore((s) => s.ui.mcpLog);
  const lastMcpPulseAt = useTacStore((s) => s.lastMcpPulseAt);
  const setView = useTacStore((s) => s.setView);
  const setTheme = useTacStore((s) => s.setTheme);
  const setMcpModalOpen = useTacStore((s) => s.setMcpModalOpen);

  const [mcpPulsing, setMcpPulsing] = useState(false);

  useEffect(() => {
    if (!lastMcpPulseAt) return;
    setMcpPulsing(true);
    const t = window.setTimeout(() => setMcpPulsing(false), 3500);
    return () => window.clearTimeout(t);
  }, [lastMcpPulseAt]);

  const latestMcp = mcpLog[0];

  return (
    <header
      className="min-h-12 py-1 flex-wrap shrink-0 px-3 flex items-center justify-between gap-2 border-b select-none z-30"
      style={{
        backgroundColor: 'var(--panel)',
        borderColor: 'var(--border)',
      }}
    >
      {/* Left: Brand + Nav Tabs */}
      <div className="flex items-center gap-3 min-w-0 flex-1 basis-full md:basis-0">
        <div className="flex items-center gap-2 shrink-0">
          <div
            className="w-7 h-7 rounded-md flex items-center justify-center border shadow-sm"
            style={{
              backgroundColor: 'var(--accent-soft)',
              borderColor: 'var(--accent)',
              color: 'var(--accent)',
            }}
          >
            <Radar className="w-4 h-4" />
          </div>
          <div className="leading-tight hidden min-[1360px]:block">
            <div className="text-xs font-extrabold tracking-widest uppercase flex items-center gap-1.5">
              <span>WT-TAC</span>
              <span
                className="text-[9px] px-1 py-0.2 rounded font-mono-tac border"
                style={{
                  borderColor: 'var(--border-strong)',
                  color: 'var(--accent)',
                  backgroundColor: 'var(--surface)',
                }}
              >
                AWACS
              </span>
            </div>
            <div className="text-[10px] tracking-wider uppercase" style={{ color: 'var(--muted)' }}>
              {translate('Tactical & Replay Suite')}
            </div>
          </div>
        </div>

        <nav
          className="flex items-center gap-1 p-0.5 rounded-lg border overflow-x-auto"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: 'var(--border)',
          }}
        >
          {NAV_ITEMS.map((item) => {
            const active = activeView === item.id;
            return (
              <button
                key={item.id}
                title={translate(item.label)}
                onClick={() => setView(item.id)}
                className="flex items-center gap-1.5 px-2 py-1 rounded-md text-xs font-semibold transition cursor-pointer whitespace-nowrap"
                style={{
                  backgroundColor: active ? 'var(--accent-soft)' : 'transparent',
                  color: active ? 'var(--accent)' : 'var(--muted)',
                  border: active ? '1px solid var(--accent)' : '1px solid transparent',
                }}
              >
                {item.icon}
                <span className="hidden min-[1720px]:inline">{translate(item.label)}</span>
                <span className="min-[1720px]:hidden">{translate(item.short)}</span>
              </button>
            );
          })}
        </nav>
      </div>

      {/* Right: Status Pills + Theme + MCP Setup */}
      <div className="flex flex-wrap items-center gap-2 max-md:w-full max-md:justify-end">
        {/* WT Port 8111 Indicator */}
        <button
          onClick={() => setView('live')}
          title={
            live.connected
              ? live.inMatch
                ? translate('WT 8111 Live: {map} ({alt}m)', { map: live.detectedMapId || translate('In Match'), alt: Math.round(live.altM) })
                : translate('War Thunder Port 8111 Connected (Hangar)')
              : translate('War Thunder Port 8111 Offline')
          }
          className="hidden xl:flex items-center gap-1.5 px-2 py-1 rounded-md border text-[11px] font-mono-tac cursor-pointer transition"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
            color: live.connected ? 'var(--text)' : 'var(--muted)',
          }}
        >
          <span
            className={`w-2 h-2 rounded-full ${live.inMatch ? 'animate-pulse' : ''}`}
            style={{
              backgroundColor: live.inMatch
                ? 'var(--accent-2)'
                : live.connected
                  ? 'var(--warn)'
                  : '#64748b',
            }}
          />
          <span>8111</span>
          <span className="opacity-75">
            {live.inMatch ? translate('IN-MATCH') : live.connected ? translate('HANGAR') : translate('OFF')}
          </span>
        </button>

        {/* Replay Auto-Watcher / WS Sync Indicator */}
        <div
          title={wsConnected ? translate('WebSocket Sync + Replay Auto-Watcher Active') : translate('WebSocket Reconnecting...')}
          className="hidden 2xl:flex items-center gap-1.5 px-2 py-1 rounded-md border text-[11px] font-mono-tac"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: 'var(--border)',
            color: wsConnected ? 'var(--accent-2)' : 'var(--warn)',
          }}
        >
          <Activity className={`w-3 h-3 ${wsConnected ? '' : 'animate-spin'}`} />
          <span>{wsConnected ? translate('WATCHER LIVE') : translate('SYNCING')}</span>
        </div>

        {/* Agent MCP Activity Pulse */}
        <button
          onClick={() => setMcpModalOpen(true)}
          title={latestMcp ? translate('Last MCP call: {tool} — {summary}', { tool: latestMcp.tool, summary: latestMcp.summary }) : translate('MCP Agent Activity Log')}
          className="hidden xl:flex items-center gap-1.5 px-2 py-1 rounded-md border text-[11px] font-mono-tac cursor-pointer transition"
          style={{
            backgroundColor: mcpPulsing ? 'var(--accent-soft)' : 'var(--surface)',
            borderColor: mcpPulsing ? 'var(--accent)' : 'var(--border)',
            color: mcpPulsing ? 'var(--accent)' : 'var(--text)',
          }}
        >
          <Cpu className={`w-3.5 h-3.5 ${mcpPulsing ? 'animate-pulse' : ''}`} />
          <span>MCP</span>
          <span
            className="px-1 rounded text-[10px]"
            style={{ backgroundColor: 'var(--surface-2)', color: 'var(--accent)' }}
          >
            {mcpLog.length}
          </span>
        </button>

        <select
          aria-label={translate('Language')}
          title={translate('Language')}
          value={language}
          onChange={(event) => setLanguage(event.target.value as Language)}
          className="rounded-md border px-1 py-1 text-xs cursor-pointer"
          style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
        >
          {Object.entries(languages).map(([code, name]) => (
            <option key={code} value={code} lang={code}>{name}</option>
          ))}
        </select>

        {/* Theme Switcher */}
        <div
          className="flex items-center rounded-md border p-0.5 text-[11px]"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: 'var(--border)',
          }}
        >
          {THEMES.map((t) => {
            const active = theme === t.id;
            return (
              <button
                key={t.id}
                onClick={() => setTheme(t.id)}
                className="px-2 py-0.5 rounded font-medium cursor-pointer transition"
                style={{
                  backgroundColor: active ? 'var(--surface-2)' : 'transparent',
                  color: active ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {translate(t.label)}
              </button>
            );
          })}
        </div>

        {/* Setup MCP Button */}
        <button
          onClick={() => setMcpModalOpen(true)}
          title={translate('Setup MCP')}
          className="flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-xs font-semibold cursor-pointer transition hover:brightness-110"
          style={{
            backgroundColor: 'var(--accent-soft)',
            borderColor: 'var(--accent)',
            color: 'var(--accent)',
          }}
        >
          <Terminal className="w-3.5 h-3.5" />
          <span className="hidden xl:inline">{translate('Setup MCP')}</span>
        </button>
      </div>
    </header>
  );
};
