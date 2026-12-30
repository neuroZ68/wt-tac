import { translate } from '../i18n';
import type {
  DecodedMatch,
  FlightTrack,
  KillEvent,
  NEMapBundle,
  OrdnanceEvent,
} from '../types';
import { formatUnitKillerLabel, canonicalWeaponLabel, localizedWeaponLabel } from './replayAnalytics';
import { sampleTrackAtTime } from './tactical';

export type MunitionClass = 'arh' | 'ir' | 'sam' | 'agm' | 'bomb' | 'nuke';
export type MunitionMode = 'all' | 'player' | 'lethal_all' | 'lethal_me' | 'lethal_enemy' | 'off';

export interface BallisticPoint {
  t: number; // match timestamp in seconds
  x: number; // East km
  y: number; // Altitude meters
  z: number; // North km
}

export interface BallisticTrajectory {
  id: string;
  weapon: string;
  weaponLabel: string;
  weaponKey: string;
  mClass: MunitionClass;
  launchSec: number;
  impactSec: number;
  fadeSec: number;
  color: string;
  isLethal: boolean;
  killedFocus: boolean;
  killedEnemy: boolean;
  firedByFocus: boolean;
  firedByTeam: number;
  killerId?: number;
  killerName: string;
  victimId?: number;
  victimName: string;
  category: string;
  slantRangeKm: number;
  maxAltM: number;
  pts: BallisticPoint[];
}

export interface SpecificMunitionStat {
  key: string;
  label: string;
  mClass: MunitionClass;
  color: string;
  count: number;
  lethalCount: number;
}

const BROAD_MUNITION_CLASSES = new Set<string>(['arh', 'ir', 'sam', 'agm', 'bomb', 'nuke']);

export function normalizeWeaponKey(label: string): string {
  const base = (label || '')
    .replace(/\s*\([^)]*\)/g, '')
    .trim()
    .toLowerCase();
  return base.replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
}

export interface BallisticSample {
  x: number;
  y: number;
  z: number;
  vx: number;
  vy: number;
  vz: number;
  headingDeg: number;
  pitchRad: number;
  progress: number;
  phase: 'flight' | 'fade';
  fadeAlpha: number;
}

export interface BallisticFilterOptions {
  mode?: MunitionMode | string;
  types?: string[];
  focusPlayerId?: number;
  focusTeam?: number;
}

export const MUNITION_CLASS_META: Record<MunitionClass, { label: string; short: string; color: string }> = {
  arh: { label: 'ARH / BVR', short: 'ARH', color: '#f59e0b' },
  ir: { label: 'IR AAM', short: 'IR', color: '#fb7185' },
  sam: { label: 'SAM / AA', short: 'SAM', color: '#ff4d4f' },
  agm: { label: 'AGM / JSOW', short: 'AGM', color: '#22d3ee' },
  bomb: { get label() { return translate('Guided / Bomb'); }, get short() { return translate('BOMB'); }, color: '#c084fc' },
  nuke: { get label() { return translate('Tactical Nuke'); }, get short() { return translate('NUKE'); }, color: '#facc15' },
};

export function classifyMunition(weapon: string, category?: string, ordKind?: string): MunitionClass {
  const s = (weapon || '').toLowerCase();
  const cat = (category || '').toLowerCase();

  if (cat === 'nuke' || s.includes('b61') || s.includes('rn_24') || s.includes('rn_28') || s.includes('nuke')) {
    return 'nuke';
  }
  if (
    s.includes('5v55') ||
    s.includes('95ya6') ||
    s.includes('9m311') ||
    s.includes('9m317') ||
    s.includes('9m331') ||
    s.includes('9m38') ||
    s.includes('aster') ||
    s.includes('vt_1') ||
    s.includes('vt1') ||
    s.includes('rim_') ||
    s.includes('sm_6') ||
    s.includes('sm6') ||
    s.includes('sm_2') ||
    s.includes('mim_104') ||
    s.includes('patriot') ||
    s.includes('pantsyr') ||
    s.includes('pantsir') ||
    s.includes('2s6') ||
    s.includes('buk') ||
    s.includes('s_300') ||
    s.includes('crotale') ||
    s.includes('flarak') ||
    s.includes('hq_11') ||
    s.includes('hq_9') ||
    s.includes('hhq_16') ||
    s.includes('fm_3000') ||
    s.includes('fm3000') ||
    s.includes('type_03') ||
    s.includes('sam_')
  ) {
    return 'sam';
  }
  if (
    s.includes('aim_9') ||
    s.includes('aim9') ||
    s.includes('r_74m2') ||
    s.includes('r74m2') ||
    s.includes('rvv_md2') ||
    s.includes('r_73') ||
    s.includes('r73') ||
    s.includes('r_60') ||
    s.includes('pl10') ||
    s.includes('pl_10') ||
    s.includes('pl_8') ||
    s.includes('pl8') ||
    s.includes('pl_5') ||
    s.includes('mica_ir') ||
    s.includes('magic') ||
    s.includes('python') ||
    s.includes('aam_3') ||
    s.includes('aam_5') ||
    s.includes('aam5') ||
    s.includes('iris')
  ) {
    return 'ir';
  }
  if (
    s.includes('aim_120') ||
    s.includes('aim120') ||
    s.includes('r_77') ||
    s.includes('r77') ||
    s.includes('pl15') ||
    s.includes('pl_15') ||
    s.includes('pl12') ||
    s.includes('pl_12') ||
    s.includes('mica') ||
    s.includes('meteor') ||
    s.includes('derby') ||
    s.includes('aam_4') ||
    s.includes('aam4') ||
    s.includes('r_27er') ||
    s.includes('r_27et') ||
    s.includes('aim_7') ||
    s.includes('aim_54') ||
    s.includes('fakour') ||
    s.includes('sd_10') ||
    ordKind === 'arh'
  ) {
    return 'arh';
  }
  if (
    s.includes('agm_154') ||
    s.includes('jsow') ||
    s.includes('agm_') ||
    s.includes('kh_38') ||
    s.includes('kh_31') ||
    s.includes('kh_59') ||
    s.includes('kh_29') ||
    s.includes('kd_88') ||
    s.includes('yj_') ||
    s.includes('maverick') ||
    s.includes('brimstone') ||
    s.includes('harm') ||
    s.includes('aasm') ||
    s.includes('spice') ||
    s.includes('gbu_39') ||
    s.includes('gbu_53') ||
    s.includes('harpoon') ||
    s.includes('exocet') ||
    s.includes('penguin')
  ) {
    return 'agm';
  }
  if (
    s.includes('gbu') ||
    s.includes('fab') ||
    s.includes('kab') ||
    s.includes('mk_8') ||
    s.includes('mk8') ||
    s.includes('jdam') ||
    s.includes('paveway') ||
    s.includes('bomb') ||
    ordKind === 'bomb'
  ) {
    return 'bomb';
  }
  if (ordKind === 'rocket') {
    return 'agm';
  }
  if (cat === 'air') {
    return 'arh';
  }
  return 'agm';
}

