import { describe, expect, it } from 'vitest';
import { formatBytes, householdsOf, isPublicBaseUrl } from './format.js';

describe('formatBytes', () => {
	it('picks the unit', () => {
		expect(formatBytes(0)).toBe('0 B');
		expect(formatBytes(1023)).toBe('1,023 B');
		expect(formatBytes(1536)).toBe('1.5 KB');
		expect(formatBytes(5 * 1024 * 1024)).toBe('5 MB');
		expect(formatBytes(150 * 1024 * 1024)).toBe('150 MB');
		expect(formatBytes(3 * 1024 ** 4)).toBe('3 TB');
		expect(formatBytes(-5)).toBe('0 B');
	});
});

describe('isPublicBaseUrl', () => {
	it('knows localhost', () => {
		expect(isPublicBaseUrl('http://localhost:9000')).toBe(false);
		expect(isPublicBaseUrl('http://127.0.0.1:9000')).toBe(false);
		expect(isPublicBaseUrl('https://mealie.home.example')).toBe(true);
		expect(isPublicBaseUrl('not an address')).toBe(false);
	});
});

describe('householdsOf', () => {
	it('keeps the households of a group, by name', () => {
		const all = [
			{ name: 'Smiths', group: { id: 'g1' } },
			{ name: 'Team', group: { id: 'g2' } },
			{ name: 'Annex', group: { id: 'g1' } }
		];
		expect(householdsOf(all, 'g1').map((h) => h.name)).toEqual(['Annex', 'Smiths']);
		expect(householdsOf(all, 'g3')).toEqual([]);
	});
});
