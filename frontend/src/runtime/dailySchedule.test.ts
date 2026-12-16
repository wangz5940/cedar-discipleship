import { describe, expect, it } from 'vitest';

import {
  dailyDevotionPlanForDate,
  dailyDevotionPlanMode,
  dailyDevotionPlans,
  isDailyScriptureItemActiveOnDate,
  nextDailyDevotionPlan,
  normalizeDailyScriptureItems,
  numberedSectionForDate,
  pdfPageForDate,
  removeDailyDevotionPlan,
  resolveEffectiveSchedule,
  scriptureChaptersForDate,
  scripturePlanIdsForSettings,
  upsertDailyDevotionPlan,
} from './dailySchedule';

describe('resolveEffectiveSchedule', () => {
  const devotion = {
    numbered_start_date: '2026-09-07',
    numbered_start: 148,
    path: '/api/assets/1/download',
    schedule_history: [
      {
        numbered_start_date: '2026-05-27',
        numbered_start: 43,
        path: '/api/assets/1/download',
      },
    ],
  };

  it('uses the archived version before the new effective date', () => {
    expect(resolveEffectiveSchedule(
      devotion,
      '2026-09-06',
      ['numbered_start_date', 'start_date'],
    ).numbered_start).toBe(43);
  });

  it('uses the current version on and after its effective date', () => {
    expect(resolveEffectiveSchedule(
      devotion,
      '2026-09-07',
      ['numbered_start_date', 'start_date'],
    ).numbered_start).toBe(148);
  });

  it('keeps the old sequence through the day before the new version', () => {
    expect(numberedSectionForDate(devotion, '2026-09-06')).toBe(145);
    expect(numberedSectionForDate(devotion, '2026-09-07')).toBe(148);
  });

  it('advances PDF devotion one page per day from its configured start page', () => {
    const pdf = { numbered_start_date: '2026-09-07', start_page: 12 };
    expect(pdfPageForDate(pdf, '2026-09-07')).toBe(12);
    expect(pdfPageForDate(pdf, '2026-09-09')).toBe(14);
    expect(pdfPageForDate(pdf, '2026-09-06')).toBeNull();
    expect(pdfPageForDate({}, '2026-09-07')).toBeNull();
  });

  it('supports scripture schedule history', () => {
    const scripture = {
      start_date: '2026-09-07',
      book: '约翰福音',
      book_id: '43',
      start_chapter: 1,
      schedule_history: [
        {
          start_date: '2026-05-27',
          book: '路加福音',
          book_id: '42',
          start_chapter: 1,
        },
      ],
    };

    expect(resolveEffectiveSchedule(scripture, '2026-09-06', ['start_date']).book).toBe('路加福音');
    expect(resolveEffectiveSchedule(scripture, '2026-09-07', ['start_date']).book).toBe('约翰福音');
  });

  it('returns multiple chapters across books and continues from Genesis after the sequence', () => {
    const scripture = {
      start_date: '2026-05-11',
      start_chapter: 2,
      chapters_per_day: 2,
      books: [
        { book: '甲', book_id: '1', chapters: 3 },
        { book: '乙', book_id: '2', chapters: 2 },
      ],
    };
    expect(scriptureChaptersForDate(scripture, '2026-05-10')).toEqual([]);
    expect(scriptureChaptersForDate(scripture, '2026-05-11')).toEqual([
      { bookName: '甲', bookId: '1', chapter: 2 },
      { bookName: '甲', bookId: '1', chapter: 3 },
    ]);
    expect(scriptureChaptersForDate(scripture, '2026-05-12')).toEqual([
      { bookName: '乙', bookId: '2', chapter: 1 },
      { bookName: '乙', bookId: '2', chapter: 2 },
    ]);
    expect(scriptureChaptersForDate(scripture, '2026-05-13')).toEqual([
      { bookName: '创世记', bookId: '1', chapter: 1 },
      { bookName: '创世记', bookId: '1', chapter: 2 },
    ]);
    expect(scriptureChaptersForDate({ ...scripture, type: 'checkin' }, '2026-05-11')).toEqual([]);
  });

  it('uses the archived scripture plan until the next one starts', () => {
    const scripture = {
      start_date: '2026-09-24',
      book: '帖撒罗尼迦前书',
      book_id: '52',
      max_chapters: 5,
      schedule_history: [{
        start_date: '2026-09-20',
        book: '约翰福音',
        book_id: '43',
        max_chapters: 21,
      }],
    };
    expect(scriptureChaptersForDate(scripture, '2026-09-19')).toEqual([]);
    expect(scriptureChaptersForDate(scripture, '2026-09-22')).toEqual([
      { bookName: '约翰福音', bookId: '43', chapter: 3 },
    ]);
    expect(scriptureChaptersForDate(scripture, '2026-09-24')).toEqual([
      { bookName: '帖撒罗尼迦前书', bookId: '52', chapter: 1 },
    ]);
  });
});