function munitionColor(mClass: MunitionClass, killedFocus: boolean, firedByFriendly: boolean): string {
  if (killedFocus) return '#ff2e55';
  if (mClass === 'sam') return firedByFriendly ? '#38bdf8' : '#ff4d4f';
  return MUNITION_CLASS_META[mClass].color;
}

function isGunOrCrash(weapon: string, killerModel: string, killerId: number): boolean {
  const w = (weapon || '').toLowerCase().trim();
  // Any player kill with an empty weapon string is a gun/cannon/crash kill, NOT a missile
  if (killerId > 0 && !w) return true;
  if (!w && !killerModel) return true;
  if (
    w.includes('cannon') ||
    w.includes('vulcan') ||
    w.includes('m61') ||
    w.includes('gsh_') ||
    w.includes('20mm') ||
    w.includes('23mm') ||
    w.includes('27mm') ||
    w.includes('30mm') ||
    w.includes('mg_')
  ) {
    return true;
  }
  return false;
}

function clamp(v: number, lo: number, hi: number): number {
  return Math.max(lo, Math.min(hi, v));
}

function findTrackPosAt(
  tracksByPlayer: Map<number, FlightTrack[]>,
  playerId: number,
  tSec: number,
): { x: number; y: number; z: number; hdgDeg: number; spdKmh: number } | null {
  const list = tracksByPlayer.get(playerId);
  if (!list) return null;
  for (const tr of list) {
    if (tSec < tr.startSec - 1 || tSec > tr.endSec + 1) continue;
    const s = sampleTrackAtTime(tr, clamp(tSec, tr.startSec, tr.endSec));
    if (s) {
      return { x: s.x, y: s.y, z: s.z, hdgDeg: s.headingDeg, spdKmh: s.spd };
    }
  }
  return null;
}

function estimateFlightDurationSec(mClass: MunitionClass, distKm: number, y0: number, y1: number, weapon: string): number {
  const w = (weapon || '').toLowerCase();
  switch (mClass) {
    case 'arh':
      return clamp(distKm / 0.84 + 1.8, 2.8, 48);
    case 'ir':
      return clamp(distKm / 0.68 + 1.0, 1.8, 12);
    case 'sam': {
      const speedKmS = w.includes('5v55') || w.includes('aster') || w.includes('sm_6') ? 1.05 : 0.82;
      return clamp(distKm / speedKmS + 2.0, 2.8, 40);
    }
    case 'agm': {
      const isSupersonic = w.includes('kh_31') || w.includes('kh_38') || w.includes('harm');
      const speedKmS = isSupersonic ? 0.72 : 0.28;
      return clamp(distKm / speedKmS + 2.5, 4.0, 62);
    }
    case 'bomb': {
      const dropM = Math.max(250, y0 - y1);
      const gravS = Math.sqrt((2 * dropM) / 9.81) * 1.15;
      return clamp(Math.max(gravS, distKm / 0.24), 4.0, 52);
    }
    case 'nuke':
      return clamp(Math.max(10, distKm / 0.28 + 4), 10, 36);
  }
}

/**
 * Generates realistic 3D & 2D physics-inspired ballistic trajectory points
 * between launch (p0, t0) and impact (p1, t1).
 */
