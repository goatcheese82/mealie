import type { components } from '#lib/api/schema.js';
import {
	substitutionBodies,
	substitutionDrafts,
	type SubstitutionDraft
} from '#lib/data/substitutions.js';
import { parseQuantity, quantityInput } from './quantity.js';

export type Recipe = components['schemas']['RecipeOut'];
export type RecipeSummary = components['schemas']['RecipeSummaryOut'];
export type RecipeBody = components['schemas']['RecipeBody'];
export type RecipeSettings = components['schemas']['RecipeSettings'];
export type Nutrition = components['schemas']['Nutrition'];
export type IngredientUnit = components['schemas']['IngredientUnitOut'];
export type IngredientFood = components['schemas']['IngredientFoodOut'];

/** An item a picker can choose. */
export type Option = { id: string; name: string };

/** The nutrients, in the order the form and the recipe page show them. */
export const NUTRIENTS = [
	'calories',
	'fatContent',
	'saturatedFatContent',
	'unsaturatedFatContent',
	'transFatContent',
	'cholesterolContent',
	'sodiumContent',
	'carbohydrateContent',
	'fiberContent',
	'sugarContent',
	'proteinContent'
] as const satisfies readonly (keyof Nutrition)[];

/** An ingredient line in the editor. */
export type IngredientDraft = {
	/** The saved id, or a new UUID that steps can point to before the first save. */
	key: string;
	title: string;
	quantity: string;
	unit: IngredientUnit | null;
	food: IngredientFood | null;
	note: string;
	originalText: string;
	recipe: Option | null;
	/** What can replace the ingredient in this recipe only. */
	substitutions: SubstitutionDraft[];
};

/** A step in the editor. */
export type StepDraft = {
	key: string;
	/** True when the server has a step with this key as its id. */
	saved: boolean;
	title: string;
	summary: string;
	text: string;
	durationSeconds?: number;
	/** Keys of the ingredients the step uses. */
	ingredientKeys: string[];
};

export type NoteDraft = { key: string; title: string; text: string };

/** The recipe form's fields. Number inputs hold text. */
export type RecipeDraft = {
	name: string;
	description: string;
	prepTime: string;
	performTime: string;
	totalTime: string;
	servings: string;
	yieldQuantity: string;
	yieldText: string;
	sourceUrl: string;
	nutrition: Record<(typeof NUTRIENTS)[number], string>;
	settings: RecipeSettings;
	ingredients: IngredientDraft[];
	steps: StepDraft[];
	notes: NoteDraft[];
	tags: Option[];
	categories: Option[];
	tools: Option[];
};

const newKey = () => crypto.randomUUID();

export function blankIngredient(note = ''): IngredientDraft {
	return {
		key: newKey(),
		title: '',
		quantity: '',
		unit: null,
		food: null,
		note,
		originalText: note,
		recipe: null,
		substitutions: []
	};
}

export function blankStep(text = ''): StepDraft {
	return { key: newKey(), saved: false, title: '', summary: '', text, ingredientKeys: [] };
}

export function blankNote(): NoteDraft {
	return { key: newKey(), title: '', text: '' };
}

function blankNutrition(): RecipeDraft['nutrition'] {
	const out = {} as RecipeDraft['nutrition'];
	for (const n of NUTRIENTS) out[n] = '';
	return out;
}

export function blankRecipe(): RecipeDraft {
	return {
		name: '',
		description: '',
		prepTime: '',
		performTime: '',
		totalTime: '',
		servings: '',
		yieldQuantity: '',
		yieldText: '',
		sourceUrl: '',
		nutrition: blankNutrition(),
		settings: {
			public: true,
			showNutrition: false,
			showAssets: false,
			landscapeView: false,
			disableComments: false,
			locked: false
		},
		ingredients: [],
		steps: [],
		notes: [],
		tags: [],
		categories: [],
		tools: []
	};
}

