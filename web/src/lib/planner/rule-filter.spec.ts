import { describe, expect, it } from 'vitest';
import { buildFilter, isEmpty, parseFilter } from './rule-filter.js';

const a = '018f0000-0000-7000-8000-00000000000a';
const b = '018f0000-0000-7000-8000-00000000000b';
const c = '018f0000-0000-7000-8000-00000000000c';

describe('buildFilter', () => {
	it('joins the parts that have ids', () => {
		expect(buildFilter({ tagIds: [a, b], categoryIds: [], toolIds: [c] })).toBe(
			`tags.id IN [${a}, ${b}] AND tools.id IN [${c}]`
		);
		expect(buildFilter({ tagIds: [], categoryIds: [a], toolIds: [] })).toBe(
			`categories.id IN [${a}]`
		);
		expect(buildFilter({ tagIds: [], categoryIds: [], toolIds: [] })).toBe('');
	});
});

describe('parseFilter', () => {
	it('reads what buildFilter made', () => {
		for (const parts of [
			{ tagIds: [a, b], categoryIds: [c], toolIds: [] },
			{ tagIds: [], categoryIds: [], toolIds: [a] },
			{ tagIds: [c], categoryIds: [b], toolIds: [a] }
		]) {
			expect(parseFilter(buildFilter(parts))).toEqual(parts);
		}
		expect(parseFilter(`  tags.id IN [${a.toUpperCase()}] `)).toEqual({
			tagIds: [a],
			categoryIds: [],
			toolIds: []
		});
	});
	it('leaves a filter in another shape as text', () => {
		for (const text of [
			'',
			'name LIKE "%soup%"',
			`tags.id CONTAINS ALL [${a}, ${b}]`,
			`tags.id IN [${a}] OR tools.id IN [${b}]`,
			`tags.id IN [${a}] AND tags.id IN [${b}]`,
			`tags.id IN [${a}] AND totalSeconds <= 1800`,
			`(tags.id IN [${a}])`,
			'tags.id IN [dinner]',
			`foods.id IN [${a}]`
		]) {
			expect(parseFilter(text)).toBeUndefined();
		}
	});
});

describe('isEmpty', () => {
	it('is true without ids', () => {
		expect(isEmpty({ tagIds: [], categoryIds: [], toolIds: [] })).toBe(true);
		expect(isEmpty({ tagIds: [], categoryIds: [a], toolIds: [] })).toBe(false);
	});
});
