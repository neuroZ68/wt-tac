import { translate, type Message } from '../i18n';
import React from 'react';
import { Eye, EyeOff, Layers, Radio, Trash2 } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { LayerToggles } from '../types';
import { InfoTip, SectionHeader, ToggleSwitch } from './ui/InfoTip';
import { TacIntelIcon } from './ui/TacIcons';

const BUILTIN_LAYERS: { key: keyof LayerToggles; label: Message }[] = [
  { key: 'wtImg', label: '4K Base Map' },
  { key: 'topo', label: '4K Topo Contours' },
  { key: 'roads', label: 'Vector Road Network' },
  { key: 'grid', label: '8×8 Grid & Keypads' },
  { key: 'route', label: 'External AI Route Plan' },
  { key: 'sams', label: 'Enemy SAM Batteries' },
  { key: 'rings', label: 'SAM Threat Rings (12km / LR)' },
  { key: 'padSplash', label: '65m Munition Splash Guide' },
  { key: 'bases', label: 'Bases / Depots / Coastal ASM' },
  { key: 'aew', label: 'AEW Radars (TPS-59 / 55J6)' },
  { key: 'ships', label: 'Naval Ships & Patrol Routes' },
  { key: 'convoys', label: 'Convoy Lanes' },
  { key: 'friendly', label: 'Friendly SAMs & Assets' },
  { key: 'live8111', label: 'Live 8111 Telemetry Overlay' },
];

