import { describe, expect, it } from 'vitest';
import { initials } from './initials.js';

describe('initials', () => {
	it('uses the first and the last word of the full name', () => {
		expect(initials('Ben Smith', 'ben')).toBe('BS');
		expect(initials('  ana maria de souza ', 'ana')).toBe('AS');
	});

	it('uses one letter for a name of one word', () => {
		expect(initials('Ben', 'goat')).toBe('B');
	});

	it('uses the username when there is no full name', () => {
		expect(initials('', 'goatcheese')).toBe('G');
		expect(initials(undefined, 'goatcheese')).toBe('G');
	});

	it('keeps a letter that is more than one code unit whole', () => {
		expect(initials('𝒜da', 'ada')).toBe('𝒜');
	});

	it('is empty when nothing is known', () => {
		expect(initials(undefined, undefined)).toBe('');
	});
});
