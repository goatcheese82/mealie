import { describe, expect, it } from 'vitest';
import {
	active,
	batchCount,
	choices,
	chosenCount,
	chunks,
	lineText,
	planRecipes,
	recipeBodies,
	type RecipeLine,
	type RecipeLines
} from './recipes.js';

const cup = {
	id: 'u1',
	name: 'cup',
	pluralName: 'cups',
	abbreviation: '',
	pluralAbbreviation: '',
	useAbbreviation: false,
	fraction: true
};
const line = (id: string, rest: Partial<RecipeLine> = {}): RecipeLine => ({
	id,
	quantity: 0,
	note: '',
	onHand: false,
	...rest
});
const recipe = (id: string, name: string) => ({ id, name }) as RecipeLines['recipe'];
const milk = { id: 'f1', name: 'milk', pluralName: '' };
const salt = { id: 'f2', name: 'salt', pluralName: '' };

describe('planRecipes', () => {
	it('adds the batches of the entries of one recipe', () => {
		const soup = recipe('r1', 'Soup');
		const pie = recipe('r2', 'Pie');
		expect(
			planRecipes([
				{ recipe: soup, recipeScale: 1 },
				{ recipeScale: 1 },
				{ recipe: pie, recipeScale: 0.5 },
				{ recipe: soup, recipeScale: 2 }
			])
		).toEqual({
			recipes: [
				{ recipeId: 'r1', scale: 3 },
				{ recipeId: 'r2', scale: 0.5 }
			],
			without: 1
		});
	});

	it('has no recipes for an empty week', () => {
		expect(planRecipes([])).toEqual({ recipes: [], without: 0 });
	});
});

describe('lineText', () => {
	it('shows a food with its amount for the batches', () => {
		expect(lineText(line('a', { quantity: 1, unit: cup, food: milk, note: 'whole' }), 2)).toBe(
			'2 cups milk, whole'
		);
	});

	it('uses the note as the name when there is no food', () => {
		expect(lineText(line('a', { quantity: 2, note: 'paper towels' }))).toBe('2 paper towels');
		expect(lineText(line('a', { note: 'a little love' }), 3)).toBe('a little love');
	});

	it('shows the name of a recipe that is a line', () => {
		expect(
			lineText(line('a', { quantity: 2, recipe: { id: 'r9', name: 'Stock', slug: 'stock' } }))
		).toBe('2 Stock');
	});
});

describe('batchCount', () => {
	it('reads numbers above 0', () => {
		expect(batchCount('2')).toBe(2);
		expect(batchCount(' 1.5 ')).toBe(1.5);
		expect(batchCount('0,5')).toBe(0.5);
	});

	it('refuses other text', () => {
		for (const text of ['', ' ', '0', '-1', 'two', '1001']) {
			expect(batchCount(text), text).toBeUndefined();
		}
	});
});

describe('choices', () => {
	const found: RecipeLines[] = [
		{
			recipe: recipe('r1', 'Soup'),
			lines: [line('a', { food: milk }), line('b', { food: salt, onHand: true })]
		},
		{ recipe: recipe('r2', 'Water'), lines: [] }
	];

	it('leaves the foods on hand out, and a recipe without lines', () => {
		const list = choices(found, [{ recipeId: 'r1', scale: 2.5 }]);
		expect(list.map((c) => [c.recipe.name, c.on, c.batches, c.chosen])).toEqual([
			['Soup', true, '2.5', { a: true, b: false }],
			['Water', false, '1', {}]
		]);
		expect(chosenCount(list[0])).toBe(1);
		expect(active(list).map((c) => c.recipe.name)).toEqual(['Soup']);
	});

	it('makes the request with the chosen lines', () => {
		const list = choices(found, [{ recipeId: 'r1', scale: 2 }]);
		list[0].chosen.b = true;
		expect(recipeBodies(list)).toEqual([
			{ recipes: [{ recipeId: 'r1', scale: 2, ingredientIds: ['a', 'b'] }] }
		]);
	});

	it('leaves out a recipe that is off or has no chosen line', () => {
		const list = choices(found, []);
		list[0].on = false;
		expect(recipeBodies(list)).toEqual([]);
		list[0].on = true;
		list[0].chosen.a = false;
		expect(recipeBodies(list)).toEqual([]);
	});

	it('makes more requests for many recipes', () => {
		const many = Array.from({ length: 51 }, (_, i) => ({
			recipe: recipe(`r${i}`, `Recipe ${i}`),
			lines: [line(`l${i}`, { food: milk })]
		}));
		const bodies = recipeBodies(choices(many, []));
		expect(bodies.map((b) => b.recipes.length)).toEqual([50, 1]);
	});
});

describe('chunks', () => {
	it('cuts a list in parts', () => {
		expect(chunks([1, 2, 3, 4, 5], 2)).toEqual([[1, 2], [3, 4], [5]]);
		expect(chunks([], 2)).toEqual([]);
	});
});
