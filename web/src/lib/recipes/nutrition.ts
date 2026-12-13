import { m } from '#lib/paraglide/messages.js';
import type { NUTRIENTS } from './draft.js';

const labels: Record<(typeof NUTRIENTS)[number], () => string> = {
	calories: m.nutrient_calories,
	fatContent: m.nutrient_fat,
	saturatedFatContent: m.nutrient_saturated_fat,
	unsaturatedFatContent: m.nutrient_unsaturated_fat,
	transFatContent: m.nutrient_trans_fat,
	cholesterolContent: m.nutrient_cholesterol,
	sodiumContent: m.nutrient_sodium,
	carbohydrateContent: m.nutrient_carbohydrates,
	fiberContent: m.nutrient_fiber,
	sugarContent: m.nutrient_sugar,
	proteinContent: m.nutrient_protein
};

/** The name of a nutrient in the user's language. */
export function nutrientLabel(nutrient: (typeof NUTRIENTS)[number]): string {
	return labels[nutrient]();
}
