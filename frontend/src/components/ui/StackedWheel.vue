<script setup>
import { computed, ref, watch } from 'vue';
import { ChevronDown, ChevronUp } from '@lucide/vue';
import { useStackGesture } from '../../ui/useStackGesture';

const props = defineProps({
  items: { type: Array, default: () => [] },
  itemKey: { type: Function, required: true },
  ariaLabel: { type: String, default: '层叠滚动列表' },
  cardHeight: { type: Number, default: 210 },
  controlsAtBottom: Boolean,
});

const emit = defineEmits(['change']);
const position = ref(0);
const gesture = useStackGesture({
  position,
  count: () => props.items.length,
  cardSelector: '.stacked-wheel__card.active',
  onCommit: emitChange,
});
const { dragging, reducedMotion } = gesture;

const activeIndex = computed(() => (props.items.length ? mod(Math.round(position.value), props.items.length) : 0));

const cards = computed(() => {
  const total = props.items.length;
  if (!total) return [];
  const center = Math.round(position.value);
  // Put positive stack offsets before -1 so ties (e.g. 2-item stacks at rest)
  // keep the second card peeking neatly underneath instead of hidden above.
  const offsets = total === 1 ? [0] : total === 2 ? [0, 1, -1] : [0, 1, 2, 3, -1];
  const byKey = new Map();
  for (let i = 0; i < offsets.length; i += 1) {
    const offset = offsets[i];
    const virtualIndex = center + offset;
    const itemIndex = mod(virtualIndex, total);
    const item = props.items[itemIndex];
    const key = String(props.itemKey(item));
    const rel = virtualIndex - position.value;
    const existing = byKey.get(key);
    // For short lists (e.g. 2 items), keep the instance closest to the active center.
    if (!existing || Math.abs(rel) < Math.abs(existing.rel)) {
      byKey.set(key, {
        key,
        item,
        rel,
        isActive: offset === 0,
        style: cardStyle(rel),
      });
    }
  }
  return Array.from(byKey.values());
});

watch(() => props.items.map((item) => props.itemKey(item)).join('|'), () => {
  gesture.stop();
  position.value = 0;
  emitChange();
});

function mod(value, total) {
  return ((value % total) + total) % total;
}

function cardStyle(rel) {
  // rel === 0: front active card
  // rel < 0: departing / incoming card above the stack
  // rel > 0: stacked cards resting neatly below
  if (rel < 0) {
    const abs = Math.min(1.2, Math.abs(rel));
    const travel = reducedMotion ? abs * 16 : abs * (props.cardHeight * 0.78);
    const scale = reducedMotion ? 1 : 1 - abs * 0.04;
    const opacity = Math.max(0, 1 - Math.pow(Math.min(1, abs), 1.35));
    return {
      transform: `translate3d(-50%, calc(-50% - ${travel.toFixed(2)}px), 0) scale(${scale.toFixed(4)})`,
      opacity: opacity.toFixed(3),
      zIndex: 60,
    };
  }
  const depth = Math.min(3.5, rel);
  const offsetY = depth * 9;
  const scale = Math.max(0.84, 1 - depth * 0.042);
  const opacity = Math.max(0, 1 - depth * 0.24);
  return {
    transform: `translate3d(-50%, calc(-50% + ${offsetY.toFixed(2)}px), 0) scale(${scale.toFixed(4)})`,
    opacity: opacity.toFixed(3),
    zIndex: Math.round(50 - depth * 10),
  };
}

function emitChange() {
  const item = props.items[activeIndex.value];
  if (item) emit('change', item, activeIndex.value);
}
</script>

