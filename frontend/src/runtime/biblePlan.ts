export type BibleReadingPlanChapter = {
  book_id: string;
  book: string;
  chapter: number;
};

export type BibleReadingPlanDay = {
  day: number;
  title?: string;
  chapters: BibleReadingPlanChapter[];
};

export type BibleReadingPlan = {
  id: string;
  name?: string;
  days_count: number;
  days: BibleReadingPlanDay[];
};

export const BIBLE_READING_PLAN_OPTIONS = [
  { days: 365, id: 'cuv-365-balanced', label: '365天读经计划' },
  { days: 180, id: 'cuv-180-balanced', label: '180天读经计划' },
  { days: 90, id: 'cuv-90-balanced', label: '90天读经计划' },
  { days: 60, id: 'cuv-60-balanced', label: '60天读经计划' },
  { days: 30, id: 'cuv-30-balanced', label: '30天读经计划' },
] as const;

export function bibleReadingPlanDays(value: unknown): number {
  const num = Number(value);
  if (Number.isInteger(num) && BIBLE_READING_PLAN_OPTIONS.some((item) => item.days === num)) {
    return num;
  }
  const text = String(value || '').trim();
  const matched = BIBLE_READING_PLAN_OPTIONS.find((item) => item.id === text);
  return matched ? matched.days : 0;
}

export function bibleReadingPlanId(value: unknown): string {
  const days = bibleReadingPlanDays(value);
  const matched = BIBLE_READING_PLAN_OPTIONS.find((item) => item.days === days);
  return matched ? matched.id : '';
}

export function bibleReadingPlanLabel(value: unknown): string {
  const days = bibleReadingPlanDays(value);
  const matched = BIBLE_READING_PLAN_OPTIONS.find((item) => item.days === days);
  return matched ? matched.label : '读经计划';
}

const planPromises = new Map<string, Promise<BibleReadingPlan>>();
const loadedPlans = new Map<string, BibleReadingPlan>();

export function getLoadedBibleReadingPlan(daysOrId: unknown): BibleReadingPlan | null {
  const id = bibleReadingPlanId(daysOrId);
  if (!id) return null;
  return loadedPlans.get(id) || null;
}

export function loadBibleReadingPlan(daysOrId: unknown): Promise<BibleReadingPlan> {
  const id = bibleReadingPlanId(daysOrId);
  if (!id) return Promise.reject(new Error('invalid_bible_plan'));
  if (!planPromises.has(id)) {
    planPromises.set(id, fetch(`/bible/plans/${id}.json`).then(async (response) => {
      if (!response.ok) throw new Error('bible_plan_load_failed');
      const data = await response.json();
      if (!data || typeof data !== 'object' || !Array.isArray(data.days) || !data.days.length) {
        throw new Error('bible_plan_invalid');
      }
      const plan = data as BibleReadingPlan;
      loadedPlans.set(id, plan);
      return plan;
    }).catch((error) => {
      planPromises.delete(id);
      throw error;
    }));
  }
  return planPromises.get(id)!;
}

export async function preloadBibleReadingPlans(planRefs: unknown[]): Promise<void> {
  const ids = [...new Set(planRefs.map((ref) => bibleReadingPlanId(ref)).filter(Boolean))];
  if (!ids.length) return;
  await Promise.allSettled(ids.map((id) => loadBibleReadingPlan(id)));
}

export function clearBibleReadingPlanCache(): void {
  planPromises.clear();
  loadedPlans.clear();
}
