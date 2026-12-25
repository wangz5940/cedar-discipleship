import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  APPEARANCE_STORAGE_KEY,
  TRANSPARENCY_STORAGE_KEY,
  appearanceMode,
  computeGlassScales,
  glassTransparency,
  installIos27Theme,
  normalizeAppearanceMode,
  normalizeGlassTransparency,
  setAppearanceMode,
  setGlassTransparency,
} from './ios27Theme';

describe('ios27Theme runtime', () => {
  let storage;
  let attrs;
  let props;
  let classes;
  let metaContent;

  beforeEach(() => {
    storage = new Map();
    attrs = {};
    props = {};
    classes = new Set();
    metaContent = '';
    vi.stubGlobal('localStorage', {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    });
    vi.stubGlobal('document', {
      documentElement: {
        setAttribute: (k, v) => { attrs[k] = v; },
        style: { setProperty: (k, v) => { props[k] = v; } },
        classList: {
          add: (cls) => classes.add(cls),
          remove: (cls) => classes.delete(cls),
        },
      },
      querySelector: () => ({
        setAttribute: (_k, v) => { metaContent = v; },
      }),
    });
    vi.stubGlobal('window', {
      matchMedia: () => ({
        matches: false,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      }),
    });
    setGlassTransparency(0.5);
    setAppearanceMode('light');
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('normalizes and computes scale variables and preset classes within [0, 1]', () => {
    expect(normalizeGlassTransparency(-0.4)).toBe(0);
    expect(normalizeGlassTransparency(1.8)).toBe(1);
    expect(normalizeGlassTransparency('invalid')).toBe(0.5);

    expect(computeGlassScales(0)).toEqual({
      transparency: 0,
      opacityScale: 1.35,
      blurScale: 0.5,
      presetClass: 'ios27-glass-fully-tinted',
    });

    expect(setGlassTransparency(0.75)).toBe(0.75);
    expect(glassTransparency.value).toBe(0.75);
    expect(props['--ios27-glass-transparency']).toBe('0.75');
    expect(props['--ios27-glass-opacity-scale']).toBe('0.825');
    expect(props['--ios27-glass-blur-scale']).toBe('1.1');
    expect(classes.has('ios27-glass-clear')).toBe(true);
    expect(classes.has('ios27-glass-default')).toBe(false);
    expect(storage.get(TRANSPARENCY_STORAGE_KEY)).toBe('0.75');
  });

  it('normalizes appearance modes and updates DOM attributes and theme-color', () => {
    expect(normalizeAppearanceMode('unknown')).toBe('light');
    expect(metaContent).toBe('#F2F4F8');
    expect(setAppearanceMode('dark')).toBe('dark');
    expect(appearanceMode.value).toBe('dark');
    expect(attrs['data-theme']).toBe('dark');
    expect(metaContent).toBe('#10151c');
    expect(storage.get(APPEARANCE_STORAGE_KEY)).toBe('dark');
  });

  it('restores saved preferences on installIos27Theme', () => {
    storage.set(TRANSPARENCY_STORAGE_KEY, '0.25');
    storage.set(APPEARANCE_STORAGE_KEY, 'dark');
    const cleanup = installIos27Theme();
    expect(glassTransparency.value).toBe(0.25);
    expect(appearanceMode.value).toBe('dark');
    expect(attrs['data-theme']).toBe('dark');
    expect(props['--ios27-glass-transparency']).toBe('0.25');
    expect(classes.has('ios27-glass-tinted')).toBe(true);
    cleanup();
  });
});
