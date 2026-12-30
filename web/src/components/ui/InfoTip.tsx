import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Info } from 'lucide-react';

export interface InfoTipProps {
  content: React.ReactNode;
  title?: string;
  side?: 'top' | 'bottom' | 'left' | 'right';
  widthClass?: string;
  className?: string;
  iconSize?: number;
}

export const InfoTip: React.FC<InfoTipProps> = ({
  content,
  title,
  side = 'top',
  widthClass = 'max-w-[260px]',
  className = '',
  iconSize = 12,
}) => {
  const [open, setOpen] = useState(false);
  const [pinned, setPinned] = useState(false);
  const [coords, setCoords] = useState<{ top: number; left: number; ready: boolean }>({
    top: -9999,
    left: -9999,
    ready: false,
  });

  const triggerRef = useRef<HTMLButtonElement>(null);
  const popRef = useRef<HTMLDivElement>(null);
  const leaveTimerRef = useRef<number | null>(null);

  const clearLeaveTimer = () => {
    if (leaveTimerRef.current !== null) {
      window.clearTimeout(leaveTimerRef.current);
      leaveTimerRef.current = null;
    }
  };

  const computePosition = useCallback(() => {
    const trig = triggerRef.current;
    const pop = popRef.current;
    if (!trig || !pop) return;

    const tr = trig.getBoundingClientRect();
    const pr = pop.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const gap = 8;
    const margin = 8;

    let top = 0;
    let left = 0;
    let resolvedSide = side;

    if (side === 'top' && tr.top - pr.height - gap < margin && vh - tr.bottom > tr.top) {
      resolvedSide = 'bottom';
    } else if (side === 'bottom' && tr.bottom + pr.height + gap > vh - margin && tr.top > vh - tr.bottom) {
      resolvedSide = 'top';
    } else if (side === 'left' && tr.left - pr.width - gap < margin && vw - tr.right > tr.left) {
      resolvedSide = 'right';
    } else if (side === 'right' && tr.right + pr.width + gap > vw - margin && tr.left > vw - tr.right) {
      resolvedSide = 'left';
    }

    if (resolvedSide === 'top') {
      top = tr.top - pr.height - gap;
      left = tr.left + tr.width / 2 - pr.width / 2;
    } else if (resolvedSide === 'bottom') {
      top = tr.bottom + gap;
      left = tr.left + tr.width / 2 - pr.width / 2;
    } else if (resolvedSide === 'left') {
      top = tr.top + tr.height / 2 - pr.height / 2;
      left = tr.left - pr.width - gap;
    } else {
      top = tr.top + tr.height / 2 - pr.height / 2;
      left = tr.right + gap;
    }

    left = Math.max(margin, Math.min(vw - pr.width - margin, left));
    top = Math.max(margin, Math.min(vh - pr.height - margin, top));

    setCoords({ top, left, ready: true });
  }, [side]);

  useLayoutEffect(() => {
    if (!open) {
      setCoords((prev) => (prev.ready ? { top: -9999, left: -9999, ready: false } : prev));
      return;
    }
    computePosition();
    const raf = window.requestAnimationFrame(computePosition);
    return () => window.cancelAnimationFrame(raf);
  }, [open, content, title, computePosition]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setPinned(false);
        setOpen(false);
      }
    };
    const onOutside = (e: PointerEvent) => {
      const target = e.target as Node | null;
      if (
        target &&
        !triggerRef.current?.contains(target) &&
        !popRef.current?.contains(target)
      ) {
        setPinned(false);
        setOpen(false);
      }
    };
    const onReposition = () => computePosition();

    window.addEventListener('keydown', onKey);
    window.addEventListener('pointerdown', onOutside, true);
    window.addEventListener('scroll', onReposition, true);
    window.addEventListener('resize', onReposition);
    return () => {
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('pointerdown', onOutside, true);
      window.removeEventListener('scroll', onReposition, true);
      window.removeEventListener('resize', onReposition);
    };
  }, [open, computePosition]);

  useEffect(() => () => clearLeaveTimer(), []);

  const handleMouseEnter = (e: React.MouseEvent) => {
    if ((e.nativeEvent as PointerEvent).pointerType === 'touch') return;
    clearLeaveTimer();
    setOpen(true);
  };

  const handleMouseLeave = (e: React.MouseEvent) => {
    if ((e.nativeEvent as PointerEvent).pointerType === 'touch') return;
    if (pinned) return;
    clearLeaveTimer();
    leaveTimerRef.current = window.setTimeout(() => {
      setOpen(false);
    }, 120);
  };

  const handleClick = (e: React.MouseEvent) => {
    e.stopPropagation();
    e.preventDefault();
    clearLeaveTimer();
    if (pinned) {
      setPinned(false);
      setOpen(false);
    } else {
      setPinned(true);
      setOpen(true);
    }
  };

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-label={title || 'Info'}
        aria-expanded={open}
        onClick={handleClick}
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
        className={`inline-flex items-center justify-center w-4 h-4 rounded-full p-0.5 shrink-0 cursor-pointer transition-colors align-middle ${className}`}
        style={{
          color: open ? 'var(--accent)' : 'var(--muted)',
          backgroundColor: open ? 'var(--accent-soft)' : 'transparent',
        }}
      >
        <Info style={{ width: iconSize, height: iconSize }} strokeWidth={2.1} />
      </button>
      {open &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            ref={popRef}
            role="tooltip"
            onClick={(e) => e.stopPropagation()}
            onMouseEnter={handleMouseEnter}
            onMouseLeave={handleMouseLeave}
            className={`fixed z-[90] rounded-lg border px-2.5 py-2 text-[11px] leading-relaxed font-normal normal-case tracking-normal shadow-2xl ${widthClass}`}
            style={{
              top: coords.top,
              left: coords.left,
              opacity: coords.ready ? 1 : 0,
              backgroundColor: 'var(--surface-elev, var(--panel))',
              borderColor: 'var(--border-strong)',
              color: 'var(--text)',
              boxShadow: '0 12px 32px rgba(0, 0, 0, 0.45)',
            }}
          >
            {title && (
              <div
                className="text-[10px] font-bold uppercase tracking-wider mb-1"
                style={{ color: 'var(--accent)' }}
              >
                {title}
              </div>
            )}
            <div style={{ color: 'var(--muted)' }} className="space-y-1">
              {content}
            </div>
          </div>,
          document.body,
        )}
    </>
  );
};

