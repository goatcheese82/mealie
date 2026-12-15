import { describe, expect, it } from 'vitest';
import { eventSummary, groupEvents } from './events.js';

const all = [
	'recipe.created',
	'recipe.updated',
	'recipe.deleted',
	'mealPlan.created',
	'tag.deleted',
	'user.signup'
];

describe('groupEvents', () => {
	it('keeps the order of the server and groups by the part of the app', () => {
		const groups = groupEvents(all);
		expect(groups.map((g) => g.label)).toEqual(['Recipes', 'Meal plan', 'Tags', 'People']);
		expect(groups[0].events).toEqual([
			{ type: 'recipe.created', label: 'New' },
			{ type: 'recipe.updated', label: 'Changed' },
			{ type: 'recipe.deleted', label: 'Deleted' }
		]);
		expect(groups[3].events).toEqual([{ type: 'user.signup', label: 'A person joins' }]);
	});

	it('keeps the name of a kind that it does not know', () => {
		expect(groupEvents(['timer.rang', 'odd'])).toEqual([
			{ key: 'timer', label: 'timer', events: [{ type: 'timer.rang', label: 'rang' }] },
			{ key: 'odd', label: 'odd', events: [{ type: 'odd', label: 'odd' }] }
		]);
	});
});

describe('eventSummary', () => {
	it('says none and all in words', () => {
		expect(eventSummary([], all)).toBe('No events');
		expect(eventSummary([...all].reverse(), all)).toBe('Every event');
	});

	it('lists the chosen kinds by group', () => {
		expect(
			eventSummary(['tag.deleted', 'recipe.created', 'recipe.deleted', 'gone.kind'], all)
		).toBe('Recipes: new, deleted; Tags: deleted');
	});
});
