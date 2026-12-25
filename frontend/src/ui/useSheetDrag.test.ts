import { afterEach, describe, expect, it, vi } from 'vitest';
import { useSheetDrag } from './useSheetDrag';

function makeEvent(y: number, overrides: Record<string, unknown> = {}) {
  const stage = {
    setPointerCapture: vi.fn(),
    hasPointerCapture: vi.fn(() => true),
    releasePointerCapture: vi.fn(),
  };
  return {
    pointerId: 1,
    isPrimary: true,
    button: 0,
    clientY: y,
    type: 'pointermove',
    target: { closest: () => null },
    currentTarget: stage,
    ...overrides,
  };
}

describe('useSheetDrag', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('applies bounded upward rubber-band resistance and springs back on release', () => {
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss });

    drag.onPointerDown(makeEvent(300));
    drag.onPointerMove(makeEvent(200));
    expect(drag.dragY.value).toBeLessThan(0);
    expect(drag.dragY.value).toBeGreaterThanOrEqual(-18);
    expect(drag.sheetStyle.value).toMatchObject({ transition: 'none' });

    drag.onPointerEnd(makeEvent(200, { type: 'pointerup' }));
    expect(drag.dragging.value).toBe(false);
    expect(drag.dragY.value).toBe(0);
    expect(onDismiss).not.toHaveBeenCalled();
  });

  it('springs back smoothly when pulled down slowly below threshold', () => {
    vi.useFakeTimers();
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss, threshold: 88 });

    drag.onPointerDown(makeEvent(200));
    vi.advanceTimersByTime(250);
    drag.onPointerMove(makeEvent(250));
    expect(drag.dragY.value).toBe(50);

    drag.onPointerEnd(makeEvent(250, { type: 'pointerup' }));
    expect(drag.dragging.value).toBe(false);
    expect(drag.dismissing.value).toBe(false);
    expect(drag.dragY.value).toBe(0);
    expect(onDismiss).not.toHaveBeenCalled();
  });

  it('dismisses on a fast downward flick below distance threshold', () => {
    vi.useFakeTimers();
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss, threshold: 88 });

    drag.onPointerDown(makeEvent(200));
    vi.advanceTimersByTime(30);
    drag.onPointerMove(makeEvent(250));
    drag.onPointerEnd(makeEvent(250, { type: 'pointerup' }));

    expect(drag.dismissing.value).toBe(true);
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it('dismisses without snapping dragY back to 0 when pulled past threshold', () => {
    vi.useFakeTimers();
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss, threshold: 88 });

    drag.onPointerDown(makeEvent(200));
    vi.advanceTimersByTime(300);
    drag.onPointerMove(makeEvent(320));
    drag.onPointerEnd(makeEvent(320, { type: 'pointerup' }));

    expect(onDismiss).toHaveBeenCalledTimes(1);
    expect(drag.dismissing.value).toBe(true);
    expect(drag.dragY.value).toBe(120);

    drag.reset();
    expect(drag.dismissing.value).toBe(false);
    expect(drag.dragY.value).toBe(0);
  });

  it('ignores gestures starting on interactive controls inside the header', () => {
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss });

    drag.onPointerDown(makeEvent(200, { target: { closest: () => ({ tagName: 'BUTTON' }) } }));
    drag.onPointerMove(makeEvent(360));
    drag.onPointerEnd(makeEvent(360, { type: 'pointerup' }));

    expect(drag.dragging.value).toBe(false);
    expect(onDismiss).not.toHaveBeenCalled();
  });
});
