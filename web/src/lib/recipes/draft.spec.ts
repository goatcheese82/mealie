import { describe, expect, it } from 'vitest';
import {
	blankIngredient,
	blankRecipe,
	blankStep,
	invalidField,
	recipeBody,
	recipeDraft,
	splitLines,
	type Recipe
} from './draft.js';

const saved: Recipe = {
	id: 'r1',
	name: 'Tomato Soup',
	slug: 'tomato-soup',
	description: 'Warm.',
	householdId: 'h1',
	ownerId: 'u1',
	prepTime: '15 minutes',
	performTime: '',
	totalTime: 'overnight',
	prepSeconds: 900,
	totalSeconds: 28800,
	servings: 4,
	yieldQuantity: 0,
	yieldText: '',
	sourceUrl: 'https://example.com',
	tags: [{ id: 't1', name: 'Dinner', slug: 'dinner' }],
	categories: [],
	tools: [],
	createdAt: '2026-01-01T00:00:00Z',
	updatedAt: '2026-01-01T00:00:00Z',
	nutrition: { calories: '250 kcal' },
	extras: { imported: true },
	settings: {
		public: true,
		showNutrition: true,
		showAssets: false,
		landscapeView: false,
		disableComments: false,
		locked: false
	},
	ingredients: [
		{
			id: 'i1',
			title: '',
			quantity: 0.5,
			unit: {
				id: 'un1',
				name: 'cup',
				pluralName: 'cups',
				abbreviation: 'c',
				pluralAbbreviation: '',
				useAbbreviation: false,
				fraction: true
			},
			food: {
				id: 'f1',
				name: 'flour',
				pluralName: '',
				substitutions: [{ note: 'any plain flour' }]
			},
			note: 'sifted',
			originalText: '1/2 cup flour, sifted',
			substitutions: [
				{ food: { id: 'f2', name: 'rice flour', pluralName: '' }, note: 'for gluten-free' }
			]
		},
		{ id: 'i2', title: '', note: 'salt', originalText: '', substitutions: [] }
	],
	instructions: [{ id: 's1', title: '', summary: '', text: 'Stir.', ingredientIds: ['i1', 'i2'] }],
	notes: [{ id: 'n1', title: 'Tip', text: 'Freezes well.' }],
	assets: [],
	canEdit: true,
	canDelete: true
};

describe('recipeDraft and recipeBody', () => {
	it('send a saved recipe back as it was', () => {
		const body = recipeBody(recipeDraft(saved), saved);
		expect(body).toMatchObject({
			name: 'Tomato Soup',
			prepTime: '15 minutes',
			prepSeconds: 900,
			totalTime: 'overnight',
			totalSeconds: 28800,
			servings: 4,
			yieldQuantity: 0,
			nutrition: { calories: '250 kcal' },
			extras: { imported: true },
			tagIds: ['t1'],
			notes: [{ title: 'Tip', text: 'Freezes well.' }]
		});
		expect(body.ingredients).toEqual([
			{
				id: 'i1',
				title: '',
				quantity: 0.5,
				unitId: 'un1',
				foodId: 'f1',
				note: 'sifted',
				originalText: '1/2 cup flour, sifted',
				recipeId: undefined,
				// The food's own substitutions are not sent with the line.
				substitutions: [{ foodId: 'f2', note: 'for gluten-free' }]
			},
			{
				id: 'i2',
				title: '',
				quantity: undefined,
				unitId: undefined,
				foodId: undefined,
				note: 'salt',
				originalText: '',
				recipeId: undefined,
				substitutions: []
			}
		]);
		expect(body.instructions?.[0]).toMatchObject({ id: 's1', ingredientIds: ['i1', 'i2'] });
	});

	it('lets the server read a time whose text changed', () => {
		const draft = recipeDraft(saved);
		draft.totalTime = '2 hours';
		const body = recipeBody(draft, saved);
		expect(body.totalSeconds).toBeUndefined();
		expect(body.prepSeconds).toBe(900);
	});

	it('drops empty rows and links to them', () => {
		const draft = recipeDraft(saved);
		draft.ingredients[1].note = ' ';
		draft.ingredients.push(blankIngredient());
		draft.steps.push(blankStep('  '));
		draft.notes.push({ key: 'x', title: '', text: '' });
		const body = recipeBody(draft, saved);
		expect(body.ingredients).toHaveLength(1);
		expect(body.instructions).toHaveLength(1);
		expect(body.instructions?.[0].ingredientIds).toEqual(['i1']);
		expect(body.notes).toHaveLength(1);
	});

	it('gives a new step no id and a new ingredient a temporary one', () => {
		const draft = blankRecipe();
		draft.name = ' Toast ';
		const bread = blankIngredient('2 slices of bread');
		draft.ingredients.push(bread);
		draft.steps.push({ ...blankStep('Toast the bread.'), ingredientKeys: [bread.key] });
		const body = recipeBody(draft);
		expect(body.name).toBe('Toast');
		expect(body.ingredients?.[0]).toMatchObject({
			id: bread.key,
			note: '2 slices of bread',
			originalText: '2 slices of bread'
		});
		expect(body.instructions?.[0].id).toBeUndefined();
		expect(body.instructions?.[0].ingredientIds).toEqual([bread.key]);
		expect(body.extras).toEqual({});
	});
});

describe('invalidField', () => {
	it('finds the first field that cannot be saved', () => {
		const draft = blankRecipe();
		expect(invalidField(draft)).toBe('name');
		draft.name = 'Toast';
		expect(invalidField(draft)).toBeUndefined();
		draft.servings = 'a few';
		expect(invalidField(draft)).toBe('servings');
		draft.servings = '2';
		draft.ingredients.push({ ...blankIngredient(), quantity: 'some' });
		expect(invalidField(draft)).toBe('quantity');
	});
});

describe('splitLines', () => {
	it('removes list markers and empty lines', () => {
		expect(
			splitLines('- 2 eggs\n\n* 1 cup milk\n3. Stir well\n  • salt\n1 1/2 cups flour')
		).toEqual(['2 eggs', '1 cup milk', 'Stir well', 'salt', '1 1/2 cups flour']);
	});
});
