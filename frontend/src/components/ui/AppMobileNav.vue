<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import UnreadDot from './UnreadDot.vue';
import { BarChart2, Book, BookOpen, MoreHorizontal, Settings, Users } from '@lucide/vue';

const props = defineProps({
  tab: { type: String, required: true },
  moreOpen: Boolean,
  feedbackUnread: Boolean,
  canAdmin: Boolean,
  showGroups: Boolean,
  entrySetting: { type: Boolean, default: undefined },
});
const emit = defineEmits(['navigate', 'more']);

const groupsVisible = computed(() => props.showGroups && props.entrySetting === true);

const items = [
  ['home', '学习', Book],
  ['dashboard', '统计', BarChart2],
  ['groups', '小组', Users],
  ['courses', '课程', BookOpen],
  ['admin', '管理', Settings],
];
const visibleItems = computed(() => items.filter(([id]) => (
  (id !== 'groups' || groupsVisible.value) && (id !== 'admin' || props.canAdmin)
)));

const navRef = ref(null);
const buttonRefs = ref([]);
const tabRects = ref([]);

const currentX = ref(0);
const currentWidth = ref(64);
const targetX = ref(0);
const targetWidth = ref(64);
const velocityX = ref(0);
const isScrubbing = ref(false);
const scrubSlotIndex = ref(-1);
const lensReady = ref(false);

let rafId = null;
let lastTs = 0;
let resizeObserver = null;
let activePointerId = null;
let didScrub = false;
let suppressClick = false;
let suppressClickTimer = null;
let pointerStartX = 0;
let pointerStartY = 0;
let minLensX = 0;
let maxLensX = 0;

function clearSuppressClickTimer() {
  if (suppressClickTimer !== null) {
    clearTimeout(suppressClickTimer);
    suppressClickTimer = null;
  }
}

function setButtonRef(el, idx) {
  if (el) {
    buttonRefs.value[idx] = el;
  } else {
    buttonRefs.value[idx] = null;
  }
}

const activeSlotIndex = computed(() => {
  if (props.moreOpen) return visibleItems.value.length;
  const normalizedTab = props.tab === 'resources' ? 'courses' : props.tab;
  const idx = visibleItems.value.findIndex((item) => item[0] === normalizedTab);
  if (idx >= 0) return idx;
  return visibleItems.value.length;
});

const highlightedSlotIndex = computed(() => (
  isScrubbing.value && scrubSlotIndex.value >= 0 ? scrubSlotIndex.value : activeSlotIndex.value
));

