import { describe, expect, it } from 'vitest';
import {
	WEEKDAYS,
	addDays,
	dayLabel,
	isDay,
	localDay,
	rangeLabel,
	weekDays,
	weekStart,
	weekdayOf
} from './week.js';

describe('isDay', () => {
	it('accepts days of the calendar only', () => {
		expect(isDay('2026-12-14')).toBe(true);
		expect(isDay('2028-02-29')).toBe(true);
		for (const text of ['', '2026-02-30', '2026-13-01', '2026-1-1', '2026-12-14T00:00:00Z', 'x']) {
			expect(isDay(text)).toBe(false);
		}
	});
});

describe('localDay', () => {
	it('is the day where the person is, not the day in UTC', () => {
		// The local fields of the date make the day, in each time zone.
		expect(localDay(new Date(2026, 11, 14, 23, 59))).toBe('2026-12-14');
		expect(localDay(new Date(2026, 0, 5, 0, 1))).toBe('2026-01-05');
	});
});

describe('addDays', () => {
	it('goes over the end of a month and a year', () => {
		expect(addDays('2026-12-14', 1)).toBe('2026-12-15');
		expect(addDays('2026-12-28', 6)).toBe('2027-01-03');
		expect(addDays('2026-03-01', -1)).toBe('2026-02-28');
		expect(addDays('2026-12-14', 0)).toBe('2026-12-14');
	});
	it('does not lose a day when the clocks change', () => {
		// In many zones the clocks change in the last week of March and of October.
		expect(addDays('2026-03-28', 2)).toBe('2026-03-30');
		expect(addDays('2026-10-24', 2)).toBe('2026-10-26');
		expect(addDays('2026-11-01', 7)).toBe('2026-11-08');
	});
	it('leaves text that is not a day', () => {
		expect(addDays('soon', 1)).toBe('soon');
	});
});

describe('weekdayOf', () => {
	it('is 0 for Sunday', () => {
		expect(weekdayOf('2026-12-13')).toBe(0);
		expect(weekdayOf('2026-12-14')).toBe(1);
		expect(WEEKDAYS[weekdayOf('2026-12-19')]).toBe('saturday');
	});
});

describe('weekStart', () => {
	it('uses the first day of the household', () => {
		// 2026-12-16 is a Wednesday.
		expect(weekStart('2026-12-16', 0)).toBe('2026-12-13');
		expect(weekStart('2026-12-16', 1)).toBe('2026-12-14');
		expect(weekStart('2026-12-16', 6)).toBe('2026-12-12');
		expect(weekStart('2026-12-16', 3)).toBe('2026-12-16');
		expect(weekStart('2026-12-13', 1)).toBe('2026-12-07');
	});
});

describe('weekDays', () => {
	it('gives 7 days', () => {
		expect(weekDays('2026-12-28')).toEqual([
			'2026-12-28',
			'2026-12-29',
			'2026-12-30',
			'2026-12-31',
			'2027-01-01',
			'2027-01-02',
			'2027-01-03'
		]);
	});
});

describe('labels', () => {
	it('names the day without a change of the day in a time zone', () => {
		expect(dayLabel('2026-12-14', 'en-US')).toBe('Monday, Dec 14');
		expect(dayLabel('nope', 'en-US')).toBe('nope');
	});
	it('names a range', () => {
		const label = rangeLabel('2026-12-14', '2026-12-20', 'en-US');
		expect(label).toContain('Dec 14');
		expect(label).toContain('20');
		expect(label).toContain('2026');
	});
});
