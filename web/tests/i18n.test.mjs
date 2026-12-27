import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { after, test } from 'node:test';
import { createServer } from 'vite';

// Use the app's TypeScript loader without opening an HTTP port.
const vite = await createServer({
  configFile: false,
  server: { middlewareMode: true, ws: false, hmr: false, watch: null },
  optimizeDeps: { noDiscovery: true },
});
after(() => vite.close());
const { languages, resolveLanguage, setLanguage, translate } = await vite.ssrLoadModule('/src/i18n/index.ts');

test('regional preferences, priority and English fallback', () => {
  assert.equal(resolveLanguage(['ja', 'zh-Hans-CN']), 'zh-CN');
  assert.equal(resolveLanguage(['RU-ru']), 'ru');
  assert.equal(resolveLanguage(['es-MX', 'fr']), 'es');
  assert.equal(resolveLanguage(['fr-CA']), 'fr');
  assert.equal(resolveLanguage(['en-US', 'es']), 'en');
  assert.equal(resolveLanguage(['de']), 'en');
});

test('all catalogs have the same messages and preserve every placeholder', async () => {
  const placeholders = (text) => (text.match(/\{\w+\}/g) ?? []).sort();
  let keys;
  for (const lang of Object.keys(languages)) {
    if (lang === 'en') continue;
    const messages = JSON.parse(await readFile(new URL(`../src/i18n/${lang}.json`, import.meta.url), 'utf8'));
    keys ??= Object.keys(messages).sort();
    assert.deepEqual(Object.keys(messages).sort(), keys, lang);
    for (const [source, value] of Object.entries(messages)) {
      assert.ok(value.trim(), `${lang}: ${source}`);
      assert.deepEqual(placeholders(value), placeholders(source), `${lang}: ${source}`);
    }
  }
});

test('switching languages leaves dynamic data intact', () => {
  setLanguage('fr');
  assert.equal(translate('Team {team}', { team: 0 }), 'Équipe 0');
  assert.equal(translate('Agent Layer: {name}', { name: '{name} $&' }), 'Calque d’agent : {name} $&');
  setLanguage('en');
  assert.equal(translate('Team {team}', { team: 0 }), 'Team 0');
});

test('weapon keys and base symbols stay independent of translated labels', async () => {
  const { canonicalWeaponLabel, formatWeaponLabel } = await vite.ssrLoadModule('/src/utils/replayAnalytics.ts');
  const { drawBaseSymbol } = await vite.ssrLoadModule('/src/utils/mapRender.ts');
  for (const language of Object.keys(languages)) {
    setLanguage(language);
    assert.equal(canonicalWeaponLabel('rn_24'), 'Tactical Nuke');
    assert.equal(formatWeaponLabel('rn_24'), translate('Tactical Nuke'));
    const calls = [];
    const ctx = new Proxy({}, { get: (_, method) => () => calls.push(method) });
    drawBaseSymbol(ctx, 0, 0, 1, { kind: 'Fuel Depot', isEnemy: true, isFocus: false, dead: false });
    assert.ok(calls.includes('ellipse'), language);
  }
});