function prefersReducedMotion() {
  return typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function measureTabs(snap = false) {
  if (typeof window === 'undefined') return;
  const nav = navRef.value;
  if (!nav || typeof nav.getBoundingClientRect !== 'function') return;
  const navRect = nav.getBoundingClientRect();
  if (navRect.width <= 0) return;
  const totalSlots = visibleItems.value.length + 1;
  const rects = [];
  for (let i = 0; i < totalSlots; i += 1) {
    const btn = buttonRefs.value[i];
    if (btn && typeof btn.getBoundingClientRect === 'function') {
      const r = btn.getBoundingClientRect();
      rects.push({ left: r.left - navRect.left, width: r.width });
    } else {
      const approxWidth = Math.max(48, (navRect.width - 8) / totalSlots);
      rects.push({ left: 4 + i * approxWidth, width: approxWidth });
    }
  }
  tabRects.value = rects;

  const firstRect = rects[0];
  const lastRect = rects[rects.length - 1];
  const activeIdx = Math.min(rects.length - 1, Math.max(0, activeSlotIndex.value));
  const activeRect = rects[activeIdx];
  if (!activeRect || !firstRect || !lastRect) return;

  minLensX = firstRect.left;
  maxLensX = Math.max(minLensX, lastRect.left + lastRect.width - activeRect.width);
  targetX.value = activeRect.left;
  targetWidth.value = activeRect.width;
  if (snap || !lensReady.value || prefersReducedMotion()) {
    currentX.value = targetX.value;
    currentWidth.value = targetWidth.value;
    velocityX.value = 0;
    lensReady.value = true;
  } else {
    startSpring();
  }
}

function startSpring() {
  if (typeof window === 'undefined' || typeof requestAnimationFrame !== 'function') return;
  if (rafId !== null) return;
  lastTs = typeof performance !== 'undefined' ? performance.now() : Date.now();
  rafId = requestAnimationFrame(stepSpring);
}

function stepSpring(ts) {
  const dt = Math.min(0.032, Math.max(0.004, (ts - lastTs) / 1000));
  lastTs = ts;

  if (prefersReducedMotion()) {
    currentX.value = targetX.value;
    currentWidth.value = targetWidth.value;
    velocityX.value = 0;
    rafId = null;
    return;
  }

  // Critically damped iOS-style spring: snappy settle (~230ms), no rubbery wobble.
  const stiffness = isScrubbing.value ? 620 : 460;
  const damping = isScrubbing.value ? 46 : 38;
  const force = (targetX.value - currentX.value) * stiffness;
  const accel = force - velocityX.value * damping;
  velocityX.value += accel * dt;
  const nextX = currentX.value + velocityX.value * dt;
  currentX.value = maxLensX > minLensX ? Math.max(minLensX, Math.min(maxLensX, nextX)) : nextX;
  currentWidth.value += (targetWidth.value - currentWidth.value) * Math.min(1, dt * 22);

  const settled =
    Math.abs(targetX.value - currentX.value) < 0.15 &&
    Math.abs(velocityX.value) < 1.0 &&
    Math.abs(targetWidth.value - currentWidth.value) < 0.2;

  if (settled && !isScrubbing.value) {
    currentX.value = targetX.value;
    currentWidth.value = targetWidth.value;
    velocityX.value = 0;
    rafId = null;
    return;
  }

  rafId = requestAnimationFrame(stepSpring);
}

const lensStyle = computed(() => {
  const speed = Math.abs(velocityX.value);
  // Subtle optical glass stretch bounded strictly so the lens never clips outside the capsule.
  const stretchX = isScrubbing.value
    ? 1.02 + Math.min(0.04, speed * 0.00004)
    : 1 + Math.min(0.05, speed * 0.00005);
  const squashY = 1 / Math.sqrt(stretchX);
  const liftScale = isScrubbing.value ? 1.03 : 1;

  return {
    width: `${Math.max(44, currentWidth.value)}px`,
    transform: `translate3d(${currentX.value}px, 0, 0) scale(${(stretchX * liftScale).toFixed(4)}, ${(squashY * liftScale).toFixed(4)})`,
    opacity: lensReady.value ? 1 : 0,
  };
});

function findSlotAtClientX(clientX) {
  const nav = navRef.value;
  if (!nav || !tabRects.value.length) return -1;
  const navRect = nav.getBoundingClientRect();
  const relX = clientX - navRect.left;
  let bestIdx = 0;
  let bestDist = Infinity;
  for (let i = 0; i < tabRects.value.length; i += 1) {
    const r = tabRects.value[i];
    const dist = Math.abs(relX - (r.left + r.width / 2));
    if (dist < bestDist) {
      bestDist = dist;
      bestIdx = i;
    }
  }
  return bestIdx;
}

function handlePointerDown(event) {
  if (event.button !== undefined && event.button !== 0) return;
  if (event.isPrimary === false) return;
  const nav = navRef.value;
  if (!nav) return;
  clearSuppressClickTimer();
  suppressClick = false;
  activePointerId = event.pointerId;
  didScrub = false;
  scrubSlotIndex.value = -1;
  pointerStartX = event.clientX || 0;
  pointerStartY = event.clientY || 0;
  if (!tabRects.value.length) {
    measureTabs(true);
  }
}

function handlePointerMove(event) {
  if (activePointerId === null || event.pointerId !== activePointerId) return;
  const nav = navRef.value;
  if (!nav || !tabRects.value.length) return;
  const dx = Math.abs((event.clientX || 0) - pointerStartX);
  const dy = Math.abs((event.clientY || 0) - pointerStartY);
  if (!didScrub) {
    if (dx <= 8 || dx <= dy) return;
    didScrub = true;
    isScrubbing.value = true;
    suppressClick = true;
    try {
      nav.setPointerCapture?.(event.pointerId);
    } catch {
      // Ignore synthetic or ended pointers.
    }
  }

  const navRect = nav.getBoundingClientRect();
  const first = tabRects.value[0];
  const last = tabRects.value[tabRects.value.length - 1];
  const idx = findSlotAtClientX(event.clientX);
  const slotRect = idx >= 0 ? tabRects.value[idx] : null;
  if (slotRect) {
    targetWidth.value = slotRect.width;
    scrubSlotIndex.value = idx;
  }

  minLensX = first.left;
  maxLensX = Math.max(minLensX, last.left + last.width - targetWidth.value);
  const pointerRelX = event.clientX - navRect.left - targetWidth.value / 2;
  targetX.value = Math.max(minLensX, Math.min(maxLensX, pointerRelX));
  startSpring();
}

function handlePointerEnd(event) {
  if (activePointerId === null || event.pointerId !== activePointerId) return;
  const nav = navRef.value;
  const wasScrubbing = didScrub;
  const cancelled = event.type === 'pointercancel';
  const finalSlot = scrubSlotIndex.value >= 0 ? scrubSlotIndex.value : findSlotAtClientX(event.clientX || pointerStartX);

  activePointerId = null;
  didScrub = false;
  isScrubbing.value = false;
  scrubSlotIndex.value = -1;

  try {
    if (nav?.hasPointerCapture?.(event.pointerId)) {
      nav.releasePointerCapture(event.pointerId);
    }
  } catch {
    // Ignore stale pointer capture release errors.
  }

  if (suppressClick) {
    clearSuppressClickTimer();
    suppressClickTimer = setTimeout(() => {
      suppressClick = false;
      suppressClickTimer = null;
    }, 320);
  }

  if (wasScrubbing && !cancelled) {
    if (finalSlot === visibleItems.value.length) {
      emit('more');
    } else if (finalSlot >= 0 && finalSlot < visibleItems.value.length) {
      const targetItem = visibleItems.value[finalSlot];
      if (targetItem && (targetItem[0] !== props.tab || props.moreOpen)) {
        emit('navigate', targetItem[0]);
      }
    }
    nextTick(() => measureTabs(false));
  } else if (wasScrubbing) {
    nextTick(() => measureTabs(false));
  }
}

function handleClickCapture(event) {
  if (!suppressClick) return;
  clearSuppressClickTimer();
  suppressClick = false;
  event.preventDefault();
  event.stopPropagation();
}

function onWindowResize() {
  measureTabs(true);
}

watch(
  () => visibleItems.value.length,
  () => {
    buttonRefs.value.length = visibleItems.value.length + 1;
    if (!isScrubbing.value) {
      nextTick(() => measureTabs(true));
    }
  }
);

watch(
  activeSlotIndex,
  () => {
    if (!isScrubbing.value) {
      nextTick(() => measureTabs(false));
    }
  }
);

onMounted(async () => {
  await nextTick();
  measureTabs(true);
  if (typeof ResizeObserver !== 'undefined' && navRef.value) {
    resizeObserver = new ResizeObserver(() => measureTabs(true));
    resizeObserver.observe(navRef.value);
  }
  if (typeof window !== 'undefined') {
    window.addEventListener('resize', onWindowResize, { passive: true });
  }
});

onBeforeUnmount(() => {
  clearSuppressClickTimer();
  if (rafId !== null && typeof cancelAnimationFrame === 'function') {
    cancelAnimationFrame(rafId);
  }
  resizeObserver?.disconnect();
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', onWindowResize);
  }
});
</script>

