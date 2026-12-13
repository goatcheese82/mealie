import { describe, expect, it } from 'vitest';
import { filterExpression, idsParam, sortParams } from './list-filter.js';

const none = { tagIds: [], categoryIds: [], toolIds: [], maxMinutes: 0, householdId: '' };

describe('filterExpression', () => {
	it('is undefined when nothing is chosen', () => {
		expect(filterExpression(none)).toBeUndefined();
	});
	it('joins the choices with AND', () => {
		expect(
			filterExpression({
				tagIds: ['a', 'b'],
				categoryIds: ['c'],
				toolIds: ['t', 'u'],
				maxMinutes: 30,
				householdId: 'h'
			})
		).toBe(
			'tags.id CONTAINS ALL [a, b] AND categories.id IN [c] AND tools.id CONTAINS ALL [t, u] AND totalSeconds <= 1800 AND householdId = h'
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

describe('idsParam', () => {
	const a = '01a26cb2-6a00-70e8-8535-14cfe180e135';
	const b = '01a26cb2-6a0e-712f-977d-103b7aa695e6';
	it('reads each id one time', () => {
		const params = new URLSearchParams(`tag=${a}&tag=${b}&tag=${a}&tool=${b}`);
		expect(idsParam(params, 'tag')).toEqual([a, b]);
		expect(idsParam(params, 'tool')).toEqual([b]);
		expect(idsParam(params, 'category')).toEqual([]);
	});
	it('drops text that is not an id', () => {
		// Text from the address must not get into the filter expression.
		const params = new URLSearchParams({ tag: `${a}] OR name LIKE "%"` });
		params.append('tag', 'quick');
		params.append('tag', b);
		expect(idsParam(params, 'tag')).toEqual([b]);
	});
});