function synthesizeBallisticPoints(
  p0: { x: number; y: number; z: number },
  p1: { x: number; y: number; z: number },
  t0: number,
  t1: number,
  mClass: MunitionClass,
  launchHdgDeg?: number,
): { pts: BallisticPoint[]; maxAltM: number } {
  const steps = mClass === 'ir' ? 12 : 18;
  const dx = p1.x - p0.x;
  const dz = p1.z - p0.z;
  const horizKm = Math.hypot(dx, dz);
  const dt = Math.max(0.8, t1 - t0);

  // Subtle lateral proportional-navigation curvature so 2D/3D arcs feel organic, not rigid straight rulers
  let bowKm = 0;
  let perpX = 0;
  let perpZ = 0;
  if (horizKm > 0.4) {
    const ux = dx / horizKm;
    const uz = dz / horizKm;
    perpX = -uz;
    perpZ = ux;
    if (typeof launchHdgDeg === 'number' && Number.isFinite(launchHdgDeg)) {
      const rad = (launchHdgDeg * Math.PI) / 180;
      const hx = Math.sin(rad);
      const hz = Math.cos(rad);
      const cross = hx * uz - hz * ux; // lateral offset sign from launcher nose to target
      const maxBow = mClass === 'arh' ? Math.min(1.5, horizKm * 0.09) : mClass === 'ir' ? Math.min(0.45, horizKm * 0.14) : Math.min(0.8, horizKm * 0.05);
      bowKm = clamp(cross * horizKm * 0.16, -maxBow, maxBow);
    } else if (mClass === 'arh' || mClass === 'sam') {
      // Deterministic tiny PN lead bow for realism
      const sign = ((Math.round((p0.x + p1.z) * 10) & 1) === 0 ? 1 : -1);
      bowKm = sign * Math.min(0.85, horizKm * 0.045);
    }
  }

  const pts: BallisticPoint[] = [];
  let maxAltM = Math.max(p0.y, p1.y);

  for (let i = 0; i <= steps; i++) {
    const u = i / steps;
    const t = t0 + dt * u;
    const bow = Math.sin(u * Math.PI) * (1 - u * 0.25) * bowKm;
    const x = p0.x + dx * u + perpX * bow;
    const z = p0.z + dz * u + perpZ * bow;

    let y = p0.y + (p1.y - p0.y) * u;

    if (mClass === 'arh') {
      // BVR active-radar loft trajectory: climbs rapidly above launch alt, cruises high, dives on target
      const loftM = horizKm > 5 ? Math.min(5400, (horizKm - 4) * 145) : horizKm * 65;
      const loftShape = Math.sin(Math.pow(u, 0.82) * Math.PI);
      y = p0.y + (p1.y - p0.y) * Math.pow(u, 0.92) + loftM * loftShape;
    } else if (mClass === 'sam') {
      // Surface-to-Air vertical boost + high-energy intercept arc
      const boostProgress = Math.pow(u, 0.62);
      const loftM = Math.min(3600, horizKm * 92) * Math.sin(u * Math.PI);
      y = p0.y + (p1.y - p0.y) * boostProgress + loftM;
    } else if (mClass === 'ir') {
      // High-G short-range dogfight seeker arc
      const hump = Math.min(420, horizKm * 48) * Math.sin(u * Math.PI);
      y = p0.y + (p1.y - p0.y) * u + hump;
    } else if (mClass === 'agm') {
      // Standoff glide / loft + steeper terminal dive onto SAM radar
      const glideU = u < 0.72 ? u * 0.58 : 0.4176 + ((u - 0.72) / 0.28) * 0.5824;
      const loftM = horizKm > 10 ? Math.min(1800, horizKm * 38) * Math.sin(Math.pow(u, 0.75) * Math.PI) : 0;
      y = p0.y + (p1.y - p0.y) * glideU + loftM;
    } else if (mClass === 'bomb') {
      // Gravity ballistic drop parabola
      const tossM = Math.min(450, horizKm * 35) * u * (1 - u) * 4;
      y = p0.y + (p1.y - p0.y) * (u * u) + tossM;
    } else if (mClass === 'nuke') {
      // B61 toss-loft / laydown parabola
      const tossM = Math.min(2400, Math.max(450, horizKm * 185)) * Math.sin(Math.pow(u, 0.78) * Math.PI);
      y = p0.y + (p1.y - p0.y) * (u * u) + tossM;
    }

    y = Math.max(0, y);
    if (y > maxAltM) maxAltM = y;
    pts.push({ t, x, y, z });
  }

  return { pts, maxAltM };
}

