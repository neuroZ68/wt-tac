import { translate } from '../i18n';
import type { FlightTrack, KillEvent } from '../types';
import { worldToScreen, type MapViewport } from './tactical';

export interface LabelBox {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

export interface LabelQueueItem {
  priority: number;
  ax: number;
  ay: number;
  text: string;
  subtext?: string;
  color: string;
  border?: string;
  font?: string;
  force?: boolean;
  zoom?: number;
}

export function boxesOverlap(a: LabelBox, b: LabelBox): boolean {
  return !(a.x1 < b.x0 || a.x0 > b.x1 || a.y1 < b.y0 || a.y0 > b.y1);
}

/**
 * Smooth logarithmic icon scale factor that responds naturally to map zoom:
 * crisp & compact at 1x overview, cleanly scaled up when zoomed 4x-16x without bloating.
 */
export function computeZoomIconScale(zoom: number): number {
  const z = Math.max(0.65, zoom);
  return Math.max(0.74, Math.min(1.42, 0.78 + Math.log2(Math.max(1, z)) * 0.145));
}

/**
 * Smooth, restrained zoom-adaptive label scale factor (0.90x overview -> 1.22x deep zoom).
 */
export function computeZoomLabelScale(zoom: number): number {
  const z = Math.max(0.65, zoom);
  return Math.max(0.9, Math.min(1.22, 0.91 + Math.log2(Math.max(1, z)) * 0.08));
}

/**
 * Priority-ranked, pixel-snapped, zoom-adaptive Ace Combat / Tacview pill label with
 * 8-direction collision avoidance, hairline leader tick, and crisp Windows DirectWrite text.
 */
export function drawPillLabel(
  ctx: CanvasRenderingContext2D,
  placed: LabelBox[],
  anchorX: number,
  anchorY: number,
  text: string,
  opts: {
    color: string;
    bg: string;
    border?: string;
    font?: string;
    force?: boolean;
    maxW?: number;
    maxH?: number;
    zoom?: number;
    accentBar?: string;
  },
): boolean {
  const lScale = computeZoomLabelScale(opts.zoom ?? 1.2);
  // Snap font size to nearest 0.5px for crisp anti-aliasing on 100%-200% Windows monitors
  const fontSize = Math.round(10.5 * lScale * 2) / 2;
  const font = opts.font ?? `600 ${fontSize}px "Segoe UI", "Inter", system-ui, -apple-system, sans-serif`;
  ctx.font = font;
  const tw = Math.ceil(ctx.measureText(text).width);
  const padX = Math.round(5.5 * lScale);
  const h = Math.round(15.5 * lScale);
  const accentW = opts.accentBar ? 3 : 0;
  const w = Math.ceil(tw + padX * 2 + accentW);
  const off = Math.round(11 * Math.min(1.25, lScale));
  const ax = Math.round(anchorX);
  const ay = Math.round(anchorY);

  const candidates: [number, number][] = [
    [ax + off, Math.round(ay - h / 2)],
    [ax + off, ay - h - 5],
    [ax + off, ay + 6],
    [ax - w - off, Math.round(ay - h / 2)],
    [ax - w - off, ay - h - 5],
    [Math.round(ax - w / 2), ay - h - off],
    [Math.round(ax - w / 2), ay + off],
    [ax - w - off, ay + 6],
  ];

  let chosen: LabelBox | null = null;
  for (const [cx, cy] of candidates) {
    if (opts.maxW && (cx < 4 || cx + w > opts.maxW - 4)) continue;
    if (opts.maxH && (cy < 4 || cy + h > opts.maxH - 4)) continue;
    const box: LabelBox = { x0: cx - 3, y0: cy - 2, x1: cx + w + 3, y1: cy + h + 2 };
    if (!placed.some((p) => boxesOverlap(p, box))) {
      chosen = { x0: Math.round(cx), y0: Math.round(cy), x1: Math.round(cx + w), y1: Math.round(cy + h) };
      break;
    }
  }

  if (!chosen) {
    if (!opts.force) return false;
    const cx = Math.round(Math.max(4, Math.min((opts.maxW ?? 2000) - w - 4, ax + off)));
    const cy = Math.round(Math.max(4, Math.min((opts.maxH ?? 2000) - h - 4, ay - h / 2)));
    chosen = { x0: cx, y0: cy, x1: cx + w, y1: cy + h };
  }

  placed.push({ x0: chosen.x0 - 3, y0: chosen.y0 - 2, x1: chosen.x1 + 3, y1: chosen.y1 + 2 });

  const nearestX = Math.max(chosen.x0, Math.min(ax, chosen.x1));
  const nearestY = Math.max(chosen.y0, Math.min(ay, chosen.y1));
  const leaderDist = Math.hypot(nearestX - ax, nearestY - ay);

  ctx.save();
  // Crisp hairline callout leader tick connecting pill to icon anchor
  if (leaderDist >= 8 && leaderDist <= 56) {
    ctx.strokeStyle = opts.border || opts.accentBar || opts.color;
    ctx.globalAlpha = 0.45;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(ax + 0.5, ay + 0.5);
    ctx.lineTo(Math.round(nearestX) + 0.5, Math.round(nearestY) + 0.5);
    ctx.stroke();
    ctx.globalAlpha = 1;
  }

  // Pixel-aligned pill frame so 1px borders stay razor-sharp without subpixel blur
  const rx = chosen.x0 + 0.5;
  const ry = chosen.y0 + 0.5;
  const rw = w - 1;
  const rh = h - 1;

  ctx.font = font;
  ctx.fillStyle = opts.bg;
  ctx.beginPath();
  ctx.roundRect(rx, ry, rw, rh, 3.5);
  ctx.fill();

  ctx.strokeStyle = opts.border ? opts.border : 'rgba(148, 163, 184, 0.30)';
  ctx.globalAlpha = opts.border ? 0.72 : 0.6;
  ctx.lineWidth = 1;
  ctx.stroke();
  ctx.globalAlpha = 1;

  // Sleek left colored accent bar
  if (opts.accentBar) {
    ctx.fillStyle = opts.accentBar;
    ctx.beginPath();
    ctx.roundRect(chosen.x0 + 1, chosen.y0 + 2, 2, h - 4, 1);
    ctx.fill();
  }

  ctx.fillStyle = opts.color;
  ctx.textBaseline = 'middle';
  ctx.fillText(text, Math.round(chosen.x0 + padX + accentW), Math.round(chosen.y0 + h / 2) + 0.5);
  ctx.restore();
  return true;
}

export function drawMovementVector(
  ctx: CanvasRenderingContext2D,
  ox: number,
  oy: number,
  rad: number,
  lenPx: number,
  color: string,
  isEnemy: boolean,
) {
  const ux = Math.sin(rad);
  const uy = -Math.cos(rad);
  const startOffset = 8;
  const sx = ox + ux * startOffset;
  const sy = oy + uy * startOffset;
  const tx = ox + ux * (startOffset + lenPx);
  const ty = oy + uy * (startOffset + lenPx);

  ctx.save();
  ctx.strokeStyle = 'rgba(4, 8, 16, 0.88)';
  ctx.lineWidth = isEnemy ? 4.2 : 3.2;
  ctx.lineCap = 'round';
  ctx.beginPath();
  ctx.moveTo(sx, sy);
  ctx.lineTo(tx, ty);
  ctx.stroke();

  ctx.strokeStyle = color;
  ctx.lineWidth = isEnemy ? 2.1 : 1.65;
  ctx.beginPath();
  ctx.moveTo(sx, sy);
  ctx.lineTo(tx, ty);
  ctx.stroke();

  const headLen = isEnemy ? 7.5 : 6.2;
  const headW = isEnemy ? 4.4 : 3.5;
  const bx = tx - ux * headLen;
  const by = ty - uy * headLen;
  const nx = -uy;
  const ny = ux;
  ctx.fillStyle = color;
  ctx.strokeStyle = 'rgba(4, 8, 16, 0.9)';
  ctx.lineWidth = 1.1;
  ctx.beginPath();
  ctx.moveTo(tx, ty);
  ctx.lineTo(bx + nx * headW, by + ny * headW);
  ctx.lineTo(bx - nx * headW, by - ny * headW);
  ctx.closePath();
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}

export function drawAircraftSymbol(
  ctx: CanvasRenderingContext2D,
  ox: number,
  oy: number,
  rad: number,
  shape: string,
  fillColor: string,
  strokeColor: string,
  scale: number,
  glowRing: boolean,
) {
  ctx.save();
  if (glowRing) {
    ctx.beginPath();
    ctx.arc(ox, oy, 12.5 * scale, 0, Math.PI * 2);
    ctx.fillStyle = fillColor === '#facc15' ? 'rgba(250, 204, 21, 0.14)' : 'rgba(255, 46, 151, 0.14)';
    ctx.fill();
    ctx.strokeStyle = fillColor;
    ctx.globalAlpha = 0.55;
    ctx.lineWidth = 1.25;
    ctx.stroke();
    ctx.globalAlpha = 1;
  }

  ctx.translate(ox, oy);
  ctx.rotate(rad);
  ctx.scale(scale, scale);

  // Dark outer drop halo for razor contrast over busy satellite terrain
  ctx.shadowColor = 'rgba(2, 6, 14, 0.85)';
  ctx.shadowBlur = 5;
  ctx.fillStyle = fillColor;
  ctx.strokeStyle = strokeColor;
  ctx.lineWidth = 1.35;
  ctx.lineJoin = 'round';
  ctx.beginPath();

  switch (shape) {
    case 'chevron':
      ctx.moveTo(0, -10.5);
      ctx.lineTo(8.2, 8);
      ctx.lineTo(0, 3.6);
      ctx.lineTo(-8.2, 8);
      break;
    case 'triangle':
      ctx.moveTo(0, -10.5);
      ctx.lineTo(7.8, 7.8);
      ctx.lineTo(-7.8, 7.8);
      break;
    case 'diamond':
      ctx.moveTo(0, -9.5);
      ctx.lineTo(7.2, 0);
      ctx.lineTo(0, 9.5);
      ctx.lineTo(-7.2, 0);
      break;
    case 'jet':
    default:
      // High-detail Ace Combat modern twin-tail delta fighter silhouette
      ctx.moveTo(0, -11.8);
      ctx.lineTo(1.8, -6.2);
      ctx.lineTo(2.4, -3.2);
      ctx.lineTo(10.2, 2.4);
      ctx.lineTo(10.2, 4.9);
      ctx.lineTo(3.1, 3.4);
      ctx.lineTo(2.4, 6.9);
      ctx.lineTo(5.4, 9.2);
      ctx.lineTo(5.4, 10.9);
      ctx.lineTo(1.5, 9.5);
      ctx.lineTo(0.8, 10.7);
      ctx.lineTo(-0.8, 10.7);
      ctx.lineTo(-1.5, 9.5);
      ctx.lineTo(-5.4, 10.9);
      ctx.lineTo(-5.4, 9.2);
      ctx.lineTo(-2.4, 6.9);
      ctx.lineTo(-3.1, 3.4);
      ctx.lineTo(-10.2, 4.9);
      ctx.lineTo(-10.2, 2.4);
      ctx.lineTo(-2.4, -3.2);
      ctx.lineTo(-1.8, -6.2);
      break;
  }
  ctx.closePath();
  ctx.fill();
  ctx.shadowColor = 'transparent';
  ctx.stroke();

  // Cockpit canopy specular highlight on jet silhouettes
  if (shape === 'jet' || !shape) {
    ctx.fillStyle = 'rgba(255, 255, 255, 0.72)';
    ctx.beginPath();
    ctx.ellipse(0, -4.6, 0.9, 2.3, 0, 0, Math.PI * 2);
    ctx.fill();
  }
  ctx.restore();
}

/* ============================================================================
   BESPOKE HIGH-RESOLUTION VECTOR TACTICAL MAP SYMBOLS (Zoom-Adaptive!)
   Used identically by BOTH TacticalMapCanvas and ReplayStudio 2D.
   ============================================================================ */

export function drawSamBatterySymbol(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  scale: number,
  opts: { isEnemy: boolean; isLong: boolean; isFocus: boolean; dead: boolean },
) {
  const s = scale * (opts.isFocus ? 1.25 : opts.isLong ? 1.05 : 0.9);
  const col = opts.dead ? '#64748b' : !opts.isEnemy ? '#38bdf8' : opts.isLong ? '#f97316' : '#ef4444';
  const rim = opts.isFocus ? '#facc15' : '#f8fafc';

  ctx.save();
  ctx.translate(x, y);
  ctx.scale(s, s);
  ctx.globalAlpha = opts.dead ? 0.5 : 1;

  // Crisp dark backing shield plate (octagon for LR-SAM, circle for SHORAD)
  ctx.shadowColor = 'rgba(0, 0, 0, 0.7)';
  ctx.shadowBlur = 4;
  ctx.fillStyle = 'rgba(6, 13, 24, 0.92)';
  ctx.strokeStyle = col;
  ctx.lineWidth = opts.isFocus ? 2.1 : 1.55;
  ctx.beginPath();
  if (opts.isLong) {
    const r = 8.4;
    for (let i = 0; i < 8; i++) {
      const a = (i * Math.PI) / 4 + Math.PI / 8;
      const px = Math.cos(a) * r;
      const py = Math.sin(a) * r;
      if (i === 0) ctx.moveTo(px, py);
      else ctx.lineTo(px, py);
    }
    ctx.closePath();
  } else {
    ctx.arc(0, 0, 7.2, 0, Math.PI * 2);
  }
  ctx.fill();
  ctx.shadowColor = 'transparent';
  ctx.stroke();

  // Inner NATO Air-Defense dome arc + vertical SAM missile glyph
  ctx.strokeStyle = col;
  ctx.lineWidth = 1.4;
  ctx.beginPath();
  ctx.arc(0, 3.2, 4.4, Math.PI, 0);
  ctx.stroke();

  ctx.fillStyle = rim;
  ctx.beginPath();
  ctx.moveTo(0, -5.8);
  ctx.lineTo(2.4, -1.5);
  ctx.lineTo(1.1, -1.5);
  ctx.lineTo(1.1, 3.6);
  ctx.lineTo(-1.1, 3.6);
  ctx.lineTo(-1.1, -1.5);
  ctx.lineTo(-2.4, -1.5);
  ctx.closePath();
  ctx.fill();

  if (opts.isFocus) {
    ctx.strokeStyle = '#facc15';
    ctx.lineWidth = 1.3;
    ctx.beginPath();
    ctx.arc(0, 0, 11, 0, Math.PI * 2);
    ctx.stroke();
  }

  if (opts.dead) {
    ctx.strokeStyle = '#ef4444';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(-6, -6); ctx.lineTo(6, 6);
    ctx.moveTo(6, -6); ctx.lineTo(-6, 6);
    ctx.stroke();
  }
  ctx.restore();
}

export function drawAewRadarSymbol(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  scale: number,
  opts: { isEnemy: boolean; isFocus: boolean; dead: boolean },
) {
  const s = scale * (opts.isFocus ? 1.25 : 1.0);
  const col = opts.dead ? '#64748b' : opts.isEnemy ? '#c084fc' : '#22d3ee';

  ctx.save();
  ctx.translate(x, y);
  ctx.scale(s, s);
  ctx.globalAlpha = opts.dead ? 0.5 : 1;

  ctx.shadowColor = 'rgba(0, 0, 0, 0.7)';
  ctx.shadowBlur = 4;
  ctx.fillStyle = 'rgba(7, 13, 25, 0.92)';
  ctx.strokeStyle = opts.isFocus ? '#facc15' : col;
  ctx.lineWidth = opts.isFocus ? 2 : 1.5;
  ctx.beginPath();
  ctx.moveTo(0, -9);
  ctx.lineTo(8.5, 6.5);
  ctx.lineTo(-8.5, 6.5);
  ctx.closePath();
  ctx.fill();
  ctx.shadowColor = 'transparent';
  ctx.stroke();

  // Parabolic radar dish + emission wave inside
  ctx.strokeStyle = col;
  ctx.lineWidth = 1.5;
  ctx.beginPath();
  ctx.arc(-1, 1.5, 4.2, -Math.PI * 0.72, Math.PI * 0.2);
  ctx.stroke();
  ctx.beginPath();
  ctx.moveTo(-1, 1.5);
  ctx.lineTo(2.4, -2);
  ctx.stroke();
  ctx.fillStyle = '#ffffff';
  ctx.beginPath();
  ctx.arc(2.6, -2.2, 1.3, 0, Math.PI * 2);
  ctx.fill();

  if (opts.dead) {
    ctx.strokeStyle = '#ef4444';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(-6, -5); ctx.lineTo(6, 6);
    ctx.moveTo(6, -5); ctx.lineTo(-6, 6);
    ctx.stroke();
  }
  ctx.restore();
}

export function drawShipSymbol(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  scale: number,
  opts: { role: string; isEnemy: boolean; isFocus: boolean; dead: boolean },
) {
  const s = scale * (opts.isFocus ? 1.25 : opts.role === 'Carrier' ? 1.15 : 1.0);
  const col = opts.dead ? '#64748b' : opts.isEnemy ? '#fb7185' : '#38bdf8';

  ctx.save();
  ctx.translate(x, y);
  ctx.scale(s, s);
  ctx.globalAlpha = opts.dead ? 0.48 : 1;
  ctx.shadowColor = 'rgba(0, 0, 0, 0.72)';
  ctx.shadowBlur = 4;

  if (opts.role === 'Carrier') {
    // Angled flight-deck carrier silhouette
    ctx.fillStyle = 'rgba(6, 13, 24, 0.92)';
    ctx.strokeStyle = opts.isFocus ? '#facc15' : col;
    ctx.lineWidth = opts.isFocus ? 2 : 1.5;
    ctx.beginPath();
    ctx.moveTo(-10.5, -2.5);
    ctx.lineTo(7, -4.5);
    ctx.lineTo(11, -1);
    ctx.lineTo(10, 4.2);
    ctx.lineTo(-9.5, 4.2);
    ctx.closePath();
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.stroke();
    // Deck centerline & island
    ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = 1;
    ctx.setLineDash([2.5, 2]);
    ctx.beginPath();
    ctx.moveTo(-8, 1); ctx.lineTo(8, -1.4);
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.fillStyle = col;
    ctx.fillRect(1, 1.5, 3.2, 2);
  } else {
    // Warship / DDG / Cruiser pointed hull silhouette
    ctx.fillStyle = 'rgba(6, 13, 24, 0.92)';
    ctx.strokeStyle = opts.isFocus ? '#facc15' : col;
    ctx.lineWidth = opts.isFocus ? 2 : 1.5;
    ctx.beginPath();
    ctx.moveTo(0, -9.2);
    ctx.lineTo(4.2, -2.2);
    ctx.lineTo(3.6, 7.6);
    ctx.lineTo(-3.6, 7.6);
    ctx.lineTo(-4.2, -2.2);
    ctx.closePath();
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.stroke();
    // Superstructure + radar crossbar
    ctx.fillStyle = col;
    ctx.fillRect(-1.8, -1.8, 3.6, 5.2);
    ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = 1.1;
    ctx.beginPath();
    ctx.moveTo(-3, 0.5); ctx.lineTo(3, 0.5);
    ctx.stroke();
  }

  if (opts.dead) {
    ctx.strokeStyle = '#ef4444';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(-6, -6); ctx.lineTo(6, 6);
    ctx.moveTo(6, -6); ctx.lineTo(-6, 6);
    ctx.stroke();
  }
  ctx.restore();
}

export function drawBaseSymbol(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  scale: number,
  opts: { kind: string; isEnemy: boolean; isFocus: boolean; dead: boolean },
) {
  const isCoastal = opts.kind === 'Coastal ASM';
  const s = scale * (opts.isFocus ? 1.25 : isCoastal ? 1.08 : 0.94);
  const col = opts.dead
    ? '#64748b'
    : isCoastal
      ? opts.isEnemy ? '#f43f5e' : '#2dd4bf'
      : !opts.isEnemy
        ? '#38bdf8'
        : opts.kind === 'Assembly Area'
          ? '#facc15'
          : opts.kind === 'Fuel Depot'
            ? '#fb923c'
            : opts.kind === 'Ammo Depot'
              ? '#f59e0b'
              : '#fb7185';

  ctx.save();
  ctx.translate(x, y);
  ctx.scale(s, s);
  ctx.globalAlpha = opts.dead ? 0.45 : 1;
  ctx.shadowColor = 'rgba(0, 0, 0, 0.68)';
  ctx.shadowBlur = 4;

  if (isCoastal) {
    // Coastal Anti-Ship Missile Battery: diamond shield + slanted AShM arrow
    ctx.fillStyle = 'rgba(6, 13, 24, 0.92)';
    ctx.strokeStyle = opts.isFocus ? '#ffffff' : col;
    ctx.lineWidth = opts.isFocus ? 2.1 : 1.6;
    ctx.beginPath();
    ctx.moveTo(0, -8.5); ctx.lineTo(8.5, 0); ctx.lineTo(0, 8.5); ctx.lineTo(-8.5, 0);
    ctx.closePath();
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.stroke();
    // Slanted twin missile launcher inside
    ctx.strokeStyle = col;
    ctx.lineWidth = 1.8;
    ctx.beginPath();
    ctx.moveTo(-3.6, 3.2); ctx.lineTo(3.4, -3.4);
    ctx.stroke();
    ctx.fillStyle = '#ffffff';
    ctx.beginPath();
    ctx.arc(3.5, -3.5, 1.4, 0, Math.PI * 2);
    ctx.fill();
  } else {
    // Crisp dark square/hex plate with distinctive inner tactical icon
    ctx.fillStyle = 'rgba(6, 13, 24, 0.90)';
    ctx.strokeStyle = opts.isFocus ? '#ffffff' : col;
    ctx.lineWidth = opts.isFocus ? 2 : 1.4;
    ctx.beginPath();
    ctx.roundRect(-6.4, -6.4, 12.8, 12.8, 2.6);
    ctx.fill();
    ctx.shadowColor = 'transparent';
    ctx.stroke();

    ctx.fillStyle = col;
    ctx.strokeStyle = col;
    if (opts.kind === 'Fuel Depot') {
      // Fuel tank drum silhouette
      ctx.beginPath();
      ctx.ellipse(0, -2.5, 3.4, 1.3, 0, 0, Math.PI * 2);
      ctx.fill();
      ctx.fillRect(-3.4, -2.5, 6.8, 5.2);
      ctx.beginPath();
      ctx.ellipse(0, 2.7, 3.4, 1.3, 0, 0, Math.PI * 2);
      ctx.fill();
    } else if (opts.kind === 'Ammo Depot') {
      // Pitched-roof ammo warehouse
      ctx.beginPath();
      ctx.moveTo(-4, -0.5); ctx.lineTo(0, -4.2); ctx.lineTo(4, -0.5);
      ctx.lineTo(4, 3.8); ctx.lineTo(-4, 3.8);
      ctx.closePath();
      ctx.fill();
    } else if (opts.kind === 'Assembly Area') {
      // Sawtooth factory roof
      ctx.beginPath();
      ctx.moveTo(-4.2, 3.6); ctx.lineTo(-4.2, -1.8); ctx.lineTo(-1, 0.5);
      ctx.lineTo(-1, -2.6); ctx.lineTo(2.2, 0.5); ctx.lineTo(2.2, -2.6);
      ctx.lineTo(4.2, -0.8); ctx.lineTo(4.2, 3.6);
      ctx.closePath();
      ctx.fill();
    } else if (opts.kind === 'Strongpoint') {
      // Fortified bunker turret
      ctx.beginPath();
      ctx.arc(0, 1.8, 4.1, Math.PI, 0);
      ctx.lineTo(4.1, 3.6); ctx.lineTo(-4.1, 3.6);
      ctx.closePath();
      ctx.fill();
      ctx.lineWidth = 1.4;
      ctx.beginPath();
      ctx.moveTo(0, -1.5); ctx.lineTo(0, -4.5);
      ctx.stroke();
    } else {
      // TBM / generic base target dot
      ctx.beginPath();
      ctx.moveTo(0, -4.2); ctx.lineTo(2.6, 3.6); ctx.lineTo(-2.6, 3.6);
      ctx.closePath();
      ctx.fill();
    }
  }

  if (opts.dead) {
    ctx.strokeStyle = '#ef4444';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(-5.5, -5.5); ctx.lineTo(5.5, 5.5);
    ctx.moveTo(5.5, -5.5); ctx.lineTo(-5.5, 5.5);
    ctx.stroke();
  }
  ctx.restore();
}

export function drawAirfieldSymbol(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  scale: number,
  opts: { isFriendly: boolean; isCarrier: boolean; isFocus: boolean },
) {
  if (opts.isCarrier) {
    drawShipSymbol(ctx, x, y, scale, {
      role: 'Carrier',
      isEnemy: !opts.isFriendly,
      isFocus: opts.isFocus,
      dead: false,
    });
    return;
  }
  const s = scale * (opts.isFocus ? 1.25 : 1.0);
  const col = opts.isFriendly ? '#22d3ee' : '#fb7185';
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(s, s);
  ctx.shadowColor = 'rgba(0, 0, 0, 0.72)';
  ctx.shadowBlur = 4;
  ctx.fillStyle = 'rgba(5, 13, 24, 0.92)';
  ctx.strokeStyle = opts.isFocus ? '#facc15' : col;
  ctx.lineWidth = opts.isFocus ? 2 : 1.5;
  ctx.beginPath();
  ctx.arc(0, 0, 7.2, 0, Math.PI * 2);
  ctx.fill();
  ctx.shadowColor = 'transparent';
  ctx.stroke();

  // Crisp runway strip icon inside
  ctx.fillStyle = col;
  ctx.fillRect(-2.1, -4.8, 4.2, 9.6);
  ctx.strokeStyle = '#040912';
  ctx.lineWidth = 0.9;
  ctx.setLineDash([1.6, 1.4]);
  ctx.beginPath();
  ctx.moveTo(0, -4); ctx.lineTo(0, 4);
  ctx.stroke();
  ctx.setLineDash([]);
  ctx.restore();
}

export function drawGridAndKeypads(
  ctx: CanvasRenderingContext2D,
  minKm: number,
  spanKm: number,
  vp: MapViewport,
  isLight: boolean,
  zoom: number,
) {
  const maxKm = minKm + spanKm;
  const cellKm = spanKm / 8;

  ctx.save();
  // Minor keypad lines when zoomed in
  if (zoom >= 2.0) {
    ctx.strokeStyle = isLight ? 'rgba(15, 23, 42, 0.09)' : 'rgba(148, 163, 184, 0.14)';
    ctx.lineWidth = 0.85;
    ctx.setLineDash([2, 3]);
    for (let i = 0; i <= 24; i++) {
      if (i % 3 === 0) continue;
      const gx = minKm + (spanKm * i) / 24;
      const gz = minKm + (spanKm * i) / 24;
      const [vx0, vy0] = worldToScreen(gx, maxKm, vp);
      const [vx1, vy1] = worldToScreen(gx, minKm, vp);
      ctx.beginPath(); ctx.moveTo(vx0, vy0); ctx.lineTo(vx1, vy1); ctx.stroke();
      const [hx0, hy0] = worldToScreen(minKm, gz, vp);
      const [hx1, hy1] = worldToScreen(maxKm, gz, vp);
      ctx.beginPath(); ctx.moveTo(hx0, hy0); ctx.lineTo(hx1, hy1); ctx.stroke();
    }
    ctx.setLineDash([]);
  }

  // Primary 8x8 grid lines
  ctx.strokeStyle = isLight ? 'rgba(15, 23, 42, 0.22)' : 'rgba(148, 163, 184, 0.25)';
  ctx.lineWidth = 1;
  for (let i = 0; i <= 8; i++) {
    const gx = minKm + i * cellKm;
    const gz = maxKm - i * cellKm;
    const [vx0, vy0] = worldToScreen(gx, maxKm, vp);
    const [vx1, vy1] = worldToScreen(gx, minKm, vp);
    ctx.beginPath(); ctx.moveTo(vx0, vy0); ctx.lineTo(vx1, vy1); ctx.stroke();
    const [hx0, hy0] = worldToScreen(minKm, gz, vp);
    const [hx1, hy1] = worldToScreen(maxKm, gz, vp);
    ctx.beginPath(); ctx.moveTo(hx0, hy0); ctx.lineTo(hx1, hy1); ctx.stroke();
  }

  // Zoom-scaled corner cell labels (A1..H8)
  const gFontSize = Math.round(Math.max(10, Math.min(13.5, 9.5 + Math.log2(Math.max(1, zoom)) * 1.15)));
  ctx.font = `700 ${gFontSize}px "JetBrains Mono", ui-monospace, monospace`;
  ctx.fillStyle = isLight ? 'rgba(15, 23, 42, 0.62)' : 'rgba(226, 232, 240, 0.50)';
  for (let r = 0; r < 8; r++) {
    for (let c = 0; c < 8; c++) {
      const [cx, cy] = worldToScreen(minKm + c * cellKm, maxKm - r * cellKm, vp);
      if (cx < -35 || cx > vp.w + 15 || cy < -25 || cy > vp.h + 15) continue;
      ctx.fillText(`${String.fromCharCode(65 + r)}${c + 1}`, cx + 5, cy + gFontSize + 3);
    }
  }
  ctx.restore();
}

export function computeScaleBar(spanKm: number, w: number, h: number, zoom: number): { px: number; label: string } {
  const pxPerKm = ((Math.min(w, h) * 0.94) / Math.max(spanKm, 1)) * zoom;
  const targetsKm = [0.2, 0.5, 1, 2, 5, 10, 20, 50, 100];
  let chosen = 10;
  for (const tk of targetsKm) {
    if (tk * pxPerKm >= 46 && tk * pxPerKm <= 140) {
      chosen = tk;
      break;
    }
    if (tk * pxPerKm < 140) chosen = tk;
  }
  return {
    px: Math.max(24, Math.min(140, Math.round(chosen * pxPerKm))),
    label: chosen < 1 ? `${Math.round(chosen * 1000)} m` : `${chosen} km`,
  };
}

export function formatCraftName(raw?: string): string {
  if (!raw) return translate('Unknown');
  const low = raw.toLowerCase();
  if (low.includes('f_16a_block_15_adf_killstreak')) return 'F-16A ADF (Nuke)';
  if (low.includes('f_15c_golden_eagle')) return 'F-15C Golden Eagle';
  if (low.includes('f_15ex')) return 'F-15EX';
  if (low.includes('fa_18')) {
    return raw.toUpperCase().replace(/^FA_18/, 'F/A-18').replace(/_/g, ' ');
  }
  if (low.includes('f_16')) {
    return raw.replace(/^f_16/i, 'F-16').replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
  if (low.includes('f_15')) {
    return raw.replace(/^f_15/i, 'F-15').replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
  if (low.includes('f_14')) {
    return raw.replace(/^f_14/i, 'F-14').replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
  if (low.includes('su_')) {
    return raw.replace(/^su_/i, 'Su-').replace(/_/g, ' ').replace(/\b[a-z]/g, (c) => c.toUpperCase());
  }
  if (low.includes('mig_')) {
    return raw.replace(/^mig_/i, 'MiG-').replace(/_/g, ' ').replace(/\b[a-z]/g, (c) => c.toUpperCase());
  }
  if (low.includes('j_')) {
    return raw.replace(/^j_/i, 'J-').replace(/_/g, ' ').replace(/\b[a-z]/g, (c) => c.toUpperCase());
  }
  if (low.includes('typhoon') || low.includes('ef_2000')) return 'Typhoon / EF-2000';
  if (low.includes('rafale')) return raw.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  if (low.includes('jas39') || low.includes('jas_39')) return 'JAS39 Gripen';
  return raw
    .replace(/_killstreak/gi, ' (Nuke)')
    .replace(/_/g, ' ')
    .replace(/\b[a-z]/g, (c) => c.toUpperCase());
}

/**
 * Outlier-resistant battle bounds for Air RB / non-NE maps so occasional ECS
 * respawn/teleport glitches at ±200 km don't shrink the actual furball to a dot.
 */
export function computeRobustAirBounds(
  tracks: FlightTrack[] | undefined,
  kills: KillEvent[] | undefined,
  fallbackSpanKm: number,
): { minKm: number; spanKm: number; cx: number; cz: number } {
  const xs: number[] = [];
  const zs: number[] = [];
  for (const tr of tracks ?? []) {
    const pts = tr.pts ?? [];
    const stride = Math.max(1, Math.floor(pts.length / 40));
    for (let i = 0; i < pts.length; i += stride) {
      const p = pts[i];
      if (p.j || Math.abs(p.x) > 220 || Math.abs(p.z) > 220) continue;
      xs.push(p.x);
      zs.push(p.z);
    }
  }
  for (const k of kills ?? []) {
    if (k.hasKPos && typeof k.kx === 'number' && typeof k.kz === 'number' && Math.abs(k.kx) < 220 && Math.abs(k.kz) < 220) {
      xs.push(k.kx);
      zs.push(k.kz);
    }
    if (k.hasVPos && typeof k.vx === 'number' && typeof k.vz === 'number' && Math.abs(k.vx) < 220 && Math.abs(k.vz) < 220) {
      xs.push(k.vx);
      zs.push(k.vz);
    }
  }

  if (xs.length < 4) {
    const span = Math.max(60, Math.min(200, fallbackSpanKm || 120));
    return { minKm: -span / 2, spanKm: span, cx: 0, cz: 0 };
  }

  xs.sort((a, b) => a - b);
  zs.sort((a, b) => a - b);
  const q = (arr: number[], frac: number) => arr[Math.min(arr.length - 1, Math.max(0, Math.floor(arr.length * frac)))];
  const xLo = q(xs, 0.03);
  const xHi = q(xs, 0.97);
  const zLo = q(zs, 0.03);
  const zHi = q(zs, 0.97);
  const cx = (xLo + xHi) / 2;
  const cz = (zLo + zHi) / 2;
  const rawSpan = Math.max(xHi - xLo, zHi - zLo);
  const spanKm = Math.max(36, Math.min(220, Math.ceil((rawSpan * 1.32) / 4) * 4));
  return { minKm: cx - spanKm / 2, spanKm, cx, cz };
}
