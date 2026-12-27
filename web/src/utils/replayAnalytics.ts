import { translate, categoryLabel } from '../i18n';
import type {
  AewRadar,
  AirfieldSite,
  BaseTarget,
  DeathAuditItem,
  DecodedMatch,
  FlightTrack,
  KillEvent,
  NEMapBundle,
  NukeBurst,
  PlayerStat,
  SamSite,
  ShipUnit,
} from '../types';
import type { BallisticTrajectory } from './ballistics';
import { formatCraftName } from './mapRender';
import { formatClock, formatGridKeypad } from './tactical';

export type SelectedReplayEntity =
  | { kind: 'player'; playerId: number }
  | { kind: 'sam'; sam: SamSite }
  | { kind: 'base'; base: BaseTarget }
  | { kind: 'ship'; ship: ShipUnit }
  | { kind: 'airfield'; airfield: AirfieldSite }
  | { kind: 'aew'; aew: AewRadar }
  | { kind: 'death'; death: DeathAuditItem; index: number }
  | { kind: 'nuke'; nuke: NukeBurst; index: number }
  | { kind: 'munition'; trajectory: BallisticTrajectory };

export interface PlayerTimelineItem {
  id: string;
  tSec: number;
  tFmt: string;
  kind: 'air' | 'ground' | 'sam' | 'naval' | 'nuke' | 'death';
  title: string;
  detail: string;
  x?: number;
  z?: number;
  color: string;
}

export interface PlayerDossier {
  player: PlayerStat;
  isFocus: boolean;
  isFriendly: boolean;
  rank: number;
  spm: number;
  activeMin: number;
  kdRatio: number;
  nukeCount: number;
  nukeKills: number;
  peakAltM: number;
  avgAltM: number;
  maxSpeedKmh: number;
  avgBvrKm: number;
  maxBvrKm: number;
  playstyle: string;
  strategySummary: string;
  topGrids: string[];
  weaponKills: { weapon: string; count: number }[];
  sorties: {
    index: number;
    craft: string;
    startSec: number;
    endSec: number;
    peakAltM: number;
    maxSpeedKmh: number;
    spawnX?: number;
    spawnZ?: number;
  }[];
  timeline: PlayerTimelineItem[];
}

export interface KillerBreakdownRow {
  key: string;
  killerLabel: string;
  weaponLabel: string;
  cat: string;
  count: number;
  avgAltM: number;
  sampleTimeSec: number;
  sampleX?: number;
  sampleZ?: number;
}

export interface EnrichedDeathItem extends DeathAuditItem {
  index: number;
  killerLabel: string;
  weaponLabel: string;
  gridLabel?: string;
  nearestSam?: { sam: SamSite; distKm: number };
  aiCause?: string;
  aiFix?: string;
}

export interface DeathAutopsyReport {
  totalDeaths: number;
  byCategory: { cat: string; count: number; pct: number; color: string }[];
  byKiller: KillerBreakdownRow[];
  avgDeathAltM: number;
  deaths: EnrichedDeathItem[];
}

export interface ScoreRackerProfile {
  player: PlayerStat;
  rank: number;
  isFriendly: boolean;
  isFocus: boolean;
  spm: number;
  nukeCount: number;
  nukeKills: number;
  peakAltM: number;
  avgAltM: number;
  avgBvrKm: number;
  playstyle: string;
  primaryEngine: string;
  whatTheyreDoing: string;
  topGrids: string[];
  topWeapons: string[];
  primaryTrackStartSec?: number;
  primaryPos?: [number, number];
}

export interface SamSiteAudit {
  sam: SamSite;
  systemKills: KillEvent[];
  nearbyKills: KillEvent[];
  focusDeathsHere: EnrichedDeathItem[];
  totalEvents: number;
}

export interface NarratorCue {
  id: string;
  tSec: number;
  endSec: number;
  speaker: 'AI ANALYST' | 'AWACS SKYEYE';
  tag: 'BRIEF' | 'PHASE' | 'KILL' | 'DEATH' | 'NUKE' | 'MVP' | 'INTEL';
  color: string;
  headline: string;
  text: string;
  spokenText: string;
  priority: number;
  focusX?: number;
  focusZ?: number;
  playerId?: number;
}

export function formatWeaponLabel(raw: string): string {
  return localizedWeaponLabel(canonicalWeaponLabel(raw));
}

export function localizedWeaponLabel(label: string): string {
  switch (label) {
    case 'Gun / Terrain':
    case 'Tactical Nuke':
    case 'Guided Bomb':
      return translate(label);
    default:
      return label;
  }
}

