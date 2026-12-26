import { computed, ref } from 'vue';

// Native iOS-style vertical sheet drag gesture with upward rubber-banding,
// velocity flick dismissal, and seamless release without flashing back to 0.
export function useSheetDrag({
  enabled = () => true,
  onDismiss = () => {},
  threshold = 88,
  velocityThreshold = 0.45,
} = {}) {
  const dragY = ref(0);
  const dragging = ref(false);
  const dismissing = ref(false);

  let pointerId = null;
  let startY = 0;
  let lastY = 0;
  let lastTime = 0;
  let velocityY = 0;

  function reset() {
    pointerId = null;
    dragging.value = false;
    dismissing.value = false;
    dragY.value = 0;
    velocityY = 0;
  }

  function onPointerDown(event) {
    if (!enabled()) return;
    if (event.button !== undefined && event.button !== 0) return;
    if (event.isPrimary === false) return;
    if (event.target && typeof event.target.closest === 'function' && event.target.closest('button, a, input, select, textarea')) {
      return;
    }
    pointerId = event.pointerId;
    startY = event.clientY || 0;
    lastY = startY;
    lastTime = typeof performance !== 'undefined' ? performance.now() : Date.now();
    velocityY = 0;
    dragging.value = true;
    dismissing.value = false;
    try {
      event.currentTarget?.setPointerCapture?.(event.pointerId);
    } catch {
      // Ignore synthetic or already-ended pointers (prevents NotFoundError).
    }
  }

  function onPointerMove(event) {
    if (!dragging.value || event.pointerId !== pointerId) return;
    const currentY = event.clientY || 0;
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    const dt = Math.max(1, now - lastTime);
    velocityY = (currentY - lastY) / dt;
    lastY = currentY;
    lastTime = now;

    const rawDelta = currentY - startY;
    if (rawDelta < 0) {
      // Subtle iOS rubber-band resistance when pulling upward past detent.
      dragY.value = -Math.min(18, Math.pow(Math.abs(rawDelta), 0.72));
    } else {
      dragY.value = rawDelta;
    }
  }

  function onPointerEnd(event) {
    if (!dragging.value || event.pointerId !== pointerId) return;
    const currentTarget = event.currentTarget;
    try {
      if (currentTarget?.hasPointerCapture?.(event.pointerId)) {
        currentTarget.releasePointerCapture(event.pointerId);
      }
    } catch {
      // Ignore stale pointer capture release errors.
    }
    const cancelled = event.type === 'pointercancel';
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    const recentFlick = now - lastTime < 100 && dragY.value > 24 && velocityY > velocityThreshold;
    const shouldClose = !cancelled && (dragY.value > threshold || recentFlick);

    dragging.value = false;
    pointerId = null;

    if (shouldClose) {
      // Keep dragY intact and smoothly transition panel directly from current dragY
      // out to 100%, even when v-if unmounts the outer backdrop in the same tick.
      dismissing.value = true;
      const panelEl = typeof currentTarget?.closest === 'function'
        ? currentTarget.closest('[role="dialog"], [role="listbox"], .cd-dialog, .app-overlay__panel, .ios27-select-menu')
        : null;
      if (panelEl && panelEl.style) {
        panelEl.style.transition = '';
        void panelEl.offsetHeight;
        panelEl.style.transform = 'translate3d(0, 100%, 0)';
      }
      onDismiss?.();
      return;
    }

    // Smoothly spring back to resting position via the panel's CSS transition.
    dragY.value = 0;
  }

  const sheetStyle = computed(() => {
    if (!enabled()) return {};
    if (dismissing.value) {
      return {
        transform: 'translate3d(0, 100%, 0)',
      };
    }
    if (!dragging.value) return {};
    return {
      transform: `translate3d(0, ${dragY.value.toFixed(1)}px, 0)`,
      transition: 'none',
    };
  });

  return {
    dragY,
    dragging,
    dismissing,
    sheetStyle,
    onPointerDown,
    onPointerMove,
    onPointerEnd,
    reset,
  };
}
