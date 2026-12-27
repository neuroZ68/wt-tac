import { translate, useLanguage } from '../i18n';
import React, { useState } from 'react';
import { Check, Copy, Cpu, Terminal, X } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';

type ClientTab = 'antigravity' | 'claude' | 'codex';

export const McpSetupModal: React.FC = () => {
  const open = useTacStore((s) => s.mcpModalOpen);
  const setOpen = useTacStore((s) => s.setMcpModalOpen);
  const mcpLog = useTacStore((s) => s.ui.mcpLog);

  const [tab, setTab] = useState<ClientTab>('antigravity');
  const [copied, setCopied] = useState(false);

  if (!open) return null;

  const baseUrl =
    typeof window !== 'undefined' && window.location.port === '5173'
      ? 'http://127.0.0.1:8787'
      : typeof window !== 'undefined'
        ? window.location.origin
        : 'http://127.0.0.1:8787';

  const mcpUrl = `${baseUrl}/mcp`;

  const snippets: Record<ClientTab, { file: string; desc: string; code: string }> = {
    antigravity: {
      file: 'C:\\Users\\<you>\\.gemini\\antigravity\\mcp_config.json',
      desc: translate('Add WT-TAC Streamable HTTP MCP endpoint to Antigravity mcp_config.json:'),
      code: JSON.stringify(
        {
          mcpServers: {
            'wt-tac': {
              serverUrl: mcpUrl,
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
      code: `# CLI command:\nclaude mcp add --transport http wt-tac ${mcpUrl}\n\n# Or .mcp.json:\n${JSON.stringify(
        {
          mcpServers: {
            'wt-tac': {
              type: 'http',
              url: mcpUrl,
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
      code: `[mcp_servers.wt_tac]\nurl = "${mcpUrl}"`,
    },
  };

  const current = snippets[tab];

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(current.code);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Ignore clipboard failure
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
      <div
        className="w-full max-w-3xl rounded-xl border shadow-2xl overflow-hidden flex flex-col max-h-[88vh]"
        style={{
          backgroundColor: 'var(--panel)',
          borderColor: 'var(--border-strong)',
          color: 'var(--text)',
        }}
      >
        {/* Header */}
        <div
          className="px-4 py-3 border-b flex items-center justify-between"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          <div className="flex items-center gap-2.5">
            <Terminal className="w-4 h-4" style={{ color: 'var(--accent)' }} />
            <div>
              <h2 className="text-sm font-bold tracking-wide">
                {translate('WT-TAC MCP Server & Live Agent Telemetry')}
              </h2>
              <p className="text-[11px]" style={{ color: 'var(--muted)' }}>
                {translate('Endpoint:')} <code className="font-mono-tac">{mcpUrl}</code> {translate('· Live browser control via WebSocket')}
              </p>
            </div>
          </div>
          <button
            onClick={() => setOpen(false)}
            className="p-1.5 rounded-lg border hover:opacity-80 cursor-pointer"
            style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Body */}
        <div className="p-4 overflow-y-auto space-y-4">
          {/* Client Snippets */}
          <div>
            <div className="flex items-center gap-2 mb-2">
              {(
                [
                  { id: 'antigravity', label: 'Antigravity (mcp_config.json)' },
                  { id: 'claude', label: 'Claude Code (.mcp.json)' },
                  { id: 'codex', label: 'Codex (config.toml)' },
                ] as { id: ClientTab; label: string }[]
              ).map((item) => (
                <button
                  key={item.id}
                  onClick={() => setTab(item.id)}
                  className="px-3 py-1.5 rounded-md text-xs font-semibold border cursor-pointer transition"
                  style={{
                    backgroundColor: tab === item.id ? 'var(--accent-soft)' : 'var(--surface)',
                    borderColor: tab === item.id ? 'var(--accent)' : 'var(--border)',
                    color: tab === item.id ? 'var(--accent)' : 'var(--muted)',
                  }}
                >
                  {item.label}
                </button>
              ))}
            </div>

            <div
              className="rounded-lg border overflow-hidden"
              style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
            >
              <div
                className="px-3 py-2 border-b flex items-center justify-between text-[11px]"
                style={{ borderColor: 'var(--border)' }}
              >
                <div>
                  <span style={{ color: 'var(--muted)' }}>{current.desc} </span>
                  <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>
                    {current.file}
                  </code>
                </div>
                <button
                  onClick={handleCopy}
                  className="flex items-center gap-1 px-2.5 py-1 rounded border text-[11px] font-semibold cursor-pointer"
                  style={{
                    borderColor: 'var(--border-strong)',
                    backgroundColor: 'var(--surface-2)',
                    color: copied ? 'var(--accent-2)' : 'var(--text)',
                  }}
                >
                  {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
                  {copied ? translate('Copied') : translate('Copy')}
                </button>
              </div>
              <pre className="p-3 text-xs font-mono-tac overflow-x-auto leading-relaxed">
                {current.code}
              </pre>
            </div>
          </div>

          {/* Live MCP Activity Feed */}
          <div>
            <div className="flex items-center justify-between mb-2">
              <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider">
                <Cpu className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />
                <span>{translate('Live MCP Tool Call Log (')}{mcpLog.length})</span>
              </div>
              <span className="text-[11px]" style={{ color: 'var(--muted)' }}>
                {translate('Updates live as AI agents draw overlays, push widgets, or control playback')}
              </span>
            </div>

            <div
              className="rounded-lg border divide-y max-h-56 overflow-y-auto"
              style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
            >
              {mcpLog.length === 0 ? (
                <div className="p-4 text-xs text-center" style={{ color: 'var(--muted)' }}>
                  {translate('No MCP tool calls recorded in this session yet. Connect an AI client to')}{' '}
                  <code className="font-mono-tac">{mcpUrl}</code> {translate('to drive WT-TAC live.')}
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
                      {ev.ts ? new Date(ev.ts > 1e12 ? ev.ts : ev.ts * 1000).toLocaleTimeString(useLanguage.getState()) : ''}
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
