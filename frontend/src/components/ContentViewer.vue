<script setup>
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue';
import { storeToRefs } from 'pinia';
import { ExternalLink, X } from '@lucide/vue';
import { useContentViewerStore } from '../stores/contentViewer';
import {
  closeViewer,
  extractPdfPageRange,
  openContentTarget,
  openViewerItemInNewWindow,
  sameViewerItem,
  toast,
} from '../legacy-app';
import UploadedCoursePlayer from './UploadedCoursePlayer.vue';
import OriginalCoursePlayer from './OriginalCoursePlayer.vue';
import { playbackLesson } from '../runtime/mediaStudy';
import AppOverlay from './ui/AppOverlay.vue';
import { vDialogFocus } from '../ui/dialogFocus';

const PdfViewer = defineAsyncComponent(() => import('./PdfViewer.vue'));
const viewerStore = useContentViewerStore();
const { viewer } = storeToRefs(viewerStore);

const readerPreferenceKey = 'agp_reader_preferences_v1';
const readerPreferences = loadReaderPreferences();
const readerFontSize = ref(readerPreferences.fontSize);
const readerLineHeight = ref(readerPreferences.lineHeight);
const readerSettingsOpen = ref(false);
const readerMain = ref(null);
const readerProgress = ref(0);
const relatedMenu = ref(null);
watch(
  [readerFontSize, readerLineHeight],
  ([fontSize, lineHeight]) => {
    localStorage.setItem(readerPreferenceKey, JSON.stringify({ fontSize, lineHeight }));
    nextTick(updateReaderProgress);
  },
);

const relatedSections = computed(() => {
  const sections = viewer.value?.relatedSections;
  return Array.isArray(sections) ? sections : [];
});

const isMediaViewer = computed(() => ['video', 'audio'].includes(viewer.value?.type));
const isMarkdownViewer = computed(() => viewer.value?.type === 'markdown');
const hasRelatedSidebar = computed(() => relatedSections.value.length > 0);
const activeSection = computed(() => {
  return relatedSections.value.find((section) => section.items?.some((item) => sameViewerItem(item, viewer.value))) || null;
});
const activeSectionItems = computed(() => activeSection.value?.items || []);
const activeIndex = computed(() => activeSectionItems.value.findIndex((item) => sameViewerItem(item, viewer.value)));
const previousItem = computed(() => {
  if (activeIndex.value <= 0) return null;
  return activeSectionItems.value[activeIndex.value - 1] || null;
});
const nextItem = computed(() => {
  if (activeIndex.value < 0 || activeIndex.value >= activeSectionItems.value.length - 1) return null;
  return activeSectionItems.value[activeIndex.value + 1] || null;
});
const readerStyle = computed(() => ({
  '--reader-font-size': `${readerFontSize.value}px`,
  '--reader-line-height': String(readerLineHeight.value),
}));
const mediaLessons = computed(() => {
  const items = relatedSections.value.flatMap(section => section.items || []).filter(item => ['audio', 'video'].includes(item.type));
  if (viewer.value && !items.some(item => sameViewerItem(item, viewer.value))) items.unshift(viewer.value);
  return items;
});
const companionItems = computed(() => relatedSections.value.flatMap(section => section.items || []).filter(item => !['audio', 'video'].includes(item.type)));
const currentMediaLesson = computed(() => playbackLesson(viewer.value, mediaLessons.value));
watch(() => [viewer.value?.type, viewer.value?.url, viewer.value?.html], () => {
  readerSettingsOpen.value = false;
  readerProgress.value = 0;
  nextTick(() => {
    if (readerMain.value) readerMain.value.scrollTop = 0;
    if (relatedMenu.value) relatedMenu.value.open = false;
    applySavedVerseHighlights();
    updateReaderProgress();
  });
}, { immediate: true });

function verseHighlightStorageKey() {
  const id = viewer.value?.url || viewer.value?.title || '';
  return id ? `agp_verse_hl_v1:${id}` : '';
}