/** Fills the form from a saved recipe. */
export function recipeDraft(r: Recipe): RecipeDraft {
	const option = ({ id, name }: Option): Option => ({ id, name });
	return {
		name: r.name,
		description: r.description,
		prepTime: r.prepTime,
		performTime: r.performTime,
		totalTime: r.totalTime,
		servings: quantityInput(r.servings),
		yieldQuantity: quantityInput(r.yieldQuantity),
		yieldText: r.yieldText,
		sourceUrl: r.sourceUrl,
		nutrition: { ...blankNutrition(), ...r.nutrition },
		settings: { ...r.settings },
		ingredients: r.ingredients.map((i) => ({
			key: i.id,
			title: i.title,
			quantity: quantityInput(i.quantity),
			unit: i.unit ?? null,
			food: i.food ?? null,
			note: i.note,
			originalText: i.originalText,
			recipe: i.recipe ? option(i.recipe) : null,
			substitutions: substitutionDrafts(i.substitutions)
		})),
		steps: r.instructions.map((s) => ({
			key: s.id,
			saved: true,
			title: s.title,
			summary: s.summary,
			text: s.text,
			durationSeconds: s.durationSeconds,
			ingredientKeys: [...s.ingredientIds]
		})),
		notes: r.notes.map((n) => ({ key: n.id, title: n.title, text: n.text })),
		tags: r.tags.map(option),
		categories: r.categories.map(option),
		tools: r.tools.map(option)
	};
}

/** Splits pasted text into lines, without list markers such as "-" and "2.". */
export function splitLines(text: string): string[] {
	return text
		.split('\n')
		.map((line) => line.replace(/^\s*(?:[-*•]|\d+[.)])\s+/, '').trim())
		.filter((line) => line !== '');
}

/** True when the line has nothing to save. */
export function emptyIngredient(i: IngredientDraft): boolean {
	return !i.title.trim() && !i.quantity.trim() && !i.unit && !i.food && !i.note.trim() && !i.recipe;
}

/** The name of the first field that is not valid, or undefined when the form can be saved. */
export function invalidField(
	d: RecipeDraft
): 'name' | 'servings' | 'yield' | 'quantity' | undefined {
	if (!d.name.trim()) return 'name';
	if (Number.isNaN(parseQuantity(d.servings))) return 'servings';
	if (Number.isNaN(parseQuantity(d.yieldQuantity))) return 'yield';
	if (d.ingredients.some((i) => Number.isNaN(parseQuantity(i.quantity)))) return 'quantity';
	return undefined;
}

/**
 * Builds the request body. Pass the saved recipe on an edit: its extras
 * are kept, and so is a time in seconds whose text did not change.
 */
export function recipeBody(d: RecipeDraft, saved?: Recipe): RecipeBody {
	const seconds = (field: 'prep' | 'perform' | 'total') =>
		saved && saved[`${field}Time`] === d[`${field}Time`].trim()
			? saved[`${field}Seconds`]
			: undefined;
	const ingredients = d.ingredients.filter((i) => !emptyIngredient(i));
	const kept = new Set(ingredients.map((i) => i.key));
	const nutrition: Nutrition = {};
	for (const n of NUTRIENTS) {
		const amount = d.nutrition[n].trim();
		if (amount) nutrition[n] = amount;
	}
	return {
		name: d.name.trim(),
		description: d.description.trim(),
		prepTime: d.prepTime.trim(),
		performTime: d.performTime.trim(),
		totalTime: d.totalTime.trim(),
		prepSeconds: seconds('prep'),
		performSeconds: seconds('perform'),
		totalSeconds: seconds('total'),
		servings: parseQuantity(d.servings) ?? 0,
		yieldQuantity: parseQuantity(d.yieldQuantity) ?? 0,
		yieldText: d.yieldText.trim(),
		sourceUrl: d.sourceUrl.trim(),
		nutrition,
		extras: saved?.extras ?? {},
		settings: { ...d.settings },
		ingredients: ingredients.map((i) => {
			const note = i.note.trim();
			return {
				id: i.key,
				title: i.title.trim(),
				quantity: parseQuantity(i.quantity),
				unitId: i.unit?.id,
				foodId: i.food?.id,
				note,
				originalText: i.originalText,
				recipeId: i.recipe?.id,
				substitutions: substitutionBodies(i.substitutions)
			};
		}),
		instructions: d.steps
			.filter((s) => s.text.trim() || s.title.trim())
			.map((s) => ({
				id: s.saved ? s.key : undefined,
				title: s.title.trim(),
				summary: s.summary,
				text: s.text.trim(),
				durationSeconds: s.durationSeconds,
				ingredientIds: s.ingredientKeys.filter((k) => kept.has(k))
			})),
		notes: d.notes
			.filter((n) => n.text.trim() || n.title.trim())
			.map((n) => ({ title: n.title.trim(), text: n.text.trim() })),
		tagIds: d.tags.map((t) => t.id),
		categoryIds: d.categories.map((t) => t.id),
		toolIds: d.tools.map((t) => t.id)
	};
}
