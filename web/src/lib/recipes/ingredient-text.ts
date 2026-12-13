import type { components } from '#lib/api/schema.js';
import { formatQuantity } from './quantity.js';

type Unit = components['schemas']['IngredientUnitOut'];
type Food = components['schemas']['IngredientFoodOut'];

/** What an ingredient line needs to be shown. Saved lines and drafts both fit. */
export type IngredientLine = {
	quantity?: number;
	unit?: Pick<
		Unit,
		'name' | 'pluralName' | 'abbreviation' | 'pluralAbbreviation' | 'useAbbreviation' | 'fraction'
	> | null;
	food?: Pick<Food, 'name' | 'pluralName'> | null;
	note?: string;
	recipe?: { name: string } | null;
};

/** The parts of an ingredient line, ready to show. Empty parts are "". */
export type IngredientParts = { quantity: string; unit: string; name: string; note: string };

function unitName(unit: NonNullable<IngredientLine['unit']>, plural: boolean): string {
	if (unit.useAbbreviation) {
		const short = plural ? unit.pluralAbbreviation || unit.abbreviation : unit.abbreviation;
		if (short) return short;
	}
	return plural ? unit.pluralName || unit.name : unit.name;
}

/**
 * Splits an ingredient line into the text of its parts, for a recipe that
 * is scaled by `scale`.
 *
 * The unit is plural for amounts above one. The food is plural for amounts
 * above one that have no unit ("3 onions", but "2 cups onion").
 */
export function ingredientParts(line: IngredientLine, scale = 1): IngredientParts {
	const amount = (line.quantity ?? 0) * scale;
	const hasAmount = amount > 0;
	const fraction = line.unit ? line.unit.fraction : true;
	const pluralFood = !(hasAmount && amount <= 1) && !(hasAmount && line.unit);
	return {
		quantity: formatQuantity(amount, fraction),
		unit: line.unit && hasAmount ? unitName(line.unit, amount > 1) : '',
		name: line.recipe
			? line.recipe.name
			: line.food
				? pluralFood
					? line.food.pluralName || line.food.name
					: line.food.name
				: '',
		note: line.note ?? ''
	};
}

/** The ingredient line as one text, for example "1 ½ cups flour, sifted". */
export function ingredientText(line: IngredientLine, scale = 1): string {
	const p = ingredientParts(line, scale);
	const main = [p.quantity, p.unit, p.name].filter(Boolean).join(' ');
	return main && p.note ? `${main}, ${p.note}` : main || p.note;
}
