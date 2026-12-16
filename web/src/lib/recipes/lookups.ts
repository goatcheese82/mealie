import { api } from '#lib/api/client.js';
import type { IngredientFood, IngredientUnit, Option } from './draft.js';

/** How many matches a picker asks for. */
const LIMIT = 20;
const query = (q: string) => ({ q: q || undefined, limit: LIMIT });
const option = ({ id, name }: Option): Option => ({ id, name });

function unit(u: IngredientUnit): IngredientUnit {
	const { id, name, pluralName, abbreviation, pluralAbbreviation, useAbbreviation, fraction } = u;
	return { id, name, pluralName, abbreviation, pluralAbbreviation, useAbbreviation, fraction };
}

function food(f: IngredientFood): IngredientFood {
	const { id, name, pluralName, labelId, substitutions } = f;
	return { id, name, pluralName, labelId, substitutions };
}

export async function searchUnits(q: string): Promise<IngredientUnit[]> {
	const { data } = await api.GET('/api/v1/units', { params: { query: query(q) } });
	return (data?.items ?? []).map(unit);
}

export async function createUnit(
	name: string,
	pluralName?: string
): Promise<IngredientUnit | undefined> {
	const { data } = await api.POST('/api/v1/units', { body: { name, pluralName } });
	return data && unit(data);
}

export async function searchFoods(q: string): Promise<IngredientFood[]> {
	const { data } = await api.GET('/api/v1/foods', { params: { query: query(q) } });
	return (data?.items ?? []).map(food);
}

export async function createFood(name: string): Promise<IngredientFood | undefined> {
	const { data } = await api.POST('/api/v1/foods', { body: { name } });
	return data && food(data);
}

export async function searchTags(q: string): Promise<Option[]> {
	const { data } = await api.GET('/api/v1/tags', { params: { query: query(q) } });
	return (data?.items ?? []).map(option);
}

export async function createTag(name: string): Promise<Option | undefined> {
	const { data } = await api.POST('/api/v1/tags', { body: { name } });
	return data && option(data);
}

export async function searchCategories(q: string): Promise<Option[]> {
	const { data } = await api.GET('/api/v1/categories', { params: { query: query(q) } });
	return (data?.items ?? []).map(option);
}

export async function createCategory(name: string): Promise<Option | undefined> {
	const { data } = await api.POST('/api/v1/categories', { body: { name } });
	return data && option(data);
}

export async function searchTools(q: string): Promise<Option[]> {
	const { data } = await api.GET('/api/v1/tools', { params: { query: query(q) } });
	return (data?.items ?? []).map(option);
}

export async function createTool(name: string): Promise<Option | undefined> {
	const { data } = await api.POST('/api/v1/tools', { body: { name } });
	return data && option(data);
}

/** Finds recipes to use as an ingredient. `except` is the recipe that is open. */
export function searchRecipes(except?: string): (q: string) => Promise<Option[]> {
	return async (q) => {
		const { data } = await api.GET('/api/v1/recipes', { params: { query: query(q) } });
		return (data?.items ?? []).filter((r) => r.id !== except).map(option);
	};
}

/**
 * Gets tags, categories or tools by id, in the order of the ids. An id that
 * the group does not have is left out.
 */
export async function organizersByID(
	kind: 'tags' | 'categories' | 'tools',
	ids: string[]
): Promise<Option[]> {
	const one = async (id: string) => {
		const params = { path: { id } };
		if (kind === 'tags') return (await api.GET('/api/v1/tags/{id}', { params })).data;
		if (kind === 'categories') return (await api.GET('/api/v1/categories/{id}', { params })).data;
		return (await api.GET('/api/v1/tools/{id}', { params })).data;
	};
	const found = await Promise.all(ids.map(one));
	return found.filter((o) => o !== undefined).map(option);
}

/** A tag, a category or a tool with the number of recipes that use it. */
export type CountedOption = Option & { count: number };

/** How many tags, categories or tools a filter list shows at once. */
const FILTER_LIMIT = 100;

/** Finds tags, categories or tools for a filter list, with their recipe counts. */
export async function countedOrganizers(
	kind: 'tags' | 'categories' | 'tools',
	q: string
): Promise<CountedOption[]> {
	const params = { query: { q: q || undefined, limit: FILTER_LIMIT } };
	const path = (
		{ tags: '/api/v1/tags', categories: '/api/v1/categories', tools: '/api/v1/tools' } as const
	)[kind];
	const { data } = await api.GET(path, { params });
	return (data?.items ?? []).map(({ id, name, recipeCount }) => ({ id, name, count: recipeCount }));
}
