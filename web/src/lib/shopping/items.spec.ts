import { describe, expect, it } from 'vitest';
import type { ParsedLine } from '#lib/recipes/parse.js';
import {
	activeRecipes,
	batchText,
	checkedItems,
	itemBody,
	itemText,
	listText,
	movedIds,
	openGroups,
	parsedItem,
	recipeNames,
	type ShoppingItem,
	type ShoppingList
} from './items.js';

const cup = {
	id: 'u1',
	name: 'cup',
	pluralName: 'cups',
	abbreviation: 'c',
	pluralAbbreviation: '',
	useAbbreviation: false,
	fraction: true
};

function item(id: string, over: Partial<ShoppingItem> = {}): ShoppingItem {
	return {
		id,
		position: 0,
		checked: false,
		quantity: 0,
		note: '',
		recipes: [],
		createdAt: '2026-12-14T10:00:00Z',
		updatedAt: '2026-12-14T10:00:00Z',
		...over
	};
}

function list(items: ShoppingItem[], over: Partial<ShoppingList> = {}): ShoppingList {
	return {
		id: 'l1',
		name: 'Market',
		items,
		recipes: [],
		labels: [
			{ id: 'produce', name: 'Produce', color: '#00aa00' },
			{ id: 'dairy', name: 'Dairy', color: '#0000aa' }
		],
		createdAt: '2026-12-14T10:00:00Z',
		updatedAt: '2026-12-14T10:00:00Z',
		...over
	};
}

const milk = { id: 'f1', name: 'milk', pluralName: '' };
const onion = { id: 'f2', name: 'onion', pluralName: 'onions' };

describe('itemText', () => {
	it('writes the amount, the unit, the food and the note', () => {
		expect(itemText(item('a', { quantity: 1.5, unit: cup, food: milk, note: 'whole' }))).toBe(
			'1 ½ cups milk, whole'
		);
		expect(itemText(item('a', { quantity: 3, food: onion }))).toBe('3 onions');
		expect(itemText(item('a', { food: onion }))).toBe('onions');
		expect(itemText(item('a', { note: 'paper towels' }))).toBe('paper towels');
		expect(itemText(item('a', { quantity: 2, note: 'paper towels' }))).toBe('2 paper towels');
	});
});

describe('openGroups', () => {
	it('puts the items below their labels, in the order of the list', () => {
		const l = list([
			item('a', { position: 3, labelId: 'dairy' }),
			item('b', { position: 1, labelId: 'produce' }),
			item('c', { position: 2 }),
			item('d', { position: 0, labelId: 'dairy' }),
			item('e', { position: 4, labelId: 'produce', checked: true }),
			item('f', { position: 5, labelId: 'deleted' })
		]);
		const groups = openGroups(l);
		expect(groups.map((g) => g.label?.name)).toEqual([undefined, 'Produce', 'Dairy']);
		expect(groups.map((g) => g.items.map((i) => i.id))).toEqual([['c', 'f'], ['b'], ['d', 'a']]);
	});

	it('has no groups for an empty list', () => {
		expect(openGroups(list([item('a', { checked: true })]))).toEqual([]);
	});
});

describe('checkedItems', () => {
	it('has the item that was checked last first', () => {
		const l = list([
			item('a', { checked: true, updatedAt: '2026-12-14T10:00:00Z' }),
			item('b'),
			item('c', { checked: true, updatedAt: '2026-12-14T11:00:00Z' })
		]);
		expect(checkedItems(l).map((i) => i.id)).toEqual(['c', 'a']);
	});
});

describe('recipes', () => {
	const soup = { id: 'r1', name: 'Soup', slug: 'soup' } as ShoppingList['recipes'][0]['recipe'];
	const pie = { id: 'r2', name: 'Pie', slug: 'pie' } as ShoppingList['recipes'][0]['recipe'];
	const l = list(
		[
			item('a', {
				recipes: [
					{ recipeId: 'r1', quantity: 1, scale: 2, note: '' },
					{ recipeId: 'gone', quantity: 1, scale: 1, note: '' },
					{ recipeId: 'r2', quantity: 1, scale: 1, note: '' }
				]
			})
		],
		{
			recipes: [
				{ recipe: soup, scale: 2 },
				{ recipe: pie, scale: 0 }
			]
		}
	);

	it('names the recipes of an item', () => {
		expect(recipeNames(l.items[0], l)).toEqual(['Soup', 'Pie']);
	});

	it('leaves out the recipes that only checked items have', () => {
		expect(activeRecipes(l).map((r) => r.recipe.name)).toEqual(['Soup']);
	});

	it('writes batches without noise', () => {
		expect(batchText(2)).toBe('2');
		expect(batchText(1.5)).toBe('1.5');
		expect(batchText(0.333333)).toBe('0.33');
	});
});

describe('listText', () => {
	it('writes headings when an item has a label', () => {
		const l = list([
			item('a', { quantity: 2, unit: cup, food: milk, labelId: 'dairy' }),
			item('b', { note: 'soap' }),
			item('c', { note: 'bought', checked: true })
		]);
		expect(listText(l, 'No label')).toBe('No label:\n- soap\n\nDairy:\n- 2 cups milk');
	});

	it('writes only lines when no item has a label', () => {
		expect(listText(list([item('a', { note: 'soap' }), item('b', { note: 'salt' })]), 'x')).toBe(
			'- soap\n- salt'
		);
		expect(listText(list([]), 'x')).toBe('');
	});
});

describe('itemBody', () => {
	it('keeps the item and applies the changes', () => {
		const it = item('a', {
			quantity: 2,
			unit: cup,
			food: milk,
			note: 'whole',
			labelId: 'dairy',
			ownLabelId: undefined
		});
		expect(itemBody(it, { checked: true })).toEqual({
			quantity: 2,
			unitId: 'u1',
			foodId: 'f1',
			note: 'whole',
			labelId: undefined,
			checked: true
		});
	});
});

describe('parsedItem', () => {
	const base: ParsedLine = {
		input: '2 cups milk, cold',
		foodText: 'milk',
		note: 'cold',
		unitName: 'cup',
		unitPluralName: 'cups',
		unitText: 'cups',
		substitutions: []
	};

	it('uses the food and the unit of the group', () => {
		const line = { ...base, quantity: 2, unit: cup, food: { ...milk, substitutions: [] } };
		expect(parsedItem(line)).toEqual({ quantity: 2, unitId: 'u1', foodId: 'f1', note: 'cold' });
	});

	it('keeps the words of a food that the group does not have', () => {
		expect(parsedItem({ ...base, quantity: 2, unit: cup })).toEqual({
			quantity: 2,
			unitId: 'u1',
			foodId: undefined,
			note: 'milk, cold'
		});
	});

	it('keeps the line when the server read nothing', () => {
		const line = { ...base, input: ' soap ', foodText: '', note: '', unitText: '', unitName: '' };
		expect(parsedItem(line).note).toBe('soap');
	});
});

describe('movedIds', () => {
	const items = [item('a'), item('b'), item('c')];

	it('moves an item in its group', () => {
		expect(movedIds(items, 0, 1)).toEqual(['b', 'a', 'c']);
		expect(movedIds(items, 2, -1)).toEqual(['a', 'c', 'b']);
	});

	it('does not move an item out of its group', () => {
		expect(movedIds(items, 0, -1)).toBeUndefined();
		expect(movedIds(items, 2, 1)).toBeUndefined();
	});
});
