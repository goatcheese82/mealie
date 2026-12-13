import { describe, expect, it } from 'vitest';
import {
	MAX_TEXT_BYTES,
	bulkLines,
	parseBatchEvent,
	parseImportChoices,
	retryText,
	settled,
	startURL,
	tooBig,
	type ImportBatch,
	type ImportItem
} from './import.js';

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

function item(url: string, status: ImportItem['status'], error?: ImportItem['error']): ImportItem {
	return { id: url, url, status, error, warnings: [] };
}

describe('bulkLines', () => {
	it('gives the lines that have text', () => {
		expect(bulkLines(' https://a.example/1 \r\n\n\thttps://b.example/2\n   \n')).toEqual([
			'https://a.example/1',
			'https://b.example/2'
		]);
		expect(bulkLines('')).toEqual([]);
		expect(bulkLines(' \n ')).toEqual([]);
	});
});

describe('settled', () => {
	it('adds the saved and the failed addresses', () => {
		expect(settled({ done: 3, failed: 2 })).toBe(5);
		expect(settled({ done: 0, failed: 0 })).toBe(0);
	});
});

describe('retryText', () => {
	it('has the failed addresses, without the lines that are not an address', () => {
		const items = [
			item('https://a.example/1', 'done'),
			item('https://b.example/2', 'failed', 'fetch_failed'),
			item('soup', 'failed', 'bad_url'),
			item('https://c.example/3', 'pending'),
			item('https://d.example/4', 'failed', 'no_recipe')
		];
		expect(retryText({ items })).toBe('https://b.example/2\nhttps://d.example/4');
		expect(retryText({ items: [] })).toBe('');
	});
});

describe('parseBatchEvent', () => {
	it('reads a batch', () => {
		const batch: ImportBatch = {
			id: 'b1',
			createdAt: '2026-01-01T00:00:00Z',
			total: 1,
			done: 1,
			failed: 0,
			finished: true,
			importTags: false,
			importCategories: false,
			items: [item('https://a.example/1', 'done')]
		};
		expect(parseBatchEvent(JSON.stringify(batch))).toEqual(batch);
	});
	it('refuses data that is not a batch', () => {
		for (const data of [
			undefined,
			7,
			'',
			'{nope',
			'null',
			'[]',
			'{"id":1,"items":[]}',
			'{"id":"b"}'
		]) {
			expect(parseBatchEvent(data)).toBeUndefined();
		}
	});
});
