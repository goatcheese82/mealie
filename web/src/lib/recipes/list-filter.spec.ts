import { describe, expect, it } from 'vitest';
import { filterExpression, sortParams } from './list-filter.js';

const none = { tagIds: [], categoryIds: [], maxMinutes: 0, householdId: '' };

describe('filterExpression', () => {
	it('is undefined when nothing is chosen', () => {
		expect(filterExpression(none)).toBeUndefined();
	});
	it('joins the choices with AND', () => {
		expect(
			filterExpression({ tagIds: ['a', 'b'], categoryIds: ['c'], maxMinutes: 30, householdId: 'h' })
		).toBe(
			'tags.id CONTAINS ALL [a, b] AND categories.id IN [c] AND totalSeconds <= 1800 AND householdId = h'
		);
	});
});

describe('sortParams', () => {
	it('splits the sort and the order', () => {
		expect(sortParams('')).toEqual({});
		expect(sortParams('name:desc')).toEqual({ sort: 'name', order: 'desc' });
		expect(sortParams('createdAt')).toEqual({ sort: 'createdAt', order: undefined });
		expect(sortParams('random')).toEqual({ sort: 'random', order: undefined });
	});
});
