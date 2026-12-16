import { readFileSync } from 'node:fs';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import {
  currentTaskOptions,
  login,
  logout,
  openTaskContent,
  setSelectedDate,
  toggleCheckin,
} from './legacy-app';
import { clearBibleReadingPlanCache } from './runtime/biblePlan';
import { useContentViewerStore } from './stores/contentViewer';
import * as verseSource from './runtime/verseSource';

let checkinMode;
let records;
let nextRecordID;
let devotionConfig;
let scriptureConfig;
let failPlanPreloadCount;

function readBundledPlan(planID) {
  return JSON.parse(readFileSync(new URL(`../public/bible/plans/${planID}.json`, import.meta.url), 'utf8'));
}

beforeEach(async () => {
  setActivePinia(createPinia());
  clearBibleReadingPlanCache();
  checkinMode = 'combined';
  records = [];
  nextRecordID = 100;
  devotionConfig = { enabled: true, path: 'https://example.com/devotion', type: 'iframe' };
  scriptureConfig = { enabled: false };
  failPlanPreloadCount = 0;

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
  vi.spyOn(verseSource, 'loadBibleBook').mockImplementation(async (id) => JSON.parse(
    readFileSync(new URL(`../public/bible/cuv/${id}.json`, import.meta.url), 'utf8'),
  ));

  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => {
    const path = String(url);
    const planMatch = path.match(/^\/bible\/plans\/(cuv-(?:30|60|90|180|365)-balanced)\.json$/);
    if (planMatch) {
      if (failPlanPreloadCount > 0) {
        failPlanPreloadCount -= 1;
        return new Response('temporary error', { status: 503 });
      }
      return Response.json(readBundledPlan(planMatch[1]));
    }
    if (path === '/api/auth/login') {
      return Response.json({ token: 'test', user: { id: 1, current_group_id: 1, roles: [] } });
    }
    if (path === '/api/auth/me') {
      return Response.json({ user: { id: 1, current_group_id: 1, roles: [] } });
    }
    if (path.startsWith('/api/app/bootstrap')) {
      return Response.json({
        current_week: null,
        current_tasks: [],
        learning_config: {
          task_sections: {
            daily: {
              checkin_mode: checkinMode,
              devotion: devotionConfig,
              scripture: scriptureConfig,
              verse: { enabled: false, plans: [] },
            },
          },
        },
      });
    }
    if (path === '/api/checkins' && options.method === 'POST') {
      const payload = JSON.parse(options.body);
      const id = ++nextRecordID;
      records.push({ ...payload, id, user_id: 1 });
      return Response.json({ id });
    }
    const deleteMatch = path.match(/^\/api\/checkins\/(\d+)$/);
    if (deleteMatch && options.method === 'DELETE') {
      const id = Number(deleteMatch[1]);
      records = records.filter((item) => item.id !== id);
      return Response.json({ ok: true });
    }
    if (path.startsWith('/api/checkins?')) {
      return Response.json({ items: records });
    }
    return Response.json({});
  }));
});

