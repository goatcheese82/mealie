import { describe, expect, it } from 'vitest';
import { formatQuantity, parseQuantity, quantityInput, toFraction } from './quantity.js';

describe('toFraction', () => {
	it('finds simple fractions', () => {
		expect(toFraction(0.5)).toEqual([0, 1, 2]);
		expect(toFraction(1.75)).toEqual([1, 3, 4]);
		expect(toFraction(1 / 3)).toEqual([0, 1, 3]);
		expect(toFraction(2)).toEqual([2, 0, 1]);
	});
	it('rounds up to the next whole number', () => {
		expect(toFraction(1.99)).toEqual([2, 0, 1]);
	});
});

describe('formatQuantity', () => {
	it('uses fraction characters', () => {
		expect(formatQuantity(0.5, true)).toBe('½');
		expect(formatQuantity(1.5, true)).toBe('1 ½');
		expect(formatQuantity(2 / 3, true)).toBe('⅔');
		expect(formatQuantity(3, true)).toBe('3');
	});
	it('writes other fractions with a slash', () => {
		expect(formatQuantity(0.3, true)).toBe('3/10');
		expect(formatQuantity(2 + 1 / 7, true)).toBe('2 1/7');
	});
	it('marks very small amounts', () => {
		expect(formatQuantity(0.01, true)).toBe('< 1/10');
		expect(formatQuantity(0.0001, false)).toBe('< 0.001');
	});
	it('writes decimals with three digits', () => {
		expect(formatQuantity(1.5, false)).toBe('1.5');
		expect(formatQuantity(0.3333333, false)).toBe('0.333');
		expect(formatQuantity(250, false)).toBe('250');
	});
	it('gives nothing for zero', () => {
		expect(formatQuantity(0, true)).toBe('');
		expect(formatQuantity(0, false)).toBe('');
	});
});

describe('parseQuantity', () => {
	it('reads the ways a cook writes a quantity', () => {
		expect(parseQuantity('2')).toBe(2);
		expect(parseQuantity(' 1.5 ')).toBe(1.5);
		expect(parseQuantity('1,5')).toBe(1.5);
		expect(parseQuantity('1/2')).toBe(0.5);
		expect(parseQuantity('1 1/2')).toBe(1.5);
		expect(parseQuantity('1½')).toBe(1.5);
		expect(parseQuantity('¾')).toBe(0.75);
	});
	it('gives undefined for nothing and NaN for text', () => {
		expect(parseQuantity('  ')).toBeUndefined();
		expect(parseQuantity('a few')).toBeNaN();
		expect(parseQuantity('1/0')).toBeNaN();
		expect(parseQuantity('-1')).toBeNaN();
	});
});

describe('quantityInput', () => {
	it('round-trips with parseQuantity', () => {
		expect(quantityInput(1.5)).toBe('1.5');
		expect(quantityInput(1 / 3)).toBe('0.333333');
		expect(quantityInput(undefined)).toBe('');
		expect(quantityInput(0)).toBe('');
	});
});
