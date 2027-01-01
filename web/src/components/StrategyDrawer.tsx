import { translate, categoryLabel, useLanguage } from '../i18n';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  BookOpen,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Copy,
  Cpu,
  Crosshair,
  Database,
  Eye,
  EyeOff,
  Layers,
  Maximize2,
  Plane,
  Search,
  ShieldCheck,
  Skull,
  Target,
  Trash2,
  X,
} from 'lucide-react';
import { centerBesidePanel } from '../utils/phone';
import { useTacStore } from '../store/useTacStore';
import type { AircraftProfile, NEMapBundle, UnitSpec } from '../types';
import { AgentWidgetDock } from './AgentWidgetDock';
import { LayerManager } from './LayerManager';
import { InfoTip, SectionHeader, ToggleSwitch } from './ui/InfoTip';
import { McpLinkIcon, TacIntelIcon } from './ui/TacIcons';
import { keypadLabel, resolveMapAssetUrls } from '../utils/tactical';
import { abbreviateSpAA } from '../utils/ordnanceSplash';

const NATIONS = [
  { id: 'all', label: 'All' },
  { id: 'usa', label: 'USA' },
  { id: 'ussr', label: 'USSR' },
  { id: 'germany', label: 'GER' },
  { id: 'britain', label: 'UK' },
  { id: 'japan', label: 'JPN' },
  { id: 'china', label: 'CHN' },
  { id: 'italy', label: 'ITA' },
  { id: 'france', label: 'FRA' },
  { id: 'sweden', label: 'SWE' },
  { id: 'israel', label: 'ISR' },
];

const BR_BRACKETS = [
  { id: 'all', label: 'All 9.7+', min: 9.7, max: 99 },
  { id: '9.7', label: '9.7–10.7', min: 9.7, max: 10.7 },
  { id: '11.0', label: '11.0–12.3', min: 11.0, max: 12.3 },
  { id: '12.7', label: '12.7–13.7', min: 12.7, max: 13.7 },
  { id: '14.0', label: '14.0+', min: 14.0, max: 99 },
];

function suitabilityBadge(lvl?: string) {
  if (lvl === 'optimal') return { bg: 'rgba(16, 185, 129, 0.16)', border: '#10b981', text: '#6ee7b7', label: translate('Optimal') };
  if (lvl === 'viable') return { bg: 'rgba(56, 189, 248, 0.16)', border: '#38bdf8', text: '#7dd3fc', label: translate('Viable') };
  return { bg: 'rgba(245, 158, 11, 0.16)', border: '#f59e0b', text: '#fcd34d', label: translate('High Risk') };
}

const padImgCache = new Map<string, HTMLImageElement>();

