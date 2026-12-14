import type { components } from '#lib/api/schema.js';
import { ingredientText } from '#lib/recipes/ingredient-text.js';
import { parsedNote, type ParsedLine } from '#lib/recipes/parse.js';

export type ShoppingList = components['schemas']['ShoppingListOut'];
export type ShoppingItem = components['schemas']['ShoppingItemOut'];
export type ItemBody = components['schemas']['ShoppingItemBody'];
export type ListLabel = components['schemas']['LabelOut'];
export type ListRecipe = components['schemas']['ShoppingListRecipeOut'];

/** The items of one label that are not checked, in their order. */
export type ItemGroup = { label?: ListLabel; items: ShoppingItem[] };

/** An item as one text, for example "2 cups milk, whole". */
export function itemText(item: ShoppingItem): string {
	const { quantity, unit, food, note } = item;
	if (food) return ingredientText({ quantity, unit, food, note });
	// Without a food, the note is the name: "2 paper towels".
	const amount = ingredientText({ quantity, unit });
	return [amount, note].filter(Boolean).join(' ');
}

const byPosition = (a: ShoppingItem, b: ShoppingItem) =>
	a.position - b.position || a.id.localeCompare(b.id);

/**
 * The items that are not checked, as groups. The items without a label
 * are first. Then the labels come in the order of the list. A label
 * without items has no group.
 */
export function openGroups(list: ShoppingList): ItemGroup[] {
	const open = list.items.filter((i) => !i.checked).sort(byPosition);
	const known = new Set(list.labels.map((l) => l.id));
	const groups: ItemGroup[] = [];
	const plain = open.filter((i) => !i.labelId || !known.has(i.labelId));
	if (plain.length > 0) groups.push({ items: plain });
	for (const label of list.labels) {
		const items = open.filter((i) => i.labelId === label.id);
		if (items.length > 0) groups.push({ label, items });
	}
	return groups;
}

/** The checked items. The item that a person checked last is first. */
export function checkedItems(list: ShoppingList): ShoppingItem[] {
	return list.items
		.filter((i) => i.checked)
		.sort((a, b) => b.updatedAt.localeCompare(a.updatedAt) || byPosition(a, b));
}

/** The names of the recipes that an item comes from. */
export function recipeNames(item: ShoppingItem, list: ShoppingList): string[] {
	const names = new Map(list.recipes.map((r) => [r.recipe.id, r.recipe.name]));
	return item.recipes.map((r) => names.get(r.recipeId)).filter((n) => n !== undefined);
}

/** The recipes that have batches on the list. */
export function activeRecipes(list: ShoppingList): ListRecipe[] {
	return list.recipes.filter((r) => r.scale > 0);
}

/**
 * The list as text, to send to a person or to put into another app. Each
 * label is a heading, and the checked items are left out.
 */
export function listText(list: ShoppingList, noLabel: string): string {
	const groups = openGroups(list);
	const headings = groups.some((g) => g.label);
	return groups
		.map((g) => {
			const lines = g.items.map((i) => `- ${itemText(i)}`);
			return headings ? [`${g.label?.name ?? noLabel}:`, ...lines].join('\n') : lines.join('\n');
		})
		.join('\n\n');
}

/** The body that saves an item as it is, with changes. */
export function itemBody(
	item: ShoppingItem,
	changes: Partial<ItemBody & { checked: boolean }> = {}
): ItemBody & { checked: boolean } {
	return {
		quantity: item.quantity,
		unitId: item.unit?.id,
		foodId: item.food?.id,
		note: item.note,
		labelId: item.ownLabelId,
		checked: item.checked,
		...changes
	};
}

/**
 * The item for a line that a person typed, after the server read the
 * line. When the group does not have the food, the words of the line are
 * the note of the item.
 */
export function parsedItem(line: ParsedLine): ItemBody {
	const note = parsedNote(line);
	return {
		quantity: line.quantity,
		unitId: line.unit?.id,
		foodId: line.food?.id,
		note: line.food ? note : note || line.input.trim()
	};
}

/**
 * Gives the item at `index` of a group the place of the item `by` places
 * away. The answer is the ids of the group in the new order, or undefined
 * when the item cannot move.
 */
export function movedIds(items: ShoppingItem[], index: number, by: number): string[] | undefined {
	const to = index + by;
	if (index < 0 || index >= items.length || to < 0 || to >= items.length) return undefined;
	const ids = items.map((i) => i.id);
	const [id] = ids.splice(index, 1);
	ids.splice(to, 0, id);
	return ids;
}

/** The text of a number of batches: "2", "1.5". */
export function batchText(scale: number): string {
	return String(Number(scale.toFixed(2)));
}
