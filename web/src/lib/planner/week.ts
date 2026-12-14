/**
 * Days of the meal plan. A day is text such as "2026-12-14": it has no
 * time and no time zone, so a plan shows the same days to each person.
 */

const DAY = /^(\d{4})-(\d{2})-(\d{2})$/;
const MS_PER_DAY = 24 * 60 * 60 * 1000;

/** The names of the weekdays as the API has them. The index is 0 for Sunday. */
export const WEEKDAYS = [
	'sunday',
	'monday',
	'tuesday',
	'wednesday',
	'thursday',
	'friday',
	'saturday'
] as const;
export type Weekday = (typeof WEEKDAYS)[number];

/** The day as a time at the start of the day in UTC, or undefined when the text is not a day. */
function utc(day: string): number | undefined {
	const parts = DAY.exec(day);
	if (!parts) return undefined;
	const [y, mo, d] = [Number(parts[1]), Number(parts[2]), Number(parts[3])];
	const time = Date.UTC(y, mo - 1, d);
	const date = new Date(time);
	// Date.UTC accepts February 30 and gives March 2.
	if (date.getUTCFullYear() !== y || date.getUTCMonth() !== mo - 1 || date.getUTCDate() !== d) {
		return undefined;
	}
	return time;
}

function text(time: number): string {
	return new Date(time).toISOString().slice(0, 10);
}

/** True when the text is a day of the calendar. */
export function isDay(day: string): boolean {
	return utc(day) !== undefined;
}

/** The day of a moment, where the person is. */
export function localDay(now: Date = new Date()): string {
	const pad = (n: number) => String(n).padStart(2, '0');
	return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** The day that is `count` days after the day. `count` can be less than 0. */
export function addDays(day: string, count: number): string {
	const time = utc(day);
	return time === undefined ? day : text(time + count * MS_PER_DAY);
}

/** The weekday of a day: 0 for Sunday. */
export function weekdayOf(day: string): number {
	const time = utc(day);
	return time === undefined ? 0 : new Date(time).getUTCDay();
}

/** The first day of the week that has the day. `firstDay` is 0 when weeks start on Sunday. */
export function weekStart(day: string, firstDay: number): string {
	return addDays(day, -((weekdayOf(day) - firstDay + 7) % 7));
}

/** The 7 days of the week that starts on the day. */
export function weekDays(start: string): string[] {
	return Array.from({ length: 7 }, (_, i) => addDays(start, i));
}

/** The day for a person to read, such as "Monday, Dec 14". */
export function dayLabel(day: string, locale: string): string {
	const time = utc(day);
	if (time === undefined) return day;
	return new Intl.DateTimeFormat(locale, {
		weekday: 'long',
		month: 'short',
		day: 'numeric',
		timeZone: 'UTC'
	}).format(time);
}

/** A range of days for a person to read, such as "Dec 14 – 20, 2026". */
export function rangeLabel(from: string, to: string, locale: string): string {
	const [a, b] = [utc(from), utc(to)];
	if (a === undefined || b === undefined) return `${from} – ${to}`;
	return new Intl.DateTimeFormat(locale, {
		year: 'numeric',
		month: 'short',
		day: 'numeric',
		timeZone: 'UTC'
	}).formatRange(a, b);
}
