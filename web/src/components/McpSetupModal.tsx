import { translate } from '../i18n';
import React, { useEffect, useMemo, useState } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  Cpu,
  Globe,
  Monitor,
  Radio,
  Shield,
  Smartphone,
  Wifi,
  X,
} from 'lucide-react';
import { renderSVG } from 'uqr';
import { useTacStore } from '../store/useTacStore';
import type { NetworkInfo } from '../types';
import { InfoTip } from './ui/InfoTip';
import { McpLinkIcon } from './ui/TacIcons';

type ModalSection = 'mcp' | 'mobile';
type ClientTab = 'antigravity' | 'claude' | 'codex' | 'endpoints';

export const McpSetupModal: React.FC = () => {
  const open = useTacStore((s) => s.mcpModalOpen);
  const mcpModalTab = useTacStore((s) => s.mcpModalTab);
  const setOpen = useTacStore((s) => s.setMcpModalOpen);
  const mcpLog = useTacStore((s) => s.ui.mcpLog);
  const launchMode = useTacStore((s) => s.launchMode);
  const isMacApp = launchMode === 'native' && /Mac/.test(navigator.userAgent);
  const openInBrowser = useTacStore((s) => s.openInBrowser);
  const addToast = useTacStore((s) => s.addToast);

  const [section, setSection] = useState<ModalSection>('mcp');
  const [clientTab, setClientTab] = useState<ClientTab>('antigravity');
  const [snippetHostMode, setSnippetHostMode] = useState<'local' | 'lan'>('local');
  const [netInfo, setNetInfo] = useState<NetworkInfo | null>(null);
  const [selectedIp, setSelectedIp] = useState<string>('');
  const [copiedKey, setCopiedKey] = useState<string>('');
  const [enablingFw, setEnablingFw] = useState(false);
  const [fwError, setFwError] = useState('');

  useEffect(() => {
    if (open) {
      setSection(mcpModalTab || 'mcp');
    }
  }, [open, mcpModalTab]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, setOpen]);

  useEffect(() => {
    if (!open) return;
    void fetch('/api/network')
      .then((r) => (r.ok ? r.json() : null))
      .then((data: NetworkInfo | null) => {
        if (!data) return;
        setNetInfo(data);
        setSelectedIp((prev) => prev || data.primaryIp || '');
      })
      .catch(() => undefined);
  }, [open]);

  const activeAddr = useMemo(() => {
    if (!netInfo?.addresses?.length) return null;
    return netInfo.addresses.find((a) => a.ip === selectedIp) ?? netInfo.addresses[0];
  }, [netInfo, selectedIp]);

  const localBaseUrl =
    typeof window !== 'undefined' && window.location.port === '5173'
      ? 'http://127.0.0.1:8787'
      : typeof window !== 'undefined'
        ? `http://127.0.0.1:${window.location.port || '8787'}`
        : 'http://127.0.0.1:8787';

  const lanBaseUrl = activeAddr?.url || netInfo?.primaryUrl || localBaseUrl;
  const lanBriefUrl = `${lanBaseUrl}/api/live/briefing`;

  const targetBase = snippetHostMode === 'lan' ? lanBaseUrl : localBaseUrl;
  const targetMcpUrl = `${targetBase}/mcp`;
  const targetSseUrl = `${targetBase}/sse`;
  const lanMcpUrl = activeAddr?.mcpUrl || netInfo?.primaryMcpUrl || `${lanBaseUrl}/mcp`;

  const qrSvg = useMemo(() => {
    try {
      return renderSVG(lanBaseUrl, {
        border: 2,
        pixelSize: 5,
        blackColor: '#040810',
        whiteColor: '#ffffff',
      });
    } catch {
      return '';
    }
  }, [lanBaseUrl]);

  const handleEnableFirewall = async () => {
    setEnablingFw(true);
    setFwError('');
    try {
      const res = await fetch('/api/network/firewall/enable', { method: 'POST' });
      const data = (await res.json()) as { ok?: boolean; firewallStatus?: string; error?: string };
      if (data.ok) {
        setNetInfo((prev) => (prev ? { ...prev, firewallStatus: data.firewallStatus || 'allowed' } : prev));
        addToast({
          title: 'Private LAN Access Enabled',
          message: `Port ${netInfo?.port || 8787} is now open for mobile devices on Wi-Fi.`,
          level: 'success',
        });
      } else {
        setFwError(data.error || 'Could not enable firewall rule automatically.');
      }
    } catch (err) {
      setFwError(err instanceof Error ? err.message : 'Request failed');
    } finally {
      setEnablingFw(false);
    }
  };

  if (!open) return null;

  const snippets: Record<Exclude<ClientTab, 'endpoints'>, { file: string; desc: string; code: string }> = {
    antigravity: {
      file: '~/.gemini/antigravity/mcp_config.json',
      desc: translate('Add WT-TAC Streamable HTTP MCP endpoint to Antigravity mcp_config.json:'),
      code: JSON.stringify(
        {
          mcpServers: {
            'wt-tac': {
              serverUrl: targetMcpUrl,
            },
          },
        },
        null,
        2,
      ),
    },
    claude: {
      file: translate('CLI or project .mcp.json'),
      desc: translate('Register with Claude Code CLI or drop into your workspace .mcp.json:'),
      code: `# CLI:\nclaude mcp add --transport http wt-tac ${targetMcpUrl}\n\n# Or .mcp.json:\n${JSON.stringify(
        {
          mcpServers: {
            'wt-tac': {
              type: 'http',
              url: targetMcpUrl,
            },
          },
        },
        null,
        2,
      )}`,
    },
    codex: {
      file: '~/.codex/config.toml',
      desc: translate('Add WT-TAC MCP server block to OpenAI Codex config.toml:'),
      code: `[mcp_servers.wt_tac]\nurl = "${targetMcpUrl}"`,
    },
  };

  const copyText = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(''), 1800);
    } catch {
      // Ignore clipboard failure
    }
  };

  const CopyBtn: React.FC<{ k: string; text: string; label?: string }> = ({ k, text, label = 'Copy' }) => {
    const ok = copiedKey === k;
    return (
      <button
        onClick={() => void copyText(k, text)}
        className="flex items-center gap-1 px-2.5 py-1 rounded border text-[11px] font-semibold cursor-pointer shrink-0"
        style={{
          borderColor: ok ? 'var(--accent-2)' : 'var(--border-strong)',
          backgroundColor: 'var(--surface-2)',
          color: ok ? 'var(--tone-emerald)' : 'var(--text)',
        }}
      >
        {ok ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
        {ok ? 'Copied' : label}
      </button>
    );
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-3 sm:p-4 bg-black/70 backdrop-blur-sm"
      onClick={() => setOpen(false)}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-3xl rounded-xl border shadow-2xl overflow-hidden flex flex-col max-h-[90vh]"
        style={{
          backgroundColor: 'var(--panel)',
          borderColor: 'var(--border-strong)',
          color: 'var(--text)',
        }}
      >
        {/* Header: Segmented Top-Level Switcher (MCP Server | Mobile Access) */}
        <div
          className="px-4 py-2.5 border-b flex items-center justify-between gap-2"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          <div className="flex items-center gap-2 min-w-0">
            <div
              className="inline-flex items-center gap-1 p-1 rounded-lg border"
              style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
            >
              <button
                onClick={() => setSection('mcp')}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-bold cursor-pointer transition"
                style={{
                  backgroundColor: section === 'mcp' ? 'var(--accent-soft)' : 'transparent',
                  color: section === 'mcp' ? 'var(--accent)' : 'var(--muted)',
                  border: section === 'mcp' ? '1px solid var(--accent)' : '1px solid transparent',
                }}
              >
                <McpLinkIcon className="w-3.5 h-3.5" />
                <span>MCP Server</span>
              </button>
              <button
                onClick={() => setSection('mobile')}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-bold cursor-pointer transition"
                style={{
                  backgroundColor: section === 'mobile' ? 'var(--accent-soft)' : 'transparent',
                  color: section === 'mobile' ? 'var(--accent)' : 'var(--muted)',
                  border: section === 'mobile' ? '1px solid var(--accent)' : '1px solid transparent',
                }}
              >
                <Smartphone className="w-3.5 h-3.5" />
                <span>Mobile Access</span>
              </button>
            </div>
            <InfoTip
              title={section === 'mcp' ? 'MCP Server (PC & LAN)' : 'Mobile Access (Wi-Fi)'}
              side="bottom"
              content={
                section === 'mcp'
                  ? 'Connect AI agents (Antigravity, Claude Code, Codex, etc.) on this PC or another device on your network to query telemetry, analyze replays, and draw tactical layers.'
                  : 'Open WT-TAC on any phone or tablet connected to the same Wi-Fi/LAN for a touch-optimized tactical map, SAM tracker, and Live Co-Pilot.'
              }
            />
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {launchMode === 'native' && (
              <button
                onClick={() => void openInBrowser()}
                title="Open web app in your default browser"
                className="flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-[11px] font-semibold cursor-pointer"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--accent)' }}
              >
                <Globe className="w-3.5 h-3.5" />
                <span className="hidden sm:inline">Browser</span>
              </button>
            )}
            <button
              onClick={() => setOpen(false)}
              aria-label="Close modal"
              className="p-1.5 rounded-lg border hover:opacity-80 cursor-pointer shrink-0"
              style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Body */}
        <div className="p-4 overflow-y-auto space-y-4">
          {section === 'mcp' ? (
            <>
              {/* Target Host Switcher (Local PC default vs LAN / Mobile) */}
              <div
                className="p-3 rounded-xl border space-y-2.5"
                style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <div
                      className="inline-flex rounded-md border p-0.5 text-[11px] font-semibold"
                      style={{ borderColor: 'var(--border)', backgroundColor: 'var(--panel)' }}
                    >
                      <button
                        onClick={() => setSnippetHostMode('local')}
                        className="flex items-center gap-1.5 px-2.5 py-1 rounded cursor-pointer"
                        style={{
                          backgroundColor: snippetHostMode === 'local' ? 'var(--accent-soft)' : 'transparent',
                          color: snippetHostMode === 'local' ? 'var(--accent)' : 'var(--muted)',
                        }}
                      >
                        <Monitor className="w-3.5 h-3.5" />
                        <span>This PC (Local)</span>
                      </button>
                      <button
                        onClick={() => setSnippetHostMode('lan')}
                        className="flex items-center gap-1.5 px-2.5 py-1 rounded cursor-pointer"
                        style={{
                          backgroundColor: snippetHostMode === 'lan' ? 'var(--accent-soft)' : 'transparent',
                          color: snippetHostMode === 'lan' ? 'var(--accent)' : 'var(--muted)',
                        }}
                      >
                        <Wifi className="w-3.5 h-3.5" />
                        <span>LAN / Mobile</span>
                      </button>
                    </div>
                    <InfoTip
                      title="Connection Scope"
                      content="Use This PC (Local) for AI clients running alongside War Thunder on this computer. Switch to LAN / Mobile to expose the endpoint to another laptop, phone, or tablet on your Wi-Fi."
                    />
                  </div>

                  {snippetHostMode === 'lan' && netInfo?.lanEnabled && (
                    <div className="flex items-center gap-2">
                      {netInfo.firewallStatus === 'allowed' ? (
                        <span
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[10px] font-mono-tac font-bold"
                          style={{
                            borderColor: 'rgba(16,185,129,0.5)',
                            backgroundColor: 'rgba(16,185,129,0.12)',
                            color: 'var(--tone-emerald)',
                          }}
                        >
                          <CheckCircle2 className="w-3 h-3" />
                          Port {netInfo.port} Open
                        </span>
                      ) : (
                        <button
                          onClick={() => void handleEnableFirewall()}
                          disabled={enablingFw}
                          className="flex items-center gap-1 px-2.5 py-1 rounded-md text-[10px] font-bold cursor-pointer disabled:opacity-50"
                          style={{ backgroundColor: 'var(--accent-2)', color: '#040810' }}
                        >
                          <Shield className="w-3 h-3" />
                          {enablingFw ? 'Waiting…' : 'Allow LAN'}
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {snippetHostMode === 'lan' && netInfo && netInfo.addresses.length > 1 && (
                  <div className="flex flex-wrap gap-1.5">
                    {netInfo.addresses.map((a) => {
                      const active = activeAddr?.ip === a.ip;
                      return (
                        <button
                          key={a.ip}
                          onClick={() => setSelectedIp(a.ip)}
                          className="px-2 py-0.5 rounded border text-[10px] font-mono-tac cursor-pointer"
                          style={{
                            backgroundColor: active ? 'var(--accent-soft)' : 'var(--panel)',
                            borderColor: active ? 'var(--accent)' : 'var(--border)',
                            color: active ? 'var(--accent)' : 'var(--muted)',
                          }}
                        >
                          {a.iface}: {a.ip}
                          {a.recommended ? ' ★' : ''}
                        </button>
                      );
                    })}
                  </div>
                )}

                {snippetHostMode === 'lan' && netInfo && !netInfo.lanEnabled && (
                  <div
                    className="p-2 rounded border text-[11px]"
                    style={{
                      backgroundColor: 'rgba(245, 158, 11, 0.12)',
                      borderColor: 'var(--warn)',
                      color: 'var(--tone-amber)',
                    }}
                  >
                    Bound to local-only (<code className="font-mono-tac">{netInfo.bindHost}</code>). {isMacApp ? (
                      <>Turn on &quot;Allow Phone/iPad Access&quot; in the WT-TAC menu at the top of the screen, or restart with --host 0.0.0.0 if it isn&apos;t there.</>
                    ) : (
                      <>
                        Restart with <code className="font-mono-tac">--host 0.0.0.0</code> and without <code className="font-mono-tac">--local-only</code> to enable LAN access.
                      </>
                    )}
                  </div>
                )}

                {/* Active MCP URL Copy Bar */}
                <div
                  className="px-2.5 py-2 rounded-lg border flex items-center justify-between gap-2"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)' }}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className="px-1.5 py-0.5 rounded text-[9px] font-mono-tac font-bold uppercase shrink-0"
                      style={{ backgroundColor: 'var(--accent-soft)', color: 'var(--accent)' }}
                    >
                      MCP
                    </span>
                    <code className="text-xs font-mono-tac truncate" style={{ color: 'var(--accent)' }}>
                      {targetMcpUrl}
                    </code>
                  </div>
                  <CopyBtn k="active-mcp" text={targetMcpUrl} />
                </div>
              </div>

              {/* Client Selector Row */}
              <div className="space-y-2.5">
                <div className="flex flex-wrap items-center gap-1.5">
                  {(
                    [
                      { id: 'antigravity', label: 'Antigravity' },
                      { id: 'claude', label: 'Claude Code' },
                      { id: 'codex', label: 'Codex' },
                      { id: 'endpoints', label: 'Endpoints' },
                    ] as { id: ClientTab; label: string }[]
                  ).map((item) => {
                    const active = clientTab === item.id;
                    return (
                      <button
                        key={item.id}
                        onClick={() => setClientTab(item.id)}
                        className="px-3 py-1.5 rounded-md text-xs font-semibold border cursor-pointer transition"
                        style={{
                          backgroundColor: active ? 'var(--accent-soft)' : 'var(--surface)',
                          borderColor: active ? 'var(--accent)' : 'var(--border)',
                          color: active ? 'var(--accent)' : 'var(--muted)',
                        }}
                      >
                        {item.label}
                      </button>
                    );
                  })}
                </div>

                {clientTab !== 'endpoints' ? (
                  <div
                    className="rounded-lg border overflow-hidden"
                    style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
                  >
                    <div
                      className="px-3 py-2 border-b flex items-center justify-between text-[11px] gap-2"
                      style={{ borderColor: 'var(--border)' }}
                    >
                      <div className="min-w-0 truncate">
                        <span style={{ color: 'var(--muted)' }}>{snippets[clientTab].desc} · </span>
                        <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>
                          {snippets[clientTab].file}
                        </code>
                      </div>
                      <CopyBtn k={clientTab} text={snippets[clientTab].code} />
                    </div>
                    <pre className="p-3 text-xs font-mono-tac overflow-x-auto leading-relaxed">
                      {snippets[clientTab].code}
                    </pre>
                  </div>
                ) : (
                  <div className="space-y-2">
                    {[
                      {
                        k: 'ep-http',
                        label: 'Streamable HTTP',
                        val: targetMcpUrl,
                        hint: 'Recommended transport for modern desktop, CLI, and mobile MCP clients.',
                      },
                      {
                        k: 'ep-sse',
                        label: 'Legacy SSE',
                        val: targetSseUrl,
                        hint: 'HTTP+SSE transport for older or mobile MCP clients that require /sse.',
                      },
                    ].map((row) => (
                      <div
                        key={row.k}
                        className="p-2.5 rounded-lg border flex items-center justify-between gap-2"
                        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                      >
                        <div className="min-w-0">
                          <div
                            className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider"
                            style={{ color: 'var(--muted)' }}
                          >
                            <span>{row.label}</span>
                            <InfoTip title={row.label} content={row.hint} iconSize={11} />
                          </div>
                          <div className="text-xs font-mono-tac truncate" style={{ color: 'var(--accent)' }}>
                            {row.val}
                          </div>
                        </div>
                        <CopyBtn k={row.k} text={row.val} />
                      </div>
                    ))}

                    <div
                      className="px-3 py-2 rounded-lg border flex items-center justify-between gap-2 text-[11px]"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--muted)' }}
                    >
                      <span className="flex items-center gap-1.5 font-medium">
                        <Radio className="w-3.5 h-3.5 shrink-0" style={{ color: 'var(--accent)' }} />
                        <span>Cloud mobile apps (HTTPS tunnel)</span>
                      </span>
                      <InfoTip
                        title="Remote / Cloud Mobile MCP"
                        content={
                          <>
                            Cloud-hosted MCP connectors (Claude / ChatGPT mobile) require public HTTPS rather than a LAN IP. Expose{' '}
                            <code className="font-mono-tac">{lanMcpUrl}</code> with <b>Tailscale Funnel</b> or{' '}
                            <b>Cloudflare Tunnel</b>, and optionally pass <code className="font-mono-tac">--token &lt;secret&gt;</code> when launching WT-TAC.
                          </>
                        }
                      />
                    </div>
                  </div>
                )}
              </div>

              {/* Live MCP Activity Feed */}
              <div>
                <div className="flex items-center justify-between mb-2">
                  <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider">
                    <Cpu className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />
                    <span>MCP Activity ({mcpLog.length})</span>
                    <InfoTip
                      title="MCP Activity Feed"
                      content="Updates live as AI agents draw overlays, query telemetry, or publish replay debriefs."
                    />
                  </div>
                </div>

                <div
                  className="rounded-lg border divide-y max-h-48 overflow-y-auto"
                  style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
                >
                  {mcpLog.length === 0 ? (
                    <div className="p-3 text-xs text-center" style={{ color: 'var(--muted)' }}>
                      No calls yet
                    </div>
                  ) : (
                    mcpLog.map((ev, idx) => (
                      <div
                        key={`${ev.ts}-${idx}`}
                        className="px-3 py-2 flex items-start justify-between gap-3 text-xs"
                        style={{ borderColor: 'var(--border)' }}
                      >
                        <div className="min-w-0">
                          <span
                            className="inline-block px-1.5 py-0.5 rounded font-mono-tac text-[10px] font-bold mr-2 border"
                            style={{
                              backgroundColor: 'var(--accent-soft)',
                              borderColor: 'var(--accent)',
                              color: 'var(--accent)',
                            }}
                          >
                            {ev.tool}
                          </span>
                          <span className="break-words">{ev.summary}</span>
                        </div>
                        <span className="text-[10px] font-mono-tac shrink-0" style={{ color: 'var(--muted)' }}>
                          {ev.ts ? new Date(ev.ts > 1e12 ? ev.ts : ev.ts * 1000).toLocaleTimeString() : ''}
                        </span>
                      </div>
                    ))
                  )}
                </div>
              </div>
            </>
          ) : (
            /* Panel 2: Mobile Access */
            <div className="space-y-3">
              {netInfo && !netInfo.lanEnabled && (
                <div
                  className="p-3 rounded-lg border text-xs"
                  style={{
                    backgroundColor: 'rgba(245, 158, 11, 0.12)',
                    borderColor: 'var(--warn)',
                    color: 'var(--tone-amber)',
                  }}
                >
                  Server is currently bound to local-only (<code className="font-mono-tac">{netInfo.bindHost}</code>). {isMacApp ? (
                    <>Turn on &quot;Allow Phone/iPad Access&quot; in the WT-TAC menu at the top of the screen, or restart with --host 0.0.0.0 if it isn&apos;t there.</>
                  ) : (
                    <>
                      Restart with <code className="font-mono-tac">--host 0.0.0.0</code> and without <code className="font-mono-tac">--local-only</code> to enable mobile LAN access.
                    </>
                  )}
                </div>
              )}

              <div className="grid grid-cols-1 md:grid-cols-[190px_1fr] gap-4 items-start">
                {/* Offline QR Code */}
                <div
                  className="p-3 rounded-xl border flex flex-col items-center gap-2"
                  style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                >
                  <div
                    className="w-[164px] h-[164px] bg-white rounded-lg p-1.5 flex items-center justify-center overflow-hidden [&>svg]:w-full [&>svg]:h-full"
                    dangerouslySetInnerHTML={{ __html: qrSvg }}
                  />
                  <div className="flex items-center gap-1 text-[10px]" style={{ color: 'var(--muted)' }}>
                    <span>Scan on phone or tablet</span>
                    <InfoTip
                      title="Mobile Fullscreen"
                      content="Open on your phone or tablet on the same Wi-Fi. Use Share → Add to Home Screen (iOS/Safari) or Install App (Android/Chrome) for fullscreen mode."
                    />
                  </div>
                </div>

                {/* Mobile Links & Wi-Fi Firewall */}
                <div className="space-y-2.5 min-w-0">
                  {netInfo && netInfo.addresses.length > 1 && (
                    <div className="flex flex-wrap gap-1.5">
                      {netInfo.addresses.map((a) => {
                        const active = activeAddr?.ip === a.ip;
                        return (
                          <button
                            key={a.ip}
                            onClick={() => setSelectedIp(a.ip)}
                            className="px-2 py-1 rounded border text-[10px] font-mono-tac cursor-pointer"
                            style={{
                              backgroundColor: active ? 'var(--accent-soft)' : 'var(--surface)',
                              borderColor: active ? 'var(--accent)' : 'var(--border)',
                              color: active ? 'var(--accent)' : 'var(--muted)',
                            }}
                          >
                            {a.iface}: {a.ip}
                            {a.recommended ? ' ★' : ''}
                          </button>
                        );
                      })}
                    </div>
                  )}

                  {/* Mobile Web App */}
                  <div
                    className="p-2.5 rounded-lg border flex items-center justify-between gap-2"
                    style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                  >
                    <div className="min-w-0">
                      <div
                        className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider"
                        style={{ color: 'var(--muted)' }}
                      >
                        <span>Mobile Web App</span>
                        <InfoTip
                          title="Mobile Web App"
                          content="Full touch tactical map, SAM tracker, and Live Co-Pilot on any phone or tablet."
                          iconSize={11}
                        />
                      </div>
                      <div className="text-xs font-mono-tac truncate" style={{ color: 'var(--accent)' }}>
                        {lanBaseUrl}
                      </div>
                    </div>
                    <CopyBtn k="web" text={lanBaseUrl} />
                  </div>

                  {/* Private Wi-Fi Firewall */}
                  {netInfo?.lanEnabled && (
                    <div
                      className="p-2.5 rounded-lg border space-y-2 text-[11px]"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        {netInfo.firewallStatus === 'allowed' ? (
                          <span className="flex items-center gap-1.5 font-bold" style={{ color: 'var(--tone-emerald)' }}>
                            <CheckCircle2 className="w-4 h-4" />
                            Port {netInfo.port} Open on Wi-Fi
                          </span>
                        ) : (
                          <span className="flex items-center gap-1.5 font-bold" style={{ color: 'var(--text)' }}>
                            <Shield className="w-3.5 h-3.5" style={{ color: 'var(--warn)' }} />
                            Private Wi-Fi Access (port {netInfo.port})
                          </span>
                        )}

                        {netInfo.firewallStatus !== 'allowed' && (
                          <button
                            onClick={() => void handleEnableFirewall()}
                            disabled={enablingFw}
                            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[11px] font-bold cursor-pointer disabled:opacity-50"
                            style={{ backgroundColor: 'var(--accent-2)', color: '#040810' }}
                          >
                            <Shield className="w-3.5 h-3.5" />
                            {enablingFw ? 'Waiting…' : 'Allow Mobile on Wi-Fi'}
                          </button>
                        )}
                      </div>

                      {fwError && (
                        <div className="text-[10px] font-mono-tac" style={{ color: 'var(--danger)' }}>
                          {fwError}
                        </div>
                      )}

                      {netInfo.firewallCommand && (
                        <details className="text-[10px]">
                          <summary className="cursor-pointer select-none" style={{ color: 'var(--muted)' }}>
                            Manual terminal command
                          </summary>
                          <div className="flex items-center gap-2 mt-1.5">
                            <pre
                              className="flex-1 p-2 rounded border text-[10px] font-mono-tac overflow-x-auto"
                              style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--tone-emerald)' }}
                            >
                              {netInfo.firewallCommand}
                            </pre>
                            <CopyBtn k="fw" text={netInfo.firewallCommand} />
                          </div>
                        </details>
                      )}
                    </div>
                  )}

                  {/* Voice / Shortcuts Sitrep */}
                  <div
                    className="p-2.5 rounded-lg border flex items-center justify-between gap-2"
                    style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                  >
                    <div className="min-w-0">
                      <div
                        className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider"
                        style={{ color: 'var(--muted)' }}
                      >
                        <span>Voice / Shortcuts Sitrep</span>
                        <InfoTip
                          title="Voice / Shortcuts Sitrep"
                          content="Zero-key live JSON summaryText endpoint for Apple Shortcuts, Siri, or mobile automation voice queries."
                          iconSize={11}
                        />
                      </div>
                      <div className="text-xs font-mono-tac truncate" style={{ color: 'var(--accent)' }}>
                        {lanBriefUrl}
                      </div>
                    </div>
                    <CopyBtn k="brief" text={lanBriefUrl} />
                  </div>
                </div>
              </div>

              {/* Shortcut to Mobile MCP Endpoints */}
              <div
                className="pt-2.5 border-t flex items-center justify-between text-[11px]"
                style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}
              >
                <span>Need a mobile MCP endpoint?</span>
                <button
                  onClick={() => {
                    setSnippetHostMode('lan');
                    setClientTab('endpoints');
                    setSection('mcp');
                  }}
                  className="inline-flex items-center gap-1 font-semibold cursor-pointer hover:underline"
                  style={{ color: 'var(--accent)' }}
                >
                  <McpLinkIcon className="w-3.5 h-3.5" />
                  <span>Open LAN MCP Endpoints →</span>
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
