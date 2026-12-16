import { describe, expect, it } from 'vitest';
import { isDark, nextThemeChoice, parseThemeChoice } from './theme.js';

describe('parseThemeChoice', () => {
	it('keeps a stored choice', () => {
		expect(parseThemeChoice('light')).toBe('light');
		expect(parseThemeChoice('dark')).toBe('dark');
		expect(parseThemeChoice('system')).toBe('system');
	});

	it('falls back to the device for a missing or unknown value', () => {
		expect(parseThemeChoice(null)).toBe('system');
		expect(parseThemeChoice(undefined)).toBe('system');
		expect(parseThemeChoice('sepia')).toBe('system');
	});
});

describe('isDark', () => {
	it('follows the device only for "system"', () => {
		expect(isDark('system', true)).toBe(true);
		expect(isDark('system', false)).toBe(false);
	});

	it('lets a fixed choice win over the device', () => {
		expect(isDark('light', true)).toBe(false);
		expect(isDark('dark', false)).toBe(true);
	});
});

describe('nextThemeChoice', () => {
	it('steps through the three choices and starts again', () => {
		expect(nextThemeChoice('system')).toBe('light');
		expect(nextThemeChoice('light')).toBe('dark');
		expect(nextThemeChoice('dark')).toBe('system');
	});
});