// Shared replay filters use the same weapon keys across languages.
export function canonicalWeaponLabel(raw: string): string {
  if (!raw) return 'Gun / Terrain';
  const s = raw.toLowerCase();
  // Tactical Nukes
  if (s.includes('b61_30kt')) return 'B61-30kt Nuke';
  if (s.includes('b61_5kt')) return 'B61-5kt Nuke';
  if (s.includes('b61')) return 'B61 Nuke';
  if (s.includes('rn_24') || s.includes('rn_28') || s.includes('rds_4')) return 'Tactical Nuke';
  // Specific ARH / BVR Missiles (ordered most-specific first)
  if (s.includes('aim_120d') || s.includes('aim120d')) return 'AIM-120D';
  if (s.includes('aim_120c_5') || s.includes('aim120c_5') || s.includes('aim_120c5')) return 'AIM-120C-5';
  if (s.includes('aim_120c') || s.includes('aim120c')) return 'AIM-120C';
  if (s.includes('aim_120b') || s.includes('aim120b')) return 'AIM-120B';
  if (s.includes('aim_120a') || s.includes('aim120a')) return 'AIM-120A';
  if (s.includes('aim_120') || s.includes('aim120')) return 'AIM-120';
  if (s.includes('aim_54c') || s.includes('aim54c')) return 'AIM-54C';
  if (s.includes('aim_54a') || s.includes('aim54a')) return 'AIM-54A';
  if (s.includes('aim_54') || s.includes('aim54')) return 'AIM-54 Phoenix';
  if (s.includes('fakour')) return 'Fakour-90';
  if (s.includes('r_77_1') || s.includes('r77_1')) return 'R-77-1';
  if (s.includes('r_77') || s.includes('r77')) return 'R-77';
  if (s.includes('r_27er')) return 'R-27ER';
  if (s.includes('r_27et')) return 'R-27ET';
  if (s.includes('pl15') || s.includes('pl_15')) return 'PL-15';
  if (s.includes('pl12a') || s.includes('pl_12a')) return 'PL-12A';
  if (s.includes('pl12') || s.includes('pl_12')) return 'PL-12';
  if (s.includes('sd_10') || s.includes('sd10')) return 'SD-10';
  if (s.includes('mica_ir')) return 'MICA-IR';
  if (s.includes('mica')) return 'MICA-EM';
  if (s.includes('meteor')) return 'Meteor';
  if (s.includes('aam_4') || s.includes('aam4')) return 'AAM-4';
  if (s.includes('derby')) return 'Derby';
  if (s.includes('aim_7p')) return 'AIM-7P';
  if (s.includes('aim_7m')) return 'AIM-7M';
  if (s.includes('aim_7f')) return 'AIM-7F';
  if (s.includes('aim_7')) return 'AIM-7';
  // Specific IR AAMs
  if (s.includes('aim9x') || s.includes('aim_9x')) return 'AIM-9X';
  if (s.includes('aim9m') || s.includes('aim_9m')) return 'AIM-9M';
  if (s.includes('aim9l') || s.includes('aim_9l')) return 'AIM-9L';
  if (s.includes('rvv_md2') || s.includes('r_74m2') || s.includes('r74m2')) return 'R-74M2';
  if (s.includes('r_73') || s.includes('r73')) return 'R-73';
  if (s.includes('pl10') || s.includes('pl_10')) return 'PL-10';
  if (s.includes('pl_8') || s.includes('pl8')) return 'PL-8';
  if (s.includes('aam_5') || s.includes('aam5')) return 'AAM-5';
  if (s.includes('aam_3') || s.includes('aam3')) return 'AAM-3';
  if (s.includes('magic_2') || s.includes('magic2')) return 'Magic 2';
  if (s.includes('python_4') || s.includes('python4')) return 'Python-4';
  if (s.includes('python_3') || s.includes('python3')) return 'Python-3';
  if (s.includes('iris_t') || s.includes('irist')) return 'IRIS-T';
  // Standoff AGMs / Anti-Ship / ARM
  if (s.includes('agm_154c1') || s.includes('agm154c1')) return 'AGM-154C1 JSOW';
  if (s.includes('agm_154a1') || s.includes('agm154a1')) return 'AGM-154A1 JSOW';
  if (s.includes('agm_154') || s.includes('agm154') || s.includes('jsow')) return 'AGM-154 JSOW';
  if (s.includes('agm_88g') || s.includes('aargm')) return 'AGM-88G AARGM-ER';
  if (s.includes('agm_88c')) return 'AGM-88C HARM';
  if (s.includes('agm_88') || s.includes('harm')) return 'AGM-88 HARM';
  if (s.includes('agm_84h') || s.includes('slamer')) return 'AGM-84H SLAM-ER';
  if (s.includes('agm_84') || s.includes('harpoon')) return 'AGM-84D Harpoon';
  if (s.includes('agm_65') || s.includes('maverick')) return 'AGM-65 Maverick';
  if (s.includes('kh_38mt')) return 'Kh-38MT';
  if (s.includes('kh_38ml')) return 'Kh-38ML';
  if (s.includes('kh_38')) return 'Kh-38MT/E';
  if (s.includes('kh_31ad')) return 'Kh-31AD AShM';
  if (s.includes('kh_31pd') || s.includes('kh_31p')) return 'Kh-31PD ARM';
  if (s.includes('kh_59mk')) return 'Kh-59MK';
  if (s.includes('kh_59')) return 'Kh-59M/MK2';
  if (s.includes('kd_88') || s.includes('kd88')) return 'KD-88';
  if (s.includes('brimstone')) return 'Brimstone';
  if (s.includes('aasm') || s.includes('hammer')) return 'AASM Hammer';
  // Guided / Ballistic Bombs
  if (s.includes('gbu_53') || s.includes('gbu53')) return 'GBU-53 SDB-II';
  if (s.includes('gbu_39') || s.includes('gbu39')) return 'GBU-39 SDB';
  if (s.includes('gbu_38')) return 'GBU-38 JDAM';
  if (s.includes('gbu_31')) return 'GBU-31 JDAM';
  if (s.includes('gbu_24')) return 'GBU-24';
  if (s.includes('gbu_15')) return 'GBU-15';
  if (s.includes('gbu_12')) return 'GBU-12';
  if (s.includes('kab_1500')) return 'KAB-1500';
  if (s.includes('kab_500')) return 'KAB-500';
  if (s.includes('fab_3000')) return 'FAB-3000';
  if (s.includes('fab_1500')) return 'FAB-1500';
  if (s.includes('fab_500')) return 'FAB-500';
  if (s.includes('ls_6')) return 'LS-6';
  // SAM / Naval Interceptors (including AI SAM model fallbacks when weapon string is empty)
  if (s.includes('5v55r') || s.includes('5p85se') || s.includes('s_300')) return '5V55R (S-300)';
  if (s.includes('95ya6') || s.includes('pantsyr') || s.includes('pantsir')) return '95Ya6 (Pantsir-S1)';
  if (s.includes('9m311') || s.includes('2s6')) return '9M311 (2S6 Tunguska)';
  if (s.includes('9m317') || s.includes('buk_m3')) return '9M317 (Buk-M3)';
  if (s.includes('aster') || s.includes('samp_t')) return 'Aster 30 (SAMP/T)';
  if (s.includes('vt_1') || s.includes('vt1') || s.includes('flarakrad') || s.includes('crotale')) return 'VT-1 (Crotale/FlaRakRad)';
  if (s.includes('fm_3000') || s.includes('fm3000')) return 'FM-3000 (HQ-17)';
  if (s.includes('rim_174') || s.includes('sm_6') || s.includes('sm6')) return 'SM-6 (DDG)';
  if (s.includes('rim_66') || s.includes('sm_2')) return 'SM-2 (DDG)';
  if (s.includes('hhq_16')) return 'HHQ-16 (DDG)';
  if (s.includes('hq_9')) return 'HQ-9';
  if (s.includes('hq_11')) return 'HQ-11';
  if (s.includes('mim_104') || s.includes('patriot')) return 'MIM-104 (Patriot)';
  return raw
    .replace(/^(us_|ussr_|su_|cn_|uk_|fr_|germ_|it_|jp_|sw_|il_|eu_|ir_)/i, '')
    .replace(/_ejection|_default|_launcher/gi, '')
    .replace(/_/g, ' ')
    .replace(/\b\w/g, (c) => c.toUpperCase())
    .trim();
}

