<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { Check, Search, X } from '@lucide/vue';
import { useSheetDrag } from '../../ui/useSheetDrag';

const open = ref(false);
const title = ref('请选择');
const selectedValue = ref('');
const items = ref([]);
const searchQuery = ref('');
const highlightedIndex = ref(-1);
const isMobile = ref(false);
const popoverStyle = ref({});
const panelRef = ref(null);
const searchInputRef = ref(null);

let activeSelect = null;
let backdropPointerDown = false;
let touchStartInfo = null;
let lastTouchOpenAt = 0;

const sheetDrag = useSheetDrag({
  enabled: () => isMobile.value,
  onDismiss: () => closeMenu(false),
});

const showSearch = computed(() => {
  let optionCount = 0;
  for (let i = 0; i < items.value.length; i += 1) {
    if (items.value[i].kind === 'option') optionCount += 1;
  }
  return optionCount > 10;
});

const filteredItems = computed(() => {
  const q = searchQuery.value.trim().toLowerCase();
  if (!q) return items.value;
  const result = [];
  let pendingGroup = null;
  for (let i = 0; i < items.value.length; i += 1) {
    const entry = items.value[i];
    if (entry.kind === 'group') {
      pendingGroup = entry;
    } else if (entry.label.toLowerCase().includes(q)) {
      if (pendingGroup) {
        result.push(pendingGroup);
        pendingGroup = null;
      }
      result.push(entry);
    }
  }
  return result;
});

const selectableIndices = computed(() => {
  const list = [];
  for (let i = 0; i < filteredItems.value.length; i += 1) {
    const entry = filteredItems.value[i];
    if (entry.kind === 'option' && !entry.disabled) {
      list.push(i);
    }
  }
  return list;
});

function readSelectLabel(selectEl) {
  const aria = selectEl.getAttribute('aria-label');
  if (aria) return aria;
  const closestLabel = typeof selectEl.closest === 'function' ? selectEl.closest('label') : null;
  if (closestLabel) {
    const labelSpan = closestLabel.querySelector('.admin-field-label, span');
    if (labelSpan && labelSpan.textContent) {
      return labelSpan.textContent.trim();
    }
  }
  const titleAttr = selectEl.getAttribute('title');
  if (titleAttr) return titleAttr;
  return '请选择';
}

function readSelectItems(selectEl) {
  const parsed = [];
  const children = selectEl.children || [];
  for (let i = 0; i < children.length; i += 1) {
    const child = children[i];
    if (child.tagName === 'OPTGROUP') {
      parsed.push({
        kind: 'group',
        key: `group-${i}`,
        label: child.label || '',
      });
      const opts = child.children || [];
      for (let j = 0; j < opts.length; j += 1) {
        const opt = opts[j];
        if (opt.tagName === 'OPTION') {
          parsed.push({
            kind: 'option',
            key: `opt-${i}-${j}`,
            value: opt.value,
            label: (opt.textContent || opt.label || '').trim(),
            disabled: Boolean(child.disabled || opt.disabled),
          });
        }
      }
    } else if (child.tagName === 'OPTION') {
      parsed.push({
        kind: 'option',
        key: `opt-${i}`,
        value: child.value,
        label: (child.textContent || child.label || '').trim(),
        disabled: Boolean(child.disabled),
      });
    }
  }
  return parsed;
}

function computePopoverPosition(selectEl) {
  if (typeof window === 'undefined') return {};
  const mobile = window.innerWidth < 768;
  isMobile.value = mobile;
  if (mobile) return {};

  const rect = selectEl.getBoundingClientRect();
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const menuWidth = Math.min(Math.max(rect.width, 200), Math.min(360, vw - 24));
  const estHeight = Math.min(340, Math.max(120, items.value.length * 42 + 24));

  let left = rect.left;
  if (left + menuWidth > vw - 12) {
    left = Math.max(12, rect.right - menuWidth);
  }
  if (left < 12) left = 12;

  const spaceBelow = vh - rect.bottom - 12;
  const spaceAbove = rect.top - 12;
  const openUpward = spaceBelow < estHeight && spaceAbove > spaceBelow;

  if (openUpward) {
    return {
      left: `${Math.round(left)}px`,
      bottom: `${Math.round(vh - rect.top + 6)}px`,
      width: `${Math.round(menuWidth)}px`,
      maxHeight: `${Math.max(160, Math.min(380, spaceAbove - 8))}px`,
    };
  }
  return {
    left: `${Math.round(left)}px`,
    top: `${Math.round(rect.bottom + 6)}px`,
    width: `${Math.round(menuWidth)}px`,
    maxHeight: `${Math.max(160, Math.min(380, spaceBelow - 8))}px`,
  };
}

