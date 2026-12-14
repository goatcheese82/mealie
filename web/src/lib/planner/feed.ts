import { ENTRY_TYPES, type EntryType } from './entries.js';

/** The texts of an event when the address has no other text. */
export const DEFAULT_SUMMARY = '${type}: ${title}';
export const DEFAULT_DESCRIPTION = '${note}\n\n${url}';
/** The length of an event with a time, in minutes, when the address has no length. */
export const DEFAULT_LENGTH = 60;

/** The fields that the text of an event can use. */
export const FEED_FIELDS = [
	'type',
	'title',
	'note',
	'url',
	'batches',
	'servings',
	'yieldQuantity',
	'yieldText',
	'description',
	'totalTime',
	'prepTime',
	'cookTime',
	'tags',
	'categories',
	'tools',
	'slug',
	'id'
] as const;

/** What a person chose for the address of the calendar feed. */
export type FeedChoices = {
	/** The meals that are in the feed. */
	types: Record<EntryType, boolean>;
	/** The time of each meal, such as "18:30". Empty is the whole day. */
	times: Record<EntryType, string>;
	/** True leaves out the entries that have only a title. */
	recipesOnly: boolean;
	/** The IANA time zone of the times. */
	zone: string;
	/** The length of an event with a time, in minutes, as text. */
	length: string;
	summary: string;
	description: string;
};

const forTypes = <T>(value: T) =>
	Object.fromEntries(ENTRY_TYPES.map((t) => [t, value])) as Record<EntryType, T>;

/** The choices that give the address without options. */
export function defaultChoices(zone: string): FeedChoices {
	return {
		types: forTypes(true),
		times: forTypes(''),
		recipesOnly: false,
		zone,
		length: String(DEFAULT_LENGTH),
		summary: DEFAULT_SUMMARY,
		description: DEFAULT_DESCRIPTION
	};
}

const CLOCK = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;

/** The meals that are in the feed and have a time. */
function timed(c: FeedChoices): EntryType[] {
	return ENTRY_TYPES.filter((t) => c.types[t] && c.times[t] !== '');
}

/** What is wrong with the choices, or undefined when the address is good. */
export function feedProblem(
	c: FeedChoices
): 'no-meal' | 'time' | 'zone' | 'length' | 'text' | undefined {
	if (!ENTRY_TYPES.some((t) => c.types[t])) return 'no-meal';
	const withTime = timed(c);
	if (withTime.some((t) => !CLOCK.test(c.times[t]))) return 'time';
	if (withTime.length > 0) {
		if (!c.zone.trim()) return 'zone';
		const minutes = Number(c.length);
		if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) return 'length';
	}
	if (c.summary.length > 500 || c.description.length > 500) return 'text';
	return undefined;
}

/**
 * The address of the feed with the choices as its options. A choice that
 * is the default is not in the address, so the address stays short.
 */
export function feedAddress(url: string, c: FeedChoices): string {
	const q = new URLSearchParams();
	const chosen = ENTRY_TYPES.filter((t) => c.types[t]);
	if (chosen.length > 0 && chosen.length < ENTRY_TYPES.length) q.set('types', chosen.join(','));
	if (c.recipesOnly) q.set('recipesOnly', 'true');
	const withTime = timed(c);
	if (withTime.length > 0) {
		q.set('tz', c.zone.trim());
		for (const t of withTime) q.set(t, c.times[t]);
		if (Number(c.length) !== DEFAULT_LENGTH) q.set('length', c.length.trim());
	}
	const summary = c.summary.trim();
	if (summary && summary !== DEFAULT_SUMMARY) q.set('summary', summary);
	const description = c.description.trim();
	if (description && description !== DEFAULT_DESCRIPTION) q.set('description', description);
	const text = q.toString();
	return text ? `${url}?${text}` : url;
}
