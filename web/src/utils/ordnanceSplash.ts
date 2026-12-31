import { translate } from '../i18n';
import type { AircraftProfile, NEMapBundle, SamRotationLock, SamSite, SubUnitOffset } from '../types';

/**
 * Rigidly rotates SAM pad vehicle offsets (T, S, L) in the horizontal XZ plane by deltaDeg
 * while keeping static SHORAD cover foundations (C) and other fixed units untouched.
 * Mirrors Go live8111.RotateSubUnits exactly.
 */
export function rotateSubUnitOffset(sub: SubUnitOffset, deltaDeg: number): SubUnitOffset {
  const role = sub.role.toUpperCase();
  if (role !== 'T' && role !== 'S' && role !== 'L') {
    return sub;
  }
  const rad = (deltaDeg * Math.PI) / 180;
  const c = Math.cos(rad);
  const s = Math.sin(rad);
  return {
    ...sub,
    dxM: sub.dxM * c - sub.dzM * s,
    dzM: sub.dxM * s + sub.dzM * c,
  };
}

export interface SamOrbitGeometry {
  radarRings: { rM: number; role: 'T' | 'S'; label: string }[];
  radarMinM: number;
  radarMaxM: number;
  launcherMinM: number;
  launcherMaxM: number;
}

/**
 * Computes the exact probability orbit rings for a randomly rotated SAM pad
 * directly from its datamined 2.63.0.54+ template offsets.
 */
export function getSamOrbitGeometry(site: SamSite): SamOrbitGeometry {
  const radarRings: { rM: number; role: 'T' | 'S'; label: string }[] = [];
  let tIdx = 0;
  let sIdx = 0;
  let launcherMinM = Infinity;
  let launcherMaxM = 0;

  for (const u of site.subs ?? []) {
    const role = u.role.toUpperCase();
    const rM = Math.hypot(u.dxM, u.dzM);
    if (role === 'T') {
      tIdx++;
      radarRings.push({ rM, role: 'T', label: `T${tIdx} ${Math.round(rM)}m` });
    } else if (role === 'S') {
      sIdx++;
      radarRings.push({ rM, role: 'S', label: `S${sIdx} ${Math.round(rM)}m` });
    } else if (role === 'L') {
      if (rM < launcherMinM) launcherMinM = rM;
      if (rM > launcherMaxM) launcherMaxM = rM;
    }
  }
  radarRings.sort((a, b) => a.rM - b.rM);
  const radarMinM = radarRings.length > 0 ? radarRings[0].rM : 55;
  const radarMaxM = radarRings.length > 0 ? radarRings[radarRings.length - 1].rM : 95;
  return {
    radarRings,
    radarMinM,
    radarMaxM,
    launcherMinM: Number.isFinite(launcherMinM) ? launcherMinM : 130,
    launcherMaxM: launcherMaxM > 0 ? launcherMaxM : 160,
  };
}

export interface OrdnanceSplashProfile {
  id: string;
  name: string;
  shortName: string;
  kind: 'glide_gps' | 'standoff_cruise' | 'arm' | 'lgb' | 'dumb_bombs';
  lethalM: number;
  damageM: number;
  note: string;
  tags: string[];
}

