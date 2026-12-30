import React from 'react';
import { Eye, EyeOff, Layers, Radio, Trash2 } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { LayerToggles } from '../types';
import { InfoTip, SectionHeader, ToggleSwitch } from './ui/InfoTip';
import { TacIntelIcon } from './ui/TacIcons';

const BUILTIN_LAYERS: { key: keyof LayerToggles; label: string }[] = [
  { key: 'wtImg', label: 'Base Map' },
  { key: 'topo', label: 'Topo Contours' },
  { key: 'roads', label: 'Roads' },
  { key: 'grid', label: 'Grid' },
  { key: 'route', label: 'AI Route' },
  { key: 'sams', label: 'Enemy SAMs' },
  { key: 'rings', label: 'Threat Rings' },
  { key: 'padSplash', label: '65m Splash' },
  { key: 'bases', label: 'Bases & ASM' },
  { key: 'aew', label: 'AEW Radars' },
  { key: 'ships', label: 'Ships' },
  { key: 'convoys', label: 'Convoys' },
  { key: 'friendly', label: 'Friendly' },
  { key: 'live8111', label: 'Live 8111' },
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
            <span className="font-bold text-[11.5px] truncate">Threat LOS</span>
            <InfoTip
              title="Terrain-Masked Threat LOS"
              content="Computes 16-bit elevation line-of-sight masking across enemy SAM and ship envelopes at the chosen flight altitude (100m NOE, 1.5km Pop-Up, 9km Stand-Off)."
            />
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {loadingLos && (
              <span className="text-[10px] font-mono-tac animate-pulse" style={{ color: 'var(--accent)' }}>
                CALC…
              </span>
            )}
            <ToggleSwitch
              checked={Boolean(layers.los)}
              onChange={(next) => toggleLayer('los', next)}
              label="Toggle Threat LOS"
            />
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex justify-between text-[10.5px]" style={{ color: 'var(--muted)' }}>
            <span>Altitude</span>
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
            <span>100m</span>
            <span>1.5km</span>
            <span>9km</span>
          </div>
        </div>

        <div className="space-y-1">
          <div className="flex justify-between text-[10.5px]" style={{ color: 'var(--muted)' }}>
            <span>Topo Opacity</span>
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
          title="Agent Overlays"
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
                Clear
              </button>
            ) : (
              <span className="text-[9.5px] font-mono-tac" style={{ color: 'var(--muted)' }}>
                MCP
              </span>
            )
          }
        />

        {agentLayers.length === 0 ? (
          <div className="py-1 text-[11px]" style={{ color: 'var(--muted)' }}>
            None active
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
                      {l.shapes?.length ?? 0}
                    </span>
                    <button
                      onClick={() => removeCustomLayer(l.id)}
                      title="Delete layer"
                      className="p-0.5 rounded hover:text-rose-400 cursor-pointer"
                      style={{ color: 'var(--muted)' }}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
                <div className="flex items-center gap-2">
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
          title="Tactical Layers"
        />
        <div className="space-y-0.5 pt-0.5">
          {BUILTIN_LAYERS.map((item) => {
            const on = Boolean(layers[item.key]);
            return (
              <div
                key={item.key}
                onClick={() => toggleLayer(item.key)}
                className="flex items-center justify-between py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
              >
                <span style={{ color: on ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
                <ToggleSwitch
                  size="xs"
                  checked={on}
                  onChange={(next) => toggleLayer(item.key, next)}
                  label={item.label}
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
          title="Live 8111"
          tipTitle="Live 8111 Symbology"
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
              { key: 'liveAutoSync', label: 'Auto-Sync Map', val: layers.liveAutoSync !== false, accent: 'emerald' as const },
              { key: 'liveFollowPlayer', label: 'Follow Ownship (F)', val: Boolean(layers.liveFollowPlayer), accent: 'emerald' as const },
              { key: 'liveOwnshipRings', label: 'Ownship Rings', val: layers.liveOwnshipRings !== false, accent: 'cyan' as const },
              { key: 'liveShowVectors', label: 'Air Vectors', val: layers.liveShowVectors !== false, accent: 'cyan' as const },
            ] as const
          ).map((item) => (
            <div
              key={item.key}
              onClick={() => toggleLayer(item.key, !item.val)}
              className="flex items-center justify-between py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
            >
              <span style={{ color: item.val ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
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
            <span>Vector Length</span>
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
            Categories
          </div>
          {(
            [
              { key: 'liveShowAA', label: 'AA / SAM', val: layers.liveShowAA !== false },
              { key: 'liveShowWarehouses', label: 'Warehouses', val: layers.liveShowWarehouses !== false },
              { key: 'liveShowStrongholds', label: 'Strongholds', val: layers.liveShowStrongholds !== false },
              { key: 'liveShowShips', label: 'Ships', val: layers.liveShowShips !== false },
              { key: 'liveShowArmor', label: 'Armor & Convoys', val: layers.liveShowArmor !== false },
              { key: 'liveShowFriendlyGround', label: 'Friendly Ground', val: Boolean(layers.liveShowFriendlyGround) },
            ] as const
          ).map((item) => (
            <div
              key={item.key}
              onClick={() => toggleLayer(item.key, !item.val)}
              className="flex items-center justify-between py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer select-none"
            >
              <span style={{ color: item.val ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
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
            Hostile Air Icon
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
            Hostile Air Color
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
