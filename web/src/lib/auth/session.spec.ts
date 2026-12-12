import { describe, expect, it } from 'vitest';
import { safeNext } from './session.svelte';

describe('safeNext', () => {
	it('keeps local paths', () => expect(safeNext('/household')).toBe('/household'));
	it('drops other sites', () => {
		expect(safeNext('//evil.example')).toBe('/');
		expect(safeNext('https://evil.example')).toBe('/');
	});
	it('defaults to home', () => expect(safeNext(null)).toBe('/'));
});