export const ORDNANCE_SPLASH_PROFILES: OrdnanceSplashProfile[] = [
  {
    id: 'jsow_c',
    name: 'AGM-154C JSOW',
    shortName: 'JSOW-C',
    kind: 'glide_gps',
    lethalM: 22,
    damageM: 38,
    get note() { return translate('Precision HE unitary glide bomb'); },
    tags: ['jsow', 'agm-154', 'agm_154', 'fa_18', 'f_18', 'f_15', 'f_16'],
  },
  {
    id: 'jsow_cluster',
    name: 'AGM-154A / GB6A Cluster',
    shortName: 'Cluster',
    kind: 'glide_gps',
    lethalM: 52,
    damageM: 75,
    get note() { return translate('Wide submunition saturation footprint'); },
    tags: ['cluster', 'gb6', 'gb-6', 'gb6a', 'agm-154a', 'j_15', 'j_10', 'jh_7', 'fa_18'],
  },
  {
    id: 'sdb',
    name: 'GBU-39 / GBU-53 SDB',
    shortName: 'SDB',
    kind: 'glide_gps',
    lethalM: 12,
    damageM: 22,
    get note() { return translate('Small diameter bomb — tight CEP needed'); },
    tags: ['sdb', 'gbu-39', 'gbu_39', 'gbu-53', 'gbu_53', 'f_15ex', 'f_35', 'f_16'],
  },
  {
    id: 'jdam_500',
    name: '500 lb JDAM / KAB-500S / AASM',
    shortName: '500lb',
    kind: 'glide_gps',
    lethalM: 20,
    damageM: 34,
    get note() { return translate('Standard 250 kg GPS/INS warhead'); },
    tags: ['gbu-38', 'gbu_38', 'kab-500', 'kab_500', 'paveway iv', 'aasm', 'ls-6', 'hammers', 'f_35', 'rafale', 'typhoon', 'ef_2000', 'su_30', 'su_34', 'j_15'],
  },
  {
    id: 'jdam_1000',
    name: '1000 lb JDAM / GBU-32',
    shortName: '1000lb',
    kind: 'glide_gps',
    lethalM: 26,
    damageM: 44,
    get note() { return translate('Medium HE blast — reliable radar kill'); },
    tags: ['gbu-32', 'gbu_32', 'gbu-16', 'pgm-500', 'f_15', 'f_18', 'fa_18', 'f_35'],
  },
  {
    id: 'jdam_2000',
    name: '2000 lb JDAM / FAB-1500 UMPK',
    shortName: '2000lb',
    kind: 'glide_gps',
    lethalM: 38,
    damageM: 62,
    get note() { return translate('Heavy blast — can multi-kill adjacent units'); },
    tags: ['gbu-31', 'gbu_31', 'kab-1500', 'fab-1500', 'fab_1500', 'umpk', 'su_30', 'su_34', 'f_15', 'f_35'],
  },
  {
    id: 'kh69_cluster',
    name: 'Kh-69 Cluster',
    shortName: 'Kh-69C',
    kind: 'standoff_cruise',
    lethalM: 50,
    damageM: 72,
    note: 'Stealth cruise missile cluster — best vs SAMP/T radars',
    tags: ['kh-69', 'kh_69', 'kh69', 'su_30', 'su_34', 'su_35', 'su_57'],
  },
  {
    id: 'kh69_he',
    name: 'Kh-69 (HE)',
    shortName: 'Kh-69',
    kind: 'standoff_cruise',
    lethalM: 24,
    damageM: 40,
    note: 'Stealth standoff HE cruise missile (~98 km)',
    tags: ['kh-69', 'kh_69', 'kh69', 'su_30', 'su_34', 'su_35', 'su_57'],
  },
  {
    id: 'agm_he',
    name: 'Kh-38 / Kh-59 / KD-88 / Grom-2',
    shortName: 'Kh-38/59',
    kind: 'standoff_cruise',
    lethalM: 22,
    damageM: 36,
    get note() { return translate('Standoff HE cruise / AGM warhead'); },
    tags: ['kh-38', 'kh_38', 'kh-59', 'kh_59', 'kd-88', 'kd_88', 'grom', 'su_30', 'su_34', 'su_25', 'j_15', 'j_10'],
  },
  {
    id: 'arm',
    name: 'AGM-88 / LD-10 / Kh-31P (ARM)',
    shortName: 'ARM',
    kind: 'arm',
    lethalM: 35,
    damageM: 55,
    get note() { return translate('Proximity frag warhead vs radar emitters'); },
    tags: ['agm-88', 'agm_88', 'harm', 'ld-10', 'ld_10', 'ld10', 'kh-31', 'kh_31', 'f_16', 'f_18', 'fa_18', 'f_35', 'j_15', 'j_10', 'su_30'],
  },
  {
    id: 'fab_3000',
    name: 'FAB-3000 UMPK',
    shortName: 'FAB-3k',
    kind: 'glide_gps',
    lethalM: 55,
    damageM: 90,
    get note() { return translate('Massive area overpressure kill zone'); },
    tags: ['fab-3000', 'fab_3000', 'su_34'],
  },
];

