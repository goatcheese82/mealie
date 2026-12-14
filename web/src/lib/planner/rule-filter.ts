/**
 * The filter of a planner rule, as the form shows it. The form makes a
 * filter in one fixed shape, and reads only that shape back. A filter that
 * a person wrote in another shape stays text.
 */
export type RuleParts = {
	/** The recipe must have one or more of these tags. */
	tagIds: string[];
	/** The recipe must be in one or more of these categories. */
	categoryIds: string[];
	/** The recipe must use one or more of these tools. */
	toolIds: string[];
};

const FIELDS = [
	['tagIds', 'tags.id'],
	['categoryIds', 'categories.id'],
	['toolIds', 'tools.id']
] as const;

const UUID = '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}';
const PART = new RegExp(`^(tags|categories|tools)\\.id IN \\[(${UUID}(?:, ${UUID})*)\\]$`, 'i');

/** True when no part has an id. */
export function isEmpty(parts: RuleParts): boolean {
	return FIELDS.every(([key]) => parts[key].length === 0);
}

/** Builds the filter of the parts. It is empty text when no part has an id. */
export function buildFilter(parts: RuleParts): string {
	return FIELDS.filter(([key]) => parts[key].length > 0)
		.map(([key, field]) => `${field} IN [${parts[key].join(', ')}]`)
		.join(' AND ');
}

/** Reads a filter that buildFilter made. Undefined for a filter in another shape. */
export function parseFilter(filter: string): RuleParts | undefined {
	const parts: RuleParts = { tagIds: [], categoryIds: [], toolIds: [] };
	const text = filter.trim();
	if (text === '') return undefined;
	for (const piece of text.split(' AND ')) {
		const found = PART.exec(piece);
		if (!found) return undefined;
		const key = FIELDS.find(([, field]) => field === `${found[1].toLowerCase()}.id`)?.[0];
		// The same field two times is not what the form makes.
		if (!key || parts[key].length > 0) return undefined;
		parts[key] = found[2].toLowerCase().split(', ');
	}
	return parts;
}