afterEach(async () => {
  await logout({ remote: false });
  clearBibleReadingPlanCache();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('combined mode merges merged scripture into daily_devotion and creates extra independent daily_scripture tasks', async () => {
  checkinMode = 'combined';
  scriptureConfig = {
    enabled: true,
    items: [
      {
        id: 'sc_merged',
        checkin_mode: 'merged',
        schedule_mode: 'chapters',
        book: '约翰福音',
        book_id: '43',
        max_chapters: 21,
        start_date: '2026-09-22',
        start_chapter: 1,
        chapters_per_day: 2,
      },
      {
        id: 'sc_ind_1',
        checkin_mode: 'independent',
        schedule_mode: 'plan',
        plan_days: 365,
        plan_id: 'cuv-365-balanced',
        start_date: '2026-09-22',
      },
      {
        id: 'sc_ind_2',
        checkin_mode: 'independent',
        schedule_mode: 'plan',
        plan_days: 30,
        plan_id: 'cuv-30-balanced',
        start_date: '2026-09-22',
      },
    ],
  };

  await login('test', 'test');
  await setSelectedDate('2026-09-22');

  let tasks = currentTaskOptions();
  expect(tasks.map((task) => [task.type, task.part, task.icon])).toEqual([
    ['daily_devotion', '', '灵修'],
    ['daily_scripture', 'sc_ind_1', '读1'],
    ['daily_scripture', 'sc_ind_2', '读2'],
  ]);
  expect(tasks[0].contentLinks).toHaveLength(2);
  expect(tasks[0].contentLinks[1].label).toBe('约翰福音 一至二章');

  const plan365Day1 = readBundledPlan('cuv-365-balanced').days[0].chapters;
  expect(tasks[1].contentLinks[0].localBible.chapters).toHaveLength(plan365Day1.length);

  // Check in independent item 1 only: devotion and item 2 remain pending.
  await toggleCheckin(tasks[1]);
  const postCall = fetch.mock.calls.find(([url, opts]) => url === '/api/checkins' && opts.method === 'POST');
  expect(JSON.parse(postCall[1].body)).toMatchObject({
    task_type: 'daily_scripture',
    part: 'sc_ind_1',
    logical_date: '2026-09-22',
  });

  tasks = currentTaskOptions();
  expect(tasks[0].completed).toBe(false);
  expect(tasks[1].completed).toBe(true);
  expect(tasks[2].completed).toBe(false);

  // Open local bible reader for 365-day plan item without changing completion.
  await openTaskContent(tasks[1]);
  const viewer = useContentViewerStore().viewer;
  expect(viewer.scripture).toBe(true);
  expect(viewer.html).toContain('创世记');

  // Cancel item 1 check-in cleanly.
  await toggleCheckin(currentTaskOptions()[1]);
  expect(currentTaskOptions()[1].completed).toBe(false);
});

it('separate mode groups merged scripture into part="" and isolates independent items by part', async () => {
  checkinMode = 'separate';
  scriptureConfig = {
    enabled: true,
    items: [
      {
        id: 'sc_m1',
        checkin_mode: 'merged',
        schedule_mode: 'chapters',
        book: '创世记',
        book_id: '1',
        max_chapters: 50,
        start_date: '2026-09-22',
        start_chapter: 1,
        chapters_per_day: 1,
      },
      {
        id: 'sc_m2',
        checkin_mode: 'merged',
        schedule_mode: 'plan',
        plan_days: 180,
        plan_id: 'cuv-180-balanced',
        start_date: '2026-09-22',
      },
      {
        id: 'sc_i1',
        checkin_mode: 'independent',
        schedule_mode: 'plan',
        plan_days: 90,
        plan_id: 'cuv-90-balanced',
        start_date: '2026-09-22',
      },
    ],
  };

  await login('test', 'test');
  await setSelectedDate('2026-09-22');

  let tasks = currentTaskOptions();
  expect(tasks.map((task) => [task.type, task.part, task.icon])).toEqual([
    ['daily_devotion', '', '灵修'],
    ['daily_scripture', '', '读1'],
    ['daily_scripture', 'sc_i1', '读2'],
  ]);
  expect(tasks[1].contentLinks).toHaveLength(2);
  expect(tasks[1].contentLinks[0].label).toBe('创世记 一章');

  // Check in grouped merged scripture (part=""), independent item remains unchecked.
  await toggleCheckin(tasks[1]);
  tasks = currentTaskOptions();
  expect(tasks[1].completed).toBe(true);
  expect(tasks[2].completed).toBe(false);

  // Check in independent scripture (part="sc_i1"), both become checked independently.
  await toggleCheckin(tasks[2]);
  tasks = currentTaskOptions();
  expect(tasks[1].completed).toBe(true);
  expect(tasks[2].completed).toBe(true);
});

it('loads plan chapters on demand when preload fails and works without Array.prototype.at', async () => {
  const originalAt = Object.getOwnPropertyDescriptor(Array.prototype, 'at');
  try {
    Object.defineProperty(Array.prototype, 'at', { value: undefined, configurable: true });
    checkinMode = 'combined';
    failPlanPreloadCount = 2;
    devotionConfig = { enabled: false };
    scriptureConfig = {
      enabled: true,
      items: [
        {
          id: 'sc_60',
          checkin_mode: 'independent',
          schedule_mode: 'plan',
          plan_days: 60,
          plan_id: 'cuv-60-balanced',
          start_date: '2026-09-22',
        },
      ],
    };

    await login('test', 'test');
    await setSelectedDate('2026-09-22');

    const tasks = currentTaskOptions();
    expect(tasks).toHaveLength(1);
    expect(tasks[0]).toMatchObject({
      type: 'daily_scripture',
      part: 'sc_60',
      icon: '读经',
      title: '60天读经计划',
    });
    expect(tasks[0].contentLinks[0].localBible.planId).toBe('cuv-60-balanced');

    await openTaskContent(tasks[0]);
    const viewer = useContentViewerStore().viewer;
    expect(viewer.scripture).toBe(true);
    expect(viewer.title).toContain('至');
    expect(viewer.html).toContain('<h2>');

    await toggleCheckin(tasks[0]);
    expect(currentTaskOptions()[0].completed).toBe(true);
  } finally {
    Object.defineProperty(Array.prototype, 'at', originalAt);
  }
});
