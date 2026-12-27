import { translate } from '../i18n';
import type { CustomLayer, MapShape } from '../types';
import { kmToPx, worldToScreen, type MapViewport } from './tactical';

export interface CanvasHitItem {
  x: number;
  y: number;
  r: number;
  title: string;
  subtitle?: string;
  body?: string;
  shape?: MapShape;
  targetKey?: string;
  subId?: string;
  afId?: string;
  playerId?: number;
  timestampSec?: number;
  worldX?: number;
  worldZ?: number;
}

function drawIcon(
  ctx: CanvasRenderingContext2D,
  icon: string,
  cx: number,
  cy: number,
  headingDeg = 0,
) {
  ctx.save();
  ctx.translate(cx, cy);
  if (icon === 'plane' || icon === 'triangle') {
    ctx.rotate((headingDeg * Math.PI) / 180);
  }
  ctx.beginPath();
  if (icon === 'star') {
    for (let i = 0; i < 10; i++) {
      const r = i % 2 === 0 ? 9 : 4;
      const a = (i * Math.PI) / 5 - Math.PI / 2;
      if (i === 0) ctx.moveTo(Math.cos(a) * r, Math.sin(a) * r);
      else ctx.lineTo(Math.cos(a) * r, Math.sin(a) * r);
    }
    ctx.closePath();
  } else if (icon === 'diamond') {
    ctx.moveTo(0, -8);
    ctx.lineTo(8, 0);
    ctx.lineTo(0, 8);
    ctx.lineTo(-8, 0);
    ctx.closePath();
  } else if (icon === 'target') {
    ctx.arc(0, 0, 7, 0, Math.PI * 2);
    ctx.moveTo(-10, 0);
    ctx.lineTo(-4, 0);
    ctx.moveTo(4, 0);
    ctx.lineTo(10, 0);
    ctx.moveTo(0, -10);
    ctx.lineTo(0, -4);
    ctx.moveTo(0, 4);
    ctx.lineTo(0, 10);
  } else if (icon === 'alert') {
    ctx.moveTo(0, -9);
    ctx.lineTo(8.5, 7);
    ctx.lineTo(-8.5, 7);
    ctx.closePath();
  } else if (icon === 'plane') {
    ctx.moveTo(0, -9);
    ctx.lineTo(6.5, 6);
    ctx.lineTo(0, 3);
    ctx.lineTo(-6.5, 6);
    ctx.closePath();
  } else {
    // triangle / default
    ctx.moveTo(0, -8);
    ctx.lineTo(7, 6);
    ctx.lineTo(-7, 6);
    ctx.closePath();
  }
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}

function drawChevron(ctx: CanvasRenderingContext2D, x: number, y: number, angleRad: number, size = 6) {
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate(angleRad);
  ctx.beginPath();
  ctx.moveTo(-size, -size * 0.65);
  ctx.lineTo(size * 0.6, 0);
  ctx.lineTo(-size, size * 0.65);
  ctx.stroke();
  ctx.restore();
}

