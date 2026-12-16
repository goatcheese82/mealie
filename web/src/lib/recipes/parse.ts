import type { components } from '#lib/api/schema.js';
import type { IngredientDraft, IngredientFood, IngredientUnit } from './draft.js';
import { substitutionDrafts } from '#lib/data/substitutions.js';
import { quantityInput } from './quantity.js';

/** One ingredient line as the server read it. */
export type ParsedLine = components['schemas']['ParsedIngredientOut'];

/** What a line of the editor or of a saved recipe needs for `isTextOnly`. */
type LineParts = {
	quantity?: string | number;
	unit?: unknown;
	food?: unknown;
	recipe?: unknown;
	note: string;
};

/** True for a line that is only text. The server can read such a line into its parts. */
export function isTextOnly(i: LineParts): boolean {
	const noQuantity = typeof i.quantity === 'string' ? i.quantity.trim() === '' : !i.quantity;
	return !i.unit && !i.food && !i.recipe && noQuantity && i.note.trim() !== '';
}

/**
 * True for a line that is only text and starts with a number. The recipe
 * page offers to read such lines. A line such as "salt, to taste" stays
 * text after the server reads it, so it must not bring the offer back.
 */
export function startsWithQuantity(i: LineParts): boolean {
	return isTextOnly(i) && /^[^\p{L}\d]*[\d¼-¾⅐-⅞]/u.test(i.note);
}

/** What the editor keeps of a line that the server read, while the cook examines it. */
export type ParsedRow = {
	line: ParsedLine;
	/** The line before the server read it. */
	before: IngredientDraft;
	/** The note that this module wrote last. When the cook changes the note, their text stays. */
	note: string;
	/**
	 * The food that the server found, for a line whose unit the group does
	 * not have. The line gets it when it gets a unit: "3 olive oil" without
	 * the unit reads wrong.
	 */
	held?: IngredientFood;
};

export const missingUnit = (line: ParsedLine) => !line.unit && line.unitText !== '';
export const missingFood = (line: ParsedLine) => !line.food && line.foodText !== '';

/**
 * The note of a line that the server read. The text of a unit or of a food
 * that the group does not have stays at the start of the note, so no part
 * of the line is lost.
 */
export function parsedNote(line: ParsedLine): string {
	const lead = [missingUnit(line) ? line.unitText : '', missingFood(line) ? line.foodText : '']
		.filter(Boolean)
		.join(' ');
	return [lead, line.note].filter(Boolean).join(', ');
}

/** Puts what the server read into a line of the editor. */
export function applyParsed(
	ing: IngredientDraft,
	parsed: ParsedLine
): { ing: IngredientDraft; row: ParsedRow } {
	const held = missingUnit(parsed) ? parsed.food : undefined;
	const line = held ? { ...parsed, food: undefined } : parsed;
	const note = parsedNote(line);
	return {
		ing: {
			...ing,
			quantity: quantityInput(line.quantity),
			unit: line.unit ?? null,
			food: line.food ?? null,
			note,
			originalText: ing.originalText.trim() || parsed.input,
			// The alternatives in the line, as the broth in "stock or broth".
			substitutions: [...ing.substitutions, ...substitutionDrafts(parsed.substitutions ?? [])]
		},
		row: { line, before: { ...ing }, note, held }
	};
}

/**
 * Gives a line the unit or the food that the cook made or selected for a
 * part that the group did not have. The text of that part leaves the note.
 */
export function fillMissing(
	ing: IngredientDraft,
	row: ParsedRow,
	made: { unit?: IngredientUnit; food?: IngredientFood }
): { ing: IngredientDraft; row: ParsedRow } {
	const line = { ...row.line, ...made };
	let held = row.held;
	if (line.unit && held && !line.food && !ing.food) {
		line.food = held;
		held = undefined;
	}
	const note = parsedNote(line);
	return {
		ing: {
			...ing,
			unit: made.unit ?? ing.unit,
			food: made.food ?? ing.food ?? line.food ?? null,
			note: ing.note === row.note ? note : ing.note
		},
		row: { ...row, line, note, held }
	};
}
