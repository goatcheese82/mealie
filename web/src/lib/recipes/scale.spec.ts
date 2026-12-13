import { describe, expect, it } from 'vitest';
import { stepScale } from './scale.js';

describe('stepScale', () => {
	it('moves one serving at a time', () => {
		expect(stepScale(1, 4, 1)).toBe(1.25);
		expect(stepScale(1.25, 4, -1)).toBe(1);
		expect(stepScale(0.25, 4, -1)).toBe(0.25);
	});
	it('moves half a batch at a time without servings', () => {
		expect(stepScale(1, 0, 1)).toBe(1.5);
		expect(stepScale(1, 0, -1)).toBe(0.5);
		expect(stepScale(0.5, 0, -1)).toBe(0.5);
	});
});
