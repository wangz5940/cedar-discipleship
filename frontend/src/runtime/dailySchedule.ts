import {
  type BibleReadingPlan,
  bibleReadingPlanDays,
  bibleReadingPlanId,
  getLoadedBibleReadingPlan,
} from './biblePlan';
import { bibleBookReferences } from './content';
import {
  dayOffsetFrom,
  formatLocalDate,
  parseLocalDate,
  toChineseMonthDay,
} from './date';

export type DailyScheduleConfig = Record<string, unknown> & {
  schedule_history?: unknown;
};

export type DailyDevotionPlan = {
  date: string;
  title: string;
  path: string;
  type: string;
  section: string;
  page_start: string;
  page_end: string;
};

export function dailyDevotionPlanMode(config: DailyScheduleConfig): 'automatic' | 'custom' {
  return String(config?.plan_mode || '').trim().toLowerCase() === 'custom' ? 'custom' : 'automatic';
}

export function dailyDevotionPlans(config: DailyScheduleConfig): DailyDevotionPlan[] {
  const source = Array.isArray(config?.plans) ? config.plans : [];
  const plans = new Map<string, DailyDevotionPlan>();
  for (const item of source) {
    if (!item || typeof item !== 'object' || Array.isArray(item)) continue;
    const raw = item as Record<string, unknown>;
    const date = String(raw.date || '').trim();
    if (!validScheduleDate(date)) continue;
    const pageStart = positiveIntegerString(raw.page_start);
    const requestedEnd = positiveIntegerString(raw.page_end);
    const pageEnd = pageStart && requestedEnd
      ? String(Math.max(Number(pageStart), Number(requestedEnd)))
      : '';
    const section = positiveIntegerString(raw.section);
    const type = String(raw.type || '').trim().toLowerCase();
    plans.set(date, {
      date,
      title: String(raw.title || '').trim(),
      path: String(raw.path || '').trim(),
      type: type === 'pdf' || type === 'markdown' ? type : '',
      section,
      page_start: pageStart,
      page_end: pageEnd,
    });
  }
  return [...plans.values()].sort((left, right) => left.date.localeCompare(right.date));
}

export function dailyDevotionPlanForDate(
  config: DailyScheduleConfig,
  date: string,
): DailyDevotionPlan | null {
  if (dailyDevotionPlanMode(config) !== 'custom') return null;
  return dailyDevotionPlans(config).find((plan) => plan.date === date) || null;
}

export function upsertDailyDevotionPlan(
  config: DailyScheduleConfig,
  plan: Partial<DailyDevotionPlan> & { date: string },
): DailyScheduleConfig & { plans: DailyDevotionPlan[] } {
  const plans = dailyDevotionPlans({
    ...config,
    plans: [...dailyDevotionPlans(config), plan],
  });
  return { ...config, plans };
}

export function removeDailyDevotionPlan(
  config: DailyScheduleConfig,
  date: string,
): DailyScheduleConfig & { plans: DailyDevotionPlan[] } {
  return {
    ...config,
    plans: dailyDevotionPlans(config).filter((plan) => plan.date !== date),
  };
}

export function nextDailyDevotionPlan(
  config: DailyScheduleConfig,
  contentType: string,
  fromDate = '',
): DailyDevotionPlan {
  const plans = dailyDevotionPlans(config);
  const previous = plans.find((plan) => plan.date === fromDate) || plans.slice(-1)[0] || null;
  const baseDate = validScheduleDate(fromDate)
    ? fromDate
    : (previous?.date || formatLocalDate(new Date()));
  const date = shiftScheduleDate(baseDate, previous || validScheduleDate(fromDate) ? 1 : 0);
  const type = contentType === 'pdf' ? 'pdf' : 'markdown';
  const plan = emptyDailyDevotionPlan(date, type);
  plan.path = String(previous?.path || config.custom_path || config.path || '').trim();
  if (type === 'pdf') {
    const previousEnd = Number(previous?.page_end || previous?.page_start || 0);
    const page = previousEnd > 0
      ? previousEnd
      : (pdfPageForDate(config, date) || 1);
    plan.page_start = String(page);
    return plan;
  }
  const previousSection = Number(previous?.section || 0);
  plan.section = String(previousSection > 0
    ? previousSection + 1
    : numberedSectionForDate(config, date));
  return plan;
}

function emptyDailyDevotionPlan(date: string, type: string): DailyDevotionPlan {
  return {
    date,
    title: toChineseMonthDay(date),
    path: '',
    type,
    section: '',
    page_start: '',
    page_end: '',
  };
}

