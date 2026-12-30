import { translate } from '../i18n';
import type { LiveObj } from '../types';

export type LiveUnitCategory =
  | 'player'
  | 'air_fighter'
  | 'air_attacker'
  | 'air_bomber'
  | 'air_heli'
  | 'aa'
  | 'radar'
  | 'warehouse_fuel'
  | 'warehouse_ammo'
  | 'warehouse_tank'
  | 'stronghold'
  | 'artillery'
  | 'ship_carrier'
  | 'ship_warship'
  | 'armor'
  | 'wheeled'
  | 'airfield'
  | 'spi'
  | 'other';

export type LiveSide = 'player' | 'friendly' | 'squad' | 'enemy';

export function parseHexColor(color?: string): [number, number, number] | null {
  if (!color) return null;
  const h = color.trim().replace(/^#/, '');
  if (h.length === 3) {
    const r = parseInt(h[0] + h[0], 16);
    const g = parseInt(h[1] + h[1], 16);
    const b = parseInt(h[2] + h[2], 16);
    return Number.isNaN(r) || Number.isNaN(g) || Number.isNaN(b) ? null : [r, g, b];
  }
  if (h.length >= 6) {
    const r = parseInt(h.slice(0, 2), 16);
    const g = parseInt(h.slice(2, 4), 16);
    const b = parseInt(h.slice(4, 6), 16);
    return Number.isNaN(r) || Number.isNaN(g) || Number.isNaN(b) ? null : [r, g, b];
  }
  return null;
}

export function classifyLiveObj(obj: LiveObj): { cat: LiveUnitCategory; side: LiveSide } {
  let side: LiveSide;
  if (obj.side === 'player' || obj.side === 'friendly' || obj.side === 'squad' || obj.side === 'enemy') {
    side = obj.side;
  } else if ((obj.icon || '').toLowerCase() === 'player') {
    side = 'player';
  } else {
    const rgb = parseHexColor(obj.color);
    if (rgb) {
      const [r, g, b] = rgb;
      if (b > 150 && b > r + 40) side = 'friendly';
      else if (g > 150 && g > r + 35 && g > b + 35) side = 'squad';
      else if (r > 150 && r > b + 40) side = 'enemy';
      else side = r > g && r > b ? 'enemy' : 'friendly';
    } else {
      side = 'friendly';
    }
  }

  let cat: LiveUnitCategory;
  if (obj.cat) {
    cat = obj.cat as LiveUnitCategory;
  } else {
    const t = (obj.type || '').toLowerCase();
    const ic = (obj.icon || '').toLowerCase();
    if (ic === 'player') cat = 'player';
    else if (t === 'point_of_interest' || ic === 'point_of_interest') cat = 'spi';
    else if (t === 'airfield') cat = 'airfield';
    else if (t === 'bombing_point' || t === 'defending_point' || t === 'capture_zone') cat = 'stronghold';
    else if (t === 'aircraft') {
      if (ic.includes('bomb')) cat = 'air_bomber';
      else if (ic.includes('assault') || ic.includes('attack') || ic.includes('strike')) cat = 'air_attacker';
      else if (ic.includes('heli')) cat = 'air_heli';
      else cat = 'air_fighter';
    } else if (ic.includes('tankdestroyer') || ic === 'spg') cat = 'armor';
    else if (ic.includes('ammocarrier') || ic.includes('personnelcarrier')) cat = 'wheeled';
    else if (ic.includes('aircraftcarrier') || ic === 'carrier') cat = 'ship_carrier';
    else if (ic.includes('destroyer') || ic.includes('cruiser') || ic.includes('frigate') || ic.includes('battleship') || ic.includes('corvette') || ic.includes('boat') || ic.includes('ship') || ic.includes('vessel')) cat = 'ship_warship';
    else if (ic.includes('radar') || ic.includes('ewr') || ic.includes('aew')) cat = 'radar';
    else if (ic.includes('sam') || ic.includes('spaa') || ic.includes('airdef') || ic.includes('aaa') || ic.includes('flak') || ic.includes('pantsir') || ic.includes('crotale')) cat = 'aa';
    else if (ic.includes('fuel')) cat = 'warehouse_fuel';
    else if (ic.includes('ammo') || ic.includes('warehouse') || ic.includes('depot') || ic.includes('supply')) cat = 'warehouse_ammo';
    else if (ic.includes('tankstorage') || ic.includes('hangar') || ic.includes('motorpool')) cat = 'warehouse_tank';
    else if (ic.includes('stronghold') || ic.includes('strongpoint') || ic.includes('bunker') || ic.includes('pillbox') || ic.includes('fortif') || ic.includes('base') || ic === 'hq') cat = 'stronghold';
    else if (ic.includes('mlrs') || ic.includes('artillery') || ic.includes('howitzer') || ic.includes('spg') || ic.includes('rocket')) cat = 'artillery';
    else if (ic.includes('wheeled') || ic.includes('truck') || ic.includes('car') || ic.includes('convoy') || ic.includes('apc')) cat = 'wheeled';
    else if (ic.includes('tank') || ic.includes('ifv') || ic.includes('mbt')) cat = 'armor';
    else cat = 'other';
  }
  return { cat, side };
}

export function isAirCategory(cat: LiveUnitCategory): boolean {
  return cat === 'player' || cat === 'air_fighter' || cat === 'air_attacker' || cat === 'air_bomber' || cat === 'air_heli';
}

export function isShipCategory(cat: LiveUnitCategory): boolean {
  return cat === 'ship_warship' || cat === 'ship_carrier';
}

export function isWarehouseCategory(cat: LiveUnitCategory): boolean {
  return cat === 'warehouse_fuel' || cat === 'warehouse_ammo' || cat === 'warehouse_tank';
}

export function liveUnitDisplayName(obj: LiveObj): { title: string; shortTag: string; group: string; badgeColor: string } {
  const { cat } = classifyLiveObj(obj);
  const ic = obj.icon || translate('Unit');
  switch (cat) {
    case 'player':
      return { title: translate('Player Aircraft'), shortTag: translate('YOU'), group: 'air', badgeColor: '#39ff88' };
    case 'air_fighter':
      return { title: translate('Fighter ({icon})', { icon: ic }), shortTag: 'FTR', group: 'air', badgeColor: '#ff2e97' };
    case 'air_attacker':
      return { title: translate('Attacker ({icon})', { icon: ic }), shortTag: 'ATK', group: 'air', badgeColor: '#ff2e97' };
    case 'air_bomber':
      return { title: translate('Bomber ({icon})', { icon: ic }), shortTag: 'BMB', group: 'air', badgeColor: '#ff2e97' };
    case 'air_heli':
      return { title: translate('Helicopter ({icon})', { icon: ic }), shortTag: 'HEL', group: 'air', badgeColor: '#ff2e97' };
    case 'aa':
      return { title: translate('AA / SAM Site ({icon})', { icon: ic }), shortTag: 'SAM', group: 'aa', badgeColor: '#ef4444' };
    case 'radar':
      return { title: translate('Radar Emitter ({icon})', { icon: ic }), shortTag: 'RDR', group: 'radar', badgeColor: '#c084fc' };
    case 'warehouse_fuel':
      return { title: translate('Fuel Warehouse ({icon})', { icon: ic }), shortTag: 'FUEL', group: 'warehouse', badgeColor: '#fb923c' };
    case 'warehouse_ammo':
      return { title: translate('Ammo Warehouse ({icon})', { icon: ic }), shortTag: 'AMMO', group: 'warehouse', badgeColor: '#facc15' };
    case 'warehouse_tank':
      return { title: translate('Tank Depot ({icon})', { icon: ic }), shortTag: 'DEPOT', group: 'warehouse', badgeColor: '#eab308' };
    case 'stronghold':
      return { title: translate('Stronghold / Base ({icon})', { icon: ic }), shortTag: translate('STR'), group: 'stronghold', badgeColor: '#f43f5e' };
    case 'artillery':
      return { title: translate('Artillery / MLRS ({icon})', { icon: ic }), shortTag: 'ARTY', group: 'armor', badgeColor: '#fb923c' };
    case 'ship_carrier':
      return { title: translate('Aircraft Carrier ({icon})', { icon: ic }), shortTag: 'CVN', group: 'ship', badgeColor: '#ff2e63' };
    case 'ship_warship':
      return { title: ic.toLowerCase().includes('missile') ? translate('Missile Destroyer ({icon})', { icon: ic }) : translate('Warship ({icon})', { icon: ic }), shortTag: ic.toLowerCase().includes('missile') ? 'DDG' : translate('SHIP'), group: 'ship', badgeColor: '#ff3b6b' };
    case 'armor':
      return { title: translate('Armor ({icon})', { icon: ic }), shortTag: translate('ARM'), group: 'armor', badgeColor: '#ea580c' };
    case 'wheeled':
      return { title: translate('Wheeled / Convoy ({icon})', { icon: ic }), shortTag: 'TRK', group: 'armor', badgeColor: '#d97706' };
    case 'airfield':
      return { title: translate('Airfield'), shortTag: 'AF', group: 'airfield', badgeColor: '#22d3ee' };
    case 'spi':
      return { title: translate('Target Point (SPI)'), shortTag: 'SPI', group: 'spi', badgeColor: '#34d399' };
    default:
      return { title: ic, shortTag: ic.slice(0, 4).toUpperCase(), group: 'other', badgeColor: '#94a3b8' };
  }
}

export function resolveLiveHeadingRad(obj: LiveObj): number | null {
  const dx = obj.dx ?? 0;
  const dy = obj.dy ?? 0;
  if (Math.hypot(dx, dy) > 1e-4) {
    return Math.atan2(dx, -dy);
  }
  if (typeof obj.hdgDeg === 'number' && Number.isFinite(obj.hdgDeg) && (dx !== 0 || dy !== 0 || obj.hdgDeg !== 0)) {
    return (obj.hdgDeg * Math.PI) / 180;
  }
  return null;
}

export interface DrawLiveSymbolOpts {
  enemyAirColor?: string;
  enemyAirShape?: string;
  friendlyAirColor?: string;
  groundEnemyColor?: string;
  scale?: number;
  blink?: number;
  pulsePhase?: number;
  icon?: string;
}

export function drawLiveRunway(
  ctx: CanvasRenderingContext2D,
  x0: number,
  y0: number,
  x1: number,
  y1: number,
  side: LiveSide,
  blink: number,
  pulsePhase: number,
) {
  const col = side === 'enemy' ? '#fb7185' : '#22d3ee';
  const len = Math.hypot(x1 - x0, y1 - y0);
  ctx.save();
  if (blink > 0) {
    const mx = (x0 + x1) / 2;
    const my = (y0 + y1) / 2;
    const r = 10 + ((pulsePhase * 14) % 14);
    ctx.strokeStyle = col;
    ctx.globalAlpha = Math.max(0.15, 0.75 - ((r - 10) / 14) * 0.6);
    ctx.lineWidth = 1.6;
    ctx.beginPath();
    ctx.arc(mx, my, r, 0, Math.PI * 2);
    ctx.stroke();
    ctx.globalAlpha = 1;
  }
  if (len >= 4) {
    ctx.strokeStyle = 'rgba(4,8,16,0.85)';
    ctx.lineWidth = 6;
    ctx.lineCap = 'butt';
    ctx.beginPath();
    ctx.moveTo(x0, y0);
    ctx.lineTo(x1, y1);
    ctx.stroke();

    ctx.strokeStyle = col;
    ctx.lineWidth = 3.2;
    ctx.beginPath();
    ctx.moveTo(x0, y0);
    ctx.lineTo(x1, y1);
    ctx.stroke();

    ctx.strokeStyle = 'rgba(255,255,255,0.6)';
    ctx.lineWidth = 0.8;
    ctx.setLineDash([3, 3]);
    ctx.beginPath();
    ctx.moveTo(x0, y0);
    ctx.lineTo(x1, y1);
    ctx.stroke();
    ctx.setLineDash([]);
  } else {
    ctx.fillStyle = col;
    ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = 1.2;
    ctx.beginPath();
    ctx.arc(x0, y0, 4.5, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();
  }
  ctx.restore();
}

export function drawLiveUnitSymbol(
  ctx: CanvasRenderingContext2D,
  ox: number,
  oy: number,
  cat: LiveUnitCategory,
  side: LiveSide,
  rad: number | null,
  opts: DrawLiveSymbolOpts = {},
) {
  const isEnemy = side === 'enemy';
  const isSquad = side === 'squad';
  const s = opts.scale ?? (isEnemy ? 1.0 : 0.82);
  const pulse = opts.pulsePhase ?? 0;
  const enemyAirCol = opts.enemyAirColor || '#ff2e97';
  const friendAirCol = isSquad ? '#4ade80' : opts.friendlyAirColor || '#38bdf8';

  ctx.save();

  // Blinking alert ring (attacked bases / priority targets)
  if ((opts.blink ?? 0) > 0) {
    const rr = 10 + ((pulse * 12) % 10);
    ctx.strokeStyle = isEnemy ? '#facc15' : '#38bdf8';
    ctx.globalAlpha = Math.max(0.18, 0.85 - ((rr - 10) / 10) * 0.65);
    ctx.lineWidth = 1.8;
    ctx.beginPath();
    ctx.arc(ox, oy, rr, 0, Math.PI * 2);
    ctx.stroke();
    ctx.globalAlpha = 1;
  }

  // --- AIRCRAFT ---
  if (isAirCategory(cat)) {
    const fill = side === 'player' ? '#39ff88' : isEnemy ? enemyAirCol : friendAirCol;
    const stroke = isEnemy ? '#ffffff' : side === 'player' ? '#042f1a' : '#04111f';
    if (isEnemy) {
      const rgb = parseHexColor(fill);
      ctx.beginPath();
      ctx.arc(ox, oy, 11.8 * s, 0, Math.PI * 2);
      ctx.fillStyle = rgb ? `rgba(${rgb[0]},${rgb[1]},${rgb[2]},0.15)` : 'rgba(255,46,151,0.15)';
      ctx.fill();
      ctx.strokeStyle = rgb ? `rgba(${rgb[0]},${rgb[1]},${rgb[2]},0.65)` : 'rgba(255,46,151,0.65)';
      ctx.lineWidth = 1.3;
      ctx.stroke();
    }

    ctx.translate(ox, oy);
    ctx.rotate(rad ?? 0);
    ctx.scale(s, s);
    ctx.fillStyle = fill;
    ctx.strokeStyle = stroke;
    ctx.lineWidth = 1.4;
    ctx.lineJoin = 'round';

    const shapeOverride = isEnemy ? opts.enemyAirShape : undefined;
    ctx.beginPath();
    if (shapeOverride === 'chevron' || shapeOverride === 'triangle' || shapeOverride === 'diamond') {
      if (shapeOverride === 'chevron') {
        ctx.moveTo(0, -10); ctx.lineTo(8, 8); ctx.lineTo(0, 3.5); ctx.lineTo(-8, 8);
      } else if (shapeOverride === 'triangle') {
        ctx.moveTo(0, -10); ctx.lineTo(7.5, 7.5); ctx.lineTo(-7.5, 7.5);
      } else {
        ctx.moveTo(0, -9); ctx.lineTo(7, 0); ctx.lineTo(0, 9); ctx.lineTo(-7, 0);
      }
    } else if (cat === 'air_bomber') {
      // Heavy swept bomber silhouette
      ctx.moveTo(0, -11); ctx.lineTo(2, -4); ctx.lineTo(11.5, 2.5); ctx.lineTo(11.5, 5);
      ctx.lineTo(6, 2.8); ctx.lineTo(6, 4.5); ctx.lineTo(2, 2.2); ctx.lineTo(1.8, 7.2);
      ctx.lineTo(5.8, 9.5); ctx.lineTo(5.8, 11); ctx.lineTo(0, 9); ctx.lineTo(-5.8, 11);
      ctx.lineTo(-5.8, 9.5); ctx.lineTo(-1.8, 7.2); ctx.lineTo(-2, 2.2); ctx.lineTo(-6, 4.5);
      ctx.lineTo(-6, 2.8); ctx.lineTo(-11.5, 5); ctx.lineTo(-11.5, 2.5); ctx.lineTo(-2, -4);
    } else if (cat === 'air_attacker') {
      // Broad straight-wing ground-attack jet
      ctx.moveTo(0, -9.5); ctx.lineTo(2.2, -3); ctx.lineTo(10.5, -1.5); ctx.lineTo(10.5, 2.5);
      ctx.lineTo(2.2, 2.5); ctx.lineTo(1.8, 6.8); ctx.lineTo(4.8, 8.2); ctx.lineTo(4.8, 9.8);
      ctx.lineTo(0, 8.2); ctx.lineTo(-4.8, 9.8); ctx.lineTo(-4.8, 8.2); ctx.lineTo(-1.8, 6.8);
      ctx.lineTo(-2.2, 2.5); ctx.lineTo(-10.5, 2.5); ctx.lineTo(-10.5, -1.5); ctx.lineTo(-2.2, -3);
    } else if (cat === 'air_heli') {
      // Rotorcraft fuselage + X blades
      ctx.ellipse(0, 1, 3.2, 6, 0, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.strokeStyle = stroke;
      ctx.lineWidth = 1.8;
      ctx.beginPath();
      ctx.moveTo(-7.5, -6); ctx.lineTo(7.5, 7);
      ctx.moveTo(7.5, -6); ctx.lineTo(-7.5, 7);
      ctx.stroke();
      ctx.restore();
      return;
    } else {
      // Classic swept-wing fighter
      ctx.moveTo(0, -10.5); ctx.lineTo(2.2, -3.5); ctx.lineTo(9.5, 2.2); ctx.lineTo(9.5, 4.8);
      ctx.lineTo(2.5, 3); ctx.lineTo(2, 6.8); ctx.lineTo(5, 9); ctx.lineTo(5, 10.5);
      ctx.lineTo(0, 8.8); ctx.lineTo(-5, 10.5); ctx.lineTo(-5, 9); ctx.lineTo(-2, 6.8);
      ctx.lineTo(-2.5, 3); ctx.lineTo(-9.5, 4.8); ctx.lineTo(-9.5, 2.2); ctx.lineTo(-2.2, -3.5);
    }
    ctx.closePath();
    ctx.fill();
    ctx.stroke();
    ctx.restore();
    return;
  }

  ctx.translate(ox, oy);
  ctx.scale(s, s);

  switch (cat) {
    case 'aa': {
      // Crimson shielded AA dome + twin missile launcher ticks
      const fill = isEnemy ? '#ef4444' : '#38bdf8';
      ctx.fillStyle = isEnemy ? 'rgba(239,68,68,0.18)' : 'rgba(56,189,248,0.16)';
      ctx.beginPath();
      ctx.arc(0, 0, 9, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = fill;
      ctx.strokeStyle = '#ffffff';
      ctx.lineWidth = 1.3;
      ctx.beginPath();
      ctx.arc(0, 2, 6, Math.PI, 0, false);
      ctx.lineTo(6, 5);
      ctx.lineTo(-6, 5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();

      // Twin missile rails
      ctx.strokeStyle = '#fef08a';
      ctx.lineWidth = 1.4;
      ctx.beginPath();
      ctx.moveTo(-2.5, -1); ctx.lineTo(-5, -6.5);
      ctx.moveTo(2.5, -1); ctx.lineTo(5, -6.5);
      ctx.stroke();
      break;
    }

    case 'radar': {
      // Electric violet parabolic dish + RF arcs
      const fill = isEnemy ? '#c084fc' : '#22d3ee';
      ctx.strokeStyle = fill;
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.arc(0, -1, 7.5, -Math.PI * 0.78, -Math.PI * 0.22);
      ctx.stroke();
      ctx.beginPath();
      ctx.arc(0, -1, 10, -Math.PI * 0.72, -Math.PI * 0.28);
      ctx.stroke();

      ctx.fillStyle = fill;
      ctx.strokeStyle = '#ffffff';
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.moveTo(0, -4);
      ctx.lineTo(5.8, 5);
      ctx.lineTo(-5.8, 5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      break;
    }

    case 'warehouse_fuel': {
      // Orange-gold fuel cylinder tank
      const fill = isEnemy ? '#fb923c' : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.3;
      ctx.beginPath();
      ctx.roundRect(-5, -5.5, 10, 11, 2.5);
      ctx.fill();
      ctx.stroke();
      ctx.strokeStyle = '#fef08a';
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(-4, -1.5); ctx.lineTo(4, -1.5);
      ctx.moveTo(-4, 2); ctx.lineTo(4, 2);
      ctx.stroke();
      break;
    }

    case 'warehouse_ammo': {
      // Bright gold pitched-roof warehouse / ammo depot
      const fill = isEnemy ? '#facc15' : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.3;
      ctx.beginPath();
      ctx.moveTo(0, -7);
      ctx.lineTo(6.5, -1.5);
      ctx.lineTo(5.5, 5.5);
      ctx.lineTo(-5.5, 5.5);
      ctx.lineTo(-6.5, -1.5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = '#0f172a';
      ctx.fillRect(-1.8, 1.2, 3.6, 4.2);
      break;
    }

    case 'warehouse_tank': {
      // Amber arched vehicle depot / hangar
      const fill = isEnemy ? '#eab308' : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.3;
      ctx.beginPath();
      ctx.arc(0, 1.5, 6, Math.PI, 0, false);
      ctx.lineTo(6, 5.5);
      ctx.lineTo(-6, 5.5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = '#0f172a';
      ctx.fillRect(-3.2, 1, 6.4, 4.2);
      break;
    }

    case 'stronghold': {
      // Fortified rose-crimson pentagon bastion with gold border & center star
      const fill = isEnemy ? '#f43f5e' : '#0ea5e9';
      ctx.fillStyle = isEnemy ? 'rgba(244,63,94,0.2)' : 'rgba(14,165,233,0.2)';
      ctx.beginPath();
      ctx.arc(0, 0, 10.5, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = fill;
      ctx.strokeStyle = '#fef08a';
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      for (let i = 0; i < 5; i++) {
        const a = (i * Math.PI * 2) / 5 - Math.PI / 2;
        const r = 7.4;
        if (i === 0) ctx.moveTo(Math.cos(a) * r, Math.sin(a) * r);
        else ctx.lineTo(Math.cos(a) * r, Math.sin(a) * r);
      }
      ctx.closePath();
      ctx.fill();
      ctx.stroke();

      ctx.fillStyle = '#fef08a';
      ctx.beginPath();
      ctx.arc(0, 0, 2.0, 0, Math.PI * 2);
      ctx.fill();
      break;
    }

    case 'artillery': {
      // Slanted rocket/MLRS battery
      const fill = isEnemy ? '#f97316' : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.2;
      ctx.fillRect(-5, 1, 10, 4);
      ctx.strokeRect(-5, 1, 10, 4);
      ctx.strokeStyle = '#fef08a';
      ctx.lineWidth = 1.8;
      ctx.beginPath();
      ctx.moveTo(-2, 1); ctx.lineTo(4.5, -5.5);
      ctx.moveTo(-4, 0.5); ctx.lineTo(2, -5.5);
      ctx.stroke();
      break;
    }

    case 'ship_carrier': {
      // Flat-top angled flight deck carrier
      if (rad !== null) ctx.rotate(rad);
      const fill = isEnemy ? '#ff2e63' : '#06b6d4';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#ffffff';
      ctx.lineWidth = 1.4;
      ctx.beginPath();
      ctx.moveTo(0, -11);
      ctx.lineTo(4.5, -7);
      ctx.lineTo(5, 9);
      ctx.lineTo(-4.5, 9);
      ctx.lineTo(-5, -5.5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.strokeStyle = 'rgba(255,255,255,0.85)';
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(-2.5, 7); ctx.lineTo(1.5, -8.5);
      ctx.stroke();
      // Island
      ctx.fillStyle = '#0f172a';
      ctx.fillRect(1.8, -2, 2.2, 5);
      break;
    }

    case 'ship_warship': {
      // Pointed-bow naval warship + faint threat halo for MissileDestroyer
      const isDDG = (opts.icon || '').toLowerCase().includes('missile');
      if (isEnemy && isDDG) {
        ctx.fillStyle = 'rgba(255,59,107,0.16)';
        ctx.strokeStyle = 'rgba(255,59,107,0.55)';
        ctx.lineWidth = 1.1;
        ctx.beginPath();
        ctx.arc(0, 0, 10.5, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
      if (rad !== null) ctx.rotate(rad);
      const fill = isEnemy ? '#ff3b6b' : '#22d3ee';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#ffffff';
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.moveTo(0, -9);
      ctx.lineTo(4, -2);
      ctx.lineTo(3.5, 7.5);
      ctx.lineTo(-3.5, 7.5);
      ctx.lineTo(-4, -2);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = '#0f172a';
      ctx.fillRect(-1.5, -1.5, 3, 4);
      break;
    }

    case 'wheeled': {
      const fill = isEnemy ? '#d97706' : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.1;
      ctx.beginPath();
      ctx.roundRect(-4, -3, 8, 6, 1.5);
      ctx.fill();
      ctx.stroke();
      break;
    }

    case 'armor':
    default: {
      // Compact NATO armored hull + turret
      const fill = isEnemy ? (opts.groundEnemyColor || '#ea580c') : '#38bdf8';
      ctx.fillStyle = fill;
      ctx.strokeStyle = '#0f172a';
      ctx.lineWidth = 1.2;
      ctx.fillRect(-4.6, -3.4, 9.2, 6.8);
      ctx.strokeRect(-4.6, -3.4, 9.2, 6.8);
      ctx.beginPath();
      ctx.arc(0, 0, 2.0, 0, Math.PI * 2);
      ctx.fillStyle = '#fef08a';
      ctx.fill();
      break;
    }
  }

  ctx.restore();
}
