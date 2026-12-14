import { describe, expect, it } from 'vitest';
import { entryName, lastDay, orderLists, scaleText, weekLists, type PlanEntry } from './entries.js';
import { weekDays } from './week.js';

function entry(
	id: string,
	day: string,
	position: number,
	more: Partial<PlanEntry> = {}
): PlanEntry {
	return {
		id,
		day,
		position,
		wholeWeek: false,
		entryType: 'dinner',
		title: id,
		note: '',
		recipeScale: 1,
		createdAt: '2026-12-01T00:00:00Z',
		updatedAt: '2026-12-01T00:00:00Z',
		...more
	};
}

describe('entryName', () => {
	it('prefers the own title', () => {
		const recipe = { name: 'Tomato soup' } as PlanEntry['recipe'];
		expect(entryName({ title: '', recipe })).toBe('Tomato soup');
		expect(entryName({ title: 'Soup for the guests', recipe })).toBe('Soup for the guests');
		expect(entryName({ title: 'Leftovers' })).toBe('Leftovers');
	});
});

describe('weekLists', () => {
	const days = weekDays('2026-12-14');
	it('puts each entry in its list, in the order of the positions', () => {
		const lists = weekLists(
			[
				entry('b', '2026-12-14', 1),
				entry('a', '2026-12-14', 0),
				entry('w', '2026-12-14', 0, { wholeWeek: true }),
				entry('c', '2026-12-20', 0)
			],
			days
		);
		expect(lists.week.map((e) => e.id)).toEqual(['w']);
		expect(lists.days['2026-12-14'].map((e) => e.id)).toEqual(['a', 'b']);
		expect(lists.days['2026-12-20'].map((e) => e.id)).toEqual(['c']);
		expect(lists.days['2026-12-15']).toEqual([]);
	});
	it('keeps a week entry that starts on another day, and drops a day that is not in the week', () => {
		const lists = weekLists(
			[
				entry('old', '2026-12-13', 0, { wholeWeek: true }),
				entry('new', '2026-12-14', 0, { wholeWeek: true }),
				entry('before', '2026-12-13', 0)
			],
			days
		);
		expect(lists.week.map((e) => e.id)).toEqual(['old', 'new']);
		expect(Object.values(lists.days).flat()).toEqual([]);
	});
});

describe('orderLists', () => {
	it('makes one list for each start day', () => {
		const week = [
			entry('a', '2026-12-14', 0, { wholeWeek: true }),
			entry('old', '2026-12-13', 0, { wholeWeek: true }),
			entry('b', '2026-12-14', 1, { wholeWeek: true })
		];
		expect(orderLists(week)).toEqual([
			{ day: '2026-12-14', wholeWeek: true, entryIds: ['a', 'b'] },
			{ day: '2026-12-13', wholeWeek: true, entryIds: ['old'] }
		]);
		expect(orderLists([entry('x', '2026-12-15', 0), entry('y', '2026-12-15', 1)])).toEqual([
			{ day: '2026-12-15', wholeWeek: false, entryIds: ['x', 'y'] }
		]);
	});
});

describe('lastDay', () => {
	it('is 6 days later for a week entry', () => {
		expect(lastDay({ day: '2026-12-28', wholeWeek: true })).toBe('2027-01-03');
		expect(lastDay({ day: '2026-12-28', wholeWeek: false })).toBe('2026-12-28');
	});
});

describe('scaleText', () => {
	it('shows only a scale that is not 1', () => {
		expect(scaleText(1)).toBe('');
		expect(scaleText(2)).toBe('×2');
		expect(scaleText(0.5)).toBe('×0.5');
		expect(scaleText(1 / 3)).toBe('×0.33');
	});
});
