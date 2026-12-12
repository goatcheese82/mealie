import { describe, expect, it } from 'vitest';
import { ingredientParts, ingredientText } from './ingredient-text.js';

const cup = {
	name: 'cup',
	pluralName: 'cups',
	abbreviation: 'c',
	pluralAbbreviation: '',
	useAbbreviation: false,
	fraction: true
};
const gram = {
	name: 'gram',
	pluralName: 'grams',
	abbreviation: 'g',
	pluralAbbreviation: '',
	useAbbreviation: true,
	fraction: false
};
const onion = { name: 'onion', pluralName: 'onions' };

describe('ingredientText', () => {
	it('joins quantity, unit, food and note', () => {
		expect(
			ingredientText({
				quantity: 1.5,
				unit: cup,
				food: { name: 'flour', pluralName: '' },
				note: 'sifted'
			})
		).toBe('1 ½ cups flour, sifted');
	});
	it('makes the unit plural above one only', () => {
		expect(ingredientText({ quantity: 1, unit: cup, food: onion })).toBe('1 cup onion');
		expect(ingredientText({ quantity: 0.5, unit: cup, food: onion })).toBe('½ cup onion');
		expect(ingredientText({ quantity: 2, unit: cup, food: onion })).toBe('2 cups onion');
	});
	it('makes the food plural when there is no unit', () => {
		expect(ingredientText({ quantity: 1, food: onion })).toBe('1 onion');
		expect(ingredientText({ quantity: 3, food: onion })).toBe('3 onions');
		expect(ingredientText({ food: onion })).toBe('onions');
		expect(ingredientText({ quantity: 3, food: { name: 'garlic', pluralName: '' } })).toBe(
			'3 garlic'
		);
	});
	it('uses the abbreviation and decimals when the unit asks for them', () => {
		expect(ingredientText({ quantity: 250, unit: gram, food: onion })).toBe('250 g onion');
		expect(ingredientText({ quantity: 0.5, unit: gram, food: onion })).toBe('0.5 g onion');
	});
	it('leaves out a unit that has no quantity', () => {
		expect(ingredientText({ unit: cup, food: onion })).toBe('onions');
	});
	it('scales the quantity', () => {
		expect(ingredientText({ quantity: 1, unit: cup, food: onion }, 2)).toBe('2 cups onion');
		expect(ingredientText({ quantity: 1, food: onion }, 3)).toBe('3 onions');
		expect(ingredientText({ quantity: 3, unit: cup, food: onion }, 0.5)).toBe('1 ½ cups onion');
	});
	it('shows a note alone', () => {
		expect(ingredientText({ note: 'a pinch of saffron' })).toBe('a pinch of saffron');
		expect(ingredientText({})).toBe('');
	});
	it('names a recipe used as an ingredient', () => {
		expect(ingredientText({ quantity: 2, unit: cup, recipe: { name: 'Stock' } })).toBe(
			'2 cups Stock'
		);
	});
});

describe('ingredientParts', () => {
	it('returns each part', () => {
		expect(ingredientParts({ quantity: 2, unit: cup, food: onion, note: 'diced' })).toEqual({
			quantity: '2',
			unit: 'cups',
			name: 'onion',
			note: 'diced'
		});
	});
});
