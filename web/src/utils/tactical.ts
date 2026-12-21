import type { CameraState, FlightTrack, NEMapBundle, TrackPoint } from '../types';

export interface MapViewport {
  minKm: number;
  spanKm: number;
  w: number;
  h: number;
  cam: CameraState;
}

export function getBaseScale(w: number, h: number, spanKm: number): number {
  return (Math.min(w, h) * 0.94) / Math.max(spanKm, 1);
}

export function worldToScreen(
  xKm: number,
  zKm: number,
  vp: MapViewport,
): [number, number] {
  const pxPerKm = getBaseScale(vp.w, vp.h, vp.spanKm) * vp.cam.zoom;
  const sx = vp.w / 2 + (xKm - vp.cam.cx) * pxPerKm;
  const sy = vp.h / 2 - (zKm - vp.cam.cz) * pxPerKm;
  return [sx, sy];
}

export function screenToWorld(
  sx: number,
  sy: number,
  vp: MapViewport,
): [number, number] {
  const pxPerKm = getBaseScale(vp.w, vp.h, vp.spanKm) * vp.cam.zoom;
  const xKm = vp.cam.cx + (sx - vp.w / 2) / pxPerKm;
  const zKm = vp.cam.cz - (sy - vp.h / 2) / pxPerKm;
  return [xKm, zKm];
}

export function kmToPx(km: number, vp: MapViewport): number {
  return km * getBaseScale(vp.w, vp.h, vp.spanKm) * vp.cam.zoom;
}

export function compassHeading(dx: number, dz: number): number {
  const deg = (Math.atan2(dx, dz) * 180) / Math.PI;
  return ((deg % 360) + 360) % 360;
}

export function formatGridKeypad(
  xKm: number,
  zKm: number,
  minKm: number,
  spanKm: number,
): { grid: string; kp: number; full: string } {
  const cellKm = spanKm / 8;
  const maxKm = minKm + spanKm;
  const col = Math.min(7, Math.max(0, Math.floor((xKm - minKm) / cellKm)));
  const row = Math.min(7, Math.max(0, Math.floor((maxKm - zKm) / cellKm)));
  const grid = `${String.fromCharCode(65 + row)}${col + 1}`;

  const cellX0 = minKm + col * cellKm;
  const cellZTop = maxKm - row * cellKm;
  const kx = Math.min(2, Math.max(0, Math.floor(((xKm - cellX0) / cellKm) * 3)));
  const ky = Math.min(2, Math.max(0, Math.floor(((cellZTop - zKm) / cellKm) * 3)));
  const kp = (2 - ky) * 3 + kx + 1;

  return { grid, kp, full: `${grid}-KP${kp}` };
}

export function keypadLabel(kp: number): string {
  const names: Record<number, string> = {
    7: 'NW',
    8: 'N',
    9: 'NE',
    4: 'W',
    5: 'CTR',
    6: 'E',
    1: 'SW',
    2: 'S',
    3: 'SE',
  };
  return names[kp] ?? '';
}

export function formatClock(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  const m = Math.floor(s / 60);
  const r = s % 60;
  return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
}

export function decodeLosCells(cells: string | number[]): Uint8Array {
  if (Array.isArray(cells)) {
    return Uint8Array.from(cells);
  }
  if (typeof cells === 'string' && cells.length > 0) {
    const bin = atob(cells);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) {
      out[i] = bin.charCodeAt(i);
    }
    return out;
  }
  return new Uint8Array(0);
}

/**
 * Compute ruler weapon Time-of-Flight estimates in seconds.
 * - JSOW/SDB glide (~0.195 km/s avg)
 * - Kh-59ME / KD-88 (~0.24 km/s cruise / ~0.72 km/s Mach 0.7-2.1 avg)
 * - B61 loft toss (~0.29 km/s avg horizontal ground track)
 */
export function computeRulerTofs(distKm: number): {
  jsowSec: number;
  kh59Sec: number;
  b61Sec: number;
} {
  return {
    jsowSec: Math.round(distKm / 0.195),
    kh59Sec: Math.round(distKm / 0.285),
    b61Sec: Math.round(distKm / 0.29),
  };
}

/**
 * Interpolate a FlightTrack at time tSec, returning null if outside active sortie window.
 */