describe('daily devotion custom plans', () => {
  it('keeps automatic mode as the compatibility default', () => {
    expect(dailyDevotionPlanMode({})).toBe('automatic');
    expect(dailyDevotionPlanMode({ plan_mode: 'automatic' })).toBe('automatic');
    expect(dailyDevotionPlanMode({ plan_mode: 'custom' })).toBe('custom');
  });

  it('normalizes plans by date and keeps the last duplicate', () => {
    const plans = dailyDevotionPlans({
      plans: [
        { date: '2026-09-23', title: '原计划', page_start: 8, page_end: 6 },
        { date: 'not-a-date', title: '无效' },
        { date: '2026-09-22', title: '第一天' },
        { date: '2026-09-23', title: '更新后', page_start: 12, page_end: 14 },
        { date: '2026-09-24', title: '仅起始页', page_start: 15 },
      ],
    });

    expect(plans).toEqual([
      { date: '2026-09-22', title: '第一天', path: '', type: '', section: '', page_start: '', page_end: '' },
      { date: '2026-09-23', title: '更新后', path: '', type: '', section: '', page_start: '12', page_end: '14' },
      { date: '2026-09-24', title: '仅起始页', path: '', type: '', section: '', page_start: '15', page_end: '' },
    ]);
  });

  it('resolves, upserts, and removes only the selected date', () => {
    const config = {
      plan_mode: 'custom',
      plans: [{ date: '2026-09-22', title: '第一天' }],
    };

    expect(dailyDevotionPlanForDate(config, '2026-09-22')?.title).toBe('第一天');
    expect(dailyDevotionPlanForDate(config, '2026-09-23')).toBeNull();
    expect(dailyDevotionPlanForDate({ ...config, plan_mode: 'automatic' }, '2026-09-22')).toBeNull();

    const updated = upsertDailyDevotionPlan(config, {
      date: '2026-09-23',
      title: '第二天',
      path: '/api/assets/9/download',
      type: 'pdf',
      page_start: '20',
      page_end: '22',
    });
    expect(updated.plans.map((plan) => plan.date)).toEqual(['2026-09-22', '2026-09-23']);
    expect(dailyDevotionPlanForDate(updated, '2026-09-23')).toMatchObject({
      title: '第二天',
      page_start: '20',
      page_end: '22',
    });

    const removed = removeDailyDevotionPlan(updated, '2026-09-22');
    expect(removed.plans).toHaveLength(1);
    expect(removed.plans[0].date).toBe('2026-09-23');
  });

  it('keeps an independent resource for each configured date', () => {
    const config = {
      plan_mode: 'custom',
      plans: [
        { date: '2026-10-05', title: '书一', path: '/api/assets/101/download', type: 'pdf' },
        { date: '2026-10-06', title: '书二', path: '/api/assets/202/download', type: 'pdf' },
      ],
    };
    const updated = upsertDailyDevotionPlan(config, {
      ...dailyDevotionPlanForDate(config, '2026-10-06')!,
      path: '/api/assets/303/download',
    });

    expect(dailyDevotionPlanForDate(updated, '2026-10-05')?.path).toBe('/api/assets/101/download');
    expect(dailyDevotionPlanForDate(updated, '2026-10-06')?.path).toBe('/api/assets/303/download');
  });

  it('creates the next day with a date title and advances markdown content', () => {
    const plan = nextDailyDevotionPlan({
      numbered_start_date: '2026-09-20',
      numbered_start: 10,
      plans: [
        { date: '2026-09-22', title: '自定义标题', section: 12 },
      ],
    }, 'markdown', '2026-09-22');

    expect(plan).toEqual({
      date: '2026-09-23',
      title: '九月二十三号',
      path: '',
      type: 'markdown',
      section: '13',
      page_start: '',
      page_end: '',
    });
  });

  it('creates the next PDF day after the previous page range', () => {
    const plan = nextDailyDevotionPlan({
      plans: [
        {
          date: '2026-09-22', title: '第一天', path: '/api/assets/9/download',
          type: 'pdf', page_start: 20, page_end: 22,
        },
      ],
    }, 'pdf', '2026-09-22');

    expect(plan).toMatchObject({
      date: '2026-09-23',
      title: '九月二十三号',
      path: '/api/assets/9/download',
      type: 'pdf',
      page_start: '22',
      page_end: '',
    });
  });

  it('finds the latest plan when Array.at is unavailable', () => {
    const original = Object.getOwnPropertyDescriptor(Array.prototype, 'at')!;
    let plan;
    try {
      Object.defineProperty(Array.prototype, 'at', { value: undefined, configurable: true });
      plan = nextDailyDevotionPlan({ plans: [
        { date: '2026-09-22', page_start: 20, page_end: 22 },
      ] }, 'pdf');
    } finally {
      Object.defineProperty(Array.prototype, 'at', original);
    }
    expect(plan).toMatchObject({ date: '2026-09-23', page_start: '22' });
  });

});