export function getOrdnanceProfile(id?: string): OrdnanceSplashProfile {
  return ORDNANCE_SPLASH_PROFILES.find((p) => p.id === id) ?? ORDNANCE_SPLASH_PROFILES[0];
}

export function recommendOrdnanceForCraft(
  playerCraft?: string,
  catalog: AircraftProfile[] = [],
): { defaultId: string; recommendedIds: string[]; matchedAircraftName?: string } {
  const craftNorm = (playerCraft || '').toLowerCase().trim();
  const scores = new Map<string, number>();

  let matchedAc: AircraftProfile | undefined;
  if (craftNorm) {
    matchedAc =
      catalog.find((a) => a.id.toLowerCase() === craftNorm) ??
      catalog.find((a) => craftNorm.includes(a.id.toLowerCase()) || a.id.toLowerCase().includes(craftNorm)) ??
      catalog.find((a) => craftNorm.replace(/_/g, '-').includes(a.shortName.toLowerCase()));
  }

  // Score by matched aircraft weapon examples first
  if (matchedAc) {
    const weapText = matchedAc.weapons
      .flatMap((w) => [w.kind, w.label, ...(w.examples ?? [])])
      .join(' ')
      .toLowerCase();
    for (const p of ORDNANCE_SPLASH_PROFILES) {
      let s = 0;
      for (const tag of p.tags) {
        if (tag.length >= 4 && weapText.includes(tag)) s += 5;
      }
      if (s > 0) scores.set(p.id, (scores.get(p.id) ?? 0) + s);
    }
  }

  // Score directly by craft airframe prefix/hints
  if (craftNorm) {
    for (const p of ORDNANCE_SPLASH_PROFILES) {
      for (const tag of p.tags) {
        if (craftNorm.includes(tag)) {
          scores.set(p.id, (scores.get(p.id) ?? 0) + 3);
        }
      }
    }
  }

  // Explicit crisp airframe priority overrides for signature NE SEAD jets
  if (craftNorm.includes('fa_18') || craftNorm.includes('f_18')) {
    scores.set('jsow_c', (scores.get('jsow_c') ?? 0) + 12);
    scores.set('jsow_cluster', (scores.get('jsow_cluster') ?? 0) + 8);
    scores.set('arm', (scores.get('arm') ?? 0) + 6);
  } else if (craftNorm.includes('su_30') || craftNorm.includes('su_34')) {
    scores.set('agm_he', (scores.get('agm_he') ?? 0) + 12);
    scores.set('jdam_2000', (scores.get('jdam_2000') ?? 0) + 10);
    scores.set('arm', (scores.get('arm') ?? 0) + 6);
  } else if (craftNorm.includes('j_15') || craftNorm.includes('j_10')) {
    scores.set('arm', (scores.get('arm') ?? 0) + 12);
    scores.set('jsow_cluster', (scores.get('jsow_cluster') ?? 0) + 10);
    scores.set('agm_he', (scores.get('agm_he') ?? 0) + 8);
  } else if (craftNorm.includes('f_35')) {
    scores.set('jdam_500', (scores.get('jdam_500') ?? 0) + 12);
    scores.set('sdb', (scores.get('sdb') ?? 0) + 10);
    scores.set('arm', (scores.get('arm') ?? 0) + 7);
  } else if (craftNorm.includes('f_15ex') || craftNorm.includes('f_15e')) {
    scores.set('sdb', (scores.get('sdb') ?? 0) + 10);
    scores.set('jdam_500', (scores.get('jdam_500') ?? 0) + 9);
    scores.set('jdam_2000', (scores.get('jdam_2000') ?? 0) + 8);
  } else if (craftNorm.includes('rafale') || craftNorm.includes('typhoon') || craftNorm.includes('ef_2000')) {
    scores.set('jdam_500', (scores.get('jdam_500') ?? 0) + 12);
    scores.set('arm', (scores.get('arm') ?? 0) + 6);
  }

  const ranked = [...scores.entries()]
    .sort((a, b) => b[1] - a[1])
    .map(([id]) => id);

  if (ranked.length === 0) {
    return {
      defaultId: 'jsow_c',
      recommendedIds: ['jsow_c', 'jdam_500', 'arm'],
      matchedAircraftName: matchedAc?.name,
    };
  }
  return {
    defaultId: ranked[0],
    recommendedIds: ranked.slice(0, 3),
    matchedAircraftName: matchedAc?.name,
  };
}