function resolveAiSamLaunchPos(
  kill: KillEvent,
  vx: number,
  vz: number,
  bundle?: NEMapBundle,
): { x: number; y: number; z: number; sourceLabel?: string } | null {
  const modelLow = (kill.killerModel || '').toLowerCase();
  const weapLow = (kill.weapon || '').toLowerCase();
  const combined = `${modelLow} ${weapLow}`;

  const isNaval =
    combined.includes('destroyer') ||
    combined.includes('cruiser') ||
    combined.includes('carrier') ||
    combined.includes('fujian') ||
    combined.includes('ford') ||
    combined.includes('halsey') ||
    combined.includes('type052') ||
    combined.includes('rim_') ||
    combined.includes('sm_6') ||
    combined.includes('sm_2');

  if (bundle) {
    const killerTeam = kill.killerTeam || (kill.victimTeam === 1 ? 2 : 1);

    if (isNaval && bundle.ships?.length) {
      let best: { x: number; y: number; z: number; d: number; name: string } | null = null;
      for (const sh of bundle.ships) {
        if (sh.team !== killerTeam) continue;
        const d = Math.hypot(sh.x - vx, sh.z - vz);
        if (!best || d < best.d) {
          best = { x: sh.x, y: Math.max(15, bundle.waterM || 15), z: sh.z, d, name: sh.name };
        }
      }
      if (best && best.d < 65) return { x: best.x, y: best.y, z: best.z, sourceLabel: best.name };
    }

    const wantS300 = combined.includes('5v55') || combined.includes('5p85') || combined.includes('s_300');
    const wantBuk = combined.includes('9m317') || combined.includes('buk') || combined.includes('9a31');
    const wantSamp = combined.includes('aster') || combined.includes('samp');
    const wantPatriot = combined.includes('mim_104') || combined.includes('m901') || combined.includes('patriot');
    const wantShorad =
      combined.includes('pantsyr') ||
      combined.includes('pantsir') ||
      combined.includes('95ya6') ||
      combined.includes('2s6') ||
      combined.includes('9m311') ||
      combined.includes('crotale') ||
      combined.includes('vt_1') ||
      combined.includes('flarak') ||
      combined.includes('hq_11');

    let bestSam: { x: number; y: number; z: number; score: number; lbl: string } | null = null;
    for (const s of bundle.sams ?? []) {
      if (s.team !== killerTeam) continue;
      const d = Math.hypot(s.x - vx, s.z - vz);
      const maxReach = Math.max(24, (s.rangeKm || 18) * 1.45);
      if (d > maxReach) continue;

      const sysLow = `${s.sys} ${s.cov}`.toLowerCase();
      let bonus = 0;
      if (wantS300 && sysLow.includes('s-300')) bonus = -22;
      else if (wantBuk && sysLow.includes('buk')) bonus = -22;
      else if (wantSamp && sysLow.includes('samp')) bonus = -22;
      else if (wantPatriot && sysLow.includes('patriot')) bonus = -22;
      else if (wantShorad && (sysLow.includes('pantsir') || sysLow.includes('2s6') || sysLow.includes('crotale') || !s.isLong)) bonus = -12;

      const score = d + bonus;
      if (!bestSam || score < bestSam.score) {
        bestSam = { x: s.x, y: Math.max(15, s.y || 25), z: s.z, score, lbl: s.lbl };
      }
    }

    // For SHORAD kills near strongpoints/depots, also check defended bases
    if (wantShorad) {
      for (const b of bundle.bases ?? []) {
        if (b.team !== killerTeam) continue;
        const d = Math.hypot(b.x - vx, b.z - vz);
        if (d > 16) continue;
        const score = d - 8;
        if (!bestSam || score < bestSam.score) {
          bestSam = { x: b.x, y: Math.max(15, b.y || 20), z: b.z, score, lbl: b.lbl };
        }
      }
    }

    if (bestSam) {
      return { x: bestSam.x, y: bestSam.y, z: bestSam.z, sourceLabel: bestSam.lbl };
    }
  }

  return null;
}

/**
 * Builds all 3D/2D ballistic trajectories for a decoded match:
 *  1. Lethal kills (correlated to carved ordnance launches OR killer track at launch time OR NE SAM battery pad)
 *  2. Nuclear toss-bomb trajectories (from bomber track to detonation ground zero)
 *  3. Uncorrelated carved ECS ordnance launches (BVR volleys, JSOWs, bombs, rockets)
 */