it('continues through Revelation into Genesis within a day and across repeated full cycles', () => {
  const config = { start_date: '2026-09-22', book: '启示录', book_id: '66', max_chapters: 22, start_chapter: 22, chapters_per_day: 2 };
  expect(scriptureChaptersForDate(config, '2026-09-22')).toEqual([
    { bookName: '启示录', bookId: '66', chapter: 22 },
    { bookName: '创世记', bookId: '1', chapter: 1 },
  ]);
  expect(scriptureChaptersForDate(config, '2026-09-23')).toEqual([
    { bookName: '创世记', bookId: '1', chapter: 2 },
    { bookName: '创世记', bookId: '1', chapter: 3 },
  ]);
  const onePerDay = { ...config, chapters_per_day: 1 };
  const nextCycleDate = new Date(Date.UTC(2026, 8, 22 + 1 + 1189 * 2)).toISOString().slice(0, 10);
  expect(scriptureChaptersForDate(onePerDay, nextCycleDate)).toEqual([{ bookName: '创世记', bookId: '1', chapter: 1 }]);
});

describe('multi-setting daily scripture and balanced reading plans', () => {
  const samplePlan = {
    id: 'cuv-30-balanced',
    days_count: 3,
    days: [
      {
        day: 1,
        chapters: [
          { book_id: '1', book: '创世记', chapter: 1 },
          { book_id: '19', book: '诗篇', chapter: 1 },
        ],
      },
      {
        day: 2,
        chapters: [
          { book_id: '1', book: '创世记', chapter: 2 },
        ],
      },
      {
        day: 3,
        chapters: [
          { book_id: '66', book: '启示录', chapter: 22 },
        ],
      },
    ],
  };

  it('normalizes legacy single-object scripture and multi-item scripture configs', () => {
    const legacy = normalizeDailyScriptureItems({
      enabled: true,
      book: '马太福音',
      book_id: '40',
      start_date: '2026-09-01',
    });
    expect(legacy).toHaveLength(1);
    expect(legacy[0]).toMatchObject({
      id: '',
      enabled: true,
      checkin_mode: 'merged',
      schedule_mode: 'chapters',
      book: '马太福音',
    });

    const multi = normalizeDailyScriptureItems({
      enabled: true,
      items: [
        { id: 'sc_1', checkin_mode: 'merged', schedule_mode: 'plan', plan_days: 180 },
        { id: 'sc_2', checkin_mode: 'independent', schedule_mode: 'plan', plan_id: 'cuv-90-balanced' },
      ],
    });
    expect(multi).toEqual([
      expect.objectContaining({
        id: 'sc_1',
        enabled: true,
        checkin_mode: 'merged',
        schedule_mode: 'plan',
        plan_days: 180,
        plan_id: 'cuv-180-balanced',
      }),
      expect.objectContaining({
        id: 'sc_2',
        enabled: true,
        checkin_mode: 'independent',
        schedule_mode: 'plan',
        plan_days: 90,
        plan_id: 'cuv-90-balanced',
      }),
    ]);
  });

  it('resolves plan chapters by day offset, wraps around after the final day, and respects schedule history', () => {
    const item = {
      id: 'sc_plan',
      schedule_mode: 'plan',
      plan_days: 30,
      plan_id: 'cuv-30-balanced',
      start_date: '2026-09-10',
      schedule_history: [
        {
          schedule_mode: 'chapters',
          start_date: '2026-09-01',
          book: '约翰福音',
          book_id: '43',
          max_chapters: 21,
          start_chapter: 1,
          chapters_per_day: 1,
        },
      ],
    };

    expect(scriptureChaptersForDate(item, '2026-08-31', samplePlan)).toEqual([]);
    expect(scriptureChaptersForDate(item, '2026-09-03', samplePlan)).toEqual([
      { bookName: '约翰福音', bookId: '43', chapter: 3 },
    ]);
    expect(scriptureChaptersForDate(item, '2026-09-10', samplePlan)).toEqual([
      { bookName: '创世记', bookId: '1', chapter: 1 },
      { bookName: '诗篇', bookId: '19', chapter: 1 },
    ]);
    expect(scriptureChaptersForDate(item, '2026-09-12', samplePlan)).toEqual([
      { bookName: '启示录', bookId: '66', chapter: 22 },
    ]);
    // Wraps back to day 1 on day offset 3.
    expect(scriptureChaptersForDate(item, '2026-09-13', samplePlan)).toEqual([
      { bookName: '创世记', bookId: '1', chapter: 1 },
      { bookName: '诗篇', bookId: '19', chapter: 1 },
    ]);
  });

  it('checks per-item active dates and extracts required plan ids from settings', () => {
    expect(isDailyScriptureItemActiveOnDate({ enabled: true, start_date: '2026-09-10' }, '2026-09-09')).toBe(false);
    expect(isDailyScriptureItemActiveOnDate({ enabled: true, start_date: '2026-09-10' }, '2026-09-10')).toBe(true);
    expect(isDailyScriptureItemActiveOnDate({ enabled: false, start_date: '2026-09-10' }, '2026-09-10')).toBe(false);

    const settings = {
      task_sections: {
        daily: {
          scripture: {
            enabled: true,
            items: [
              { id: 'sc_1', schedule_mode: 'plan', plan_days: 365, start_date: '2026-09-01' },
              { id: 'sc_2', schedule_mode: 'plan', plan_days: 60, start_date: '2026-09-01' },
              { id: 'sc_3', schedule_mode: 'chapters', book: '创世记', book_id: '1', start_date: '2026-09-01' },
            ],
          },
        },
      },
    };
    expect(scripturePlanIdsForSettings(settings, '2026-09-10')).toEqual([
      'cuv-365-balanced',
      'cuv-60-balanced',
    ]);
    expect(scripturePlanIdsForSettings({
      task_sections: { daily: { scripture: { ...settings.task_sections.daily.scripture, enabled: false } } },
    }, '2026-09-10')).toEqual([]);
  });
});
