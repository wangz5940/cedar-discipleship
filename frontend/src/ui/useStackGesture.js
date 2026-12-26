import { onBeforeUnmount, ref } from 'vue';

// Shared by every stacked selector: 180px follows one card, release settles with an iOS-like spring.
export function useStackGesture({ position, count, cardSelector, onCommit }) {
  const dragging = ref(false);
  const animating = ref(false);
  const reducedMotion = typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
  let frame = 0;
  let timer = 0;
  let suppressTimer = 0;
  let gesture = null;
  let suppressClick = false;

  const stop = () => {
    if (typeof cancelAnimationFrame === 'function') cancelAnimationFrame(frame);
    clearTimeout(timer);
    clearTimeout(suppressTimer);
    animating.value = false;
  };

  function snap(target = Math.round(position.value), initialVelocity = 0) {
    stop();
    const finish = () => {
      position.value = count() ? ((target % count()) + count()) % count() : 0;
      animating.value = false;
      onCommit();
    };
    if (reducedMotion || typeof requestAnimationFrame !== 'function') return finish();

    animating.value = true;
    let current = position.value;
    // initialVelocity is in cards/ms; convert to cards/s and bound for stability.
    let velocity = Math.max(-6, Math.min(6, initialVelocity * 1000));
    let lastTime = typeof performance !== 'undefined' ? performance.now() : Date.now();
    const stiffness = 380;
    const damping = 36;

    const tick = (now) => {
      const dt = Math.min(0.032, Math.max(0.004, (now - lastTime) / 1000));
      lastTime = now;

      const force = (target - current) * stiffness;
      const accel = force - velocity * damping;
      velocity += accel * dt;
      current += velocity * dt;
      position.value = current;

      if (Math.abs(target - current) < 0.002 && Math.abs(velocity) < 0.02) {
        finish();
      } else {
        frame = requestAnimationFrame(tick);
      }
    };
    frame = requestAnimationFrame(tick);
  }

  function start(event) {
    clearTimeout(suppressTimer);
    suppressClick = false;
    if (count() < 2 || !event.isPrimary || event.button > 0
      || !event.target.closest(cardSelector)
      || event.target.closest('button, a, input, select, textarea, label')) return;
    stop();
    gesture = {
      id: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      origin: position.value,
      lastY: event.clientY,
      time: typeof performance !== 'undefined' ? performance.now() : Date.now(),
      velocity: 0,
    };
  }

  function move(event) {
    if (!gesture || event.pointerId !== gesture.id) return;
    const distance = gesture.y - event.clientY;
    if (!dragging.value) {
      if (Math.max(Math.abs(distance), Math.abs(event.clientX - gesture.x)) < 6) return;
      if (Math.abs(event.clientX - gesture.x) > Math.abs(distance)) {
        gesture = null;
        if (!Number.isInteger(position.value)) snap();
        return;
      }
      dragging.value = true;
      suppressClick = true;
      try {
        event.currentTarget?.setPointerCapture?.(event.pointerId);
      } catch {
        // Ignore synthetic or ended pointers.
      }
    }
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    const dt = Math.max(1, now - gesture.time);
    const instantVelocity = Math.max(-0.006, Math.min(0.006,
      (gesture.lastY - event.clientY) / 180 / dt));
    gesture.velocity = gesture.velocity * 0.35 + instantVelocity * 0.65;
    position.value = gesture.origin + distance / 180;
    gesture.lastY = event.clientY;
    gesture.time = now;
  }

  function end(event) {
    // Transferring implicit touch capture from a child to the stage is not a release.
    if (event.type === 'lostpointercapture' && event.target !== event.currentTarget) return;
    if (!gesture || event.pointerId !== gesture.id) return;
    const previous = gesture;
    gesture = null;
    if (!dragging.value) {
      if (!Number.isInteger(position.value)) snap();
      return;
    }
    dragging.value = false;
    const cancelled = event.type === 'pointercancel' || event.type === 'lostpointercapture';
    const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
    const recent = !cancelled && now - previous.time < 90;
    const momentum = recent
      ? Math.max(-0.42, Math.min(0.42, previous.velocity * 85))
      : 0;
    snap(Math.round(position.value + momentum), recent ? previous.velocity : 0);
    try {
      if (event.currentTarget?.hasPointerCapture?.(event.pointerId)) {
        event.currentTarget.releasePointerCapture(event.pointerId);
      }
    } catch {
      // Ignore stale pointer capture release errors.
    }
    if (suppressClick) {
      clearTimeout(suppressTimer);
      suppressTimer = setTimeout(() => {
        suppressClick = false;
      }, 320);
    }
  }

  function wheel(event) {
    if (count() < 2 || !event.target.closest(cardSelector) || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;
    event.preventDefault();
    stop();
    const pixels = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 180 : 1);
    position.value += Math.max(-90, Math.min(90, pixels)) / 180;
    timer = window.setTimeout(() => snap(), 110);
  }

  function step(offset) {
    if (count() > 1) snap(Math.round(position.value) + offset);
  }

  function key(event) {
    if (event.target !== event.currentTarget || !['ArrowUp', 'ArrowDown'].includes(event.key)) return;
    event.preventDefault();
    step(event.key === 'ArrowDown' ? 1 : -1);
  }

  function click(event) {
    if (!suppressClick) return;
    clearTimeout(suppressTimer);
    suppressClick = false;
    event.preventDefault();
    event.stopPropagation();
  }

  onBeforeUnmount(stop);
  return { dragging, animating, reducedMotion, start, move, end, wheel, key, click, step, stop };
}