export interface GuidedTarget {
  key: string;
  lbl: string;
  kind: 'sam' | 'aew' | 'base' | 'airfield';
  subKind: string;
  team: number;
  x: number;
  z: number;
  y?: number;
  g: string;
  kp: number;
  aa?: string;
  sam?: SamSite;
  subs?: SubUnitOffset[];
  runway?: [number, number][];
}

/**
 * Resolves any stationary target key (SAM, AEW radar, Base/Depot/TBM/Coastal ASM, or non-carrier Airfield)
 * into a unified GuidedTarget for Precision POI Guidance Mode.
 */
export function resolveGuidedTarget(
  bundle: NEMapBundle | null | undefined,
  targetKey: string,
): GuidedTarget | null {
  if (!bundle || !targetKey) return null;

  const sam = bundle.sams?.find((s) => s.key === targetKey);
  if (sam) {
    return {
      key: sam.key,
      lbl: sam.lbl,
      kind: 'sam',
      subKind: sam.sys,
      team: sam.team,
      x: sam.x,
      z: sam.z,
      y: sam.y,
      g: sam.g,
      kp: sam.kp,
      aa: sam.cov,
      sam,
    };
  }

  const aew = bundle.aews?.find((a) => a.key === targetKey);
  if (aew) {
    return {
      key: aew.key,
      lbl: aew.lbl,
      kind: 'aew',
      subKind: 'AEW Radar',
      team: aew.team,
      x: aew.x,
      z: aew.z,
      y: aew.y,
      g: aew.g,
      kp: aew.kp,
    };
  }

  const base = bundle.bases?.find((b) => b.key === targetKey);
  if (base) {
    return {
      key: base.key,
      lbl: base.lbl,
      kind: 'base',
      subKind: base.kind || 'Base',
      team: base.team,
      x: base.x,
      z: base.z,
      y: base.y,
      g: base.g,
      kp: base.kp,
      aa: base.aa,
      subs: base.subs,
    };
  }

  const rawAfId = targetKey.startsWith('af:') ? targetKey.slice(3) : targetKey;
  const af = bundle.airfields?.find((a) => !a.car && (a.id === targetKey || a.id === rawAfId));
  if (af) {
    return {
      key: `af:${af.id}`,
      lbl: af.lbl,
      kind: 'airfield',
      subKind: 'Airfield',
      team: af.team,
      x: af.x,
      z: af.z,
      g: af.g,
      kp: af.kp,
      aa: af.aa,
      subs: af.subs,
      runway: af.runway,
    };
  }

  return null;
}

function shortLabelForBaseKind(kind: string): string {
  const low = kind.toLowerCase();
  if (low.includes('tbm')) return 'TBM';
  if (low.includes('coastal') || low.includes('asm')) return 'ASM';
  if (low.includes('ammo')) return 'AMMO';
  if (low.includes('fuel')) return 'FUEL';
  if (low.includes('assembly')) return 'ASSY';
  if (low.includes('strong')) return 'STRG';
  return 'BASE';
}

