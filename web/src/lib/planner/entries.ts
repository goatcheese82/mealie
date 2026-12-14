import type { components } from '#lib/api/schema.js';
import { addDays } from './week.js';

export type PlanEntry = components['schemas']['MealPlanEntryOut'];
export type EntryType = PlanEntry['entryType'];
export type PlanRule = components['schemas']['MealPlanRuleOut'];

/** The meals, in the order of a day. */
export const ENTRY_TYPES: readonly EntryType[] = [
	'breakfast',
	'lunch',
	'dinner',
	'side',
	'snack',
	'drink',
	'dessert'
];

/** What an entry is: the name of its recipe, or its title. An own title comes first. */
export function entryName(entry: Pick<PlanEntry, 'title' | 'recipe'>): string {
	return entry.title || entry.recipe?.name || '';
}

/** The lists of one week of the plan. */
export type WeekLists = {
	/** The entries that are for the week and not for one day. */
	week: PlanEntry[];
	/** The entries of each day, by day. */
	days: Record<string, PlanEntry[]>;
};

const byPlace = (a: PlanEntry, b: PlanEntry) =>
	a.day.localeCompare(b.day) || a.position - b.position || a.id.localeCompare(b.id);

/**
 * Puts the entries in the lists of the week. An entry for a week goes in
 * the week list also when its week starts on another day than this one,
 * which occurs after the household changes its first day of the week.
 */
export function weekLists(entries: PlanEntry[], days: string[]): WeekLists {
	const lists: WeekLists = { week: [], days: Object.fromEntries(days.map((d) => [d, []])) };
	for (const entry of [...entries].sort(byPlace)) {
		if (entry.wholeWeek) lists.week.push(entry);
		else lists.days[entry.day]?.push(entry);
	}
	return lists;
}

/** One list of the plan for the API: a day, or the week that starts on the day. */
export type ListKey = { day: string; wholeWeek: boolean };

/**
 * The lists to send when the entries of the week list get a new order.
 * Week entries can start on different days, and each start day is a list
 * of its own for the server, so the entries stay with their own start day.
 */
export function orderLists(
	entries: PlanEntry[]
): { day: string; wholeWeek: boolean; entryIds: string[] }[] {
	const lists = new Map<string, { day: string; wholeWeek: boolean; entryIds: string[] }>();
	for (const entry of entries) {
		const key = `${entry.day}/${entry.wholeWeek}`;
		const list = lists.get(key) ?? { day: entry.day, wholeWeek: entry.wholeWeek, entryIds: [] };
		list.entryIds.push(entry.id);
		lists.set(key, list);
	}
	return [...lists.values()];
}

/** The last day of an entry: 6 days after its first day for a week entry. */
export function lastDay(entry: Pick<PlanEntry, 'day' | 'wholeWeek'>): string {
	return entry.wholeWeek ? addDays(entry.day, 6) : entry.day;
}

/** The batches of a recipe as text, such as "×2". Empty for one batch. */
export function scaleText(scale: number): string {
	return scale === 1 ? '' : `×${Number(scale.toFixed(2))}`;
}