function openForSelect(selectEl) {
  if (!selectEl || selectEl.disabled) return;
  if (selectEl.multiple || Number(selectEl.size || 0) > 1) return;
  if (selectEl.dataset?.nativeSelect === 'true') return;

  activeSelect = selectEl;
  title.value = readSelectLabel(selectEl);
  selectedValue.value = selectEl.value;
  items.value = readSelectItems(selectEl);
  searchQuery.value = '';
  sheetDrag.reset();
  popoverStyle.value = computePopoverPosition(selectEl);
  open.value = true;

  const currentIdx = items.value.findIndex(
    (entry) => entry.kind === 'option' && entry.value === selectEl.value && !entry.disabled
  );
  highlightedIndex.value = currentIdx;

  nextTick(() => {
    if (showSearch.value && searchInputRef.value && !isMobile.value) {
      searchInputRef.value.focus();
    }
    const activeBtn = panelRef.value?.querySelector('.ios27-select-option.is-selected');
    if (activeBtn && typeof activeBtn.scrollIntoView === 'function') {
      activeBtn.scrollIntoView({ block: 'nearest' });
    }
  });
}

function closeMenu(restoreFocus = false) {
  const target = activeSelect;
  open.value = false;
  activeSelect = null;
  searchQuery.value = '';
  if (restoreFocus && target && typeof target.focus === 'function') {
    target.focus();
  }
}

const mobileSheetStyle = computed(() => {
  if (!isMobile.value) return popoverStyle.value;
  return sheetDrag.sheetStyle.value;
});

function chooseOption(entry, restoreFocus = false) {
  if (!entry || entry.disabled || !activeSelect) return;
  const target = activeSelect;
  const changed = target.value !== entry.value;
  target.value = entry.value;
  selectedValue.value = entry.value;
  if (changed) {
    target.dispatchEvent(new Event('input', { bubbles: true }));
    target.dispatchEvent(new Event('change', { bubbles: true }));
  }
  closeMenu(restoreFocus);
}

function isEnhanceableSelect(el) {
  if (!el || el.tagName !== 'SELECT') return false;
  if (el.disabled || el.multiple || Number(el.size || 0) > 1) return false;
  if (el.dataset?.nativeSelect === 'true') return false;
  return true;
}

function findEnhanceableSelect(target) {
  if (!target) return null;
  const el = target.tagName === 'SELECT'
    ? target
    : typeof target.closest === 'function'
      ? target.closest('select')
      : null;
  return isEnhanceableSelect(el) ? el : null;
}

function onBackdropPointerDown(event) {
  backdropPointerDown = event.target === event.currentTarget;
}

function onBackdropClick(event) {
  const shouldClose = backdropPointerDown && event.target === event.currentTarget;
  backdropPointerDown = false;
  if (shouldClose) {
    closeMenu(false);
  }
}

function onDocumentTouchStart(event) {
  if (!event.touches || event.touches.length !== 1) {
    touchStartInfo = null;
    return;
  }
  const selectEl = findEnhanceableSelect(event.target);
  if (!selectEl) {
    touchStartInfo = null;
    return;
  }
  const touch = event.touches[0];
  touchStartInfo = {
    selectEl,
    x: touch.clientX,
    y: touch.clientY,
  };
}

function onDocumentTouchMove(event) {
  if (!touchStartInfo || !event.touches || !event.touches.length) return;
  const touch = event.touches[0];
  if (
    Math.abs(touch.clientX - touchStartInfo.x) > 10 ||
    Math.abs(touch.clientY - touchStartInfo.y) > 10
  ) {
    touchStartInfo = null;
  }
}

function onDocumentTouchEnd(event) {
  if (!touchStartInfo) return;
  const { selectEl } = touchStartInfo;
  touchStartInfo = null;
  if (!isEnhanceableSelect(selectEl)) return;
  if (event.cancelable) {
    event.preventDefault();
  }
  lastTouchOpenAt = Date.now();
  if (
    typeof document !== 'undefined' &&
    document.activeElement &&
    document.activeElement !== document.body &&
    typeof document.activeElement.blur === 'function'
  ) {
    document.activeElement.blur();
  }
  openForSelect(selectEl);
}

function onDocumentMouseDown(event) {
  if (event.button !== 0) return;
  const target = findEnhanceableSelect(event.target);
  if (!target) return;
  event.preventDefault();
  if (Date.now() - lastTouchOpenAt < 450) {
    return;
  }
  if (open.value && activeSelect === target) {
    closeMenu(false);
    return;
  }
  openForSelect(target);
}

function onDocumentClick(event) {
  const target = findEnhanceableSelect(event.target);
  if (!target) return;
  // Prevent native picker on touch/label activation where mousedown did not target <select>
  event.preventDefault();
  if (Date.now() - lastTouchOpenAt < 450) {
    return;
  }
  if (!open.value || activeSelect !== target) {
    openForSelect(target);
  }
}