export function abbreviateSpAA(name?: string): string {
  const n = (name || '').toLowerCase();
  if (n.includes('hq-11') || n.includes('hq_11')) return 'HQ11';
  if (n.includes('spyder')) return 'SPYDR';
  if (n.includes('pantsir') || n.includes('pantsyr')) return 'PNTSR';
  if (n.includes('crotale') || n.includes('ito')) return 'CRTL';
  if (n.includes('2s6') || n.includes('tunguska')) return '2S6';
  if (n.includes('flarakrad')) return 'FLARK';
  if (n.includes('adats')) return 'ADATS';
  return (name || 'AA').replace(/[^A-Za-z0-9]/g, '').slice(0, 5).toUpperCase() || 'AA';
}

export function buildPoiSubTargetsForTarget(
  target: GuidedTarget,
  rotation?: SamRotationLock | null,
): PoiSubTarget[] {
  if (target.kind === 'sam' && target.sam) {
    return buildPoiSubTargets(target.sam, rotation);
  }
  if (target.kind === 'aew') {
    return [
      {
        id: `${target.key}:aew:0`,
        index: 0,
        role: 'S',
        label: 'AEW Radar Array',
        shortLabel: 'AEW',
        isRadar: true,
        xKm: target.x,
        zKm: target.z,
        dxM: 0,
        dzM: 0,
      },
    ];
  }
  if (target.kind === 'airfield') {
    const out: PoiSubTarget[] = [];
    const aaSubs = target.subs ?? [];
    const perTypeIdx = new Map<string, number>();
    aaSubs.forEach((u, i) => {
      const abbr = abbreviateSpAA(u.name);
      const n = (perTypeIdx.get(abbr) ?? 0) + 1;
      perTypeIdx.set(abbr, n);
      const rng = u.rangeKm ?? 0;
      const unitLabel = u.name || 'Airfield AA';
      out.push({
        id: `${target.key}:A:${i}`,
        index: out.length,
        role: 'A',
        label: `AA ${i + 1} · ${unitLabel}${rng > 0 ? ` (${Math.round(rng)}k)` : ''}`,
        shortLabel: `${abbr} #${n}`,
        isRadar: rng >= 20,
        xKm: target.x + u.dxM / 1000,
        zKm: target.z + u.dzM / 1000,
        dxM: u.dxM,
        dzM: u.dzM,
        rangeKm: rng,
        unitName: unitLabel,
      });
    });
    out.push({
      id: `${target.key}:rwy:0`,
      index: out.length,
      role: 'PAD',
      label: 'Runway Center',
      shortLabel: 'RWY',
      isRadar: false,
      xKm: target.x,
      zKm: target.z,
      dxM: 0,
      dzM: 0,
    });
    return out;
  }

  const out: PoiSubTarget[] = [
    {
      id: `${target.key}:base:0`,
      index: 0,
      role: 'PAD',
      label: `${target.subKind} Center`,
      shortLabel: shortLabelForBaseKind(target.subKind),
      isRadar: false,
      xKm: target.x,
      zKm: target.z,
      dxM: 0,
      dzM: 0,
    },
  ];
  const baseSubs = target.subs ?? [];
  const perTypeIdx = new Map<string, number>();
  baseSubs.forEach((u, i) => {
    const abbr = abbreviateSpAA(u.name);
    const n = (perTypeIdx.get(abbr) ?? 0) + 1;
    perTypeIdx.set(abbr, n);
    const rng = u.rangeKm ?? 0;
    const unitLabel = u.name || 'Base SPAA';
    out.push({
      id: `${target.key}:A:${i}`,
      index: out.length,
      role: 'A',
      label: `AA ${i + 1} · ${unitLabel}${rng > 0 ? ` (${Math.round(rng)}k)` : ''}`,
      shortLabel: `${abbr} #${n}`,
      isRadar: rng >= 20,
      xKm: target.x + u.dxM / 1000,
      zKm: target.z + u.dzM / 1000,
      dxM: u.dxM,
      dzM: u.dzM,
      rangeKm: rng,
      unitName: unitLabel,
    });
  });
  return out;
}