export function sampleTrackAtTime(
  track: FlightTrack,
  tSec: number,
): (TrackPoint & { headingDeg: number }) | null {
  const pts = track.pts;
  if (!pts || pts.length === 0) return null;
  if (tSec < track.startSec || tSec > track.endSec) return null;

  // Binary search for largest i with pts[i].t <= tSec
  let lo = 0;
  let hi = pts.length - 1;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (pts[mid].t <= tSec) lo = mid;
    else hi = mid - 1;
  }

  const a = pts[lo];
  const b = pts[Math.min(lo + 1, pts.length - 1)];

  if (b === a || b.j || b.t <= a.t) {
    const prev = pts[Math.max(0, lo - 1)];
    const hdg = a !== prev && !a.j ? compassHeading(a.x - prev.x, a.z - prev.z) : 0;
    return { ...a, headingDeg: hdg };
  }

  // If time gap is huge (> 35s) treat as respawn / gap
  if (b.t - a.t > 35) return null;

  const alpha = Math.max(0, Math.min(1, (tSec - a.t) / (b.t - a.t)));
  const x = a.x + (b.x - a.x) * alpha;
  const y = a.y + (b.y - a.y) * alpha;
  const z = a.z + (b.z - a.z) * alpha;
  const spd = a.spd + (b.spd - a.spd) * alpha;
  const clmb = a.clmb + (b.clmb - a.clmb) * alpha;
  const headingDeg = compassHeading(b.x - a.x, b.z - a.z);

  return { t: tSec, x, y, z, spd, clmb, headingDeg };
}

/**
 * Fallback map metadata if backend hasn't populated map bundles yet.
 */
export const FALLBACK_MAP_META: Record<
  string,
  {
    label: string;
    minKm: number;
    spanKm: number;
    imageUrl: string;
    topoUrl: string;
    roadsUrl: string;
    heightUrl: string;
    heightMetaUrl: string;
  }
> = {
  city: {
    label: 'Southeastern City',
    minKm: -65.536,
    spanKm: 131.072,
    imageUrl: '/nt-map/air_south_eastern_city_map.png',
    topoUrl: '/nt-map/generated/southeastern_city_heightmap/southeastern_city_topography.webp',
    roadsUrl: '/nt-map/road_network_city.json',
    heightUrl: '/nt-map/generated/southeastern_city_heightmap/southeastern_city_height_16bit.webp',
    heightMetaUrl: '/nt-map/generated/southeastern_city_heightmap/southeastern_city_height_meta.json',
  },
  archipelago: {
    label: 'Archipelago (Tropical Coast)',
    minKm: -131.072,
    spanKm: 262.144,
    imageUrl: '/nt-map/map_4k.png',
    topoUrl: '/nt-map/topographic_map.webp',
    roadsUrl: '/nt-map/road_network.json',
    heightUrl: '/nt-map/terrain_height_16bit.webp',
    heightMetaUrl: '/nt-map/terrain_meta.json',
  },
  kamchatka: {
    label: 'Kamchatka (Foehn Valley)',
    minKm: -65.536,
    spanKm: 131.072,
    imageUrl: '/nt-map/air_kamchatka_map.png',
    topoUrl: '/nt-map/generated/kamchatka_heightmap/kamchatka_topography.webp',
    roadsUrl: '/nt-map/road_network_kamchatka.json',
    heightUrl: '/nt-map/generated/kamchatka_heightmap/kamchatka_height_16bit.webp',
    heightMetaUrl: '/nt-map/generated/kamchatka_heightmap/kamchatka_height_meta.json',
  },
  northern_islands: {
    label: 'Northern Islands',
    minKm: -131.072,
    spanKm: 262.144,
    imageUrl: '/nt-map/air_northern_islands_map.png',
    topoUrl: '/nt-map/generated/northern_islands_heightmap/northern_islands_topography.webp',
    roadsUrl: '/nt-map/road_network_northern_islands.json',
    heightUrl: '/nt-map/generated/northern_islands_heightmap/northern_islands_height_16bit.webp',
    heightMetaUrl: '/nt-map/generated/northern_islands_heightmap/northern_islands_height_meta.json',
  },
};

export function resolveMapAssetUrls(bundle: NEMapBundle | undefined, mapId: string): {
  minKm: number;
  spanKm: number;
  imageUrl: string;
  topoUrl: string;
  roadsUrl: string;
  heightUrl: string;
  heightMetaUrl: string;
} {
  const fb = FALLBACK_MAP_META[mapId] ?? FALLBACK_MAP_META.city;
  return {
    minKm: bundle?.minKm ?? fb.minKm,
    spanKm: bundle?.spanKm ?? fb.spanKm,
    imageUrl: bundle?.imageUrl || fb.imageUrl,
    topoUrl: bundle?.topoUrl || fb.topoUrl,
    roadsUrl: bundle?.roadsUrl || fb.roadsUrl,
    heightUrl: bundle?.heightUrl || fb.heightUrl,
    heightMetaUrl: bundle?.heightMetaUrl || fb.heightMetaUrl,
  };
}
