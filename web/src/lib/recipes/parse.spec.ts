import { describe, expect, it } from 'vitest';
import { blankIngredient, type IngredientFood, type IngredientUnit } from './draft.js';
import {
	applyParsed,
	fillMissing,
	isTextOnly,
	parsedNote,
	startsWithQuantity,
	type ParsedLine
} from './parse.js';

const cup: IngredientUnit = {
	id: 'u1',
	name: 'cup',
	pluralName: 'cups',
	abbreviation: 'c',
	pluralAbbreviation: '',
	useAbbreviation: false,
	fraction: true
};
const flour: IngredientFood = { id: 'f1', name: 'flour', pluralName: '', substitutions: [] };
const oil: IngredientFood = { id: 'f2', name: 'olive oil', pluralName: '', substitutions: [] };

function parsed(over: Partial<ParsedLine>): ParsedLine {
	return {
		input: '',
		unitText: '',
		unitName: '',
		unitPluralName: '',
		foodText: '',
		note: '',
		substitutions: [],
		...over
	};
}

describe('isTextOnly', () => {
	it('is true for a line with only a note', () => {
		expect(isTextOnly(blankIngredient('2 cups flour'))).toBe(true);
		expect(isTextOnly({ note: '2 cups flour', quantity: 0 })).toBe(true);
	});

	it('is false for an empty line and for a line with a part', () => {
		expect(isTextOnly(blankIngredient())).toBe(false);
		expect(isTextOnly({ ...blankIngredient('flour'), quantity: '2' })).toBe(false);
		expect(isTextOnly({ ...blankIngredient('sifted'), food: flour })).toBe(false);
		expect(isTextOnly({ ...blankIngredient('cups'), unit: cup })).toBe(false);
		expect(isTextOnly({ ...blankIngredient('x'), recipe: { id: 'r', name: 'Dough' } })).toBe(false);
		expect(isTextOnly({ note: 'flour', quantity: 2 })).toBe(false);
	});
});

describe('startsWithQuantity', () => {
	it('is true for text that starts with a number', () => {
		for (const note of ['2 cups flour', '½ tsp salt', '• 1 egg', ' 500g rice', '- 1/2 onion'])
			expect(startsWithQuantity({ note }), note).toBe(true);
	});

	it('is false for other text and for a line with a part', () => {
		for (const note of ['salt, to taste', 'a pinch of salt', 'juice of 1 lemon', ''])
			expect(startsWithQuantity({ note }), note).toBe(false);
		expect(startsWithQuantity({ note: '2 cups', food: flour })).toBe(false);
	});
});

describe('applyParsed', () => {
	it('fills the line and keeps the text that the cook wrote', () => {
		const before = blankIngredient('2 cups flour, sifted');
		const { ing, row } = applyParsed(
			before,
			parsed({
				input: '2 cups flour, sifted',
				quantity: 2,
				unit: cup,
				unitText: 'cups',
				unitName: 'cup',
				food: flour,
				foodText: 'flour',
				note: 'sifted'
			})
		);
		expect(ing).toMatchObject({ quantity: '2', unit: cup, food: flour, note: 'sifted' });
		expect(ing.originalText).toBe('2 cups flour, sifted');
		expect(ing.key).toBe(before.key);
		expect(row.before).toEqual(before);
		expect(row.held).toBeUndefined();
	});

	it('adds the alternatives in the line as substitutions', () => {
		const { ing } = applyParsed(
			blankIngredient('1 cup stock or broth'),
			parsed({
				input: '1 cup stock or broth',
				quantity: 1,
				foodText: 'stock',
				substitutions: [{ food: { id: 'f3', name: 'broth', pluralName: '' }, note: '' }]
			})
		);
		expect(ing.substitutions).toHaveLength(1);
		expect(ing.substitutions[0]).toMatchObject({ note: '' });
		expect(ing.substitutions[0].food?.id).toBe('f3');
	});

	it('sets the original text when the line has none', () => {
		const { ing } = applyParsed(
			{ ...blankIngredient('3 eggs'), originalText: '' },
			parsed({ input: '3 eggs', quantity: 3, foodText: 'eggs' })
		);
		expect(ing.originalText).toBe('3 eggs');
	});

	it('keeps the text of a food that the group does not have in the note', () => {
		const { ing } = applyParsed(
			blankIngredient('2 cups almond flour, sifted'),
			parsed({ quantity: 2, unit: cup, unitText: 'cups', foodText: 'almond flour', note: 'sifted' })
		);
		expect(ing).toMatchObject({
			quantity: '2',
			unit: cup,
			food: null,
			note: 'almond flour, sifted'
		});
	});

	it('holds the food back when the group does not have the unit', () => {
		const { ing, row } = applyParsed(
			blankIngredient('3 glugs olive oil'),
			parsed({ quantity: 3, unitText: 'glugs', unitName: 'glug', food: oil, foodText: 'olive oil' })
		);
		expect(ing).toMatchObject({ quantity: '3', unit: null, food: null, note: 'glugs olive oil' });
		expect(row.held).toEqual(oil);
	});

	it('leaves the quantity empty when the line has none', () => {
		const { ing } = applyParsed(
			blankIngredient('salt, to taste'),
			parsed({ food: flour, foodText: 'salt', note: 'to taste' })
		);
		expect(ing.quantity).toBe('');
	});
});

