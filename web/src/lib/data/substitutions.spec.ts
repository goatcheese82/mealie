import { describe, expect, it } from 'vitest';
import {
	lineSubstitutions,
	substitutionBodies,
	substitutionDrafts,
	substitutionList,
	type Substitution
} from './substitutions';

const food = (id: string, name: string) => ({ id, name, pluralName: '' });
const margarine: Substitution = { food: food('m', 'margarine'), note: 'same amount' };
const oil: Substitution = { food: food('o', 'oil'), note: '' };
const applesauce: Substitution = { note: 'half the amount of applesauce' };

describe('substitutionBodies', () => {
	it('sends back what the server gave', () => {
		expect(substitutionBodies(substitutionDrafts([margarine, oil, applesauce]))).toEqual([
			{ foodId: 'm', note: 'same amount' },
			{ foodId: 'o', note: '' },
			{ note: 'half the amount of applesauce' }
		]);
	});

	it('leaves out empty rows and trims notes', () => {
		expect(
			substitutionBodies([
				{ key: 'a', food: null, note: '  ' },
				{ key: 'b', food: null, note: ' lard ' }
			])
		).toEqual([{ note: 'lard' }]);
	});
});

describe('substitutionList', () => {
	it('shows the food, the note or both', () => {
		expect(substitutionList([margarine, oil, applesauce])).toBe(
			'margarine (same amount); oil; half the amount of applesauce'
		);
		expect(substitutionList([])).toBe('');
	});
});

describe('lineSubstitutions', () => {
	it('puts the line first and does not repeat a food', () => {
		const lineOil: Substitution = { food: food('o', 'oil'), note: 'use less' };
		expect(lineSubstitutions([lineOil], [margarine, oil, applesauce])).toEqual([
			lineOil,
			margarine,
			applesauce
		]);
		expect(lineSubstitutions([], undefined)).toEqual([]);
	});
});
