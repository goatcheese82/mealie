import { describe, expect, it } from 'vitest';
import {
	MAX_TEXT_BYTES,
	NO_AI,
	IMPORT_APPS,
	appName,
	availableModes,
	bulkLines,
	documentAccept,
	itemSource,
	parseApp,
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
		const off = { importTags: false, importCategories: false, useAI: false };
		for (const text of [null, '', '{nope', '[true]', '"x"', '{"importTags":"yes"}', 'null']) {
			expect(parseImportChoices(text)).toEqual(off);
		}
	});
	it('reads what the page wrote', () => {
		const choices = { importTags: true, importCategories: false, useAI: true };
		expect(parseImportChoices(JSON.stringify(choices))).toEqual(choices);
		expect(parseImportChoices('{"importTags":true,"importCategories":true,"x":1}')).toEqual({
			importTags: true,
			importCategories: true,
			useAI: false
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

function item(
	url: string,
	status: ImportItem['status'],
	error?: ImportItem['error'],
	kind: ImportItem['kind'] = 'url'
): ImportItem {
	return { id: url, kind, url, files: [], status, error, warnings: [] };
}

describe('availableModes', () => {
	it('has no AI mode on a server without a model', () => {
		expect(availableModes(NO_AI)).toEqual(['url', 'bulk', 'text', 'file', 'app']);
	});
	it('has the modes that the server can do', () => {
		expect(availableModes({ ...NO_AI, photos: true })).toEqual([
			'url',
			'bulk',
			'text',
			'file',
			'app',
			'photo'
		]);
		expect(
			availableModes({ ...NO_AI, photos: true, documents: ['pdf', 'txt'], videos: true })
		).toEqual(['url', 'bulk', 'text', 'file', 'app', 'photo', 'document', 'video']);
	});
});

describe('apps', () => {
	it('names each app once', () => {
		expect(new Set(IMPORT_APPS.map((a) => a.app)).size).toBe(IMPORT_APPS.length);
		expect(appName('cookn')).toBe("Cook'n");
		expect(appName('other')).toBe('other');
	});
	it('reads a stored app', () => {
		expect(parseApp('tandoor')).toBe('tandoor');
		for (const text of [null, undefined, '', 'nope']) expect(parseApp(text)).toBe('paprika');
	});
});

describe('documentAccept', () => {
	it('makes a list of file endings', () => {
		expect(documentAccept({ documents: ['pdf', 'docx', 'txt'] })).toBe('.pdf,.docx,.txt');
		expect(documentAccept({ documents: [] })).toBe('');
	});
});

describe('itemSource', () => {
	it('is the address for a page and a video', () => {
		expect(itemSource({ kind: 'url', url: 'https://a.example/1', files: [] })).toBe(
			'https://a.example/1'
		);
		expect(itemSource({ kind: 'video', url: 'https://v.example/1', files: [] })).toBe(
			'https://v.example/1'
		);
	});
	it('is the file names for photos and a document', () => {
		expect(itemSource({ kind: 'images', url: '', files: ['a.jpg', 'b.jpg'] })).toBe('a.jpg, b.jpg');
		expect(itemSource({ kind: 'document', url: '', files: ['soup.pdf'] })).toBe('soup.pdf');
	});
});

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
			item('https://d.example/4', 'failed', 'no_recipe'),
			item('https://v.example/5', 'failed', 'video_failed', 'video')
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
			useAI: false,
			source: '',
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