<template>
  <section class="stacked-wheel" :class="{ 'stacked-wheel--bottom-controls': controlsAtBottom }" :style="{ '--stack-card-height': `${cardHeight}px` }">
    <div v-if="items.length || !controlsAtBottom" class="stacked-wheel__head">
      <span v-if="!controlsAtBottom">{{ ariaLabel }}</span>
      <div v-if="items.length" class="stacked-wheel__controls">
        <button class="quiet" type="button" :aria-label="`上一项${ariaLabel}`" @click="gesture.step(-1)"><ChevronUp :size="16" /></button>
        <b>{{ String(activeIndex + 1).padStart(2, '0') }} / {{ String(items.length).padStart(2, '0') }}</b>
        <button class="quiet" type="button" :aria-label="`下一项${ariaLabel}`" @click="gesture.step(1)"><ChevronDown :size="16" /></button>
      </div>
    </div>
    <div
      v-if="items.length"
      class="stacked-wheel__stage"
      :class="{ dragging }"
      role="region"
      :aria-label="ariaLabel"
      tabindex="0"
      @pointerdown="gesture.start"
      @pointermove="gesture.move"
      @pointerup="gesture.end"
      @pointercancel="gesture.end"
      @lostpointercapture="gesture.end"
      @wheel="gesture.wheel"
      @keydown="gesture.key"
      @click.capture="gesture.click"
    >
      <article
        v-for="card in cards"
        :key="card.key"
        class="stacked-wheel__card"
        :class="{ active: card.isActive, swipeable: items.length > 1 }"
        :style="card.style"
        role="group"
        :aria-label="`${ariaLabel}第 ${activeIndex + 1} 项`"
        :aria-hidden="!card.isActive"
        :inert="!card.isActive"
      >
        <slot :item="card.item" :active="card.isActive" />
      </article>
    </div>
    <div v-else class="stacked-wheel__empty"><slot name="empty">暂无内容</slot></div>
  </section>
</template>

<style scoped>
.stacked-wheel { min-width: 0; }
.stacked-wheel--bottom-controls { display: flex; flex-direction: column; }
.stacked-wheel--bottom-controls .stacked-wheel__head { order: 1; justify-content: center; margin: 8px 0 0; }
.stacked-wheel--bottom-controls .stacked-wheel__controls { gap: 12px; padding: 4px; border: 1px solid var(--cd-border); border-radius: 14px; background: var(--cd-bg); }
.stacked-wheel--bottom-controls .stacked-wheel__controls button { width: 44px; min-width: 44px; min-height: 44px; }
.stacked-wheel__head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; color: var(--cd-muted); font-size: 12px; }
.stacked-wheel__head b { color: var(--cd-text); font-variant-numeric: tabular-nums; }
.stacked-wheel__controls { display: flex; align-items: center; gap: 4px; }
.stacked-wheel__controls button { display: grid; width: 32px; min-width: 32px; min-height: 32px; padding: 0; place-items: center; }
.stacked-wheel__stage { position: relative; height: calc(var(--stack-card-height) + 42px); overflow: hidden; touch-action: pan-y pinch-zoom; user-select: none; cursor: grab; outline: none; }
.stacked-wheel__stage:focus-visible { border-radius: var(--cd-radius-card); box-shadow: 0 0 0 3px rgb(47 107 69 / 18%); }
.stacked-wheel__stage.dragging { cursor: grabbing; }
.stacked-wheel__card { position: absolute; top: 50%; left: 50%; width: calc(100% - 40px); height: var(--stack-card-height); overflow: hidden; transform-origin: center center; backface-visibility: hidden; will-change: transform, opacity; }
.stacked-wheel__card.active.swipeable { touch-action: pan-x pinch-zoom; }
.stacked-wheel__card:not(.active), .stacked-wheel__stage.dragging .stacked-wheel__card { pointer-events: none; }
.stacked-wheel__card > :deep(*) { height: 100%; }
.stacked-wheel__empty { display: grid; min-height: 112px; place-items: center; border: 1px dashed var(--cd-border); border-radius: var(--cd-radius-card); color: var(--cd-muted); font-size: 13px; }
@media (prefers-reduced-motion: reduce) { .stacked-wheel__card { will-change: auto; } }
</style>