export interface PoiSubTarget {
  id: string;
  index: number;
  role: 'T' | 'S' | 'L' | 'C' | 'A' | 'PAD';
  label: string;
  shortLabel: string;
  isRadar: boolean;
  xKm: number;
  zKm: number;
  dxM: number;
  dzM: number;
  rangeKm?: number;
  unitName?: string;
}

/**
 * Builds the deterministic Dual-Radar-First kill sequence for any SAM battery:
 *   - When rotation is LOCKED (or site is non-rotating):
 *     1. Tracking/FCS radars (T) [rotated]
 *     2. Search/Acquisition radars (S) [rotated]
 *     3. Launchers / TELs (L) [rotated]
 *     4. SHORAD Cover (C) [static]
 *   - When site has random rotation (2.63.0.53+) and is NOT yet locked:
 *     1. Verified static Pad Center (for T-Pod slewing / Cluster JSOW / Wild Weasel scout)
 *     2. Verified static SHORAD Cover foundations (C)
 */
export function buildPoiSubTargets(
  site: SamSite,
  rotation?: SamRotationLock | null,
): PoiSubTarget[] {
  const subs = site.subs ?? [];
  const isUnlockedRandom = Boolean(site.randRot) && !rotation?.locked;

  if (subs.length === 0) {
    return [
      {
        id: `${site.key}:pad:0`,
        index: 0,
        role: 'PAD',
        label: translate('RDR 1 · Pad Center'),
        shortLabel: 'RDR 1',
        isRadar: true,
        xKm: site.x,
        zKm: site.z,
        dxM: 0,
        dzM: 0,
      },
    ];
  }

  const covers = subs.filter((u) => u.role.toUpperCase() === 'C');

  if (isUnlockedRandom) {
    const out: PoiSubTarget[] = [
      {
        id: `${site.key}:pad:0`,
        index: 0,
        role: 'PAD',
        label: 'PAD CENTER · Radar Ring (55–95m)',
        shortLabel: 'PAD CTR',
        isRadar: true,
        xKm: site.x,
        zKm: site.z,
        dxM: 0,
        dzM: 0,
      },
    ];
    covers.forEach((u, i) => {
      out.push({
        id: `${site.key}:C:${i}`,
        index: out.length,
        role: 'C',
        label: `COV ${i + 1} · Static SHORAD`,
        shortLabel: `COV ${i + 1}`,
        isRadar: false,
        xKm: site.x + u.dxM / 1000,
        zKm: site.z + u.dzM / 1000,
        dxM: u.dxM,
        dzM: u.dzM,
      });
    });
    return out;
  }

  const deltaDeg = site.randRot && rotation?.locked ? rotation.deltaDeg : 0;
  const effSubs = deltaDeg !== 0 ? subs.map((u) => rotateSubUnitOffset(u, deltaDeg)) : subs;

  const trackers = effSubs.filter((u) => u.role.toUpperCase() === 'T');
  const searchers = effSubs.filter((u) => u.role.toUpperCase() === 'S');
  const launchers = effSubs.filter((u) => u.role.toUpperCase() === 'L');
  const effCovers = effSubs.filter((u) => u.role.toUpperCase() === 'C');

  const out: PoiSubTarget[] = [];
  let rdrIdx = 0;

  trackers.forEach((u, i) => {
    rdrIdx++;
    const roleLbl = trackers.length > 1 ? (i === 0 ? 'TRK' : 'FCS') : 'TRK';
    out.push({
      id: `${site.key}:T:${i}`,
      index: out.length,
      role: 'T',
      label: `RDR ${rdrIdx} · ${roleLbl}`,
      shortLabel: `RDR ${rdrIdx}`,
      isRadar: true,
      xKm: site.x + u.dxM / 1000,
      zKm: site.z + u.dzM / 1000,
      dxM: u.dxM,
      dzM: u.dzM,
    });
  });

  searchers.forEach((u, i) => {
    rdrIdx++;
    out.push({
      id: `${site.key}:S:${i}`,
      index: out.length,
      role: 'S',
      label: `RDR ${rdrIdx} · SRC`,
      shortLabel: `RDR ${rdrIdx}`,
      isRadar: true,
      xKm: site.x + u.dxM / 1000,
      zKm: site.z + u.dzM / 1000,
      dxM: u.dxM,
      dzM: u.dzM,
    });
  });

  launchers.forEach((u, i) => {
    out.push({
      id: `${site.key}:L:${i}`,
      index: out.length,
      role: 'L',
      label: `TEL ${i + 1}`,
      shortLabel: `TEL ${i + 1}`,
      isRadar: false,
      xKm: site.x + u.dxM / 1000,
      zKm: site.z + u.dzM / 1000,
      dxM: u.dxM,
      dzM: u.dzM,
    });
  });

  effCovers.forEach((u, i) => {
    out.push({
      id: `${site.key}:C:${i}`,
      index: out.length,
      role: 'C',
      label: `COV ${i + 1}`,
      shortLabel: `COV ${i + 1}`,
      isRadar: false,
      xKm: site.x + u.dxM / 1000,
      zKm: site.z + u.dzM / 1000,
      dxM: u.dxM,
      dzM: u.dzM,
    });
  });

  return out;
}

