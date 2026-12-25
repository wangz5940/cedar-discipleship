import { ref } from 'vue';

export const TRANSPARENCY_STORAGE_KEY = 'agp_ios27_transparency_v1';
export const APPEARANCE_STORAGE_KEY = 'agp_ios27_appearance_v1';

export const TRANSPARENCY_PRESETS = [
  { id: 'fully-tinted', label: '全着色', value: 0, className: 'ios27-glass-fully-tinted' },
  { id: 'tinted', label: '浅着色', value: 0.25, className: 'ios27-glass-tinted' },
  { id: 'default', label: '标准', value: 0.5, className: 'ios27-glass-default' },
  { id: 'clear', label: '通透', value: 0.75, className: 'ios27-glass-clear' },
  { id: 'ultra-clear', label: '极清', value: 1, className: 'ios27-glass-ultra-clear' },
];

export const APPEARANCE_MODES = [
  { id: 'light', label: '浅色' },
  { id: 'dark', label: '深色' },
  { id: 'system', label: '跟随系统' },
];

export const glassTransparency = ref(0.5);
export const appearanceMode = ref('light');

let mediaCleanup = null;

export function normalizeGlassTransparency(value) {
  const num = Number(value);
  if (!Number.isFinite(num)) return 0.5;
  return Math.max(0, Math.min(1, Math.round(num * 100) / 100));
}

export function computeGlassScales(transparency = glassTransparency.value) {
  const t = normalizeGlassTransparency(transparency);
  const opacityScale = Number((1.35 - 0.7 * t).toFixed(3));
  const blurScale = Number((0.5 + 0.8 * t).toFixed(3));
  let bestPreset = TRANSPARENCY_PRESETS[2];
  let bestDist = Infinity;
  for (let i = 0; i < TRANSPARENCY_PRESETS.length; i += 1) {
    const preset = TRANSPARENCY_PRESETS[i];
    const dist = Math.abs(t - preset.value);
    if (dist < bestDist) {
      bestDist = dist;
      bestPreset = preset;
    }
  }
  return {
    transparency: t,
    opacityScale,
    blurScale,
    presetClass: bestPreset.className,
  };
}

export function normalizeAppearanceMode(value) {
  if (value === 'dark' || value === 'system' || value === 'light') {
    return value;
  }
  return 'light';
}

export function resolveEffectiveTheme(mode = appearanceMode.value) {
  const normalized = normalizeAppearanceMode(mode);
  if (normalized === 'system') {
    if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
      return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    }
    return 'light';
  }
  return normalized;
}

export function applyIos27DomState() {
  if (typeof document === 'undefined' || !document.documentElement) return;
  const root = document.documentElement;
  const effectiveTheme = resolveEffectiveTheme(appearanceMode.value);
  const scales = computeGlassScales(glassTransparency.value);

  root.setAttribute('data-theme', effectiveTheme);
  root.style?.setProperty('--ios27-glass-transparency', String(scales.transparency));
  root.style?.setProperty('--ios27-glass-opacity-scale', String(scales.opacityScale));
  root.style?.setProperty('--ios27-glass-blur-scale', String(scales.blurScale));

  if (root.classList && typeof root.classList.remove === 'function' && typeof root.classList.add === 'function') {
    for (let i = 0; i < TRANSPARENCY_PRESETS.length; i += 1) {
      root.classList.remove(TRANSPARENCY_PRESETS[i].className);
    }
    root.classList.add(scales.presetClass);
  }

  if (typeof document.querySelector === 'function') {
    const themeMeta = document.querySelector('meta[name="theme-color"]');
    if (themeMeta) {
      themeMeta.setAttribute('content', effectiveTheme === 'dark' ? '#10151c' : '#F2F4F8');
    }
  }
}

export function setGlassTransparency(value) {
  const next = normalizeGlassTransparency(value);
  glassTransparency.value = next;
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(TRANSPARENCY_STORAGE_KEY, String(next));
    }
  } catch {
    // Ignore storage quota or private browsing errors
  }
  applyIos27DomState();
  return next;
}

export function setAppearanceMode(mode) {
  const next = normalizeAppearanceMode(mode);
  appearanceMode.value = next;
  try {
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(APPEARANCE_STORAGE_KEY, next);
    }
  } catch {
    // Ignore storage quota or private browsing errors
  }
  applyIos27DomState();
  return next;
}

export function installIos27Theme() {
  try {
    if (typeof localStorage !== 'undefined') {
      const savedTransparency = localStorage.getItem(TRANSPARENCY_STORAGE_KEY);
      if (savedTransparency !== null) {
        glassTransparency.value = normalizeGlassTransparency(savedTransparency);
      }
      const savedMode = localStorage.getItem(APPEARANCE_STORAGE_KEY);
      if (savedMode !== null) {
        appearanceMode.value = normalizeAppearanceMode(savedMode);
      }
    }
  } catch {
    // Keep defaults if localStorage is unavailable
  }

  applyIos27DomState();

  if (mediaCleanup) {
    mediaCleanup();
    mediaCleanup = null;
  }

  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    const mql = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = () => {
      if (appearanceMode.value === 'system') applyIos27DomState();
    };
    if (typeof mql.addEventListener === 'function') {
      mql.addEventListener('change', onChange);
      mediaCleanup = () => mql.removeEventListener('change', onChange);
    } else if (typeof mql.addListener === 'function') {
      mql.addListener(onChange);
      mediaCleanup = () => mql.removeListener(onChange);
    }
  }

  return () => {
    if (mediaCleanup) {
      mediaCleanup();
      mediaCleanup = null;
    }
  };
}