function onDocumentKeyDown(event) {
  if (open.value) {
    if (event.key === 'Escape') {
      event.preventDefault();
      closeMenu(true);
      return;
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const valid = selectableIndices.value;
      if (!valid.length) return;
      const curPos = valid.indexOf(highlightedIndex.value);
      const delta = event.key === 'ArrowDown' ? 1 : -1;
      const nextPos = curPos < 0 ? 0 : (curPos + delta + valid.length) % valid.length;
      highlightedIndex.value = valid[nextPos];
      return;
    }
    if (event.key === 'Enter' && highlightedIndex.value >= 0) {
      const entry = filteredItems.value[highlightedIndex.value];
      if (entry && entry.kind === 'option' && !entry.disabled) {
        event.preventDefault();
        chooseOption(entry, true);
      }
    }
    return;
  }

  const target = event.target;
  if (!isEnhanceableSelect(target)) return;
  if (event.key === ' ' || event.key === 'Enter' || event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault();
    openForSelect(target);
  }
}

function onViewportChange() {
  if (!open.value || !activeSelect) return;
  popoverStyle.value = computePopoverPosition(activeSelect);
}

onMounted(() => {
  if (typeof document === 'undefined') return;
  document.addEventListener('touchstart', onDocumentTouchStart, { capture: true, passive: true });
  document.addEventListener('touchmove', onDocumentTouchMove, { capture: true, passive: true });
  document.addEventListener('touchend', onDocumentTouchEnd, { capture: true, passive: false });
  document.addEventListener('mousedown', onDocumentMouseDown, true);
  document.addEventListener('click', onDocumentClick, true);
  document.addEventListener('keydown', onDocumentKeyDown, true);
  window.addEventListener('resize', onViewportChange, { passive: true });
});

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return;
  document.removeEventListener('touchstart', onDocumentTouchStart, true);
  document.removeEventListener('touchmove', onDocumentTouchMove, true);
  document.removeEventListener('touchend', onDocumentTouchEnd, true);
  document.removeEventListener('mousedown', onDocumentMouseDown, true);
  document.removeEventListener('click', onDocumentClick, true);
  document.removeEventListener('keydown', onDocumentKeyDown, true);
  window.removeEventListener('resize', onViewportChange);
});

defineExpose({ openForSelect, closeMenu, chooseOption, open, filteredItems });
</script>

<template>
  <Teleport to="body">
    <Transition name="ios27-select-fade" @after-leave="sheetDrag.reset">
      <div
        v-if="open"
        class="ios27-select-backdrop"
        :class="{ 'is-mobile': isMobile }"
        @pointerdown="onBackdropPointerDown"
        @click.self="onBackdropClick"
      >
        <section
          ref="panelRef"
          class="ios27-select-menu"
          :class="{ 'is-mobile': isMobile }"
          :style="mobileSheetStyle"
          role="listbox"
          :aria-label="title"
        >
          <div
            v-if="isMobile"
            class="ios27-select-grabber"
            aria-hidden="true"
            @pointerdown="sheetDrag.onPointerDown"
            @pointermove="sheetDrag.onPointerMove"
            @pointerup="sheetDrag.onPointerEnd"
            @pointercancel="sheetDrag.onPointerEnd"
          ></div>

          <header
            v-if="isMobile || showSearch"
            class="ios27-select-header"
            @pointerdown="sheetDrag.onPointerDown"
            @pointermove="sheetDrag.onPointerMove"
            @pointerup="sheetDrag.onPointerEnd"
            @pointercancel="sheetDrag.onPointerEnd"
          >
            <strong v-if="isMobile" class="ios27-select-title">{{ title }}</strong>
            <button
              v-if="isMobile"
              type="button"
              class="ios27-select-close"
              aria-label="关闭选项菜单"
              @click="closeMenu(false)"
            >
              <X :size="18" />
            </button>
          </header>

          <div v-if="showSearch" class="ios27-select-search">
            <Search :size="15" aria-hidden="true" />
            <input
              ref="searchInputRef"
              v-model="searchQuery"
              type="search"
              placeholder="筛选选项…"
              aria-label="筛选下拉选项"
            />
          </div>

          <div class="ios27-select-list">
            <template v-for="(entry, idx) in filteredItems" :key="entry.key">
              <div v-if="entry.kind === 'group'" class="ios27-select-group">
                {{ entry.label }}
              </div>
              <button
                v-else
                type="button"
                role="option"
                class="ios27-select-option"
                :class="{
                  'is-selected': entry.value === selectedValue,
                  'is-highlighted': idx === highlightedIndex,
                }"
                :aria-selected="entry.value === selectedValue"
                :disabled="entry.disabled"
                @mouseenter="highlightedIndex = idx"
                @click="chooseOption(entry)"
              >
                <span class="ios27-select-option__label">{{ entry.label }}</span>
                <Check v-if="entry.value === selectedValue" :size="16" :stroke-width="2.5" class="ios27-select-option__check" />
              </button>
            </template>
            <div v-if="!filteredItems.length" class="ios27-select-empty">
              没有匹配的选项
            </div>
          </div>

          <footer v-if="isMobile" class="ios27-select-footer">
            <button type="button" class="ios27-select-cancel" @click="closeMenu(false)">
              取消
            </button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
