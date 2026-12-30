import { create } from 'zustand';
import zhCN from './zh-CN.json';
import ru from './ru.json';
import es from './es.json';
import fr from './fr.json';

export const languages = {
  en: 'English',
  'zh-CN': '简体中文',
  ru: 'Русский',
  es: 'Español',
  fr: 'Français',
};

export type Language = keyof typeof languages;
export type Message = keyof typeof zhCN;
const catalogs: Record<Language, Partial<Record<Message, string>>> = {
  en: {}, 'zh-CN': zhCN, ru, es, fr,
};
const storageKey = 'wt_tac_language';

export function resolveLanguage(preferences: readonly string[]): Language {
  for (const tag of preferences) {
    const base = tag.toLowerCase().split(/[-_]/)[0];
    if (base === 'zh') return 'zh-CN';
    if (base === 'en' || base === 'ru' || base === 'es' || base === 'fr') return base;
  }
  return 'en';
}

function initialLanguage(): Language {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved && Object.hasOwn(languages, saved)) return saved as Language;
  } catch {
    // Storage may be disabled. The in-memory preference still works.
  }
  if (typeof navigator === 'undefined') return 'en';
  return resolveLanguage(navigator.languages?.length ? navigator.languages : [navigator.language]);
}

// Language is local to this browser, independent of the shared MCP UI state.
export const useLanguage = create<Language>(() => initialLanguage());

export function setLanguage(language: Language) {
  useLanguage.setState(language);
  try {
    localStorage.setItem(storageKey, language);
  } catch {
    // Keep the selection for this session.
  }
}

// English source messages double as keys. Interpolate only after lookup so
// dynamic values (callsigns, telemetry and filenames) remain verbatim.
export function translate(key: Message, values?: Record<string, string | number>): string {
  const message = catalogs[useLanguage.getState()][key] ?? key;
  return values
    ? message.replace(/\{(\w+)\}/g, (token, name) => String(values[name] ?? token))
    : message;
}

export function outcomeLabel(outcome: string) {
  return outcome === 'Victory' ? translate('Victory') : outcome === 'Defeat' ? translate('Defeat') : outcome;
}

export function categoryLabel(category: string) {
  switch (category) {
    case 'AI Ship':
    case 'Player Air':
    case 'Crash':
    case 'Assembly Area':
    case 'Ammo Depot':
    case 'Fuel Depot':
    case 'Strongpoint':
    case 'Coastal ASM':
    case 'Other':
      return translate(category);
    default:
      return category;
  }
}
