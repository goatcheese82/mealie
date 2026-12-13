import { describe, expect, it } from 'vitest';
import { MAX_TEXT_BYTES, parseImportChoices, startURL, tooBig } from './import.js';

describe('parseImportChoices', () => {
	it('is off for nothing and for text that is not from this page', () => {
		const off = { importTags: false, importCategories: false };
		for (const text of [null, '', '{nope', '[true]', '"x"', '{"importTags":"yes"}', 'null']) {
			expect(parseImportChoices(text)).toEqual(off);
		}
	});
	it('reads what the page wrote', () => {
		const choices = { importTags: true, importCategories: false };
		expect(parseImportChoices(JSON.stringify(choices))).toEqual(choices);
		expect(parseImportChoices('{"importTags":true,"importCategories":true,"x":1}')).toEqual({
			importTags: true,
			importCategories: true
		});
	});
});

describe('startURL', () => {
	it('reads the address from the page address', () => {
		expect(startURL(new URLSearchParams('url=https%3A%2F%2Fexample.com%2Fsoup%3Fa%3D1'))).toBe(
			'https://example.com/soup?a=1'
		);
		expect(startURL(new URLSearchParams('url=%20example.com%20'))).toBe('example.com');
		expect(startURL(new URLSearchParams(''))).toBe('');
	});
	it('drops an address that is too long', () => {
		expect(startURL(new URLSearchParams({ url: 'https://example.com/' + 'a'.repeat(5000) }))).toBe(
			''
		);
	});
});

describe('tooBig', () => {
	it('counts bytes, not characters', () => {
		expect(tooBig('<html></html>')).toBe(false);
		expect(tooBig('a'.repeat(MAX_TEXT_BYTES))).toBe(false);
		expect(tooBig('a'.repeat(MAX_TEXT_BYTES + 1))).toBe(true);
		// "é" is two bytes.
		expect(tooBig('é'.repeat(MAX_TEXT_BYTES / 2))).toBe(false);
		expect(tooBig('é'.repeat(MAX_TEXT_BYTES / 2 + 1))).toBe(true);
	});
});
