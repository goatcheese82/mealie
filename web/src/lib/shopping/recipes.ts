import type { components } from '#lib/api/schema.js';
import type { PlanEntry } from '#lib/planner/entries.js';
import { ingredientText } from '#lib/recipes/ingredient-text.js';

export type RecipeLines = components['schemas']['ShoppingRecipeLinesOut'];
export type RecipeLine = components['schemas']['ShoppingRecipeLineOut'];

/** A recipe that goes on a list, with its batches. */
export type RecipeBatches = { recipeId: string; scale: number };

/** One recipe in the form that puts recipes on a list. */
export type RecipeChoice = {
	recipe: RecipeLines['recipe'];
	lines: RecipeLine[];
	/** False when the person left the whole recipe out. */
	on: boolean;
	/** The text of the field for the batches. */
	batches: string;
	/** The lines that go on the list, by id. */
	chosen: Record<string, boolean>;
};

/** The most recipes in one request to the server. */
export const MAX_RECIPES = 50;
/** The most batches of one recipe. */
export const MAX_BATCHES = 1000;

/**
 * The recipes of plan entries, each one time, with the batches of all its
 * entries together. `without` counts the entries that have no recipe.
 */
export function planRecipes(entries: Pick<PlanEntry, 'recipe' | 'recipeScale'>[]): {
	recipes: RecipeBatches[];
	without: number;
} {
	const scales = new Map<string, number>();
	let without = 0;
	for (const e of entries) {
		if (!e.recipe) without++;
		else scales.set(e.recipe.id, (scales.get(e.recipe.id) ?? 0) + e.recipeScale);
	}
	return {
		recipes: [...scales].map(([recipeId, scale]) => ({ recipeId, scale })),
		without
	};
}

/** A line of a recipe as one text, for `scale` batches. */
export function lineText(line: RecipeLine, scale = 1): string {
	if (line.food || line.recipe) return ingredientText(line, scale);
	// Without a food, the note is the name: "2 paper towels".
	const amount = ingredientText({ quantity: line.quantity, unit: line.unit }, scale);
	return [amount, line.note].filter(Boolean).join(' ');
}

/** The batches as a number, or undefined when the text is not a good number. */
export function batchCount(text: string): number | undefined {
	const n = Number(text.trim().replace(',', '.'));
	return text.trim() !== '' && n > 0 && n <= MAX_BATCHES ? n : undefined;
}

/**
 * The choices for the recipes that the server found, in its order. The
 * lines for a food that the household has on hand are not chosen.
 */
export function choices(found: RecipeLines[], batches: RecipeBatches[]): RecipeChoice[] {
	const scales = new Map(batches.map((b) => [b.recipeId, b.scale]));
	return found.map(({ recipe, lines }) => ({
		recipe,
		lines,
		on: lines.length > 0,
		batches: String(Number((scales.get(recipe.id) ?? 1).toFixed(3))),
		chosen: Object.fromEntries(lines.map((l) => [l.id, !l.onHand]))
	}));
}

/** How many lines of a choice go on the list. */
export function chosenCount(choice: RecipeChoice): number {
	return choice.lines.filter((l) => choice.chosen[l.id]).length;
}

/** The choices that put one line or more on the list. */
export function active(list: RecipeChoice[]): RecipeChoice[] {
	return list.filter((c) => c.on && chosenCount(c) > 0);
}

/**
 * The bodies of the requests that put the choices on a list. Each body
 * has at most MAX_RECIPES recipes. A choice with batches that are not a
 * good number is left out: check with batchCount first.
 */
export function recipeBodies(
	list: RecipeChoice[]
): { recipes: { recipeId: string; scale: number; ingredientIds: string[] }[] }[] {
	const recipes = active(list).flatMap((c) => {
		const scale = batchCount(c.batches);
		if (scale === undefined) return [];
		const ingredientIds = c.lines.filter((l) => c.chosen[l.id]).map((l) => l.id);
		return [{ recipeId: c.recipe.id, scale, ingredientIds }];
	});
	return chunks(recipes, MAX_RECIPES).map((part) => ({ recipes: part }));
}

/** The parts of a list of at most `size` values each. */
export function chunks<T>(list: T[], size: number): T[][] {
	const out: T[][] = [];
	for (let i = 0; i < list.length; i += size) out.push(list.slice(i, i + size));
	return out;
}
