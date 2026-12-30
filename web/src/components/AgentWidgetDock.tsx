import { translate, type Message } from '../i18n';
import React from 'react';
import { Trash2 } from 'lucide-react';
import { useTacStore } from '../store/useTacStore';
import type { CustomWidget } from '../types';
import { InfoTip } from './ui/InfoTip';
import { TacIntelIcon } from './ui/TacIcons';

interface KpiItem {
  label: string;
  value: string | number;
  sub?: string;
  color?: string;
}

interface ChartPoint {
  label: string;
  value: number;
  color?: string;
}

function renderFormattedLine(line: string): React.ReactNode {
  const parts = line.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return (
        <strong key={idx} className="font-bold text-cyan-300">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith('`') && part.endsWith('`')) {
      return (
        <code
          key={idx}
          className="px-1 py-0.5 rounded font-mono-tac text-[10px]"
          style={{ backgroundColor: 'var(--surface-2)', color: 'var(--accent)' }}
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return <React.Fragment key={idx}>{part}</React.Fragment>;
  });
}

const WidgetBody: React.FC<{ widget: CustomWidget }> = ({ widget }) => {
  const setReplayControl = useTacStore((s) => s.setReplayControl);
  const setCamera = useTacStore((s) => s.setCamera);
  const ui = useTacStore((s) => s.ui);

  const data = widget.data;

  if (widget.type === 'kpi_grid') {
    const items: KpiItem[] = Array.isArray(data)
      ? (data as KpiItem[])
      : Array.isArray((data as { items?: KpiItem[] })?.items)
        ? ((data as { items: KpiItem[] }).items)
        : [];
    return (
      <div className="grid grid-cols-2 gap-1.5">
        {items.map((item, i) => (
          <div
            key={i}
            className="p-2 rounded border"
            style={{ backgroundColor: 'var(--panel)', borderColor: 'var(--border)' }}
          >
            <div className="text-[10px] uppercase tracking-wider truncate" style={{ color: 'var(--muted)' }}>
              {item.label}
            </div>
            <div
              className="text-sm font-bold font-mono-tac mt-0.5"
              style={{ color: item.color || 'var(--accent)' }}
            >
              {item.value}
            </div>
            {item.sub && (
              <div className="text-[10px] truncate" style={{ color: 'var(--muted)' }}>
                {item.sub}
              </div>
            )}
          </div>
        ))}
      </div>
    );
  }

  if (widget.type === 'chart') {
    const obj = (data ?? {}) as {
      kind?: string;
      series?: ChartPoint[];
      points?: ChartPoint[];
      items?: ChartPoint[];
    };
    const pts: ChartPoint[] = obj.series ?? obj.points ?? obj.items ?? (Array.isArray(data) ? (data as ChartPoint[]) : []);
    if (pts.length === 0) {
      return <div className="text-[11px]" style={{ color: 'var(--muted)' }}>{translate('No chart data')}</div>;
    }
    const maxVal = Math.max(1, ...pts.map((p) => Number(p.value) || 0));
    const isLine = obj.kind === 'line';

    if (isLine) {
      const w = 280;
      const h = 95;
      const poly = pts
        .map((p, i) => {
          const x = pts.length > 1 ? 10 + (i / (pts.length - 1)) * (w - 20) : w / 2;
          const y = h - 16 - ((Number(p.value) || 0) / maxVal) * (h - 28);
          return `${x},${y}`;
        })
        .join(' ');
      return (
        <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-24">
          <polyline fill="none" stroke="var(--accent)" strokeWidth="2" points={poly} />
          {pts.map((p, i) => {
            const x = pts.length > 1 ? 10 + (i / (pts.length - 1)) * (w - 20) : w / 2;
            const y = h - 16 - ((Number(p.value) || 0) / maxVal) * (h - 28);
            return <circle key={i} cx={x} cy={y} r="3" fill={p.color || 'var(--accent-2)'} />;
          })}
        </svg>
      );
    }

    return (
      <div className="space-y-1.5">
        {pts.map((p, i) => {
          const val = Number(p.value) || 0;
          const pct = Math.max(2, Math.min(100, (val / maxVal) * 100));
          return (
            <div key={i} className="space-y-0.5 text-[11px]">
              <div className="flex justify-between font-mono-tac">
                <span className="truncate">{p.label}</span>
                <span className="font-bold">{val}</span>
              </div>
              <div className="h-1.5 rounded-full overflow-hidden" style={{ backgroundColor: 'var(--panel)' }}>
                <div
                  className="h-full rounded-full"
                  style={{ width: `${pct}%`, backgroundColor: p.color || 'var(--accent)' }}
                />
              </div>
            </div>
          );
        })}
      </div>
    );
  }

  if (widget.type === 'table') {
    const obj = (data ?? {}) as {
      columns?: string[];
      headers?: string[];
      rows?: unknown[];
    };
    const cols = obj.columns ?? obj.headers ?? [];
    const rows = Array.isArray(obj.rows) ? obj.rows : [];

    const handleRowClick = (row: unknown) => {
      if (!row || typeof row !== 'object' || Array.isArray(row)) return;
      const meta = row as { tSec?: number; timestampSec?: number; x?: number; z?: number; playerId?: number };
      const t = meta.tSec ?? meta.timestampSec;
      if (typeof t === 'number') {
        setReplayControl({ currentTimeSec: t, playing: false });
      }
      if (typeof meta.playerId === 'number') {
        setReplayControl({ focusPlayerId: meta.playerId });
      }
      if (typeof meta.x === 'number' && typeof meta.z === 'number') {
        setCamera(meta.x, meta.z, Math.max(3, ui.camera.zoom));
      }
    };

    return (
      <div className="overflow-x-auto max-h-48 overflow-y-auto">
        <table className="w-full text-[11px] font-mono-tac border-collapse">
          {cols.length > 0 && (
            <thead>
              <tr className="border-b" style={{ borderColor: 'var(--border)', color: 'var(--muted)' }}>
                {cols.map((c, i) => (
                  <th key={i} className="text-left py-1 px-1.5 font-semibold">
                    {c}
                  </th>
                ))}
              </tr>
            </thead>
          )}
          <tbody>
            {rows.map((row, rIdx) => {
              const cells: unknown[] = Array.isArray(row)
                ? row
                : typeof row === 'object' && row !== null && 'cells' in row && Array.isArray((row as { cells: unknown[] }).cells)
                  ? (row as { cells: unknown[] }).cells
                  : [];
              const clickable =
                typeof row === 'object' &&
                row !== null &&
                !Array.isArray(row) &&
                ('tSec' in row || 'timestampSec' in row || 'x' in row || 'playerId' in row);
              return (
                <tr
                  key={rIdx}
                  onClick={() => handleRowClick(row)}
                  className={`border-b last:border-b-0 ${clickable ? 'cursor-pointer hover:bg-cyan-500/10' : ''}`}
                  style={{ borderColor: 'var(--border)' }}
                >
                  {cells.map((cell, cIdx) => {
                    const label =
                      cell && typeof cell === 'object' && 'text' in cell
                        ? String((cell as { text: unknown }).text)
                        : String(cell ?? '');
                    return (
                      <td key={cIdx} className="py-1 px-1.5 truncate max-w-[140px]">
                        {label}
                      </td>
                    );
                  })}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    );
  }

  // Markdown / Text fallback
  const text =
    typeof data === 'string'
      ? data
      : typeof data === 'object' && data !== null
        ? String((data as { text?: string; content?: string; markdown?: string }).text ?? (data as { content?: string }).content ?? (data as { markdown?: string }).markdown ?? JSON.stringify(data, null, 2))
        : '';

  return (
    <div className="space-y-1 text-[11px] leading-relaxed">
      {text.split('\n').map((line, i) => {
        const trimmed = line.trim();
        if (!trimmed) return <div key={i} className="h-1" />;
        if (trimmed.startsWith('### ')) {
          return (
            <div key={i} className="font-bold text-xs pt-1" style={{ color: 'var(--accent)' }}>
              {trimmed.slice(4)}
            </div>
          );
        }
        if (trimmed.startsWith('- ') || trimmed.startsWith('* ')) {
          return (
            <div key={i} className="flex gap-1.5 pl-1">
              <span style={{ color: 'var(--accent)' }}>•</span>
              <span>{renderFormattedLine(trimmed.slice(2))}</span>
            </div>
          );
        }
        return <p key={i}>{renderFormattedLine(line)}</p>;
      })}
    </div>
  );
};

const TYPE_BADGES: Record<string, Message> = {
  kpi_grid: 'KPIs',
  chart: 'Chart',
  table: 'Table',
  markdown: 'Brief',
};

export const AgentWidgetDock: React.FC<{ placementFilter?: string }> = ({ placementFilter }) => {
  const customWidgets = useTacStore((s) => s.ui.customWidgets);
  const clearAllWidgets = useTacStore((s) => s.clearAllWidgets);

  const widgets = Object.values(customWidgets)
    .filter((w) => !placementFilter || w.placement === placementFilter)
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0));

  if (widgets.length === 0) {
    return (
      <div
        className="px-3 py-2 rounded-lg border flex items-center justify-between gap-2 text-[11px]"
        style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border)', color: 'var(--muted)' }}
      >
        <div className="flex items-center gap-1.5 font-semibold" style={{ color: 'var(--text)' }}>
          <TacIntelIcon className="w-3.5 h-3.5" style={{ color: 'var(--accent)' }} />
          <span>{translate('Agent Widget Dock')}</span>
        </div>
        <div className="flex items-center gap-1.5">
          <span>{translate('None')}</span>
          <InfoTip
            title={translate('Agent Widget Dock')}
            content={
              <>
                {translate('AI agents can push live KPIs, charts, clickable tables, and coaching briefings here via')}{' '}
                <code className="font-mono-tac" style={{ color: 'var(--accent)' }}>ui_upsert_widget</code>.
              </>
            }
          />
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-2.5">
      <div className="flex items-center justify-between text-[10px] px-0.5" style={{ color: 'var(--muted)' }}>
        <span className="uppercase tracking-wider font-semibold">{translate('Agent Widgets (')}{widgets.length})</span>
        <button
          onClick={() => clearAllWidgets()}
          className="inline-flex items-center gap-1 text-rose-400 hover:underline cursor-pointer font-semibold"
        >
          <Trash2 className="w-3 h-3" />
          <span>{translate('Clear All')}</span>
        </button>
      </div>
      {widgets.map((w) => (
        <div
          key={w.id}
          className="p-3 rounded-lg border space-y-2"
          style={{ backgroundColor: 'var(--surface)', borderColor: 'var(--border-strong)' }}
        >
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-xs font-bold">
              <TacIntelIcon className="w-3.5 h-3.5 shrink-0" style={{ color: 'var(--accent)' }} />
              <span className="truncate">{w.title}</span>
            </div>
            <span
              className="text-[9px] uppercase font-mono-tac px-1.5 py-0.5 rounded"
              style={{ backgroundColor: 'var(--surface-2)', color: 'var(--muted)' }}
            >
              {TYPE_BADGES[w.type] ? translate(TYPE_BADGES[w.type]) : w.type}
            </span>
          </div>
          <WidgetBody widget={w} />
        </div>
      ))}
    </div>
  );
};
