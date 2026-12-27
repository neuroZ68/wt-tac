import { translate, type Message } from '../i18n';
import React from 'react';
import { Eye, EyeOff, Layers, Radio, Sparkles, Trash2 } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { LayerToggles } from '../types';

const BUILTIN_LAYERS: { key: keyof LayerToggles; label: Message; badge?: string }[] = [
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
    <div className="space-y-4 text-xs">
      {/* Terrain-Masked Threat LOS */}
      <div
        className="p-3 rounded-lg border space-y-2.5"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <div className="flex items-center justify-between">
          <label className="flex items-center gap-2 font-bold cursor-pointer">
            <input
              type="checkbox"
              checked={layers.los}
              onChange={() => toggleLayer('los')}
              className="accent-cyan-400"
            />
            <span>{translate('Terrain-Masked Threat LOS')}</span>
          </label>
          {loadingLos && (
            <span className="text-[10px] font-mono-tac" style={{ color: 'var(--accent)' }}>
              {translate('COMPUTING...')}
            </span>
          )}
        </div>

        <div>
          <div className="flex justify-between text-[11px] mb-1" style={{ color: 'var(--muted)' }}>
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
            className="w-full accent-cyan-400 cursor-pointer"
          />
          <div className="flex justify-between text-[10px] mt-1" style={{ color: 'var(--muted)' }}>
            <span>{translate('100m NOE')}</span>
            <span>{translate('1.5km Pop-Up')}</span>
            <span>{translate('9km Stand-Off')}</span>
          </div>
        </div>

        <div>
          <div className="flex justify-between text-[11px] mb-1" style={{ color: 'var(--muted)' }}>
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
            className="w-full accent-cyan-400 cursor-pointer"
          />
        </div>
      </div>

      {/* Agent-Created Custom Layers */}
      <div
        className="p-3 rounded-lg border space-y-2"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 font-bold uppercase tracking-wider text-[11px]">
            <Sparkles className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />
            <span>{translate('Agent Overlays (')}{agentLayers.length})</span>
          </div>
          <div className="flex items-center gap-2">
            {agentLayers.length > 0 && (
              <button
                onClick={() => clearAllCustomLayers()}
                className="text-[10px] text-rose-400 hover:underline cursor-pointer font-semibold"
              >
                {translate('Clear All')}
              </button>
            )}
            <span className="text-[10px]" style={{ color: 'var(--muted)' }}>
              {translate('MCP Live')}
            </span>
          </div>
        </div>

        {agentLayers.length === 0 ? (
          <div className="py-2 text-[11px]" style={{ color: 'var(--muted)' }}>
            {translate('No active MCP agent layers. Agents can push vectors, heatmaps, or cones via')}{' '}
            <code className="font-mono-tac">map_upsert_layer</code>.
          </div>
        ) : (
          <div className="space-y-2">
            {agentLayers.map((l) => (
              <div
                key={l.id}
                className="p-2 rounded border space-y-1.5"
                style={{ backgroundColor: 'var(--surface-2)', borderColor: 'var(--border)' }}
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
                      className="p-1 rounded hover:text-red-400 cursor-pointer"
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
                    className="flex-1 accent-cyan-400 cursor-pointer"
                  />
                  <span className="text-[10px] font-mono-tac w-8 text-right">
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
        <div className="flex items-center gap-1.5 font-bold uppercase tracking-wider text-[11px] mb-2">
          <Layers className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />
          <span>{translate('Built-In Tactical Layers')}</span>
        </div>
        {BUILTIN_LAYERS.map((item) => (
          <label
            key={item.key}
            className="flex items-center justify-between py-1 px-1.5 rounded hover:bg-white/5 cursor-pointer"
          >
            <span>{translate(item.label)}</span>
            <input
              type="checkbox"
              checked={Boolean(layers[item.key])}
              onChange={() => toggleLayer(item.key)}
              className="accent-cyan-400 cursor-pointer"
            />
          </label>
        ))}
      </div>

      {/* Live 8111 Symbology & Movement Vectors (MCP-Controlled) */}
      <div
        className="p-3 rounded-lg border space-y-2.5"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5 font-bold uppercase tracking-wider text-[11px]">
            <Radio className="w-3.5 h-3.5 text-emerald-400" />
            <span>{translate('Live 8111 Symbology')}</span>
          </div>
          <span className="text-[10px] font-mono-tac" style={{ color: 'var(--muted)' }}>
            MCP
          </span>
        </div>

        <label className="flex items-center justify-between py-0.5 px-1 rounded hover:bg-white/5 cursor-pointer">
          <span>{translate('Auto-Sync Map / Mirror / Team')}</span>
          <input
            type="checkbox"
            checked={layers.liveAutoSync !== false}
            onChange={() => toggleLayer('liveAutoSync', layers.liveAutoSync === false)}
            className="accent-emerald-400 cursor-pointer"
          />
        </label>

        <label className="flex items-center justify-between py-0.5 px-1 rounded hover:bg-white/5 cursor-pointer">
          <span>{translate('Follow Ownship Camera (F)')}</span>
          <input
            type="checkbox"
            checked={Boolean(layers.liveFollowPlayer)}
            onChange={() => toggleLayer('liveFollowPlayer', !layers.liveFollowPlayer)}
            className="accent-emerald-400 cursor-pointer"
          />
        </label>

        <label className="flex items-center justify-between py-0.5 px-1 rounded hover:bg-white/5 cursor-pointer">
          <span>{translate('Ownship 10 / 20 / 40 km Rings')}</span>
          <input
            type="checkbox"
            checked={layers.liveOwnshipRings !== false}
            onChange={() => toggleLayer('liveOwnshipRings', layers.liveOwnshipRings === false)}
            className="accent-cyan-400 cursor-pointer"
          />
        </label>

        <label className="flex items-center justify-between py-0.5 px-1 rounded hover:bg-white/5 cursor-pointer">
          <span>{translate('Aircraft Movement Vectors')}</span>
          <input
            type="checkbox"
            checked={layers.liveShowVectors !== false}
            onChange={() => toggleLayer('liveShowVectors', layers.liveShowVectors === false)}
            className="accent-cyan-400 cursor-pointer"
          />
        </label>

        <div>
          <div className="flex justify-between text-[11px] mb-1" style={{ color: 'var(--muted)' }}>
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
            className="w-full accent-cyan-400 cursor-pointer"
          />
        </div>

        <div className="pt-1 border-t space-y-1" style={{ borderColor: 'var(--border)' }}>
          <div className="text-[10px] uppercase tracking-wider font-bold" style={{ color: 'var(--muted)' }}>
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
            <label key={item.key} className="flex items-center justify-between py-0.5 px-1 rounded hover:bg-white/5 cursor-pointer">
              <span>{item.label}</span>
              <input
                type="checkbox"
                checked={item.val}
                onChange={() => toggleLayer(item.key, !item.val)}
                className="accent-cyan-400 cursor-pointer"
              />
            </label>
          ))}
        </div>

        <div className="space-y-1">
          <div className="text-[11px]" style={{ color: 'var(--muted)' }}>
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
                    backgroundColor: active ? 'rgba(56, 189, 248, 0.2)' : 'var(--surface-2)',
                    borderColor: active ? '#38bdf8' : 'var(--border)',
                    color: active ? '#bae6fd' : 'var(--muted)',
                  }}
                >
                  {shape}
                </button>
              );
            })}
          </div>
        </div>

        <div className="space-y-1">
          <div className="text-[11px]" style={{ color: 'var(--muted)' }}>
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
                  className="w-6 h-6 rounded-full cursor-pointer transition"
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