function loadSavedVerseHighlights() {
  const key = verseHighlightStorageKey();
  if (!key || typeof localStorage === 'undefined') return [];
  try {
    const parsed = JSON.parse(localStorage.getItem(key) || '[]');
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function saveVerseHighlights(indices) {
  const key = verseHighlightStorageKey();
  if (!key || typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(key, JSON.stringify(indices));
  } catch {
    // Ignore storage errors
  }
}

function applySavedVerseHighlights() {
  if (!readerMain.value || !viewer.value?.scripture) return;
  const verses = readerMain.value.querySelectorAll('.bible-verse');
  const saved = new Set(loadSavedVerseHighlights());
  for (let i = 0; i < verses.length; i += 1) {
    verses[i].classList.toggle('is-verse-highlighted', saved.has(i));
  }
}

function handleMarkdownClick(event) {
  if (!viewer.value?.scripture || !readerMain.value) return;
  const target = event.target;
  const verseEl = target && typeof target.closest === 'function' ? target.closest('.bible-verse') : null;
  if (!verseEl) return;
  const verses = readerMain.value.querySelectorAll('.bible-verse');
  const nextIndices = [];
  for (let i = 0; i < verses.length; i += 1) {
    if (verses[i] === verseEl) {
      verses[i].classList.toggle('is-verse-highlighted');
    }
    if (verses[i].classList.contains('is-verse-highlighted')) {
      nextIndices.push(i);
    }
  }
  saveVerseHighlights(nextIndices);
}

function clampNumber(value, minimum, maximum, fallback) {
  const number = Number(value);
  if (!Number.isFinite(number)) return fallback;
  return Math.min(maximum, Math.max(minimum, number));
}

function loadReaderPreferences() {
  try {
    const value = JSON.parse(localStorage.getItem(readerPreferenceKey) || '{}');
    return {
      fontSize: clampNumber(value.fontSize, 16, 24, 19),
      lineHeight: clampNumber(value.lineHeight, 1.6, 2.2, 1.8),
    };
  } catch {
    return { fontSize: 19, lineHeight: 1.8 };
  }
}

function updateReaderProgress() {
  const element = readerMain.value;
  if (!element || !isMarkdownViewer.value) return;
  const scrollable = Math.max(0, element.scrollHeight - element.clientHeight);
  readerProgress.value = scrollable === 0
    ? 100
    : Math.min(100, Math.max(0, Math.round((element.scrollTop / scrollable) * 100)));
}

function openItem(item, time = 0, autoplay = false) {
  return openContentTarget({
    ...item,
    startTime: time,
    autoplay,
    title: item.title,
    url: item.url,
    type: item.type,
    pageRange: item.pageRange || extractPdfPageRange(item.title || ''),
    relatedSections: viewer.value?.relatedSections || [],
  }).catch((error) => {
    toast(`打开失败：${error.message}`);
  });
}

function openItemInNewWindow(item) {
  openViewerItemInNewWindow({
    title: item.title,
    url: item.url,
    type: item.type,
    pageRange: item.pageRange || extractPdfPageRange(item.title || ''),
  });
}

function openCurrentInNewWindow() {
  if (!viewer.value) return;
  const popup = window.open('about:blank', '_blank');
  if (popup) popup.opener = null;
  if (viewer.value.type === 'markdown' && viewer.value.html) {
    const scriptureStyle = viewer.value.scripture
      ? `body{font-size:${readerFontSize.value}px;line-height:${readerLineHeight.value};text-align:left;text-wrap:wrap}p{margin:0}sup{font-size:.75em;line-height:0;vertical-align:super;color:#b3423e;font-weight:600;margin-right:.25em}` : '';
    const documentHTML = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeStandaloneText(viewer.value.title)}</title><style>body{max-width:760px;margin:0 auto;padding:clamp(24px,6vw,64px) 20px 72px;color:#192029;background:#fff;font-family:"PingFang SC","Microsoft YaHei",sans-serif;font-size:20px;line-height:1.9;text-align:justify}h1,h2,h3,h4{line-height:1.45;text-align:left}p{margin:0 0 1.15em}blockquote{margin:1.2em 0;padding:8px 16px;border-left:4px solid #23416a;background:#e5e8ed}a{color:#23416a}@media(max-width:600px){body{font-size:19px;padding:28px 18px 64px}}${scriptureStyle}</style></head><body><h1>${escapeStandaloneText(viewer.value.title)}</h1>${viewer.value.html}</body></html>`;
    const objectURL = URL.createObjectURL(new Blob([documentHTML], { type: 'text/html;charset=utf-8' }));
    if (popup) popup.location.replace(objectURL);
    else window.open(objectURL, '_blank', 'noopener,noreferrer');
    window.setTimeout(() => URL.revokeObjectURL(objectURL), 60000);
    return;
  }
  openViewerItemInNewWindow({
    ...viewer.value,
    url: viewer.value.sourceURL || viewer.value.downloadURL || viewer.value.externalURL || viewer.value.url,
  }, popup);
}

function escapeStandaloneText(value) {
  return String(value || '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function openAdjacentItem(item) {
  if (!item) return;
  openItem(item);
}

</script>

<template>
  <Transition name="ios27-page-slide">
    <div v-if="viewer?.type === 'ovcm'" v-dialog-focus="closeViewer" class="study-viewer-overlay" aria-label="课程播放器">
      <OriginalCoursePlayer :catalogue-course="viewer.course" :course-id="viewer.course.id" :lesson-id="viewer.lesson.id" :lessons="viewer.course.lessons" :title="viewer.title" :start-time="viewer.startTime" :resume-playback="viewer.resumePlayback" :show-favorites="false" :sync-parent-route="false" @close="closeViewer" />
    </div>
  </Transition>
  <Transition name="ios27-page-slide">
    <div v-if="viewer && isMediaViewer" v-dialog-focus="closeViewer" class="study-viewer-overlay" aria-label="课程播放器">
      <UploadedCoursePlayer :lesson="currentMediaLesson" :lessons="mediaLessons" :companions="companionItems" :title="activeSection?.label || '课程学习'" :start-time="viewer.startTime || 0" :resume-playback="viewer.resumePlayback !== false" :autoplay="viewer.autoplay || false" @select="openItem($event.lesson, $event.time, $event.autoplay)" @open-resource="openItemInNewWindow" @close="closeViewer" />
    </div>
  </Transition>
  <AppOverlay
    :open="Boolean(viewer && !isMediaViewer && viewer.type !== 'ovcm')"
    variant="viewer"
    title-id="content-viewer-title"
    :panel-class="['viewer-modal', {
      'viewer-modal-pdf': viewer?.type === 'pdf',
      'viewer-modal-reading': isMarkdownViewer && !hasRelatedSidebar,
    }]"
    header-class="viewer-head"
    :body-class="[
      'viewer-body',
      {
        'viewer-body-split': hasRelatedSidebar,
        'viewer-body-video': isMediaViewer,
        'viewer-body-pdf': viewer?.type === 'pdf',
      },
    ]"
    @close="closeViewer"
  >
    <template #header>
        <button
          class="ghost viewer-new-page-button"
          type="button"
          title="在新页面打开"
          aria-label="在新页面打开"
          @click="openCurrentInNewWindow"
        >
          <ExternalLink :size="17" aria-hidden="true" />
          <span>新页面</span>
        </button>
        <div class="viewer-head-copy">
          <h2 id="content-viewer-title" :title="viewer?.title">{{ viewer?.title }}</h2>
        </div>
        <button
          class="ghost icon-button viewer-close-button"
          type="button"
          title="关闭阅读页"
          aria-label="关闭阅读页"
          @click="closeViewer"
        >
          <X :size="20" aria-hidden="true" />
        </button>
    </template>

        <details v-if="hasRelatedSidebar" ref="relatedMenu" class="viewer-related-mobile">
          <summary>学习目录 <span v-if="activeSection">{{ activeIndex + 1 }} / {{ activeSectionItems.length }} · 展开</span><span v-else>展开</span></summary>
          <div class="viewer-related-mobile__list">
            <template v-for="section in relatedSections" :key="section.key || section.label">
              <div class="viewer-related-mobile__title">{{ section.label }}</div>
              <button
                v-for="item in section.items"
                :key="item.id || item.url || item.title"
                class="viewer-related-mobile__item"
                :class="{ active: sameViewerItem(item, viewer) }"
                type="button"
                :disabled="sameViewerItem(item, viewer)"
                @click="openItem(item)"
              >
                <span>{{ item.title }}</span><small>{{ sameViewerItem(item, viewer) ? '当前阅读' : section.actionLabel }}</small>
              </button>
            </template>
          </div>
        </details>

          <aside v-if="hasRelatedSidebar" class="viewer-sidebar viewer-sidebar-desktop">
          <div
            v-for="section in relatedSections"
            :key="section.key || section.label"
            class="viewer-sidebar-section"
          >
            <div class="viewer-sidebar-title-row">
              <div class="viewer-sidebar-title">{{ section.label }}</div>
            </div>
            <div
              v-for="item in section.items"
              :key="item.id || item.url || item.title"
              class="viewer-sidebar-item"
              :class="{ active: sameViewerItem(item, viewer) }"
            >
              <div class="viewer-sidebar-copy">
                <b>{{ item.title }}</b>
                <small v-if="sameViewerItem(item, viewer)">当前打开</small>
              </div>
              <div class="viewer-sidebar-actions">
                <button
                  class="secondary"
                  type="button"
                  :disabled="sameViewerItem(item, viewer)"
                  @click="openItem(item)"
                >
                  {{ section.actionLabel }}
                </button>
                <button class="ghost" type="button" @click="openItemInNewWindow(item)">
                  新窗口
                </button>
              </div>
            </div>
          </div>
        </aside>

        <div
          v-if="viewer"
          ref="readerMain"
          class="viewer-main"
          :class="{
            'viewer-main-video': isMediaViewer,
            'viewer-main-pdf': viewer?.type === 'pdf',
          }"
          @scroll.passive="updateReaderProgress"
        >
          <div v-if="activeSection || viewer.type === 'markdown'" class="viewer-main-toolbar">
            <div v-if="activeSection" class="viewer-main-context">
              <span class="pill">{{ activeSection.label }}</span>
              <span class="muted">第 {{ activeIndex + 1 }} / {{ activeSectionItems.length }} 份</span>
            </div>
            <div
              v-if="activeSection && activeSectionItems.length > 1 && activeSectionItems.length <= 6"
              class="ios27-viewer-segmented"
              role="tablist"
              aria-label="切换关联学习材料"
            >
              <button
                v-for="item in activeSectionItems"
                :key="`${item.type}:${item.url || item.title}`"
                type="button"
                role="tab"
                class="ios27-viewer-segmented__btn"
                :class="{ 'is-active': sameViewerItem(item, viewer) }"
                :aria-selected="sameViewerItem(item, viewer)"
                @click="!sameViewerItem(item, viewer) && openItem(item)"
              >
                {{ item.title || item.label || '材料' }}
              </button>
            </div>
            <span v-if="viewer.type === 'markdown' && viewer.scripture" class="ios27-scripture-hint">
              轻点经文可划线标记
            </span>
            <button
              v-if="viewer.type === 'markdown'"
              class="quiet reader-settings-toggle"
              type="button"
              :aria-expanded="readerSettingsOpen"
              @click="readerSettingsOpen = !readerSettingsOpen"
            >
              {{ readerSettingsOpen ? '收起设置' : 'Aa 排版' }}
            </button>
            <span v-if="viewer.type === 'markdown'" class="reader-progress-label">
              已阅读 {{ readerProgress }}%
            </span>
            <div v-if="viewer.type === 'markdown'" class="reader-controls" :class="{ expanded: readerSettingsOpen }" aria-label="阅读显示设置">
              <div class="ios27-reader-presets" role="group" aria-label="快捷字号">
                <button
                  v-for="preset in [{ label: '紧凑', size: 17 }, { label: '标准', size: 19 }, { label: '舒适', size: 22 }]"
                  :key="preset.size"
                  type="button"
                  class="ios27-reader-preset-btn"
                  :class="{ 'is-active': readerFontSize === preset.size }"
                  @click="readerFontSize = preset.size"
                >
                  {{ preset.label }}
                </button>
              </div>
              <label>
                <span>字号 {{ readerFontSize }}</span>
                <input v-model.number="readerFontSize" type="range" min="16" max="32" step="1" />
              </label>
              <label>
                <span>行距 {{ readerLineHeight.toFixed(1) }}</span>
                <input v-model.number="readerLineHeight" type="range" min="1.6" max="2.2" step="0.1" />
              </label>
            </div>
            <div v-if="activeSection" class="viewer-main-pager">
              <button class="ghost" type="button" :disabled="!previousItem" @click="openAdjacentItem(previousItem)">上一篇</button>
              <button class="ghost" type="button" :disabled="!nextItem" @click="openAdjacentItem(nextItem)">下一篇</button>
            </div>
          </div>
          <div
            v-if="viewer.type === 'markdown'"
            class="viewer-markdown"
            :class="{ 'viewer-scripture': viewer.scripture }"
            :style="readerStyle"
            @click="handleMarkdownClick"
            v-html="viewer.html"
          ></div>
          <div v-else-if="viewer.type === 'image'" class="viewer-image-wrap">
            <img class="viewer-image" :src="viewer.url" :alt="viewer.title" />
          </div>
          <PdfViewer
            v-else-if="viewer.type === 'pdf'"
            :src="viewer.url"
            :data="viewer.pdfData"
            :title="viewer.title"
            :single-page="viewer.dailyPage || 0"
          />
          <iframe
            v-else
            class="viewer-frame"
            :src="viewer.url"
            :title="viewer.title"
          ></iframe>
        </div>
    <template v-if="isMarkdownViewer" #footer>
      <div class="reader-footer-progress" role="progressbar" aria-label="阅读进度" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="readerProgress">
        <span :style="{ width: `${readerProgress}%` }"></span>
      </div>
      <button class="primary reader-finish-button" type="button" @click="closeViewer">关闭阅读</button>
    </template>
  </AppOverlay>
