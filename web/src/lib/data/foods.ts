import type { components } from '#lib/api/schema.js';
import { splitList } from './permissions.js';
import { substitutionBodies, substitutionDrafts, type SubstitutionDraft } from './substitutions.js';

export type Food = components['schemas']['FoodOut'];
export type Label = components['schemas']['LabelOut'];

/** The food form's fields. The text input holds the aliases as one text. */
export type FoodDraft = {
	name: string;
	pluralName: string;
	description: string;
	labelId: string;
	aliases: string;
	substitutions: SubstitutionDraft[];
};

export function blankFood(): FoodDraft {
	return {
		name: '',
		pluralName: '',
		description: '',
		labelId: '',
		aliases: '',
		substitutions: []
	};
}

export function foodDraft(f: Food): FoodDraft {
	return {
		name: f.name,
		pluralName: f.pluralName,
		description: f.description,
		labelId: f.labelId ?? '',
		aliases: f.aliases.join(', '),
		substitutions: substitutionDrafts(f.substitutions)
	};
}

/**
 * Builds the request body. Pass the food's extras on an edit, so that the
 * edit does not drop integration data.
 */
export function foodBody(
	d: FoodDraft,
	extras: Food['extras'] = {}
): components['schemas']['FoodBody'] {
	return {
		name: d.name,
		pluralName: d.pluralName,
		description: d.description,
		aliases: splitList(d.aliases),
		extras,
		substitutions: substitutionBodies(d.substitutions),
		...(d.labelId ? { labelId: d.labelId } : {})
	};
}
