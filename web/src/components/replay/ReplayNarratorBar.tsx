import { translate } from '../../i18n';
import { isPhone } from '../../utils/phone';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Radio,
  Settings2,
  Volume2,
  VolumeX,
  X,
} from 'lucide-react';
import type { NarratorCue } from '../../utils/replayAnalytics';
import {
  getBrowserVoices,
  loadTTSConfig,
  replayTTS,
  saveTTSConfig,
  type TTSConfig,
  type TTSProvider,
} from '../../utils/ttsEngine';
import { formatClock } from '../../utils/tactical';
import { InfoTip } from '../ui/InfoTip';

interface ReplayNarratorBarProps {
  cues: NarratorCue[];
  currentTimeSec: number;
  playing: boolean;
  speed: number;
  onJumpToCue: (cue: NarratorCue) => void;
}

export const ReplayNarratorBar: React.FC<ReplayNarratorBarProps> = ({
  cues,
  currentTimeSec,
  playing,
  speed,
  onJumpToCue,
}) => {
  const [cfg, setCfg] = useState<TTSConfig>(() => loadTTSConfig());
  const [minimized, setMinimized] = useState(isPhone);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [speaking, setSpeaking] = useState(false);
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>(() => getBrowserVoices());
  const [testStatus, setTestStatus] = useState<string>('');
  const lastSpokenIdRef = useRef<string | null>(null);

  useEffect(() => {
    const unsub = replayTTS.onSpeakingChange(setSpeaking);
    const refreshVoices = () => setVoices(getBrowserVoices());
    if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
      window.speechSynthesis.addEventListener?.('voiceschanged', refreshVoices);
    }
    return () => {
      unsub();
      replayTTS.stop();
      if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
        window.speechSynthesis.removeEventListener?.('voiceschanged', refreshVoices);
      }
    };
  }, []);

  const updateCfg = (patch: Partial<TTSConfig>) => {
    setCfg((prev) => {
      const next = { ...prev, ...patch };
      saveTTSConfig(next);
      if (patch.enabled === false) {
        replayTTS.stop();
      }
      return next;
    });
  };

  // Find active cue at currentTimeSec (prefer cue whose [tSec, endSec] spans currentTimeSec, else latest passed cue)
  const { activeIndex, activeCue } = useMemo(() => {
    if (cues.length === 0) return { activeIndex: -1, activeCue: null as NarratorCue | null };
    let bestIdx = 0;
    for (let i = 0; i < cues.length; i++) {
      if (cues[i].tSec <= currentTimeSec + 0.5) {
        bestIdx = i;
      } else {
        break;
      }
    }
    return { activeIndex: bestIdx, activeCue: cues[bestIdx] ?? null };
  }, [cues, currentTimeSec]);

  // Trigger TTS only when actively playing at reasonable playback speed (<= 30x) and entering a new cue
  useEffect(() => {
    if (!playing) {
      return;
    }
    if (!cfg.enabled || !activeCue) return;
    if (speed > 30 && activeCue.priority < 90) return;
    if (lastSpokenIdRef.current === activeCue.id) return;
    if (Math.abs(currentTimeSec - activeCue.tSec) > 12) return;

    lastSpokenIdRef.current = activeCue.id;
    void replayTTS.speak(activeCue.spokenText, cfg);
  }, [activeCue, playing, cfg, speed, currentTimeSec]);

  // Stop voice cleanly on pause
  useEffect(() => {
    if (!playing) {
      replayTTS.stop();
    }
  }, [playing]);

  const handleStep = (delta: number) => {
    if (cues.length === 0) return;
    const nextIdx = Math.max(0, Math.min(cues.length - 1, activeIndex + delta));
    const cue = cues[nextIdx];
    if (!cue) return;
    lastSpokenIdRef.current = cue.id;
    onJumpToCue(cue);
    if (cfg.enabled) {
      void replayTTS.speak(cue.spokenText, cfg);
    }
  };

  const handleTestVoice = async () => {
    setTestStatus(translate('Testing voice...'));
    const res = await replayTTS.speak(
      translate('AWACS Skyeye online. Tactical debrief voice link verified.'),
      cfg,
    );
    setTestStatus(res.ok ? translate('Voice verified ✓') : translate('Error: {error}', { error: res.error || translate('failed') }));
  };

  if (cues.length === 0) return null;

  if (minimized) {
    return (
      <button
        onClick={() => setMinimized(false)}
        className="absolute top-[58px] left-2.5 z-20 px-2.5 py-1 phone:min-h-10 rounded-lg border backdrop-blur-md text-[10px] font-mono-tac font-bold flex items-center gap-1.5 cursor-pointer shadow-lg"
        style={{ backgroundColor: 'rgba(6, 14, 26, 0.9)', borderColor: 'rgba(56,189,248,0.45)', color: '#7dd3fc' }}
      >
        <Radio className="w-3.5 h-3.5 text-emerald-400" />
        <span>{translate('AWACS Narrator (')}{activeIndex + 1}/{cues.length})</span>
      </button>
    );
  }

  return (
    <div className="phone-narrator absolute bottom-[82px] left-1/2 -translate-x-1/2 z-20 w-[min(620px,calc(100%-24px))] pointer-events-auto">
      {/* Ace Combat AWACS Radio Subtitle Frame */}
      <div
        className="rounded-xl border backdrop-blur-md shadow-2xl px-3 py-2 space-y-1 transition-all"
        style={{
          backgroundColor: 'rgba(5, 12, 24, 0.92)',
          borderColor: activeCue ? `${activeCue.color}80` : 'var(--border-strong)',
          boxShadow: activeCue ? `0 8px 30px rgba(0,0,0,0.55), inset 3px 0 0 ${activeCue.color}` : undefined,
        }}
      >
        <div className="flex items-center justify-between gap-2 text-[10px] font-mono-tac">
          <div className="flex items-center gap-2 min-w-0">
            <span className="flex items-center gap-1 font-extrabold tracking-wider uppercase" style={{ color: activeCue?.color || '#38bdf8' }}>
              <Radio className={`w-3.5 h-3.5 ${speaking ? 'animate-pulse text-emerald-400' : ''}`} />
              &lt;&lt; {activeCue?.speaker === 'AI ANALYST' ? translate('AI ANALYST') : 'AWACS SKYEYE'} &gt;&gt;
            </span>
            {activeCue && (
              <span
                className="px-1.5 py-0.2 rounded text-[9px] font-bold uppercase"
                style={{ backgroundColor: `${activeCue.color}24`, color: activeCue.color }}
              >
                {activeCue.tag === 'MVP' ? 'MVP' : translate(activeCue.tag)}
              </span>
            )}
            {speaking && (
              <span className="flex items-end gap-0.5 h-3" title={translate('TTS Speaking')}>
                <span className="w-0.5 h-1.5 bg-emerald-400 animate-bounce" />
                <span className="w-0.5 h-3 bg-emerald-400 animate-pulse" />
                <span className="w-0.5 h-2 bg-emerald-400 animate-bounce" />
              </span>
            )}
          </div>

          <div className="flex items-center gap-1 shrink-0">
            <span className="text-slate-400 text-[9px] mr-1">
              {activeCue ? formatClock(activeCue.tSec) : '--:--'} · {activeIndex + 1}/{cues.length}
            </span>
            <button
              onClick={() => handleStep(-1)}
              disabled={activeIndex <= 0}
              className="p-0.5 rounded hover:bg-white/10 disabled:opacity-30 cursor-pointer text-slate-300"
              title={translate('Previous Narration Cue')}
            >
              <ChevronLeft className="w-3.5 h-3.5" />
            </button>
            <button
              onClick={() => handleStep(1)}
              disabled={activeIndex >= cues.length - 1}
              className="p-0.5 rounded hover:bg-white/10 disabled:opacity-30 cursor-pointer text-slate-300"
              title={translate('Next Narration Cue')}
            >
              <ChevronRight className="w-3.5 h-3.5" />
            </button>
            <button
              onClick={() => {
                const nextEn = !cfg.enabled;
                updateCfg({ enabled: nextEn });
                if (nextEn && activeCue) {
                  lastSpokenIdRef.current = activeCue.id;
                  void replayTTS.speak(activeCue.spokenText, { ...cfg, enabled: true });
                }
              }}
              className="px-1.5 py-0.5 rounded border flex items-center gap-1 cursor-pointer font-bold text-[9px]"
              style={{
                backgroundColor: cfg.enabled ? 'rgba(52,211,153,0.18)' : 'rgba(15,23,42,0.8)',
                borderColor: cfg.enabled ? '#34d399' : 'var(--border)',
                color: cfg.enabled ? '#6ee7b7' : '#94a3b8',
              }}
              title={translate('Toggle Live TTS Voice Narration')}
            >
              {cfg.enabled ? <Volume2 className="w-3 h-3" /> : <VolumeX className="w-3 h-3" />}
              <span>{cfg.enabled ? translate('TTS ON') : translate('TTS')}</span>
            </button>
            <button
              onClick={() => setSettingsOpen((o) => !o)}
              className="p-1 rounded border cursor-pointer"
              style={{
                backgroundColor: settingsOpen ? 'var(--accent-soft)' : 'transparent',
                borderColor: settingsOpen ? 'var(--accent)' : 'var(--border)',
                color: settingsOpen ? 'var(--accent)' : '#94a3b8',
              }}
              title={translate('Plug-in TTS Settings (Browser / OpenAI / ElevenLabs / Local Kokoro-Piper)')}
            >
              <Settings2 className="w-3 h-3" />
            </button>
            <button
              onClick={() => setMinimized(true)}
              className="p-0.5 rounded hover:bg-white/10 cursor-pointer text-slate-400"
              title={translate('Minimize AWACS Radio Bar')}
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        {activeCue && (
          <button
            onClick={() => onJumpToCue(activeCue)}
            className="w-full text-left cursor-pointer group"
            title={translate('Click to jump camera to this event')}
          >
            <div className="text-xs font-extrabold text-slate-100 group-hover:text-cyan-300 transition">
              {activeCue.headline}
            </div>
            <div className="text-[11px] text-slate-300 leading-snug line-clamp-2">
              {activeCue.text}
            </div>
          </button>
        )}
      </div>

      {/* Pluggable TTS Provider Configuration Popover */}
      {settingsOpen && (
        <div
          className="absolute bottom-full right-0 mb-2 w-80 p-3 rounded-xl border shadow-2xl backdrop-blur-md space-y-2.5 text-[11px]"
          style={{ backgroundColor: 'rgba(6, 14, 26, 0.97)', borderColor: 'var(--border-strong)', color: '#e2e8f0' }}
        >
          <div className="flex items-center justify-between font-bold text-xs text-cyan-300">
            <span className="flex items-center gap-1.5">
              <span>{translate('Narrator TTS Plug-In Engine')}</span>
              <InfoTip
                title={translate('Narrator TTS Plug-In Engine')}
                content="Browser uses built-in system voices (zero setup). OpenAI mode also works with local Kokoro-FastAPI, Piper, or AllTalk endpoints (API key optional locally)."
              />
            </span>
            <button onClick={() => setSettingsOpen(false)} className="cursor-pointer text-slate-400 hover:text-white">
              <X className="w-3.5 h-3.5" />
            </button>
          </div>

          <div className="grid grid-cols-4 gap-1 text-[9px] font-mono-tac">
            {([
              { id: 'browser', l: translate('Browser') },
              { id: 'openai', l: 'OpenAI' },
              { id: 'elevenlabs', l: '11Labs' },
              { id: 'webhook', l: translate('Custom') },
            ] as { id: TTSProvider; l: string }[]).map((p) => (
              <button
                key={p.id}
                onClick={() => updateCfg({ provider: p.id })}
                className="py-1 rounded border font-bold cursor-pointer"
                style={{
                  backgroundColor: cfg.provider === p.id ? 'var(--accent-soft)' : 'rgba(15,23,42,0.8)',
                  borderColor: cfg.provider === p.id ? 'var(--accent)' : 'var(--border)',
                  color: cfg.provider === p.id ? 'var(--accent)' : '#94a3b8',
                }}
              >
                {p.l}
              </button>
            ))}
          </div>

          {cfg.provider === 'browser' ? (
            <div className="space-y-1.5">
              <label className="block text-[10px] text-slate-400">{translate('System Voice (Zero-Config Built-In)')}</label>
              <select
                value={cfg.browserVoiceURI}
                onChange={(e) => updateCfg({ browserVoiceURI: e.target.value })}
                className="w-full px-2 py-1 rounded border text-[10px] bg-slate-900 border-slate-700 text-slate-100"
              >
                <option value="">{translate('Auto (Best English Voice)')}</option>
                {voices.map((v) => (
                  <option key={v.voiceURI} value={v.voiceURI}>
                    {v.name} ({v.lang})
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <div className="space-y-1.5 text-[10px]">
              <div>
                <label className="text-slate-400 block">
                  {cfg.provider === 'openai'
                    ? translate('Endpoint (OpenAI / Kokoro-FastAPI / Piper / AllTalk)')
                    : cfg.provider === 'elevenlabs'
                      ? translate('Endpoint (blank = api.elevenlabs.io)')
                      : translate('Custom POST Webhook URL (returns audio)')}
                </label>
                <input
                  type="text"
                  value={cfg.endpoint}
                  onChange={(e) => updateCfg({ endpoint: e.target.value })}
                  placeholder={
                    cfg.provider === 'openai'
                      ? 'https://api.openai.com/v1/audio/speech'
                      : cfg.provider === 'elevenlabs'
                        ? 'https://api.elevenlabs.io/v1/text-to-speech/{voice}'
                        : 'http://127.0.0.1:8880/v1/audio/speech'
                  }
                  className="w-full px-2 py-1 rounded border bg-slate-900 border-slate-700 text-slate-100 font-mono-tac text-[10px]"
                />
              </div>
              <div className="grid grid-cols-2 gap-1.5">
                <div>
                  <label className="text-slate-400 block">{translate('Model')}</label>
                  <input
                    type="text"
                    value={cfg.model}
                    onChange={(e) => updateCfg({ model: e.target.value })}
                    placeholder={cfg.provider === 'elevenlabs' ? 'eleven_turbo_v2_5' : 'gpt-4o-mini-tts'}
                    className="w-full px-2 py-1 rounded border bg-slate-900 border-slate-700 text-slate-100 font-mono-tac text-[10px]"
                  />
                </div>
                <div>
                  <label className="text-slate-400 block">{translate('Voice / ID')}</label>
                  <input
                    type="text"
                    value={cfg.voice}
                    onChange={(e) => updateCfg({ voice: e.target.value })}
                    placeholder={cfg.provider === 'elevenlabs' ? '21m00Tcm4TlvDq8ikWAM' : 'onyx'}
                    className="w-full px-2 py-1 rounded border bg-slate-900 border-slate-700 text-slate-100 font-mono-tac text-[10px]"
                  />
                </div>
              </div>
              <div>
                <label className="text-slate-400 block">{translate('API Key (optional for local Kokoro/Piper)')}</label>
                <input
                  type="password"
                  value={cfg.apiKey}
                  onChange={(e) => updateCfg({ apiKey: e.target.value })}
                  placeholder={translate('sk-... or xi-api-key')}
                  className="w-full px-2 py-1 rounded border bg-slate-900 border-slate-700 text-slate-100 font-mono-tac text-[10px]"
                />
              </div>
            </div>
          )}

          <div className="grid grid-cols-2 gap-2 text-[10px]">
            <div>
              <div className="flex justify-between text-slate-400">
                <span>{translate('Speed')}</span>
                <span className="font-mono-tac">{cfg.rate.toFixed(2)}×</span>
              </div>
              <input
                type="range"
                min={0.75}
                max={1.5}
                step={0.05}
                value={cfg.rate}
                onChange={(e) => updateCfg({ rate: Number(e.target.value) })}
                className="w-full accent-cyan-400"
              />
            </div>
            <div>
              <div className="flex justify-between text-slate-400">
                <span>{translate('Volume')}</span>
                <span className="font-mono-tac">{Math.round(cfg.volume * 100)}%</span>
              </div>
              <input
                type="range"
                min={0.1}
                max={1}
                step={0.05}
                value={cfg.volume}
                onChange={(e) => updateCfg({ volume: Number(e.target.value) })}
                className="w-full accent-cyan-400"
              />
            </div>
          </div>

          <div className="flex items-center justify-between gap-2 pt-1 border-t border-slate-800">
            <span className="text-[10px] font-mono-tac text-emerald-300 truncate">{testStatus}</span>
            <button
              onClick={() => void handleTestVoice()}
              className="px-2.5 py-1 rounded bg-cyan-500/20 border border-cyan-400/50 text-cyan-200 font-bold text-[10px] cursor-pointer hover:brightness-115 shrink-0"
            >
              {translate('Test Voice')}
            </button>
          </div>
        </div>
      )}
    </div>
  );
};
