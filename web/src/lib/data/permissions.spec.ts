import { describe, expect, it } from 'vitest';
import { splitList } from './permissions';

describe('splitList', () => {
	it('trims and drops empty entries', () => {
		expect(splitList(' a, b ,, c ')).toEqual(['a', 'b', 'c']);
		expect(splitList('')).toEqual([]);
	});
});
