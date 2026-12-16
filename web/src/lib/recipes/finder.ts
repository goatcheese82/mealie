import type { components } from '#lib/api/schema.js';
import type { Option } from './draft.js';
import { filterExpression } from './list-filter.js';

export type Suggestion = components['schemas']['RecipeSuggestionOut'];

/** What the cook chose on the finder page. */
export type FinderChoices = {
	foods: Option[];
	tools: Option[];
	/** Count the foods that the household has on hand. */
	foodsOnHand: boolean;
	/** Count the tools that the household has. */
	toolsOnHand: boolean;
	/** Count a substitute as the food. */
	substitutions: boolean;
	maxMissingFoods: number;
	maxMissingTools: number;
	tags: Option[];
	categories: Option[];
};

/** The choices of the two "missing" selects. */
export const MISSING_CHOICES = [0, 1, 2, 3, 5, 10] as const;

/** How many recipes the page asks for. The finder has no pages. */
export const FINDER_LIMIT = 48;

/** Where the browser keeps the choices between visits. */
export const FINDER_KEY = 'mealie.finder.v1';

export function defaultChoices(): FinderChoices {
	return {
		foods: [],
		tools: [],
		foodsOnHand: true,
		toolsOnHand: true,
		substitutions: true,
		maxMissingFoods: 5,
		maxMissingTools: 5,
		tags: [],
		categories: []
	};
}

function options(value: unknown): Option[] {
	if (!Array.isArray(value)) return [];
	const out: Option[] = [];
	for (const v of value as unknown[]) {
		if (typeof v !== 'object' || v === null) continue;
		const { id, name } = v as Record<string, unknown>;
		if (typeof id !== 'string' || typeof name !== 'string' || id === '') continue;
		if (!out.some((o) => o.id === id)) out.push({ id, name });
	}
	return out;
}

const flag = (value: unknown, fallback: boolean) => (typeof value === 'boolean' ? value : fallback);

const missing = (value: unknown, fallback: number) =>
	(MISSING_CHOICES as readonly unknown[]).includes(value) ? (value as number) : fallback;

/**
 * Reads the stored choices. Text that is not from this page, or from an
 * older version of it, gives the defaults for the parts it cannot read.
 */
export function parseChoices(text: string | null): FinderChoices {
	const d = defaultChoices();
	let stored: unknown;
	try {
		stored = JSON.parse(text ?? 'null');
	} catch {
		return d;
	}
	if (typeof stored !== 'object' || stored === null) return d;
	const s = stored as Record<string, unknown>;
	return {
		foods: options(s.foods),
		tools: options(s.tools),
		foodsOnHand: flag(s.foodsOnHand, d.foodsOnHand),
		toolsOnHand: flag(s.toolsOnHand, d.toolsOnHand),
		substitutions: flag(s.substitutions, d.substitutions),
		maxMissingFoods: missing(s.maxMissingFoods, d.maxMissingFoods),
		maxMissingTools: missing(s.maxMissingTools, d.maxMissingTools),
		tags: options(s.tags),
		categories: options(s.categories)
	};
}

/** The query of GET /api/v1/recipes/suggestions for the choices. */
export function finderQuery(c: FinderChoices) {
	return {
		foodIds: c.foods.length > 0 ? c.foods.map((f) => f.id) : undefined,
		toolIds: c.tools.length > 0 ? c.tools.map((t) => t.id) : undefined,
		includeFoodsOnHand: c.foodsOnHand,
		includeToolsOnHand: c.toolsOnHand,
		includeSubstitutions: c.substitutions,
		maxMissingFoods: c.maxMissingFoods,
		maxMissingTools: c.maxMissingTools,
		filter: filterExpression({
			tagIds: c.tags.map((t) => t.id),
			categoryIds: c.categories.map((t) => t.id),
			toolIds: [],
			maxMinutes: 0,
			householdId: ''
		}),
		limit: FINDER_LIMIT
	};
}

/** True when the cook has everything for the recipe, itself or as a substitute. */
export const isReady = (s: Suggestion) =>
	s.missingFoods.length === 0 && s.missingTools.length === 0;

/** Splits the suggestions into the recipes to make now and the others. The order stays. */
export function splitSuggestions(items: Suggestion[]): {
	ready: Suggestion[];
	almost: Suggestion[];
} {
	return { ready: items.filter(isReady), almost: items.filter((s) => !isReady(s)) };
}

/** Where the browser keeps the choices of a visitor on the finder of a group. */
export const publicFinderKey = (group: string) => `${FINDER_KEY}.public.${group}`;

/**
 * The query of the public finder for the choices. A visitor has no
 * household, so the query has nothing on hand.
 */
export function publicFinderQuery(c: FinderChoices) {
	const { includeFoodsOnHand, includeToolsOnHand, ...query } = finderQuery(c);
	void includeFoodsOnHand;
	void includeToolsOnHand;
	return query;
}