export function renderCustomLayers(
  ctx: CanvasRenderingContext2D,
  layersRecord: Record<string, CustomLayer>,
  vp: MapViewport,
  hits: CanvasHitItem[],
  isLight: boolean,
) {
  const layers = Object.values(layersRecord)
    .filter((l) => l && l.visible)
    .sort((a, b) => (a.zIndex ?? 0) - (b.zIndex ?? 0));

  for (const layer of layers) {
    const baseAlpha = Math.max(0, Math.min(1, layer.opacity ?? 1));
    if (baseAlpha <= 0.01) continue;

    ctx.save();
    ctx.globalAlpha = baseAlpha;

    for (const shape of layer.shapes ?? []) {
      const color = shape.color || '#00e5ff';
      const fillColor = shape.fillColor || 'rgba(0, 229, 255, 0.16)';
      const lineWidth = shape.lineWidth || 2;

      if (shape.kind === 'heatmap' && shape.x !== undefined && shape.z !== undefined) {
        const [sx, sy] = worldToScreen(shape.x, shape.z, vp);
        const rPx = Math.max(18, kmToPx(shape.radiusKm ?? 4, vp));
        const intensity = Math.max(0.1, Math.min(1, shape.intensity ?? 0.65));

        ctx.save();
        if (!isLight) ctx.globalCompositeOperation = 'lighter';
        const grad = ctx.createRadialGradient(sx, sy, 0, sx, sy, rPx);
        grad.addColorStop(0, shape.fillColor || `rgba(255, 90, 54, ${(0.55 * intensity).toFixed(2)})`);
        grad.addColorStop(0.45, shape.color || `rgba(250, 204, 21, ${(0.28 * intensity).toFixed(2)})`);
        grad.addColorStop(1, 'rgba(0, 0, 0, 0)');
        ctx.fillStyle = grad;
        ctx.beginPath();
        ctx.arc(sx, sy, rPx, 0, Math.PI * 2);
        ctx.fill();
        ctx.restore();

        if (shape.label || shape.tooltip) {
          hits.push({
            x: sx,
            y: sy,
            r: Math.min(rPx, 28),
            title: shape.label || layer.name,
            subtitle: translate('Agent Layer: {name}', { name: layer.name }),
            body: shape.tooltip,
            shape,
            timestampSec: shape.timestampSec,
            worldX: shape.x,
            worldZ: shape.z,
          });
        }
        continue;
      }

      if (shape.kind === 'circle' && shape.x !== undefined && shape.z !== undefined) {
        const [sx, sy] = worldToScreen(shape.x, shape.z, vp);
        const rPx = Math.max(4, kmToPx(shape.radiusKm ?? 3, vp));
        ctx.save();
        ctx.strokeStyle = color;
        ctx.fillStyle = fillColor;
        ctx.lineWidth = lineWidth;
        if (shape.dashed) ctx.setLineDash([6, 4]);
        ctx.beginPath();
        ctx.arc(sx, sy, rPx, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
        ctx.setLineDash([]);
        if (shape.label) {
          ctx.font = '700 11px monospace';
          ctx.fillStyle = color;
          ctx.fillText(shape.label, sx + 6, sy - rPx - 4);
        }
        ctx.restore();

        hits.push({
          x: sx,
          y: sy,
          r: Math.min(24, Math.max(10, rPx)),
          title: shape.label || translate('Zone'),
          subtitle: `${layer.name} · R=${(shape.radiusKm ?? 0).toFixed(1)} km`,
          body: shape.tooltip,
          shape,
          timestampSec: shape.timestampSec,
          worldX: shape.x,
          worldZ: shape.z,
        });
        continue;
      }

      if (shape.kind === 'sector' && shape.x !== undefined && shape.z !== undefined) {
        const [sx, sy] = worldToScreen(shape.x, shape.z, vp);
        const rPx = Math.max(12, kmToPx(shape.radiusKm ?? 15, vp));
        const hdg = shape.headingDeg ?? 0;
        const spread = shape.spreadDeg ?? 45;
        const centerAngle = (hdg * Math.PI) / 180 - Math.PI / 2;
        const halfSpread = ((spread / 2) * Math.PI) / 180;

        ctx.save();
        ctx.strokeStyle = color;
        ctx.fillStyle = fillColor;
        ctx.lineWidth = lineWidth;
        if (shape.dashed) ctx.setLineDash([5, 4]);
        ctx.beginPath();
        ctx.moveTo(sx, sy);
        ctx.arc(sx, sy, rPx, centerAngle - halfSpread, centerAngle + halfSpread);
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
        ctx.setLineDash([]);
        if (shape.label) {
          const lx = sx + Math.cos(centerAngle) * rPx * 0.65;
          const ly = sy + Math.sin(centerAngle) * rPx * 0.65;
          ctx.font = '700 11px monospace';
          ctx.fillStyle = color;
          ctx.fillText(shape.label, lx, ly);
        }
        ctx.restore();

        hits.push({
          x: sx,
          y: sy,
          r: 14,
          title: shape.label || translate('Sector'),
          subtitle: `${layer.name} · HDG ${Math.round(hdg)}° ±${Math.round(spread / 2)}°`,
          body: shape.tooltip,
          shape,
          timestampSec: shape.timestampSec,
          worldX: shape.x,
          worldZ: shape.z,
        });
        continue;
      }

      if (shape.kind === 'marker' && shape.x !== undefined && shape.z !== undefined) {
        const [sx, sy] = worldToScreen(shape.x, shape.z, vp);
        ctx.save();
        ctx.fillStyle = color;
        ctx.strokeStyle = isLight ? '#0f172a' : '#ffffff';
        ctx.lineWidth = 1.6;
        drawIcon(ctx, shape.icon || 'diamond', sx, sy, shape.headingDeg ?? 0);
        if (shape.label) {
          ctx.font = '700 11px monospace';
          const tw = ctx.measureText(shape.label).width;
          ctx.fillStyle = isLight ? 'rgba(255,255,255,0.9)' : 'rgba(5,10,18,0.88)';
          ctx.strokeStyle = color;
          ctx.lineWidth = 1;
          ctx.fillRect(sx + 10, sy - 9, tw + 8, 17);
          ctx.strokeRect(sx + 10, sy - 9, tw + 8, 17);
          ctx.fillStyle = isLight ? '#0f172a' : color;
          ctx.fillText(shape.label, sx + 14, sy + 3);
        }
        ctx.restore();

        hits.push({
          x: sx,
          y: sy,
          r: 13,
          title: shape.label || translate('Marker'),
          subtitle: `${layer.name} (${shape.x.toFixed(1)}, ${shape.z.toFixed(1)} km)`,
          body: shape.tooltip,
          shape,
          timestampSec: shape.timestampSec,
          worldX: shape.x,
          worldZ: shape.z,
        });
        continue;
      }

      if ((shape.kind === 'polyline' || shape.kind === 'polygon') && shape.points && shape.points.length >= 2) {
        const screenPts = shape.points.map(([px, pz]) => worldToScreen(px, pz, vp));
        ctx.save();
        ctx.strokeStyle = color;
        ctx.fillStyle = fillColor;
        ctx.lineWidth = lineWidth;
        if (shape.dashed) ctx.setLineDash([7, 5]);

        ctx.beginPath();
        screenPts.forEach(([sx, sy], i) => {
          if (i === 0) ctx.moveTo(sx, sy);
          else ctx.lineTo(sx, sy);
        });
        if (shape.kind === 'polygon') {
          ctx.closePath();
          ctx.fill();
        }
        ctx.stroke();
        ctx.setLineDash([]);

        if (shape.kind === 'polyline' && shape.arrows) {
          for (let i = 0; i < screenPts.length - 1; i++) {
            const [x0, y0] = screenPts[i];
            const [x1, y1] = screenPts[i + 1];
            const len = Math.hypot(x1 - x0, y1 - y0);
            if (len < 22) continue;
            const ang = Math.atan2(y1 - y0, x1 - x0);
            const midX = (x0 + x1) / 2;
            const midY = (y0 + y1) / 2;
            drawChevron(ctx, midX, midY, ang, 5.5);
            if (i === screenPts.length - 2) {
              drawChevron(ctx, x1 - Math.cos(ang) * 4, y1 - Math.sin(ang) * 4, ang, 6.5);
            }
          }
        }

        const mid = screenPts[Math.floor(screenPts.length / 2)];
        const midWorld = shape.points[Math.floor(shape.points.length / 2)];
        if (shape.label && mid) {
          ctx.font = '700 11px monospace';
          const tw = ctx.measureText(shape.label).width;
          ctx.fillStyle = isLight ? 'rgba(255,255,255,0.9)' : 'rgba(5,10,18,0.88)';
          ctx.strokeStyle = color;
          ctx.lineWidth = 1;
          ctx.fillRect(mid[0] - tw / 2 - 4, mid[1] - 18, tw + 8, 16);
          ctx.strokeRect(mid[0] - tw / 2 - 4, mid[1] - 18, tw + 8, 16);
          ctx.fillStyle = isLight ? '#0f172a' : color;
          ctx.fillText(shape.label, mid[0] - tw / 2, mid[1] - 6);
        }
        ctx.restore();

        if (mid && midWorld) {
          hits.push({
            x: mid[0],
            y: mid[1],
            r: 14,
            title: shape.label || (shape.kind === 'polygon' ? translate('Polygon') : translate('Vector Path')),
            subtitle: translate('Agent Layer: {name}', { name: layer.name }),
            body: shape.tooltip,
            shape,
            timestampSec: shape.timestampSec,
            worldX: midWorld[0],
            worldZ: midWorld[1],
          });
        }
      }
    }

    ctx.restore();
  }
}