export function buildBallisticTrajectories(
  match: DecodedMatch,
  bundle?: NEMapBundle,
): BallisticTrajectory[] {
  const focusPlayerId = match.review?.playerId;
  const focusTeam = match.review?.team || 2;
  const tracksByPlayer = new Map<number, FlightTrack[]>();
  const tracksByName = new Map<string, FlightTrack[]>();

  for (const tr of match.tracks ?? []) {
    const arr = tracksByPlayer.get(tr.playerId) ?? [];
    arr.push(tr);
    tracksByPlayer.set(tr.playerId, arr);

    const byName = tracksByName.get(tr.playerName) ?? [];
    byName.push(tr);
    tracksByName.set(tr.playerName, byName);
  }

  const ordnanceList = match.ordnance ?? [];
  const usedOrdIds = new Set<string>();
  const trajectories: BallisticTrajectory[] = [];

  // 1. Lethal Kill Engagements (air-to-air, SAM intercepts, SEAD, anti-ship, precision strike)
  for (const k of match.kills ?? []) {
    if (k.category === 'nuke') continue;
    if (isGunOrCrash(k.weapon, k.killerModel, k.killerId)) continue;

    // Resolve impact position (victim)
    let vx: number | undefined = k.hasVPos ? k.vx : undefined;
    let vz: number | undefined = k.hasVPos ? k.vz : undefined;
    let vy: number = k.vAlt ?? (k.category === 'air' ? 1500 : 25);

    if ((vx === undefined || vz === undefined) && k.victimId > 0) {
      const vSample = findTrackPosAt(tracksByPlayer, k.victimId, k.timeSec);
      if (vSample) {
        vx = vSample.x;
        vz = vSample.z;
        vy = vSample.y;
      }
    }
    if (vx === undefined || vz === undefined || !Number.isFinite(vx) || !Number.isFinite(vz)) continue;

    const mClass = classifyMunition(k.weapon || k.killerModel, k.category);
    const killedFocus = focusPlayerId !== undefined && k.victimId === focusPlayerId;
    const firedByFocus = focusPlayerId !== undefined && k.killerId === focusPlayerId;
    const firedByTeam = k.killerTeam || (k.victimTeam === 1 ? 2 : 1);
    const killedEnemy = k.victimTeam !== 0 ? k.victimTeam !== focusTeam : firedByTeam === focusTeam;

    // Try correlating with a carved ECS ordnance launch by the same killer
    let matchedOrd: OrdnanceEvent | null = null;
    if (k.killerId > 0) {
      let bestScore = Infinity;
      for (const o of ordnanceList) {
        if (usedOrdIds.has(o.id)) continue;
        if (o.playerId !== k.killerId) continue;
        const dt = k.timeSec - o.timeSec;
        if (dt < 0.8 || dt > 72) continue;

        // Rough class compatibility
        const oClass = classifyMunition(o.estWeapon || '', undefined, o.kind);
        if (mClass === 'arh' && oClass === 'bomb') continue;
        if (mClass === 'bomb' && oClass === 'arh') continue;

        const distKm = Math.hypot(vx - o.x, vz - o.z);
        if (distKm > 95) continue;
        const estTof = estimateFlightDurationSec(mClass, distKm, o.altM, vy, k.weapon);
        const timeErr = Math.abs(dt - estTof);
        if (timeErr < bestScore && timeErr < Math.max(14, estTof * 0.75)) {
          bestScore = timeErr;
          matchedOrd = o;
        }
      }
    }

    let launchPos: { x: number; y: number; z: number } | null = null;
    let launchSec = k.timeSec - 8;
    let launchHdg: number | undefined;
    let killerName = k.killerName || formatUnitKillerLabel(k.killerModel);

    if (matchedOrd) {
      usedOrdIds.add(matchedOrd.id);
      launchPos = { x: matchedOrd.x, y: matchedOrd.altM, z: matchedOrd.z };
      launchSec = matchedOrd.timeSec;
      launchHdg = matchedOrd.hdgDeg;
    } else if (mClass === 'sam' || k.killerId <= 0) {
      // Prefer exact SAM/Ship position from NE bundle when client replay omits static AI killerPos
      const hasValidKPos =
        k.hasKPos &&
        typeof k.kx === 'number' &&
        typeof k.kz === 'number' &&
        Math.hypot(k.kx - vx, k.kz - vz) > 0.35;

      if (hasValidKPos) {
        launchPos = { x: k.kx!, y: Math.max(15, k.kAlt ?? 25), z: k.kz! };
      } else {
        const resolved = resolveAiSamLaunchPos(k, vx, vz, bundle);
        if (resolved) {
          launchPos = { x: resolved.x, y: resolved.y, z: resolved.z };
          if (resolved.sourceLabel) {
            killerName = `${resolved.sourceLabel} (${formatUnitKillerLabel(k.killerModel)})`;
          }
        }
      }
      if (launchPos) {
        const dKm = Math.hypot(vx - launchPos.x, vz - launchPos.z);
        const estTof = estimateFlightDurationSec('sam', dKm, launchPos.y, vy, k.weapon);
        launchSec = Math.max(0, k.timeSec - estTof);
      }
    } else {
      // Player-to-player or player-to-ground kill without carved ordnance match:
      // Back-sample killer track at estimated launch time so missile visibly leaves their jet!
      const fallbackPos =
        k.hasKPos && typeof k.kx === 'number' && typeof k.kz === 'number'
          ? { x: k.kx, y: k.kAlt ?? 1200, z: k.kz }
          : findTrackPosAt(tracksByPlayer, k.killerId, k.timeSec);

      if (fallbackPos) {
        const initDist = Math.hypot(vx - fallbackPos.x, vz - fallbackPos.z);
        const estTof = estimateFlightDurationSec(mClass, Math.max(1, initDist), fallbackPos.y, vy, k.weapon);
        const candLaunchSec = Math.max(0, k.timeSec - estTof);
        const trackAtLaunch = findTrackPosAt(tracksByPlayer, k.killerId, candLaunchSec);
        if (trackAtLaunch && Math.hypot(vx - trackAtLaunch.x, vz - trackAtLaunch.z) > 0.3) {
          launchPos = { x: trackAtLaunch.x, y: trackAtLaunch.y, z: trackAtLaunch.z };
          launchHdg = trackAtLaunch.hdgDeg;
          const refinedDist = Math.hypot(vx - launchPos.x, vz - launchPos.z);
          launchSec = Math.max(0, k.timeSec - estimateFlightDurationSec(mClass, refinedDist, launchPos.y, vy, k.weapon));
        } else {
          launchPos = { x: fallbackPos.x, y: fallbackPos.y, z: fallbackPos.z };
          launchSec = candLaunchSec;
        }
      }
    }

    if (!launchPos) continue;
    const horizDist = Math.hypot(vx - launchPos.x, vz - launchPos.z);
    const slantKm = k.slantRangeKm && k.slantRangeKm > 0.2 ? k.slantRangeKm : Math.hypot(horizDist, (vy - launchPos.y) / 1000);
    if (slantKm < 0.25 || slantKm > 120) continue;

    const { pts, maxAltM } = synthesizeBallisticPoints(
      launchPos,
      { x: vx, y: vy, z: vz },
      launchSec,
      k.timeSec,
      mClass,
      launchHdg,
    );

    const col = munitionColor(mClass, killedFocus, firedByTeam === focusTeam);
    const killWLabel = canonicalWeaponLabel(k.weapon || k.killerModel);
    trajectories.push({
      id: `kill_${k.id}`,
      weapon: k.weapon || k.killerModel,
      weaponLabel: localizedWeaponLabel(killWLabel),
      weaponKey: normalizeWeaponKey(killWLabel),
      mClass,
      launchSec,
      impactSec: k.timeSec,
      fadeSec: k.timeSec + (killedFocus ? 28 : 20),
      color: col,
      isLethal: true,
      killedFocus,
      killedEnemy,
      firedByFocus,
      firedByTeam,
      killerId: k.killerId > 0 ? k.killerId : undefined,
      killerName,
      victimId: k.victimId > 0 ? k.victimId : undefined,
      victimName: k.victimName || formatUnitKillerLabel(k.victimModel),
      category: k.category,
      slantRangeKm: slantKm,
      maxAltM,
      pts,
    });
  }

  // 2. Ensure every focus death in deathsDetail (e.g., SAM kill missing from kills or lacking kx/kz) gets a ballistic arc!
  const deathsDetail = match.review?.deathsDetail ?? [];
  deathsDetail.forEach((d, idx) => {
    if (typeof d.x !== 'number' || typeof d.z !== 'number' || d.cat === 'Crash') return;
    const alreadyCovered = trajectories.some((tr) => tr.killedFocus && Math.abs(tr.impactSec - d.timeSec) <= 4);
    if (alreadyCovered) return;

    const fakeKill: KillEvent = {
      id: `death_synth_${idx}`,
      timeSec: d.timeSec,
      timeFmt: d.timeFmt,
      killerId: 0,
      killerName: d.killer,
      killerTeam: focusTeam === 1 ? 2 : 1,
      killerModel: d.killer,
      weapon: d.weapon,
      victimId: focusPlayerId ?? 0,
      victimName: match.review?.playerName || translate('Player'),
      victimTeam: focusTeam,
      victimModel: '',
      vx: d.x,
      vz: d.z,
      vAlt: d.altM,
      hasVPos: true,
      category: 'air',
    };
    const resolved = resolveAiSamLaunchPos(fakeKill, d.x, d.z, bundle);
    if (!resolved) return;

    const distKm = Math.hypot(d.x - resolved.x, d.z - resolved.z);
    const tof = estimateFlightDurationSec('sam', distKm, resolved.y, d.altM, d.weapon);
    const launchSec = Math.max(0, d.timeSec - tof);
    const { pts, maxAltM } = synthesizeBallisticPoints(
      { x: resolved.x, y: resolved.y, z: resolved.z },
      { x: d.x, y: d.altM, z: d.z },
      launchSec,
      d.timeSec,
      'sam',
    );
    const deathWLabel = canonicalWeaponLabel(d.weapon || d.killer);
    trajectories.push({
      id: `death_sam_${idx}_${Math.round(d.timeSec)}`,
      weapon: d.weapon || d.killer,
      weaponLabel: localizedWeaponLabel(deathWLabel),
      weaponKey: normalizeWeaponKey(deathWLabel),
      mClass: 'sam',
      launchSec,
      impactSec: d.timeSec,
      fadeSec: d.timeSec + 28,
      color: '#ff2e55',
      isLethal: true,
      killedFocus: true,
      killedEnemy: false,
      firedByFocus: false,
      firedByTeam: focusTeam === 1 ? 2 : 1,
      killerName: resolved.sourceLabel ? `${resolved.sourceLabel} (${formatUnitKillerLabel(d.killer)})` : formatUnitKillerLabel(d.killer),
      victimId: focusPlayerId,
      victimName: match.review?.playerName || translate('Player'),
      category: 'air',
      slantRangeKm: Math.hypot(distKm, (d.altM - resolved.y) / 1000),
      maxAltM,
      pts,
    });
  });

  // 3. Tactical Nuclear Bomb Toss-Loft Trajectories
  (match.nukes ?? []).forEach((nb, idx) => {
    if (typeof nb.x !== 'number' || typeof nb.z !== 'number') return;
    const bomberTracks = tracksByName.get(nb.killer) ?? [];
    let releasePos: { x: number; y: number; z: number; hdgDeg?: number } | null = null;
    let launchSec = Math.max(0, nb.timeSec - 18);

    // Search bomber's track 6..32 seconds prior to impact for closest pass / toss point
    for (const dt of [16, 20, 12, 24, 8, 28]) {
      const tCand = nb.timeSec - dt;
      for (const tr of bomberTracks) {
        const s = sampleTrackAtTime(tr, tCand);
        if (s && Math.hypot(nb.x - s.x, nb.z - s.z) <= 22) {
          releasePos = { x: s.x, y: Math.max(300, s.y), z: s.z, hdgDeg: s.headingDeg };
          launchSec = tCand;
          break;
        }
      }
      if (releasePos) break;
    }

    if (!releasePos) {
      releasePos = { x: nb.x - 4.5, y: 2400, z: nb.z - 2.5 };
      launchSec = Math.max(0, nb.timeSec - 18);
    }

    const distKm = Math.hypot(nb.x - releasePos.x, nb.z - releasePos.z);
    const { pts, maxAltM } = synthesizeBallisticPoints(
      releasePos,
      { x: nb.x, y: 20, z: nb.z },
      launchSec,
      nb.timeSec,
      'nuke',
      releasePos.hdgDeg,
    );
    const firedByFocus = nb.killer === match.review?.playerName;
    const nukeWLabel = canonicalWeaponLabel(nb.weapon);
    trajectories.push({
      id: `nuke_arc_${idx}_${Math.round(nb.timeSec)}`,
      weapon: nb.weapon,
      weaponLabel: localizedWeaponLabel(nukeWLabel),
      weaponKey: normalizeWeaponKey(nukeWLabel),
      mClass: 'nuke',
      launchSec,
      impactSec: nb.timeSec,
      fadeSec: nb.timeSec + 35,
      color: '#facc15',
      isLethal: true,
      killedFocus: false,
      killedEnemy: nb.team === focusTeam,
      firedByFocus,
      firedByTeam: nb.team,
      killerName: nb.killer,
      victimName: translate('{count} targets destroyed', { count: nb.kills }),
      category: 'nuke',
      slantRangeKm: Math.max(1, distKm),
      maxAltM,
      pts,
    });
  });

  // 4. Uncorrelated Carved ECS Ordnance Launches (Non-lethal / missed shots / volleys)
  const lastRocketByPlayer = new Map<number, number>();
  const shouldThrottleRockets = ordnanceList.length > 350;

  for (const o of ordnanceList) {
    if (usedOrdIds.has(o.id)) continue;
    // Skip any unlocated (0,0) or frozen/stationary (hdg=0, spd<80) phantom airfield shots
    if ((o.x === 0 && o.z === 0) || (o.spdKmh < 80 && o.hdgDeg === 0)) continue;
    const firedByFocus = focusPlayerId !== undefined && o.playerId === focusPlayerId;
    const mClass = classifyMunition(o.estWeapon || '', undefined, o.kind);

    if (shouldThrottleRockets && !firedByFocus && o.kind === 'rocket') {
      const prevT = lastRocketByPlayer.get(o.playerId) ?? -999;
      if (o.timeSec - prevT < 1.8) continue;
      lastRocketByPlayer.set(o.playerId, o.timeSec);
    }

    const rad = (o.hdgDeg * Math.PI) / 180;
    const dirX = Math.sin(rad);
    const dirZ = Math.cos(rad);

    let endX = o.x;
    let endZ = o.z;
    let endY = 20;
    let tof = 12;

    if (mClass === 'arh') {
      const projKm = 18;
      endX = o.x + dirX * projKm;
      endZ = o.z + dirZ * projKm;
      endY = Math.max(400, o.altM * 0.85);
      tof = 18;

      // If an enemy track is inside the forward seeker cone 6..38 km out, steer cleanly toward its position
      let bestTarget: { x: number; y: number; z: number; d: number } | null = null;
      for (const tr of match.tracks ?? []) {
        if (tr.team === o.team) continue;
        if (o.timeSec + 8 < tr.startSec || o.timeSec > tr.endSec) continue;
        const s = sampleTrackAtTime(tr, Math.min(tr.endSec, o.timeSec + 12));
        if (!s) continue;
        const ddx = s.x - o.x;
        const ddz = s.z - o.z;
        const d = Math.hypot(ddx, ddz);
        if (d < 4 || d > 42) continue;
        const dot = (ddx * dirX + ddz * dirZ) / d;
        if (dot > 0.86 && (!bestTarget || d < bestTarget.d)) {
          bestTarget = { x: s.x, y: s.y, z: s.z, d };
        }
      }
      if (bestTarget) {
        endX = bestTarget.x;
        endZ = bestTarget.z;
        endY = bestTarget.y;
        tof = estimateFlightDurationSec('arh', bestTarget.d, o.altM, endY, o.estWeapon || '');
      }
    } else if (mClass === 'bomb') {
      const dropM = Math.max(200, o.altM);
      tof = clamp(Math.sqrt((2 * dropM) / 9.81) * 1.05, 4.5, 38);
      const speedKmS = Math.max(0.18, (o.spdKmh || 850) / 3600);
      const projKm = clamp(speedKmS * tof * 0.85, 1.5, 22);
      endX = o.x + dirX * projKm;
      endZ = o.z + dirZ * projKm;
      endY = 20;
    } else if (mClass === 'agm') {
      const projKm = o.altM > 2800 ? 16 : 8.5;
      endX = o.x + dirX * projKm;
      endZ = o.z + dirZ * projKm;
      endY = 20;
      tof = clamp(projKm / 0.34, 6, 36);
    } else {
      const projKm = 5.5;
      endX = o.x + dirX * projKm;
      endZ = o.z + dirZ * projKm;
      endY = Math.max(80, o.altM * 0.9);
      tof = 7.5;
    }

    const { pts, maxAltM } = synthesizeBallisticPoints(
      { x: o.x, y: o.altM, z: o.z },
      { x: endX, y: endY, z: endZ },
      o.timeSec,
      o.timeSec + tof,
      mClass,
      o.hdgDeg,
    );

    const slantKm = Math.hypot(endX - o.x, endZ - o.z, (endY - o.altM) / 1000);
    const ordWLabel = o.estWeapon
      ? canonicalWeaponLabel(o.estWeapon)
      : mClass === 'arh'
        ? 'BVR AAM'
        : mClass === 'bomb'
          ? 'Guided Bomb'
          : 'AGM / IR AAM';
    trajectories.push({
      id: `ord_${o.id}`,
      weapon: o.estWeapon || o.kind,
      weaponLabel: localizedWeaponLabel(ordWLabel),
      weaponKey: normalizeWeaponKey(ordWLabel),
      mClass,
      launchSec: o.timeSec,
      impactSec: o.timeSec + tof,
      fadeSec: o.timeSec + tof + 8,
      color: munitionColor(mClass, false, o.team === focusTeam),
      isLethal: false,
      killedFocus: false,
      killedEnemy: false,
      firedByFocus,
      firedByTeam: o.team,
      killerId: o.playerId,
      killerName: o.playerName,
      victimName: 'In-flight / Miss',
      category: 'ordnance',
      slantRangeKm: slantKm,
      maxAltM,
      pts,
    });
  }

  trajectories.sort((a, b) => a.launchSec - b.launchSec);
  return trajectories;
}

