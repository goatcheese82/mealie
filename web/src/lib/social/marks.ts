import type { components } from '#lib/api/schema.js';

export type Marks = components['schemas']['RecipeMarksOut'];
export type RecipeComment = components['schemas']['RecipeCommentOut'];
export type TimelineEvent = components['schemas']['TimelineEventOut'];
export type EventKind = TimelineEvent['kind'];

/** The stars of a rating. */
export const STARS = [1, 2, 3, 4, 5] as const;

/** How much of one star an average fills. */
export type StarFill = 'full' | 'half' | 'empty';

/**
 * The picture of one star for a rating. An average goes to the nearest half:
 * 4.25 shows 4 and a half stars, and 4.2 shows 4.
 */
export function starFill(rating: number, star: number): StarFill {
	const halves = Math.round(rating * 2);
	if (halves >= star * 2) return 'full';
	return halves === star * 2 - 1 ? 'half' : 'empty';
}

/** An average for a person to read: 4.5, and 4 without ".0". */
export function ratingText(rating: number, locale: string): string {
	return new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(rating);
}

const two = (n: number) => String(n).padStart(2, '0');

/** A date as a date field has it, on the clock of the person: 2026-12-14. */
export function dayValue(at: Date): string {
	return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
}

/**
 * The time of a timeline entry for the day of a date field. Today is now.
 * Another day is noon of that day on the clock of the person, so the entry
 * shows the same day for people in time zones close by. Returns undefined
 * for text that is not a day.
 */
export function happenedAt(day: string, now: Date): string | undefined {
	const parts = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
	if (!parts) return undefined;
	if (day === dayValue(now)) return now.toISOString();
	const at = new Date(Number(parts[1]), Number(parts[2]) - 1, Number(parts[3]), 12);
	// 2026-02-31 is not a day: the Date moves it into March.
	return dayValue(at) === day ? at.toISOString() : undefined;
}

/**
 * The time to send when a person saves an entry. A day that did not change
 * keeps its time, so that a new text does not move an entry of today.
 */
export function changedTime(day: string, before: string, now: Date): string | undefined {
	return day === dayValue(new Date(before)) ? before : happenedAt(day, now);
}

/** A day for a person to read: "Dec 14, 2026". */
export function dayText(iso: string, locale: string): string {
	return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(iso));
}

/** The timeline kinds that the filter of the timeline page offers. Empty is all. */
export const KIND_CHOICES = ['', 'made', 'note', 'created'] as const;
export type KindChoice = (typeof KIND_CHOICES)[number];
