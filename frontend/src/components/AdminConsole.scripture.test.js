import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, expect, it, vi } from 'vitest';
import AdminConsole from './AdminConsole.vue';
import { login, logout, saveLearningConfig } from '../legacy-app';
import { useAppStateStore } from '../stores/appState';

afterEach(async () => {
  await logout({ remote: false });
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('supports multiple daily scripture settings, merge/independent modes, and 30/60/90/180/365 reading plans', async () => {
  const pinia = createPinia();
  setActivePinia(pinia);

  let savedPayload = null;
  const initialSettings = {
    task_sections: {
      daily: {
        checkin_mode: 'combined',
        scripture: {
          enabled: false,
          book: '马太福音',
          book_id: '40',
          max_chapters: 28,
          start_date: '2026-09-01',
          start_chapter: 1,
          chapters_per_day: 2,
          schedule_history: [{ start_date: '2026-08-01', book: '创世记', book_id: '1' }],
        },
      },
    },
  };

  vi.stubGlobal('document', { cookie: '' });
  vi.stubGlobal('window', {
    location: { origin: 'http://localhost' },
    dispatchEvent: vi.fn(),
    addEventListener: vi.fn(),
  });
  vi.stubGlobal('localStorage', {
    getItem: () => null,
    setItem: vi.fn(),
    removeItem: vi.fn(),
  });
  vi.spyOn(globalThis, 'setTimeout').mockReturnValue(0);
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    const path = String(url);
    if (path === '/api/auth/login') {
      return Response.json({ token: 'test', user: { id: 1, current_group_id: 6, roles: ['group_admin'] } });
    }
    if (path === '/api/auth/me') {
      return Response.json({ user: { id: 1, current_group_id: 6, roles: ['group_admin'] } });
    }
    if (path.startsWith('/api/app/bootstrap')) {
      return Response.json({
        current_week: null,
        current_tasks: [],
        learning_config: savedPayload || initialSettings,
      });
    }
    if (path === '/api/admin/learning-config' && options.method === 'PUT') {
      savedPayload = JSON.parse(options.body);
      return Response.json({ settings: savedPayload });
    }
    return Response.json({});
  }));

  await login('admin', 'pass');
  const store = useAppStateStore(pinia);

  let exposed;
  const component = {
    ...AdminConsole,
    setup(props, context) {
      const state = AdminConsole.setup(props, context);
      exposed = state;
      return state;
    },
  };

  const initialHTML = await renderToString(createSSRApp(component).use(pinia));
  expect(initialHTML).toContain('每日读经配置');
  expect(initialHTML).toContain('读经设置 1');
  expect(initialHTML).toContain('新增读经设置');
  expect(initialHTML).toContain('合并到「每日灵修」任务中与灵修一起打卡');

  // Add a second scripture setting: preserves master enabled=false, migrates legacy item with enabled=true and schedule_history.
  exposed.addScriptureItem();
  let saved = store.learningConfig.task_sections.daily.scripture;
  expect(saved.enabled).toBe(false);
  expect(saved.items).toHaveLength(2);
  expect(saved.items[0].id).toMatch(/^sc_/);
  expect(saved.items[0].enabled).toBe(true);
  expect(saved.items[0].checkin_mode).toBe('merged');
  expect(saved.items[0].schedule_mode).toBe('chapters');
  expect(saved.items[0].schedule_history).toEqual([{ start_date: '2026-08-01', book: '创世记', book_id: '1' }]);
  expect(saved.items[1]).toMatchObject({
    enabled: true,
    checkin_mode: 'independent',
    schedule_mode: 'plan',
    plan_days: 365,
    plan_id: 'cuv-365-balanced',
  });
  expect(saved.items[1].id).not.toBe(saved.items[0].id);

  // Switch item 2 plan days through all supported plans and switch item 1 to plan mode and back.
  for (const days of [30, 60, 90, 180, 365]) {
    exposed.updateScriptureItemPlanDays(1, days);
    expect(store.learningConfig.task_sections.daily.scripture.items[1]).toMatchObject({
      schedule_mode: 'plan',
      plan_days: days,
      plan_id: `cuv-${days}-balanced`,
    });
  }

  exposed.setScriptureItemScheduleMode(0, 'plan');
  expect(store.learningConfig.task_sections.daily.scripture.items[0]).toMatchObject({
    schedule_mode: 'plan',
    plan_days: 365,
    plan_id: 'cuv-365-balanced',
    start_date: '2026-09-01',
  });

  exposed.setScriptureItemScheduleMode(0, 'chapters');
  exposed.updateScriptureItemBook(0, '43');
  expect(store.learningConfig.task_sections.daily.scripture.items[0]).toMatchObject({
    schedule_mode: 'chapters',
    book: '约翰福音',
    book_id: '43',
    max_chapters: 21,
  });

  // Save via PUT /api/admin/learning-config and verify persisted payload shape.
  expect(await saveLearningConfig()).toBe(true);
  expect(savedPayload.task_sections.daily.scripture.items).toHaveLength(2);

  // Switch daily check-in mode to separate and verify hint text changes.
  store.learningConfig.task_sections.daily.checkin_mode = 'separate';
  expect(exposed.scriptureCheckinModeHint('merged')).toContain('统一的「每日读经」');
  expect(exposed.scriptureCheckinModeHint('independent')).toContain('独立生成一条「每日读经」');

  // Remove item 2 and confirm the last remaining item cannot be removed.
  exposed.removeScriptureItem(1);
  expect(store.learningConfig.task_sections.daily.scripture.items).toHaveLength(1);
  exposed.removeScriptureItem(0);
  expect(store.learningConfig.task_sections.daily.scripture.items).toHaveLength(1);
});