export function listSpecificMunitionTypes(all: BallisticTrajectory[]): SpecificMunitionStat[] {
  const byKey = new Map<string, SpecificMunitionStat>();
  for (const tr of all) {
    const key = tr.weaponKey || normalizeWeaponKey(tr.weaponLabel);
    if (!key) continue;
    const existing = byKey.get(key);
    if (existing) {
      existing.count++;
      if (tr.isLethal) existing.lethalCount++;
    } else {
      byKey.set(key, {
        key,
        label: tr.weaponLabel,
        mClass: tr.mClass,
        color: MUNITION_CLASS_META[tr.mClass].color,
        count: 1,
        lethalCount: tr.isLethal ? 1 : 0,
      });
    }
  }
  return Array.from(byKey.values()).sort((a, b) => {
    if (b.count !== a.count) return b.count - a.count;
    return a.label.localeCompare(b.label);
  });
}

export function filterBallistics(
  all: BallisticTrajectory[],
  opts: BallisticFilterOptions,
): BallisticTrajectory[] {
  const mode = (opts.mode || 'all') as MunitionMode;
  if (mode === 'off') return [];

  const rawTypes = (opts.types ?? []).map((t) => normalizeWeaponKey(t)).filter(Boolean);
  const classTokens = new Set<string>();
  const specificTokens: string[] = [];
  for (const tok of rawTypes) {
    if (BROAD_MUNITION_CLASSES.has(tok)) {
      classTokens.add(tok);
    } else {
      specificTokens.push(tok);
    }
  }
  const hasTypeFilter = classTokens.size > 0 || specificTokens.length > 0;

  return all.filter((tr) => {
    if (hasTypeFilter) {
      let matched = classTokens.has(tr.mClass);
      if (!matched && specificTokens.length > 0) {
        const keyCompact = tr.weaponKey.replace(/_/g, '');
        const rawCompact = normalizeWeaponKey(tr.weapon).replace(/_/g, '');
        matched = specificTokens.some((tok) => {
          if (tok === tr.weaponKey) return true;
          const tokCompact = tok.replace(/_/g, '');
          return (
            tokCompact.length >= 2 &&
            (keyCompact === tokCompact ||
              keyCompact.includes(tokCompact) ||
              rawCompact.includes(tokCompact))
          );
        });
      }
      if (!matched) return false;
    }
    switch (mode) {
      case 'player':
        return tr.firedByFocus || (opts.focusPlayerId !== undefined && tr.killerId === opts.focusPlayerId);
      case 'lethal_all':
        return tr.isLethal;
      case 'lethal_me':
        return tr.isLethal && tr.killedFocus;
      case 'lethal_enemy':
        return tr.isLethal && tr.killedEnemy;
      case 'all':
      default:
        return true;
    }
  });
}

