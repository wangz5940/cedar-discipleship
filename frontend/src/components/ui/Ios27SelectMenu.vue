<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { Check, Search, X } from '@lucide/vue';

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
const sheetDragY = ref(0);
const isSheetDragging = ref(false);

let activeSelect = null;
let sheetDragPointerId = null;
let sheetDragStartY = 0;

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
  sheetDragY.value = 0;
  isSheetDragging.value = false;
  sheetDragPointerId = null;
  if (restoreFocus && target && typeof target.focus === 'function') {
    target.focus();
  }
}

function onSheetDragStart(event) {
  if (!isMobile.value) return;
  if (event.button !== undefined && event.button !== 0) return;
  if (event.target && typeof event.target.closest === 'function' && event.target.closest('button')) return;
  sheetDragPointerId = event.pointerId;
  sheetDragStartY = event.clientY || 0;
  isSheetDragging.value = true;
  sheetDragY.value = 0;
  event.currentTarget?.setPointerCapture?.(event.pointerId);
}

function onSheetDragMove(event) {
  if (!isSheetDragging.value || event.pointerId !== sheetDragPointerId) return;
  const deltaY = Math.max(0, (event.clientY || 0) - sheetDragStartY);
  sheetDragY.value = deltaY;
}

function onSheetDragEnd(event) {
  if (!isSheetDragging.value || event.pointerId !== sheetDragPointerId) return;
  const shouldClose = sheetDragY.value > 64;
  isSheetDragging.value = false;
  sheetDragPointerId = null;
  sheetDragY.value = 0;
  if (shouldClose) {
    closeMenu(true);
  }
}

const mobileSheetStyle = computed(() => {
  if (!isMobile.value) return popoverStyle.value;
  if (sheetDragY.value <= 0) return {};
  return {
    transform: `translate3d(0, ${Math.round(sheetDragY.value)}px, 0)`,
    transition: isSheetDragging.value ? 'none' : undefined,
  };
});

function chooseOption(entry) {
  if (!entry || entry.disabled || !activeSelect) return;
  const target = activeSelect;
  const changed = target.value !== entry.value;
  target.value = entry.value;
  selectedValue.value = entry.value;
  if (changed) {
    target.dispatchEvent(new Event('input', { bubbles: true }));
    target.dispatchEvent(new Event('change', { bubbles: true }));
  }
  closeMenu(true);
}

function isEnhanceableSelect(el) {
  if (!el || el.tagName !== 'SELECT') return false;
  if (el.disabled || el.multiple || Number(el.size || 0) > 1) return false;
  if (el.dataset?.nativeSelect === 'true') return false;
  return true;
}

function onDocumentMouseDown(event) {
  if (event.button !== 0) return;
  const target = event.target;
  if (!isEnhanceableSelect(target)) return;
  event.preventDefault();
  target.focus?.();
  if (open.value && activeSelect === target) {
    closeMenu(false);
    return;
  }
  openForSelect(target);
}

function onDocumentClick(event) {
  const target = event.target;
  if (!isEnhanceableSelect(target)) return;
  // Prevent native picker on touch devices where mousedown may not fire first
  event.preventDefault();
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
        chooseOption(entry);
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
  document.addEventListener('mousedown', onDocumentMouseDown, true);
  document.addEventListener('click', onDocumentClick, true);
  document.addEventListener('keydown', onDocumentKeyDown, true);
  window.addEventListener('resize', onViewportChange, { passive: true });
});

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return;
  document.removeEventListener('mousedown', onDocumentMouseDown, true);
  document.removeEventListener('click', onDocumentClick, true);
  document.removeEventListener('keydown', onDocumentKeyDown, true);
  window.removeEventListener('resize', onViewportChange);
});

defineExpose({ openForSelect, closeMenu, chooseOption, open, filteredItems });
</script>

<template>
  <Teleport to="body">
    <Transition name="ios27-select-fade">
      <div
        v-if="open"
        class="ios27-select-backdrop"
        :class="{ 'is-mobile': isMobile }"
        @pointerdown.self="closeMenu(true)"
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
            @pointerdown="onSheetDragStart"
            @pointermove="onSheetDragMove"
            @pointerup="onSheetDragEnd"
            @pointercancel="onSheetDragEnd"
          ></div>

          <header
            v-if="isMobile || showSearch"
            class="ios27-select-header"
            @pointerdown="onSheetDragStart"
            @pointermove="onSheetDragMove"
            @pointerup="onSheetDragEnd"
            @pointercancel="onSheetDragEnd"
          >
            <strong v-if="isMobile" class="ios27-select-title">{{ title }}</strong>
            <button
              v-if="isMobile"
              type="button"
              class="ios27-select-close"
              aria-label="关闭选项菜单"
              @click="closeMenu(true)"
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
            <button type="button" class="ios27-select-cancel" @click="closeMenu(true)">
              取消
            </button>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
