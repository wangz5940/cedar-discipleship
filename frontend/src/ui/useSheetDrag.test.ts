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
    expect(drag.sheetStyle.value).toEqual({ transform: 'translate3d(0, 100%, 0)' });

    drag.reset();
    expect(drag.dismissing.value).toBe(false);
    expect(drag.dragY.value).toBe(0);
    expect(drag.sheetStyle.value).toEqual({});
  });

  it('commits translate3d(0, 100%, 0) directly onto the sheet panel DOM before v-if unmount', () => {
    vi.useFakeTimers();
    const panelEl = {
      style: { transform: 'translate3d(0, 120.0px, 0)', transition: 'none' },
      offsetHeight: 360,
    };
    const stage = {
      setPointerCapture: vi.fn(),
      hasPointerCapture: vi.fn(() => true),
      releasePointerCapture: vi.fn(),
      closest: vi.fn(() => panelEl),
    };
    const onDismiss = vi.fn(() => {
      expect(panelEl.style.transition).toBe('');
      expect(panelEl.style.transform).toBe('translate3d(0, 100%, 0)');
    });
    const drag = useSheetDrag({ onDismiss, threshold: 88 });

    drag.onPointerDown(makeEvent(200, { currentTarget: stage }));
    vi.advanceTimersByTime(300);
    drag.onPointerMove(makeEvent(320, { currentTarget: stage }));
    drag.onPointerEnd(makeEvent(320, { type: 'pointerup', currentTarget: stage }));

    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it('catches NotFoundError when setPointerCapture or releasePointerCapture fails on ended pointers', () => {
    const stage = {
      setPointerCapture: vi.fn(() => {
        throw new DOMException('No active pointer with the given id is found.', 'NotFoundError');
      }),
      hasPointerCapture: vi.fn(() => true),
      releasePointerCapture: vi.fn(() => {
        throw new DOMException('No active pointer with the given id is found.', 'NotFoundError');
      }),
    };
    const onDismiss = vi.fn();
    const drag = useSheetDrag({ onDismiss, threshold: 88 });

    expect(() => drag.onPointerDown(makeEvent(100, { currentTarget: stage }))).not.toThrow();
    expect(() => drag.onPointerMove(makeEvent(220, { currentTarget: stage }))).not.toThrow();
    expect(() => drag.onPointerEnd(makeEvent(220, { type: 'pointerup', currentTarget: stage }))).not.toThrow();
    expect(onDismiss).toHaveBeenCalledTimes(1);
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