export function sampleBallisticAtTime(traj: BallisticTrajectory, tSec: number): BallisticSample | null {
  if (tSec < traj.launchSec || tSec > traj.fadeSec || traj.pts.length < 2) return null;

  const pts = traj.pts;
  if (tSec >= traj.impactSec) {
    const last = pts[pts.length - 1];
    const prev = pts[pts.length - 2];
    const dt = Math.max(0.01, last.t - prev.t);
    const vx = (last.x - prev.x) / dt;
    const vy = (last.y - prev.y) / dt;
    const vz = (last.z - prev.z) / dt;
    const hSpd = Math.hypot(vx, vz) * 1000;
    const fadeWindow = Math.max(1, traj.fadeSec - traj.impactSec);
    return {
      x: last.x,
      y: last.y,
      z: last.z,
      vx,
      vy,
      vz,
      headingDeg: ((Math.atan2(vx, vz) * 180) / Math.PI + 360) % 360,
      pitchRad: Math.atan2(vy, Math.max(1, hSpd)),
      progress: 1,
      phase: 'fade',
      fadeAlpha: clamp(1 - (tSec - traj.impactSec) / fadeWindow, 0.08, 1),
    };
  }

  // Locate active segment
  let lo = 0;
  let hi = pts.length - 1;
  while (hi - lo > 1) {
    const mid = (lo + hi) >> 1;
    if (pts[mid].t <= tSec) lo = mid;
    else hi = mid;
  }
  const a = pts[lo];
  const b = pts[hi];
  const segDt = Math.max(0.001, b.t - a.t);
  const f = clamp((tSec - a.t) / segDt, 0, 1);

  const x = a.x + (b.x - a.x) * f;
  const y = a.y + (b.y - a.y) * f;
  const z = a.z + (b.z - a.z) * f;
  const vx = (b.x - a.x) / segDt;
  const vy = (b.y - a.y) / segDt;
  const vz = (b.z - a.z) / segDt;
  const hSpd = Math.hypot(vx, vz) * 1000;

  return {
    x,
    y,
    z,
    vx,
    vy,
    vz,
    headingDeg: ((Math.atan2(vx, vz) * 180) / Math.PI + 360) % 360,
    pitchRad: Math.atan2(vy, Math.max(1, hSpd)),
    progress: clamp((tSec - traj.launchSec) / Math.max(0.5, traj.impactSec - traj.launchSec), 0, 1),
    phase: 'flight',
    fadeAlpha: 1,
  };
}
