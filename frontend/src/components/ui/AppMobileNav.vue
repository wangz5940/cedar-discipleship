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
const isDragging = ref(false);
const lensReady = ref(false);

let rafId = null;
let lastTs = 0;
let resizeObserver = null;
let activePointerId = null;
let didScrub = false;
let pointerStartX = 0;
let pointerStartY = 0;

function setButtonRef(el, idx) {
  if (el) {
    buttonRefs.value[idx] = el;
  }
}

const activeSlotIndex = computed(() => {
  if (props.moreOpen) return visibleItems.value.length;
  const normalizedTab = props.tab === 'resources' ? 'courses' : props.tab;
  const idx = visibleItems.value.findIndex((item) => item[0] === normalizedTab);
  if (idx >= 0) return idx;
  return visibleItems.value.length;
});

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

  const activeIdx = Math.min(rects.length - 1, Math.max(0, activeSlotIndex.value));
  const activeRect = rects[activeIdx];
  if (!activeRect) return;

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

  const stiffness = isDragging.value ? 520 : 380;
  const damping = isDragging.value ? 34 : 28;
  const force = (targetX.value - currentX.value) * stiffness;
  const accel = force - velocityX.value * damping;
  velocityX.value += accel * dt;
  currentX.value += velocityX.value * dt;
  currentWidth.value += (targetWidth.value - currentWidth.value) * Math.min(1, dt * 18);

  const settled =
    Math.abs(targetX.value - currentX.value) < 0.15 &&
    Math.abs(velocityX.value) < 1.2 &&
    Math.abs(targetWidth.value - currentWidth.value) < 0.2;

  if (settled && !isDragging.value) {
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
  const stretchX = isDragging.value
    ? 1.04 + Math.min(0.14, speed * 0.00018)
    : 1 + Math.min(0.2, speed * 0.00024);
  const squashY = 1 / Math.sqrt(stretchX);
  const liftScale = isDragging.value ? 1.07 : 1;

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
  const nav = navRef.value;
  if (!nav) return;
  activePointerId = event.pointerId;
  didScrub = false;
  pointerStartX = event.clientX || 0;
  pointerStartY = event.clientY || 0;
  isDragging.value = true;
  measureTabs(false);
}

function handlePointerMove(event) {
  if (!isDragging.value || event.pointerId !== activePointerId) return;
  const nav = navRef.value;
  if (!nav || !tabRects.value.length) return;
  const dx = Math.abs((event.clientX || 0) - pointerStartX);
  const dy = Math.abs((event.clientY || 0) - pointerStartY);
  if (!didScrub && (dx <= 6 || dx <= dy)) return;
  if (!didScrub) nav.setPointerCapture?.(event.pointerId);
  didScrub = true;

  const navRect = nav.getBoundingClientRect();
  const first = tabRects.value[0];
  const last = tabRects.value[tabRects.value.length - 1];
  const minX = first.left;
  const maxX = last.left + last.width - targetWidth.value;

  const pointerRelX = event.clientX - navRect.left - targetWidth.value / 2;
  targetX.value = Math.max(minX, Math.min(maxX, pointerRelX));

  const idx = findSlotAtClientX(event.clientX);
  if (idx >= 0 && idx < visibleItems.value.length) {
    const targetItem = visibleItems.value[idx];
    if (targetItem && targetItem[0] !== props.tab) {
      emit('navigate', targetItem[0]);
    }
  }
  startSpring();
}

function handlePointerEnd(event) {
  if (!isDragging.value || event.pointerId !== activePointerId) return;
  const wasScrubbing = didScrub;
  isDragging.value = false;
  activePointerId = null;
  didScrub = false;

  if (wasScrubbing) {
    const idx = findSlotAtClientX(event.clientX);
    if (idx === visibleItems.value.length) {
      emit('more');
    } else if (idx >= 0 && idx < visibleItems.value.length) {
      const targetItem = visibleItems.value[idx];
      if (targetItem) emit('navigate', targetItem[0]);
    }
  }
  nextTick(() => measureTabs(false));
}

function onWindowResize() {
  measureTabs(true);
}

watch(
  [activeSlotIndex, () => visibleItems.value.length],
  () => {
    if (!isDragging.value) {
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
    :class="{ 'is-scrubbing': isDragging }"
    :style="{ '--mobile-nav-count': visibleItems.length + 1 }"
    aria-label="手机主导航"
    @pointerdown="handlePointerDown"
    @pointermove="handlePointerMove"
    @pointerup="handlePointerEnd"
    @pointercancel="handlePointerEnd"
  >
    <div
      class="ios27-tabbar-lens"
      :class="{ 'is-scrubbing': isDragging, 'is-ready': lensReady }"
      :style="lensStyle"
      aria-hidden="true"
    >
      <span class="ios27-tabbar-lens-specular"></span>
    </div>

    <button
      v-for="(item, index) in visibleItems"
      :key="item[0]"
      :ref="(el) => setButtonRef(el, index)"
      :class="{ active: (tab === item[0] || (item[0] === 'courses' && tab === 'resources')) }"
      :aria-current="(tab === item[0] || (item[0] === 'courses' && tab === 'resources')) ? 'page' : undefined"
      :aria-label="item[0] === 'admin' ? '管理工作台' : item[1]"
      type="button"
      @click="$emit('navigate', item[0])"
    >
      <component
        :is="item[2]"
        :size="22"
        :stroke-width="(tab === item[0] || (item[0] === 'courses' && tab === 'resources')) ? 2.35 : 2.1"
      />
      <span>{{ item[1] }}</span>
    </button>
    <button
      :ref="(el) => setButtonRef(el, visibleItems.length)"
      :class="{ active: moreOpen }"
      type="button"
      aria-haspopup="dialog"
      :aria-expanded="moreOpen"
      @click="$emit('more')"
    >
      <MoreHorizontal :size="22" :stroke-width="moreOpen ? 2.35 : 2.1" />
      <span>更多<UnreadDot v-if="feedbackUnread" /></span>
    </button>
  </nav>
</template>