</template>

<style scoped>
:global(.viewer-modal .viewer-head) { display: grid; grid-template-columns: auto minmax(0, 1fr) 44px; align-items: center; gap: 10px; }
.viewer-new-page-button { grid-column: 1; grid-row: 1; min-height: 40px; padding-inline: 10px; color: var(--cd-primary); font-size: 13px; }
.viewer-head-copy { grid-column: 2; grid-row: 1; min-width: 0; text-align: center; }
:global(.viewer-modal .viewer-close-button) { grid-column: 3; grid-row: 1; justify-self: end; }
:global(.viewer-modal) {
  display: flex;
  width: min(1180px, calc(100vw - 32px));
  height: min(920px, 90dvh);
  max-height: 90dvh;
}
:global(.viewer-modal.viewer-modal-reading) {
  width: min(680px, calc(100vw - 32px));
  height: min(850px, 85dvh);
}
:global(.viewer-modal.viewer-modal-reading .viewer-head) { position: relative; padding-top: 26px; }
:global(.viewer-modal.viewer-modal-reading .viewer-head::before) {
  content: '';
  position: absolute;
  top: 10px;
  left: 50%;
  width: 40px;
  height: 5px;
  border-radius: 999px;
  background: var(--cd-border);
  transform: translateX(-50%);
}
:global(.viewer-modal .viewer-body) {
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
  padding: 14px;
}
:global(.viewer-modal-reading .viewer-body) {
  display: grid;
  grid-template-rows: minmax(0, 1fr);
}
:global(.viewer-modal .viewer-body.viewer-body-split) {
  grid-template-columns: minmax(230px, 280px) minmax(0, 1fr);
  align-items: stretch;
}
:global(.viewer-modal .viewer-body.viewer-body-pdf) {
  display: grid;
  grid-template-rows: minmax(0, 1fr);
}
.viewer-main { min-height: 0; overflow: auto; overscroll-behavior: contain; scrollbar-gutter: stable; }
.viewer-main-pdf { display: flex; flex-direction: column; width: 100%; overflow: hidden; }
.viewer-main-pdf > .viewer-main-toolbar { flex: 0 0 auto; }
.viewer-main-pdf > :deep(.pdf-viewer) { flex: 1 1 auto; width: 100%; min-width: 0; min-height: 0; }
.viewer-sidebar { align-self: start; height: fit-content; max-height: 100%; min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
.viewer-related-mobile { display: none; }
.reader-settings-toggle { display: inline-flex; min-height: 44px; }
.reader-controls { display: none; }
.reader-controls.expanded { display: grid; width: 100%; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
.viewer-main-toolbar { position: sticky; top: 0; z-index: 4; display: flex; flex-wrap: wrap; justify-content: flex-start; gap: 12px; padding: 12px 16px; border-bottom: 1px solid var(--cd-border); background: color-mix(in srgb, var(--cd-surface) 94%, transparent); -webkit-backdrop-filter: blur(12px); backdrop-filter: blur(12px); }
.viewer-main-context { min-width: 0; }
.viewer-main-pager { margin-left: auto; }
.viewer-main-pager button { min-height: 44px; }
.viewer-open-link { display: inline-flex; align-items: center; gap: 6px; }
.viewer-markdown { max-width: 760px; margin-inline: auto; width: 100%; }
.viewer-markdown.viewer-scripture { font-family: var(--cd-font-sans); text-align: left; text-wrap: wrap; }
.viewer-scripture :deep(.bible-verse) { margin: 0; }
.viewer-scripture :deep(.bible-verse-number) { font-size: .75em; line-height: 0; vertical-align: super; color: var(--cd-danger); font-weight: 600; margin-right: .25em; }
.reader-progress-label { display: inline-flex; min-height: 44px; align-items: center; margin-left: auto; color: var(--cd-muted); font-size: 12px; font-variant-numeric: tabular-nums; }
:global(.viewer-modal .app-overlay__footer) { align-items: center; }
.reader-footer-progress { flex: 1 1 auto; height: 4px; overflow: hidden; border-radius: 999px; background: var(--cd-primary-soft); }
.reader-footer-progress span { display: block; height: 100%; border-radius: inherit; background: var(--cd-primary); transition: width 120ms ease; }
.reader-finish-button { flex: 0 0 auto; min-width: 140px; }

@media (max-width: 900px) {
  :global(.viewer-modal .viewer-body.viewer-body-split) { display: flex; flex-direction: column; }
  .viewer-sidebar-desktop { display: none; }
  .viewer-related-mobile { display: block; flex: 0 0 auto; border: 1px solid var(--cd-border); border-radius: 10px; background: var(--cd-surface); }
  .viewer-related-mobile summary { display: flex; min-height: 44px; align-items: center; justify-content: space-between; gap: 10px; padding: 10px 12px; color: var(--cd-primary); font-size: 13px; font-weight: 700; cursor: pointer; }
  .viewer-related-mobile[open] summary { border-bottom: 1px solid var(--cd-border); }
  .viewer-related-mobile__list { display: grid; max-height: 210px; gap: 6px; overflow-y: auto; padding: 0 8px 8px; }
  .viewer-related-mobile__title { padding: 6px 4px 2px; color: var(--cd-muted); font-size: 11px; font-weight: 700; }
  .viewer-related-mobile__item { display: grid; min-height: 44px; justify-items: start; padding: 8px 10px; border-color: transparent; background: var(--cd-surface-subtle); text-align: left; }
  .viewer-related-mobile__item span { overflow-wrap: anywhere; }
  .viewer-related-mobile__item small { color: var(--cd-muted); }
  .viewer-related-mobile__item.active { background: var(--cd-primary-soft); color: var(--cd-primary); }
  .viewer-main { flex: 1 1 auto; }
}

@media (max-width: 767px) {
  :global(.viewer-modal) { width: 100%; height: 100dvh; max-height: 100dvh; border: 0; border-radius: 0; }
  :global(.viewer-modal.viewer-modal-reading) { width: 100%; height: 100dvh; max-height: 100dvh; border: 0; border-radius: 0; }
  :global(.viewer-modal .viewer-head) { display: grid; flex: 0 0 auto; grid-template-columns: 44px minmax(0, 1fr) 44px; gap: 8px; padding-inline: 10px; }
  .viewer-new-page-button { width: 44px; min-width: 44px; padding: 0; }
  .viewer-new-page-button span { display: none; }
  .viewer-head-copy { grid-column: 2; grid-row: 1; align-self: center; }
  :global(.viewer-modal .viewer-close-button) { grid-column: 3; grid-row: 1; }
  :global(.viewer-modal .viewer-head h2) { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.viewer-modal .viewer-body),
  :global(.viewer-modal .viewer-body.viewer-body-split) { min-height: 0; padding: 8px; overflow: hidden; }
  .viewer-main-toolbar { padding: 10px 12px; gap: 8px; }
  .viewer-main-context { flex: 1 1 100%; }
  .reader-settings-toggle { display: inline-flex; width: auto; min-height: 44px; }
  .reader-controls { display: none; }
  .reader-controls.expanded { display: grid; order: 3; grid-template-columns: 1fr; gap: 12px; }
  .viewer-main-pager { display: flex; gap: 4px; }
  .viewer-markdown { min-height: auto; padding: 24px 18px calc(48px + env(safe-area-inset-bottom)); }
  .reader-progress-label { min-height: 44px; margin-left: 0; }
  :global(.viewer-modal-reading .app-overlay__footer) { padding: 12px 16px max(12px, env(safe-area-inset-bottom)); }
  .reader-finish-button { min-width: 112px; }
}
</style>
