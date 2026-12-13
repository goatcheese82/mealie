import { describe, expect, it } from 'vitest';
import { blankFood, foodBody, foodDraft } from './foods';

describe('foodBody', () => {
	it('leaves out an empty label', () => {
		expect(foodBody({ ...blankFood(), name: 'egg' })).not.toHaveProperty('labelId');
	});

	it('keeps extras and aliases on an edit', () => {
		const food = {
			id: '1',
			name: 'milk',
			pluralName: '',
			description: '',
			labelId: 'l1',
			aliases: ['moo juice', 'whole milk'],
			extras: { barcode: '123' },
			onHand: true,
			updatedAt: ''
		};
		expect(foodBody(foodDraft(food), food.extras)).toEqual({
			name: 'milk',
			pluralName: '',
			description: '',
			labelId: 'l1',
			aliases: ['moo juice', 'whole milk'],
			extras: { barcode: '123' }
		});
	});
});
