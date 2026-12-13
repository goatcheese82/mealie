import type { components } from '#lib/api/schema.js';
import { splitList } from './permissions.js';

export type Unit = components['schemas']['UnitOut'];
export type UnitBody = components['schemas']['UnitBody'];

export const standardUnits = [
	'fluid_ounce',
	'cup',
	'ounce',
	'pound',
	'milliliter',
	'liter',
	'gram',
	'kilogram'
] as const;
export type StandardUnit = (typeof standardUnits)[number];

/** The unit form's fields. Text inputs hold lists and numbers as text. */
export type UnitDraft = {
	name: string;
	pluralName: string;
	description: string;
	abbreviation: string;
	pluralAbbreviation: string;
	useAbbreviation: boolean;
	fraction: boolean;
	aliases: string;
	standardQuantity: string;
	standardUnit: string;
};

export function blankUnit(): UnitDraft {
	return {
		name: '',
		pluralName: '',
		description: '',
		abbreviation: '',
		pluralAbbreviation: '',
		useAbbreviation: false,
		fraction: true,
		aliases: '',
		standardQuantity: '',
		standardUnit: ''
	};
}

export function unitDraft(u: Unit): UnitDraft {
	return {
		name: u.name,
		pluralName: u.pluralName,
		description: u.description,
		abbreviation: u.abbreviation,
		pluralAbbreviation: u.pluralAbbreviation,
		useAbbreviation: u.useAbbreviation,
		fraction: u.fraction,
		aliases: u.aliases.join(', '),
		standardQuantity: u.standardQuantity?.toString() ?? '',
		standardUnit: u.standardUnit ?? ''
	};
}

/**
 * Builds the request body. The standard measure goes in only when both parts
 * are set and the quantity is a positive number.
 */
export function unitBody(d: UnitDraft): UnitBody {
	const body: UnitBody = {
		name: d.name,
		pluralName: d.pluralName,
		description: d.description,
		abbreviation: d.abbreviation,
		pluralAbbreviation: d.pluralAbbreviation,
		useAbbreviation: d.useAbbreviation,
		fraction: d.fraction,
		aliases: splitList(d.aliases)
	};
	const quantity = Number(d.standardQuantity);
	if (d.standardUnit && Number.isFinite(quantity) && quantity > 0) {
		body.standardQuantity = quantity;
		body.standardUnit = d.standardUnit as StandardUnit;
	}
	return body;
}
