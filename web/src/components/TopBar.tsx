import { translate, languages, setLanguage, useLanguage, type Message, type Language } from '../i18n';
import React, { useEffect, useState } from 'react';
import {
  Activity,
  BarChart3,
  Download,
  FolderGit2,
  Link2,
  Map as MapIcon,
  MoreHorizontal,
  PlaySquare,
  Radio,
  Radar,
  Smartphone,
  Unlink2,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { ActiveViewType, ThemeType } from '../types';
import { CopilotIcon, McpLinkIcon } from './ui/TacIcons';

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
  const openMcpModal = useTacStore((s) => s.openMcpModal);
  const setAiCopilotOpen = useTacStore((s) => s.setAiCopilotOpen);
  const setUpdateModalOpen = useTacStore((s) => s.setUpdateModalOpen);
  const updateStatus = useTacStore((s) => s.updateStatus);
  const appVersion = useTacStore((s) => s.appVersion);
  const deviceSyncMode = useTacStore((s) => s.deviceSyncMode);
  const setDeviceSyncMode = useTacStore((s) => s.setDeviceSyncMode);

  const [mcpPulsing, setMcpPulsing] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);

  useEffect(() => {
    if (!lastMcpPulseAt) return;
    setMcpPulsing(true);
    const t = window.setTimeout(() => setMcpPulsing(false), 3500);
    return () => window.clearTimeout(t);
  }, [lastMcpPulseAt]);

  const latestMcp = mcpLog[0];

  return (
    <header
      className="phone-header min-h-12 py-1 flex-wrap shrink-0 px-3 flex items-center justify-between gap-2 border-b select-none z-30"
      style={{
        backgroundColor: 'var(--panel)',
        borderColor: 'var(--border)',
      }}
    >
      {/* Left: Brand + Nav Tabs */}
      <div className="flex items-center gap-2 min-w-0 phone:flex-1">
        <div className="flex phone:hidden items-center gap-1.5 shrink-0">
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
          <div className="hidden sm:flex items-center gap-1">
            <span className="text-xs font-extrabold tracking-widest uppercase">WT-TAC</span>
            <span
              className="hidden 2xl:inline text-[9px] px-1 py-0.2 rounded font-mono-tac border"
              style={{
                borderColor: 'var(--border-strong)',
                color: 'var(--accent)',
                backgroundColor: 'var(--surface)',
              }}
            >
              AWACS
            </span>
          </div>
        </div>

        <nav
          className="flex items-center gap-0.5 p-0.5 rounded-lg border shrink-0 phone:flex-1"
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
                aria-label={translate(item.label)}
                onClick={() => {
                  setView(item.id);
                  setMoreOpen(false);
                }}
                className="phone:flex-1 phone:justify-center phone:h-9 phone:[&>svg]:size-[18px] flex items-center gap-1 px-2 py-1 rounded-md text-xs font-semibold transition cursor-pointer whitespace-nowrap"
                style={{
                  backgroundColor: active ? 'var(--accent-soft)' : 'transparent',
                  color: active ? 'var(--accent)' : 'var(--muted)',
                  border: active ? '1px solid var(--accent)' : '1px solid transparent',
                }}
              >
                {item.icon}
                <span className="hidden 2xl:inline">{translate(item.label)}</span>
                <span className={`2xl:hidden ${active ? '' : 'phone:portrait:hidden'}`}>{translate(item.short)}</span>
              </button>
            );
          })}
        </nav>
      </div>

      {/* Phones keep one row: everything on the right moves into this menu */}
      <button
        onClick={() => setMoreOpen((open) => !open)}
        aria-label={translate('More')}
        aria-expanded={moreOpen}
        className="hidden phone:flex items-center justify-center w-11 h-10 rounded-lg border shrink-0"
        style={{
          backgroundColor: moreOpen ? 'var(--accent-soft)' : 'var(--surface)',
          borderColor: moreOpen ? 'var(--accent)' : 'var(--border)',
          color: moreOpen ? 'var(--accent)' : 'var(--text)',
        }}
      >
        <MoreHorizontal className="w-5 h-5" />
      </button>
      {moreOpen && <div className="hidden phone:block fixed inset-0 z-40" onClick={() => setMoreOpen(false)} />}

      {/* Right: Status Pills + Theme + MCP Setup */}
      <div
        onClick={(e) => {
          if ((e.target as HTMLElement).closest('[data-closes-menu]')) setMoreOpen(false);
        }}
        className={`phone-menu flex flex-wrap items-center gap-1.5 shrink-0 ${moreOpen ? '' : 'phone:hidden'}`}
      >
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
          data-closes-menu
          className="hidden md:flex phone:flex items-center gap-1.5 px-2 py-1 rounded-md border text-[11px] font-mono-tac cursor-pointer transition"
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

        {/* Multi-Device Camera/View Sync Mode */}
        <button
          onClick={() => setDeviceSyncMode(deviceSyncMode === 'mirror' ? 'independent' : 'mirror')}
          title={
            deviceSyncMode === 'independent'
              ? 'Solo mode: panning & switching tabs on this device will NOT move your PC (click to mirror PC)'
              : 'Sync mode: camera & active view mirror across PC and mobile devices (click for independent view on this device)'
          }
          className="hidden lg:flex phone:flex items-center gap-1 px-2 py-1 rounded-md border text-[11px] font-mono-tac cursor-pointer transition"
          style={{
            backgroundColor: deviceSyncMode === 'independent' ? 'var(--surface)' : 'var(--accent-soft)',
            borderColor: deviceSyncMode === 'independent' ? 'var(--border)' : 'var(--accent)',
            color: deviceSyncMode === 'independent' ? 'var(--muted)' : 'var(--accent)',
          }}
        >
          {deviceSyncMode === 'independent' ? <Unlink2 className="w-3 h-3" /> : <Link2 className="w-3 h-3" />}
          <span>{deviceSyncMode === 'independent' ? 'Solo' : 'Sync'}</span>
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
          className="hidden xl:flex phone:flex items-center rounded-md border p-0.5 text-[11px]"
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
                className="px-1.5 py-0.5 rounded font-medium cursor-pointer transition"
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

        {/* Version / Auto-Update Pill */}
        <button
          data-closes-menu
          onClick={() => setUpdateModalOpen(true)}
          title={
            updateStatus?.updateAvailable
              ? `Update available: v${updateStatus.latestVersion} (click to install & restart)`
              : `WT-TAC v${appVersion} — click to check for updates`
          }
          className={`hidden lg:flex phone:flex items-center gap-1 px-2 py-1 rounded-md border text-[10px] font-mono-tac font-bold cursor-pointer transition ${
            updateStatus?.updateAvailable ? 'animate-pulse' : ''
          }`}
          style={{
            backgroundColor: updateStatus?.updateAvailable ? 'rgba(57, 255, 136, 0.2)' : 'var(--surface)',
            borderColor: updateStatus?.updateAvailable ? 'var(--accent-2)' : 'var(--border)',
            color: updateStatus?.updateAvailable ? 'var(--accent-2)' : 'var(--muted)',
          }}
        >
          {updateStatus?.updateAvailable && <Download className="w-3 h-3" />}
          <span>{updateStatus?.updateAvailable ? `v${updateStatus.latestVersion}` : `v${appVersion}`}</span>
        </button>

        <span className="hidden sm:block phone:hidden h-4 w-px mx-0.5" style={{ backgroundColor: 'var(--border)' }} />

        {/* Live Co-Pilot Button */}
        <button
          data-closes-menu
          onClick={() => setAiCopilotOpen(true)}
          title="Open Live AI Co-Pilot"
          className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border text-xs font-bold cursor-pointer transition hover:brightness-110"
          style={{
            backgroundColor: 'rgba(16, 185, 129, 0.14)',
            borderColor: 'var(--accent-2)',
            color: 'var(--tone-emerald)',
          }}
        >
          <CopilotIcon className="w-3.5 h-3.5" />
          <span className="hidden sm:inline phone:inline">Co-Pilot</span>
        </button>

        {/* Prominent MCP Server Entrance (PC + LAN) */}
        <button
          data-closes-menu
          onClick={() => openMcpModal('mcp')}
          title={
            latestMcp
              ? translate('Last MCP call: {tool} — {summary}', { tool: latestMcp.tool, summary: latestMcp.summary })
              : translate('Setup MCP')
          }
          className={`flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border text-xs font-bold cursor-pointer transition hover:brightness-110 ${
            mcpPulsing ? 'ring-1 ring-cyan-400/70' : ''
          }`}
          style={{
            backgroundColor: 'var(--accent-soft)',
            borderColor: 'var(--accent)',
            color: 'var(--accent)',
          }}
        >
          <McpLinkIcon className={`w-3.5 h-3.5 ${mcpPulsing ? 'animate-pulse' : ''}`} />
          <span className="hidden sm:inline phone:inline">MCP</span>
          {mcpLog.length > 0 && (
            <span
              className="px-1 rounded text-[10px] font-mono-tac"
              style={{ backgroundColor: 'var(--panel)', color: 'var(--accent)' }}
            >
              {mcpLog.length}
            </span>
          )}
        </button>

        {/* Mobile Access Button (QR / Wi-Fi) */}
        <button
          data-closes-menu
          onClick={() => openMcpModal('mobile')}
          title="Open WT-TAC on a phone or tablet over Wi-Fi/LAN"
          className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border text-xs font-semibold cursor-pointer transition hover:brightness-110"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: 'var(--border-strong)',
            color: 'var(--text)',
          }}
        >
          <Smartphone className="w-3.5 h-3.5" style={{ color: 'var(--muted)' }} />
          <span className="hidden md:inline phone:inline">Mobile</span>
        </button>
      </div>
    </header>
  );
};
