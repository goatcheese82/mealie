import { describe, expect, it } from 'vitest';
import {
	defaultChoices,
	FINDER_LIMIT,
	finderQuery,
	publicFinderKey,
	publicFinderQuery,
	parseChoices,
	splitSuggestions,
	type Suggestion
} from './finder.js';

describe('parseChoices', () => {
	it('gives the defaults for nothing and for text that is not JSON', () => {
		expect(parseChoices(null)).toEqual(defaultChoices());
		expect(parseChoices('{nope')).toEqual(defaultChoices());
		expect(parseChoices('[1, 2]')).toEqual(defaultChoices());
		expect(parseChoices('"text"')).toEqual(defaultChoices());
	});
	it('reads what it wrote', () => {
		const choices = {
			...defaultChoices(),
			foods: [{ id: 'f1', name: 'egg' }],
			tools: [{ id: 't1', name: 'pan' }],
			foodsOnHand: false,
			substitutions: false,
			maxMissingFoods: 2,
			maxMissingTools: 0,
			tags: [{ id: 'g1', name: 'Quick' }]
		};
		expect(parseChoices(JSON.stringify(choices))).toEqual(choices);
	});
	it('keeps the parts that it can read', () => {
		const text = JSON.stringify({
			foods: [
				{ id: 'f1', name: 'egg', pluralName: 'eggs' },
				{ id: 'f1', name: 'egg again' },
				{ id: 7, name: 'bad id' },
				{ id: '', name: 'empty id' },
				null,
				'egg'
			],
			tools: 'pan',
			foodsOnHand: 'yes',
			toolsOnHand: false,
			maxMissingFoods: 4,
			maxMissingTools: '1'
		});
		expect(parseChoices(text)).toEqual({
			...defaultChoices(),
			foods: [{ id: 'f1', name: 'egg' }],
			toolsOnHand: false
		});
	});
});

describe('finderQuery', () => {
	it('leaves out the lists that are empty', () => {
		expect(finderQuery(defaultChoices())).toEqual({
			foodIds: undefined,
			toolIds: undefined,
			includeFoodsOnHand: true,
			includeToolsOnHand: true,
			includeSubstitutions: true,
			maxMissingFoods: 5,
			maxMissingTools: 5,
			filter: undefined,
			limit: FINDER_LIMIT
		});
	});
	it('sends the ids and the filter', () => {
		const q = finderQuery({
			...defaultChoices(),
			foods: [
				{ id: 'f1', name: 'egg' },
				{ id: 'f2', name: 'flour' }
			],
			tools: [{ id: 't1', name: 'pan' }],
			substitutions: false,
			maxMissingFoods: 0,
			tags: [{ id: 'g1', name: 'Quick' }],
			categories: [{ id: 'c1', name: 'Mains' }]
		});
		expect(q.foodIds).toEqual(['f1', 'f2']);
		expect(q.toolIds).toEqual(['t1']);
		expect(q.includeSubstitutions).toBe(false);
		expect(q.maxMissingFoods).toBe(0);
		expect(q.filter).toBe('tags.id CONTAINS ALL [g1] AND categories.id IN [c1]');
	});
});

describe('splitSuggestions', () => {
	const food = { id: 'f', name: 'butter', pluralName: '' };
	const suggestion = (name: string, part: Partial<Suggestion> = {}): Suggestion =>
		({
			recipe: { id: name, name },
			missingFoods: [],
			substitutedFoods: [],
			missingTools: [],
			...part
		}) as Suggestion;

	it('keeps the order in each part', () => {
		const items = [
			suggestion('a'),
			suggestion('b', { missingFoods: [food] }),
			// A substitute covers the food, so nothing is missing.
			suggestion('c', { substitutedFoods: [{ food, substitute: food }] }),
			suggestion('d', { missingTools: [{ id: 't', name: 'pan', slug: 'pan' }] })
		];
		const { ready, almost } = splitSuggestions(items);
		expect(ready.map((s) => s.recipe.name)).toEqual(['a', 'c']);
		expect(almost.map((s) => s.recipe.name)).toEqual(['b', 'd']);
	});
});

describe('publicFinderQuery', () => {
	it('has nothing on hand', () => {
		const c = { ...defaultChoices(), foods: [{ id: 'f1', name: 'egg' }] };
		const q = publicFinderQuery(c);
		expect(q).not.toHaveProperty('includeFoodsOnHand');
		expect(q).not.toHaveProperty('includeToolsOnHand');
		expect(q.foodIds).toEqual(['f1']);
		expect(q.includeSubstitutions).toBe(true);
	});

	it('keeps the choices of each group apart', () => {
		expect(publicFinderKey('home')).not.toBe(publicFinderKey('work'));
	});
});
