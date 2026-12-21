import React, { useEffect, useMemo } from 'react';
import { Compass, Crosshair, Fuel, Gauge, Map as MapIcon, Radio, TrendingUp } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import { classifyLiveObj, isAirCategory, isShipCategory, isWarehouseCategory, liveUnitDisplayName } from '../utils/liveSymbols';
import { compassHeading, formatGridKeypad } from '../utils/tactical';

export const LiveView: React.FC = () => {
  const live = useTacStore((s) => s.live);
  const fetchLive = useTacStore((s) => s.fetchLive);
  const setView = useTacStore((s) => s.setView);
  const setMap = useTacStore((s) => s.setMap);
  const setCamera = useTacStore((s) => s.setCamera);
  const toggleLayer = useTacStore((s) => s.toggleLayer);
  const ui = useTacStore((s) => s.ui);

  useEffect(() => {
    void fetchLive();
    const id = window.setInterval(() => {
      void fetchLive();
    }, 1000);
    return () => window.clearInterval(id);
  }, [fetchLive]);

  const grid = live.inMatch
    ? formatGridKeypad(live.playerXKm, live.playerZKm, live.mapMinKm, live.mapSpanKm || 131.072)
    : null;

  const openOnTacticalMap = (cx?: number, cz?: number, zoom?: number) => {
    if (live.detectedMapId) {
      setMap(live.detectedMapId, Boolean(live.detectedMirror), live.detectedMyTeam || ui.myTeam);
    }
    if (!ui.layers.live8111) {
      toggleLayer('live8111', true);
    }
    if (typeof cx === 'number' && typeof cz === 'number') {
      setCamera(cx, cz, zoom ?? 3.5);
    }
    setView('tactical');
  };

  const enemyTargets = useMemo(() => {
    if (!live.inMatch || !live.objects) return [];
    const groups: { key: string; title: string; items: { title: string; tag: string; color: string; brg: number; rng: number; grid: string; x: number; z: number }[] }[] = [
      { key: 'air', title: 'Enemy Aircraft', items: [] },
      { key: 'ship', title: 'Enemy Warships & Carriers', items: [] },
      { key: 'aa', title: 'Enemy AA / SAM & Radars', items: [] },
      { key: 'warehouse', title: 'Enemy Warehouses (Fuel / Ammo / Tank)', items: [] },
      { key: 'stronghold', title: 'Enemy Strongholds & Bases', items: [] },
      { key: 'armor', title: 'Enemy Armor, Artillery & Convoys', items: [] },
    ];
    const mapByKey = Object.fromEntries(groups.map((g) => [g.key, g]));

    for (const obj of live.objects) {
      const { cat, side } = classifyLiveObj(obj);
      if (side !== 'enemy' || cat === 'airfield') continue;
      const x = typeof obj.xKm === 'number' ? obj.xKm : live.mapMinKm + obj.x * (live.mapSpanKm || 131.072);
      const z = typeof obj.zKm === 'number' ? obj.zKm : (live.mapMaxKm || 65.536) - obj.y * (live.mapSpanKm || 131.072);
      const rng = Math.hypot(x - live.playerXKm, z - live.playerZKm);
      const brg = Math.round(compassHeading(x - live.playerXKm, z - live.playerZKm));
      const g = formatGridKeypad(x, z, live.mapMinKm, live.mapSpanKm || 131.072);
      const info = liveUnitDisplayName(obj);
      const bucketKey = isAirCategory(cat)
        ? 'air'
        : isShipCategory(cat)
          ? 'ship'
          : cat === 'aa' || cat === 'radar'
            ? 'aa'
            : isWarehouseCategory(cat)
              ? 'warehouse'
              : cat === 'stronghold'
                ? 'stronghold'
                : 'armor';
      mapByKey[bucketKey].items.push({
        title: info.title,
        tag: info.shortTag,
        color: info.badgeColor,
        brg,
        rng,
        grid: g.full,
        x,
        z,
      });
    }
    for (const grp of groups) {
      grp.items.sort((a, b) => a.rng - b.rng);
    }
    return groups.filter((g) => g.items.length > 0);
  }, [live]);

  return (
    <div className="flex-1 overflow-y-auto p-4 lg:p-6 flex flex-col items-center">
      <div className="w-full max-w-5xl space-y-4">
        {/* Status Banner */}
        <div
          className="p-4 rounded-xl border flex flex-wrap items-center justify-between gap-4"
          style={{
            backgroundColor: 'var(--panel)',
            borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
          }}
        >
          <div className="flex items-center gap-3">
            <div
              className="w-10 h-10 rounded-lg flex items-center justify-center border"
              style={{
                backgroundColor: live.inMatch ? 'rgba(57, 255, 136, 0.14)' : 'var(--surface)',
                borderColor: live.inMatch ? 'var(--accent-2)' : 'var(--border)',
                color: live.inMatch ? 'var(--accent-2)' : 'var(--muted)',
              }}
            >
              <Radio className={`w-5 h-5 ${live.inMatch ? 'animate-pulse' : ''}`} />
            </div>
            <div>
              <h1 className="text-base font-extrabold flex items-center gap-2 flex-wrap">
                <span>War Thunder Port 8111 Live AWACS</span>
                {live.inMatch && live.detectedMapName && (
                  <span className="px-2 py-0.5 rounded-md text-[11px] font-mono-tac bg-emerald-500/20 border border-emerald-400/50 text-emerald-300">
                    {live.detectedMapName}
                  </span>
                )}
              </h1>
              <p className="text-xs font-mono-tac" style={{ color: 'var(--muted)' }}>
                {live.inMatch
                  ? `CONNECTED · IN MATCH · ${live.objects?.length ?? 0} tracked objects · Auto-sync ${ui.layers.liveAutoSync !== false ? 'ON' : 'OFF'}`
                  : live.connected
                    ? 'CONNECTED (HANGAR) · Waiting for battle spawn'
                    : 'OFFLINE · Polling http://127.0.0.1:8111'}
              </p>
            </div>
          </div>

          <button
            onClick={() => openOnTacticalMap()}
            className="flex items-center gap-2 px-4 py-2 rounded-lg text-xs font-bold cursor-pointer"
            style={{ backgroundColor: 'var(--accent)', color: '#040810' }}
          >
            <MapIcon className="w-4 h-4" />
            <span>Open Live AWACS Map</span>
          </button>
        </div>

        {/* Nearest Bandit BRA Alert */}
        {live.inMatch && live.nearestBandit && (
          <button
            onClick={() => openOnTacticalMap(live.nearestBandit!.xKm, live.nearestBandit!.zKm, 2.8)}
            className="w-full p-3 rounded-xl border flex flex-wrap items-center justify-between gap-3 text-left cursor-pointer hover:brightness-110"
            style={{ backgroundColor: 'rgba(255,46,151,0.12)', borderColor: '#ff2e97' }}
          >
            <div className="flex items-center gap-2.5 text-sm font-bold text-pink-200">
              <Crosshair className="w-4 h-4 text-pink-400" />
              <span>
                NEAREST BANDIT ({live.nearestBandit.icon}): BRA{' '}
                <span className="font-mono-tac text-white">{String(Math.round(live.nearestBandit.bearingDeg)).padStart(3, '0')}°</span> /{' '}
                <span className="font-mono-tac text-white">{live.nearestBandit.rangeKm.toFixed(1)} km</span> · HDG{' '}
                <span className="font-mono-tac text-white">{String(Math.round(live.nearestBandit.headingDeg)).padStart(3, '0')}°</span>
              </span>
            </div>
            <span className="text-[11px] font-mono-tac text-pink-300">Click to focus on map →</span>
          </button>
        )}

        {!live.connected ? (
          <div
            className="p-6 rounded-xl border space-y-3 text-xs"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
          >
            <h2 className="text-sm font-bold">How to Enable Live 8111 Cockpit &amp; Map Overlay</h2>
            <ol className="list-decimal list-inside space-y-1.5" style={{ color: 'var(--muted)' }}>
              <li>Launch War Thunder on this machine (exposes local tactical telemetry on port <code className="font-mono-tac">8111</code> automatically).</li>
              <li>Join any Nuclear Escalation, Air RB, Ground, or Naval match — WT-TAC auto-detects the map, Mirror variant, and team side.</li>
              <li>All aircraft, AA/SAM, radars, fuel/ammo/tank warehouses, strongholds, warships, and armor render with distinct military vector symbols.</li>
            </ol>
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <TrendingUp className="w-3.5 h-3.5 text-cyan-400" />
                  Altitude
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-cyan-300">
                  {Math.round(live.altM)} <span className="text-xs font-normal">m</span>
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Gauge className="w-3.5 h-3.5 text-emerald-400" />
                  IAS / TAS
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-emerald-300">
                  {Math.round(live.iasKmh)} <span className="text-xs font-normal">/ {Math.round(live.tasKmh)}</span>
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>Mach</div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1 text-amber-300">
                  M {live.mach.toFixed(2)}
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Compass className="w-3.5 h-3.5 text-sky-400" />
                  Heading
                </div>
                <div className="text-2xl font-extrabold font-mono-tac mt-1">
                  {String(Math.round(live.headingDeg)).padStart(3, '0')}°
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>Climb Rate</div>
                <div className="text-xl font-bold font-mono-tac mt-1">
                  {live.climbMs >= 0 ? '+' : ''}{live.climbMs.toFixed(1)} m/s
                </div>
              </div>
              <div className="p-3.5 rounded-xl border" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase flex items-center gap-1" style={{ color: 'var(--muted)' }}>
                  <Fuel className="w-3.5 h-3.5 text-amber-400" />
                  Fuel
                </div>
                <div className="text-xl font-bold font-mono-tac mt-1">{Math.round(live.fuelKg)} kg</div>
              </div>
              <div className="p-3.5 rounded-xl border col-span-2" style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}>
                <div className="text-[11px] uppercase" style={{ color: 'var(--muted)' }}>Ownship Grid &amp; Coords</div>
                <div className="text-xl font-bold font-mono-tac mt-1 text-cyan-300">
                  {grid ? `${grid.full} · ` : ''}({live.playerXKm.toFixed(2)}, {live.playerZKm.toFixed(2)} km)
                </div>
              </div>
            </div>

            {/* Live Spotted Enemy Targets Tactical Board */}
            {enemyTargets.length > 0 && (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                {enemyTargets.map((grp) => (
                  <div
                    key={grp.key}
                    className="p-3.5 rounded-xl border space-y-2"
                    style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
                  >
                    <div className="flex items-center justify-between text-xs font-bold">
                      <span>{grp.title}</span>
                      <span className="font-mono-tac text-cyan-300">{grp.items.length}</span>
                    </div>
                    <div className="space-y-1 max-h-56 overflow-y-auto">
                      {grp.items.slice(0, 15).map((it, idx) => (
                        <button
                          key={idx}
                          onClick={() => openOnTacticalMap(it.x, it.z, 4.0)}
                          className="w-full p-1.5 rounded border flex items-center justify-between gap-2 text-[11px] hover:brightness-110 cursor-pointer text-left"
                          style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)' }}
                        >
                          <div className="flex items-center gap-2 min-w-0">
                            <span
                              className="px-1.5 py-0.5 rounded font-mono-tac text-[9px] font-bold shrink-0"
                              style={{ backgroundColor: 'rgba(15,23,42,0.9)', color: it.color, border: `1px solid ${it.color}` }}
                            >
                              {it.tag}
                            </span>
                            <span className="truncate font-semibold">{it.title}</span>
                          </div>
                          <span className="font-mono-tac text-[10px] shrink-0 text-amber-300">
                            {it.grid} · {String(it.brg).padStart(3, '0')}°/{it.rng.toFixed(1)}k
                          </span>
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
};
