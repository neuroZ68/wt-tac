import { translate, useLanguage } from '../i18n';
export type TTSProvider = 'browser' | 'openai' | 'elevenlabs' | 'webhook';

export interface TTSConfig {
  enabled: boolean;
  provider: TTSProvider;
  rate: number;
  volume: number;
  browserVoiceURI: string;
  endpoint: string;
  apiKey: string;
  model: string;
  voice: string;
}

const STORAGE_KEY = 'wt_tac_tts_v1';

export const DEFAULT_TTS_CONFIG: TTSConfig = {
  enabled: false,
  provider: 'browser',
  rate: 1.08,
  volume: 0.9,
  browserVoiceURI: '',
  endpoint: '',
  apiKey: '',
  model: 'gpt-4o-mini-tts',
  voice: 'onyx',
};

export function loadTTSConfig(): TTSConfig {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return { ...DEFAULT_TTS_CONFIG };
    const parsed = JSON.parse(raw) as Partial<TTSConfig>;
    return { ...DEFAULT_TTS_CONFIG, ...parsed };
  } catch {
    return { ...DEFAULT_TTS_CONFIG };
  }
}

export function saveTTSConfig(cfg: TTSConfig): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(cfg));
  } catch {
    // Ignore storage quota errors
  }
}

export function getBrowserVoices(): SpeechSynthesisVoice[] {
  if (typeof window === 'undefined' || !('speechSynthesis' in window)) return [];
  return window.speechSynthesis.getVoices();
}

class ReplayTTSEngine {
  private audioEl: HTMLAudioElement | null = null;
  private abortCtrl: AbortController | null = null;
  private activeObjectUrl: string | null = null;
  private speakingListeners = new Set<(speaking: boolean) => void>();

  private notifySpeaking(speaking: boolean) {
    this.speakingListeners.forEach((fn) => fn(speaking));
  }

  onSpeakingChange(fn: (speaking: boolean) => void): () => void {
    this.speakingListeners.add(fn);
    return () => {
      this.speakingListeners.delete(fn);
    };
  }

  stop(): void {
    if (this.abortCtrl) {
      this.abortCtrl.abort();
      this.abortCtrl = null;
    }
    if (this.audioEl) {
      this.audioEl.pause();
      this.audioEl.src = '';
      this.audioEl = null;
    }
    if (this.activeObjectUrl) {
      URL.revokeObjectURL(this.activeObjectUrl);
      this.activeObjectUrl = null;
    }
    if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
      try {
        window.speechSynthesis.cancel();
      } catch {
        // Ignore
      }
    }
    this.notifySpeaking(false);
  }

  async speak(text: string, cfg: TTSConfig): Promise<{ ok: boolean; error?: string }> {
    const clean = text.trim();
    if (!clean) return { ok: true };
    this.stop();

    if (cfg.provider === 'browser') {
      return this.speakBrowser(clean, cfg);
    }
    return this.speakExternal(clean, cfg);
  }

  private speakBrowser(text: string, cfg: TTSConfig): Promise<{ ok: boolean; error?: string }> {
    if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
      return Promise.resolve({ ok: false, error: translate('Browser SpeechSynthesis is unavailable.') });
    }
    return new Promise((resolve) => {
      try {
        const utt = new SpeechSynthesisUtterance(text);
        utt.rate = Math.max(0.6, Math.min(1.8, cfg.rate || 1.08));
        utt.volume = Math.max(0, Math.min(1, cfg.volume ?? 0.9));
        const voices = window.speechSynthesis.getVoices();
        if (cfg.browserVoiceURI) {
          const match = voices.find((v) => v.voiceURI === cfg.browserVoiceURI);
          if (match) utt.voice = match;
        } else {
          const language = useLanguage.getState();
          utt.lang = language;
          const matching = voices.filter((v) => v.lang.toLowerCase().split(/[-_]/)[0] === language.split('-')[0]);
          const preferred = matching.find((v) => /natural|david|mark|aria|guy|google/i.test(v.name)) ?? matching[0];
          if (preferred) utt.voice = preferred;
        }
        utt.onstart = () => this.notifySpeaking(true);
        utt.onend = () => {
          this.notifySpeaking(false);
          resolve({ ok: true });
        };
        utt.onerror = (ev) => {
          this.notifySpeaking(false);
          if (ev.error === 'interrupted' || ev.error === 'canceled') {
            resolve({ ok: true });
          } else {
            resolve({ ok: false, error: translate('Browser TTS error: {error}', { error: ev.error }) });
          }
        };
        window.speechSynthesis.speak(utt);
      } catch (err) {
        this.notifySpeaking(false);
        resolve({ ok: false, error: String(err) });
      }
    });
  }

  private async speakExternal(text: string, cfg: TTSConfig): Promise<{ ok: boolean; error?: string }> {
    const ctrl = new AbortController();
    this.abortCtrl = ctrl;
    this.notifySpeaking(true);
    try {
      const res = await fetch('/api/tts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        signal: ctrl.signal,
        body: JSON.stringify({
          provider: cfg.provider,
          endpoint: cfg.endpoint,
          apiKey: cfg.apiKey,
          voice: cfg.voice,
          model: cfg.model,
          speed: cfg.rate,
          text,
        }),
      });
      if (!res.ok) {
        const msg = (await res.text()).trim();
        this.notifySpeaking(false);
        return { ok: false, error: msg || `HTTP ${res.status}` };
      }
      const blob = await res.blob();
      if (ctrl.signal.aborted) {
        this.notifySpeaking(false);
        return { ok: true };
      }
      const url = URL.createObjectURL(blob);
      this.activeObjectUrl = url;
      const audio = new Audio(url);
      audio.volume = Math.max(0, Math.min(1, cfg.volume ?? 0.9));
      this.audioEl = audio;
      await new Promise<void>((resolve, reject) => {
        audio.onended = () => resolve();
        audio.onerror = () => reject(new Error(translate('Audio playback failed')));
        audio.play().catch(reject);
      });
      this.notifySpeaking(false);
      return { ok: true };
    } catch (err) {
      this.notifySpeaking(false);
      if (ctrl.signal.aborted) return { ok: true };
      return { ok: false, error: err instanceof Error ? err.message : String(err) };
    }
  }
}

export const replayTTS = new ReplayTTSEngine();