export interface ToggleSwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  accent?: 'cyan' | 'emerald' | 'amber';
  disabled?: boolean;
  label?: string;
  size?: 'sm' | 'xs';
}

export const ToggleSwitch: React.FC<ToggleSwitchProps> = ({
  checked,
  onChange,
  accent = 'cyan',
  disabled = false,
  label,
  size = 'sm',
}) => {
  const activeColor =
    accent === 'emerald'
      ? '#10b981'
      : accent === 'amber'
        ? '#f59e0b'
        : 'var(--accent)';

  const isXs = size === 'xs';
  const trackCls = isXs ? 'w-6 h-3.5' : 'w-7 h-4';
  const thumbCls = isXs ? 'w-2.5 h-2.5' : 'w-3 h-3';
  const thumbTranslate = isXs
    ? checked
      ? 'translate-x-[10px]'
      : 'translate-x-0.5'
    : checked
      ? 'translate-x-[12px]'
      : 'translate-x-0.5';

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={(e) => {
        e.stopPropagation();
        if (!disabled) onChange(!checked);
      }}
      className={`relative inline-flex items-center shrink-0 rounded-full border transition-colors cursor-pointer disabled:opacity-45 disabled:cursor-not-allowed ${trackCls}`}
      style={{
        backgroundColor: checked ? activeColor : 'var(--surface-2)',
        borderColor: checked ? activeColor : 'var(--border-strong)',
      }}
    >
      <span
        className={`pointer-events-none inline-block rounded-full bg-white shadow-sm transition-transform duration-150 ${thumbCls} ${thumbTranslate}`}
      />
    </button>
  );
};

export interface SectionHeaderProps {
  icon?: React.ReactNode;
  title: string;
  count?: number | string;
  tip?: React.ReactNode;
  tipTitle?: string;
  right?: React.ReactNode;
  accentClass?: string;
}

export const SectionHeader: React.FC<SectionHeaderProps> = ({
  icon,
  title,
  count,
  tip,
  tipTitle,
  right,
  accentClass = '',
}) => (
  <div className="flex items-center justify-between gap-2">
    <div
      className={`flex items-center gap-1.5 text-[10.5px] font-bold uppercase tracking-wider min-w-0 ${accentClass}`}
    >
      {icon && <span className="shrink-0 flex items-center">{icon}</span>}
      <span className="truncate">{title}</span>
      {count !== undefined && (
        <span
          className="px-1.5 py-0.2 rounded-full text-[9.5px] font-mono-tac font-semibold shrink-0"
          style={{ backgroundColor: 'var(--surface-2)', color: 'var(--muted)' }}
        >
          {count}
        </span>
      )}
      {tip && <InfoTip title={tipTitle || title} content={tip} />}
    </div>
    {right && <div className="flex items-center gap-1.5 shrink-0">{right}</div>}
  </div>
);