function shiftScheduleDate(value: string, days: number): string {
  const date = parseLocalDate(value);
  date.setDate(date.getDate() + days);
  return formatLocalDate(date);
}

function validScheduleDate(value: string): boolean {
  const match = value.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!match) return false;
  const parsed = new Date(`${value}T12:00:00`);
  return !Number.isNaN(parsed.getTime())
    && parsed.getFullYear() === Number(match[1])
    && parsed.getMonth() + 1 === Number(match[2])
    && parsed.getDate() === Number(match[3]);
}

function positiveIntegerString(value: unknown): string {
  const number = Number(String(value ?? '').trim());
  if (!Number.isFinite(number) || number < 1) return '';
  return String(Math.floor(number));
}

function scheduleStart(config: DailyScheduleConfig, dateKeys: string[]): string {
  for (const key of dateKeys) {
    const value = String(config?.[key] || '').trim();
    if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return value;
  }
  return '';
}

export function resolveEffectiveSchedule(
  config: DailyScheduleConfig,
  date: string,
  dateKeys: string[],
): DailyScheduleConfig {
  const history = Array.isArray(config?.schedule_history)
    ? config.schedule_history.filter((item): item is DailyScheduleConfig => (
      Boolean(item) && typeof item === 'object' && !Array.isArray(item)
    ))
    : [];
  const candidates = [...history, config]
    .map((item) => ({ item, start: scheduleStart(item, dateKeys) }))
    .filter((item) => item.start)
    .sort((left, right) => left.start.localeCompare(right.start));
  if (!candidates.length) return config || {};

  const selected = [...candidates].reverse().find((item) => item.start <= date) || candidates[0];
  return {
    ...config,
    ...selected.item,
    schedule_history: history,
  };
}

export function numberedSectionForDate(config: DailyScheduleConfig, date: string): number {
  const effective = resolveEffectiveSchedule(
    config,
    date,
    ['numbered_start_date', 'start_date'],
  );
  const startDate = String(effective.numbered_start_date || effective.start_date || date);
  const startSection = Math.max(1, Number(effective.numbered_start || effective.start_section || 1));
  return startSection + Math.max(0, dayOffsetFrom(startDate, date));
}

export function pdfPageForDate(config: DailyScheduleConfig, date: string): number | null {
  const effective = resolveEffectiveSchedule(config, date, ['numbered_start_date', 'start_date']);
  const startDate = String(effective.numbered_start_date || effective.start_date || '');
  if (!/^\d{4}-\d{2}-\d{2}$/.test(startDate)) return null;
  const offset = dayOffsetFrom(startDate, date);
  if (offset < 0) return null;
  const startPage = Number(effective.start_page || 1);
  return (Number.isInteger(startPage) && startPage > 0 ? startPage : 1) + offset;
}

export type ScriptureChapter = {
  bookName: string;
  bookId: string;
  chapter: number;
};

export type DailyScriptureItem = DailyScheduleConfig & {
  id: string;
  enabled: boolean;
  checkin_mode: 'merged' | 'independent';
  schedule_mode: 'chapters' | 'plan';
  plan_days?: number;
  plan_id?: string;
};

export function normalizeDailyScriptureItems(scripture: unknown): DailyScriptureItem[] {
  if (!scripture || typeof scripture !== 'object' || Array.isArray(scripture)) {
    return [{
      id: '',
      enabled: true,
      checkin_mode: 'merged',
      schedule_mode: 'chapters',
    }];
  }
  const raw = scripture as Record<string, unknown>;
  if (Array.isArray(raw.items)) {
    return raw.items
      .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === 'object' && !Array.isArray(item))
      .map((item) => {
        const scheduleMode = String(item.schedule_mode || '').trim() === 'plan' ? 'plan' : 'chapters';
        const planDays = scheduleMode === 'plan' ? (bibleReadingPlanDays(item.plan_days || item.plan_id) || 365) : undefined;
        return {
          ...item,
          id: String(item.id || '').trim(),
          enabled: item.enabled !== false,
          checkin_mode: String(item.checkin_mode || '').trim() === 'independent' ? 'independent' : 'merged',
          schedule_mode: scheduleMode,
          ...(planDays ? { plan_days: planDays, plan_id: bibleReadingPlanId(planDays) } : {}),
        };
      });
  }
  const scheduleMode = String(raw.schedule_mode || '').trim() === 'plan' ? 'plan' : 'chapters';
  const planDays = scheduleMode === 'plan' ? (bibleReadingPlanDays(raw.plan_days || raw.plan_id) || 365) : undefined;
  return [{
    ...raw,
    id: '',
    enabled: raw.enabled !== false,
    checkin_mode: 'merged',
    schedule_mode: scheduleMode,
    ...(planDays ? { plan_days: planDays, plan_id: bibleReadingPlanId(planDays) } : {}),
  }];
}