export const LayerManager: React.FC = () => {
  const layers = useTacStore((s) => s.ui.layers);
  const customLayers = useTacStore((s) => s.ui.customLayers);
  const loadingLos = useTacStore((s) => s.loadingLos);
  const toggleLayer = useTacStore((s) => s.toggleLayer);
  const toggleCustomLayer = useTacStore((s) => s.toggleCustomLayer);
  const removeCustomLayer = useTacStore((s) => s.removeCustomLayer);
  const clearAllCustomLayers = useTacStore((s) => s.clearAllCustomLayers);

  const agentLayers = Object.values(customLayers).sort((a, b) => (b.zIndex ?? 0) - (a.zIndex ?? 0));

  return (
    <div className="space-y-3 text-xs">
      {/* Terrain-Masked Threat LOS */}
      <div
        className="p-3 rounded-lg border space-y-2.5"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <span className="font-bold text-[11.5px] truncate">{translate('Threat LOS')}</span>
            <InfoTip
              title={translate('Terrain-Masked Threat LOS')}
              content="Computes 16-bit elevation line-of-sight masking across enemy SAM and ship envelopes at the chosen flight altitude (100m NOE, 1.5km Pop-Up, 9km Stand-Off)."
            />
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {loadingLos && (
              <span className="text-[10px] font-mono-tac animate-pulse" style={{ color: 'var(--accent)' }}>
                {translate('COMPUTING...')}
              </span>
            )}
            <ToggleSwitch
              checked={Boolean(layers.los)}
              onChange={(next) => toggleLayer('los', next)}
              label={translate('Toggle Terrain-Masked Threat LOS (L)')}
            />
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex justify-between text-[10.5px]" style={{ color: 'var(--muted)' }}>
            <span>{translate('Flight Altitude')}</span>
            <span className="font-mono-tac font-bold" style={{ color: 'var(--text)' }}>
              {Math.round(layers.losAltM)} m
            </span>
          </div>
          <input
            type="range"
            min={100}
            max={9000}
            step={100}
            value={layers.losAltM}
            onChange={(e) => toggleLayer('losAltM', Number(e.target.value))}
            className="w-full cursor-pointer"
          />
          <div className="flex justify-between text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
            <span>{translate('100m NOE')}</span>
            <span>{translate('1.5km Pop-Up')}</span>
            <span>{translate('9km Stand-Off')}</span>
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex justify-between text-[10.5px]" style={{ color: 'var(--muted)' }}>
            <span>{translate('Topo Contour Opacity')}</span>
            <span className="font-mono-tac font-bold" style={{ color: 'var(--text)' }}>
              {Math.round(layers.topoAlpha * 100)}%
            </span>
          </div>
          <input
            type="range"
            min={0}
            max={1}
            step={0.05}
            value={layers.topoAlpha}
            onChange={(e) => toggleLayer('topoAlpha', Number(e.target.value))}
            className="w-full cursor-pointer"
          />
        </div>
      </div>

      {/* Agent-Created Custom Layers */}
      <div
        className="p-3 rounded-lg border space-y-2"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <SectionHeader
          icon={<TacIntelIcon className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />}
          title={translate('Agent Overlays (').replace(/\s*\($/, '')}
          count={agentLayers.length}
          tipTitle="MCP Agent Overlays"
          tip={
            <>
              External AIs push tactical vectors, heatmaps, or cones live via{' '}
              <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>map_upsert_layer</code>.
            </>
          }
          right={
            agentLayers.length > 0 ? (
              <button
                onClick={() => clearAllCustomLayers()}
                className="text-[10px] text-rose-400 hover:underline cursor-pointer font-semibold"
              >
                {translate('Clear All')}
              </button>
            ) : (
              <span className="text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                {translate('MCP Live')}
              </span>
            )
          }
        />

        {agentLayers.length === 0 ? (
          <div className="py-1 text-[11px]" style={{ color: 'var(--muted)' }}>
            {translate('No active MCP agent layers. Agents can push vectors, heatmaps, or cones via')}{' '}
            <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>map_upsert_layer</code>.
          </div>
        ) : (
          <div className="space-y-1.5">
            {agentLayers.map((l) => (
              <div
                key={l.id}
                className="p-2 rounded border space-y-1.5"
                style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
              >
                <div className="flex items-center justify-between gap-2">
                  <button
                    onClick={() => toggleCustomLayer(l.id)}
                    className="flex items-center gap-1.5 font-semibold text-left truncate cursor-pointer"
                    style={{ color: l.visible ? 'var(--text)' : 'var(--muted)' }}
                  >
                    {l.visible ? (
                      <Eye className="w-3.5 h-3.5 shrink-0" style={{ color: 'var(--accent)' }} />
                    ) : (
                      <EyeOff className="w-3.5 h-3.5 shrink-0" />
                    )}
                    <span className="truncate">{l.name}</span>
                  </button>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <span className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                      {l.shapes?.length ?? 0} {translate('shp')}
                    </span>
                    <button
                      onClick={() => removeCustomLayer(l.id)}
                      title={translate('Delete Agent Layer')}
                      className="p-0.5 rounded hover:text-rose-400 cursor-pointer"
                      style={{ color: 'var(--muted)' }}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-[10px] w-12" style={{ color: 'var(--muted)' }}>
                    {translate('Opacity')}
                  </span>
                  <input
                    type="range"
                    min={0}
                    max={1}
                    step={0.05}
                    value={l.opacity ?? 1}
                    onChange={(e) => toggleCustomLayer(l.id, l.visible, Number(e.target.value))}
                    className="flex-1 cursor-pointer"
                  />
                  <span className="text-[10px] font-mono-tac w-8 text-right" style={{ color: 'var(--muted)' }}>
                    {Math.round((l.opacity ?? 1) * 100)}%
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Built-in Tactical Layers */}
      <div
        className="p-3 rounded-lg border space-y-1.5"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <SectionHeader
          icon={<Layers className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />}
          title={translate('Built-In Tactical Layers')}
        />
        <div className="space-y-0.5 pt-0.5">
          {BUILTIN_LAYERS.map((item) => {
            const on = Boolean(layers[item.key]);
            const label = translate(item.label);
            return (
              <div
                key={item.key}
                onClick={() => toggleLayer(item.key)}
                className="flex items-center justify-between gap-2 py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
              >
                <span className="truncate" style={{ color: on ? 'var(--text)' : 'var(--muted)' }}>{label}</span>
                <ToggleSwitch
                  size="xs"
                  checked={on}
                  onChange={(next) => toggleLayer(item.key, next)}
                  label={label}
                />
              </div>
            );
          })}
        </div>
      </div>

      {/* Live 8111 Symbology & Movement Vectors (MCP-Controlled) */}
      <div
        className="p-3 rounded-lg border space-y-2.5"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <SectionHeader
          icon={<Radio className="w-3.5 h-3.5 text-emerald-400" />}
          title={translate('Live 8111 Symbology')}
          tipTitle={translate('Live 8111 Symbology')}
          tip="Controls live War Thunder Port 8111 map auto-sync, aircraft heading vectors, target category filters, and hostile air icon styling (also customizable via MCP)."
          right={
            <span className="text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
              MCP
            </span>
          }
        />

        <div className="space-y-0.5">
          {(
            [
              { key: 'liveAutoSync', label: translate('Auto-Sync Map / Mirror / Team'), val: layers.liveAutoSync !== false, accent: 'emerald' as const },
              { key: 'liveFollowPlayer', label: translate('Follow Ownship Camera (F)'), val: Boolean(layers.liveFollowPlayer), accent: 'emerald' as const },
              { key: 'liveOwnshipRings', label: translate('Ownship 10 / 20 / 40 km Rings'), val: layers.liveOwnshipRings !== false, accent: 'cyan' as const },
              { key: 'liveShowVectors', label: translate('Aircraft Movement Vectors'), val: layers.liveShowVectors !== false, accent: 'cyan' as const },
            ] as const
          ).map((item) => (
            <div
              key={item.key}
              onClick={() => toggleLayer(item.key, !item.val)}
              className="flex items-center justify-between gap-2 py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
            >
              <span className="truncate" style={{ color: item.val ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
              <ToggleSwitch
                size="xs"
                accent={item.accent}
                checked={item.val}
                onChange={(next) => toggleLayer(item.key, next)}
                label={item.label}
              />
            </div>
          ))}
        </div>

        <div className="space-y-1 px-1">
          <div className="flex justify-between text-[10.5px]" style={{ color: 'var(--muted)' }}>
            <span>{translate('Vector Length')}</span>
            <span className="font-mono-tac font-bold" style={{ color: 'var(--text)' }}>
              {Math.round(layers.liveVectorLenPx ?? 38)} px
            </span>
          </div>
          <input
            type="range"
            min={16}
            max={80}
            step={2}
            value={layers.liveVectorLenPx ?? 38}
            onChange={(e) => toggleLayer('liveVectorLenPx', Number(e.target.value))}
            className="w-full cursor-pointer"
          />
        </div>

        <div className="pt-2 border-t space-y-0.5" style={{ borderColor: 'var(--hairline)' }}>
          <div className="text-[10px] uppercase tracking-wider font-bold px-1 mb-1" style={{ color: 'var(--muted)' }}>
            {translate('Live Target Categories')}
          </div>
          {(
            [
              { key: 'liveShowAA', label: translate('AA / SAM Sites & Radars'), val: layers.liveShowAA !== false },
              { key: 'liveShowWarehouses', label: translate('Warehouses (Fuel / Ammo / Tank)'), val: layers.liveShowWarehouses !== false },
              { key: 'liveShowStrongholds', label: translate('Strongholds & Bomb Bases'), val: layers.liveShowStrongholds !== false },
              { key: 'liveShowShips', label: translate('Warships & Carriers'), val: layers.liveShowShips !== false },
              { key: 'liveShowArmor', label: translate('Armor, Artillery & Convoys'), val: layers.liveShowArmor !== false },
              { key: 'liveShowFriendlyGround', label: translate('Show Friendly Ground Units'), val: Boolean(layers.liveShowFriendlyGround) },
            ] as const
          ).map((item) => (
            <div
              key={item.key}
              onClick={() => toggleLayer(item.key, !item.val)}
              className="flex items-center justify-between gap-2 py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
            >
              <span className="truncate" style={{ color: item.val ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
              <ToggleSwitch
                size="xs"
                checked={item.val}
                onChange={(next) => toggleLayer(item.key, next)}
                label={item.label}
              />
            </div>
          ))}
        </div>

        <div className="space-y-1.5 px-1">
          <div className="text-[10.5px]" style={{ color: 'var(--muted)' }}>
            {translate('Enemy Aircraft Shape')}
          </div>
          <div className="grid grid-cols-4 gap-1">
            {(['jet', 'chevron', 'triangle', 'diamond'] as const).map((shape) => {
              const active = (layers.liveEnemyAirShape || 'jet') === shape;
              return (
                <button
                  key={shape}
                  onClick={() => toggleLayer('liveEnemyAirShape', shape)}
                  className="py-1 rounded border text-[10px] font-bold capitalize cursor-pointer"
                  style={{
                    backgroundColor: active ? 'var(--accent-soft)' : 'var(--panel)',
                    borderColor: active ? 'var(--accent)' : 'var(--border)',
                    color: active ? 'var(--accent)' : 'var(--muted)',
                  }}
                >
                  {shape}
                </button>
              );
            })}
          </div>
        </div>

        <div className="space-y-1.5 px-1">
          <div className="text-[10.5px]" style={{ color: 'var(--muted)' }}>
            {translate('Enemy Aircraft Color')}
          </div>
          <div className="flex items-center gap-2">
            {['#ff2e97', '#f43f5e', '#facc15', '#e879f9'].map((hex) => {
              const active = (layers.liveEnemyAirColor || '#ff2e97').toLowerCase() === hex;
              return (
                <button
                  key={hex}
                  onClick={() => toggleLayer('liveEnemyAirColor', hex)}
                  title={hex}
                  className="w-5 h-5 rounded-full cursor-pointer transition"
                  style={{
                    backgroundColor: hex,
                    border: active ? '2px solid #ffffff' : '1px solid rgba(255,255,255,0.25)',
                    boxShadow: active ? `0 0 8px ${hex}` : 'none',
                  }}
                />
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
};