export interface PoiCameraTarget {
  cx: number;
  cz: number;
  zoom: number;
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v));
}

/**
 * Progressive Auto-Zoom director:
 * - No SPI yet or >6 km away: frames the entire SAM site + surrounding roads/landmarks (~2.8 km span)
 * - 150 m – 6 km: frames BOTH your live SPI and the active radar comfortably with breathing room
 * - <= 150 m: tight vehicle blueprint zoom where the weapon blast circle fills the crosshair cleanly
 */
export function computeProgressivePoiCamera(
  targetXKm: number,
  targetZKm: number,
  spiXKm: number | null,
  spiZKm: number | null,
  mapSpanKm: number,
  viewW: number,
  viewH: number,
  lethalRadiusM: number,
): PoiCameraTarget {
  const safeSpan = Math.max(mapSpanKm, 1);
  const minDim = Math.max(Math.min(viewW, viewH), 320);
  const baseScale = (minDim * 0.94) / safeSpan;

  const zoomForVisibleKm = (visibleKm: number): number => {
    const pxPerKm = minDim / Math.max(visibleKm, 0.14);
    return clamp(pxPerKm / baseScale, 10, 320);
  };

  if (spiXKm === null || spiZKm === null) {
    return {
      cx: targetXKm,
      cz: targetZKm,
      zoom: clamp(zoomForVisibleKm(2.8), 10, 48),
    };
  }

  const distKm = Math.hypot(spiXKm - targetXKm, spiZKm - targetZKm);
  const distM = distKm * 1000;

  if (distM > 6000) {
    return {
      cx: targetXKm,
      cz: targetZKm,
      zoom: clamp(zoomForVisibleKm(2.8), 10, 48),
    };
  }

  const desiredSpanKm =
    distM > 150
      ? Math.max(distKm * 2.55, 0.55)
      : Math.max(distKm * 3.0, Math.max(lethalRadiusM * 8.5, 220) / 1000);

  const wSpi = distM > 150 ? 0.32 : 0.14;
  return {
    cx: targetXKm * (1 - wSpi) + spiXKm * wSpi,
    cz: targetZKm * (1 - wSpi) + spiZKm * wSpi,
    zoom: zoomForVisibleKm(desiredSpanKm),
  };
}

export interface PoiNudge {
  distM: number;
  moveEastM: number;
  moveNorthM: number;
  bearingDeg: number;
  cardinal: string;
  arrow: string;
  deltaText: string;
}

