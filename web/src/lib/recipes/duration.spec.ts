import { describe, expect, it } from 'vitest';
import { formatDuration, timeText } from './duration.js';

describe('formatDuration', () => {
	it('writes hours and minutes', () => {
		expect(formatDuration(3900, 'en-US')).toBe('1 hr 5 min');
		expect(formatDuration(1200, 'en-US')).toBe('20 min');
		expect(formatDuration(7200, 'en-US')).toBe('2 hr');
		expect(formatDuration(93600, 'en-US')).toBe('1 day 2 hr');
	});
	it('writes seconds below one minute', () => {
		expect(formatDuration(45, 'en-US')).toBe('45 sec');
	});
});

describe('timeText', () => {
	it('prefers the text the cook wrote', () => {
		expect(timeText('overnight', 28800, 'en-US')).toBe('overnight');
		expect(timeText('', 1200, 'en-US')).toBe('20 min');
		expect(timeText('', undefined, 'en-US')).toBe('');
	});
});