export const StrategyDrawer: React.FC = () => {
  const language = useLanguage();
  const ui = useTacStore((s) => s.ui);
  const mapBundles = useTacStore((s) => s.mapBundles);
  const specs = useTacStore((s) => s.specs);
  const aircraftCatalog = useTacStore((s) => s.aircraftCatalog);
  const aircraftPlaybook = useTacStore((s) => s.aircraftPlaybook);
  const replays = useTacStore((s) => s.replays);
  const live = useTacStore((s) => s.live);
  const tab = useTacStore((s) => s.inspectorTab);
  const drawerOpen = useTacStore((s) => s.drawerOpen);

  const setDrawerOpen = useTacStore((s) => s.setDrawerOpen);
  const setInspectorTab = useTacStore((s) => s.setInspectorTab);
  const selectAirfield = useTacStore((s) => s.selectAirfield);
  const selectTarget = useTacStore((s) => s.selectTarget);
  const selectAircraft = useTacStore((s) => s.selectAircraft);
  const startPoiGuide = useTacStore((s) => s.startPoiGuide);
  const fetchAircraftPlaybook = useTacStore((s) => s.fetchAircraftPlaybook);
  const toggleKilled = useTacStore((s) => s.toggleKilled);
  const toggleLayer = useTacStore((s) => s.toggleLayer);
  const setCamera = useTacStore((s) => s.setCamera);
  const setHoveredTargetKey = useTacStore((s) => s.setHoveredTargetKey);
  const clearPlan = useTacStore((s) => s.clearPlan);
  const openMcpModal = useTacStore((s) => s.openMcpModal);
  const addToast = useTacStore((s) => s.addToast);
  const dispatch = useTacStore((s) => s.dispatch);

  const [padSpanM, setPadSpanM] = useState<1200 | 3000 | 6000>(3000);
  const [padTick, setPadTick] = useState(0);
  const [dirFilter, setDirFilter] = useState<'sams' | 'aews' | 'bases' | 'ships' | 'airfields'>('sams');
  const [dirQuery, setDirQuery] = useState('');
  const [pickerOpen, setPickerOpen] = useState(false);
  const [acQuery, setAcQuery] = useState('');
  const [acNation, setAcNation] = useState('all');
  const [acBracket, setAcBracket] = useState('all');
  const [playbookOpen, setPlaybookOpen] = useState(false);
  const [specsMode, setSpecsMode] = useState<'units' | 'aircraft'>('units');
  const [specFilter, setSpecFilter] = useState('');
  const [copiedPrompt, setCopiedPrompt] = useState(false);

  const padCanvasRef = useRef<HTMLCanvasElement>(null);

  const bundle: NEMapBundle | undefined =
    mapBundles[`${ui.mapId}:${ui.mirror ? 'mirror' : 'std'}`] ??
    mapBundles[`${ui.mapId}:std`];

  const assets = useMemo(() => resolveMapAssetUrls(bundle, ui.mapId), [bundle, ui.mapId]);
  const focusMap = (x: number, z: number, zoom: number) => setCamera(...centerBesidePanel(x, z, zoom, assets.spanKm), zoom);
  const killedSet = useMemo(() => new Set(ui.killedIds), [ui.killedIds]);

  const selectedAircraft = useMemo(
    () => aircraftCatalog.find((a) => a.id === ui.selectedAircraftId) ?? null,
    [aircraftCatalog, ui.selectedAircraftId],
  );

  useEffect(() => {
    if (ui.selectedAircraftId) {
      void fetchAircraftPlaybook(ui.selectedAircraftId);
    }
  }, [ui.selectedAircraftId, fetchAircraftPlaybook]);

  const recentReplayCrafts = useMemo(() => {
    const seen = new Set<string>();
    const list: AircraftProfile[] = [];
    for (const r of replays) {
      for (const c of r.summary?.crafts ?? []) {
        const key = c.toLowerCase();
        if (seen.has(key)) continue;
        const found = aircraftCatalog.find((a) => a.id === key || a.name.toLowerCase() === key);
        if (found) {
          seen.add(key);
          list.push(found);
          if (list.length >= 5) return list;
        }
      }
    }
    return list;
  }, [replays, aircraftCatalog]);

  const filteredAircraft = useMemo(() => {
    const q = acQuery.trim().toLowerCase();
    const brRange = BR_BRACKETS.find((b) => b.id === acBracket) ?? BR_BRACKETS[0];
    return aircraftCatalog.filter((a) => {
      if (acNation !== 'all' && a.nation !== acNation) return false;
      if (a.br + 0.01 < brRange.min || a.br - 0.01 > brRange.max) return false;
      if (!q) return true;
      const hay = `${a.id} ${a.name} ${a.shortName} ${a.nation} ${(a.tags ?? []).join(' ')}`.toLowerCase();
      if (hay.includes(q)) return true;
      return a.weapons.some((w) => w.examples?.some((ex) => ex.toLowerCase().includes(q)));
    });
  }, [aircraftCatalog, acQuery, acNation, acBracket]);

  const allTargets = useMemo(() => {
    if (!bundle) return [];
    const sams = (bundle.sams ?? [])
      .filter((s) => s.team !== ui.myTeam)
      .map((s) => ({ key: s.key, lbl: s.lbl, sub: `${s.sys} · ${s.cov}`, g: s.g, kp: s.kp, x: s.x, z: s.z, elev: s.y, kind: 'sam' as const, sam: s, subs: s.subs, runway: undefined as [number, number][] | undefined, detail: translate('Range {range} km · Cover: {cover}', { range: s.rangeKm > 0 ? s.rangeKm.toFixed(0) : s.isLong ? 45 : 18, cover: s.cov }) }));
    const aews = (bundle.aews ?? [])
      .filter((a) => a.team !== ui.myTeam)
      .map((a) => ({ key: a.key, lbl: a.lbl, sub: a.cls, g: a.g, kp: a.kp, x: a.x, z: a.z, elev: a.y, kind: 'aew' as const, subs: undefined, runway: undefined as [number, number][] | undefined, detail: translate('Early Warning Radar · 150–200 km detection') }));
    const bases = (bundle.bases ?? [])
      .filter((b) => b.team !== ui.myTeam)
      .map((b) => ({ key: b.key, lbl: b.lbl, sub: `${categoryLabel(b.kind)} · AA: ${b.aa}`, g: b.g, kp: b.kp, x: b.x, z: b.z, elev: b.y, kind: 'base' as const, subs: b.subs, runway: undefined as [number, number][] | undefined, detail: translate('Defenses: {aa}', { aa: b.aa }) }));
    const airfields = (bundle.airfields ?? [])
      .filter((af) => af.team !== ui.myTeam && !af.car)
      .map((af) => ({ key: `af:${af.id}`, lbl: af.lbl, sub: `${translate('Airfield')} · ${af.aa || 'SPAA'}`, g: af.g, kp: af.kp, x: af.x, z: af.z, elev: 0, kind: 'airfield' as const, subs: af.subs, runway: af.runway, detail: `${af.subs?.length ?? 0} stationary AA (respawns)` }));
    const ships = (bundle.ships ?? [])
      .filter((sh) => sh.team !== ui.myTeam)
      .map((sh) => ({ key: sh.key, lbl: sh.name, sub: `${sh.role} · ${sh.rangeKm.toFixed(0)} km AA`, g: sh.g, kp: sh.kp, x: sh.x, z: sh.z, elev: 0, kind: 'ship' as const, subs: undefined, runway: undefined as [number, number][] | undefined, detail: translate('Class: {type}', { type: sh.cls }) }));
    return [...sams, ...aews, ...bases, ...airfields, ...ships];
  }, [bundle, ui.myTeam, language]);

  const selectedTarget = useMemo(
    () => allTargets.find((t) => t.key === ui.selectedTargetKey) ?? allTargets[0] ?? null,
    [allTargets, ui.selectedTargetKey],
  );

  // Match datamined unit spec for selected SAM / Ship / AEW
  const matchedSpec: UnitSpec | null = useMemo(() => {
    if (!selectedTarget) return null;
    const vals = Object.values(specs);
    if (vals.length === 0) return null;
    const tok = (selectedTarget.kind === 'sam' && selectedTarget.sam ? selectedTarget.sam.sys : selectedTarget.sub).toLowerCase();
    return (
      vals.find((sp) => tok.includes('samp') && sp.unit_class.includes('samp_t')) ??
      vals.find((sp) => tok.includes('buk') && sp.unit_class.includes('buk')) ??
      vals.find((sp) => tok.includes('s-300') && sp.unit_class.includes('s_300')) ??
      vals.find((sp) => tok.includes('patriot') && sp.unit_class.includes('m901')) ??
      vals.find((sp) => tok.includes('pantsir') && sp.unit_class.includes('pantsyr')) ??
      vals.find((sp) => tok.includes('type 03') && sp.unit_class.includes('chusam')) ??
      vals.find((sp) => sp.display_name && tok.includes(sp.display_name.toLowerCase())) ??
      null
    );
  }, [selectedTarget, specs]);

  // Render Local Pad Blueprint Canvas (1.2k / 3k / 6k span)
  useEffect(() => {
    if (!drawerOpen || tab !== 'inspect') return;
    const canvas = padCanvasRef.current;
    if (!canvas) return;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = 320;
    const h = 210;
    canvas.width = w * dpr;
    canvas.height = h * dpr;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    ctx.save();
    ctx.scale(dpr, dpr);
    ctx.fillStyle = '#070c16';
    ctx.fillRect(0, 0, w, h);

    if (!selectedTarget) {
      ctx.fillStyle = '#64748b';
      ctx.font = '12px sans-serif';
      ctx.fillText(translate('Click any site on the map to inspect'), 52, h / 2);
      ctx.restore();
      return;
    }

    const spanKm = padSpanM / 1000;
    const half = spanKm / 2;
    const pxPerKm = Math.min(w, h) / spanKm;
    const toPx = (wx: number, wz: number): [number, number] => [
      w / 2 + (wx - selectedTarget.x) * pxPerKm,
      h / 2 - (wz - selectedTarget.z) * pxPerKm,
    ];

    const img = padImgCache.get(assets.imageUrl);
    if (img && img.complete && img.naturalWidth > 0) {
      const srcX = ((selectedTarget.x - half - assets.minKm) / assets.spanKm) * img.naturalWidth;
      const srcY = ((assets.minKm + assets.spanKm - (selectedTarget.z + half)) / assets.spanKm) * img.naturalHeight;
      const srcW = (spanKm / assets.spanKm) * img.naturalWidth;
      const srcH = (spanKm / assets.spanKm) * img.naturalHeight;
      ctx.drawImage(img, srcX, srcY, srcW, srcH, w / 2 - half * pxPerKm, h / 2 - half * pxPerKm, spanKm * pxPerKm, spanKm * pxPerKm);
    } else if (assets.imageUrl && !img) {
      const im = new Image();
      im.crossOrigin = 'anonymous';
      im.onload = () => setPadTick((t) => t + 1);
      im.src = assets.imageUrl;
      padImgCache.set(assets.imageUrl, im);
    }

    // Crosshair
    ctx.strokeStyle = 'rgba(255,255,255,0.22)';
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(w / 2, 0); ctx.lineTo(w / 2, h);
    ctx.moveTo(0, h / 2); ctx.lineTo(w, h / 2);
    ctx.stroke();

    if (selectedTarget.kind === 'sam' && selectedTarget.sam?.subs) {
      if (ui.layers.padSplash) {
        const spR = 0.065 * pxPerKm;
        const dice: [number, number][] = [[0, 0], [-0.085, 0.085], [0.085, 0.085], [-0.085, -0.085], [0.085, -0.085]];
        ctx.fillStyle = 'rgba(52, 211, 153, 0.16)';
        ctx.strokeStyle = 'rgba(52, 211, 153, 0.85)';
        ctx.setLineDash([2, 2]);
        for (const [ox, oz] of dice) {
          const [px, py] = toPx(selectedTarget.x + ox, selectedTarget.z + oz);
          ctx.beginPath(); ctx.arc(px, py, spR, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
        }
        ctx.setLineDash([]);
      }
      let ci = 0;
      for (const sub of selectedTarget.sam.subs) {
        const [ux, uy] = toPx(selectedTarget.x + sub.dxM / 1000, selectedTarget.z + sub.dzM / 1000);
        if (sub.role === 'C') {
          ci++;
          ctx.fillStyle = '#e879f9'; ctx.strokeStyle = '#fff'; ctx.lineWidth = 1.2;
          ctx.beginPath(); ctx.moveTo(ux, uy - 5); ctx.lineTo(ux + 5, uy); ctx.lineTo(ux, uy + 5); ctx.lineTo(ux - 5, uy); ctx.closePath();
          ctx.fill(); ctx.stroke();
          ctx.font = '700 9px monospace'; ctx.fillStyle = '#f5d0fe'; ctx.fillText(`C${ci}`, ux + 7, uy + 3);
        } else if (sub.role === 'T' || sub.role === 'S') {
          ctx.fillStyle = sub.role === 'T' ? '#facc15' : '#38bdf8';
          ctx.beginPath(); ctx.moveTo(ux, uy - 5.5); ctx.lineTo(ux + 5, uy + 4.5); ctx.lineTo(ux - 5, uy + 4.5); ctx.closePath();
          ctx.fill();
          ctx.font = '700 9px monospace'; ctx.fillStyle = sub.role === 'T' ? '#fef08a' : '#bae6fd';
          ctx.fillText(sub.role, ux + 7, uy + 3);
        } else {
          ctx.fillStyle = '#ef4444'; ctx.strokeStyle = '#fff'; ctx.lineWidth = 0.8;
          ctx.fillRect(ux - 3.5, uy - 3.5, 7, 7); ctx.strokeRect(ux - 3.5, uy - 3.5, 7, 7);
        }
      }
    } else if ((selectedTarget.kind === 'airfield' || selectedTarget.kind === 'base') && selectedTarget.subs && selectedTarget.subs.length > 0) {
      if (selectedTarget.runway && selectedTarget.runway.length >= 2) {
        const [r0x, r0y] = toPx(selectedTarget.runway[0][0], selectedTarget.runway[0][1]);
        const [r1x, r1y] = toPx(selectedTarget.runway[1][0], selectedTarget.runway[1][1]);
        ctx.strokeStyle = '#fb7185';
        ctx.lineWidth = 3;
        ctx.beginPath(); ctx.moveTo(r0x, r0y); ctx.lineTo(r1x, r1y); ctx.stroke();
      }
      ctx.fillStyle = '#38bdf8'; ctx.strokeStyle = '#fff'; ctx.lineWidth = 1.2;
      ctx.beginPath(); ctx.arc(w / 2, h / 2, 4.5, 0, Math.PI * 2); ctx.fill(); ctx.stroke();

      const perType = new Map<string, number>();
      for (const sub of selectedTarget.subs) {
        const [ux, uy] = toPx(selectedTarget.x + sub.dxM / 1000, selectedTarget.z + sub.dzM / 1000);
        const abbr = abbreviateSpAA(sub.name);
        const idx = (perType.get(abbr) ?? 0) + 1;
        perType.set(abbr, idx);
        const isLR = (sub.rangeKm ?? 0) >= 25;
        if (isLR) {
          ctx.fillStyle = '#ef4444'; ctx.strokeStyle = '#fef08a'; ctx.lineWidth = 1.3;
          ctx.beginPath(); ctx.moveTo(ux, uy - 5.5); ctx.lineTo(ux + 5, uy + 4.5); ctx.lineTo(ux - 5, uy + 4.5); ctx.closePath();
          ctx.fill(); ctx.stroke();
          ctx.font = '700 8.5px monospace'; ctx.fillStyle = '#fef08a';
          ctx.fillText(`${abbr}${idx}`, ux + 6, uy + 3);
        } else {
          ctx.fillStyle = (sub.rangeKm ?? 0) >= 20 ? '#fb923c' : '#e879f9';
          ctx.strokeStyle = '#fff'; ctx.lineWidth = 1.1;
          ctx.beginPath(); ctx.moveTo(ux, uy - 4.5); ctx.lineTo(ux + 4.5, uy); ctx.lineTo(ux, uy + 4.5); ctx.lineTo(ux - 4.5, uy); ctx.closePath();
          ctx.fill(); ctx.stroke();
          ctx.font = '700 8.5px monospace'; ctx.fillStyle = '#f5d0fe';
          ctx.fillText(`${abbr}${idx}`, ux + 6, uy + 3);
        }
      }
    } else {
      ctx.fillStyle = '#facc15'; ctx.strokeStyle = '#fff'; ctx.lineWidth = 1.5;
      ctx.beginPath(); ctx.arc(w / 2, h / 2, 6, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
    }

    // Scale label
    ctx.fillStyle = 'rgba(5, 10, 18, 0.8)';
    ctx.fillRect(6, 6, 92, 16);
    ctx.fillStyle = '#e2e8f0';
    ctx.font = '700 9px monospace';
    ctx.fillText(translate('{span} km span', { span: (padSpanM / 1000).toFixed(1) }), 11, 17);
    ctx.restore();
  }, [language, drawerOpen, tab, selectedTarget, padSpanM, assets, ui.layers.padSplash, padTick]);

  const handleCopyBriefPrompt = () => {
    const mapLabel = bundle?.label ?? ui.mapId;
    const side = ui.myTeam === 2 ? 'BLUFOR' : 'REDFOR';
    const jet = selectedAircraft ? `${selectedAircraft.name} (BR ${selectedAircraft.br.toFixed(1)}, id: ${selectedAircraft.id})` : 'suggest best jet for this mission';
    const tgt = selectedTarget ? `${selectedTarget.lbl} (${selectedTarget.g}-KP${selectedTarget.kp}, key: ${selectedTarget.key})` : 'best high-value enemy target';
    const killed = ui.killedIds.length > 0 ? ui.killedIds.join(', ') : 'none';
    const prompt = [
      `Plan a Nuclear Escalation sortie on ${mapLabel}${ui.mirror ? ' (Mirror)' : ''} as ${side} using WT-TAC MCP.`,
      `Aircraft: ${jet}`,
      `Target: ${tgt}`,
      `Already destroyed: ${killed}`,
      `Steps: Inspect map intel (ne_get_map_intel), unit specs (ne_get_unit_specs), and aircraft capabilities (aircraft_catalog). Verify terrain ridges, elevation, SHORAD crossings, and weapon sightlines with ne_audit_threat_los. Then publish YOUR authored route live onto the map via map_publish_route.`,
    ].join('\n');
    void navigator.clipboard?.writeText(prompt);
    setCopiedPrompt(true);
    addToast({ title: translate('AI Briefing Prompt Copied'), message: translate('Paste into Antigravity, Claude Code, or Codex.'), level: 'success' });
    window.setTimeout(() => setCopiedPrompt(false), 2000);
  };

  if (!drawerOpen) return null;

  const plan = ui.activePlan;
  const widgetCount = Object.keys(ui.customWidgets).length;
  const specEntries = Object.values(specs).filter((sp) => {
    if (!specFilter.trim()) return true;
    const q = specFilter.toLowerCase();
    return sp.unit_class.toLowerCase().includes(q) || (sp.display_name ?? '').toLowerCase().includes(q) || sp.unit_type.toLowerCase().includes(q);
  });

  const directoryItems = (() => {
    if (!bundle) return [];
    const q = dirQuery.trim().toLowerCase();
    if (dirFilter === 'airfields') {
      return (bundle.airfields ?? [])
        .filter((a) => !q || `${a.lbl} ${a.g} ${a.aa || ''}`.toLowerCase().includes(q))
        .map((a) => ({
          key: a.id,
          isAf: true,
          isEnemyLandAf: a.team !== ui.myTeam && !a.car,
          lbl: a.lbl,
          sub: `${a.team === ui.myTeam ? translate('Friendly') : translate('Enemy')}${a.car ? ` · ${translate('Aircraft Carrier')}` : a.aa && a.aa !== 'None' ? ` · ${a.aa}` : ''}`,
          g: a.g,
          kp: a.kp,
          x: a.x,
          z: a.z,
        }));
    }
    return allTargets
      .filter((t) => {
        if (dirFilter === 'sams' && t.kind !== 'sam') return false;
        if (dirFilter === 'aews' && t.kind !== 'aew') return false;
        if (dirFilter === 'bases' && t.kind !== 'base') return false;
        if (dirFilter === 'ships' && t.kind !== 'ship') return false;
        if (!q) return true;
        return `${t.lbl} ${t.sub} ${t.g}-kp${t.kp}`.toLowerCase().includes(q);
      })
      .map((t) => ({ key: t.key, isAf: false, isEnemyLandAf: false, lbl: t.lbl, sub: t.sub, g: t.g, kp: t.kp, x: t.x, z: t.z }));
  })();

  return (
    <>
      {drawerOpen && (
        <div
          onClick={() => setDrawerOpen(false)}
          className="phone:hidden fixed inset-0 bg-black/45 z-20 xl:hidden"
        />
      )}
      <aside
        className="phone-drawer fixed inset-y-12 right-0 w-[min(380px,92vw)] shadow-2xl border-l flex flex-col overflow-hidden z-30 xl:static xl:inset-auto xl:w-[360px] xl:h-full xl:shrink-0 xl:shadow-none xl:z-20"
        style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
      >
        {/* Clean 4-Tab Bar */}
        <div className="p-2 border-b shrink-0 flex items-center gap-1.5" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--surface)' }}>
          <div className="grid grid-cols-4 gap-1 text-[11px] flex-1">
          {(
            [
              { id: 'inspect', label: translate('Inspect'), icon: <Crosshair className="w-3.5 h-3.5" /> },
              { id: 'ai', label: widgetCount > 0 ? translate('AI ({count})', { count: widgetCount }) : translate('AI Brief'), icon: <TacIntelIcon className="w-3.5 h-3.5" /> },
              { id: 'layers', label: translate('Layers'), icon: <Layers className="w-3.5 h-3.5" /> },
              { id: 'specs', label: translate('Specs'), icon: <Database className="w-3.5 h-3.5" /> },
            ] as { id: 'inspect' | 'ai' | 'layers' | 'specs'; label: string; icon: React.ReactNode }[]
          ).map((t) => {
            const active = tab === t.id;
            return (
              <button
                key={t.id}
                onClick={() => setInspectorTab(t.id)}
                className="flex items-center justify-center gap-1 py-1.5 rounded-md border font-semibold cursor-pointer transition"
                style={{
                  backgroundColor: active ? 'var(--accent-soft)' : 'var(--panel)',
                  borderColor: active ? 'var(--accent)' : 'var(--border)',
                  color: active ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {t.icon}
                <span>{t.label}</span>
              </button>
            );
          })}
          </div>
          <button
            onClick={() => setDrawerOpen(false)}
            title="Close Panel"
            className="xl:hidden p-1.5 rounded-md border shrink-0 cursor-pointer"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>

      {/* Tab Content */}
      <div className="flex-1 overflow-y-auto p-3 space-y-3 text-xs">
        {/* === TAB 1: INSPECT (Selected Site Dossier + Directory) === */}
        {tab === 'inspect' && (
          <>
            {selectedTarget && (
              <div
                className="p-2.5 rounded-lg border space-y-2"
                style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)' }}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="font-bold text-sm truncate" style={{ color: killedSet.has(selectedTarget.key) ? '#94a3b8' : 'var(--text)' }}>
                        {selectedTarget.lbl}
                      </span>
                      {killedSet.has(selectedTarget.key) ? (
                        <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-red-500/20 text-red-300 uppercase">{translate('Dead')}</span>
                      ) : (() => {
                        const st = live.inMatch ? live.samStatuses?.[selectedTarget.key] : undefined;
                        if (st) {
                          if (st.status === 'hot') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-red-500/25 border border-red-400/60 text-red-200 uppercase">{translate('HOT ☠')}{st.kills}</span>;
                          if (st.status === 'alive') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-emerald-500/20 border border-emerald-400/60 text-emerald-300 uppercase">{translate('LIVE')}</span>;
                          if (st.status === 'degraded') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-amber-500/20 border border-amber-400/60 text-amber-200 uppercase">{translate('DMG')} {st.radarsKilled}/{st.radarsTotal}R</span>;
                          if (st.status === 'dead') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-slate-500/25 text-slate-300 uppercase">{st.coverHot ? `${translate('DEAD')} · SHORAD` : translate('DEAD')}</span>;
                        }
                        const ast = live.inMatch ? live.aewStatuses?.[selectedTarget.key] : undefined;
                        if (ast) {
                          if (ast.status === 'alive') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-purple-500/20 border border-purple-400/60 text-purple-200 uppercase">{translate('LIVE')}</span>;
                          if (ast.status === 'dead') return <span className="px-1.5 py-0.2 rounded text-[9px] font-bold bg-slate-500/25 text-slate-300 uppercase">{translate('DEAD')}</span>;
                        }
                        return null;
                      })()}
                    </div>
                    <div className="text-[11px]" style={{ color: 'var(--muted)' }}>{selectedTarget.sub}</div>
                  </div>
                  <button
                    onClick={() => {
                      void navigator.clipboard?.writeText(`${selectedTarget.g}-KP${selectedTarget.kp}`);
                      addToast({ title: translate('Copied Grid-KP'), message: `${selectedTarget.g}-KP${selectedTarget.kp}`, level: 'info' });
                    }}
                    className="px-2 py-1 rounded border text-[10px] font-mono-tac font-bold cursor-pointer hover:brightness-110 shrink-0 flex items-center gap-1"
                    style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--tone-amber)' }}
                    title={translate('Click to copy WT Grid-KP')}
                  >
                    <span>{selectedTarget.g}-KP{selectedTarget.kp}</span>
                    <Copy className="w-2.5 h-2.5" />
                  </button>
                </div>

                <div className="flex items-center gap-1.5 flex-wrap">
                  {selectedTarget.kind !== 'ship' && (
                    <button
                      onClick={() => startPoiGuide(selectedTarget.key)}
                      title={translate('Launch Precision POI Guidance Mode (auto-zooms onto radars first with bomb splash circle)')}
                      className="flex-1 py-1.5 px-2 rounded border text-[11px] font-extrabold flex items-center justify-center gap-1 cursor-pointer hover:brightness-115"
                      style={{ backgroundColor: 'rgba(16,185,129,0.16)', borderColor: '#10b981', color: 'var(--tone-emerald)' }}
                    >
                      <Target className="w-3.5 h-3.5" />
                      <span>
                        {selectedTarget.kind === 'airfield' && (selectedTarget.subs?.length ?? 0) > 0
                          ? `Guide AA (${selectedTarget.subs?.length})`
                          : translate('Guide POI')}
                      </span>
                    </button>
                  )}
                  <button
                    onClick={() => toggleKilled(selectedTarget.key)}
                    className="flex-1 py-1.5 px-2 rounded border text-[11px] font-semibold flex items-center justify-center gap-1 cursor-pointer hover:brightness-110"
                    style={{
                      backgroundColor: killedSet.has(selectedTarget.key) ? 'rgba(16,185,129,0.14)' : 'rgba(239,68,68,0.14)',
                      borderColor: killedSet.has(selectedTarget.key) ? '#10b981' : '#ef4444',
                      color: killedSet.has(selectedTarget.key) ? 'var(--tone-emerald)' : 'var(--tone-rose)',
                    }}
                  >
                    {killedSet.has(selectedTarget.key) ? <CheckCircle2 className="w-3.5 h-3.5" /> : <Skull className="w-3.5 h-3.5" />}
                    <span>{killedSet.has(selectedTarget.key) ? translate('Restore') : translate('Mark Dead')}</span>
                  </button>
                  <button
                    onClick={() => focusMap(selectedTarget.x, selectedTarget.z, 24)}
                    className="px-2.5 py-1.5 rounded border text-[11px] font-semibold flex items-center gap-1 cursor-pointer hover:brightness-110"
                    style={{ backgroundColor: 'var(--accent-soft)', borderColor: 'var(--accent)', color: 'var(--accent)' }}
                  >
                    <Maximize2 className="w-3.5 h-3.5" />
                    <span>24×</span>
                  </button>
                </div>

                {/* Local Pad Blueprint Canvas */}
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between text-[10px]">
                    <span className="font-bold uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                      <span>{translate('Pad Blueprint')}</span>
                      <InfoTip
                        title={translate('Pad Blueprint')}
                        content={
                          <div className="space-y-0.5 text-[10.5px]">
                            <div>High-zoom layout (1.2k / 3k / 6k span) for exact POI placement.</div>
                            <div><b className="text-amber-300">T</b> Track · <b className="text-sky-300">S</b> Search · <b className="text-red-400">■</b> TEL · <b className="text-fuchsia-300">◆</b> SHORAD · <b className="text-red-400">▲</b> 30k AA</div>
                          </div>
                        }
                      />
                    </span>
                    <div className="flex items-center gap-1">
                      {([1200, 3000, 6000] as const).map((sp) => (
                        <button
                          key={sp}
                          onClick={() => setPadSpanM(sp)}
                          className="px-1.5 py-0.5 rounded border font-mono-tac cursor-pointer"
                          style={{
                            backgroundColor: padSpanM === sp ? 'var(--accent-soft)' : 'var(--panel)',
                            borderColor: padSpanM === sp ? 'var(--accent)' : 'var(--border)',
                            color: padSpanM === sp ? 'var(--accent)' : 'var(--muted)',
                          }}
                        >
                          {(sp / 1000).toFixed(1)}k
                        </button>
                      ))}
                    </div>
                  </div>
                  <canvas
                    ref={padCanvasRef}
                    className="w-full rounded border block"
                    style={{ borderColor: 'var(--border)', height: 210 }}
                  />
                  <div className="flex items-center justify-between text-[10px]" style={{ color: 'var(--muted)' }}>
                    <span>
                      {selectedTarget.kind === 'airfield' || selectedTarget.kind === 'base' ? (
                        <>
                          <b className="text-red-400">▲</b> 30k AA · <b className="text-orange-300">◆</b> 23k · <b className="text-fuchsia-300">◆</b> SHORAD
                        </>
                      ) : (
                        <>
                          <b className="text-amber-300">T</b> {translate('Trk ·')} <b className="text-sky-300">S</b> {translate('Src ·')} <b className="text-red-400">■</b> TEL · <b className="text-fuchsia-300">◆</b> {translate('Cov')}
                        </>
                      )}
                    </span>
                    <div
                      onClick={() => toggleLayer('padSplash')}
                      className="flex items-center gap-1.5 cursor-pointer select-none"
                    >
                      <ToggleSwitch
                        size="xs"
                        accent="emerald"
                        checked={Boolean(ui.layers.padSplash)}
                        onChange={(next) => toggleLayer('padSplash', next)}
                        label={translate('65m Guide')}
                      />
                      <span>{translate('65m Guide')}</span>
                    </div>
                  </div>
                </div>

                {/* Inline Specs Summary */}
                <div className="p-2 rounded border text-[10px] font-mono-tac space-y-1" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                  <div className="flex justify-between">
                    <span style={{ color: 'var(--muted)' }}>{translate('Coords (')}{keypadLabel(selectedTarget.kp)})</span>
                    <span>{selectedTarget.x.toFixed(2)}, {selectedTarget.z.toFixed(2)} km · {Math.round(selectedTarget.elev)}m</span>
                  </div>
                  <div className="flex justify-between">
                    <span style={{ color: 'var(--muted)' }}>{translate('Intel')}</span>
                    <span className="truncate ml-2">{selectedTarget.detail}</span>
                  </div>
                  {matchedSpec && (
                    <div className="grid grid-cols-3 gap-1 pt-1 border-t" style={{ borderColor: 'var(--border)' }}>
                      <div>{translate('Nom')} <b style={{ color: 'var(--tone-cyan)' }}>{(matchedSpec.nominal_range_m / 1000).toFixed(0)}k</b></div>
                      <div>{translate('Max')} <b style={{ color: 'var(--tone-orange)' }}>{(matchedSpec.max_range_m / 1000).toFixed(0)}k</b></div>
                      <div>{translate('Rld')} <b>{matchedSpec.reload_seconds.toFixed(1)}s</b></div>
                    </div>
                  )}
                </div>
              </div>
            )}

            {/* Compact Searchable Site Directory */}
            <div className="p-2.5 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-bold uppercase tracking-wider" style={{ color: 'var(--muted)' }}>
                  {translate('Map Directory (')}{directoryItems.length})
                </span>
                {ui.killedIds.length > 0 && (
                  <button
                    onClick={() => void dispatch('ne_mark_targets', { op: 'reset' })}
                    className="text-[10px] text-amber-300 hover:underline cursor-pointer font-semibold"
                  >
                    {translate('Reset Dead (')}{ui.killedIds.length})
                  </button>
                )}
              </div>

              <div className="flex gap-1 text-[10px]">
                {(['sams', 'aews', 'bases', 'ships', 'airfields'] as const).map((k) => {
                  const active = dirFilter === k;
                  return (
                    <button
                      key={k}
                      onClick={() => setDirFilter(k)}
                      className="flex-1 py-1 rounded border font-bold uppercase cursor-pointer"
                      style={{
                        backgroundColor: active ? 'var(--accent-soft)' : 'var(--panel)',
                        borderColor: active ? 'var(--accent)' : 'var(--border)',
                        color: active ? 'var(--accent)' : 'var(--muted)',
                      }}
                    >
                      {({ sams: translate('SAMs'), aews: 'AEW', bases: translate('Bases'), ships: translate('Ships'), airfields: 'AF' })[k]}
                    </button>
                  );
                })}
              </div>

              <div className="relative">
                <Search className="w-3 h-3 absolute left-2 top-2" style={{ color: 'var(--muted)' }} />
                <input
                  value={dirQuery}
                  onChange={(e) => setDirQuery(e.target.value)}
                  placeholder={translate('Filter by name or grid (e.g. D4)...')}
                  className="w-full pl-6 pr-2 py-1 rounded border text-[11px] outline-none"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
                />
              </div>

              <div className="max-h-56 overflow-y-auto space-y-1">
                {directoryItems.map((it) => {
                  const isSel = it.isAf ? ui.selectedAfId === it.key : ui.selectedTargetKey === it.key;
                  const dead = !it.isAf && killedSet.has(it.key);
                  return (
                    <button
                      key={it.key}
                      onMouseEnter={() => { if (!it.isAf) setHoveredTargetKey(it.key); }}
                      onMouseLeave={() => setHoveredTargetKey(null)}
                      onClick={() => {
                        if (it.isAf) {
                          selectAirfield(it.key);
                          if (it.isEnemyLandAf) selectTarget(`af:${it.key}`);
                        } else {
                          selectTarget(it.key);
                        }
                        focusMap(it.x, it.z, Math.max(ui.camera.zoom, 3.0));
                      }}
                      className="w-full text-left p-1.5 rounded border flex items-center justify-between gap-2 cursor-pointer hover:brightness-110"
                      style={{
                        backgroundColor: isSel ? 'var(--accent-soft)' : 'var(--panel)',
                        borderColor: isSel ? 'var(--accent)' : 'var(--border)',
                        opacity: dead ? 0.55 : 1,
                      }}
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-1">
                          <span className={`font-semibold text-[11px] truncate ${dead ? 'line-through' : ''}`}>{it.lbl}</span>
                          {!it.isAf && live.inMatch && (() => {
                            const st = live.samStatuses?.[it.key];
                            if (st) {
                              if (st.status === 'hot') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-red-500/25 text-red-300 shrink-0">{translate('HOT')}</span>;
                              if (st.status === 'alive') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-emerald-500/20 text-emerald-300 shrink-0">{translate('LIVE')}</span>;
                              if (st.status === 'degraded') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-amber-500/20 text-amber-200 shrink-0">{translate('DMG')}</span>;
                              if (st.status === 'dead') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-slate-500/25 text-slate-300 shrink-0">{translate('DEAD')}</span>;
                            }
                            const ast = live.aewStatuses?.[it.key];
                            if (ast) {
                              if (ast.status === 'alive') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-purple-500/20 text-purple-200 shrink-0">{translate('LIVE')}</span>;
                              if (ast.status === 'dead') return <span className="px-1 rounded text-[8px] font-mono-tac font-bold bg-slate-500/25 text-slate-300 shrink-0">{translate('DEAD')}</span>;
                            }
                            return null;
                          })()}
                        </div>
                        <div className="text-[9px] truncate" style={{ color: 'var(--muted)' }}>{it.sub}</div>
                      </div>
                      <span className="font-mono-tac text-[10px] shrink-0" style={{ color: 'var(--tone-amber)' }}>{it.g}-KP{it.kp}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          </>
        )}

        {/* === TAB 2: AI BRIEF (External-AI-Only Route Mapping Hub) === */}
        {tab === 'ai' && (
          <>
            {/* Aircraft Context Card (302 BR 9.7-15.3+ Jets) */}
            <div className="p-2.5 rounded-lg border space-y-2" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
              <div className="flex items-center justify-between gap-2">
                <span className="text-[10px] uppercase tracking-wider font-bold flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Plane className="w-3 h-3 text-cyan-400" />
                  <span>{translate('Aircraft')}</span>
                  <InfoTip
                    title={translate('Aircraft Context (BR 9.7+)')}
                    content={`${aircraftCatalog.length} jets (BR 9.7+). Sets ruler cruise speed, weapon profiles, and AI route briefing context.`}
                  />
                </span>
                <div className="flex items-center gap-1">
                  {selectedAircraft && (
                    <button
                      onClick={() => selectAircraft('', 'auto')}
                      className="px-1.5 py-0.5 rounded border text-[10px] cursor-pointer"
                      style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
                    >
                      {translate('Clear')}
                    </button>
                  )}
                  <button
                    onClick={() => setPickerOpen((v) => !v)}
                    className="px-2 py-0.5 rounded border text-[10px] font-bold cursor-pointer flex items-center gap-1"
                    style={{
                      backgroundColor: pickerOpen ? 'var(--accent-soft)' : 'var(--panel)',
                      borderColor: pickerOpen ? 'var(--accent)' : 'var(--border-strong)',
                      color: pickerOpen ? 'var(--accent)' : 'var(--text)',
                    }}
                  >
                    <span>{pickerOpen ? translate('Close') : selectedAircraft ? translate('Switch Jet') : translate('Browse ({count})', { count: aircraftCatalog.length })}</span>
                    {pickerOpen ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
                  </button>
                </div>
              </div>

              {selectedAircraft ? (
                <div className="p-2 rounded border space-y-1.5" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)' }}>
                  <div className="flex items-center justify-between gap-2">
                    <div className="min-w-0 flex items-center gap-1.5">
                      <span className="px-1.5 py-0.5 rounded text-[9px] font-bold uppercase bg-cyan-500/20 text-cyan-300 shrink-0">{selectedAircraft.nation}</span>
                      <span className="font-bold truncate">{selectedAircraft.name}</span>
                    </div>
                    <span className="px-1.5 py-0.5 rounded text-[10px] font-mono-tac font-bold bg-amber-500/20 text-amber-300 shrink-0">BR {selectedAircraft.br.toFixed(1)}</span>
                  </div>
                  <div className="flex flex-wrap gap-1 text-[9px] font-mono-tac">
                    <span className="px-1 py-0.5 rounded bg-slate-800 text-slate-300 uppercase">{selectedAircraft.roleClass} · {Math.round(selectedAircraft.maxSpeedKmh)} km/h</span>
                    {selectedAircraft.hasRadar && <span className="px-1 py-0.5 rounded bg-sky-500/15 text-sky-300">{translate('Radar')}</span>}
                    {selectedAircraft.hasRwr && <span className="px-1 py-0.5 rounded bg-emerald-500/15 text-emerald-300">RWR</span>}
                    {selectedAircraft.hasTgp && <span className="px-1 py-0.5 rounded bg-purple-500/15 text-purple-300">TGP</span>}
                    {selectedAircraft.hasCcrp && <span className="px-1 py-0.5 rounded bg-amber-500/15 text-amber-300">CCRP</span>}
                    {selectedAircraft.hasFlares && <span className="px-1 py-0.5 rounded bg-teal-500/15 text-teal-300">CM</span>}
                  </div>
                  <div className="text-[10px] space-y-0.5 max-h-24 overflow-y-auto pt-1 border-t" style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}>
                    {selectedAircraft.weapons.map((w) => (
                      <div key={w.kind} className="truncate">
                        <b className="text-slate-200">{w.maxCount}×</b> {w.label}
                        {w.examples?.length ? <span className="text-cyan-300/90"> · {w.examples.slice(0, 2).join(', ')}</span> : null}
                      </div>
                    ))}
                  </div>
                  {aircraftPlaybook && aircraftPlaybook.aircraft.id === selectedAircraft.id && (
                    <div className="pt-1 border-t" style={{ borderColor: 'var(--border)' }}>
                      <button
                        onClick={() => setPlaybookOpen((o) => !o)}
                        className="w-full flex items-center justify-between text-[10px] font-semibold text-cyan-300 cursor-pointer"
                      >
                        <span className="flex items-center gap-1"><BookOpen className="w-3 h-3" /><span>{translate('BR Playbook & Air RB Opening')}</span></span>
                        {playbookOpen ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
                      </button>
                      {playbookOpen && (
                        <div className="mt-1 space-y-1 text-[10px] leading-snug" style={{ color: 'var(--muted)' }}>
                          <div className="font-mono-tac text-cyan-200">{aircraftPlaybook.brBracket} {translate('· Climb')} {Math.round(aircraftPlaybook.climbAltM)}m</div>
                          <div>{aircraftPlaybook.airRbOpening}</div>
                        </div>
                      )}
                    </div>
                  )}
                </div>
              ) : (
                <div
                  onClick={() => setPickerOpen(true)}
                  className="p-2 rounded border text-[11px] cursor-pointer hover:brightness-110 flex items-center justify-between"
                  style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
                >
                  <span>{translate('Pick your jet for ruler speed & AI briefing prompt')}</span>
                  <Search className="w-3.5 h-3.5 text-cyan-400" />
                </div>
              )}

              {!pickerOpen && recentReplayCrafts.length > 0 && (
                <div className="flex flex-wrap items-center gap-1">
                  <span className="text-[9px] uppercase font-bold" style={{ color: 'var(--muted)' }}>{translate('Replays:')}</span>
                  {recentReplayCrafts.map((rc) => (
                    <button
                      key={rc.id}
                      onClick={() => selectAircraft(rc.id, 'auto')}
                      className="px-1.5 py-0.5 rounded border text-[9px] font-semibold cursor-pointer"
                      style={{
                        backgroundColor: selectedAircraft?.id === rc.id ? 'var(--accent-soft)' : 'var(--panel)',
                        borderColor: selectedAircraft?.id === rc.id ? 'var(--accent)' : 'var(--border)',
                        color: selectedAircraft?.id === rc.id ? 'var(--accent)' : 'var(--text)',
                      }}
                    >
                      {rc.shortName} ({rc.br.toFixed(1)})
                    </button>
                  ))}
                </div>
              )}

              {pickerOpen && (
                <div className="p-2 rounded border space-y-2" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--accent)' }}>
                  <div className="relative">
                    <Search className="w-3.5 h-3.5 absolute left-2 top-2" style={{ color: 'var(--muted)' }} />
                    <input
                      value={acQuery}
                      onChange={(e) => setAcQuery(e.target.value)}
                      placeholder={translate('Search A-10, Su-25, F-5, Tornado, J-16, F-35...')}
                      className="w-full pl-7 pr-6 py-1 rounded border text-[11px] outline-none"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
                    />
                    {acQuery && <button onClick={() => setAcQuery('')} className="absolute right-1.5 top-1.5 cursor-pointer" style={{ color: 'var(--muted)' }}><X className="w-3.5 h-3.5" /></button>}
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {NATIONS.map((n) => (
                      <button
                        key={n.id}
                        onClick={() => setAcNation(n.id)}
                        className="px-1.5 py-0.5 rounded text-[9px] font-bold uppercase border cursor-pointer"
                        style={{
                          backgroundColor: acNation === n.id ? 'var(--accent-soft)' : 'var(--surface)',
                          borderColor: acNation === n.id ? 'var(--accent)' : 'var(--border)',
                          color: acNation === n.id ? 'var(--accent)' : 'var(--muted)',
                        }}
                      >
                        {n.id === 'all' ? translate('All') : n.label}
                      </button>
                    ))}
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {BR_BRACKETS.map((b) => (
                      <button
                        key={b.id}
                        onClick={() => setAcBracket(b.id)}
                        className="px-1.5 py-0.5 rounded text-[9px] font-mono-tac font-bold border cursor-pointer"
                        style={{
                          backgroundColor: acBracket === b.id ? 'rgba(245,158,11,0.16)' : 'var(--surface)',
                          borderColor: acBracket === b.id ? '#f59e0b' : 'var(--border)',
                          color: acBracket === b.id ? '#fcd34d' : 'var(--muted)',
                        }}
                      >
                        {b.id === 'all' ? translate('All 9.7+') : b.label}
                      </button>
                    ))}
                  </div>
                  <div className="max-h-48 overflow-y-auto space-y-1">
                    {filteredAircraft.slice(0, 80).map((ac) => (
                      <button
                        key={ac.id}
                        onClick={() => { selectAircraft(ac.id, 'auto'); setPickerOpen(false); }}
                        className="w-full text-left p-1.5 rounded border cursor-pointer hover:brightness-110"
                        style={{
                          backgroundColor: ac.id === ui.selectedAircraftId ? 'var(--accent-soft)' : 'var(--surface)',
                          borderColor: ac.id === ui.selectedAircraftId ? 'var(--accent)' : 'var(--border)',
                        }}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-bold text-[11px] truncate"><span className="text-[9px] text-cyan-400 uppercase mr-1">{ac.nation.slice(0, 3)}</span>{ac.name}</span>
                          <span className="font-mono-tac text-[10px] font-bold text-amber-300 shrink-0">{ac.br.toFixed(1)}</span>
                        </div>
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>

            {/* External-AI Route Card (Empty Gate vs Published Plan) */}
            {!plan ? (
              <div
                className="p-3 rounded-lg border space-y-2.5"
                style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)' }}
              >
                <SectionHeader
                  icon={<Cpu className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />}
                  title={translate('AI Route')}
                  tipTitle={translate('External AI Required for Routing')}
                  tip={
                    <>
                      {translate('Built-in heuristic route generation is disabled. Tactical routes are authored by an external AI with deep War Thunder knowledge (Antigravity, Claude Code, or Codex) using MCP tool')}{' '}
                      <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>map_publish_route</code>{' '}
                      {translate('after auditing terrain ridges & SAM LOS.')}
                    </>
                  }
                />
                <div className="text-[11px]" style={{ color: 'var(--muted)' }}>
                  No active route
                </div>

                <div className="flex gap-2">
                  <button
                    onClick={handleCopyBriefPrompt}
                    className="flex-1 py-1.5 rounded-md font-bold text-[11px] flex items-center justify-center gap-1.5 cursor-pointer hover:brightness-110"
                    style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
                  >
                    {copiedPrompt ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
                    <span>{copiedPrompt ? translate('Copied Prompt!') : translate('Copy Briefing Prompt')}</span>
                  </button>
                  <button
                    onClick={() => openMcpModal('mcp')}
                    className="px-3 py-1.5 rounded-md border font-bold text-[11px] flex items-center gap-1 cursor-pointer hover:brightness-110"
                    style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
                  >
                    <McpLinkIcon className="w-3.5 h-3.5 text-cyan-400" />
                    <span>MCP</span>
                  </button>
                </div>

                {ui.mcpLog.length > 0 && (
                  <div className="pt-2 border-t text-[10px] font-mono-tac space-y-1" style={{ borderColor: 'var(--hairline)', color: 'var(--muted)' }}>
                    <div className="uppercase font-bold text-[9px]">{translate('Recent MCP Activity')}</div>
                    {ui.mcpLog.slice(0, 3).map((ev, i) => (
                      <div key={i} className="truncate"><span style={{ color: 'var(--tone-cyan)' }}>{ev.tool}</span> · {ev.summary}</div>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <div
                className="p-3 rounded-lg border space-y-2.5"
                style={{ backgroundColor: 'var(--surface)', borderColor: '#10b981' }}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[9px] font-bold uppercase mb-1">
                      <Cpu className="w-2.5 h-2.5" />
                      <span>{plan.author || translate('External AI · MCP')}</span>
                    </div>
                    <div className="font-bold text-sm text-cyan-200">{plan.title}</div>
                    {plan.summary && <div className="text-[11px] mt-0.5" style={{ color: 'var(--muted)' }}>{plan.summary}</div>}
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    <button
                      onClick={() => toggleLayer('route')}
                      className="p-1.5 rounded border cursor-pointer"
                      style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: ui.layers.route === false ? 'var(--muted)' : 'var(--accent)' }}
                    >
                      {ui.layers.route === false ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                    </button>
                    <button
                      onClick={() => clearPlan()}
                      className="p-1.5 rounded border cursor-pointer hover:text-red-400"
                      style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)', color: 'var(--muted)' }}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>

                <div className="flex flex-wrap gap-1 text-[10px] font-mono-tac">
                  {plan.aircraftName && <span className="px-1.5 py-0.5 rounded bg-cyan-500/15 border border-cyan-500/30 text-cyan-200 font-bold">{plan.aircraftName}{plan.aircraftBr ? ` (${plan.aircraftBr.toFixed(1)})` : ''}</span>}
                  {plan.loadoutLabel && <span className="px-1.5 py-0.5 rounded bg-slate-800 text-slate-200">{plan.loadoutLabel}</span>}
                  <span className="px-1.5 py-0.5 rounded bg-slate-800 text-slate-300">{Math.round(plan.recAltM)}m · {Math.round(plan.recSpeedKmh)} km/h</span>
                  {plan.suitability && (
                    <span className="px-1.5 py-0.5 rounded border font-bold uppercase" style={{ backgroundColor: suitabilityBadge(plan.suitability).bg, borderColor: suitabilityBadge(plan.suitability).border, color: suitabilityBadge(plan.suitability).text }}>
                      {suitabilityBadge(plan.suitability).label}
                    </span>
                  )}
                </div>

                {/* Deterministic Physics Audit */}
                <div className="grid grid-cols-3 gap-1.5 text-[10px] font-mono-tac">
                  <div className="p-1.5 rounded border text-center" style={{ backgroundColor: plan.audit.shoradCrossings === 0 ? 'rgba(52,211,153,0.14)' : 'rgba(239,68,68,0.14)', borderColor: plan.audit.shoradCrossings === 0 ? '#34d399' : '#ef4444', color: plan.audit.shoradCrossings === 0 ? '#6ee7b7' : '#fca5a5' }}>
                    <div className="font-bold">{plan.audit.shoradCrossings} SHORAD</div>
                    <div className="opacity-80">{translate('Crossings')}</div>
                  </div>
                  <div className="p-1.5 rounded border text-center" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                    <div className="font-bold">{plan.audit.terrainMaskedPct.toFixed(0)}%</div>
                    <div style={{ color: 'var(--muted)' }}>{translate('Masked')}</div>
                  </div>
                  <div className="p-1.5 rounded border text-center" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                    <div className="font-bold">{plan.audit.minSamClearKm.toFixed(1)} km</div>
                    <div style={{ color: 'var(--muted)' }}>{translate('Min Clear')}</div>
                  </div>
                </div>

                {plan.audit.warnings?.map((w, i) => (
                  <div key={i} className="flex items-start gap-1.5 p-1.5 rounded text-[11px] bg-amber-500/10 border border-amber-500/30 text-amber-200">
                    <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                    <span>{w}</span>
                  </div>
                ))}

                <div className="space-y-1">
                  <div className="text-[10px] font-bold uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                    <span>{translate('Waypoints (')}{plan.waypoints.length}) · {plan.totalDistKm.toFixed(1)} km · TOF {Math.round(plan.missileTofSec)}s</span>
                    <InfoTip
                      title="Physics Audit"
                      content="SHORAD Crossings counts legs exposed to short-range AA. Masked % measures terrain occlusion along the route. Min Clear is the closest unmasked approach to any live enemy SAM."
                    />
                  </div>
                  <div className="space-y-1 max-h-48 overflow-y-auto">
                    {plan.waypoints.map((wp) => (
                      <button
                        key={wp.index}
                        onClick={() => focusMap(wp.x, wp.z, Math.max(3, ui.camera.zoom))}
                        className="w-full text-left p-1.5 rounded border flex items-center justify-between gap-2 cursor-pointer hover:brightness-110"
                        style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                      >
                        <div className="min-w-0">
                          <div className="font-semibold truncate">{wp.index}. {wp.name} <span className="text-[9px] uppercase text-cyan-400">[{wp.phase}]</span></div>
                          <div className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>{wp.grid} · HDG {Math.round(wp.hdgDeg)}° · {wp.legKm.toFixed(1)} km</div>
                        </div>
                        <div className="text-right font-mono-tac shrink-0">
                          <div className="font-bold">{Math.round(wp.altM)}m</div>
                          <div className="text-[9px]" style={{ color: 'var(--muted)' }}>SAM {wp.minSamKm.toFixed(1)}k</div>
                        </div>
                      </button>
                    ))}
                  </div>
                </div>

                {plan.steps && plan.steps.length > 0 && (
                  <div className="space-y-1">
                    <div className="text-[10px] font-bold uppercase tracking-wider flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                      <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
                      <span>{translate('AI Cockpit Checklist')}</span>
                    </div>
                    <ol className="space-y-1 text-[11px] list-decimal list-inside">
                      {plan.steps.map((st, idx) => <li key={idx} className="leading-snug">{st}</li>)}
                    </ol>
                  </div>
                )}
              </div>
            )}

            <AgentWidgetDock />
          </>
        )}

        {/* === TAB 3: LAYERS === */}
        {tab === 'layers' && <LayerManager />}

        {/* === TAB 4: SPECS (Ground/SAM/Ship + 302-Jet Aircraft DB) === */}
        {tab === 'specs' && (
          <div className="space-y-2.5">
            <div className="grid grid-cols-2 gap-1 text-[11px]">
              <button
                onClick={() => setSpecsMode('units')}
                className="py-1.5 rounded border font-bold cursor-pointer"
                style={{
                  backgroundColor: specsMode === 'units' ? 'var(--accent-soft)' : 'var(--surface)',
                  borderColor: specsMode === 'units' ? 'var(--accent)' : 'var(--border)',
                  color: specsMode === 'units' ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {translate('SAM / Ship Specs')}
              </button>
              <button
                onClick={() => setSpecsMode('aircraft')}
                className="py-1.5 rounded border font-bold cursor-pointer"
                style={{
                  backgroundColor: specsMode === 'aircraft' ? 'var(--accent-soft)' : 'var(--surface)',
                  borderColor: specsMode === 'aircraft' ? 'var(--accent)' : 'var(--border)',
                  color: specsMode === 'aircraft' ? 'var(--accent)' : 'var(--muted)',
                }}
              >
                {translate('Aircraft (')}{aircraftCatalog.length})
              </button>
            </div>

            <input
              type="text"
              value={specFilter}
              onChange={(e) => setSpecFilter(e.target.value)}
              placeholder={specsMode === 'units' ? translate('Filter SAMs/ships (pantsir, samp, halsey)...') : translate('Filter jets (F-16, Su-30, A-10, J-16)...')}
              className="w-full px-2.5 py-1.5 rounded border text-xs outline-none"
              style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)', color: 'var(--text)' }}
            />

            {specsMode === 'units' ? (
              <div className="space-y-1.5">
                {specEntries.slice(0, 60).map((sp) => (
                  <div key={sp.unit_class} className="p-2 rounded border space-y-1" style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}>
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-bold truncate">{sp.display_name || sp.unit_class}</span>
                      <span className="text-[10px] font-mono-tac px-1 rounded" style={{ backgroundColor: 'var(--panel)', color: 'var(--accent)' }}>{sp.unit_type}</span>
                    </div>
                    <div className="grid grid-cols-3 gap-1 text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                      <div>{translate('Nom:')} <b style={{ color: 'var(--text)' }}>{(sp.nominal_range_m / 1000).toFixed(0)}k</b></div>
                      <div>{translate('Max:')} <b style={{ color: 'var(--text)' }}>{(sp.max_range_m / 1000).toFixed(0)}k</b></div>
                      <div>{translate('Spd:')} <b style={{ color: 'var(--text)' }}>{Math.round(sp.max_speed_kph)}</b></div>
                      <div>{translate('Ch:')} <b style={{ color: 'var(--text)' }}>{sp.target_channels ?? '-'}</b></div>
                      <div>{translate('Rld:')} <b style={{ color: 'var(--text)' }}>{sp.reload_seconds.toFixed(1)}s</b></div>
                      <div>{translate('Ammo:')} <b style={{ color: 'var(--text)' }}>{sp.ammo_count}</b></div>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <div className="space-y-1.5">
                {aircraftCatalog
                  .filter((a) => !specFilter.trim() || `${a.name} ${a.id} ${a.nation}`.toLowerCase().includes(specFilter.toLowerCase()))
                  .slice(0, 80)
                  .map((ac) => (
                    <button
                      key={ac.id}
                      onClick={() => { selectAircraft(ac.id, 'auto'); setInspectorTab('ai'); }}
                      className="w-full text-left p-2 rounded border space-y-1 cursor-pointer hover:brightness-110"
                      style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-bold truncate"><span className="text-[9px] text-cyan-400 uppercase mr-1">{ac.nation.slice(0, 3)}</span>{ac.name}</span>
                        <span className="font-mono-tac text-[10px] font-bold text-amber-300 shrink-0">BR {ac.br.toFixed(1)}</span>
                      </div>
                      <div className="text-[9px] font-mono-tac truncate" style={{ color: 'var(--muted)' }}>
                        {ac.roleClass} · {Math.round(ac.maxSpeedKmh)} km/h · {ac.weapons.slice(0, 3).map((w) => `${w.maxCount}× ${w.examples?.[0] || w.kind}`).join(', ')}
                      </div>
                    </button>
                  ))}
              </div>
            )}
          </div>
        )}
      </div>
    </aside>
    </>
  );
};
