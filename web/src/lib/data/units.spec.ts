import { describe, expect, it } from 'vitest';
import { blankUnit, unitBody, unitDraft } from './units';

describe('unitBody', () => {
	it('sends the standard measure only when it is complete', () => {
		const d = { ...blankUnit(), name: 'cup', standardQuantity: '1' };
		expect(unitBody(d).standardUnit).toBeUndefined();
		expect(unitBody(d).standardQuantity).toBeUndefined();
		d.standardUnit = 'cup';
		expect(unitBody(d)).toMatchObject({ standardQuantity: 1, standardUnit: 'cup' });
		d.standardQuantity = 'abc';
		expect(unitBody(d).standardUnit).toBeUndefined();
	});

	it('round-trips a unit through the draft', () => {
		const unit = {
			id: '1',
			name: 'tablespoon',
			pluralName: 'tablespoons',
			description: '',
			abbreviation: 'tbsp',
			pluralAbbreviation: '',
			useAbbreviation: true,
			fraction: true,
			aliases: ['T', 'tbs'],
			standardQuantity: 0.5,
			standardUnit: 'fluid_ounce' as const,
			updatedAt: ''
		};
		expect(unitBody(unitDraft(unit))).toEqual({
			name: 'tablespoon',
			pluralName: 'tablespoons',
			description: '',
			abbreviation: 'tbsp',
			pluralAbbreviation: '',
			useAbbreviation: true,
			fraction: true,
			aliases: ['T', 'tbs'],
			standardQuantity: 0.5,
			standardUnit: 'fluid_ounce'
		});
	});
});
