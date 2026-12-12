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

export async function createUnit(name: string): Promise<IngredientUnit | undefined> {
	const { data } = await api.POST('/api/v1/units', { body: { name } });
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
