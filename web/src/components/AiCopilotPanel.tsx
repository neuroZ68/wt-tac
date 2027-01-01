import React, { useEffect, useRef, useState } from 'react';
import {
  Cpu,
  Radio,
  Send,
  Settings,
  Volume2,
  VolumeX,
  X,
} from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { AIChatMessage, AIConfigPublic, LiveBriefing } from '../types';
import { InfoTip } from './ui/InfoTip';
import { CopilotIcon, McpLinkIcon, TacIntelIcon } from './ui/TacIcons';

const QUICK_PROMPTS: { label: string; prompt: string }[] = [
  { label: 'Alive SAMs?', prompt: 'Which S-300 / SAM radars are alive right now?' },
  { label: 'Live Sitrep & Threats', prompt: 'Live sitrep & nearest bandit / SPI distance' },
  { label: 'Plan DEAD Route', prompt: 'Plan a safe DEAD route on this map & draw it' },
  { label: 'Latest Replay Debrief', prompt: 'Analyze my latest replay & top mistakes' },
];

const PROVIDERS = [
  { id: 'openrouter', label: 'OpenRouter', baseUrl: 'https://openrouter.ai/api/v1', model: 'google/gemini-2.5-flash' },
  { id: 'openai', label: 'OpenAI', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4.1-mini' },
  { id: 'anthropic', label: 'Anthropic', baseUrl: 'https://api.anthropic.com/v1', model: 'claude-sonnet-4-20250514' },
  { id: 'ollama', label: 'Ollama (Local)', baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:14b' },
];

export const AiCopilotPanel: React.FC = () => {
  const open = useTacStore((s) => s.aiCopilotOpen);
  const setOpen = useTacStore((s) => s.setAiCopilotOpen);
  const openMcpModal = useTacStore((s) => s.openMcpModal);
  const live = useTacStore((s) => s.live);
  const addToast = useTacStore((s) => s.addToast);

  const [messages, setMessages] = useState<AIChatMessage[]>([]);
  const [input, setInput] = useState('');
  const [sending, setSending] = useState(false);
  const [voiceOn, setVoiceOn] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const [cfg, setCfg] = useState<AIConfigPublic | null>(null);
  const [formProvider, setFormProvider] = useState('openrouter');
  const [formBaseUrl, setFormBaseUrl] = useState('https://openrouter.ai/api/v1');
  const [formModel, setFormModel] = useState('google/gemini-2.5-flash');
  const [formKey, setFormKey] = useState('');
  const [savingCfg, setSavingCfg] = useState(false);

  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    void fetch('/api/ai/config')
      .then((r) => (r.ok ? r.json() : null))
      .then((data: AIConfigPublic | null) => {
        if (!data) return;
        setCfg(data);
        setFormProvider(data.provider || 'openrouter');
        setFormBaseUrl(data.baseUrl || '');
        setFormModel(data.model || '');
      })
      .catch(() => undefined);
  }, [open]);

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [messages, sending]);

  if (!open) return null;

  const speakText = (text: string) => {
    if (!voiceOn || typeof window === 'undefined' || !('speechSynthesis' in window)) return;
    try {
      window.speechSynthesis.cancel();
      const cleaned = text.replace(/[*`#_]/g, '').slice(0, 600);
      const u = new SpeechSynthesisUtterance(cleaned);
      u.rate = 1.08;
      window.speechSynthesis.speak(u);
    } catch {
      // Ignore TTS failures on restricted browsers
    }
  };

  const handleInstantSitrep = async () => {
    setSending(true);
    try {
      const res = await fetch('/api/live/briefing');
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = (await res.json()) as LiveBriefing;
      const reply = data.summaryText || 'No live telemetry available yet.';
      setMessages((m) => [
        ...m,
        { role: 'user', content: 'Instant Sitrep (Zero-Key)', ts: Date.now() },
        {
          role: 'assistant',
          content: reply,
          toolCalls: [{ tool: 'api/live/briefing', summary: data.inMatch ? 'in-match' : 'standby', isError: false }],
          ts: Date.now(),
        },
      ]);
      speakText(reply);
    } catch (err) {
      addToast({
        title: 'Sitrep failed',
        message: err instanceof Error ? err.message : 'Network error',
        level: 'error',
      });
    } finally {
      setSending(false);
    }
  };

  const sendMessage = async (text: string) => {
    const trimmed = text.trim();
    if (!trimmed || sending) return;
    const nextUser: AIChatMessage = { role: 'user', content: trimmed, ts: Date.now() };
    const nextHistory = [...messages, nextUser];
    setMessages(nextHistory);
    setInput('');
    setSending(true);

    try {
      const res = await fetch('/api/ai/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          includeLiveContext: true,
          messages: nextHistory.slice(-14).map((m) => ({ role: m.role, content: m.content })),
        }),
      });
      const data = (await res.json()) as {
        reply?: string;
        toolCalls?: { tool: string; summary: string; isError: boolean }[];
        error?: string;
      };
      if (!res.ok || data.error) {
        const msg = data.error || `HTTP ${res.status}`;
        setMessages((m) => [
          ...m,
          { role: 'assistant', content: `⚠️ ${msg}`, ts: Date.now() },
        ]);
        if (msg.toLowerCase().includes('api key')) {
          setSettingsOpen(true);
        }
        return;
      }
      const reply = data.reply || 'Done.';
      setMessages((m) => [
        ...m,
        {
          role: 'assistant',
          content: reply,
          toolCalls: data.toolCalls ?? [],
          ts: Date.now(),
        },
      ]);
      speakText(reply);
    } catch (err) {
      setMessages((m) => [
        ...m,
        {
          role: 'assistant',
          content: `⚠️ Failed to reach WT-TAC AI endpoint: ${err instanceof Error ? err.message : 'network error'}`,
          ts: Date.now(),
        },
      ]);
    } finally {
      setSending(false);
    }
  };

  const handleSaveConfig = async () => {
    setSavingCfg(true);
    try {
      const res = await fetch('/api/ai/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          provider: formProvider,
          baseUrl: formBaseUrl.trim(),
          model: formModel.trim(),
          ...(formKey.trim() ? { apiKey: formKey.trim() } : {}),
        }),
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const updated = (await res.json()) as AIConfigPublic;
      setCfg(updated);
      setFormKey('');
      setSettingsOpen(false);
      addToast({
        title: 'AI Co-Pilot Saved',
        message: `${updated.provider} · ${updated.model}`,
        level: 'success',
      });
    } catch (err) {
      addToast({
        title: 'Save failed',
        message: err instanceof Error ? err.message : 'error',
        level: 'error',
      });
    } finally {
      setSavingCfg(false);
    }
  };

  return (
    <>
      <div
        onClick={() => setOpen(false)}
        className="fixed inset-0 bg-black/45 z-30 backdrop-blur-[1px]"
      />
      <aside
        className="phone-safe-panel fixed inset-y-0 right-0 z-40 w-[min(440px,100vw)] border-l shadow-2xl flex flex-col"
        style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
      >
        {/* Header */}
        <div
          className="px-3.5 py-2.5 border-b flex items-center justify-between gap-2 shrink-0"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          <div className="flex items-center gap-2 min-w-0">
            <div
              className="w-8 h-8 rounded-lg border flex items-center justify-center shrink-0"
              style={{ backgroundColor: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
            >
              <CopilotIcon className="w-4 h-4" />
            </div>
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <h2 className="text-xs font-extrabold tracking-wide uppercase">Live Co-Pilot</h2>
                <span
                  className="px-1.5 py-0.5 rounded text-[9px] font-mono-tac font-bold border"
                  style={{
                    backgroundColor: live.inMatch ? 'rgba(57,255,136,0.16)' : 'rgba(100,116,139,0.2)',
                    borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
                    color: live.inMatch ? 'var(--accent-2)' : 'var(--muted)',
                  }}
                >
                  {live.inMatch ? 'LIVE' : live.connected ? 'HANGAR' : 'OFFLINE'}
                </span>
                <InfoTip
                  title="Live AI Co-Pilot"
                  content="Runs on your PC with full access to live 8111 telemetry, SAM liveness, 16-bit terrain LOS, replays & map drawing. Configure OpenRouter, OpenAI, Anthropic, or local Ollama in Settings."
                  side="bottom"
                />
              </div>
              <div className="text-[10px] truncate" style={{ color: 'var(--muted)' }}>
                {cfg?.hasApiKey || cfg?.provider === 'ollama'
                  ? `${cfg.provider} · ${cfg.model}`
                  : 'Zero-key Sitrep ready'}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-1 shrink-0">
            <button
              onClick={() => setVoiceOn((v) => !v)}
              title="Toggle voice readout for AI replies"
              className="p-2 rounded-lg border cursor-pointer"
              style={{
                backgroundColor: voiceOn ? 'var(--accent-soft)' : 'var(--panel)',
                borderColor: voiceOn ? 'var(--accent)' : 'var(--border)',
                color: voiceOn ? 'var(--accent)' : 'var(--muted)',
              }}
            >
              {voiceOn ? <Volume2 className="w-3.5 h-3.5" /> : <VolumeX className="w-3.5 h-3.5" />}
            </button>
            <button
              onClick={() => setSettingsOpen((s) => !s)}
              title="Configure AI provider & API key (saved on PC)"
              className="p-2 rounded-lg border cursor-pointer"
              style={{
                backgroundColor: settingsOpen ? 'var(--accent-soft)' : 'var(--panel)',
                borderColor: settingsOpen ? 'var(--accent)' : 'var(--border)',
                color: settingsOpen ? 'var(--accent)' : 'var(--muted)',
              }}
            >
              <Settings className="w-3.5 h-3.5" />
            </button>
            <button
              onClick={() => setOpen(false)}
              title="Close AI Co-Pilot"
              className="p-2 rounded-lg border cursor-pointer"
              style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        {/* Settings Panel */}
        {settingsOpen && (
          <div
            className="p-3 border-b space-y-2 text-xs shrink-0"
            style={{ backgroundColor: 'var(--surface-2)', borderColor: 'var(--border-strong)' }}
          >
            <div className="flex items-center gap-1.5 font-bold text-[11px] uppercase tracking-wider" style={{ color: 'var(--accent)' }}>
              <span>LLM Provider</span>
              <InfoTip
                title="PC-Side Storage"
                content="Your API key is stored only on your PC and shared securely with mobile devices on your LAN."
                side="bottom"
              />
            </div>
            <div className="grid grid-cols-2 gap-1.5">
              {PROVIDERS.map((p) => (
                <button
                  key={p.id}
                  onClick={() => {
                    setFormProvider(p.id);
                    setFormBaseUrl(p.baseUrl);
                    setFormModel(p.model);
                  }}
                  className="px-2 py-1.5 rounded border text-[11px] font-semibold cursor-pointer"
                  style={{
                    backgroundColor: formProvider === p.id ? 'var(--accent-soft)' : 'var(--surface)',
                    borderColor: formProvider === p.id ? 'var(--accent)' : 'var(--border)',
                    color: formProvider === p.id ? 'var(--accent)' : 'var(--text)',
                  }}
                >
                  {p.label}
                </button>
              ))}
            </div>
            <div className="space-y-1.5">
              <input
                value={formBaseUrl}
                onChange={(e) => setFormBaseUrl(e.target.value)}
                placeholder="Base URL"
                className="w-full px-2.5 py-1.5 rounded border text-[11px] font-mono-tac outline-none"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
              <input
                value={formModel}
                onChange={(e) => setFormModel(e.target.value)}
                placeholder="Model"
                className="w-full px-2.5 py-1.5 rounded border text-[11px] font-mono-tac outline-none"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
              {formProvider !== 'ollama' && (
                <input
                  type="password"
                  value={formKey}
                  onChange={(e) => setFormKey(e.target.value)}
                  placeholder={cfg?.hasApiKey ? `Saved (${cfg.apiKeyPreview}) — leave blank` : 'API Key'}
                  className="w-full px-2.5 py-1.5 rounded border text-[11px] font-mono-tac outline-none"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              )}
            </div>
            <div className="flex items-center justify-between gap-2 pt-1">
              <button
                onClick={() => {
                  setOpen(false);
                  openMcpModal('mcp');
                }}
                className="flex items-center gap-1 text-[10px] font-semibold cursor-pointer hover:underline"
                style={{ color: 'var(--accent)' }}
              >
                <McpLinkIcon className="w-3 h-3" />
                Connect External Agent (MCP)
              </button>
              <button
                onClick={() => void handleSaveConfig()}
                disabled={savingCfg}
                className="px-3 py-1.5 rounded-md text-[11px] font-bold cursor-pointer disabled:opacity-50"
                style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
              >
                {savingCfg ? 'Saving...' : 'Save'}
              </button>
            </div>
          </div>
        )}

        {/* Messages */}
        <div ref={scrollRef} className="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
          {messages.length === 0 && (
            <div className="space-y-3 py-2">
              <div className="flex flex-wrap items-center gap-2">
                <button
                  onClick={() => void handleInstantSitrep()}
                  disabled={sending}
                  className="flex items-center gap-1.5 px-3 py-2 rounded-lg text-[11px] font-bold cursor-pointer border"
                  style={{
                    backgroundColor: 'rgba(57, 255, 136, 0.14)',
                    borderColor: 'var(--accent-2)',
                    color: 'var(--accent-2)',
                  }}
                >
                  <Radio className="w-3.5 h-3.5" />
                  <span>Instant Sitrep</span>
                </button>
                <button
                  onClick={() => {
                    setOpen(false);
                    openMcpModal('mcp');
                  }}
                  className="flex items-center gap-1.5 px-3 py-2 rounded-lg text-[11px] font-semibold cursor-pointer border"
                  style={{
                    backgroundColor: 'var(--surface)',
                    borderColor: 'var(--border-strong)',
                    color: 'var(--accent)',
                  }}
                >
                  <McpLinkIcon className="w-3.5 h-3.5" />
                  <span>MCP Server</span>
                </button>
                <InfoTip
                  title="Zero-Key Sitrep"
                  content="Instant Sitrep reads live 8111 telemetry, alive SAMs, nearest bandit & SPI directly from your PC without requiring an LLM API key."
                />
              </div>

              {!cfg?.hasApiKey && cfg?.provider !== 'ollama' && (
                <div
                  className="px-3 py-2 rounded-lg border flex items-center justify-between gap-2 text-[11px]"
                  style={{
                    backgroundColor: 'var(--surface)',
                    borderColor: 'var(--border-strong)',
                    color: 'var(--muted)',
                  }}
                >
                  <span className="truncate">Add an API key or Ollama in Settings for interactive chat</span>
                  <button
                    onClick={() => setSettingsOpen(true)}
                    className="px-2 py-1 rounded border text-[10px] font-bold shrink-0 cursor-pointer hover:brightness-110"
                    style={{
                      backgroundColor: 'var(--accent-soft)',
                      borderColor: 'var(--accent)',
                      color: 'var(--accent)',
                    }}
                  >
                    Configure
                  </button>
                </div>
              )}

              <div className="space-y-1.5">
                <div className="text-[10px] font-bold uppercase tracking-wider px-0.5 flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <TacIntelIcon className="w-3 h-3" style={{ color: 'var(--accent)' }} />
                  <span>Quick Prompts</span>
                </div>
                <div className="grid grid-cols-1 gap-1.5">
                  {QUICK_PROMPTS.map((qp) => (
                    <button
                      key={qp.label}
                      onClick={() => void sendMessage(qp.prompt)}
                      className="w-full text-left px-3 py-2 rounded-lg border text-[11.5px] font-medium cursor-pointer hover:brightness-110 transition"
                      style={{
                        backgroundColor: 'var(--surface)',
                        borderColor: 'var(--border)',
                        color: 'var(--text)',
                      }}
                    >
                      {qp.label}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          )}

          {messages.map((m, idx) => (
            <div
              key={idx}
              className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'}`}
            >
              <div
                className="max-w-[90%] px-3 py-2 rounded-xl border text-xs leading-relaxed whitespace-pre-wrap"
                style={{
                  backgroundColor: m.role === 'user' ? 'var(--accent-soft)' : 'var(--surface)',
                  borderColor: m.role === 'user' ? 'var(--accent)' : 'var(--border)',
                  color: 'var(--text)',
                }}
              >
                {m.content}
              </div>
              {m.toolCalls && m.toolCalls.length > 0 && (
                <div className="flex flex-wrap gap-1 mt-1 max-w-[90%]">
                  {m.toolCalls.map((tc, tIdx) => (
                    <span
                      key={tIdx}
                      title={tc.summary}
                      className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[9px] font-mono-tac"
                      style={{
                        backgroundColor: 'var(--surface-2)',
                        borderColor: tc.isError ? 'var(--danger)' : 'var(--border-strong)',
                        color: tc.isError ? 'var(--danger)' : 'var(--accent)',
                      }}
                    >
                      <Cpu className="w-2.5 h-2.5" />
                      {tc.tool}
                    </span>
                  ))}
                </div>
              )}
            </div>
          ))}

          {sending && (
            <div className="flex items-center gap-2 text-[11px] px-2" style={{ color: 'var(--muted)' }}>
              <Cpu className="w-3.5 h-3.5 animate-pulse" style={{ color: 'var(--accent)' }} />
              <span>Querying live WT-TAC telemetry &amp; MCP tools...</span>
            </div>
          )}
        </div>

        {/* Footer Input */}
        <div
          className="p-2.5 border-t space-y-2 shrink-0"
          style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}
        >
          {messages.length > 0 && (
            <div className="flex items-center gap-1.5 overflow-x-auto no-scrollbar pb-0.5">
              <button
                onClick={() => void handleInstantSitrep()}
                disabled={sending}
                className="px-2 py-1 rounded border text-[10px] font-bold shrink-0 cursor-pointer"
                style={{
                  backgroundColor: 'rgba(57,255,136,0.12)',
                  borderColor: 'var(--accent-2)',
                  color: 'var(--accent-2)',
                }}
              >
                Sitrep
              </button>
              {QUICK_PROMPTS.slice(0, 3).map((qp) => (
                <button
                  key={qp.label}
                  onClick={() => void sendMessage(qp.prompt)}
                  disabled={sending}
                  className="px-2 py-1 rounded border text-[10px] shrink-0 cursor-pointer whitespace-nowrap"
                  style={{
                    backgroundColor: 'var(--panel)',
                    borderColor: 'var(--border)',
                    color: 'var(--muted)',
                  }}
                >
                  {qp.label}
                </button>
              ))}
            </div>
          )}

          <form
            onSubmit={(e) => {
              e.preventDefault();
              void sendMessage(input);
            }}
            className="flex items-center gap-2"
          >
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Ask about SAMs, bandits, routes…"
              className="flex-1 px-3 py-2.5 rounded-lg border text-xs outline-none"
              style={{
                backgroundColor: 'var(--panel)',
                borderColor: 'var(--border-strong)',
                color: 'var(--text)',
              }}
            />
            <button
              type="submit"
              disabled={!input.trim() || sending}
              className="p-2.5 rounded-lg cursor-pointer disabled:opacity-40 shrink-0"
              style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
            >
              <Send className="w-4 h-4" />
            </button>
          </form>
        </div>
      </aside>
    </>
  );
};
