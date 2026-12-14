import { describe, expect, it } from 'vitest';
import {
	changedTime,
	dayText,
	dayValue,
	happenedAt,
	ratingText,
	starFill,
	STARS
} from './marks.js';

const stars = (rating: number) => STARS.map((s) => starFill(rating, s)[0]).join('');

describe('starFill', () => {
	it('fills whole stars', () => {
		expect(stars(0)).toBe('eeeee');
		expect(stars(3)).toBe('fffee');
		expect(stars(5)).toBe('fffff');
	});

	it('shows a half star for a half', () => {
		expect(stars(0.5)).toBe('heeee');
		expect(stars(3.5)).toBe('fffhe');
	});

	it('takes an average to the nearest half', () => {
		expect(stars(4.2)).toBe('ffffe');
		expect(stars(4.25)).toBe('ffffh');
		expect(stars(4.74)).toBe('ffffh');
		expect(stars(4.75)).toBe('fffff');
	});
});

describe('ratingText', () => {
	it('has one digit after the point at most', () => {
		expect(ratingText(4, 'en-US')).toBe('4');
		expect(ratingText(4.5, 'en-US')).toBe('4.5');
		expect(ratingText(4.25, 'en-US')).toBe('4.3');
		expect(ratingText(3.67, 'de-DE')).toBe('3,7');
	});
});

describe('dayValue', () => {
	it('is the day on the clock of the person', () => {
		expect(dayValue(new Date(2026, 11, 14, 23, 59))).toBe('2026-12-14');
		expect(dayValue(new Date(2026, 0, 5, 0, 0))).toBe('2026-01-05');
	});
});

describe('happenedAt', () => {
	const now = new Date(2026, 11, 14, 18, 30, 15);

	it('is now for today', () => {
		expect(happenedAt('2026-12-14', now)).toBe(now.toISOString());
	});

	it('is noon for another day', () => {
		expect(happenedAt('2026-12-11', now)).toBe(new Date(2026, 11, 11, 12).toISOString());
		expect(happenedAt('2027-01-01', now)).toBe(new Date(2027, 0, 1, 12).toISOString());
	});

	it('refuses text that is not a day', () => {
		expect(happenedAt('', now)).toBeUndefined();
		expect(happenedAt('yesterday', now)).toBeUndefined();
		expect(happenedAt('2026-02-31', now)).toBeUndefined();
		expect(happenedAt('2026-13-01', now)).toBeUndefined();
	});
});

describe('changedTime', () => {
	const now = new Date(2026, 11, 14, 18, 30);
	const before = new Date(2026, 11, 14, 8, 5).toISOString();

	it('keeps the time when the day is the same', () => {
		expect(changedTime('2026-12-14', before, now)).toBe(before);
	});

	it('moves to noon of a new day', () => {
		expect(changedTime('2026-12-10', before, now)).toBe(new Date(2026, 11, 10, 12).toISOString());
	});

	it('moves an old entry to now when the new day is today', () => {
		const old = new Date(2026, 11, 1, 12).toISOString();
		expect(changedTime('2026-12-14', old, now)).toBe(now.toISOString());
	});

	it('refuses text that is not a day', () => {
		expect(changedTime('soon', before, now)).toBeUndefined();
	});
});

describe('dayText', () => {
	it('is a short date', () => {
		expect(dayText(new Date(2026, 11, 14, 12).toISOString(), 'en-US')).toBe('Dec 14, 2026');
	});
});