export function isDailyScriptureItemActiveOnDate(item: DailyScheduleConfig, date: string): boolean {
  if (!item || item.enabled === false) return false;
  if (!date) return true;
  const effective = resolveEffectiveSchedule(item, date, ['start_date']);
  if (effective.enabled === false) return false;
  const start = String(effective.start_date || '').trim();
  if (/^\d{4}-\d{2}-\d{2}$/.test(start)) {
    return date >= start;
  }
  return true;
}

export function scripturePlanIdsForSettings(settings: unknown, date: string): string[] {
  const daily = (settings as Record<string, any>)?.task_sections?.daily;
  const scripture = daily?.scripture;
  if (scripture && scripture.enabled === false) return [];
  const items = normalizeDailyScriptureItems(scripture);
  const ids = new Set<string>();
  for (const item of items) {
    if (item.enabled === false) continue;
    const effective = resolveEffectiveSchedule(item, date, ['start_date']);
    if (String(effective.schedule_mode || '').trim() === 'plan') {
      const id = bibleReadingPlanId(effective.plan_days || effective.plan_id);
      if (id) ids.add(id);
    }
  }
  return [...ids];
}

export function scriptureChaptersForDate(
  config: DailyScheduleConfig,
  date: string,
  plan?: BibleReadingPlan | null,
): ScriptureChapter[] {
  const effective = resolveEffectiveSchedule(config, date, ['start_date']);
  if (String(effective.type || '') === 'checkin') return [];
  const startDate = String(effective.start_date || date);
  const daysSinceStart = dayOffsetFrom(startDate, date);
  if (daysSinceStart < 0) return [];

  if (String(effective.schedule_mode || '').trim() === 'plan') {
    const resolvedPlan = plan || getLoadedBibleReadingPlan(effective.plan_days || effective.plan_id);
    if (!resolvedPlan || !Array.isArray(resolvedPlan.days) || !resolvedPlan.days.length) return [];
    const dayEntry = resolvedPlan.days[daysSinceStart % resolvedPlan.days.length];
    const chapters = Array.isArray(dayEntry?.chapters) ? dayEntry.chapters : [];
    return chapters
      .map((item) => ({
        bookName: String(item?.book || '').trim(),
        bookId: String(item?.book_id || '').trim(),
        chapter: Number(item?.chapter || 0),
      }))
      .filter((item) => item.bookName && item.bookId && item.chapter > 0);
  }

  const chaptersPerDay = Math.max(1, Number(effective.chapters_per_day || 1));
  const books = normalizeScriptureBooks(effective);
  if (!books.length) return [];

  const initial = books.flatMap((book, index) => {
    const first = index === 0 ? Math.max(1, Number(effective.start_chapter || 1)) : 1;
    return Array.from({ length: Math.max(0, book.chapters - first + 1) }, (_, offset) => ({
      bookName: book.bookName, bookId: book.bookId, chapter: first + offset,
    }));
  });
  const cycle = bibleBookReferences.flatMap(([bookName, bookId, chapters]) =>
    Array.from({ length: chapters }, (_, index) => ({ bookName, bookId, chapter: index + 1 })));
  const offset = daysSinceStart * chaptersPerDay;
  return Array.from({ length: chaptersPerDay }, (_, index) => {
    const position = offset + index;
    return position < initial.length ? initial[position] : cycle[(position - initial.length) % cycle.length];
  });
}

function normalizeScriptureBooks(config: DailyScheduleConfig) {
  const source = Array.isArray(config.books) && config.books.length
    ? config.books
    : (Array.isArray(config.sequence) && config.sequence.length
      ? config.sequence
      : [{
        book: config.book,
        book_id: config.book_id,
        chapters: config.max_chapters,
      }]);
  return source
    .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === 'object' && !Array.isArray(item))
    .map((item) => ({
      bookName: String(item.book || config.book || '').trim(),
      bookId: String(item.book_id || config.book_id || '').trim(),
      chapters: Math.max(0, Number(item.chapters || config.max_chapters || 0)),
    }))
    .filter((item) => item.bookName && item.bookId && item.chapters > 0);
}