describe('fillMissing', () => {
	const glug: IngredientUnit = { ...cup, id: 'u2', name: 'glug', pluralName: 'glugs' };

	it('gives the line the unit and the food that was held back', () => {
		const start = applyParsed(
			blankIngredient('3 glugs olive oil, good'),
			parsed({
				quantity: 3,
				unitText: 'glugs',
				unitName: 'glug',
				food: oil,
				foodText: 'olive oil',
				note: 'good'
			})
		);
		const { ing, row } = fillMissing(start.ing, start.row, { unit: glug });
		expect(ing).toMatchObject({ quantity: '3', unit: glug, food: oil, note: 'good' });
		expect(row.held).toBeUndefined();
	});

	it('takes the text of the food out of the note', () => {
		const start = applyParsed(
			blankIngredient('2 cups almond flour, sifted'),
			parsed({ quantity: 2, unit: cup, unitText: 'cups', foodText: 'almond flour', note: 'sifted' })
		);
		const almond: IngredientFood = { ...flour, id: 'f3', name: 'almond flour' };
		expect(fillMissing(start.ing, start.row, { food: almond }).ing).toMatchObject({
			food: almond,
			note: 'sifted'
		});
	});

	it('fills the unit first and then the food', () => {
		const start = applyParsed(
			blankIngredient('3 glugs truffle oil'),
			parsed({ quantity: 3, unitText: 'glugs', unitName: 'glug', foodText: 'truffle oil' })
		);
		const one = fillMissing(start.ing, start.row, { unit: glug });
		expect(one.ing).toMatchObject({ unit: glug, food: null, note: 'truffle oil' });
		const truffle: IngredientFood = { ...flour, id: 'f4', name: 'truffle oil' };
		const two = fillMissing(one.ing, one.row, { food: truffle });
		expect(two.ing).toMatchObject({ unit: glug, food: truffle, note: '' });
	});

	it('does not change a note that the cook changed', () => {
		const start = applyParsed(
			blankIngredient('2 cups almond flour'),
			parsed({ quantity: 2, unit: cup, unitText: 'cups', foodText: 'almond flour' })
		);
		const edited = { ...start.ing, note: 'blanched' };
		expect(fillMissing(edited, start.row, { food: flour }).ing.note).toBe('blanched');
	});

	it('does not put the held food over a food that the cook selected', () => {
		const start = applyParsed(
			blankIngredient('3 glugs olive oil'),
			parsed({ quantity: 3, unitText: 'glugs', unitName: 'glug', food: oil, foodText: 'olive oil' })
		);
		const picked = fillMissing(start.ing, start.row, { food: flour });
		expect(picked.ing).toMatchObject({ food: flour, note: 'glugs' });
		expect(fillMissing(picked.ing, picked.row, { unit: glug }).ing).toMatchObject({
			unit: glug,
			food: flour,
			note: ''
		});
	});
});

describe('parsedNote', () => {
	it('joins the parts that are not empty', () => {
		expect(parsedNote(parsed({ note: 'chopped' }))).toBe('chopped');
		expect(parsedNote(parsed({ unitText: 'glugs', foodText: 'oil', note: 'good' }))).toBe(
			'glugs oil, good'
		);
		expect(
			parsedNote(parsed({ unit: cup, unitText: 'cups', food: flour, foodText: 'flour' }))
		).toBe('');
	});
});