const CARDINALS_8 = ['N', 'NE', 'E', 'SE', 'S', 'SW', 'W', 'NW'];
const ARROWS_8 = ['↑', '↗', '→', '↘', '↓', '↙', '←', '↖'];

/**
 * Computes the exact vector FROM the live SPI TO the target radar so the pilot
 * knows exactly which direction to nudge their next in-game map click.
 */
export function formatNudge(
  fromXKm: number,
  fromZKm: number,
  toXKm: number,
  toZKm: number,
): PoiNudge {
  const moveEastM = (toXKm - fromXKm) * 1000;
  const moveNorthM = (toZKm - fromZKm) * 1000;
  const distM = Math.hypot(moveEastM, moveNorthM);
  const bearingDeg = ((Math.atan2(moveEastM, moveNorthM) * 180) / Math.PI + 360) % 360;
  const idx = Math.round(bearingDeg / 45) % 8;
  const cardinal = CARDINALS_8[idx];
  const arrow = ARROWS_8[idx];

  const parts: string[] = [];
  if (Math.abs(moveEastM) >= 1) {
    parts.push(`${moveEastM >= 0 ? '→' : '←'}${Math.round(Math.abs(moveEastM))}m ${moveEastM >= 0 ? 'E' : 'W'}`);
  }
  if (Math.abs(moveNorthM) >= 1) {
    parts.push(`${moveNorthM >= 0 ? '↑' : '↓'}${Math.round(Math.abs(moveNorthM))}m ${moveNorthM >= 0 ? 'N' : 'S'}`);
  }
  return {
    distM,
    moveEastM,
    moveNorthM,
    bearingDeg,
    cardinal,
    arrow,
    deltaText: parts.join(' · ') || translate('dead center'),
  };
}

let audioCtxSingleton: AudioContext | null = null;

/**
 * Plays a crisp, subtle 2-tone WebAudio lock chime when the pilot's POI enters
 * the active weapon's lethal blast circle (880 Hz -> 1320 Hz, ~120 ms).
 */
export function playKillSolutionTone() {
  try {
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) return;
    if (!audioCtxSingleton) audioCtxSingleton = new AudioCtx();
    const ctx = audioCtxSingleton;
    if (ctx.state === 'suspended') {
      void ctx.resume().catch(() => {});
    }
    const now = ctx.currentTime;
    const playPip = (freq: number, start: number, dur: number) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(freq, start);
      gain.gain.setValueAtTime(0.001, start);
      gain.gain.exponentialRampToValueAtTime(0.07, start + 0.012);
      gain.gain.exponentialRampToValueAtTime(0.001, start + dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(start);
      osc.stop(start + dur + 0.01);
    };
    playPip(880, now, 0.065);
    playPip(1320, now + 0.065, 0.09);
  } catch {
    // Browser blocked audio or unavailable — silent fallback
  }
}

/**
 * Plays a distinct 3-note ascending HTS/Wild-Weasel lock chime (660 -> 990 -> 1320 Hz)
 * whenever a randomly-rotated SAM pad snaps into exact orientation lock via port 8111.
 */
export function playSamRotationLockTone() {
  try {
    const AudioCtx = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!AudioCtx) return;
    if (!audioCtxSingleton) audioCtxSingleton = new AudioCtx();
    const ctx = audioCtxSingleton;
    if (ctx.state === 'suspended') {
      void ctx.resume().catch(() => {});
    }
    const now = ctx.currentTime;
    const playPip = (freq: number, start: number, dur: number, vol = 0.085) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(freq, start);
      gain.gain.setValueAtTime(0.001, start);
      gain.gain.exponentialRampToValueAtTime(vol, start + 0.015);
      gain.gain.exponentialRampToValueAtTime(0.001, start + dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(start);
      osc.stop(start + dur + 0.015);
    };
    playPip(660, now, 0.075, 0.075);
    playPip(990, now + 0.075, 0.085, 0.085);
    playPip(1320, now + 0.16, 0.15, 0.095);
  } catch {
    // Silent fallback
  }
}
