import { useSyncExternalStore } from 'react';

// Phones only: a touch screen that is narrow (upright) or short (sideways). Tablets and desktops keep the full layout.
const PHONE_QUERY = '(pointer: coarse) and (max-width: 600px), (pointer: coarse) and (max-height: 500px)';

const query = (): MediaQueryList | null =>
  typeof window !== 'undefined' && typeof window.matchMedia === 'function' ? window.matchMedia(PHONE_QUERY) : null;

export const isPhone = (): boolean => Boolean(query()?.matches);

export function useIsPhone(): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const mq = query();
      mq?.addEventListener('change', onChange);
      return () => mq?.removeEventListener('change', onChange);
    },
    isPhone,
    () => false,
  );
}

/** Full-screen canvases redraw on every finger movement, so phones render them at 2x instead of 3x. */
export const canvasDpr = (): number => Math.min(window.devicePixelRatio || 1, isPhone() ? 2 : 3);

/** Marks phones on <html> for the stylesheet and stops Safari from zooming the page itself. */
export function initTouchScreen(): void {
  const sync = () => document.documentElement.classList.toggle('phone', isPhone());
  sync();
  query()?.addEventListener('change', sync);

  // iOS Safari ignores user-scalable=no, so a pinch that touches a button or panel would zoom the whole page.
  if (navigator.maxTouchPoints > 0) {
    const block = (e: Event) => e.preventDefault();
    for (const type of ['gesturestart', 'gesturechange', 'gestureend']) {
      document.addEventListener(type, block, { passive: false });
    }
    document.addEventListener(
      'touchmove',
      (e) => {
        if (e.touches.length > 1 && e.cancelable) e.preventDefault();
      },
      { passive: false },
    );
  }
}

/** Where to point the map so that (x, z) lands in the middle of what an open phone panel leaves visible. */
export function centerBesidePanel(x: number, z: number, zoom: number, spanKm: number): [number, number] {
  const canvas = document.querySelector('canvas.touch-canvas');
  const panel = document.querySelector('.phone .phone-sheet, .phone .phone-drawer');
  if (!isPhone() || !canvas || !panel) return [x, z];
  const map = canvas.getBoundingClientRect();
  const cover = panel.getBoundingClientRect();
  const pxPerKm = ((Math.min(map.width, map.height) * 0.94) / Math.max(spanKm, 1)) * zoom;
  return window.innerWidth > window.innerHeight
    ? [x + Math.max(0, map.right - cover.left) / 2 / pxPerKm, z]
    : [x, z - Math.max(0, map.bottom - cover.top) / 2 / pxPerKm];
}