export function formatUnitKillerLabel(raw: string): string {
  if (!raw) return translate('Terrain / Self');
  const s = raw.toLowerCase();
  if (s.includes('pantsyr') || s.includes('pantsir')) return 'Pantsir-S1 (SHORAD)';
  if (s.includes('2s6')) return '2S6 Tunguska (SHORAD)';
  if (s.includes('5p85se') || s.includes('5n63s') || s.includes('5n64s') || s.includes('s_300')) return 'S-300PMU (LR-SAM)';
  if (s.includes('buk_m3') || s.includes('9a317')) return 'Buk-M3 (LR-SAM)';
  if (s.includes('buk_m1') || s.includes('9a310')) return 'Buk-M1 (SAM)';
  if (s.includes('samp_t')) return 'SAMP/T (LR-SAM)';
  if (s.includes('crotale')) return 'Crotale NG (SHORAD)';
  if (s.includes('flarakrad')) return 'FlaRakRad (SHORAD)';
  if (s.includes('hq_11')) return 'HQ-11 (SHORAD)';
  if (s.includes('m901') || s.includes('patriot')) return 'Patriot (LR-SAM)';
  if (s.includes('type_03') || s.includes('chusam')) return 'Type 03 (LR-SAM)';
  if (s.includes('destroyer') || s.includes('cruiser') || s.includes('fujian') || s.includes('ford') || s.includes('halsey') || s.includes('type052')) {
    return raw.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
  return raw;
}

export function deathCatColor(cat: string): string {
  switch (cat) {
    case 'SHORAD':
      return '#f97316';
    case 'LR-SAM':
      return '#ef4444';
    case 'Player Air':
      return '#ff2e97';
    case 'AI Ship':
      return '#38bdf8';
    default:
      return '#94a3b8';
  }
}

function inferPlaystyle(
  p: PlayerStat,
  nukeCount: number,
  avgAltM: number,
  avgBvrKm: number,
  weaponCounts: Map<string, number>,
): { playstyle: string; primaryEngine: string } {
  const weaponsStr = Array.from(weaponCounts.keys()).join(' ').toLowerCase();
  const totalGround = p.groundKills + p.samKills;

  if (nukeCount >= 2) {
    return {
      playstyle: translate('Nuke Striker'),
      primaryEngine: `${nukeCount}x B61 Nukes · ${totalGround} Gnd / ${p.airKills} Air`,
    };
  }
  if (p.navalKills >= 2) {
    return {
      playstyle: translate('Anti-Ship Hunter'),
      primaryEngine: translate('{ships} Ships Sunk · {ground} Gnd / {air} Air', { ships: p.navalKills, ground: totalGround, air: p.airKills }),
    };
  }
  if (p.samKills >= 5 || weaponsStr.includes('jsow') || weaponsStr.includes('154') || weaponsStr.includes('kh_31p')) {
    return {
      playstyle: translate('SEAD Specialist'),
      primaryEngine: translate('{sams} SAMs · {ground} Gnd / {air} Air', { sams: p.samKills, ground: totalGround, air: p.airKills }),
    };
  }
  if (p.airKills >= 6 && p.airKills >= totalGround * 0.7) {
    return {
      playstyle: avgBvrKm >= 14 || avgAltM >= 4500 ? translate('BVR Air Superiority') : translate('CAP Dogfighter'),
      primaryEngine: `${p.airKills} Air Kills${avgBvrKm > 1 ? ` (avg ${avgBvrKm.toFixed(1)} km)` : ''}`,
    };
  }
  if (totalGround >= 10 || p.damageZone >= 1500) {
    return {
      playstyle: nukeCount === 1 ? translate('Nuke & Strike') : translate('Ground / Depot Striker'),
      primaryEngine: `${totalGround} Ground${p.samKills > 0 ? ` (${p.samKills} SAM)` : ''}${nukeCount ? ' + 1 Nuke' : ''}`,
    };
  }
  if (p.airKills >= 3 && totalGround >= 3) {
    return {
      playstyle: translate('Multi-Role Carry'),
      primaryEngine: `${p.airKills} Air · ${totalGround} Ground`,
    };
  }
  return {
    playstyle: p.airKills >= totalGround ? translate('Fighter CAP') : translate('Strike Support'),
    primaryEngine: `${p.airKills}A / ${totalGround}G${p.navalKills ? ` / ${p.navalKills}N` : ''}`,
  };
}

function computeTrackMetrics(
  tracks: FlightTrack[],
  minKm: number,
  spanKm: number,
): { peakAltM: number; avgAltM: number; maxSpeedKmh: number; activeMin: number; topGrids: string[] } {
  let peakAltM = 0;
  let maxSpeedKmh = 0;
  let altSum = 0;
  let altN = 0;
  let activeSec = 0;
  const gridCounts = new Map<string, number>();

  for (const tr of tracks) {
    if (tr.peakAltM > peakAltM) peakAltM = tr.peakAltM;
    if (tr.maxSpeedKmh > maxSpeedKmh) maxSpeedKmh = tr.maxSpeedKmh;
    if (tr.endSec > tr.startSec) activeSec += tr.endSec - tr.startSec;

    const pts = tr.pts ?? [];
    for (let i = 0; i < pts.length; i++) {
      const pt = pts[i];
      if (pt.j) continue;
      if (pt.y > 40 && pt.y < 22000) {
        altSum += pt.y;
        altN++;
      }
      if (i % 3 === 0 && Math.abs(pt.x) < 250 && Math.abs(pt.z) < 250) {
        const g = formatGridKeypad(pt.x, pt.z, minKm, spanKm).grid;
        gridCounts.set(g, (gridCounts.get(g) ?? 0) + 1);
      }
    }
  }

  const topGrids = Array.from(gridCounts.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 3)
    .map(([g]) => g);

  return {
    peakAltM,
    avgAltM: altN > 0 ? altSum / altN : 0,
    maxSpeedKmh,
    activeMin: Math.max(0.5, activeSec / 60),
    topGrids,
  };
}

export function buildPlayerDossier(
  match: DecodedMatch,
  playerId: number,
  bundle?: NEMapBundle,
): PlayerDossier | null {
  const sorted = [...(match.players ?? [])].sort((a, b) => b.score - a.score);
  const rankIdx = sorted.findIndex((p) => p.playerId === playerId);
  const player = rankIdx >= 0 ? sorted[rankIdx] : match.players?.find((p) => p.playerId === playerId);
  if (!player) return null;

  const myTeam = match.review?.team || 2;
  const minKm = bundle?.minKm ?? -Math.max(65.536, (match.header.mapSpanKm || 131.072) / 2);
  const spanKm = bundle?.spanKm ?? Math.max(131.072, match.header.mapSpanKm || 131.072);

  const playerTracks = (match.tracks ?? []).filter((tr) => tr.playerId === playerId);
  const tm = computeTrackMetrics(playerTracks, minKm, spanKm);
  const matchMin = Math.max(1, (match.header.durationS || 60) / 60);
  const spm = player.score / Math.min(matchMin, Math.max(tm.activeMin, matchMin * 0.45));

  const weaponMap = new Map<string, number>();
  const timeline: PlayerTimelineItem[] = [];
  let bvrSum = 0;
  let bvrN = 0;
  let maxBvrKm = 0;

  for (const k of match.kills ?? []) {
    if (k.killerId === playerId && k.category !== 'nuke') {
      const wLbl = formatWeaponLabel(k.weapon);
      weaponMap.set(wLbl, (weaponMap.get(wLbl) ?? 0) + 1);
      if (k.category === 'air' && k.slantRangeKm && k.slantRangeKm > 0.5) {
        bvrSum += k.slantRangeKm;
        bvrN++;
        if (k.slantRangeKm > maxBvrKm) maxBvrKm = k.slantRangeKm;
      }
      timeline.push({
        id: `k_${k.id}`,
        tSec: k.timeSec,
        tFmt: k.timeFmt,
        kind: (k.category as PlayerTimelineItem['kind']) || 'ground',
        title: translate('Destroyed {target}', { target: k.victimName || formatUnitKillerLabel(k.victimModel) }),
        detail: `${wLbl}${k.slantRangeKm ? ` · ${k.slantRangeKm.toFixed(1)} km` : ''} [${k.category}]`,
        x: k.hasVPos ? k.vx : k.hasKPos ? k.kx : undefined,
        z: k.hasVPos ? k.vz : k.hasKPos ? k.kz : undefined,
        color: k.category === 'air' ? '#34d399' : k.category === 'sam' ? '#fb923c' : k.category === 'naval' ? '#38bdf8' : '#facc15',
      });
    } else if (k.victimId === playerId) {
      timeline.push({
        id: `d_${k.id}`,
        tSec: k.timeSec,
        tFmt: k.timeFmt,
        kind: 'death',
        title: translate('Shot down by {killer}', { killer: k.killerName || formatUnitKillerLabel(k.killerModel) }),
        detail: `${formatWeaponLabel(k.weapon)}${k.vAlt ? ` @ ${Math.round(k.vAlt)}m` : ''}${k.slantRangeKm ? ` · ${k.slantRangeKm.toFixed(1)} km` : ''}`,
        x: k.hasVPos ? k.vx : undefined,
        z: k.hasVPos ? k.vz : undefined,
        color: '#fb7185',
      });
    }
  }

  let nukeCount = 0;
  let nukeKills = 0;
  for (const nb of match.nukes ?? []) {
    if (nb.killer === player.name) {
      nukeCount++;
      nukeKills += nb.kills;
      const wLbl = formatWeaponLabel(nb.weapon);
      weaponMap.set(wLbl, (weaponMap.get(wLbl) ?? 0) + nb.kills);
      timeline.push({
        id: `nb_${nb.timeSec}_${nukeCount}`,
        tSec: nb.timeSec,
        tFmt: nb.timeFmt,
        kind: 'nuke',
        title: translate('NUKE DROP #{index} ({count} kills)', { index: nukeCount, count: nb.kills }),
        detail: wLbl,
        x: nb.x,
        z: nb.z,
        color: '#facc15',
      });
    }
  }

  timeline.sort((a, b) => a.tSec - b.tSec);
  const avgBvrKm = bvrN > 0 ? bvrSum / bvrN : 0;
  const { playstyle, primaryEngine } = inferPlaystyle(player, nukeCount, tm.avgAltM, avgBvrKm, weaponMap);

  const craftsStr = (player.crafts ?? []).slice(0, 2).map(formatCraftName).join(' / ') || translate('Unknown aircraft');
  const gridsStr = tm.topGrids.length > 0 ? ' ' + translate('centered on {grids}', { grids: tm.topGrids.join(', ') }) : '';
  const altStr = tm.avgAltM > 0 ? ` averaging ${Math.round(tm.avgAltM)}m (peak ${Math.round(tm.peakAltM)}m)` : '';
  const strategySummary = translate('Flew {craft}{alt}{grids}. {detail}.', { craft: craftsStr, alt: altStr, grids: gridsStr, detail: primaryEngine });

  const sorties = playerTracks.map((tr, i) => ({
    index: i + 1,
    craft: formatCraftName(tr.modelName),
    startSec: tr.startSec,
    endSec: tr.endSec,
    peakAltM: tr.peakAltM,
    maxSpeedKmh: tr.maxSpeedKmh,
    spawnX: tr.pts?.[0]?.x,
    spawnZ: tr.pts?.[0]?.z,
  }));

  const weaponKills = Array.from(weaponMap.entries())
    .map(([weapon, count]) => ({ weapon, count }))
    .sort((a, b) => b.count - a.count);

  return {
    player,
    isFocus: player.playerId === match.review?.playerId,
    isFriendly: player.team === myTeam,
    rank: rankIdx >= 0 ? rankIdx + 1 : 0,
    spm,
    activeMin: tm.activeMin,
    kdRatio: player.deaths > 0 ? (player.airKills + player.groundKills + player.navalKills) / player.deaths : player.airKills + player.groundKills + player.navalKills,
    nukeCount,
    nukeKills,
    peakAltM: tm.peakAltM,
    avgAltM: tm.avgAltM,
    maxSpeedKmh: tm.maxSpeedKmh,
    avgBvrKm,
    maxBvrKm,
    playstyle,
    strategySummary,
    topGrids: tm.topGrids,
    weaponKills,
    sorties,
    timeline,
  };
}

export function buildDeathAutopsy(match: DecodedMatch, bundle?: NEMapBundle): DeathAutopsyReport {
  const rawDeaths = match.review?.deathsDetail ?? [];
  const myTeam = match.review?.team || 2;
  const enemySams = (bundle?.sams ?? []).filter((s) => s.team !== myTeam);
  const aiReviews = match.aiAnalysis?.deathReviews ?? [];
  const minKm = bundle?.minKm ?? -65.536;
  const spanKm = bundle?.spanKm ?? 131.072;

  const catCounts = new Map<string, number>();
  const killerMap = new Map<
    string,
    { killerLabel: string; weaponLabel: string; cat: string; count: number; altSum: number; altN: number; sampleTimeSec: number; sampleX?: number; sampleZ?: number }
  >();

  let altSum = 0;
  let altN = 0;

  const deaths: EnrichedDeathItem[] = rawDeaths.map((d, idx) => {
    const cat = d.cat || 'Other';
    catCounts.set(cat, (catCounts.get(cat) ?? 0) + 1);
    if (d.altM > 0) {
      altSum += d.altM;
      altN++;
    }

    const killerLabel = formatUnitKillerLabel(d.killer);
    const weaponLabel = formatWeaponLabel(d.weapon);
    const kKey = `${cat}|${killerLabel}|${weaponLabel}`;
    const existing = killerMap.get(kKey);
    if (existing) {
      existing.count++;
      if (d.altM > 0) {
        existing.altSum += d.altM;
        existing.altN++;
      }
    } else {
      killerMap.set(kKey, {
        killerLabel,
        weaponLabel,
        cat,
        count: 1,
        altSum: d.altM > 0 ? d.altM : 0,
        altN: d.altM > 0 ? 1 : 0,
        sampleTimeSec: d.timeSec,
        sampleX: d.x,
        sampleZ: d.z,
      });
    }

    let nearestSam: { sam: SamSite; distKm: number } | undefined;
    let gridLabel: string | undefined;
    if (typeof d.x === 'number' && typeof d.z === 'number' && Number.isFinite(d.x) && Number.isFinite(d.z)) {
      if (bundle) {
        gridLabel = formatGridKeypad(d.x, d.z, minKm, spanKm).full;
      }
      for (const s of enemySams) {
        const dist = Math.hypot(d.x - s.x, d.z - s.z);
        if (!nearestSam || dist < nearestSam.distKm) {
          nearestSam = { sam: s, distKm: dist };
        }
      }
    }

    const matchedAI = aiReviews.find((r) => Math.abs(r.timeSec - d.timeSec) <= 8);

    return {
      ...d,
      index: idx + 1,
      killerLabel,
      weaponLabel,
      gridLabel,
      nearestSam,
      aiCause: matchedAI?.cause,
      aiFix: matchedAI?.fix,
    };
  });

  const totalDeaths = deaths.length;
  const byCategory = Array.from(catCounts.entries())
    .map(([cat, count]) => ({
      cat,
      count,
      pct: totalDeaths > 0 ? Math.round((count / totalDeaths) * 100) : 0,
      color: deathCatColor(cat),
    }))
    .sort((a, b) => b.count - a.count);

  const byKiller: KillerBreakdownRow[] = Array.from(killerMap.entries())
    .map(([key, v]) => ({
      key,
      killerLabel: v.killerLabel,
      weaponLabel: v.weaponLabel,
      cat: v.cat,
      count: v.count,
      avgAltM: v.altN > 0 ? v.altSum / v.altN : 0,
      sampleTimeSec: v.sampleTimeSec,
      sampleX: v.sampleX,
      sampleZ: v.sampleZ,
    }))
    .sort((a, b) => b.count - a.count);

  return {
    totalDeaths,
    byCategory,
    byKiller,
    avgDeathAltM: altN > 0 ? altSum / altN : 0,
    deaths,
  };
}

export function buildScoreRackersReport(match: DecodedMatch, bundle?: NEMapBundle): ScoreRackerProfile[] {
  const sorted = [...(match.players ?? [])].sort((a, b) => b.score - a.score).slice(0, 12);
  const out: ScoreRackerProfile[] = [];

  for (const p of sorted) {
    const d = buildPlayerDossier(match, p.playerId, bundle);
    if (!d) continue;

    const topWeapons = d.weaponKills.slice(0, 3).map((w) => `${w.weapon} (${w.count})`);
    const firstSortie = d.sorties[0];
    const primaryPos: [number, number] | undefined =
      firstSortie && typeof firstSortie.spawnX === 'number' && typeof firstSortie.spawnZ === 'number'
        ? [firstSortie.spawnX, firstSortie.spawnZ]
        : undefined;

    out.push({
      player: d.player,
      rank: d.rank,
      isFriendly: d.isFriendly,
      isFocus: d.isFocus,
      spm: d.spm,
      nukeCount: d.nukeCount,
      nukeKills: d.nukeKills,
      peakAltM: d.peakAltM,
      avgAltM: d.avgAltM,
      avgBvrKm: d.avgBvrKm,
      playstyle: d.playstyle,
      primaryEngine: d.strategySummary,
      whatTheyreDoing: d.strategySummary,
      topGrids: d.topGrids,
      topWeapons,
      primaryTrackStartSec: firstSortie?.startSec,
      primaryPos,
    });
  }
  return out;
}

export function buildSamSiteAudit(match: DecodedMatch, sam: SamSite, myTeam: number): SamSiteAudit {
  const sysLower = sam.sys.toLowerCase();
  const covLower = sam.cov.toLowerCase();
  const matchSys = (modelOrWeapon: string) => {
    const s = (modelOrWeapon || '').toLowerCase();
    if (sysLower.includes('s-300') && (s.includes('5p85') || s.includes('5v55') || s.includes('s_300'))) return true;
    if (sysLower.includes('buk') && (s.includes('buk') || s.includes('9m317') || s.includes('9a310'))) return true;
    if (sysLower.includes('samp') && (s.includes('samp') || s.includes('aster'))) return true;
    if (sysLower.includes('patriot') && (s.includes('m901') || s.includes('mim_104'))) return true;
    if (covLower.includes('pantsir') && (s.includes('pantsyr') || s.includes('95ya6'))) return true;
    if (covLower.includes('2s6') && (s.includes('2s6') || s.includes('9m311'))) return true;
    if (covLower.includes('crotale') && (s.includes('crotale') || s.includes('vt_1'))) return true;
    return false;
  };

  const systemKills: KillEvent[] = [];
  const nearbyKills: KillEvent[] = [];

  for (const k of match.kills ?? []) {
    const isSamKiller = k.killerTeam === sam.team && (matchSys(k.killerModel) || matchSys(k.weapon));
    if (isSamKiller) {
      systemKills.push(k);
    }
    if (k.hasVPos && typeof k.vx === 'number' && typeof k.vz === 'number') {
      const dist = Math.hypot(k.vx - sam.x, k.vz - sam.z);
      if (dist <= Math.max(15, sam.rangeKm * 0.65)) {
        nearbyKills.push(k);
      }
    }
  }

  const autopsy = buildDeathAutopsy(match);
  const focusDeathsHere = autopsy.deaths.filter((d) => {
    if (sam.team === myTeam) return false;
    if (typeof d.x === 'number' && typeof d.z === 'number') {
      const dist = Math.hypot(d.x - sam.x, d.z - sam.z);
      if (dist <= Math.max(16, sam.rangeKm)) {
        if (d.cat === 'LR-SAM' || d.cat === 'SHORAD') return true;
      }
    }
    return false;
  });

  return {
    sam,
    systemKills: systemKills.slice(0, 30),
    nearbyKills: nearbyKills.slice(0, 25),
    focusDeathsHere,
    totalEvents: systemKills.length + focusDeathsHere.length,
  };
}

export function buildNarratorScript(match: DecodedMatch, bundle?: NEMapBundle): NarratorCue[] {
  const cues: NarratorCue[] = [];
  const focusName = match.review?.playerName || translate('Pilot');
  const focusId = match.review?.playerId;
  const ai = match.aiAnalysis;
  const durationS = Math.max(60, match.header.durationS || 60);

  // 1. Opening Briefing Cue
  const introStart = Math.max(0, Math.min(25, (match.tracks?.find((t) => t.playerId === focusId)?.startSec ?? 0)));
  const introText = ai?.headline
    ? `${match.meta.mapLabel || match.header.level}: ${ai.headline}`
    : translate('{map} ({mode}). {pilot} finished #{rank} of {total} with {score} points — {air} air, {ground} ground, {deaths} deaths.', { map: match.meta.mapLabel || match.header.level, mode: match.header.gameType === 'nuclear_escalation' ? translate('Nuclear Escalation') : translate('Air RB'), pilot: focusName, rank: match.review.overallRank, total: match.review.totalPlayers, score: match.review.score, air: match.review.airKills, ground: match.review.groundKills, deaths: match.review.deaths });
  cues.push({
    id: 'brief_intro',
    tSec: introStart,
    endSec: introStart + 28,
    speaker: ai ? 'AI ANALYST' : 'AWACS SKYEYE',
    tag: 'BRIEF',
    color: '#38bdf8',
    headline: translate('MISSION DEBRIEF · {map}', { map: match.meta.mapLabel || match.header.level }),
    text: introText,
    spokenText: introText,
    priority: 100,
    playerId: focusId,
  });

  // 2. AI Published Phases (highest narrative quality!)
  if (ai?.phases) {
    ai.phases.forEach((ph, idx) => {
      cues.push({
        id: `ai_phase_${idx}`,
        tSec: ph.startSec,
        endSec: Math.min(ph.endSec, ph.startSec + 42),
        speaker: 'AI ANALYST',
        tag: 'PHASE',
        color: '#22d3ee',
        headline: ph.title,
        text: ph.summary,
        spokenText: `${ph.title}. ${ph.summary}`,
        priority: 85,
        focusX: ph.focusX,
        focusZ: ph.focusZ,
      });
    });
  }

  // 3. AI Published Death Reviews or Deterministic Death Autopsy
  const autopsy = buildDeathAutopsy(match, bundle);
  for (const d of autopsy.deaths) {
    const tCue = Math.max(0, d.timeSec - 4);
    const causeBit = d.aiCause
      ? `${d.aiCause} ${translate('Fix:')} ${d.aiFix || ''}`
      : translate('Downed by {killer} ({weapon}) at {alt} meters{grid}{sam}.', { killer: d.killerLabel, weapon: d.weaponLabel, alt: Math.round(d.altM), grid: d.gridLabel ? ' ' + translate('over {grid}', { grid: d.gridLabel }) : '', sam: d.nearestSam ? ', ' + translate('{distance} km from {site}', { distance: d.nearestSam.distKm.toFixed(1), site: d.nearestSam.sam.lbl }) : '' });
    cues.push({
      id: `death_${d.index}_${Math.round(d.timeSec)}`,
      tSec: tCue,
      endSec: d.timeSec + 18,
      speaker: d.aiCause ? 'AI ANALYST' : 'AWACS SKYEYE',
      tag: 'DEATH',
      color: '#fb7185',
      headline: translate('AIRCRAFT LOST · {killer} ({cat})', { killer: d.killerLabel, cat: categoryLabel(d.cat) }),
      text: causeBit,
      spokenText: translate('Warning, {pilot} shot down by {killer} using {weapon}. {fix}', { pilot: focusName, killer: d.killerLabel, weapon: d.weaponLabel, fix: d.aiFix ? d.aiFix : '' }),
      priority: 95,
      focusX: d.x,
      focusZ: d.z,
      playerId: focusId,
    });
  }

  // 4. Nuclear Detonations (always dramatic Ace Combat moments!)
  (match.nukes ?? []).forEach((nb, idx) => {
    const isMine = nb.killer === focusName;
    const wLbl = formatWeaponLabel(nb.weapon);
    cues.push({
      id: `nuke_${idx}_${Math.round(nb.timeSec)}`,
      tSec: Math.max(0, nb.timeSec - 3),
      endSec: nb.timeSec + 20,
      speaker: 'AWACS SKYEYE',
      tag: 'NUKE',
      color: '#facc15',
      headline: isMine ? translate('TACTICAL NUKE IMPACT · {count} KILLS', { count: nb.kills }) : translate('NUCLEAR DETONATION · {pilot} ({count}k)', { pilot: nb.killer, count: nb.kills }),
      text: translate('{pilot} detonated {weapon} at {time}. Targets destroyed: {count}.', { pilot: nb.killer, weapon: wLbl, time: formatClock(nb.timeSec), count: nb.kills }),
      spokenText: isMine
        ? translate('Flash, flash, flash! {pilot} detonated a {weapon}, {count} targets destroyed.', { pilot: focusName, weapon: wLbl, count: nb.kills })
        : translate('Caution, nuclear detonation by {pilot}, {count} units destroyed.', { pilot: nb.killer, count: nb.kills }),
      priority: isMine ? 98 : 88,
      focusX: nb.x,
      focusZ: nb.z,
    });
  });

  // 5. Notable Focus Player Air & SAM Kills (de-duplicated within 25s bursts)
  let lastKillCueSec = -999;
  const focusKills = (match.kills ?? []).filter(
    (k) => k.killerId === focusId && (k.category === 'air' || k.category === 'sam' || k.category === 'naval'),
  );
  for (const k of focusKills) {
    if (k.timeSec - lastKillCueSec < 28) continue;
    lastKillCueSec = k.timeSec;
    const wLbl = formatWeaponLabel(k.weapon);
    const victim = k.victimName || formatUnitKillerLabel(k.victimModel);
    const rngStr = k.slantRangeKm && k.slantRangeKm > 1 ? ' ' + translate('from {distance} km', { distance: k.slantRangeKm.toFixed(1) }) : '';
    cues.push({
      id: `fkill_${k.id}`,
      tSec: Math.max(0, k.timeSec - 2),
      endSec: k.timeSec + 14,
      speaker: 'AWACS SKYEYE',
      tag: 'KILL',
      color: '#34d399',
      headline: k.category === 'air' ? translate('SPLASH ONE · {victim}', { victim }) : translate('{category} KILL · {victim}', { category: k.category.toUpperCase(), victim }),
      text: translate('{pilot} eliminated {victim} with {weapon}{range}.', { pilot: focusName, victim, weapon: wLbl, range: rngStr }),
      spokenText: k.category === 'air'
        ? translate('Splash one! {pilot} downed {victim} with {weapon}{range}.', { pilot: focusName, victim, weapon: wLbl, range: rngStr })
        : translate('Good hit on {victim} with {weapon}.', { victim, weapon: wLbl }),
      priority: k.category === 'air' ? 80 : 72,
      focusX: k.hasVPos ? k.vx : k.hasKPos ? k.kx : undefined,
      focusZ: k.hasVPos ? k.vz : k.hasKPos ? k.kz : undefined,
      playerId: focusId,
    });
  }

  // 6. AI Timeline Annotations (if any weren't already covered)
  for (const ann of ai?.annotations ?? []) {
    if (cues.some((c) => Math.abs(c.tSec - ann.tSec) < 8 && c.priority >= 88)) continue;
    cues.push({
      id: `ann_${ann.id}`,
      tSec: ann.tSec,
      endSec: ann.tSec + 18,
      speaker: 'AI ANALYST',
      tag: 'INTEL',
      color: ann.color || '#a855f7',
      headline: ann.label,
      text: ann.note || ann.label,
      spokenText: `${ann.label}. ${ann.note || ''}`,
      priority: 82,
      focusX: ann.x,
      focusZ: ann.z,
    });
  }

  // 7. Mid-match Top Enemy MVP Intel callout (if match > 3 min)
  const topEnemy = (match.enemy?.topGroundKillers?.[0] || match.enemy?.topAirKillers?.[0]);
  if (topEnemy && durationS > 180) {
    const midT = Math.min(durationS * 0.35, 600);
    const aiEnemy = ai?.enemyIntel?.find((e) => e.name.toLowerCase().includes(topEnemy.name.toLowerCase()));
    cues.push({
      id: 'mvp_intel',
      tSec: midT,
      endSec: midT + 25,
      speaker: aiEnemy ? 'AI ANALYST' : 'AWACS SKYEYE',
      tag: 'MVP',
      color: '#e879f9',
      headline: translate('HOSTILE MVP WATCH · {pilot}', { pilot: topEnemy.name }),
      text: aiEnemy
        ? `${aiEnemy.strategy} Counter: ${aiEnemy.counter}`
        : translate('Enemy score leader {pilot} ({score} pts · {style}) running {craft} — {air}A / {ground}G.', { pilot: topEnemy.name, score: topEnemy.score, style: topEnemy.playstyle, craft: topEnemy.crafts?.slice(0, 2).map(formatCraftName).join(', '), air: topEnemy.airKills, ground: topEnemy.groundKills }),
      spokenText: translate('Intel update on enemy leader {pilot}. {intel}', { pilot: topEnemy.name, intel: aiEnemy ? aiEnemy.counter : translate('Playstyle: {style}.', { style: topEnemy.playstyle }) }),
      priority: 76,
    });
  }

  // Sort chronologically and resolve overlapping priorities cleanly
  cues.sort((a, b) => a.tSec - b.tSec || b.priority - a.priority);
  const deduped: NarratorCue[] = [];
  for (const c of cues) {
    const prev = deduped[deduped.length - 1];
    if (prev && Math.abs(c.tSec - prev.tSec) < 4) {
      if (c.priority > prev.priority) {
        deduped[deduped.length - 1] = c;
      }
      continue;
    }
    deduped.push(c);
  }
  return deduped;
}
