import { describe, expect, it } from 'vitest';
import { exportHref, keepAll, settingsChange } from './bulk.js';

describe('settingsChange', () => {
	it('has only the settings to change', () => {
		expect(settingsChange(keepAll())).toEqual({});
		expect(settingsChange({ ...keepAll(), public: 'off', locked: 'on' })).toEqual({
			public: false,
			locked: true
		});
	});
});

describe('exportHref', () => {
	it('repeats the id parameter', () => {
		expect(exportHref(['a', 'b'])).toBe('/api/v1/recipes/bulk/export?ids=a&ids=b');
	});
});