<template>
  <nav
    ref="navRef"
    class="mobilebar app-mobile-nav ios27-mobile-tabbar"
    :class="{ 'is-scrubbing': isScrubbing }"
    :style="{ '--mobile-nav-count': visibleItems.length + 1 }"
    aria-label="手机主导航"
    @pointerdown="handlePointerDown"
    @pointermove="handlePointerMove"
    @pointerup="handlePointerEnd"
    @pointercancel="handlePointerEnd"
    @click.capture="handleClickCapture"
  >
    <div
      class="ios27-tabbar-lens"
      :class="{ 'is-scrubbing': isScrubbing, 'is-ready': lensReady }"
      :style="lensStyle"
      aria-hidden="true"
    >
      <span class="ios27-tabbar-lens-specular"></span>
    </div>

    <button
      v-for="(item, index) in visibleItems"
      :key="item[0]"
      :ref="(el) => setButtonRef(el, index)"
      :class="{
        active: highlightedSlotIndex === index,
      }"
      :aria-current="(tab === item[0] || (item[0] === 'courses' && tab === 'resources')) ? 'page' : undefined"
      :aria-label="item[0] === 'admin' ? '管理工作台' : item[1]"
      type="button"
      @click="$emit('navigate', item[0])"
    >
      <component
        :is="item[2]"
        :size="22"
        :stroke-width="highlightedSlotIndex === index ? 2.35 : 2.1"
      />
      <span>{{ item[1] }}</span>
    </button>
    <button
      :ref="(el) => setButtonRef(el, visibleItems.length)"
      :class="{ active: highlightedSlotIndex === visibleItems.length }"
      type="button"
      aria-haspopup="dialog"
      :aria-expanded="moreOpen"
      @click="$emit('more')"
    >
      <MoreHorizontal :size="22" :stroke-width="highlightedSlotIndex === visibleItems.length ? 2.35 : 2.1" />
      <span>更多<UnreadDot v-if="feedbackUnread" /></span>
    </button>
  </nav>
</template>
